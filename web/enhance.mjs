// Picture enhancement in the browser, on WebGPU — nothing runs on the server:
//
// * Anime4K (MIT, github.com/bloc97/Anime4K) via the Anime4K-WebGPU port (MIT,
//   github.com/Anime4KWebBoost/Anime4K-WebGPU; vendor/anime4k-webgpu.min.mjs holds only the
//   networks used here): cleans up and upscales drawn animation.
// * Smooth motion: frames are drawn at the screen's refresh, not when the browser presents them;
//   a refresh that falls on a change of frame shows the two blended by how much of it each covers
//   (mpv's interpolation with tscale=oversample). 24 fps on a 60 Hz screen loses its 3:2 judder.
//   It needs the next frame before it's due, so the picture runs one frame (~40 ms) behind.
//
// Frames come from the <video> (server stream) or from the in-browser engine's decoded frames and
// are drawn letterboxed onto a canvas over the picture.

export const supported = () => typeof navigator !== 'undefined' && !!navigator.gpu;

// light: restore + 2× (M networks) · balanced: stronger restore (VL) + 2× (M) · quality: VL both, and a
// second 2× when the screen is much bigger than the video · off: none (smooth motion only)
function buildChain(A, mode, device, input, native, target) {
  const out = [];
  if (mode === 'off') return out;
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

const VS = `
struct V { @builtin(position) pos: vec4f, @location(0) uv: vec2f };
@vertex fn vs(@builtin(vertex_index) i: u32) -> V {
  var p = array<vec2f, 3>(vec2f(-1.0, -1.0), vec2f(3.0, -1.0), vec2f(-1.0, 3.0));
  var o: V;
  o.pos = vec4f(p[i], 0.0, 1.0);
  o.uv = vec2f((p[i].x + 1.0) * 0.5, 1.0 - (p[i].y + 1.0) * 0.5);
  return o;
}`;
// one texture, as is (to the canvas, or into the frame history)
const DRAW_WGSL = VS + `
@group(0) @binding(0) var tex: texture_2d<f32>;
@group(0) @binding(1) var smp: sampler;
@fragment fn fs(v: V) -> @location(0) vec4f {
  return vec4f(textureSample(tex, smp, v.uv).rgb, 1.0);
}`;
// two frames of the history, mixed: a = the one on screen, b = the next, w = b's share
const BLEND_WGSL = VS + `
@group(0) @binding(0) var ta: texture_2d<f32>;
@group(0) @binding(1) var tb: texture_2d<f32>;
@group(0) @binding(2) var smp: sampler;
@group(0) @binding(3) var<uniform> w: vec4f;
@fragment fn fs(v: V) -> @location(0) vec4f {
  return vec4f(mix(textureSample(ta, smp, v.uv).rgb, textureSample(tb, smp, v.uv).rgb, w.x), 1.0);
}`;
const HIST = 4; // frames kept for smooth motion

export class Enhancer {
  /** @param {HTMLCanvasElement} canvas  drawn over the picture, sized to its CSS box */
  constructor(canvas, base) {
    this.canvas = canvas;
    this.base = base;
    this.mode = 'off'; // Anime4K level
    this.smooth = false;
    this._key = '';
    this.busy = false; // a frame is still on the GPU: new ones are skipped, never queued
    this.ms = 0; // how long a frame takes on the GPU (smoothed)
    this.onIdle = null; // called when the GPU is free again after skipping frames
    this._frames = []; // smooth motion: [{i: history slot, t: when it's due (performance.now ms)}], oldest first
    this._period = 1000 / 60; // the screen's refresh, measured from tick()
    this._interval = 1000 / 24; // the video's frame interval, measured from frames' times
  }

  get active() { return this.mode !== 'off' || this.smooth; }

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
    const d = this.device;
    const pipe = (code, format) => {
      const module = d.createShaderModule({ code });
      return d.createRenderPipeline({
        layout: 'auto',
        vertex: { module, entryPoint: 'vs' },
        fragment: { module, entryPoint: 'fs', targets: [{ format }] },
        primitive: { topology: 'triangle-list' },
      });
    };
    this.drawPipe = pipe(DRAW_WGSL, this.format);
    this.histPipe = pipe(DRAW_WGSL, 'rgba16float');
    this.blendPipe = pipe(BLEND_WGSL, this.format);
    this.sampler = d.createSampler({ magFilter: 'linear', minFilter: 'linear' });
    this._w = d.createBuffer({ size: 16, usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST });
  }

  setMode(mode) {
    this.mode = mode;
    this._key = ''; // rebuild on the next frame
  }

  setSmooth(on) {
    this.smooth = !!on;
    this._key = '';
  }

  _fit() {
    const r = this.canvas.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const w = Math.max(2, Math.round(r.width * dpr)), h = Math.max(2, Math.round(r.height * dpr));
    if (this.canvas.width !== w || this.canvas.height !== h) { this.canvas.width = w; this.canvas.height = h; }
    return { w, h };
  }

  /** The picture's box on the canvas (letterboxed). */
  _box(vw, vh) {
    const { w: cw, h: ch } = this._fit();
    const f = Math.min(cw / vw, ch / vh);
    const bw = Math.round(vw * f), bh = Math.round(vh * f);
    return { bx: Math.floor((cw - bw) / 2), by: Math.floor((ch - bh) / 2), bw, bh };
  }

  _build(vw, vh, bw, bh) {
    const d = this.device;
    this.destroy(true);
    this._in = d.createTexture({
      size: [vw, vh], format: 'rgba8unorm',
      usage: GPUTextureUsage.TEXTURE_BINDING | GPUTextureUsage.COPY_DST | GPUTextureUsage.RENDER_ATTACHMENT,
    });
    this.chain = buildChain(this.A, this.mode, d, this._in, { width: vw, height: vh }, { width: bw, height: bh });
    const out = this.chain.length ? this.chain.at(-1).getOutputTexture() : this._in;
    const bind = (pipeline, tex) => d.createBindGroup({
      layout: pipeline.getBindGroupLayout(0),
      entries: [{ binding: 0, resource: tex.createView() }, { binding: 1, resource: this.sampler }],
    });
    this._bind = bind(this.drawPipe, out); // straight to the canvas
    this._hist = [];
    this._frames = [];
    this._shown = '';
    if (this.smooth) {
      for (let i = 0; i < HIST; i++) {
        this._hist.push(d.createTexture({
          size: [out.width, out.height], format: 'rgba16float',
          usage: GPUTextureUsage.TEXTURE_BINDING | GPUTextureUsage.RENDER_ATTACHMENT,
        }));
      }
      this._histBind = bind(this.histPipe, out); // the processed frame, into a history slot
    }
  }

  /**
   * Take one frame: through the networks, then onto the canvas — or, with smooth motion, into the
   * history for tick() to draw when it's due.
   * @param {HTMLVideoElement|VideoFrame|null} src  null: draw the last frame again (resize)
   * @param {number} vw  @param {number} vh  the frame's size
   * @param {number} [at]  when it's due on screen (performance.now ms; smooth motion)
   * @returns {boolean|'busy'}  'busy': skipped, the previous frame is still on the GPU (a slow
   *   GPU would otherwise pile up work until the tab freezes); onIdle says when to try again
   */
  frame(src, vw, vh, at) {
    const d = this.device;
    if (!d || !this.active || !vw || !vh) return false;
    if (this.busy) { this._skipped = true; return 'busy'; }
    const { bx, by, bw, bh } = this._box(vw, vh);
    // the networks' sizes depend on the screen; smooth motion alone doesn't (a resize keeps its history)
    const key = `${this.mode}|${this.smooth}|${vw}x${vh}` + (this.mode !== 'off' ? `|${bw}x${bh}` : '');
    if (key !== this._key) {
      // a new size or mode: start over (the history goes too — a resize mid-pan is a blip)
      this._build(vw, vh, bw, bh);
      this._key = key;
      this._has = false;
      if (!src) return false;
    }
    if (src) {
      d.queue.copyExternalImageToTexture({ source: src }, { texture: this._in }, [vw, vh]);
      this._has = true;
    } else if (!this._has) return false;
    if (this.smooth && !src) { this._shown = ''; return true; } // resize: tick() redraws
    const enc = d.createCommandEncoder();
    for (const p of this.chain) p.pass(enc);
    if (this.smooth) {
      // into the next history slot (the oldest one, when they're all used)
      const used = new Set(this._frames.map((f) => f.i));
      let slot = [...Array(HIST).keys()].find((i) => !used.has(i));
      if (slot === undefined) slot = this._frames.shift().i;
      const pass = enc.beginRenderPass({ colorAttachments: [{ view: this._hist[slot].createView(), loadOp: 'clear', clearValue: [0, 0, 0, 1], storeOp: 'store' }] });
      pass.setPipeline(this.histPipe);
      pass.setBindGroup(0, this._histBind);
      pass.draw(3);
      pass.end();
      const t = at ?? performance.now();
      const last = this._frames.at(-1);
      if (last && t > last.t) {
        const dt = Math.min(Math.max(t - last.t, 1000 / 120), 1000 / 10);
        this._interval = this._interval * 0.85 + dt * 0.15;
      }
      if (last && t <= last.t) this._frames = []; // a seek, or a new file: times start over
      this._frames.push({ i: slot, t });
    } else {
      const pass = enc.beginRenderPass({
        colorAttachments: [{ view: this.ctx.getCurrentTexture().createView(), clearValue: [0, 0, 0, 1], loadOp: 'clear', storeOp: 'store' }],
      });
      pass.setPipeline(this.drawPipe);
      pass.setBindGroup(0, this._bind);
      pass.setViewport(bx, by, bw, bh, 0, 1);
      pass.draw(3);
      pass.end();
    }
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

  /**
   * Smooth motion: draw what's due at this refresh. The picture runs one frame interval behind
   * (so the next frame is always in hand); the refresh covers [due - P/2, due + P/2], and when a
   * frame changes inside it the two are mixed by how much of it each covers.
   * @param {number} now  requestAnimationFrame's time
   * @returns {boolean} drew something
   */
  tick(now, vw, vh) {
    const d = this.device;
    if (!d || !this.smooth || !this._frames.length || !this._hist.length) return false;
    if (this._lastTick) {
      const dt = now - this._lastTick;
      if (dt > 4 && dt < 50) this._period = this._period * 0.9 + dt * 0.1;
    }
    this._lastTick = now;
    const P = this._period, due = now - this._interval;
    const lo = due - P / 2, hi = due + P / 2;
    const f = this._frames;
    // a = the last frame that's on at the start of this refresh; b = the one after it, if it starts inside
    let k = -1;
    for (let i = 0; i < f.length; i++) if (f[i].t <= lo) k = i;
    if (k < 0) k = 0; // nothing that old yet: the oldest we have
    const a = f[k], b = f[k + 1];
    let w = 0;
    if (b && b.t < hi) w = Math.min(1, Math.max(0, (hi - b.t) / P));
    // frames before `a` aren't needed any more
    if (k > 0) f.splice(0, k);
    const shown = `${a.i}|${b && w > 0 ? b.i : -1}|${w.toFixed(3)}`;
    if (shown === this._shown) return true; // the same picture as the last refresh (paused, or between changes)
    this._shown = shown;
    const { bx, by, bw, bh } = this._box(vw, vh);
    d.queue.writeBuffer(this._w, 0, new Float32Array([w, 0, 0, 0]));
    const bind = d.createBindGroup({
      layout: this.blendPipe.getBindGroupLayout(0),
      entries: [
        { binding: 0, resource: this._hist[a.i].createView() },
        { binding: 1, resource: this._hist[b && w > 0 ? b.i : a.i].createView() },
        { binding: 2, resource: this.sampler },
        { binding: 3, resource: { buffer: this._w } },
      ],
    });
    const enc = d.createCommandEncoder();
    const pass = enc.beginRenderPass({
      colorAttachments: [{ view: this.ctx.getCurrentTexture().createView(), clearValue: [0, 0, 0, 1], loadOp: 'clear', storeOp: 'store' }],
    });
    pass.setPipeline(this.blendPipe);
    pass.setBindGroup(0, bind);
    pass.setViewport(bx, by, bw, bh, 0, 1);
    pass.draw(3);
    pass.end();
    d.queue.submit([enc.finish()]);
    return true;
  }

  /** @param {boolean} [keepKey] */
  destroy(keepKey) {
    try { this._in?.destroy(); } catch { /* gone */ }
    for (const t of this._hist || []) { try { t.destroy(); } catch { /* gone */ } }
    this._in = null; this.chain = null; this._hist = []; this._frames = [];
    if (!keepKey) this._key = '';
  }
}
