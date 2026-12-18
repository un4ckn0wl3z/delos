// Uploading in the browser (upload.go), shared by the web app's ⬆ Upload and Admin → Files.
// A file goes in parts of up to 16 MB, one after the other; a part that fails is sent again a few
// times, and a file sent again to the same place carries on from what arrived.
//
// window.DelosUpload.send(base, file, dir, {overwrite, onProgress(sent, size), signal}) → {path}
(() => {
  const api = async (base, path, opts = {}) => {
    const r = await fetch(base + 'api/' + path, {
      method: opts.method || 'GET', credentials: 'same-origin', signal: opts.signal,
      headers: opts.json ? { 'Content-Type': 'application/json' } : {},
      body: opts.json ? JSON.stringify(opts.json) : opts.body,
    });
    let d = null; try { d = await r.json(); } catch (_) {}
    if (!r.ok && !(r.status === 409 && d && d.have != null)) { const e = new Error((d && d.error) || r.status + ' ' + r.statusText); e.status = r.status; throw e; }
    return { status: r.status, d: d || {} };
  };
  const wait = (ms, signal) => new Promise((ok, no) => {
    const t = setTimeout(ok, ms);
    if (signal) signal.addEventListener('abort', () => { clearTimeout(t); no(new DOMException('cancelled', 'AbortError')); }, { once: true });
  });

  async function send(base, file, dir, o = {}) {
    const { d: st } = await api(base, 'upload/start', { method: 'POST', json: { dir, name: file.name, size: file.size, overwrite: !!o.overwrite }, signal: o.signal });
    const id = st.id, chunk = st.chunk || 16 << 20;
    let have = st.have || 0, fails = 0;
    if (o.onProgress) o.onProgress(have, file.size);
    try {
      while (have < file.size) {
        const part = file.slice(have, Math.min(file.size, have + chunk));
        try {
          const { d } = await api(base, `upload/chunk?id=${id}&off=${have}`, { method: 'PUT', body: part, signal: o.signal });
          have = d.have; fails = 0;
          if (o.onProgress) o.onProgress(have, file.size);
        } catch (e) {
          if (e.name === 'AbortError' || (e.status && e.status < 500 && e.status !== 408)) throw e;
          if (++fails > 8) throw e;
          await wait(Math.min(30000, 1000 * 2 ** fails), o.signal); // the line dropped: try that part again
        }
      }
      const { d } = await api(base, 'upload/finish', { method: 'POST', json: { id }, signal: o.signal });
      return d;
    } catch (e) {
      if (e.name === 'AbortError' && o.discard) api(base, 'upload/cancel', { method: 'POST', json: { id } }).catch(() => {});
      throw e;
    }
  }
  window.DelosUpload = { send };
})();
