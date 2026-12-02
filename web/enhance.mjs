// Picture enhancement in the browser: Anime4K (MIT, github.com/bloc97/Anime4K) on WebGPU, via the
// Anime4K-WebGPU port (MIT, github.com/Anime4KWebBoost/Anime4K-WebGPU; vendor/anime4k-webgpu.min.mjs
// holds only the networks used here). Frames come from the <video> (server stream) or from the
// in-browser engine's decoded frames, go through the networks at their own size, and are drawn
// letterboxed onto a canvas over the picture. Nothing runs on the server.

export const supported = () => typeof navigator !== 'undefined' && !!navigator.gpu;

// light: restore + 2× (M networks) · balanced: stronger restore (VL) + 2× (M) · quality: VL both, and a
// second 2× when the screen is much bigger than the video
function buildChain(A, mode, device, input, native, target) {
  const out = [];
  let tex = input, w = native.width, h = native.height;
  const add = (p) => { out.push(p); tex = p.getOutputTexture(); };
  add(new A.ClampHighlights({ device, inputTexture: tex }));
  add(new (mode === 'light' ? A.CNNM : A.CNNVL)({ device, inputTexture: tex }));
  if (target.width > 1.2 * w && target.height > 1.2 * h) {
    add(new (mode === 'quality' ? A.CNNx2VL : A.CNNx2M)({ device, inputTexture: tex }));
    w *= 2; h *= 2;
    if (mode === 'quality' && target.width > 1.2 * w && target.height > 1.2 * h) {
      add(new A.CNNx2M({ device, inputTexture: tex }));
    }
  }
  return out;
}

const DRAW_WGSL = `
@group(0) @binding(0) var tex: texture_2d<f32>;
@group(0) @binding(1) var smp: sampler;
struct V { @builtin(position) pos: vec4f, @location(0) uv: vec2f };
@vertex fn vs(@builtin(vertex_index) i: u32) -> V {
  var p = array<vec2f, 3>(vec2f(-1.0, -1.0), vec2f(3.0, -1.0), vec2f(-1.0, 3.0));
  var o: V;
  o.pos = vec4f(p[i], 0.0, 1.0);
  o.uv = vec2f((p[i].x + 1.0) * 0.5, 1.0 - (p[i].y + 1.0) * 0.5);
  return o;
}
@fragment fn fs(v: V) -> @location(0) vec4f {
  return vec4f(textureSample(tex, smp, v.uv).rgb, 1.0);
}`;

export class Enhancer {
  /** @param {HTMLCanvasElement} canvas  drawn over the picture, sized to its CSS box */
  constructor(canvas, base) {
    this.canvas = canvas;
    this.base = base;
    this.mode = 'off';
    this._key = '';
    this.busy = false; // a frame is still on the GPU: new ones are skipped, never queued
    this.ms = 0; // how long a frame takes on the GPU (smoothed)
    this.onIdle = null; // called when the GPU is free again after skipping frames
  }

  async init() {
    if (this.device) return;
    if (!supported()) throw new Error('this browser has no WebGPU');
    const adapter = await navigator.gpu.requestAdapter({ powerPreference: 'high-performance' });
    if (!adapter) throw new Error('no WebGPU adapter');
    this.device = await adapter.requestDevice();
    this.device.lost.then((info) => { this.device = null; this.lost = info?.message || 'GPU device lost'; });
    this.A = await import(new URL('vendor/anime4k-webgpu.min.mjs', this.base).href);
    this.format = navigator.gpu.getPreferredCanvasFormat();
    this.ctx = this.canvas.getContext('webgpu');
    this.ctx.configure({ device: this.device, format: this.format, alphaMode: 'opaque' });
    const module = this.device.createShaderModule({ code: DRAW_WGSL });
    this.drawPipe = this.device.createRenderPipeline({
      layout: 'auto',
      vertex: { module, entryPoint: 'vs' },
      fragment: { module, entryPoint: 'fs', targets: [{ format: this.format }] },
      primitive: { topology: 'triangle-list' },
    });
    this.sampler = this.device.createSampler({ magFilter: 'linear', minFilter: 'linear' });
  }

  setMode(mode) {
    this.mode = mode;
    this._key = ''; // rebuild on the next frame
  }

  _fit() {
    const r = this.canvas.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const w = Math.max(2, Math.round(r.width * dpr)), h = Math.max(2, Math.round(r.height * dpr));
    if (this.canvas.width !== w || this.canvas.height !== h) { this.canvas.width = w; this.canvas.height = h; }
    return { w, h };
  }

  /**
   * Run one frame through the networks and draw it.
   * @param {HTMLVideoElement|VideoFrame|null} src  null: draw the last frame again (resize)
   * @param {number} vw  @param {number} vh  the frame's size
   * @returns {boolean|'busy'}  'busy': skipped, the previous frame is still on the GPU (a slow
   *   GPU would otherwise pile up work until the tab freezes); onIdle says when to try again
   */
  frame(src, vw, vh) {
    const d = this.device;
    if (!d || this.mode === 'off' || !vw || !vh) return false;
    if (this.busy) { this._skipped = true; return 'busy'; }
    const { w: cw, h: ch } = this._fit();
    // letterbox: the picture's box on the canvas
    const f = Math.min(cw / vw, ch / vh);
    const bw = Math.round(vw * f), bh = Math.round(vh * f);
    const bx = Math.floor((cw - bw) / 2), by = Math.floor((ch - bh) / 2);
    const key = `${this.mode}|${vw}x${vh}|${bw}x${bh}`;
    if (key !== this._key) {
      if (this._in) this._in.destroy();
      this._in = d.createTexture({
        size: [vw, vh], format: 'rgba8unorm',
        usage: GPUTextureUsage.TEXTURE_BINDING | GPUTextureUsage.COPY_DST | GPUTextureUsage.RENDER_ATTACHMENT,
      });
      this.chain = buildChain(this.A, this.mode, d, this._in, { width: vw, height: vh }, { width: bw, height: bh });
      this._bind = d.createBindGroup({
        layout: this.drawPipe.getBindGroupLayout(0),
        entries: [{ binding: 0, resource: this.chain.at(-1).getOutputTexture().createView() }, { binding: 1, resource: this.sampler }],
      });
      this._key = key;
      this._has = false;
      if (!src) return false;
    }
    if (src) {
      d.queue.copyExternalImageToTexture({ source: src }, { texture: this._in }, [vw, vh]);
      this._has = true;
    } else if (!this._has) return false;
    const enc = d.createCommandEncoder();
    for (const p of this.chain) p.pass(enc);
    const pass = enc.beginRenderPass({
      colorAttachments: [{ view: this.ctx.getCurrentTexture().createView(), clearValue: [0, 0, 0, 1], loadOp: 'clear', storeOp: 'store' }],
    });
    pass.setPipeline(this.drawPipe);
    pass.setBindGroup(0, this._bind);
    pass.setViewport(bx, by, bw, bh, 0, 1);
    pass.draw(3);
    pass.end();
    d.queue.submit([enc.finish()]);
    this.busy = true;
    const t0 = performance.now();
    d.queue.onSubmittedWorkDone().then(() => {
      const ms = performance.now() - t0;
      this.ms = this.ms ? this.ms * 0.8 + ms * 0.2 : ms;
      this.busy = false;
      if (this._skipped) { this._skipped = false; this.onIdle?.(); }
    }, () => { this.busy = false; });
    return true;
  }

  destroy() {
    try { this._in?.destroy(); } catch { /* gone */ }
    this._in = null; this.chain = null; this._key = '';
  }
}
