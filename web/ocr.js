// Delos: reading picture subtitles (PGS / VobSub) with Tesseract in this browser, for a
// translation an admin started with "This browser" (subtr.go, the "browser" route). While the
// translate box is open this page asks the server for pictures (POST api/admin/subtr/browserwork),
// reads them and sends the words back. Tesseract itself comes from jsDelivr the first time.
(function () {
  'use strict';
  const TESS = 'https://cdn.jsdelivr.net/npm/tesseract.js@7/dist/tesseract.min.js';
  let running = false, gen = 0, workers = {}, onState = () => {};
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  let loading = null;
  function load() {
    if (window.Tesseract) return Promise.resolve();
    if (!loading) loading = new Promise((ok, bad) => {
      const s = document.createElement('script');
      s.src = TESS; s.async = true;
      s.onload = () => ok();
      s.onerror = () => { loading = null; bad(new Error("couldn't load Tesseract (cdn.jsdelivr.net)")); };
      document.head.appendChild(s);
    });
    return loading;
  }
  function worker(lang) {
    if (!workers[lang]) workers[lang] = window.Tesseract.createWorker(lang);
    return workers[lang];
  }
  async function loop(post, my) {
    let result = null;
    while (running && my === gen) {
      let r;
      try { r = await post(result); } catch (e) { onState('error', e.message || String(e)); await sleep(5000); continue; }
      result = null;
      const t = r && r.task;
      if (!t || my !== gen) continue;
      onState('reading', (t.images || []).length);
      try {
        await load();
        const w = await worker(t.lang || 'eng');
        const out = [];
        for (const img of t.images || []) {
          const { data } = await w.recognize('data:image/png;base64,' + img);
          out.push(String(data.text || '').trim());
        }
        result = { id: t.id, content: JSON.stringify(out) };
      } catch (e) {
        result = { id: t.id, error: e.message || String(e) };
      }
      onState('idle');
    }
  }
  window.DelosOCR = {
    // post(result) → the server's answer ({task} or {}); cb(state, detail) for the page
    start(post, cb) {
      if (cb) onState = cb;
      if (running) return;
      running = true;
      load().catch((e) => onState('error', e.message));
      loop(post, ++gen);
    },
    stop() {
      running = false; gen++;
      for (const k in workers) workers[k].then((w) => w.terminate()).catch(() => {});
      workers = {};
    },
    get running() { return running; },
  };
})();
