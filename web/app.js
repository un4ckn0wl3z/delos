/*
 * Delos web app (formerly StreamMKV) — served by the Delos server at its own address
 * (no browser extension needed). Movies, TV, music, chat, downloads, player.
 * Small per-browser settings live in localStorage; sign-in is the server's
 * session cookie.
 */
(function () {
  'use strict';

  // per-browser storage (preferences, remembered track choices, …)
  const LS = 'smkv:';
  const lsGet = (k, d) => { try { const v = localStorage.getItem(LS + k); return v === null ? d : JSON.parse(v); } catch { return d; } };
  const lsSet = (k, v) => { try { localStorage.setItem(LS + k, JSON.stringify(v)); } catch { /* full / private mode */ } };
  const lsDel = (k) => { try { localStorage.removeItem(LS + k); } catch { /* ignore */ } };

  // installing as an app (PWA): the browser may say it can install before the UI exists — keep
  // its prompt (and keep it from showing its own mini-infobar: ours comes at a better moment)
  const PWA = { evt: null, changed: null };
  addEventListener('beforeinstallprompt', (e) => { e.preventDefault(); PWA.evt = e; if (PWA.changed) PWA.changed(); });
  addEventListener('appinstalled', () => { PWA.evt = null; lsSet('pwaInstalled', 1); if (PWA.changed) PWA.changed(); });

  // ---------------------------------------------------------------- settings
  const DEFAULTS = { engine: 'auto', audioLang: '', subLang: '', maxh: 1080 };
  const getSettings = () => Object.assign({}, DEFAULTS, lsGet('settings', {}));
  const saveSettings = (s) => lsSet('settings', s);
  const normBase = (u) => {
    try {
      const x = new URL(u);
      let p = x.pathname;
      if (!p.endsWith('/')) p += '/';
      return x.origin + p;
    } catch { return ''; }
  };

  // ---------------------------------------------------------------- settings modal
  function openSettings(onSaved) {
    if (document.getElementById('smkv-settings-host')) return;
    const s = getSettings();
    const host = document.createElement('div');
    host.id = 'smkv-settings-host';
    const root = host.attachShadow({ mode: 'open' });
    root.innerHTML = `
      <style>
        :host{all:initial}
        .bg{position:fixed;inset:0;background:rgba(0,0,0,.6);z-index:2147483647;display:grid;place-items:center;font:14px/1.4 system-ui,sans-serif}
        .box{background:#161a21;color:#d7dce4;border:1px solid #2a313c;border-radius:10px;padding:20px;width:min(420px,92vw);box-shadow:0 10px 40px rgba(0,0,0,.5)}
        h2{margin:0 0 14px;font-size:17px;color:#fff}
        label{display:block;margin:10px 0 4px;color:#8b95a5;font-size:12px;text-transform:uppercase;letter-spacing:.5px}
        input,select{width:100%;box-sizing:border-box;padding:8px 10px;background:#0d1015;color:#fff;border:1px solid #2a313c;border-radius:6px;font:inherit}
        input:focus{outline:none;border-color:#4a9eff}
        .hint{font-size:12px;color:#6b7482;margin-top:3px}
        .row{display:flex;gap:8px;margin-top:18px;justify-content:flex-end;flex-wrap:wrap}
        button{padding:8px 14px;border-radius:6px;border:1px solid #2a313c;background:#222833;color:#d7dce4;font:inherit;cursor:pointer}
        button.primary{background:#2b6fd6;border-color:#2b6fd6;color:#fff}
        .msg{color:#ff8080;font-size:13px;min-height:1em;margin-top:8px}
        label.ck{display:flex;gap:8px;align-items:center;text-transform:none;letter-spacing:0;font-size:13px;color:#d7dce4;margin-top:14px}
        label.ck input{width:auto}
      </style>
      <div class="bg"><form class="box">
        <h2>Settings</h2>
        <label>Playback</label><select name="engine">
          <option value="auto">In this browser when possible (original file, any audio track)</option>
          <option value="server">Always through the server (remux / transcode)</option></select>
        <div class="hint">In-browser playback decodes the original file here (AC-3, E-AC-3, DTS, TrueHD audio via WebAssembly) — the server only sends the file. It falls back to the server automatically.</div>
        ${window.isSecureContext ? '' : `<div class="hint" style="color:#f0c674">This page is plain http, so the browser doesn't allow it — open <a style="color:#7cc4ff" href="${'https://' + location.host + location.pathname}">the https address</a> (<a style="color:#7cc4ff" href="tls" target="_blank">help</a>).</div>`}
        <label>Preferred audio languages</label><input name="audioLang" placeholder="jpn,eng">
        <label>Preferred subtitle languages</label><input name="subLang" placeholder="tha,eng">
        <div class="hint">Comma-separated ISO codes, first match wins. Per-file choices are remembered.</div>
        <label>Max height when transcoding</label><input name="maxh" type="number" min="240" max="2160" step="1">
        <label class="ck"><input type="checkbox" name="splash"> Splash screen when Delos opens (if the server has one)</label>
        <div class="msg"></div>
        <div class="row">
          <button type="button" data-act="refresh" title="Rescan the server's libraries">⟳ Reload libraries</button>
          <button type="button" data-act="logout">${document.body.classList.contains('smkv-guest') ? 'Sign in' : 'Log out'}</button>
          <span style="flex:1"></span>
          <button type="button" data-act="cancel">Cancel</button>
          <button type="submit" class="primary">Save</button>
        </div>
      </form></div>`;
    const form = root.querySelector('form');
    for (const k of Object.keys(DEFAULTS)) form.elements[k].value = s[k] ?? '';
    form.elements.splash.checked = !lsGet('splashOff', false);
    const close = () => host.remove();
    const collect = () => {
      const n = {};
      for (const k of Object.keys(DEFAULTS)) n[k] = form.elements[k].value.trim();
      n.maxh = parseInt(n.maxh, 10) || 1080;
      saveSettings(n);
      lsSet('splashOff', !form.elements.splash.checked);
      return n;
    };
    form.addEventListener('submit', (e) => { e.preventDefault(); const n = collect(); if (n) { close(); onSaved && onSaved(n); } });
    root.querySelector('[data-act=cancel]').onclick = close;
    root.querySelector('[data-act=refresh]').onclick = () => { close(); document.getElementById('smkv-refresh')?.click(); };
    root.querySelector('[data-act=logout]').onclick = () => { close(); document.getElementById('smkv-logout')?.click(); };
    root.querySelector('.bg').addEventListener('mousedown', (e) => { if (e.target.classList.contains('bg')) close(); });
    document.documentElement.appendChild(host);
    form.elements.audioLang.focus();
  }

  // ================================================================= APP
  function bootApp() {
    const BASE = normBase(location.href.split(/[?#]/)[0]);
    document.getElementById('smkv-placeholder')?.remove();
    document.getElementById('smkv-boot')?.remove();

    // ------------------------------------------------------------ helpers
    const $ = (sel) => document.querySelector(sel);
    const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
    const fmtTime = (t) => {
      if (!isFinite(t) || t < 0) t = 0;
      t = Math.floor(t);
      const h = Math.floor(t / 3600), m = Math.floor((t % 3600) / 60), s = t % 60;
      return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s).padStart(2, '0');
    };
    const fmtSize = (b) => {
      const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0;
      while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
      return b.toFixed(i >= 3 ? 2 : 0) + ' ' + u[i];
    };
    const langMatch = (lang, prefs) => {
      lang = (lang || '').toLowerCase();
      if (!lang) return -1;
      const list = (prefs || '').toLowerCase().split(',').map((x) => x.trim()).filter(Boolean);
      return list.findIndex((p) => lang.startsWith(p) || p.startsWith(lang));
    };

    // ------------------------------------------------------------ DOM
    const style = document.createElement('style');
    style.textContent = CSS;
    document.head.appendChild(style);
    document.body.insertAdjacentHTML('beforeend', HTML);

    const video = $('#smkv-video'), player = $('#smkv-player'), subsEl = $('#smkv-subs');
    const seek = $('#smkv-seek'), timeEl = $('#smkv-time'), ppBtn = $('#smkv-pp');
    const selAudio = $('#smkv-audio'), selSub = $('#smkv-sub'), selV = $('#smkv-vmode'), selH = $('#smkv-maxh');

    // ------------------------------------------------------------ state
    const S = {
      files: [], file: null, info: null,
      offset: 0,              // stream start position (seconds into the movie)
      audio: 0, sub: null,    // sub: {idx, text}
      cues: [], subDelay: 0, lastCueKey: '',
      vmode: 'auto', forceTranscode: false, maxh: getSettings().maxh || 1080,
      loadSeq: 0, dragging: false, pendingTarget: null, pendingTimer: 0,
      engFile: null, engAudio: -1, browserFail: null, // in-browser engine state
      errCount: 0, lastSave: 0,
      subSize: +lsGet('subSize', 100) || 100, subPos: +lsGet('subPos', 0) || 0, // % size, % raise (kept across videos)
    };
    // `media` is what's playing: the <video> (server stream) or the in-browser engine
    let wp = null, media = video;
    const canvas = $('#smkv-canvas');
    const cur = () => (S.pendingTarget ?? (media === wp ? wp.currentTime : S.offset + (video.currentTime || 0)));

    // ------------------------------------------------------------ toast / spinner
    let toastTimer = 0;
    function toast(msg, ms = 3000, action) {
      const t = $('#smkv-toast');
      // in full screen only what's inside the full-screen element shows: go in there
      const fs = document.fullscreenElement;
      if (fs && !fs.contains(t)) { fs.appendChild(t); t.style.zIndex = '2147483647'; }
      else if (!fs && t.parentNode !== document.body) { document.body.appendChild(t); t.style.zIndex = ''; }
      t.innerHTML = esc(msg) + (action ? ` <button>${esc(action.label)}</button>` : '');
      if (action) t.querySelector('button').onclick = () => { action.fn(); t.classList.remove('show'); };
      t.classList.add('show');
      clearTimeout(toastTimer);
      if (ms) toastTimer = setTimeout(() => t.classList.remove('show'), ms);
    }
    const spinner = (on) => $('#smkv-spinner').classList.toggle('show', on);

    // ------------------------------------------------------------ auth + api
    async function doLogin(username, password) {
      const r = await fetch(new URL('api/login', BASE), {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      });
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
    }

    let loginPromise = null;
    function ensureLogin() {
      if (loginPromise) return loginPromise;
      loginPromise = (async () => {
        if ((await fetch(new URL('api/me', BASE), { credentials: 'same-origin' })).ok) return;
        await showLoginForm();
      })().finally(() => { loginPromise = null; });
      return loginPromise;
    }

    // the sign-in page's logo, motto, notice, app downloads and version — set in Admin → Settings (loginpage.go).
    // The downloads and version are also in "📲 Get the app" for people who are signed in.
    let appInfo = null;
    function fetchAppInfo() {
      if (!appInfo) appInfo = fetch(new URL('api/loginpage', BASE), { cache: 'no-cache' }).then((r) => r.ok ? r.json() : null).catch(() => null)
        .then((d) => { if (!d) appInfo = null; return d; });
      return appInfo;
    }
    function myPlatform() {
      const ua = navigator.userAgent;
      return /Android/i.test(ua) ? 'android' : /iPhone|iPad|iPod/i.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1) ? 'ios'
        : /Windows/i.test(ua) ? 'windows' : /Mac OS X|Macintosh/i.test(ua) ? 'macos' : /Linux|X11/i.test(ua) ? 'linux' : '';
    }
    // the download buttons, this device's platform first; with hints: a line under each
    function appButtons(d, hints) {
      const mine = myPlatform();
      return (d.downloads || []).slice().sort((a, b) => (b.id === mine) - (a.id === mine))
        .map((x) => `<a class="smkv-ldlb${x.id === mine ? ' mine' : ''}${hints ? ' wide' : ''}" href="${esc(x.url)}" target="_blank" rel="noopener" title="${esc(x.hint || '')}"><span>${esc(x.icon || '⬇')}</span>${hints
          ? `<span class="smkv-ldlt"><b>${esc(x.label)}${x.id === mine ? ' <i>this device</i>' : ''}</b><small>${esc(x.hint || '')}</small></span>` : esc(x.label)}</a>`).join('');
    }
    const appVersion = (d) => `Delos ${esc(/^\d/.test(d.version) ? 'v' + d.version : d.version || '')}${d.releases ? ` · <a href="${esc(d.releases)}" target="_blank" rel="noopener">all downloads</a>` : ''}`;

    function loadLoginPage() {
      return fetchAppInfo().then((d) => {
        if (!d) return;
        const box = $('#smkv-login');
        const logo = box.querySelector('.smkv-llogo');
        logo.src = new URL(d.logo || 'icon-192.png', BASE).href;
        logo.onerror = () => { logo.onerror = null; logo.src = new URL('icon-192.png', BASE).href; };
        box.querySelector('.smkv-lmotto').textContent = d.motto || '';
        const note = box.querySelector('.smkv-lnotice');
        note.hidden = !d.notice;
        // plain text: lines kept, web addresses made into links
        note.innerHTML = esc(d.notice || '').replace(/\bhttps?:\/\/[^\s<]+[^\s<.,;:!?)\]'"]/g, (u) => `<a href="${u}" target="_blank" rel="noopener noreferrer">${u}</a>`);
        box.querySelector('.smkv-ldl').hidden = !(d.downloads || []).length;
        box.querySelector('.smkv-ldlrow').innerHTML = appButtons(d, false);
        box.querySelector('.smkv-lver').innerHTML = appVersion(d);
      });
    }

    // 📲 Get the app (menu): Delos for the other devices — the same links as the sign-in page
    async function showGetApp() {
      appInfo = null; // the admin may have changed them
      const d = await fetchAppInfo();
      if (!d) return toast('Could not load the downloads — try again', 3000);
      detailModal(`<h2>📲 Get the app</h2><p class="smkv-dim2">Delos for your other devices — sign in there with the same account.</p>
        <div class="smkv-ldlrow smkv-ldlcol">${appButtons(d, true) || '<p class="smkv-dim2">No downloads are offered on this server.</p>'}</div>
        <div class="smkv-lver" style="margin-top:14px">${appVersion(d)}</div>`);
    }

    function showLoginForm() {
      loadLoginPage();
      return new Promise((resolve) => {
        const box = $('#smkv-login');
        const f = box.querySelector('form');
        document.getElementById('smkv-boot')?.remove();
        f.elements.username.value = lsGet('lastUser', '');
        f.elements.password.value = '';
        const stay = box.querySelector('.smkv-lstay');
        stay.hidden = !guest();
        stay.onclick = () => box.classList.remove('show');
        box.classList.add('show');
        f.elements[f.elements.username.value ? 'password' : 'username'].focus();
        f.onsubmit = async (e) => {
          e.preventDefault();
          const u = f.elements.username.value.trim(), p = f.elements.password.value;
          const msg = box.querySelector('.msg');
          msg.textContent = 'Signing in…';
          try {
            await doLogin(u, p);
            lsSet('lastUser', u);
            box.classList.remove('show');
            msg.textContent = '';
            resolve();
          } catch (err) { msg.textContent = err.message; }
        };
      });
    }

    // tells admins which app / version people use (the page's version = the server's when it loaded)
    const clientHdr = () => ({ 'X-Delos-Client': 'web/' + ((BR.me && BR.me.version) || '') });
    // TMDB pictures come from the server's own copy (tmdbimg.go), so they still show when TMDB is down
    const TMDB_IMG = 'https://image.tmdb.org/t/p/', OWN_IMG = new URL('api/img/', BASE).href;
    const tmdbLocal = (u) => typeof u !== 'string' ? u : u.startsWith(TMDB_IMG) ? OWN_IMG + u.slice(TMDB_IMG.length) : u.startsWith('api/img/ext/') ? OWN_IMG + u.slice(8) : u;
    // pictures typed into an edit come as "api/img/ext/…" (kept on the server too)
    const jsonOf = async (r) => {
      let t = await r.text();
      if (t.includes(TMDB_IMG)) t = t.replaceAll(TMDB_IMG, OWN_IMG);
      if (t.includes('"api/img/ext/')) t = t.replaceAll('"api/img/ext/', '"' + OWN_IMG + 'ext/');
      return JSON.parse(t);
    };
    // 426: the server turns away pages / apps older than its admin allows (minclient.go). This page
    // reports the server's version from when it loaded, so a new page is all it takes.
    function tooOld(r) {
      if (r.status !== 426) return;
      let last = 0;
      try { last = +sessionStorage.getItem('delos426') || 0; } catch (_) {}
      if (Date.now() - last > 60000) {
        try { sessionStorage.setItem('delos426', Date.now()); } catch (_) {}
        location.reload();
      }
    }
    async function api(path, params = {}, opts = {}, retried = false) {
      const u = new URL('api/' + path, BASE);
      for (const [k, v] of Object.entries(params)) u.searchParams.set(k, v);
      const r = await fetch(u, { credentials: 'same-origin', headers: clientHdr() });
      if (r.status === 401 && !retried) { await ensureLogin(); return api(path, params, opts, true); }
      tooOld(r);
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
      return opts.text ? r.text() : jsonOf(r);
    }

    async function apiPost(path, body, retried = false) {
      const r = await fetch(new URL('api/' + path, BASE), {
        method: 'POST', credentials: 'same-origin', keepalive: true,
        headers: Object.assign({ 'Content-Type': 'application/json' }, clientHdr()), body: JSON.stringify(body),
      });
      if (r.status === 401 && !retried) { await ensureLogin(); return apiPost(path, body, true); }
      tooOld(r);
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
      return jsonOf(r);
    }
    async function apiSend(method, path, body) {
      const r = await fetch(new URL('api/' + path, BASE), { method, credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
      return jsonOf(r);
    }
    // watch progress is stored on the server (shared with the app / other browsers);
    // GM storage is only a fallback
    const pushProgress = (body) => apiPost('progress', body).catch(() => {});

    // ------------------------------------------------------------ browse: data
    const BR = { libs: [], data: {}, me: null, ctx: null };
    const WL = { keys: new Set(), loaded: null }; // my watchlist (keys "lib/m/<id>" / "lib/s/<show>")
    const coverUrl = (key) => key ? new URL('api/cover/' + key, BASE).href : '';
    const rawUrl = (path) => { const u = new URL('api/raw', BASE); u.searchParams.set('path', path); return u.href; };
    const libType = (id) => (BR.libs.find((l) => l.id === id) || {}).type;
    const typeIcon = { movies: '🎬', tv: '📺', music: '🎵', videos: '📁' };

    async function loadLibs() {
      try { BR.libs = (await api('libraries')).libraries; }
      catch { // server < 1.4: one flat list
        BR.libs = [{ id: '_legacy', name: 'Files', type: 'videos', count: 0 }];
      }
      renderNav();
    }

    async function libData(id, force) {
      if (id === '_all') { // every music library the user can see, merged
        const ds = await Promise.all(BR.libs.filter((l) => l.type === 'music').map((l) => libData(l.id, force).catch(() => null)));
        const items = [], edits = {};
        ds.forEach((d) => { if (d) { items.push(...d.items); Object.assign(edits, d.edits || {}); } });
        return { items, edits };
      }
      if (!BR.data[id] || force) {
        if (id === '_legacy') {
          const files = (await api('list')).files;
          BR.data[id] = { items: files.map((f) => Object.assign({ added: f.mtime }, f)) };
        } else {
          BR.data[id] = await api('lib/' + encodeURIComponent(id));
        }
        BR.data[id].loaded = Date.now();
      }
      return BR.data[id];
    }

    function setItemPos(path, pos) {
      for (const d of Object.values(BR.data)) {
        const it = d.items && d.items.find((x) => x.path === path);
        if (it) { it.pos = pos; it.watched = Math.floor(Date.now() / 1000); }
      }
    }

    // Two separate sides: Videos (movies / TV / folders + the video player) and
    // Music (all music libraries merged + its own player).
    BR.mode = lsGet('mode', 'videos');
    const canDownload = () => !!(BR.me && (BR.me.admin || BR.me.downloader));
    // open house: not signed in, browsing and watching as the admin's guest account
    const guest = () => !!(BR.me && BR.me.guest);
    const signIn = () => showLoginForm().then(() => location.reload());
    const feat = (k) => !BR.me || !BR.me.features || BR.me.features[k] !== false; // older servers: everything on
    function modeOf(h) {
      if (/^#\/(downloads|ranking|party|u\/|watchlist)/.test(h)) return BR.mode;
      if (/^#\/(music|album|artist|playlist)(\/|$)/.test(h)) return 'music';
      const m = h.match(/^#\/lib\/([^/]+)/);
      if (m && libType(decodeURIComponent(m[1])) === 'music') return 'music';
      return 'videos';
    }
    // ---- install as an app: Android browsers hand us a prompt (beforeinstallprompt, kept above);
    // Safari on iPhone/iPad has none, so it gets the steps; in-app browsers (LINE, Facebook…) can't
    // install at all. The nudge comes on phones only, after some use, at most once a month.
    const isStandalone = () => matchMedia('(display-mode: standalone), (display-mode: fullscreen)').matches || navigator.standalone === true;
    const UA = navigator.userAgent;
    const isIOS = /iPad|iPhone|iPod/.test(UA) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
    const inAppBrowser = /FBAN|FBAV|FB_IAB|Instagram|Line\/|MicroMessenger|Twitter|TikTok|; wv\)/i.test(UA);
    const isPhone = () => matchMedia('(pointer: coarse)').matches && Math.min(screen.width, screen.height) < 820;
    /** How this browser installs: 'prompt' | 'ios' | 'ios-other' (Chrome… on iOS: Safari only) | 'inapp' | 'menu' | '' (can't / done). */
    function installWay() {
      if (isStandalone() || !window.isSecureContext) return '';
      if (PWA.evt) return 'prompt';
      if (!isPhone()) return ''; // desktop browsers show their own install button in the address bar
      if (inAppBrowser) return 'inapp';
      if (isIOS) return /CriOS|FxiOS|EdgiOS|OPiOS/.test(UA) ? 'ios-other' : 'ios';
      return /Firefox/.test(UA) ? 'menu' : ''; // Chrome & co. without a prompt: not installable yet (or already installed)
    }
    async function installApp() {
      hideInstallBar();
      const way = installWay();
      if (way === 'prompt') {
        const e = PWA.evt; PWA.evt = null;
        try {
          await e.prompt();
          const r = await e.userChoice;
          if (r && r.outcome === 'accepted') lsSet('pwaInstalled', 1);
          else lsSet('pwaSnooze', Date.now() + 30 * 864e5);
        } catch { /* the prompt can only be used once */ }
        renderNav();
        return;
      }
      const steps = {
        ios: `<ol class="smkv-isteps"><li>Tap <b>Share</b> <span class="smkv-ishare">⎙</span> in Safari's toolbar (bottom of the screen; top on iPad)</li><li>Scroll down, tap <b>Add to Home Screen</b></li><li>Tap <b>Add</b> — Delos is on your home screen, and opens full screen</li></ol>`,
        'ios-other': `<p>On iPhone and iPad only <b>Safari</b> can install web apps.</p><ol class="smkv-isteps"><li>Open <b>${esc(location.host)}</b> in Safari</li><li>Tap <b>Share</b> <span class="smkv-ishare">⎙</span>, then <b>Add to Home Screen</b></li></ol>`,
        inapp: `<p>This is a browser inside another app, which can't install apps.</p><ol class="smkv-isteps"><li>Open the menu (<b>⋮</b> or <b>…</b>) and choose <b>Open in browser</b> (Chrome or Safari)</li><li>There, tap <b>Install</b> when Delos offers it — or use the browser's menu: <b>Add to Home screen</b></li></ol>`,
        menu: `<ol class="smkv-isteps"><li>Open the browser menu (<b>⋮</b>)</li><li>Tap <b>Install</b> or <b>Add to Home screen</b></li></ol>`,
      }[way];
      if (!steps) return toast('Installing isn\'t available in this browser');
      detailModal(`<h2>📲 Install Delos</h2><p class="smkv-dim2">Full screen like an app, on your home screen — no address bar.</p>${steps}
        <div style="display:flex;justify-content:flex-end;margin-top:14px"><button class="smkv-primary" id="smkv-iok">OK</button></div>`,
        (root, close) => { root.querySelector('#smkv-iok').onclick = close; });
    }
    function hideInstallBar() { const b = $('#smkv-inst'); if (b) b.remove(); }
    /** The nudge: phones, not installed, not snoozed, not while a video plays. */
    function installNudge() {
      if (!isPhone() || $('#smkv-inst') || lsGet('pwaInstalled', 0) || Date.now() < +lsGet('pwaSnooze', 0)) return;
      if (document.body.classList.contains('smkv-watching')) return; // the player is open
      const way = installWay();
      if (!way) return;
      const bar = document.createElement('div');
      bar.id = 'smkv-inst';
      bar.innerHTML = `<img src="${esc(new URL('icon-192.png', BASE).href)}" alt="">
        <div><b>Install Delos</b><span>${way === 'inapp' ? 'Open in Chrome or Safari to install it' : 'Full screen like an app, from your home screen'}</span></div>
        <button class="smkv-primary" id="smkv-instgo">${way === 'prompt' ? 'Install' : 'How'}</button><button class="smkv-instx" aria-label="Not now">✕</button>`;
      document.body.appendChild(bar);
      bar.querySelector('#smkv-instgo').onclick = () => installApp();
      bar.querySelector('.smkv-instx').onclick = () => { lsSet('pwaSnooze', Date.now() + 30 * 864e5); hideInstallBar(); };
    }
    // after some use: the third page, or closing the player
    let installPages = 0;
    window.addEventListener('hashchange', () => { if (++installPages === 3) setTimeout(installNudge, 1500); });
    PWA.changed = () => { if (BR.me) renderNav(); if (isStandalone() || lsGet('pwaInstalled', 0)) hideInstallBar(); };

    function renderNav() {
      const cur = location.hash || '#/';
      const music = BR.mode === 'music';
      // "🏠 Home" → icon + text, so the folded sidebar can show just the icon
      const mini = document.body.classList.contains('smkv-side-mini');
      const lbl = (label) => { const i = label.indexOf(' '); return i > 0 ? `<span class="smkv-ni">${label.slice(0, i)}</span><span class="smkv-nt">${label.slice(i + 1)}</span>` : label; };
      const tip = (label, n) => mini ? ` title="${label.slice(label.indexOf(' ') + 1).replace(/<[^>]*>/g, '').replace(/"/g, '&quot;')}${n ? ' · ' + n : ''}"` : '';
      const a = (href, label, on, n) => `<a href="${href}" class="${on ? 'on' : ''}"${tip(label, n)}>${lbl(label)}${n ? `<span class="smkv-n">${n}</span>` : ''}</a>`;
      const musicCount = BR.libs.filter((l) => l.type === 'music').reduce((t, l) => t + (l.count || 0), 0);
      let html = `<div class="smkv-modes">${a('#/', '🎬 Videos', !music)}${a('#/music', '🎵 Music', music)}</div>`;
      // libraries: the server's own first, then each person's (mine first) in a fold-out group
      const libGroups = (list) => {
        const me = BR.me && BR.me.user;
        const link = (l) => a(`#/lib/${encodeURIComponent(l.id)}`, `${typeIcon[l.type] || '📁'} ${esc(l.name)}`, cur === '#/lib/' + encodeURIComponent(l.id) || cur.startsWith('#/lib/' + encodeURIComponent(l.id) + '/'), l.count);
        let h = list.filter((l) => !l.owner).map(link).join('');
        const owners = [...new Set(list.filter((l) => l.owner).map((l) => l.owner))].sort((x, y) => (x === me ? -1 : y === me ? 1 : x.localeCompare(y)));
        const open = lsGet('navOpen', {});
        const narrow = matchMedia('(max-width:820px)').matches;
        for (const o of owners) {
          const mine = list.filter((l) => l.owner === o);
          const here = mine.some((l) => cur.startsWith('#/lib/' + encodeURIComponent(l.id)));
          h += `<details class="smkv-ngrp" data-o="${esc(o)}" ${narrow || here || open[o] ? 'open' : ''}><summary${mini ? ` title="${o === me ? 'My libraries' : esc(o)}"` : ''}>${avatarHtml(o, 20)}<b class="smkv-gn">${o === me ? 'My libraries' : esc(o)}</b><span class="smkv-n">${mine.length}</span></summary>${mine.map(link).join('')}</details>`;
        }
        return h;
      };
      if (!music) {
        const vl = BR.libs.filter((l) => l.type !== 'music');
        html += a('#/', '🏠 Home', cur === '#/') + (vl.some((l) => l.owner) ? '<div class="smkv-navh">Libraries</div>' : '') + libGroups(vl);
      } else {
        const t = (cur.match(/^#\/music\/?([^/]*)/) || [])[1] || '';
        html += a('#/music', '🎧 Listen now', cur === '#/music' || cur === '#/music/')
          + a('#/music/albums', '💿 Albums', t === 'albums' || cur.startsWith('#/album/'))
          + a('#/music/artists', '🎤 Artists', t === 'artists' || cur.startsWith('#/artist/'))
          + a('#/music/genres', '🏷 Genres', t === 'genres')
          + a('#/music/songs', '🎵 Songs', t === 'songs', musicCount)
          + (guest() ? '' : a('#/music/playlists', '📃 Playlists', t === 'playlists' || cur.startsWith('#/playlist/')))
          + a('#/music/now', `▶ Now playing${A.cur ? '' : ''}`, t === 'now', A.queue.length || '');
        const ml = BR.libs.filter((l) => l.type === 'music');
        if (ml.length > 1 || ml.some((l) => l.owner)) html += '<div class="smkv-navh">Libraries</div>' + libGroups(ml);
      }
      if (!guest()) html += `<div class="smkv-navsep"></div>` + a('#/party', '🎉 Party', cur.startsWith('#/party')) + a('#/ranking', '🏆 Ranking', cur.startsWith('#/ranking'));
      if (BR.me && !guest()) html += a('#/watchlist', '⭐ Watchlist', cur.startsWith('#/watchlist'), WL.keys.size || '') + a('#/u/' + encodeURIComponent(BR.me.user), '👤 My profile', cur === '#/u/' + encodeURIComponent(BR.me.user));
      if (feat('requests') && BR.me) html += a('#/requests', '🙋 Requests', cur.startsWith('#/requests'), BR.rqOpen || '');
      if (canDownload()) html += a('#/downloads', '⬇ Downloads', cur.startsWith('#/downloads'));
      if (BR.me && BR.me.upload) html += a('#/upload', '⬆ Upload', cur.startsWith('#/upload'));
      if (BR.me && BR.me.discordInvite) html += `<a href="${esc(BR.me.discordInvite)}" target="_blank" rel="noopener"${tip('💬 Join our Discord')}>${lbl('💬 Join our Discord')}</a>`;
      if (BR.me && !guest()) html += `<a href="#" class="smkv-getapp"${tip('📲 Get the app')}>${lbl('📲 Get the app')}</a>`;
      if (installWay()) html += `<a href="#" class="smkv-installnav"${tip('📲 Install app')}>${lbl('📲 Install app')}</a>`;
      $('#smkv-nav').innerHTML = html;
      const inst = $('#smkv-nav .smkv-installnav'); if (inst) inst.onclick = (e) => { e.preventDefault(); installApp(); };
      const getApp = $('#smkv-nav .smkv-getapp'); if (getApp) getApp.onclick = (e) => { e.preventDefault(); showGetApp(); };
      $('#smkv-nav').querySelectorAll('details.smkv-ngrp').forEach((d) => d.ontoggle = () => {
        if (matchMedia('(max-width:820px)').matches) return;
        const o = lsGet('navOpen', {}); o[d.dataset.o] = d.open; lsSet('navOpen', o);
      });
      drawMini();
      mobileBits();
    }
    // ------------------------------------------------------------ phones: drawer, tabs, title
    // On narrow screens the sidebar is a drawer (☰, "More", or a swipe from the left edge) and
    // a tab bar sits at the bottom. The drawer takes a history entry, so Android's Back closes it.
    const narrowUI = () => matchMedia('(max-width:820px)').matches;
    let drawerGo = null; // a link tapped in the drawer: followed once its history entry is gone
    function drawer(on) {
      const open = document.body.classList.contains('smkv-drawer');
      if (on === open || (on && !narrowUI())) return;
      if (on) {
        document.body.classList.add('smkv-drawer');
        history.pushState({ smkvDrawer: 1 }, '');
      } else if (history.state && history.state.smkvDrawer) history.back(); // → popstate closes it
      else document.body.classList.remove('smkv-drawer');
    }
    window.addEventListener('popstate', () => {
      if (!document.body.classList.contains('smkv-drawer')) return;
      document.body.classList.remove('smkv-drawer');
      if (drawerGo != null) { const h = drawerGo; drawerGo = null; location.hash = h; }
    });
    function mobileBits() {
      const cur = location.hash || '#/';
      const t = cur === '#/' || cur === '#' ? 'home' : BR.mode === 'music' && modeOf(cur) === 'music' ? 'music'
        : cur.startsWith('#/watchlist') ? 'watchlist' : cur.startsWith('#/party') ? 'party' : '';
      document.querySelectorAll('#smkv-mtabs a').forEach((a) => a.classList.toggle('on', a.dataset.t === t));
      const on = [...document.querySelectorAll('#smkv-nav a.on')].find((a) => !a.closest('.smkv-modes'));
      const title = on ? (on.querySelector('.smkv-nt') || on).textContent.trim() : BR.mode === 'music' ? 'Music' : 'Delos';
      $('#smkv-mtitle').textContent = t === 'home' ? 'Delos' : title;
      const me = $('#smkv-mme');
      if (BR.me && !me.dataset.u) { me.dataset.u = BR.me.user; me.innerHTML = avatarHtml(BR.me.user, 30); }
    }
    $('#smkv-mmenu').onclick = () => drawer(true);
    $('#smkv-mme').onclick = () => drawer(true);
    $('#smkv-mmore').onclick = (e) => { e.preventDefault(); drawer(true); };
    $('#smkv-scrim').onclick = () => drawer(false);
    $('#smkv-mchat').onclick = () => toggleChat();
    $('#smkv-side').addEventListener('click', (e) => {
      const a = e.target.closest('a[href^="#"]');
      if (!a || !document.body.classList.contains('smkv-drawer')) return;
      e.preventDefault();
      const h = a.getAttribute('href');
      drawerGo = h === '#' ? null : h; // "#": a button (Get the app, Install) — its own click did the work
      drawer(false);
    });
    // swipe: from the left edge to open, leftwards on the drawer to close
    let sw = null;
    document.addEventListener('touchstart', (e) => {
      if (!narrowUI() || e.touches.length !== 1 || document.body.classList.contains('smkv-watching')) { sw = null; return; }
      const x = e.touches[0].clientX, open = document.body.classList.contains('smkv-drawer');
      sw = open || x < 22 ? { x, y: e.touches[0].clientY, open } : null;
    }, { passive: true });
    document.addEventListener('touchmove', (e) => {
      if (!sw) return;
      const dx = e.touches[0].clientX - sw.x, dy = e.touches[0].clientY - sw.y;
      if (Math.abs(dy) > Math.abs(dx)) { sw = null; return; }
      if (!sw.open && dx > 50) { sw = null; drawer(true); }
      else if (sw.open && dx < -50) { sw = null; drawer(false); }
    }, { passive: true });

    // music keeps playing while you browse videos: a small pill in the sidebar
    function drawMini() {
      const m = $('#smkv-mini');
      if (!m) return;
      const show = BR.mode !== 'music' && A.cur;
      m.hidden = !show;
      if (show) {
        m.querySelector('b').textContent = A.cur.title || A.cur.name;
        m.querySelector('div span').textContent = A.cur.artist || '';
        m.querySelector('button').textContent = A.el.paused ? '▶' : '❚❚';
      }
    }

    // ------------------------------------------------------------ browse: router
    const view = $('#smkv-view'), toolbar = $('#smkv-toolbar');
    let searchQ = '';
    function setToolbar(html, onSearch) {
      toolbar.innerHTML = `<input id="smkv-q" type="search" placeholder="Search…" value="${esc(searchQ)}" autocomplete="off">${html || ''}
        <button id="smkv-rawbtn" class="${lsGet('rawNames', false) ? 'on' : ''}" title="Show the original file names (and the TMDB match) under every title">📄 File names</button>`;
      $('#smkv-rawbtn').onclick = (e) => {
        const on = !lsGet('rawNames', false); lsSet('rawNames', on);
        document.body.classList.toggle('smkv-raw-on', on); e.currentTarget.classList.toggle('on', on);
      };
      const q = $('#smkv-q');
      q.oninput = () => { searchQ = q.value; onSearch && onSearch(); };
    }
    // ------------------------------------------------------------ pages for long lists
    // A list longer than a page shows one page at a time, with a pager above and below. The page
    // size is the viewer's choice (kept per kind of list: songs / posters); "All" = no pages.
    // The page is kept per list while you go into an album or a film and back, and goes back
    // to the first one when the search, sort or filter changes (sig).
    const LPG = {}, PAGE_SIZES = { songs: [50, 100, 200, 500], cards: [24, 48, 96, 192] };
    const pageSize = (kind) => { const v = +lsGet('pageSize:' + kind, kind === 'songs' ? 100 : 48); return v > 0 ? v : 0; };
    // {from, to, page, pages, size} of [total] items in list [key]
    function pageOf(key, kind, total, sig) {
      const size = pageSize(kind), pages = size ? Math.max(1, Math.ceil(total / size)) : 1;
      let st = LPG[key];
      if (!st || st.sig !== sig) st = LPG[key] = { p: 0, sig };
      st.p = Math.min(Math.max(0, st.p), pages - 1);
      const from = size ? st.p * size : 0;
      return { from, to: size ? Math.min(total, from + size) : total, page: st.p, pages, size, total, key, kind };
    }
    function pagerHtml(pg, where) {
      const sizes = PAGE_SIZES[pg.kind];
      if (pg.total <= sizes[0]) return '';
      const btn = (p, label, title, dis) => `<button data-lp="${p}" title="${title}"${dis ? ' disabled' : ''}>${label}</button>`;
      // a few page numbers around this one
      const nums = [];
      for (let p = Math.max(0, pg.page - 2); p <= Math.min(pg.pages - 1, pg.page + 2); p++) nums.push(p);
      return `<div class="smkv-pager smkv-lpg ${where}" data-pk="${esc(pg.key)}" data-kind="${pg.kind}">`
        + (pg.pages > 1 ? btn(0, '«', 'First page', pg.page === 0) + btn(pg.page - 1, '‹', 'Previous page', pg.page === 0)
          + nums.map((p) => `<button data-lp="${p}" class="${p === pg.page ? 'on' : ''}">${p + 1}</button>`).join('')
          + btn(pg.page + 1, '›', 'Next page', pg.page >= pg.pages - 1) + btn(pg.pages - 1, '»', `Last page (${pg.pages})`, pg.page >= pg.pages - 1) : '')
        + `<span class="smkv-pgn">${pg.from + 1}–${pg.to} of ${pg.total}</span>`
        + `<select data-pgsize title="How many on a page">${sizes.map((n) => `<option value="${n}"${n === pg.size ? ' selected' : ''}>${n} a page</option>`).join('')}<option value="0"${!pg.size ? ' selected' : ''}>All</option></select></div>`;
    }
    // pager buttons → redraw (keeps the place in the list in view)
    function bindPager(root, redraw) {
      root.querySelectorAll('.smkv-lpg').forEach((el) => {
        const key = el.dataset.pk, bottom = el.classList.contains('bottom');
        el.querySelectorAll('[data-lp]').forEach((b) => b.onclick = () => {
          LPG[key].p = +b.dataset.lp;
          // back up to the top of this list (just under the toolbar) once the new page is drawn — from the
          // pager at the bottom, or whenever the list's top is out of sight
          Promise.resolve(redraw()).then(() => requestAnimationFrame(() => {
            const top = [...view.querySelectorAll('.smkv-lpg.top')].find((x) => x.dataset.pk === key) || view;
            const under = toolbar.getBoundingClientRect().bottom + 6, dy = top.getBoundingClientRect().top - under;
            const box = view.closest('#smkv-browse'), sc = box && box.scrollHeight > box.clientHeight + 1 ? box : document.scrollingElement;
            if (bottom || dy < 0 || dy > innerHeight - under) sc.scrollBy(0, dy);
          })).catch(() => {});
        });
        el.querySelector('[data-pgsize]').onchange = (e) => {
          const kind = el.dataset.kind;
          const first = LPG[key].p * (pageSize(kind) || 0); // keep the first item shown on the new page
          lsSet('pageSize:' + kind, +e.target.value);
          LPG[key].p = +e.target.value ? Math.floor(first / +e.target.value) : 0;
          redraw();
        };
      });
    }
    const paged = (pg, html) => pagerHtml(pg, 'top') + html + pagerHtml(pg, 'bottom');
    // how many there are: "130 films" — "12 of 130 films" while searching or filtering
    const fmtN = (n) => Number(n || 0).toLocaleString();
    const countLine = (shown, total, one, many, extra) => `<div class="smkv-count">${shown !== total ? fmtN(shown) + ' of ' : ''}${fmtN(total)} ${total === 1 ? one : many}${extra ? ' · ' + extra : ''}</div>`;

    const matchQ = (...fields) => {
      const words = searchQ.toLowerCase().split(/\s+/).filter(Boolean);
      const hay = fields.filter(Boolean).join(' ').toLowerCase();
      return words.every((w) => hay.includes(w));
    };

    async function route() {
      BR.mode = modeOf(location.hash || '#/');
      lsSet('mode', BR.mode);
      document.body.classList.toggle('smkv-music-mode', BR.mode === 'music');
      document.body.classList.toggle('smkv-video-mode', BR.mode !== 'music');
      renderNav();
      const parts = (location.hash.replace(/^#\/?/, '') || '').split('/').map(decodeURIComponent);
      view.innerHTML = '<div class="smkv-dim">Loading…</div>';
      try {
        if (!parts[0]) return await homeView();
        if (parts[0] === 'music') {
          if (!parts[1]) return await musicHome();
          if (parts[1] === 'now') return nowView();
          if (parts[1] === 'playlists') return await playlistsView();
          return await musicView('_all', parts[1], parts[2]);
        }
        if (parts[0] === 'downloads') return await downloadsView();
        if (parts[0] === 'upload') return await uploadView(parts.slice(1).join('/'));
        if (parts[0] === 'ranking') return await rankingView(parts[1] || 'month');
        if (parts[0] === 'u') return await profileView(parts[1] || BR.me.user);
        if (parts[0] === 'watchlist') return await watchlistView();
        if (parts[0] === 'requests') return await requestsView();
        if (parts[0] === 'party') return await partyView();
        if (parts[0] === 'lib') {
          const t = libType(parts[1]);
          if (t === 'movies') return await moviesView(parts[1], parts[2] || '');
          if (t === 'tv') return await showsView(parts[1], parts[2] || '');
          if (t === 'music') return await musicView(parts[1], parts[2] || 'albums', parts[3]);
          return await filesView(parts[1]);
        }
        if (parts[0] === 'show') return await showView(parts[1], parts.slice(2).join('/'));
        if (parts[0] === 'album') return await albumView(parts[1], parts.slice(2).join('/'));
        if (parts[0] === 'playlist') return await playlistView(parts[1]);
        if (parts[0] === 'artist') return await artistView(parts[1], parts.slice(2).join('/'));
        if (parts[0] === 'open') return await openPath(parts.slice(1).join('/'));
        view.innerHTML = '<div class="smkv-dim">Not found</div>';
      } catch (e) {
        view.innerHTML = `<div class="smkv-dim">Error: ${esc(e.message)}</div>`;
      }
    }
    window.addEventListener('hashchange', () => { searchQ = ''; route(); });

    // a library changed on the server (an edit, a fixed match, new files, intro times): drop the copy
    // here and redraw the page in place — later if someone is watching, typing or has a box open
    const LC = { t: 0 };
    function libChanged(lib) {
      if (!BR.data[lib]) return; // never loaded here: nothing to do
      delete BR.data[lib];
      softRefresh();
    }
    function softRefresh() {
      clearTimeout(LC.t);
      const a = document.activeElement;
      const busy = document.hidden || document.body.classList.contains('smkv-watching') || document.body.classList.contains('smkv-drawer')
        || document.querySelector('#smkv-detail.show') || (a && a !== document.body && /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName));
      if (busy) { LC.t = setTimeout(softRefresh, 3000); return; }
      const box = $('#smkv-browse'), sc = document.scrollingElement || document.documentElement;
      const y1 = box ? box.scrollTop : 0, y2 = sc.scrollTop;
      route().then(() => { if (box) box.scrollTop = y1; sc.scrollTop = y2; });
    }

    // ---- pull to refresh (touch): an installed app has no reload button, and the phone layout's
    // scrolling box has the browser's own pull turned off. Pull down at the top → data again.
    (function pullToRefresh() {
      const box = $('#smkv-browse');
      if (!box || !matchMedia('(pointer: coarse)').matches) return;
      const ind = document.createElement('div');
      ind.id = 'smkv-ptr'; ind.innerHTML = '<span>↻</span>';
      document.body.appendChild(ind);
      const top = () => (getComputedStyle(box).overflowY === 'auto' ? box.scrollTop : (document.scrollingElement || document.documentElement).scrollTop);
      const blocked = () => document.body.classList.contains('smkv-watching') || document.body.classList.contains('smkv-drawer') || document.querySelector('#smkv-detail.show');
      let y0 = null, x0 = 0, d = 0, busy = false;
      const show = (px, ready) => {
        ind.style.transform = `translate(-50%, ${px - 50}px)`;
        ind.style.opacity = Math.min(1, px / 60);
        ind.firstChild.style.transform = `rotate(${px * 4}deg)`;
        ind.classList.toggle('ready', ready);
      };
      const reset = () => { y0 = null; d = 0; ind.classList.add('back'); show(0, false); setTimeout(() => ind.classList.remove('back'), 250); };
      box.addEventListener('touchstart', (e) => {
        if (busy || e.touches.length !== 1 || top() > 0 || blocked()) { y0 = null; return; }
        y0 = e.touches[0].clientY; x0 = e.touches[0].clientX; d = 0;
      }, { passive: true });
      box.addEventListener('touchmove', (e) => {
        if (y0 == null) return;
        const t = e.touches[0], dy = t.clientY - y0;
        if (dy <= 0 || top() > 0 || Math.abs(t.clientX - x0) > dy) { if (d) reset(); else y0 = null; return; } // scrolling, or a sideways swipe (rows)
        d = Math.min(110, dy * 0.5);
        show(d, d >= 70);
      }, { passive: true });
      box.addEventListener('touchend', async () => {
        if (y0 == null) return;
        if (d < 70) return reset();
        y0 = null; busy = true;
        ind.classList.add('spin'); show(70, true);
        try {
          await loadLibs();
          BR.data = {};
          WL.loaded = null;
          await route();
        } catch {}
        ind.classList.remove('spin'); busy = false; reset();
      });
      box.addEventListener('touchcancel', () => { if (y0 != null) reset(); });
    })();

    // ------------------------------------------------------------ browse: shared bits
    const progressBar = (it) => it.pos && it.duration ? `<div class="smkv-pbar"><i style="width:${Math.min(100, it.pos / it.duration * 100).toFixed(1)}%"></i></div>` : '';
    // the original file name(s) behind a title — shown when "📄 File names" is on, to check what TMDB / tags matched
    const rawNames = (items, extra) => {
      const names = [...new Set(items.map((i) => i.name))];
      return `<div class="smkv-raw" title="${esc(items.map((i) => i.path).join('\n'))}">${esc(names[0] || '')}${names.length > 1 ? ` <i>+${names.length - 1} more</i>` : ''}${extra ? `<br><i>${esc(extra)}</i>` : ''}</div>`;
    };
    const tmdbTag = (id) => id > 0 ? `TMDB #${id}` : 'not matched on TMDB';
    function posterCard(o) {
      return `<div class="smkv-card" data-k="${esc(o.key)}">
        <div class="smkv-poster${o.square ? ' sq' : ''}${o.wide ? ' wide' : ''}">${o.img ? `<img loading="lazy" src="${esc(o.img)}" alt="">` : `<span>${esc(o.title)}</span>`}${o.badge ? `<em>${esc(o.badge)}</em>` : ''}${o.bar || ''}${o.done ? `<i class="smkv-done" title="${esc(o.done === true ? 'Watched' : o.done)}">✓</i>` : ''}${o.x ? `<button class="smkv-cx" title="${esc(o.x)}" aria-label="${esc(o.x)}">✕</button>` : ''}</div>
        <div class="smkv-ct">${esc(o.title)}</div><div class="smkv-cs">${esc(o.sub || '')}</div>${o.raw || ''}</div>`;
    }
    function bindCards(root, fn) {
      root.querySelectorAll('.smkv-card').forEach((c) => c.onclick = () => fn(c.dataset.k));
    }
    const genreOptions = (genres, cur) => `<select id="smkv-genre"><option value="">All genres</option>${
      [...genres].sort().map((g) => `<option ${g === cur ? 'selected' : ''}>${esc(g)}</option>`).join('')}</select>`;

    // what to show for one video item (movie / episode / file)
    function itemLabel(it, d) {
      if (it.movieId && d && d.movies && d.movies[it.movieId]) return d.movies[it.movieId].title;
      if (it.show && d && d.shows && d.shows[it.show]) {
        const sh = d.shows[it.show];
        return `${sh.title} · S${String(it.season).padStart(2, '0')}E${String(it.episode).padStart(2, '0')}${it.episodeTitle ? ' · ' + it.episodeTitle : ''}`;
      }
      return it.title || it.name;
    }

    // ------------------------------------------------------------ home
    async function homeView() {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      const videoLibs = BR.libs.filter((l) => l.type !== 'music');
      const all = await Promise.all(videoLibs.map((l) => libData(l.id).then((d) => ({ l, d })).catch(() => null)));
      let html = '';
      const cont = [];
      for (const x of all.filter(Boolean)) {
        if (x.l.type === 'music') continue;
        for (const it of x.d.items) if (it.pos > 0) cont.push({ it, x });
      }
      cont.sort((a, b) => (b.it.watched || 0) - (a.it.watched || 0));
      if (cont.length) {
        html += `<h3 class="smkv-h">Continue watching <a href="#" id="smkv-contclr" class="smkv-hx">Clear all</a></h3><div class="smkv-row" id="smkv-cont">${cont.slice(0, 20).map(({ it, x }) => {
          const m = it.movieId && x.d.movies ? x.d.movies[it.movieId] : null;
          const sh = it.show && x.d.shows ? x.d.shows[it.show] : null;
          return posterCard({ key: 'p:' + it.path, title: m ? m.title : sh ? sh.title : (it.title || it.name),
            sub: sh ? `S${it.season}E${it.episode} · ${fmtTime(it.pos)}` : fmtTime(it.pos), img: (sh && it.still) || (m && m.backdrop) || (sh && sh.backdrop) || '', bar: progressBar(it), wide: true,
            x: 'Remove from Continue watching' });
        }).join('')}</div>`;
      }
      for (const x of all.filter(Boolean)) {
        const items = [...x.d.items].sort((a, b) => b.added - a.added);
        let cards = '';
        const showCard = (it) => { const sh = (x.d.shows || {})[it.show] || {}; return posterCard({ key: 's:' + x.l.id + ':' + it.show, title: sh.title || it.title, sub: 'New episodes', img: sh.poster }); };
        if (x.l.type === 'movies' || (x.l.type === 'videos' && items.some((it) => it.show))) {
          const seen = new Set();
          cards = items.filter((it) => { const k = it.show ? 's' + it.show : it.movieId || it.path; if (seen.has(k)) return false; seen.add(k); return true; }).slice(0, 16)
            .map((it) => {
              if (it.show) return showCard(it);
              if (x.l.type === 'videos') return posterCard({ key: 'f:' + it.path, title: it.name, sub: it.dir || '', img: '' });
              const m = it.movieId ? x.d.movies[it.movieId] : null; return posterCard({ key: 'm:' + x.l.id + ':' + (it.movieId || it.path), title: m ? m.title : it.title, sub: String((m && m.year) || it.year || ''), img: m && m.poster });
            }).join('');
        } else if (x.l.type === 'tv') {
          const seen = new Set();
          cards = items.filter((it) => { if (seen.has(it.show)) return false; seen.add(it.show); return true; }).slice(0, 16)
            .map((it) => { const sh = x.d.shows[it.show] || {}; return posterCard({ key: 's:' + x.l.id + ':' + it.show, title: sh.title || it.title, sub: 'New episodes', img: sh.poster }); }).join('');
        } else if (x.l.type === 'music') {
          const seen = new Set();
          cards = items.filter((it) => { const k = albumKey(it); if (seen.has(k)) return false; seen.add(k); return true; }).slice(0, 16)
            .map((it) => posterCard({ key: 'a:' + x.l.id + ':' + albumKey(it), title: it.album || '(no album)', sub: it.albumArtist || it.artist, img: coverUrl(it.cover), square: true })).join('');
        } else {
          cards = items.slice(0, 16).map((it) => posterCard({ key: 'f:' + it.path, title: it.name, sub: it.dir || '', img: '' })).join('');
        }
        if (cards) html += `<h3 class="smkv-h">Recently added · <a href="#/lib/${encodeURIComponent(x.l.id)}">${esc(x.l.name)}</a>${x.l.owner ? `<small class="smkv-own">${x.l.owner === BR.me.user ? 'your library' : 'from ' + esc(x.l.owner)}</small>` : ''}</h3><div class="smkv-row">${cards}</div>`;
      }
      view.innerHTML = html || `<div class="smkv-dim">${videoLibs.length ? 'Nothing here yet.' : 'No libraries yet — an admin can add them in the dashboard.'}</div>`;
      // ✕ on a card / Clear all: drop from Continue watching (the position goes; Undo puts it back)
      const contItems = new Map(cont.map(({ it }) => ['p:' + it.path, it]));
      function dropCont(keys) {
        const was = keys.map((k) => contItems.get(k)).filter(Boolean).map((it) => ({ it, pos: it.pos, ls: lsGet('pos:' + it.path, 0) }));
        const put = (it, pos) => { setItemPos(it.path, pos); pushProgress({ path: it.path, pos, duration: it.duration || 0 }); };
        for (const { it } of was) { put(it, 0); lsDel('pos:' + it.path); }
        const gone = new Set(keys);
        view.querySelectorAll('#smkv-cont .smkv-card').forEach((c) => { if (gone.has(c.dataset.k)) c.remove(); });
        const row = view.querySelector('#smkv-cont');
        if (row && !row.querySelector('.smkv-card')) {
          const h = view.querySelector('#smkv-contclr'); if (h && h.closest('h3')) h.closest('h3').remove();
          row.remove();
        }
        toast(was.length > 1 ? `Cleared Continue watching (${was.length})` : 'Removed from Continue watching', 6000, {
          label: 'Undo', fn: () => { for (const w of was) { put(w.it, w.pos); if (w.ls) lsSet('pos:' + w.it.path, w.ls); } if (!location.hash || location.hash === '#/') route(); },
        });
      }
      view.querySelectorAll('#smkv-cont .smkv-cx').forEach((b) => b.onclick = (e) => { e.stopPropagation(); dropCont([b.closest('.smkv-card').dataset.k]); });
      const clr = view.querySelector('#smkv-contclr');
      if (clr) clr.onclick = (e) => { e.preventDefault(); dropCont([...view.querySelectorAll('#smkv-cont .smkv-card')].map((c) => c.dataset.k)); };
      bindCards(view, (k) => {
        const [kind, lib, ...rest] = k.split(':');
        const id = rest.join(':');
        if (kind === 'm') return movieDetail(lib, id);
        if (kind === 's') return (location.hash = `#/show/${encodeURIComponent(lib)}/${encodeURIComponent(id)}`);
        if (kind === 'a') return (location.hash = `#/album/${encodeURIComponent(lib)}/${encodeURIComponent(id)}`);
        if (kind === 'f' || kind === 'p') return playVideo(lib + (id ? ':' + id : ''));
      });
    }

    // ------------------------------------------------------------ movies
    // ---- series (TV libraries, and S01E02 files found in movie / plain-folder libraries)
    const epNums = (e) => { const out = []; for (let n = e.episode; n <= Math.max(e.episode, e.episodeEnd || 0); n++) out.push(n); return out; };
    const epLabel = (e) => e.episode ? (e.episodeEnd > e.episode ? `E${e.episode}–${e.episodeEnd}` : 'E' + e.episode) : '';
    // job boxes redraw every second or two: the Log stays open or shut as the admin left it (null: not drawn yet),
    // and before the lines are counted the box says which step it's on (listening, characters…), from the log
    const logOpen = (box) => { const d = box && box.querySelector('details.log'); return d ? d.open : null; };
    const stepOf = (j) => { const l = (j.log || []).slice(-1)[0] || ''; return /^\s/.test(l) ? ' · ' + esc(l.trim()) : ''; };
    const epName = (e) => e.episode ? (e.season ? 'S' + String(e.season).padStart(2, '0') : '') + epLabel(e).replace(/E(\d+)/g, (m, n) => 'E' + n.padStart(2, '0')) : (e.name || e.path.split('/').pop());
    // episodes not on the server: from TMDB's season list when matched, otherwise the gaps before the last one we have
    function missingEps(d, sh, eps, season) {
      if (!season) return [];
      const have = new Set(eps.filter((e) => e.season === season).flatMap(epNums));
      const meta = sh && sh.tmdbId && d.seasons ? d.seasons[sh.tmdbId + '/' + season] : null;
      const today = new Date().toISOString().slice(0, 10);
      if (meta && Object.keys(meta).length) {
        return Object.entries(meta).map(([n, m]) => ({ episode: +n, meta: m, future: !!(m.aired && m.aired > today) }))
          .filter((x) => x.episode > 0 && !have.has(x.episode)).sort((a, b) => a.episode - b.episode);
      }
      const out = [];
      for (let n = 1; n < Math.max(0, ...have); n++) if (!have.has(n)) out.push({ episode: n, meta: null, future: false });
      return out;
    }
    function missingCount(d, sh, eps) {
      return [...new Set(eps.map((e) => e.season))].reduce((t, s) => t + missingEps(d, sh, eps, s).filter((x) => !x.future).length, 0);
    }
    function seriesOfLib(d) {
      const shows = new Map();
      for (const it of d.items) {
        if (!it.show) continue;
        if (!shows.has(it.show)) shows.set(it.show, { key: it.show, meta: (d.shows || {})[it.show] || { title: it.title }, eps: [] });
        shows.get(it.show).eps.push(it);
      }
      return shows;
    }
    const seriesCard = (d, s) => {
      const miss = missingCount(d, s.meta, s.eps);
      const seen = s.eps.filter((e) => e.done).length, all = seen === s.eps.length;
      return posterCard({ key: s.key, title: s.meta.title, img: s.meta.poster, badge: miss ? `${miss} missing` : '', done: all ? 'All watched' : false,
        sub: `${seen && !all ? `${seen}/${s.eps.length} watched` : `${s.eps.length} file${s.eps.length > 1 ? 's' : ''}`}${s.meta.year ? ' · ' + s.meta.year : ''}`, raw: rawNames(s.eps, tmdbTag(s.meta.tmdbId || 0)) });
    };
    // the "Series" row on top of a movie / plain-folder library
    // sel (pick mode): picked series are 'show:<key>' in it
    function seriesRow(lib, d, genre, sel = null) {
      const list = [...seriesOfLib(d).values()].filter((s) => (!genre || (s.meta.genres || []).includes(genre)) && matchQ(s.meta.title, s.meta.originalTitle, ...s.eps.map((e) => e.name)))
        .sort((a, b) => Math.max(...b.eps.map((e) => e.added)) - Math.max(...a.eps.map((e) => e.added)));
      const card = (s) => sel ? `<div class="smkv-pickwrap${sel.has('show:' + s.key) ? ' picked' : ''}">${seriesCard(d, s)}</div>` : seriesCard(d, s);
      return list.length ? `<h3 class="smkv-h">📺 Series</h3><div class="smkv-grid smkv-series">${list.map(card).join('')}</div>` : '';
    }
    // a series card opens the show — or, picking, picks / unpicks all its files (to group two
    // folders of one show, say)
    const bindSeries = (lib, sel = null, redraw = null) => view.querySelectorAll('.smkv-series .smkv-card').forEach((c) => c.onclick = (e) => {
      e.stopPropagation();
      if (!sel) { location.hash = `#/show/${encodeURIComponent(lib)}/${encodeURIComponent(c.dataset.k)}`; return; }
      const k = 'show:' + c.dataset.k;
      if (sel.has(k)) sel.delete(k); else sel.add(k);
      redraw();
    });
    /** The files of picked series ('show:<key>' in sel). */
    const pickedEps = (d, sel) => [...sel].filter((k) => k.startsWith('show:')).flatMap((k) => (seriesOfLib(d).get(k.slice(5)) || { eps: [] }).eps);

    // ---- pick several files → one series
    const selBar = (n) => `<div id="smkv-selbar"><span>${n ? `<b>${n}</b> file${n > 1 ? 's' : ''} picked` : 'Tap files or series to pick them'}</span>
      <button class="smkv-primary" data-s="group" ${n ? '' : 'disabled'}>📺 Group as series…</button><button data-s="clear" ${n ? '' : 'disabled'}>Clear</button><button data-s="done">Done</button></div>`;
    function bindSelBar(lib, d, picked, clear, done) {
      const bar = $('#smkv-selbar');
      bar.querySelector('[data-s=clear]').onclick = clear;
      bar.querySelector('[data-s=done]').onclick = done;
      bar.querySelector('[data-s=group]').onclick = () => groupSeriesDialog(lib, d, picked());
    }
    const natural = (a, b) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' });
    function groupSeriesDialog(lib, d, items) {
      if (!items.length) return;
      const picked = [...items], byName = [...items].sort((a, b) => natural(a.name, b.name));
      const order = () => root0.querySelector('#smkv-gsf').num.value === 'name' ? byName : picked;
      let root0 = null;
      const existing = [...seriesOfLib(d).values()].map((s) => s.meta.title).filter(Boolean);
      const guess = items.find((i) => i.show)?.title || (seriesOf(items[0].name) || {}).title || '';
      const preview = (root) => {
        const f = root.querySelector('#smkv-gsf'), start = Math.max(1, parseInt(f.start.value, 10) || 1), keep = f.num.value === 'keep';
        f.start.style.visibility = keep ? 'hidden' : '';
        root.querySelector('#smkv-gsp').innerHTML = order().map((it, i) => `<div><b>S${keep && it.season ? it.season : f.season.value || 1}E${keep && it.episode ? it.episode : start + i}</b> ← ${esc(it.name)}</div>`).join('');
      };
      detailModal(`<h2>Group as series</h2><div class="smkv-dim2">${items.length} file${items.length > 1 ? 's' : ''} → one series. You can undo it per episode with ✎ → “Reset to automatic”.</div>
        <form id="smkv-gsf" style="display:grid;grid-template-columns:auto 1fr;gap:8px 12px;align-items:center;margin-top:12px">
          <label>Series</label><input class="smkv-inp" name="title" list="smkv-gsl" value="${esc(guess)}" placeholder="Series title (pick one to add to it)" required autocomplete="off">
          <datalist id="smkv-gsl">${existing.map((t) => `<option value="${esc(t)}">`).join('')}</datalist>
          <label>Season</label><input class="smkv-inp" name="season" type="number" min="0" value="${items[0].season || 1}" style="width:90px" title="Keeping the numbers found in the names keeps each file's own season: this is for the files without one">
          <label>Episodes</label><div><select class="smkv-inp" name="num" style="width:auto">
            <option value="picked">Number them in the order I picked them, from</option><option value="name">Number them in name order, from</option>${items.every((i) => i.episode) ? '<option value="keep" selected>Keep the numbers found in the names</option>' : ''}</select>
            <input class="smkv-inp" name="start" type="number" min="1" value="1" style="width:70px;margin-left:6px"></div>
        </form>
        <div id="smkv-gsp" class="smkv-dim2" style="margin-top:12px;max-height:220px;overflow:auto;font-size:12.5px;line-height:1.6"></div>
        <div style="display:flex;gap:8px;justify-content:flex-end;margin-top:14px"><button class="smkv-btn2" id="smkv-gsno">Cancel</button><button class="smkv-primary" id="smkv-gsok">📺 Group</button></div>`,
        (root, close) => {
          root0 = root;
          const f = root.querySelector('#smkv-gsf');
          f.oninput = () => preview(root); preview(root);
          root.querySelector('#smkv-gsno').onclick = close;
          root.querySelector('#smkv-gsok').onclick = async () => {
            const title = f.title.value.trim();
            if (!title) return toast('Name the series');
            const start = Math.max(1, parseInt(f.start.value, 10) || 1), keep = f.num.value === 'keep', season = String(parseInt(f.season.value, 10) || 0);
            const ok = root.querySelector('#smkv-gsok'); ok.disabled = true;
            try {
              for (const [i, it] of order().entries()) {
                ok.textContent = `${i + 1} / ${items.length}…`;
                // keeping the numbers keeps each file's season too (a season 1 and a season 2 folder)
                const fields = Object.assign({}, (d.edits || {})[it.path] || {}, { showTitle: title, season: keep && it.season ? String(it.season) : season, episode: String(keep && it.episode ? it.episode : start + i) });
                await apiPost('meta/edit', { lib: it.path.split('/')[0], key: it.path, fields });
              }
              close(); reloadAfterEdit(lib, `Grouped ${items.length} file${items.length > 1 ? 's' : ''} into “${title}”`);
            } catch (x) { toast(x.message, 5000); ok.disabled = false; ok.textContent = '📺 Group'; }
          };
        });
    }

    async function moviesView(lib, genre) {
      const d = await libData(lib);
      const groups = new Map(); // movieId|path → {meta, items}
      for (const it of d.items) {
        if (it.show) continue; // an episode: in the Series row
        const k = it.movieId ? 'id' + it.movieId : it.path;
        if (!groups.has(k)) groups.set(k, { key: it.movieId || it.path, meta: it.movieId ? d.movies[it.movieId] : null, items: [] });
        groups.get(k).items.push(it);
      }
      const genres = new Set();
      groups.forEach((g) => (g.meta?.genres || []).forEach((x) => genres.add(x)));
      const sortSel = lsGet('sort:' + lib, 'added');
      setToolbar(`${genreOptions(genres, genre)}<select id="smkv-sort">
          <option value="added">Recently added</option><option value="title">Title</option><option value="year">Year</option><option value="rating">Rating</option></select>
          ${canEditLib(lib) ? '<button id="smkv-selbtn" title="Pick several movies / files, then group them into a series">☑ Select</button>' : ''}`, draw);
      let sel = null; // Set of picked group keys while selecting
      const sb = $('#smkv-selbtn');
      if (sb) sb.onclick = () => { sel = sel ? null : new Set(); sb.classList.toggle('on', !!sel); sb.textContent = sel ? '✕ Done' : '☑ Select'; draw(); };
      $('#smkv-sort').value = sortSel;
      $('#smkv-genre').onchange = (e) => (location.hash = `#/lib/${encodeURIComponent(lib)}/${encodeURIComponent(e.target.value)}`);
      $('#smkv-sort').onchange = (e) => { lsSet('sort:' + lib, e.target.value); draw(); };
      function draw() {
        const sort = $('#smkv-sort').value;
        let list = [...groups.values()].filter((g) => (!genre || (g.meta?.genres || []).includes(genre)) &&
          matchQ(g.meta?.title, g.meta?.originalTitle, g.items[0].title, g.items[0].name, String(g.meta?.year || g.items[0].year || ''), (g.meta?.cast || []).map((c) => c.name).join(' '), g.meta?.director));
        const title = (g) => (g.meta?.title || g.items[0].title || '').toLowerCase();
        const cmp = {
          added: (a, b) => Math.max(...b.items.map((i) => i.added)) - Math.max(...a.items.map((i) => i.added)),
          title: (a, b) => title(a).localeCompare(title(b)),
          year: (a, b) => (b.meta?.year || b.items[0].year || 0) - (a.meta?.year || a.items[0].year || 0),
          rating: (a, b) => (b.meta?.rating || 0) - (a.meta?.rating || 0),
        }[sort];
        list.sort(cmp);
        const series = seriesRow(lib, d, genre, sel);
        const pg = pageOf(`movies:${lib}:${genre || ''}`, 'cards', list.length, searchQ + '|' + sort);
        const nSeries = seriesOfLib(d).size;
        view.innerHTML = countLine(list.length, groups.size, 'film', 'films', nSeries ? `${fmtN(nSeries)} series` : '') + series + (series && list.length ? '<h3 class="smkv-h">🎬 Movies</h3>' : '') + (list.length ? pagerHtml(pg, 'top') + `<div class="smkv-grid smkv-movies">${list.slice(pg.from, pg.to).map((g) => {
          const it = g.items.find((i) => i.pos) || g.items[0];
          return (sel ? `<div class="smkv-pickwrap${sel.has(String(g.key)) ? ' picked' : ''}">` : '') + posterCard({ key: String(g.key), title: g.meta?.title || it.title || it.name, sub: [g.meta?.year || it.year, g.meta?.rating ? '★ ' + g.meta.rating.toFixed(1) : ''].filter(Boolean).join(' · '),
            img: g.meta?.poster, bar: progressBar(it), done: (g.items.find((i) => i.done) || {}).done ? doneWhen(g.items.find((i) => i.done).done) : false,
            badge: g.items.length > 1 ? g.items.length + ' versions' : '', raw: rawNames(g.items, tmdbTag(g.meta?.id || 0)) }) + (sel ? '</div>' : '');
        }).join('')}</div>` + pagerHtml(pg, 'bottom') : series ? '' : '<div class="smkv-dim">No movies</div>') + (sel ? selBar([...groups.values()].filter((g) => sel.has(String(g.key))).reduce((n, g) => n + g.items.length, 0) + pickedEps(d, sel).length) : '');
        view.querySelectorAll('.smkv-movies .smkv-card').forEach((c) => c.onclick = () => {
          if (!sel) return movieDetail(lib, c.dataset.k);
          if (sel.has(c.dataset.k)) sel.delete(c.dataset.k); else sel.add(c.dataset.k);
          draw();
        });
        if (sel) bindSelBar(lib, d, () => [...[...sel].flatMap((k) => ([...groups.values()].find((g) => String(g.key) === k) || { items: [] }).items), ...pickedEps(d, sel)], () => { sel.clear(); draw(); }, () => sb.click());
        bindSeries(lib, sel, draw);
        bindPager(view, draw);
      }
      draw();
    }

    function castRow(cast) {
      return cast && cast.length ? `<div class="smkv-cast">${cast.map((c) => `<div><div class="smkv-face">${c.photo ? `<img loading="lazy" src="${esc(c.photo)}">` : esc(c.name[0] || '?')}</div><b>${esc(c.name)}</b><span>${esc(c.role || '')}</span></div>`).join('')}</div>` : '';
    }

    function detailModal(html, bind) {
      const m = $('#smkv-detail');
      m.innerHTML = `<div class="smkv-dbox"><button class="smkv-x" title="Close">✕</button>${html}</div>`;
      m.classList.add('show');
      const close = () => m.classList.remove('show');
      m.querySelector('.smkv-x').onclick = close;
      m.onclick = (e) => { if (e.target === m) close(); };
      bind && bind(m, close);
      return close;
    }

    // ------------------------------------------------------------ trailers (YouTube, found through TMDB)
    const TRL = new Map();
    async function trailerButton(slot, q, title) {
      if (!slot || !feat('trailers') || q.lib === '_legacy') return;
      const k = JSON.stringify(q);
      let d = TRL.get(k);
      if (!d) { try { d = await api('trailers', q); } catch { return; } TRL.set(k, d); }
      const list = d.online.map((x) => ({ ...x, label: x.name }));
      if (!list.length || !slot.isConnected) return;
      slot.innerHTML = `<button class="smkv-trlbtn" title="${list.length > 1 ? list.length + ' trailers' : esc(list[0].label)}">🎞 Trailer${list.length > 1 ? `<small>${list.length}</small>` : ''}</button>`;
      slot.firstChild.onclick = () => trailerPlay(list, 0, title);
    }
    function trailerPlay(list, i, title) {
      const x = list[i];
      let m = $('#smkv-trailer');
      if (!m) { m = document.createElement('div'); m.id = 'smkv-trailer'; document.body.appendChild(m); }
      if (!A.el.paused) { A.el.pause(); m.dataset.resume = '1'; }
      m.innerHTML = `<div class="smkv-trlbox">
          <div class="smkv-trlhead"><b>${esc(title)}</b><span class="smkv-dim2">${esc(x.label)}${x.lang ? ' · ' + esc(x.lang.toUpperCase()) : ''}</span>
            <a class="smkv-trlyt" href="https://www.youtube.com/watch?v=${encodeURIComponent(x.key)}" target="_blank" rel="noopener" title="Open on YouTube">YouTube ↗</a>
            <button class="smkv-x" title="Close (Esc)">✕</button></div>
          <div class="smkv-trlvid"><iframe src="https://www.youtube-nocookie.com/embed/${encodeURIComponent(x.key)}?autoplay=1&rel=0&modestbranding=1&playsinline=1" allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowfullscreen referrerpolicy="strict-origin-when-cross-origin"></iframe></div>
          ${list.length > 1 ? `<div class="smkv-trllist">${list.map((y, j) => `<button data-j="${j}" class="${j === i ? 'on' : ''}">${esc(y.label)}</button>`).join('')}</div>` : ''}
        </div>`;
      m.classList.add('show');
      m.querySelector('.smkv-x').onclick = trailerClose;
      m.onclick = (e) => { if (e.target === m) trailerClose(); };
      m.querySelectorAll('.smkv-trllist button').forEach((b) => b.onclick = () => trailerPlay(list, +b.dataset.j, title));
    }
    function trailerClose() {
      const m = $('#smkv-trailer');
      if (!m || !m.classList.contains('show')) return false;
      m.classList.remove('show'); m.innerHTML = ''; // drops the iframe: the video stops
      if (m.dataset.resume) { delete m.dataset.resume; A.el.play().catch(() => {}); }
      return true;
    }
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && trailerClose()) { e.stopPropagation(); e.preventDefault(); } }, true);

    // #/open/<library>/<path>: a link to one film / episode / song (e.g. from a Discord profile)
    async function openPath(path) {
      const lib = path.split('/')[0];
      const d = await libData(lib).catch(() => null);
      const it = d && (d.items || []).find((x) => x.path === path);
      if (!it) {
        view.innerHTML = '<div class="smkv-dim">Not found — it may have moved, or this library isn\'t shared with you.</div>';
        return;
      }
      const go = (h) => { history.replaceState(null, '', h); return route(); };
      if (it.show) return go(`#/show/${encodeURIComponent(lib)}/${encodeURIComponent(it.show)}`);
      if (libType(lib) === 'music') return go(`#/album/${encodeURIComponent(lib)}/${encodeURIComponent(albumKey(it))}`);
      history.replaceState(null, '', '#/');
      await homeView();
      return movieDetail(lib, String(it.movieId || it.path));
    }

    async function movieDetail(lib, key) {
      const d = await libData(lib);
      const items = d.items.filter((it) => String(it.movieId || it.path) === String(key));
      if (!items.length) return;
      const m = items[0].movieId ? d.movies[items[0].movieId] : null;
      const t = m?.title || items[0].title || items[0].name;
      detailModal(`
        ${m?.backdrop ? `<div class="smkv-hero" style="background-image:url('${esc(m.backdrop)}')"></div>` : ''}
        <div class="smkv-dhead">
          ${m?.poster ? `<img class="smkv-dposter" src="${esc(m.poster)}">` : ''}
          <div>
            <h2>${esc(t)}</h2>
            ${m?.originalTitle ? `<div class="smkv-dim2">${esc(m.originalTitle)}</div>` : ''}
            <div class="smkv-facts">${[m?.year || items[0].year, m?.runtime ? m.runtime + ' min' : '', m?.rating ? '★ ' + m.rating.toFixed(1) : ''].filter(Boolean).map(esc).join(' · ')}</div>
            <div class="smkv-chips">${(m?.genres || []).map((g) => `<a href="#/lib/${encodeURIComponent(lib)}/${encodeURIComponent(g)}">${esc(g)}</a>`).join('')}</div>
            ${m?.director ? `<div class="smkv-dim2">Director: ${esc(m.director)}</div>` : ''}
            <div class="smkv-dbtns">${guest() || lib === '_legacy' ? '' : `<button class="smkv-wlbtn smkv-donebtn${items.some((i) => i.done) ? ' on' : ''}" title="${items.some((i) => i.done) ? esc(doneWhen(items.find((i) => i.done).done)) + ' — click to mark it not watched' : 'Mark it watched (you can take it off again)'}">${items.some((i) => i.done) ? '✓ Watched' : '○ Mark watched'}</button>`}<span class="smkv-wlslot"></span><span class="smkv-wlslot"></span><span class="smkv-trlslot"></span></div>
          </div>
        </div>
        ${m?.overview ? `<p class="smkv-ov">${esc(m.overview)}</p>` : ''}
        ${castRow(m?.cast)}
        <div class="smkv-files">${items.map((it) => `<div class="smkv-file" data-p="${esc(it.path)}">
          <button class="smkv-play">${it.pos ? '▶ Resume ' + fmtTime(it.pos) : '▶ Play'}</button>
          ${it.pos ? '<button class="smkv-restart" title="Start from the beginning">↺</button>' : ''}
          ${guest() ? '' : '<button class="smkv-playon" title="Play on another device or a TV (you get a remote here)">📺</button>'}
          <span>${esc(it.name)}<br><small>${fmtSize(it.size)}${it.dir ? ' · ' + esc(it.dir) : ''}${items.length > 1 && canEditLib(lib) && lib !== '_legacy' ? ' · <a href="#" class="smkv-fixone" title="This file is a different film: match just this one">✎ Not this film? Match this file…</a>' : ''}</small></span>
          ${BR.me && BR.me.offline ? `<a class="smkv-del smkv-save" href="${esc(new URL('api/download?path=' + encodeURIComponent(it.path), BASE).href)}" title="Save to this computer" download>⬇</a>` : ''}
          ${canDelete(lib) ? '<button class="smkv-del" title="Delete this file from the server">🗑</button>' : ''}</div>`).join('')}</div>
        ${libOf(lib).owner ? `<div class="smkv-dim2" style="margin-top:8px">📦 From ${libOf(lib).owner === BR.me.user ? 'your' : esc(libOf(lib).owner) + "'s"} library “${esc(libOf(lib).name)}”</div>` : ''}
        ${lib !== '_legacy' ? '<button class="smkv-sharebtn">📤 Send to a friend</button>' : ''}
        ${canEditLib(lib) && lib !== '_legacy' ? `<div class="smkv-admin-row">${m && m.id > 0 ? `TMDB #${m.id}` : m ? 'Edited manually' : 'Not matched'} · <a href="#" class="smkv-fix">✎ Edit / fix match…</a></div>` : ''}${BR.me && BR.me.admin && lib !== '_legacy' ? `<div class="smkv-admin-row">🌐 Subtitles · <a href="#" class="smkv-subtr">Translate…</a>${BR.me.stt ? ' · <a href="#" class="smkv-stt">🎙 From audio…</a>' : ''}</div>` : ''}`,
        (root, close) => {
          trailerButton(root.querySelector('.smkv-trlslot'), { lib, movie: String(key) }, t);
          if (m && /^-?\d+$/.test(String(key))) wlButton(root.querySelector('.smkv-wlslot'), { lib, movie: +key });
          const db = root.querySelector('.smkv-donebtn');
          if (db) db.onclick = async () => {
            const on = !items.some((i) => i.done);
            if (!(await setWatched(lib, items.map((i) => i.path), on))) return;
            db.classList.toggle('on', on); db.textContent = on ? '✓ Watched' : '○ Mark watched';
            if (location.hash.startsWith('#/lib/' + encodeURIComponent(lib))) route();
          };
          root.querySelectorAll('.smkv-file').forEach((row) => {
            row.querySelector('.smkv-play').onclick = () => { close(); playVideo(row.dataset.p); };
            const po = row.querySelector('.smkv-playon');
            if (po) po.onclick = () => { close(); playOn(row.dataset.p, t); };
            const r = row.querySelector('.smkv-restart');
            if (r) r.onclick = () => { close(); playVideo(row.dataset.p, { fromStart: true }); };
            const sv = row.querySelector('.smkv-save');
            if (sv) sv.onclick = (e) => e.stopPropagation();
            const one = row.querySelector('.smkv-fixone');
            if (one) one.onclick = (e) => {
              e.preventDefault(); close();
              const it = items.find((i) => i.path === row.dataset.p);
              // its own name, not the film it's grouped under, so the search starts from the right title
              editDialog({ lib, title: it.name, search: 'movie', query: it.title || it.name, year: it.year, target: { path: it.path }, keys: [it.path],
                fields: { title: it.title || '', year: it.year || '', genres: '', overview: '', director: '', poster: '', backdrop: '' } });
            };
            const del = row.querySelector('.smkv-del:not(.smkv-save)');
            if (del) del.onclick = async () => { if (await deleteFiles([row.dataset.p], `“${t}” (${row.querySelector('span').firstChild.textContent})`)) close(); };
          });
          const str = root.querySelector('.smkv-subtr');
          if (str) str.onclick = (e) => { e.preventDefault(); subtrDialog({ paths: items.map((i) => i.path), title: t }); };
          const stt = root.querySelector('.smkv-stt');
          if (stt) stt.onclick = (e) => { e.preventDefault(); sttDialog({ paths: items.map((i) => i.path), title: t }); };
          const sb = root.querySelector('.smkv-sharebtn');
          if (sb) sb.onclick = () => { close(); shareDialog({ path: items[0].path, title: t, sub: String(m?.year || items[0].year || ''), image: m?.poster || '', kind: 'video' }); };
          const fix = root.querySelector('.smkv-fix');
          if (fix) fix.onclick = (e) => {
            e.preventDefault(); close();
            editDialog({ lib, title: t, search: 'movie', query: items[0].title || t, year: items[0].year || m?.year, target: { paths: items.map((i) => i.path) }, keys: items.map((i) => i.path),
              fields: { title: m?.title || items[0].title || '', year: m?.year || items[0].year || '', genres: (m?.genres || []).join(', '), overview: m?.overview || '', director: m?.director || '', poster: m?.poster || '', backdrop: m?.backdrop || '' } });
          };
        });
    }


    // ------------------------------------------------------------ metadata editing (admins & editors)
    const canEdit = () => !!(BR.me && (BR.me.admin || BR.me.editor));
    const libOf = (id) => BR.libs.find((l) => l.id === id) || {};
    // metadata edits / grouping: editors & admins everywhere, anyone in their own personal library
    const canEditLib = (lib) => canEdit() || !!(BR.me && lib && libOf(lib).owner && libOf(lib).owner === BR.me.user);
    const canEditPath = (p) => canEditLib(String(p || '').split('/')[0]);
    // only your own personal libraries (admins: everything)
    const canDelete = (lib) => !!(BR.me && lib !== '_legacy' && (BR.me.admin || (libOf(lib).owner && libOf(lib).owner === BR.me.user)));
    const ownerTag = (l) => !l.owner ? '' : l.owner === (BR.me && BR.me.user) ? ' · mine' : ' · ' + l.owner;
    // whose personal library a file comes from: '' (a server library), 'you', or the user's name
    const ownerOfPath = (p) => { const o = libOf(String(p || '').split('/')[0]).owner; return !o ? '' : o === (BR.me && BR.me.user) ? 'you' : o; };
    const fromTxt = (owners) => { const o = [...owners].filter(Boolean); return o.length ? 'from ' + o.map((x) => x === 'you' ? 'your library' : x + "'s library").join(', ') : ''; };
    async function deleteFiles(paths, label) {
      if (!confirm(`Delete ${label} from the server?\n\nThe file${paths.length > 1 ? 's are' : ' is'} removed from disk — this cannot be undone.`)) return false;
      try {
        const r = await fetch(new URL('api/files/delete', BASE), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ paths }) });
        if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
        toast('Deleted', 2500);
        const lib = paths[0].split('/')[0];
        setTimeout(async () => { await libData(lib, true).catch(() => {}); await loadLibs(); route(); }, 1500);
        return true;
      } catch (e) { toast(e.message, 5000); return false; }
    }
    const FIELD_LABELS = {
      title: 'Title', year: 'Year', overview: 'Plot / overview', genres: 'Genres (comma separated)', poster: 'Poster image URL',
      backdrop: 'Backdrop image URL', director: 'Director', showTitle: 'Show title (moves the episode)', season: 'Season', episode: 'Episode',
      episodeTitle: 'Episode title', episodeOverview: 'Episode plot', still: 'Episode image URL', artist: 'Artist', album: 'Album',
      albumArtist: 'Album artist', track: 'Track #', disc: 'Disc #', cover: 'Cover image URL',
    };
    const LONG = { overview: true, episodeOverview: true };

    async function reloadAfterEdit(lib, msg) {
      toast(msg || 'Saved — updating…', 2500);
      await new Promise((r) => setTimeout(r, 1600));
      await libData(lib, true);
      route();
    }

    // opts: {lib, title, search: 'movie'|'tv'|null, target: {path}|{show}, keys: [edit keys], fields: {name: current value}, editsOf(key)}
    function editDialog(o) {
      const keys = o.keys;
      const d = BR.data[o.lib] || {};
      const prev = (k) => Object.assign({}, (d.edits || {})[k] || {});
      const initial = Object.assign({}, o.fields);
      detailModal(`
        <h2 style="margin-top:22px">Edit · ${esc(o.title)}</h2>
        ${o.search ? `<h3 class="smkv-h">Find the right ${o.search === 'tv' ? 'show' : 'movie'} on TMDB</h3>
          <div class="smkv-esearch"><input id="eq" value="${esc(o.query || o.title)}" placeholder="Title"><input id="ey" value="${esc(o.year || '')}" placeholder="Year" style="width:80px">
          <button id="ego" class="smkv-primary">Search</button><input id="eid" placeholder="or TMDB ID" style="width:110px"><button id="eidgo">Use ID</button></div>
          <div id="eres" class="smkv-eres"></div>` : ''}
        <h3 class="smkv-h">${o.search ? 'Or edit the details yourself' : 'Details'}</h3>
        <form class="smkv-eform">${Object.keys(o.fields).map((f) => `<label>${esc(FIELD_LABELS[f] || f)}${LONG[f]
          ? `<textarea name="${f}" rows="4">${esc(o.fields[f] ?? '')}</textarea>` : `<input name="${f}" value="${esc(o.fields[f] ?? '')}">`}</label>`).join('')}</form>
        <div class="smkv-erow"><button class="smkv-primary" id="esave">Save</button><button id="ereset" title="Forget manual changes and use the automatic data again">Reset to automatic</button>
          <span class="smkv-dim2">${keys.length > 1 ? `Applies to ${keys.length} files.` : ''}</span></div>`,
        (root, close) => {
          const match = async (id) => {
            try { await apiPost('meta/match', Object.assign({ lib: o.lib, tmdbId: id }, o.target)); close(); reloadAfterEdit(o.lib, 'Matched — fetching details…'); }
            catch (e) { toast(e.message, 5000); }
          };
          if (o.search) {
            const go = async () => {
              const box = root.querySelector('#eres');
              box.innerHTML = '<div class="smkv-dim">Searching…</div>';
              try {
                const r = await api('meta/search', { lib: o.lib, kind: o.search, q: root.querySelector('#eq').value, year: root.querySelector('#ey').value });
                box.innerHTML = r.results.length ? r.results.map((x) => `<div class="smkv-eitem" data-id="${x.id}">
                  ${x.poster ? `<img src="${esc(x.poster)}">` : '<div class="smkv-enop"></div>'}
                  <div><b>${esc(x.title)}</b> ${x.year ? `(${x.year})` : ''}${x.originalTitle ? `<div class="smkv-dim2">${esc(x.originalTitle)}</div>` : ''}
                  <p>${esc((x.overview || '').slice(0, 180))}</p></div></div>`).join('') : '<div class="smkv-dim">No results — try another title or the year.</div>';
                box.querySelectorAll('.smkv-eitem').forEach((el) => el.onclick = () => match(+el.dataset.id));
              } catch (e) { box.innerHTML = `<div class="smkv-dim">${esc(e.message)}</div>`; }
            };
            root.querySelector('#ego').onclick = go;
            root.querySelector('#eq').onkeydown = (e) => { if (e.key === 'Enter') go(); };
            root.querySelector('#eidgo').onclick = () => { const id = parseInt(root.querySelector('#eid').value, 10); if (id > 0) match(id); };
          }
          root.querySelector('#esave').onclick = async () => {
            const form = root.querySelector('.smkv-eform');
            const changed = {};
            for (const f of Object.keys(o.fields)) {
              const v = form.elements[f].value.trim();
              if (v !== String(initial[f] ?? '').trim()) changed[f] = v;
            }
            if (!Object.keys(changed).length) { close(); return; }
            try {
              for (const k of keys) {
                const fields = Object.assign(prev(k), changed);
                for (const [f, v] of Object.entries(fields)) if (v === '') delete fields[f];
                await apiPost('meta/edit', { lib: o.lib, key: k, fields });
              }
              close(); reloadAfterEdit(o.lib);
            } catch (e) { toast(e.message, 5000); }
          };
          root.querySelector('#ereset').onclick = async () => {
            try {
              if (o.search && o.target) await apiPost('meta/match', Object.assign({ lib: o.lib, tmdbId: 0 }, o.target));
              for (const k of keys) {
                const left = prev(k);
                for (const f of Object.keys(o.fields)) delete left[f];
                await apiPost('meta/edit', { lib: o.lib, key: k, fields: Object.keys(left).length ? left : null });
              }
              close(); reloadAfterEdit(o.lib, 'Reset — rescanning…');
            } catch (e) { toast(e.message, 5000); }
          };
        });
    }

    async function fixMatch(lib, target, close) {
      const v = prompt('TMDB ID for this title (the number in themoviedb.org/movie/<ID> or /tv/<ID>).\nLeave empty to go back to automatic matching.', '');
      if (v === null) return;
      const id = parseInt(v, 10) || 0;
      try {
        await apiPost('admin/match', Object.assign({ lib, tmdbId: id }, target));
        toast('Saved — rescanning…', 3000);
        close && close();
        setTimeout(async () => { await libData(lib, true); route(); }, 2500);
      } catch (e) { toast(e.message, 5000); }
    }

    // ------------------------------------------------------------ tv
    async function showsView(lib, genre) {
      const d = await libData(lib);
      const shows = new Map();
      for (const it of d.items) {
        if (!shows.has(it.show)) shows.set(it.show, { key: it.show, meta: d.shows[it.show] || { title: it.title }, eps: [] });
        shows.get(it.show).eps.push(it);
      }
      const genres = new Set();
      shows.forEach((s) => (s.meta.genres || []).forEach((g) => genres.add(g)));
      setToolbar(genreOptions(genres, genre), draw);
      $('#smkv-genre').onchange = (e) => (location.hash = `#/lib/${encodeURIComponent(lib)}/${encodeURIComponent(e.target.value)}`);
      function draw() {
        const list = [...shows.values()].filter((s) => (!genre || (s.meta.genres || []).includes(genre)) && matchQ(s.meta.title, s.meta.originalTitle))
          .sort((a, b) => Math.max(...b.eps.map((e) => e.added)) - Math.max(...a.eps.map((e) => e.added)));
        const pg = pageOf(`shows:${lib}:${genre || ''}`, 'cards', list.length, searchQ);
        view.innerHTML = countLine(list.length, shows.size, 'series', 'series', `${fmtN(d.items.filter((it) => it.show).length)} episodes`) + (list.length ? paged(pg, `<div class="smkv-grid">${list.slice(pg.from, pg.to).map((s) => seriesCard(d, s)).join('')}</div>`) : '<div class="smkv-dim">No shows</div>');
        bindCards(view, (k) => (location.hash = `#/show/${encodeURIComponent(lib)}/${encodeURIComponent(k)}`));
        bindPager(view, draw);
      }
      draw();
    }

    const epSort = (a, b) => (a.season - b.season) || (a.episode - b.episode) || a.name.localeCompare(b.name);
    function nextUp(eps) {
      const sorted = [...eps].sort(epSort);
      const inProg = sorted.filter((e) => e.pos > 0).sort((a, b) => (b.watched || 0) - (a.watched || 0))[0];
      if (inProg) return inProg;
      // after the last one touched, the first not yet watched; else the first not watched at all
      const lastWatched = sorted.map((e, i) => ({ e, i })).filter((x) => x.e.watched).sort((a, b) => b.e.watched - a.e.watched)[0];
      if (lastWatched) { const n = sorted.slice(lastWatched.i + 1).find((e) => !e.done); if (n) return n; }
      return sorted.find((e) => !e.done) || sorted[0];
    }

    // ✓ watched marks (watched.go): on or off for files; the library's copy is updated in place
    async function setWatched(lib, paths, on) {
      if (!paths.length) return false;
      try { await apiPost('watched', { paths, on }); } catch (x) { toast(x.message); return false; }
      const now = Math.floor(Date.now() / 1000), set = new Set(paths);
      for (const d of [BR.data[lib]].filter(Boolean)) for (const it of d.items) if (set.has(it.path)) { it.done = on ? now : 0; if (on) it.pos = 0; it.watched = now; }
      toast(on ? (paths.length > 1 ? `✓ ${paths.length} marked watched` : '✓ Marked watched') : (paths.length > 1 ? `${paths.length} marked not watched` : 'Marked not watched'), 2500);
      return true;
    }
    const doneWhen = (t) => t ? 'Watched ' + new Date(t * 1000).toLocaleDateString() : '';

    // ---- undoing joins: a series made of several (folders TMDB matched to the same show, or files
    // grouped by hand) can be taken apart again, and parts kept apart can join again
    function splitParts(d, key, eps, sh) {
      const auto = new Map(); // own show key → its files (mergeShows put them under `key`)
      for (const e of eps) if (e.mergedFrom) (auto.get(e.mergedFrom) || auto.set(e.mergedFrom, []).get(e.mergedFrom)).push(e);
      const hand = eps.filter((e) => ((d.edits || {})[e.path] || {}).showTitle);
      const noMerge = d.noMerge || [];
      const apart = sh.tmdbId ? Object.entries(d.shows || {}).filter(([k, m]) => k !== key && m.tmdbId === sh.tmdbId && noMerge.includes(k)).map(([k]) => k) : [];
      const selfApart = noMerge.includes(key);
      return { auto, hand, apart, selfApart, any: auto.size > 0 || hand.length > 0 || apart.length > 0 || selfApart };
    }
    // ⏭ skip intro (intro.go): an admin finds a series' intros and credits, then checks / fixes them
    const mmss = (t) => t > 0 ? `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, '0')}${t % 1 >= 0.05 ? '.' + Math.round((t % 1) * 10) : ''}` : '';
    const parseMmss = (v) => { v = String(v || '').trim(); if (!v) return 0; const p = v.split(':').map(Number); if (p.some(isNaN)) return NaN; return p.reduce((a, x) => a * 60 + x, 0); };
    function introDialog(lib, key, title, done) {
      let timer = null, closed = false, busy = false;
      detailModal(`<h2>⏭ Skip intro — ${esc(title)}</h2>
        <p class="smkv-dim2">Finds where each episode's intro and end credits are by comparing the sound of the episodes: the theme they share near the start is the intro, near the end the credits. It reads each episode's first 10 and last 6 minutes, one episode at a time, at the lowest priority. Times you set by hand are kept unless you tick the box.</p>
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin:10px 0"><button class="smkv-primary" id="in-go">Find intros &amp; credits</button>
          <label class="smkv-check"><input type="checkbox" id="in-redo"> also redo the ones set by hand</label><span style="flex:1"></span><button class="smkv-btn2" id="in-stop" hidden>Cancel</button></div>
        <div id="in-status"></div><div id="in-res"></div>`, (root, close) => {
        const st = root.querySelector('#in-status'), res = root.querySelector('#in-res');
        // closing only hides the box (or another one replaces it): then stop, and redraw the series
        const gone = () => !root.isConnected || !$('#smkv-detail').classList.contains('show');
        async function results() {
          delete BR.data[lib];
          const d = await libData(lib);
          const eps = d.items.filter((it) => it.show === key).sort(epSort);
          res.innerHTML = `<table class="smkv-intro-t"><tr><th>Episode</th><th>Intro from</th><th>to</th><th>Credits from</th><th></th></tr>${eps.map((e, i) => `<tr data-i="${i}">
            <td>${e.episode ? epLabel(e) : esc(e.name)}<div class="smkv-dim2">${e.duration ? fmtTime(e.duration) : ''}${e.introSource === 'manual' ? ' · set by hand' : e.introSource ? ' · found' : ''}</div></td>
            <td><input class="in-a" value="${e.introEnd ? mmss(e.introStart) || '0:00' : ''}" placeholder="—" size="6"></td><td><input class="in-b" value="${mmss(e.introEnd)}" placeholder="—" size="6"></td>
            <td><input class="in-c" value="${mmss(e.creditsStart)}" placeholder="—" size="6"></td>
            <td style="white-space:nowrap"><button class="smkv-btn2 in-one" title="Find this episode's intro &amp; credits again: compares it with the episodes around it. Replaces its times, also ones set by hand (unless nothing is found)"${busy ? ' disabled' : ''}>🔍</button> <button class="smkv-btn2 in-save" title="Save these times (as set by hand)">Save</button> <button class="smkv-btn2 in-clr" title="Clear">✕</button></td></tr>`).join('')}</table>
            <div class="smkv-dim2" style="margin-top:6px">Times as minutes:seconds (e.g. 1:05). Empty: none. Try one: play the episode and watch for the ⏭ Skip intro button.</div>`;
          res.querySelectorAll('tr[data-i]').forEach((tr) => {
            const e = eps[+tr.dataset.i];
            const send = async (a, b, c) => {
              try { await apiPost('admin/intro', { path: e.path, introStart: a, introEnd: b, creditsStart: c }); toast('Saved', 1500); results(); } catch (x) { toast(x.message); }
            };
            tr.querySelector('.in-save').onclick = () => {
              const a = parseMmss(tr.querySelector('.in-a').value), b = parseMmss(tr.querySelector('.in-b').value), c = parseMmss(tr.querySelector('.in-c').value);
              if ([a, b, c].some(isNaN)) return toast('Use minutes:seconds, like 1:05');
              if (b && b <= a) return toast('The intro has to end after it starts');
              send(a, b, c);
            };
            tr.querySelector('.in-clr').onclick = () => send(0, 0, 0);
            tr.querySelector('.in-one').onclick = () => start({ path: e.path });
          });
        }
        async function poll() {
          if (closed) return;
          if (gone()) { closed = true; if (done) done(); return; }
          let j = null; try { j = (await api('admin/intro/status')).job; } catch (_) {}
          const mine = j && j.lib === lib && j.show === key, running = j && !j.finished;
          busy = !!running;
          root.querySelector('#in-go').disabled = busy;
          root.querySelectorAll('.in-one').forEach((b) => { b.disabled = busy; });
          root.querySelector('#in-stop').hidden = !(running && mine);
          if (!j) st.innerHTML = '';
          else if (!mine) st.innerHTML = running ? `<div class="smkv-dim2">Busy with ${esc(j.title)} — this one can start when it's done.</div>` : '';
          else {
            const pct = j.total ? Math.round(j.done / j.total * 100) : 0;
            const one = j.path ? ' (this episode and the ones around it)' : '';
            st.innerHTML = `<div class="smkv-dim2">${j.phase === 'reading' ? `Reading ${j.done} of ${j.total}${one}${j.current ? ' — ' + esc(j.current) : ''}` : j.phase === 'comparing' ? 'Comparing…' : j.phase === 'done' ? (j.path ? `Done — ${esc((j.log || []).slice(-1)[0] || '')}` : `Done — intro in ${j.found} of ${j.total}, credits in ${j.credits}${j.kept ? `, ${j.kept} set by hand kept` : ''}`) : esc(j.phase)}</div>
              ${running ? `<div class="smkv-pbar" style="position:relative;height:6px;border-radius:3px;margin:6px 0"><i style="width:${pct}%"></i></div>` : ''}
              ${j.log && j.log.length ? `<details class="log"${(logOpen(st) ?? !running) ? ' open' : ''} style="margin:6px 0"><summary class="smkv-dim2" style="cursor:pointer">Log</summary><pre style="font-size:11.5px;max-height:160px;overflow:auto;white-space:pre-wrap">${esc(j.log.join('\n'))}</pre></details>` : ''}`;
            if (!running && poll.wasRunning) results();
          }
          poll.wasRunning = running && mine;
          timer = setTimeout(poll, running ? 1500 : 1000);
        }
        async function start(extra) {
          try { await apiPost('admin/intro/detect', Object.assign({ lib, show: key, redoManual: root.querySelector('#in-redo').checked }, extra)); } catch (x) { return toast(x.message); }
          clearTimeout(timer); poll();
        }
        root.querySelector('#in-go').onclick = () => start({});
        root.querySelector('#in-stop').onclick = async () => { try { await apiPost('admin/intro/cancel', {}); } catch (_) {} clearTimeout(timer); poll(); };
        results(); poll();
      });
    }

    // 🌐 subtitles (subtr.go): an admin has a film's or a series' subtitles translated ahead of time.
    // The Files tab in admin has the same for any files / folders.
    function subtrDialog(o) {
      let timer = null, closed = false;
      const music = !!o.music; // songs: their lyrics
      detailModal(`<h2>🌐 Translate ${music ? 'lyrics' : 'subtitles'} — ${esc(o.title)}</h2><div id="sd-body" class="smkv-dim2">Loading…</div>`, async (root) => {
        const body = root.querySelector('#sd-body');
        let d; try { d = await api('admin/subtr'); } catch (x) { body.textContent = x.message; return; }
        const gone = () => !body.isConnected || !$('#smkv-detail').classList.contains('show');
        const eng = (k, name, why) => `<label class="smkv-check" style="display:block;margin:5px 0;${d.engines[k] ? '' : 'opacity:.5'}"><input type="radio" name="sd-eng" value="${k}"${d.engines[k] ? '' : ' disabled'}> ${name} <span class="smkv-dim2">${why}</span></label>`;
        const first = ['pc', 'api', 'deepl'].find((k) => d.engines[k]);
        body.className = '';
        if (!d.on) { body.innerHTML = '<p class="smkv-dim2">Subtitle translation is turned off — Admin → Settings → Subtitle translation.</p>'; return; }
        const lyricsHelp = `<p class="smkv-dim2">Each song's lyrics are translated ahead of time — the whole song at once, with its title, artist and album — and kept with the same timing, for everyone. ${first ? '' : 'Set a translator up first: Admin → Settings → Subtitle translation.'}</p>`;
        body.innerHTML = (music ? lyricsHelp : '') + `<p class="smkv-dim2"${music ? ' hidden' : ''}>Each ${o.show ? 'episode' : 'file'}'s best text subtitles (English first; its own or a .srt beside it) are translated ahead of time, one file after the other, and show as a new subtitle track for everyone. A video with only picture subtitles (PGS / VobSub) has them read first, if you choose how below. ${first ? '' : 'Set a translator up first: Admin → Settings → Subtitle translation.'}</p>
          <div style="margin:10px 0"><b>Who translates</b>
            ${eng('pc', 'Your PC', d.pc.online ? (d.pcModel ? '· ' + esc(d.pcModel) : '· choose its model in Admin → Settings') : '· not connected (Admin → Settings → Subtitle translation)')}
            ${eng('api', 'LLM API', d.apiModel ? '· ' + esc(d.apiModel) : '· not set up')}
            ${eng('deepl', 'DeepL', d.deeplKeySet ? '' : '· not set up')}</div>
          <div style="margin:0 0 10px"${music ? '' : ' hidden'}><b>Show the lyrics as</b> <span class="smkv-dim2">(the songs' default — listeners can switch while they listen)</span><br>
            <select id="sd-mode" style="margin-top:4px;max-width:100%"><option value="orig">The original</option><option value="both">Original with the translation under each line</option><option value="tr">Only the translation</option></select>
            <button class="smkv-btn2" id="sd-setmode" title="Only change how the songs translated before show — nothing is translated">Set for these songs only</button></div>
          <div style="margin:0 0 10px"${music ? ' hidden' : ''}><b>Who is talking</b> <span class="smkv-dim2">(helps with ครับ/ค่ะ, ผม/ฉัน/กู, who's senior)</span><br>
            <label class="smkv-check"><input type="checkbox" id="sd-chars"> work out the characters first</label> <label class="smkv-check"><input type="checkbox" id="sd-rebuild"> make the sheet again</label> <button class="smkv-btn2" id="sd-sheet">👥 Characters…</button><br>
            <label class="smkv-check" title="Before translating, the translator reads this video's whole script once and writes short notes: what happens, who is who to whom (whose father, sister, boss…), names. They go with every part. Kept per video; made again with “make the sheet again”."><input type="checkbox" id="sd-story" checked> read the whole story first</label> <label class="smkv-check" title="Also send the whole script with every part — the most context, but many more tokens (about one script's worth per part)."><input type="checkbox" id="sd-whole"> send the whole script with every part (many more tokens)</label><br>
            <select id="sd-voices" style="margin-top:6px;max-width:100%"><option value="">Don't listen to the voices</option>
              <option value="pitch">Listen on the server — a man's or a woman's voice, line by line</option>
              <option value="pc"${d.pc.voices ? '' : ' disabled'}>Your PC — who speaks when (pyannote / WhisperX)${d.pc.voices ? '' : d.pc.online ? ' (set its voices program on Delos Bridge)' : ' (not connected)'}</option></select>
            <div id="sd-sheetbox"></div></div>
          <div style="margin:0 0 10px"${music ? ' hidden' : ''}><b>Translate from</b><br><select id="sd-src" style="margin-top:4px;max-width:100%"><option value="">The best one (English first)</option></select>
            <div id="sd-fbw" hidden style="margin-top:6px" title="An episode without the track above uses this one instead (e.g. Japanese where there's no English). Picked file by file below wins over both"><span class="smkv-dim2">If an episode hasn't got it:</span> <select id="sd-fb" style="max-width:100%"><option value="">skip that episode</option></select></div></div>
          <div style="margin:0 0 10px"${music ? ' hidden' : ''}><b>Picture subtitles</b> <span class="smkv-dim2">(PGS / VobSub — when there are no text ones, or one is picked above)</span><br>
            <select id="sd-ocr" style="margin-top:4px;max-width:100%"><option value="">Skip those videos</option>
              <option value="api"${d.ocr.api ? '' : ' disabled'}>Read with the LLM API${d.apiVisionModel || d.apiModel ? ' · ' + esc(d.apiVisionModel || d.apiModel) : ' (not set up)'}</option>
              <option value="pc"${d.ocr.pc ? '' : ' disabled'}>Read on your PC${d.pcVisionModel ? ' · ' + esc(d.pcVisionModel) : ' (choose its vision model in Admin → Settings)'}${d.pc.online ? '' : ' (not connected)'}</option>
              <option value="browser">Read in this browser (Tesseract, free — keep this box open)</option></select></div>
          <div style="display:flex;gap:12px;align-items:center;flex-wrap:wrap"><label>Into <input id="sd-lang" value="${esc(d.lang)}" style="width:70px" title="${esc(Object.entries(d.langs || {}).map(([c, n]) => c + ' ' + n).join(', '))}"></label>
            <label class="smkv-check" title="Also when it already has subtitles in that language (its own, a .srt beside it, or translated before — by the same translator and model: kept as a new version, v2…, unless that’s turned off in Settings)"><input type="checkbox" id="sd-redo"> translate anyway, even if it has them already</label>
            <span style="flex:1"></span><button class="smkv-btn2" id="sd-prev" title="See what would be sent to the translator for the first ${music ? 'song' : 'file'} — nothing is sent"${first ? '' : ' disabled'}>👁 Preview</button><button class="smkv-btn2" id="sd-stop" hidden>Cancel</button><button class="smkv-primary" id="sd-go"${first ? '' : ' disabled'}>Translate</button></div>
          <div id="sd-pv"></div>

          <div id="sd-made"></div>
          <div id="sd-st" style="margin-top:12px"></div>
          ${o.eps && o.eps.length ? `<details id="sd-eps" style="margin-top:12px"><summary style="cursor:pointer"><b>Episodes</b> <span class="smkv-dim2">— translate one at a time, with the options above</span></summary><div id="sd-epsbox"></div></details>` : ''}`;
        if (first) body.querySelector(`input[value=${first}]`).checked = true;
        if (music) body.querySelector('#sd-redo').parentElement.lastChild.textContent = ' translate again the ones done before';
        // the request as it would go: built on the server, nothing sent
        // DeepL takes no instructions: who's talking isn't listened to for it
        const engNow = () => (body.querySelector('input[name=sd-eng]:checked') || {}).value;
        const voicesSel = body.querySelector('#sd-voices');
        const deeplVoices = () => { if (!voicesSel) return; const d = engNow() === 'deepl'; voicesSel.disabled = d; voicesSel.title = d ? "DeepL can't use who's talking — the voices aren't listened to" : ''; for (const x of ['#sd-story', '#sd-whole']) { const c = body.querySelector(x); if (c) c.disabled = d; } };
        body.querySelectorAll('input[name=sd-eng]').forEach((r) => r.addEventListener('change', deeplVoices)); deeplVoices();
        const req = (ep) => { const e = body.querySelector('input[name=sd-eng]:checked'), src = body.querySelector('#sd-src').value;
          return { lib: o.lib || '', show: o.show || '', paths: ep ? [ep.path] : o.paths || [], title: ep ? `${o.title} — ${epName(ep)}` : o.title, engine: e && e.value, ocr: music ? '' : body.querySelector('#sd-ocr').value,
            source: !music && src ? JSON.parse(src) : null, fallback: !music && src && fbv() ? JSON.parse(fbv()) : null, lang: body.querySelector('#sd-lang').value, redo: body.querySelector('#sd-redo').checked, lyricsMode: music ? body.querySelector('#sd-mode').value : '',
            voices: music || engNow() === 'deepl' ? '' : body.querySelector('#sd-voices').value, characters: !music && body.querySelector('#sd-chars').checked, rebuild: !music && body.querySelector('#sd-rebuild').checked,
            story: !music && engNow() !== 'deepl' && !!(body.querySelector('#sd-story') || {}).checked, whole: !music && engNow() !== 'deepl' && !!(body.querySelector('#sd-whole') || {}).checked }; };
        // the characters sheet of this film / series: read it, fix it
        body.querySelector('#sd-sheet').onclick = async () => {
          const sb = body.querySelector('#sd-sheetbox');
          let c; try { c = await apiPost('admin/subtr/characters', { lib: o.lib || '', show: o.show || '', paths: o.paths || [] }); } catch (x) { return toast(x.message); }
          sb.innerHTML = `<div class="smkv-dim2" style="margin-top:8px">${c.text ? `Made ${c.at ? 'on ' + new Date(c.at * 1000).toLocaleDateString() : ''}${c.by ? ' by ' + esc(c.by) : ''} — used by every translation of ${o.show ? 'the series' : 'it'} with “work out the characters” ticked. Fix what's wrong and save.` : 'None yet: tick “work out the characters first” and translate, or write one yourself — one line per character: name — man / woman — role — how they talk to the others.'}</div>
            <textarea id="sd-sheettx" rows="8" style="width:100%;margin-top:4px;font-size:13px;line-height:1.5;font-family:inherit;background:#0d1117;color:#e8ecf2;border:1px solid #2d3542;border-radius:6px;padding:8px;box-sizing:border-box">${esc(c.text || '')}</textarea><button class="smkv-btn2" id="sd-sheetsave">Save the sheet</button>`;
          sb.querySelector('#sd-sheetsave').onclick = async () => {
            try { await apiPost('admin/subtr/characters', { key: c.key, text: sb.querySelector('#sd-sheettx').value }); toast('Saved'); } catch (x) { toast(x.message); }
          };
        };
        const pv = body.querySelector('#sd-pv');
        const preview = async (ep) => {
          pv.innerHTML = '<div class="smkv-dim2" style="margin-top:8px">Building…</div>';
          if (ep) pv.scrollIntoView({ block: 'nearest' });
          let p; try { p = await apiPost('admin/subtr/preview', req(ep)); } catch (x) { pv.innerHTML = `<div class="smkv-dim2" style="margin-top:8px">${esc(x.message)}</div>`; return; }
          pv.innerHTML = `<div class="smkv-pv">${p.file ? `<div class="smkv-dim2">For <b>${esc(p.file.split('/').pop())}</b>${p.system ? ' — the first request:' : ''}</div>` : ''}
            ${p.note ? `<div class="smkv-dim2">${esc(p.note)}</div>` : ''}
            ${p.system ? `<div class="smkv-dim2">Instructions</div><pre>${esc(p.system)}</pre><div class="smkv-dim2">Lines</div><pre>${esc(p.user)}</pre>` : ''}
            ${p.skipped && p.skipped.length ? `<details><summary class="smkv-dim2">Skipped before it (${p.skipped.length})</summary><pre>${esc(p.skipped.join('\n'))}</pre></details>` : ''}</div>`;
        };
        body.querySelector('#sd-prev').onclick = () => preview();
        body.querySelector('#sd-setmode').onclick = async () => {
          try { const r = await apiPost('admin/lyrics/mode', { paths: o.paths || [], mode: body.querySelector('#sd-mode').value }); toast(r.songs ? `${r.songs} songs changed` : 'No translated songs here yet'); LY.cache.clear(); if (LY.path) { LY.path = ''; drawLyrics(); } } catch (x) { toast(x.message); }
        };
        // the tracks to translate from (one film: its own; a series: those of its first episodes)
        // the series' episodes, one row each: what it has been translated into, 👁 and 🌐 for it alone
        let done = {}, epSeason = o.season, jobRunning = false, pins = {};
        const fbv = () => { const f = body.querySelector('#sd-fb'); return f ? f.value : ''; };
        // a track, as it reads in the pickers
        const trKind = (t) => t.extra === 'file' ? '.srt file' : t.extra === 'ocr' ? 'read from pictures' : t.extra === 'stt' ? 'from audio' : (t.text || /^(subrip|ass|ssa|webvtt|mov_text|srt|text)$/i.test(t.codec || '')) ? t.codec : /pgs/i.test(t.codec) ? 'picture (PGS)' : t.codec === 'dvd_subtitle' ? 'picture (VobSub)' : 'picture';
        const trVal = (t) => JSON.stringify({ index: t.index, lang: t.language != null ? t.language : t.lang, title: t.title || '', codec: t.codec, extra: t.extra || '' });
        const trName = (t, num) => `${num ? t.index + 1 + '. ' : ''}${esc(((t.language != null ? t.language : t.lang) || 'und').toUpperCase())}${t.title ? ' · ' + esc(t.title) : ''} · ${esc(trKind(t))}${t.forced ? ' · forced' : ''}`;
        // the track to translate one episode from, picked for it alone (kept on the server; wins over the choice above)
        async function epFrom(selEl) {
          const p = selEl.closest('tr').dataset.p;
          if (selEl.dataset.loaded) return;
          selEl.dataset.loaded = '1';
          let d; try { d = await apiPost('admin/subtr/sources', { paths: [p] }); } catch (x) { return toast(x.message); }
          const cur = pins[p] ? trVal(pins[p]) : '';
          selEl.innerHTML = `<option value="">as above</option>${d.tracks.map((t) => `<option value="${esc(trVal(t))}"${trVal(t) === cur ? ' selected' : ''}>${trName(t, true)}</option>`).join('')}`;
          if (!d.tracks.length) selEl.insertAdjacentHTML('beforeend', '<option disabled>(no subtitles in it)</option>');
        }
        async function epPin(selEl) {
          const p = selEl.closest('tr').dataset.p, v = selEl.value;
          try { await apiPost('admin/subtr/pin', { path: p, source: v ? JSON.parse(v) : null }); } catch (x) { return toast(x.message); }
          if (v) pins[p] = JSON.parse(v); else delete pins[p];
          toast(v ? 'This episode will be translated from that one' : 'This episode follows the choice above', 2200);
        }
        // several translations into a language are kept (one per translator + model); the ★ main one
        // (an admin's pick, else the newest) comes first in the players and is the .srt next to the video
        const who = (t) => (t.model || ({ deepl: 'DeepL', pc: 'your PC', api: 'LLM API' }[t.engine] || t.engine)) + (t.vl || '');
        // the same translator and model more than once: v1, v2… (translated again, kept beside)
        const vers = (all) => { for (const tr of Object.values(all || {})) for (const t of tr) {
          const n = tr.filter((x) => !x.kind && x.lang === t.lang && x.engine === t.engine && (x.model || '') === (t.model || '')).length;
          t.vl = !t.kind && n > 1 ? ' · v' + Math.max(t.ver || 1, 1) : ''; } return all || {}; };
        const mainOf = (tr, lang) => { let b = -1; tr.forEach((t, i) => { if (t.lang !== lang) return;
          if (b < 0 || (t.main && !tr[b].main) || (!tr[b].main && !t.main && t.at > tr[b].at)) b = i; }); return b; };
        const isMain = (tr, t) => tr[mainOf(tr, t.lang)] === t;
        const several = (tr, lang) => tr.filter((t) => t.lang === lang).length > 1;
        const trTip = (t) => [t.from && 'from ' + t.from, who(t), t.lines && t.lines + ' lines', t.at && new Date(t.at * 1000).toLocaleString(), t.srt].filter(Boolean).join(' · ');
        async function trDo(what, path, id) {
          try { await apiPost('admin/subtr/' + what, { path, id }); } catch (x) { return toast(x.message); }
          loadDone();
        }
        const madeBox = body.querySelector('#sd-made');
        function drawMade() {
          if (!madeBox || music || o.show || !o.paths || o.paths.length !== 1) return;
          const p = o.paths[0], tr = done[p] || [];
          madeBox.innerHTML = tr.length ? `<div style="margin-top:12px"><b>Translated</b> <span class="smkv-dim2">— ★ the main one: first in the players${tr.some((t) => t.srt) ? ', and the .srt next to the video' : ''}</span>
            ${tr.map((t) => `<div style="padding:4px 0" title="${esc(trTip(t))}">${isMain(tr, t) ? (several(tr, t.lang) ? '★ ' : '') : `<a href="#" data-main="${esc(t.id)}" title="Make this the main one">☆</a> `}${esc(t.lang.toUpperCase())} · ${esc(who(t))} <span class="smkv-dim2">· ${t.lines} lines · ${new Date(t.at * 1000).toLocaleDateString()}</span>
              <a href="#" data-rm="${esc(t.id)}" style="margin-left:8px">✕ remove</a></div>`).join('')}</div>` : '';
          madeBox.querySelectorAll('[data-main]').forEach((a) => { a.onclick = (e) => { e.preventDefault(); trDo('main', p, a.dataset.main); }; });
          madeBox.querySelectorAll('[data-rm]').forEach((a) => { a.onclick = (e) => { e.preventDefault(); if (confirm('Remove this translation?')) trDo('remove', p, a.dataset.rm); }; });
        }
        const epsBox = body.querySelector('#sd-epsbox');
        function drawEps() {
          if (!epsBox) return;
          const seasons = [...new Set(o.eps.map((e) => e.season))].sort((a, b) => a - b);
          if (!seasons.includes(epSeason)) epSeason = seasons[0];
          const lang = body.querySelector('#sd-lang').value.trim().toLowerCase();
          const rows = o.eps.filter((e) => e.season === epSeason);
          epsBox.innerHTML = `${seasons.length > 1 ? `<select id="sd-epseason" style="margin-top:6px">${seasons.map((n) => `<option value="${n}"${n === epSeason ? ' selected' : ''}>${n ? 'Season ' + n : 'No season'}</option>`).join('')}</select>` : ''}
            <table class="smkv-intro-t"><tr><th>Episode</th><th title="The subtitles to translate this episode from — “as above” follows the choice at the top; a pick here is kept for next time">From</th><th>Translated <span class="smkv-dim2" style="font-weight:normal">(☆: make it the main one)</span></th><th></th></tr>${rows.map((e) => { const tr = done[e.path] || [];
              return `<tr data-p="${esc(e.path)}"><td>${esc(epName(e))}${e.episodeTitle ? `<div class="smkv-dim2">${esc(e.episodeTitle)}</div>` : ''}</td>
                <td><select class="sd-ep-src" style="max-width:170px">${pins[e.path] ? `<option value="${esc(trVal(pins[e.path]))}" selected>📌 ${trName(pins[e.path], true)}</option><option value="">as above</option>` : '<option value="">as above</option><option value="" disabled>(click to see its subtitles)</option>'}</select></td>
                <td>${tr.length ? tr.map((t) => { const m = isMain(tr, t), mark = m ? (several(tr, t.lang) ? '★' : '✓') : `<a href="#" data-main="${esc(t.id)}" title="Make this the main ${esc(t.lang.toUpperCase())} one">☆</a>`;
                  return `<div${t.lang === lang ? '' : ' class="smkv-dim2"'} title="${esc(trTip(t))}">${mark} ${esc(t.lang.toUpperCase())} · ${esc(who(t))}</div>`; }).join('') : '<span class="smkv-dim2">—</span>'}</td>
                <td style="white-space:nowrap"><button class="smkv-btn2 sd-ep-pv" title="See what would be sent for this episode — nothing is sent">👁</button> <button class="smkv-btn2 sd-ep-go" title="Translate this episode only — kept beside other translators' ones; made again by the same translator and model only with “translate anyway”"${first ? '' : ' disabled'}>🌐 Translate</button></td></tr>`; }).join('')}</table>`;
          const sel = epsBox.querySelector('#sd-epseason');
          if (sel) sel.onchange = () => { epSeason = +sel.value; drawEps(); };
          const epOf = (b) => o.eps.find((e) => e.path === b.closest('tr').dataset.p);
          epsBox.querySelectorAll('.sd-ep-pv').forEach((b) => { b.onclick = () => preview(epOf(b)); });
          epsBox.querySelectorAll('.sd-ep-go').forEach((b) => { b.onclick = () => start(epOf(b)); });
          epsBox.querySelectorAll('[data-main]').forEach((a) => { a.onclick = (ev) => { ev.preventDefault(); trDo('main', epOf(a).path, a.dataset.main); }; });
          epsBox.querySelectorAll('.sd-ep-src').forEach((x) => { x.onfocus = x.onmousedown = x.onmouseenter = () => epFrom(x); x.onchange = () => epPin(x); });
          busyEps();
        }
        const loadDone = () => apiPost('admin/subtr/sources', { lib: o.lib || '', show: o.show || '', paths: o.show ? [] : o.paths || [] }).then((s) => { done = vers(s.done); drawEps(); drawMade(); }).catch(() => {});
        if (epsBox) { drawEps(); body.querySelector('#sd-lang').addEventListener('input', drawEps); }
        if (!music) apiPost('admin/subtr/sources', { lib: o.lib || '', show: o.show || '', paths: o.paths || [] }).then((s) => {
          done = vers(s.done); pins = s.pins || {}; drawEps(); drawMade();
          const sel = body.querySelector('#sd-src');
          if (!sel) return;
          const opts = s.tracks.map((t) => `<option value="${esc(trVal(t))}">${trName(t, s.files === 1)}${s.files > 1 && t.in < s.looked ? ` — in ${t.in} of the first ${s.looked}` : ''}</option>`).join('');
          sel.insertAdjacentHTML('beforeend', opts);
          if (s.files > 1) {
            sel.title = `Each of the ${s.files} episodes uses its track like this one (same language, title and kind)`;
            body.querySelector('#sd-fb').insertAdjacentHTML('beforeend', opts);
            const fbw = body.querySelector('#sd-fbw'), showFb = () => { fbw.hidden = !sel.value; };
            sel.addEventListener('change', showFb); showFb();
          }
        }).catch(() => {});
        const st = body.querySelector('#sd-st'), go = body.querySelector('#sd-go'), stop = body.querySelector('#sd-stop');
        const isMine = (j) => j && (o.show ? j.lib === o.lib && j.show === o.show : j.title === o.title);
        // "This browser": web/ocr.js reads the pictures here while the box is open
        let ocrState = '';
        const ocrStop = () => { if (window.DelosOCR) window.DelosOCR.stop(); };
        async function ocrStart() {
          if (!window.DelosOCR) await new Promise((ok) => { const s = document.createElement('script'); s.src = new URL('ocr.js', BASE).href; s.onload = ok; s.onerror = ok; document.head.appendChild(s); });
          if (!window.DelosOCR) return toast("Couldn't load the reader");
          window.DelosOCR.start((result) => apiPost('admin/subtr/browserwork', result ? { result } : {}),
            (s, n) => { ocrState = s === 'reading' ? `reading ${n} pictures here` : s === 'error' ? 'reader: ' + n : ''; });
          await new Promise((r) => setTimeout(r, 400));
        }
        async function poll() {
          if (closed) return;
          if (gone()) { closed = true; ocrStop(); if (o.done) o.done(); return; }
          let j = null; try { j = (await api('admin/subtr')).job; } catch (_) {}
          const mine = isMine(j), running = j && !j.finished;
          go.disabled = !!running || !first; stop.hidden = !(running && mine);
          jobRunning = !!running; busyEps();
          // a job of ours just ended (however quickly): what's translated now
          if (poll.ended === undefined) poll.ended = j && !running ? j.started : null; // what had ended before the box opened
          else if (j && mine && !running && j.started !== poll.ended) { poll.ended = j.started; if (epsBox || madeBox) loadDone(); }
          if (!j || (!mine && !running)) st.innerHTML = '';
          else if (!mine) st.innerHTML = `<div class="smkv-dim2">Busy with ${esc(j.title)} — this one can start when it's done.</div>`;
          else {
            const pct = j.lines ? Math.round(j.linesDone / j.lines * 100) : 0;
            st.innerHTML = `<div class="smkv-dim2">${running ? `File ${j.done + 1} of ${j.files}${j.current ? ' — ' + esc(j.current.split('/').pop()) : ''}${j.lines ? ` · ${j.phase === 'reading' ? 'reading pictures: ' : ''}${j.linesDone} of ${j.lines}${j.phase === 'reading' ? '' : ' lines'}` : stepOf(j)}${ocrState ? ' · 🔎 ' + esc(ocrState) : ''}`
              : `Done — ${j.translated} translated${j.skipped ? `, ${j.skipped} skipped` : ''}${j.failed ? `, ${j.failed} failed` : ''}${j.cancelled ? ' (cancelled)' : ''}. Pick the new track under 💬 in the player.`}</div>
              ${running ? `<div class="smkv-pbar" style="position:relative;height:6px;border-radius:3px;margin:6px 0"><i style="width:${pct}%"></i></div>` : ''}
              ${j.log && j.log.length ? `<details class="log"${(logOpen(st) ?? !running) ? ' open' : ''} style="margin:6px 0"><summary class="smkv-dim2" style="cursor:pointer">Log</summary><pre style="font-size:11.5px;max-height:180px;overflow:auto;white-space:pre-wrap">${esc(j.log.join('\n'))}</pre></details>` : ''}
              ${j.sent ? `<details style="margin:6px 0"${st.querySelector('details.sent[open]') ? ' open' : ''} class="sent"><summary class="smkv-dim2" style="cursor:pointer">What was sent last (${esc((j.sent.file || '').split('/').pop())})</summary><div class="smkv-pv"><pre>${esc(j.sent.system)}</pre><pre>${esc(j.sent.user)}</pre></div></details>` : ''}`;
          }
          timer = setTimeout(poll, running ? 1500 : 3000);
        }
        function busyEps() { if (epsBox) epsBox.querySelectorAll('.sd-ep-go').forEach((b) => { b.disabled = jobRunning || !first; }); }
        async function start(ep) {
          const r = req(ep);
          if (r.ocr === 'browser') await ocrStart();
          try { await apiPost('admin/subtr/start', r); } catch (x) { return toast(x.message); }
          if (ep) st.scrollIntoView({ block: 'nearest' });
          clearTimeout(timer); poll();
        }
        go.onclick = () => start();
        stop.onclick = async () => { try { await apiPost('admin/subtr/cancel', {}); } catch (_) {} };
        poll();
      });
    }

    // 🎙 subtitles from the sound: your PC (Delos Bridge + Whisper) or a speech-to-text API writes down
    // what's said, as a subtitle track in the language spoken (no translation; translate it after if you like)
    function sttDialog(o) {
      let timer = null, closed = false;
      detailModal(`<h2>🎙 Subtitles from audio — ${esc(o.title)}</h2><div id="st-body" class="smkv-dim2">Loading…</div>`, async (root) => {
        const body = root.querySelector('#st-body');
        let d; try { d = await api('admin/subtr'); } catch (x) { body.textContent = x.message; return; }
        const t = d.stt || {};
        body.className = '';
        if (!t.on) { body.innerHTML = '<p class="smkv-dim2">Subtitles from audio are turned off — Admin → Settings → Subtitles from audio.</p>'; return; }
        const gone = () => !body.isConnected || !$('#smkv-detail').classList.contains('show');
        const first = t.pc ? 'pc' : t.api ? 'api' : '';
        const eng = (k, name, ok, why) => `<label class="smkv-check" style="display:block;margin:5px 0;${ok ? '' : 'opacity:.5'}"><input type="radio" name="st-eng" value="${k}"${ok ? '' : ' disabled'}${k === first ? ' checked' : ''}> ${name} <span class="smkv-dim2">${why}</span></label>`;
        const langs = Object.entries(d.langs || {}).sort((a, b) => a[1].localeCompare(b[1]));
        body.innerHTML = `<p class="smkv-dim2">The sound of each ${o.show ? 'episode' : 'file'} is listened to and written down as a subtitle track in the language spoken — for videos that have no subtitles. It shows under 💬 for everyone${t.srt ? ' and is saved as a .srt next to the video' : ''}; you can fix lines with ✎ while watching, and translate it like any other track. ${first ? '' : 'Set up who listens first: Admin → Settings → Subtitles from audio.'}</p>
          <div style="margin:10px 0"><b>Who listens</b>
            ${eng('pc', 'Your PC', t.pc, t.pc ? '· ' + esc(t.model) + ' (Delos Bridge)' : d.pc.online ? "· set Delos Bridge's transcribe program first" : '· not connected')}
            ${eng('api', 'Speech-to-text API', t.api, t.api ? '· ' + esc(t.apiModel) : '· not set up')}</div>
          <div style="margin:0 0 10px"><b>Language spoken</b><br><select id="st-lang" style="margin-top:4px;max-width:100%"><option value="">${t.lang ? 'As in Settings (' + esc(t.lang) + ')' : 'Work it out from the sound'}</option>${langs.map(([c, n]) => `<option value="${esc(c)}">${esc(n)} (${esc(c)})</option>`).join('')}</select>
            <div class="smkv-dim2" style="margin-top:3px">Saying it is better: a quiet start or a song can make it guess wrong.</div></div>
          <div style="margin:0 0 10px"${t.prompt ? '' : ' hidden'}><b>Words to listen for</b> <span class="smkv-dim2">(names, made-up words — spelt as you want them)</span><br>
            <input id="st-hints" placeholder="Saiyan, Kamehameha, Planet Vegeta" style="margin-top:4px;width:100%;box-sizing:border-box">
            <div class="smkv-dim2" style="margin-top:3px">With English sound, the title and the characters' names (TMDB, 👥 Characters) are given by themselves; each 10-minute part also gets the end of the one before.</div></div>
          <div id="st-sndw" style="margin:0 0 10px" hidden><b>Sound track</b> <span class="smkv-dim2">(kept for this video; who is talking is heard in it too)</span><br><select id="st-snd" style="margin-top:4px;max-width:100%"></select></div>
          <div style="margin:0 0 10px"><label class="smkv-check" title="Your PC also works out who speaks when (pyannote, as for translations). It's kept for this video, so translating it later knows who is talking (ครับ/ค่ะ…) without listening again."><input type="checkbox" id="st-dia"${t.pc ? '' : ' disabled'}> who is talking too <span class="smkv-dim2">(your PC only — helps translating it later)</span></label><br>
            <label class="smkv-check" title="Skip the videos that have any subtitles already (their own, a .srt beside them, or translated)"><input type="checkbox" id="st-bare" checked> only videos without subtitles</label><br>
            <label class="smkv-check" title="Also the videos heard before — that track is replaced"><input type="checkbox" id="st-redo"> make them again</label></div>
          <div style="display:flex;gap:8px;justify-content:flex-end"><button class="smkv-btn2" id="st-stop" hidden>Cancel</button><button class="smkv-primary" id="st-go"${first ? '' : ' disabled'}>🎙 Make subtitles</button></div>
          <div id="st-st" style="margin-top:12px"></div>
          ${o.eps && o.eps.length ? `<details id="st-eps" style="margin-top:12px"><summary style="cursor:pointer"><b>Episodes</b> <span class="smkv-dim2">— one at a time, with the options above</span></summary><div id="st-epsbox"></div></details>` : ''}`;
        const engNow = () => (body.querySelector('input[name=st-eng]:checked') || {}).value;
        const dia = body.querySelector('#st-dia');
        const engChanged = () => { dia.disabled = engNow() !== 'pc'; if (dia.disabled) dia.checked = false; };
        body.querySelectorAll('input[name=st-eng]').forEach((r) => r.addEventListener('change', engChanged)); engChanged();
        const req = (ep) => ({ transcribe: true, lib: o.lib || '', show: o.show || '', paths: ep ? [ep.path] : o.paths || [], title: '🎙 ' + (ep ? `${o.title} — ${epName(ep)}` : o.title),
          engine: engNow(), spoken: body.querySelector('#st-lang').value, diarize: dia.checked, bare: !ep && body.querySelector('#st-bare').checked, redo: body.querySelector('#st-redo').checked, hints: body.querySelector('#st-hints').value });
        let heard = {}, sounds = {}, epSeason = o.season, jobRunning = false;
        // which sound track to listen to: by itself (one in the language spoken, else the default one,
        // else the first) or picked for the video — kept on the server
        const sndName = (a) => `${a.index + 1}. ${esc((a.language || 'und').toUpperCase())} · ${esc(a.codec)}${a.layout ? ' ' + esc(a.layout) : ''}${a.title ? ' · ' + esc(a.title) : ''}${a.default ? ' · default' : ''}`;
        const sndOpts = (audio, cur) => `<option value="">by itself</option>${audio.map((a) => `<option value="${a.index}"${cur === a.index ? ' selected' : ''}>${sndName(a)}</option>`).join('')}`;
        async function sndPin(p, v) {
          try { await apiPost('admin/subtr/sound', { path: p, track: v === '' ? null : +v }); } catch (x) { return toast(x.message); }
          if (v === '') delete sounds[p]; else sounds[p] = +v;
          toast(v === '' ? 'Chosen by itself: the language spoken, else the default track' : 'This video will be listened to on that track', 2200);
        }
        if (!o.show && o.paths && o.paths.length === 1) apiPost('admin/subtr/sources', { paths: o.paths }).then((s) => {
          if (!s.audio || s.audio.length < 2) return;
          const sel = body.querySelector('#st-snd'), p = o.paths[0];
          sel.innerHTML = sndOpts(s.audio, (s.sounds || {})[p]);
          body.querySelector('#st-sndw').hidden = false;
          sel.onchange = () => sndPin(p, sel.value);
        }).catch(() => {});
        async function epSnd(sel) {
          if (sel.dataset.loaded) return;
          sel.dataset.loaded = '1';
          const p = sel.closest('tr').dataset.p;
          let d; try { d = await apiPost('admin/subtr/sources', { paths: [p] }); } catch (x) { return toast(x.message); }
          sel.innerHTML = sndOpts(d.audio || [], sounds[p]);
          if ((d.audio || []).length < 2) sel.insertAdjacentHTML('beforeend', '<option disabled>(only one sound track)</option>');
        }
        const epsBox = body.querySelector('#st-epsbox');
        function drawEps() {
          if (!epsBox) return;
          const seasons = [...new Set(o.eps.map((e) => e.season))].sort((a, b) => a - b);
          if (!seasons.includes(epSeason)) epSeason = seasons[0];
          epsBox.innerHTML = `${seasons.length > 1 ? `<select id="st-epseason" style="margin-top:6px">${seasons.map((n) => `<option value="${n}"${n === epSeason ? ' selected' : ''}>${n ? 'Season ' + n : 'No season'}</option>`).join('')}</select>` : ''}
            <table class="smkv-intro-t"><tr><th>Episode</th><th title="The sound track to listen to — “by itself”: one in the language spoken, else the default one; a pick is kept">Sound</th><th>From audio</th><th></th></tr>${o.eps.filter((e) => e.season === epSeason).map((e) => { const h = heard[e.path];
              return `<tr data-p="${esc(e.path)}"><td>${esc(epName(e))}${e.episodeTitle ? `<div class="smkv-dim2">${esc(e.episodeTitle)}</div>` : ''}</td>
                <td><select class="st-ep-snd" style="max-width:150px">${sounds[e.path] != null ? `<option value="${sounds[e.path]}" selected>📌 track ${sounds[e.path] + 1}</option>` : ''}<option value="">by itself</option>${sounds[e.path] == null ? '<option value="" disabled>(click to see its tracks)</option>' : ''}</select></td>
                <td>${h ? `✓ ${esc((h.lang || '').toUpperCase())} · ${h.lines} lines <span class="smkv-dim2">· ${esc(h.model || h.engine)}</span>` : '<span class="smkv-dim2">—</span>'}</td>
                <td><button class="smkv-btn2 st-ep-go" title="This episode only (made again only with “make them again”)"${first ? '' : ' disabled'}>🎙</button></td></tr>`; }).join('')}</table>`;
          const sel = epsBox.querySelector('#st-epseason');
          if (sel) sel.onchange = () => { epSeason = +sel.value; drawEps(); };
          epsBox.querySelectorAll('.st-ep-go').forEach((b) => { b.disabled = jobRunning || !first; b.onclick = () => start(o.eps.find((e) => e.path === b.closest('tr').dataset.p)); });
          epsBox.querySelectorAll('.st-ep-snd').forEach((x) => { x.onfocus = x.onmousedown = x.onmouseenter = () => epSnd(x); x.onchange = () => sndPin(x.closest('tr').dataset.p, x.value); });
        }
        const loadHeard = () => apiPost('admin/subtr/sources', { lib: o.lib || '', show: o.show || '', paths: o.show ? [] : o.paths || [] }).then((s) => { heard = s.heard || {}; sounds = s.sounds || {}; drawEps(); }).catch(() => {});
        if (epsBox) loadHeard();
        const st = body.querySelector('#st-st'), go = body.querySelector('#st-go'), stop = body.querySelector('#st-stop');
        const isMine = (j) => j && j.heard && (o.show ? j.lib === o.lib && j.show === o.show : j.title === '🎙 ' + o.title);
        let ended;
        async function poll() {
          if (closed) return;
          if (gone()) { closed = true; if (o.done) o.done(); return; }
          let j = null; try { j = (await api('admin/subtr')).job; } catch (_) {}
          const mine = isMine(j), running = j && !j.finished;
          go.disabled = !!running || !first; stop.hidden = !(running && mine); jobRunning = !!running;
          if (epsBox) epsBox.querySelectorAll('.st-ep-go').forEach((b) => { b.disabled = jobRunning || !first; });
          if (ended === undefined) ended = j && !running ? j.started : null;
          else if (j && mine && !running && j.started !== ended) { ended = j.started; loadHeard(); }
          if (!j || (!mine && !running)) st.innerHTML = '';
          else if (!mine) st.innerHTML = `<div class="smkv-dim2">Busy with ${esc(j.title)} — this one can start when it's done.</div>`;
          else {
            const pct = j.lines ? Math.round(j.linesDone / j.lines * 100) : 0;
            st.innerHTML = `<div class="smkv-dim2">${running ? `File ${j.done + 1} of ${j.files}${j.current ? ' — ' + esc(j.current.split('/').pop()) : ''}${j.lines ? ` · part ${j.linesDone + 1} of ${j.lines}` : ''}${j.phase === 'waiting' || !j.lines ? stepOf(j) : ''}`
              : `Done — ${j.translated} made${j.skipped ? `, ${j.skipped} skipped` : ''}${j.failed ? `, ${j.failed} failed` : ''}${j.cancelled ? ' (cancelled)' : ''}. Pick “From audio” under 💬 in the player.`}</div>
              ${running ? `<div class="smkv-pbar" style="position:relative;height:6px;border-radius:3px;margin:6px 0"><i style="width:${pct}%"></i></div>` : ''}
              ${j.log && j.log.length ? `<details class="log"${(logOpen(st) ?? !running) ? ' open' : ''} style="margin:6px 0"><summary class="smkv-dim2" style="cursor:pointer">Log</summary><pre style="font-size:11.5px;max-height:180px;overflow:auto;white-space:pre-wrap">${esc(j.log.join('\n'))}</pre></details>` : ''}`;
          }
          timer = setTimeout(poll, running ? 1500 : 3000);
        }
        async function start(ep) {
          try { await apiPost('admin/subtr/start', req(ep)); } catch (x) { return toast(x.message); }
          clearTimeout(timer); poll();
        }
        go.onclick = () => start();
        stop.onclick = async () => { try { await apiPost('admin/subtr/cancel', {}); } catch (_) {} };
        poll();
      });
    }

    function splitDialog(lib, d, key, eps, sh) {
      const p = splitParts(d, key, eps, sh);
      const where = (list) => esc([...new Set(list.map((e) => e.dir || '/'))].join(', '));
      const info = (list) => `${list.length} file${list.length > 1 ? 's' : ''} · ${[...new Set(list.map((e) => e.season))].sort((a, b) => a - b).map((s) => s ? 'S' + s : 'no season').join(' ')}`;
      const filesOf = (k) => d.items.filter((it) => it.show === k);
      const row = (name, value, html) => `<label class="smkv-splitrow"><input type="checkbox" name="${name}" value="${esc(value)}"> <span>${html}</span></label>`;
      const own = eps.filter((e) => !e.mergedFrom);
      detailModal(`<h2>Split / join — ${esc(sh.title || key)}</h2>
        <form id="smkv-spf">
          ${p.auto.size ? `<div class="smkv-dim2" style="margin:10px 0 4px">Joined automatically (TMDB matched these to the same series). Stays: <b>${where(own)}</b> (${info(own)})</div>
            ${[...p.auto].map(([k, list]) => row('split', k, `Split off <b>${where(list)}</b> — ${info(list)}`)).join('')}` : ''}
          ${p.hand.length ? `<div class="smkv-dim2" style="margin:12px 0 4px">Grouped by hand (“Group as series” / ✎)</div>
            ${row('hand', '1', `Reset these ${p.hand.length} files to automatic — <b>${where(p.hand)}</b>`)}` : ''}
          ${p.apart.length || p.selfApart ? `<div class="smkv-dim2" style="margin:12px 0 4px">Kept apart (split before)</div>
            ${p.apart.map((k) => row('join', k, `Join <b>${esc((d.shows[k] || {}).title || k)}</b> into this — ${where(filesOf(k))} (${info(filesOf(k))})`)).join('')}
            ${p.selfApart ? row('join', key, 'Let this series join others matched to the same TMDB series again') : ''}` : ''}
        </form>
        <div class="smkv-dim2" style="margin-top:10px">Split parts stay apart on later scans, until you join them again here.</div>
        <div style="display:flex;gap:8px;justify-content:flex-end;margin-top:14px"><button class="smkv-btn2" id="smkv-spno">Cancel</button><button class="smkv-primary" id="smkv-spok">Apply</button></div>`,
        (root, close) => {
          root.querySelector('#smkv-spno').onclick = close;
          root.querySelector('#smkv-spok').onclick = async () => {
            const f = root.querySelector('#smkv-spf');
            const picked = (n) => [...f.querySelectorAll(`input[name=${n}]:checked`)].map((i) => i.value);
            const split = picked('split'), join = picked('join'), hand = picked('hand').length > 0;
            if (!split.length && !join.length && !hand) return toast('Tick what to split or join');
            const ok = root.querySelector('#smkv-spok'); ok.disabled = true;
            try {
              if (split.length) await apiPost('meta/merge', { lib, keys: split, apart: true });
              if (join.length) await apiPost('meta/merge', { lib, keys: join, apart: false });
              if (hand) {
                for (const e of p.hand) {
                  const left = Object.assign({}, (d.edits || {})[e.path] || {});
                  delete left.showTitle; delete left.season; delete left.episode;
                  await apiPost('meta/edit', { lib: e.path.split('/')[0], key: e.path, fields: Object.keys(left).length ? left : null });
                }
              }
              close();
              location.hash = `#/lib/${encodeURIComponent(lib)}`; // this series may not exist as it was
              reloadAfterEdit(lib, 'Done — rescanning…');
            } catch (x) { toast(x.message, 5000); ok.disabled = false; }
          };
        });
    }

    async function showView(lib, key) {
      const d = await libData(lib);
      const eps = d.items.filter((it) => it.show === key).sort(epSort);
      const sh = (d.shows || {})[key] || { title: eps[0]?.title || key };
      const seasons = [...new Set(eps.map((e) => e.season))].sort((a, b) => a - b);
      let next = nextUp(eps);
      let season = lsGet('season:' + lib + ':' + key, next ? next.season : seasons[0]);
      if (!seasons.includes(season)) season = seasons[0];
      setToolbar(`<a class="smkv-back" href="#/lib/${encodeURIComponent(lib)}">← ${esc((BR.libs.find((l) => l.id === lib) || {}).name || 'Back')}</a>`, draw);
      const missing = missingCount(d, sh, eps);
      function draw() {
        next = nextUp(eps);
        const rows = eps.filter((e) => e.season === season && matchQ(e.episodeTitle, e.name, e.episodeOverview)).map((e) => ({ n: e.episode || 0, e }))
          .concat(searchQ ? [] : missingEps(d, sh, eps, season).map((m) => ({ n: m.episode, m })))
          .sort((a, b) => a.n - b.n || (a.e ? 0 : 1));
        view.innerHTML = `
          <div class="smkv-showhead"${sh.backdrop ? ` style="background-image:linear-gradient(90deg,#0d0f13 30%,rgba(13,15,19,.6)),url('${esc(sh.backdrop)}')"` : ''}>
            ${sh.poster ? `<img class="smkv-dposter" src="${esc(sh.poster)}">` : ''}
            <div><h2>${esc(sh.title)}</h2>
              <div class="smkv-facts">${[sh.year, sh.rating ? '★ ' + sh.rating.toFixed(1) : '', eps.length + (eps.length > 1 ? ' files' : ' file'), missing ? `<span class="smkv-miss">${missing} episode${missing > 1 ? 's' : ''} missing</span>` : ''].filter(Boolean).join(' · ')}</div>
              <div class="smkv-chips">${(sh.genres || []).map((g) => `<a href="#/lib/${encodeURIComponent(lib)}/${encodeURIComponent(g)}">${esc(g)}</a>`).join('')}</div>
              ${sh.overview ? `<p class="smkv-ov">${esc(sh.overview)}</p>` : ''}
              <div class="smkv-raw">${esc(tmdbTag(sh.tmdbId || 0))} · series key “${esc(key)}” · parsed title “${esc(eps[0]?.title || '')}”</div>
              <div class="smkv-showbtns">${next ? `<button class="smkv-primary" id="smkv-next">▶ ${next.pos ? 'Resume' : 'Play'} S${next.season}E${next.episode}${next.episodeTitle ? ' · ' + esc(next.episodeTitle) : ''}</button>` : ''}<span class="smkv-trlslot"></span></div>
              ${canEditLib(lib) ? `<div class="smkv-admin-row">${sh.tmdbId ? 'TMDB #' + sh.tmdbId : 'Not matched'} · <a href="#" class="smkv-fix">✎ Edit show / fix match…</a>${splitParts(d, key, eps, sh).any ? ' · <a href="#" class="smkv-split">⇆ Split / join…</a>' : ''}</div>` : ''}${BR.me && BR.me.admin ? `<div class="smkv-admin-row">⏭ Skip intro: ${(() => { const n = eps.filter((e) => e.introEnd).length, c = eps.filter((e) => e.creditsStart).length; return n || c ? `intro in ${n} of ${eps.length}, credits in ${c}` : 'not looked for yet'; })()} · <a href="#" class="smkv-intro">Find intros &amp; credits…</a></div><div class="smkv-admin-row">🌐 Subtitles · <a href="#" class="smkv-subtr">Translate…</a>${BR.me.stt ? ' · <a href="#" class="smkv-stt">🎙 From audio…</a>' : ''}</div>` : ''}
            </div>
          </div>
          ${castRow(sh.cast)}
          <div class="smkv-tabs">${seasons.map((s) => `<button data-s="${s}" class="${s === season ? 'on' : ''}">${s ? 'Season ' + s : 'Other'}${eps.filter((e) => e.season === s).every((e) => e.done) ? ' ✓' : ''}</button>`).join('')}
            ${guest() ? '' : (() => { const se = eps.filter((e) => e.season === season), all = se.length && se.every((e) => e.done);
              return `<span style="flex:1"></span><button class="smkv-seasondone" data-x="1" title="${all ? 'Take the ✓ off every episode of this season' : 'Put a ✓ on every episode of this season'}">${all ? '○ Season not watched' : '✓ Mark season watched'}</button>`; })()}</div>
          <div class="smkv-eps">${rows.map(({ e, m }) => m ? `
            <div class="smkv-ep smkv-skel${m.future ? ' future' : ''}" title="${m.future ? 'Not aired yet' : 'Not on the server yet'}">
              <div class="smkv-still"><span>${m.future ? '🗓' : '＋'}</span></div>
              <div style="flex:1"><b>E${m.episode}${m.meta && m.meta.title ? ' · ' + esc(m.meta.title) : ''}</b>
                <div class="smkv-dim2">${m.future ? `Airs ${esc(m.meta.aired)}` : `Missing${m.meta && m.meta.aired ? ' · aired ' + esc(m.meta.aired) : ''}`}</div></div>
            </div>` : `
            <div class="smkv-ep" data-p="${esc(e.path)}">
              <div class="smkv-still">${e.still ? `<img loading="lazy" src="${esc(e.still)}">` : '<span>▶</span>'}${progressBar(e)}</div>
              <div style="flex:1"><b>${e.episode ? epLabel(e) + ' · ' : ''}${esc(e.episodeTitle || e.name)}</b>${guest() ? '' : `<button class="smkv-epedit smkv-epdone${e.done ? ' on' : ''}" data-p="${esc(e.path)}" title="${e.done ? esc(doneWhen(e.done)) + ' — click to mark it not watched' : 'Mark watched'}">${e.done ? '✓' : '○'}</button>`}${guest() ? '' : `<button class="smkv-epedit smkv-epon" data-p="${esc(e.path)}" data-t="${esc(sh.title + ' · ' + (e.episode ? epLabel(e) + ' · ' : '') + (e.episodeTitle || e.name))}" title="Play on another device or a TV">📺</button>`}${canEditLib(lib) ? `<button class="smkv-epedit" data-p="${esc(e.path)}" title="Edit episode">✎</button>` : ''}${canDelete(lib) ? `<button class="smkv-epedit smkv-epdel" data-p="${esc(e.path)}" title="Delete this episode file">🗑</button>` : ''}
                <div class="smkv-dim2">${[e.duration ? fmtTime(e.duration) : '', e.pos ? 'watched to ' + fmtTime(e.pos) : '', e.done && !e.pos ? '✓ ' + doneWhen(e.done) : ''].filter(Boolean).join(' · ')}</div>
                ${rawNames([e], (e.dir ? e.dir + '/ · ' : '') + `S${e.season}E${e.episode}${e.episodeEnd ? '–E' + e.episodeEnd : ''}`)}
                ${e.episodeOverview ? `<p>${esc(e.episodeOverview)}</p>` : ''}</div>
            </div>`).join('')}</div>`;
        view.querySelectorAll('.smkv-tabs button[data-s]').forEach((b) => b.onclick = () => { season = +b.dataset.s; lsSet('season:' + lib + ':' + key, season); draw(); });
        view.querySelectorAll('.smkv-ep[data-p]').forEach((r) => r.onclick = () => playVideo(r.dataset.p));
        view.querySelectorAll('.smkv-epon').forEach((b) => b.onclick = (ev) => { ev.stopPropagation(); playOn(b.dataset.p, b.dataset.t); });
        view.querySelectorAll('.smkv-epdone').forEach((b) => b.onclick = async (ev) => {
          ev.stopPropagation();
          const e = eps.find((x) => x.path === b.dataset.p);
          if (await setWatched(lib, [e.path], !e.done)) draw();
        });
        const sd = view.querySelector('.smkv-seasondone');
        if (sd) sd.onclick = async () => {
          const se = eps.filter((e) => e.season === season), on = !se.every((e) => e.done);
          if (await setWatched(lib, se.map((e) => e.path), on)) draw();
        };
        const n = view.querySelector('#smkv-next');
        if (n) n.onclick = () => playVideo(next.path);
        trailerButton(view.querySelector('.smkv-trlslot'), { lib, show: key }, sh.title);
        wlButton(view.querySelector('.smkv-wlslot'), { lib, show: key });
        const spl = view.querySelector('.smkv-split');
        if (spl) spl.onclick = (ev) => { ev.preventDefault(); splitDialog(lib, d, key, eps, sh); };
        const intro = view.querySelector('.smkv-intro');
        if (intro) intro.onclick = (ev) => { ev.preventDefault(); introDialog(lib, key, sh.title || key, () => showView(lib, key)); };
        const str = view.querySelector('.smkv-subtr');
        if (str) str.onclick = (ev) => { ev.preventDefault(); subtrDialog({ lib, show: key, title: sh.title || key, eps, season, done: () => showView(lib, key) }); };
        const stt = view.querySelector('.smkv-stt');
        if (stt) stt.onclick = (ev) => { ev.preventDefault(); sttDialog({ lib, show: key, title: sh.title || key, eps, season, done: () => showView(lib, key) }); };
        const fix = view.querySelector('.smkv-fix');
        if (fix) fix.onclick = (ev) => {
          ev.preventDefault();
          editDialog({ lib, title: sh.title, search: 'tv', query: eps[0]?.title || sh.title, year: sh.year, target: { show: key }, keys: ['show:' + key],
            fields: { title: sh.title || '', year: sh.year || '', genres: (sh.genres || []).join(', '), overview: sh.overview || '', poster: sh.poster || '', backdrop: sh.backdrop || '' } });
        };
        view.querySelectorAll('.smkv-epdel').forEach((b) => b.onclick = (ev) => {
          ev.stopPropagation();
          const e = eps.find((x) => x.path === b.dataset.p);
          deleteFiles([e.path], `S${e.season}E${e.episode} (${e.name})`);
        });
        view.querySelectorAll('.smkv-epedit:not(.smkv-epdel):not(.smkv-epdone)').forEach((b) => b.onclick = (ev) => {
          ev.stopPropagation();
          const e = eps.find((x) => x.path === b.dataset.p);
          editDialog({ lib, title: e.name, keys: [e.path], fields: { showTitle: e.title || sh.title, season: e.season, episode: e.episode, episodeTitle: e.episodeTitle || '', episodeOverview: e.episodeOverview || '', still: e.still || '' } });
        });
      }
      draw();
    }

    // ------------------------------------------------------------ music
    const albumKey = (it) => (it.albumArtist || it.artist || '') + '\u0001' + (it.album || it.dir || '');
    const trackSort = (a, b) => (a.disc || 0) - (b.disc || 0) || (a.track || 0) - (b.track || 0) || a.name.localeCompare(b.name);

    function albumsOf(items) {
      const m = new Map();
      for (const it of items) {
        const k = albumKey(it);
        if (!m.has(k)) m.set(k, { key: k, album: it.album || it.dir || '(no album)', artist: it.albumArtist || it.artist || 'Unknown artist', cover: it.cover, year: it.year, genres: new Set(), tracks: [], added: 0, owners: new Set() });
        const a = m.get(k);
        a.owners.add(ownerOfPath(it.path));
        a.tracks.push(it); a.added = Math.max(a.added, it.added); if (!a.cover && it.cover) a.cover = it.cover; if (!a.year && it.year) a.year = it.year;
        (it.genres || []).forEach((g) => a.genres.add(g));
      }
      return [...m.values()];
    }

    // Music → Songs in order of (remembered): artist, album artist, title, recently added
    const SONG_SORTS = { artist: 'Artist', albumArtist: 'Album artist', title: 'Title', added: 'Recently added' };
    function songOrder(by) {
      const txt = (a, b) => (a || '').localeCompare(b || '', undefined, { sensitivity: 'base' });
      const album = (a, b) => (a.album || '').localeCompare(b.album || '') || trackSort(a, b);
      const title = (t) => t.title || t.name;
      if (by === 'albumArtist') return (a, b) => txt(a.albumArtist || a.artist, b.albumArtist || b.artist) || album(a, b);
      if (by === 'title') return (a, b) => txt(title(a), title(b)) || txt(a.artist, b.artist);
      if (by === 'added') return (a, b) => (b.added || 0) - (a.added || 0) || album(a, b);
      return (a, b) => txt(a.artist, b.artist) || album(a, b);
    }
    const mbase = (lib) => lib === '_all' ? '#/music' : '#/lib/' + encodeURIComponent(lib);
    const ownerBadge = (a) => { const o = [...a.owners].filter(Boolean); return o.length ? '👤 ' + (o.length > 1 ? o.length + ' people' : o[0]) : ''; };
    async function musicView(lib, tab, arg) {
      const d = await libData(lib);
      const tabs = { albums: 'Albums', artists: 'Artists', genres: 'Genres', songs: 'Songs' };
      setToolbar(`<div class="smkv-tabs inline">${Object.entries(tabs).map(([k, v]) => `<a href="${mbase(lib)}/${k}" class="${k === tab ? 'on' : ''}">${v}</a>`).join('')}</div>
        ${tab === 'songs' ? `<select id="smkv-ssort" title="Songs in order of">${Object.entries(SONG_SORTS).map(([k, v]) => `<option value="${k}">${v}</option>`).join('')}</select>` : ''}
        <button id="smkv-shuffle" title="Shuffle everything">🔀 Shuffle all</button>`, draw);
      $('#smkv-shuffle').onclick = () => playQueue(shuffle([...d.items]), 0);
      const ss = $('#smkv-ssort');
      if (ss) { ss.value = SONG_SORTS[lsGet('songSort', 'artist')] ? lsGet('songSort', 'artist') : 'artist'; ss.onchange = () => { lsSet('songSort', ss.value); draw(); }; }
      const albums = albumsOf(d.items);
      function draw() {
        if (tab === 'albums' || (tab === 'genres' && arg)) {
          const list = albums.filter((a) => (!arg || a.genres.has(arg)) && matchQ(a.album, a.artist, String(a.year || ''))).sort((a, b) => b.added - a.added);
          const pg = pageOf(`albums:${lib}:${arg || ''}`, 'cards', list.length, searchQ);
          const inGenre = arg ? albums.filter((a) => a.genres.has(arg)) : albums;
          view.innerHTML = (arg ? `<h3 class="smkv-h">${esc(arg)}</h3>` : '') + countLine(list.length, inGenre.length, 'album', 'albums', `${fmtN(inGenre.reduce((n, a) => n + a.tracks.length, 0))} songs`) + (list.length ? paged(pg, `<div class="smkv-grid sq">${list.slice(pg.from, pg.to).map((a) => posterCard({ key: a.key, title: a.album, sub: a.artist + (a.year ? ' · ' + a.year : ''), img: coverUrl(a.cover), square: true, badge: ownerBadge(a), raw: rawNames(a.tracks, a.tracks[0]?.dir ? a.tracks[0].dir + '/' : '') })).join('')}</div>`) : '<div class="smkv-dim">No albums</div>');
          bindCards(view, (k) => (location.hash = `#/album/${encodeURIComponent(lib)}/${encodeURIComponent(k)}`));
          bindPager(view, draw);
        } else if (tab === 'artists') {
          const artists = new Map();
          for (const a of albums) {
            if (!artists.has(a.artist)) artists.set(a.artist, { name: a.artist, cover: a.cover, albums: 0, tracks: 0 });
            const x = artists.get(a.artist); x.albums++; x.tracks += a.tracks.length; if (!x.cover) x.cover = a.cover;
          }
          const list = [...artists.values()].filter((a) => matchQ(a.name)).sort((a, b) => a.name.localeCompare(b.name));
          const pg = pageOf('artists:' + lib, 'cards', list.length, searchQ);
          view.innerHTML = countLine(list.length, artists.size, 'artist', 'artists') + paged(pg, `<div class="smkv-grid sq">${list.slice(pg.from, pg.to).map((a) => posterCard({ key: a.name, title: a.name, sub: `${a.albums} album${a.albums > 1 ? 's' : ''} · ${a.tracks} songs`, img: coverUrl(a.cover), square: true })).join('')}</div>`);
          view.querySelectorAll('.smkv-poster').forEach((p) => p.classList.add('round'));
          bindCards(view, (k) => (location.hash = `#/artist/${encodeURIComponent(lib)}/${encodeURIComponent(k)}`));
          bindPager(view, draw);
        } else if (tab === 'genres') {
          const g = new Map();
          for (const a of albums) for (const x of (a.genres.size ? a.genres : ['Unknown'])) g.set(x, (g.get(x) || 0) + 1);
          view.innerHTML = countLine([...g.keys()].filter((n) => matchQ(n)).length, g.size, 'genre', 'genres') + `<div class="smkv-chips big">${[...g.entries()].filter(([n]) => matchQ(n)).sort().map(([n, c]) => `<a href="${mbase(lib)}/genres/${encodeURIComponent(n)}">${esc(n)} <small>${c}</small></a>`).join('')}</div>`;
        } else {
          const by = $('#smkv-ssort') ? $('#smkv-ssort').value : 'artist';
          const list = d.items.filter((t) => matchQ(t.title, t.artist, t.album)).sort(songOrder(by));
          const pg = pageOf('songs:' + lib, 'songs', list.length, searchQ + '|' + by);
          const secs = list.reduce((n, t) => n + (t.duration || 0), 0);
          const long = secs >= 86400 ? `${Math.floor(secs / 86400)} d ${Math.round((secs % 86400) / 3600)} h` : secs >= 3600 ? `${Math.floor(secs / 3600)} h ${Math.round((secs % 3600) / 60)} min` : `${Math.round(secs / 60)} min`;
          view.innerHTML = countLine(list.length, d.items.length, 'song', 'songs', secs ? long : '')
            + (list.length ? paged(pg, trackTable(list, true, lib, pg.from, pg.to)) : '<div class="smkv-dim">No songs</div>');
          bindTracks(view, list, lib); // the whole list: playing one plays on past this page
          bindPager(view, draw);
        }
      }
      draw();
    }

    // [from, to): the part shown (a page); data-i stays the index in the whole list
    function trackTable(list, showAlbum, editLib, from = 0, to = list.length) {
      return `<table class="smkv-tracks">${list.slice(from, to).map((t, k, _a, i = from + k) => `<tr data-i="${i}" class="${A.cur && A.cur.path === t.path ? 'on' : ''}">
        <td class="n">${t.track || ''}</td><td><b>${esc(t.title || t.name)}</b>${rawNames([t], t.dir)}${showAlbum ? `<div class="smkv-dim2">${esc(t.artist || '')}${t.album ? ' · ' + esc(t.album) : ''}${ownerOfPath(t.path) ? ` · <span class="smkv-from">👤 ${esc(ownerOfPath(t.path))}</span>` : ''}</div>` : (t.artist && t.artist !== t.albumArtist ? `<div class="smkv-dim2">${esc(t.artist)}</div>` : '')}</td>
        <td class="d">${t.duration ? fmtTime(t.duration) : ''}</td><td class="e"><button class="smkv-tadd" data-i="${i}" title="Play next · add to queue · add to a playlist">＋</button>${canSave() ? `<a class="smkv-tdl" href="${esc(dlUrl(t.path))}" download title="Save to this computer" onclick="event.stopPropagation()">⬇</a>` : ''}</td>${editLib && canEditPath(t.path) ? `<td class="e"><button class="smkv-tedit" data-i="${i}" title="Edit tags">✎</button></td>` : ''}</tr>`).join('')}</table>`;
    }
    const canSave = () => !!(BR.me && (BR.me.offline || BR.me.admin));
    const dlUrl = (path) => { const u = new URL('api/download', BASE); u.searchParams.set('path', path); return u.href; };
    // several files as one .zip (the browser saves it; the page stays)
    function downloadZip(tracks, name, numbered) {
      const f = document.createElement('form');
      f.method = 'POST'; f.action = new URL('api/download/zip', BASE).href; f.style.display = 'none';
      const add = (k, v) => { const i = document.createElement('input'); i.type = 'hidden'; i.name = k; i.value = v; f.appendChild(i); };
      add('name', name); if (numbered) add('numbered', '1');
      tracks.forEach((t) => add('path', t.path));
      document.body.appendChild(f); f.submit(); f.remove();
      toast(`Preparing ${tracks.length} songs…`);
    }
    function bindAdd(root, list) {
      root.querySelectorAll('.smkv-tadd').forEach((b) => b.onclick = (ev) => { ev.stopPropagation(); addToPlaylist([list[+b.dataset.i]], b, { list, index: +b.dataset.i }); });
    }
    function bindTracks(root, list, lib) {
      root.querySelectorAll('.smkv-tracks tr').forEach((tr) => tr.onclick = () => playQueue(list, +tr.dataset.i));
      bindAdd(root, list);
      root.querySelectorAll('.smkv-tedit').forEach((b) => b.onclick = (ev) => {
        ev.stopPropagation();
        const t = list[+b.dataset.i];
        editDialog({ lib: lib && lib !== '_all' ? lib : t.path.split('/')[0], title: t.title || t.name, keys: [t.path],
          fields: { title: t.title || '', artist: t.artist || '', album: t.album || '', albumArtist: t.albumArtist || '', track: t.track || '', disc: t.disc || '', year: t.year || '', genres: (t.genres || []).join(', ') } });
      });
    }

    async function albumView(lib, key) {
      const d = await libData(lib);
      const a = albumsOf(d.items).find((x) => x.key === key);
      setToolbar(`<a class="smkv-back" href="${mbase(lib)}/albums">← Albums</a>`, draw);
      if (!a) { view.innerHTML = '<div class="smkv-dim">Album not found</div>'; return; }
      a.tracks.sort(trackSort);
      function draw() {
        const total = a.tracks.reduce((s, t) => s + (t.duration || 0), 0);
        view.innerHTML = `<div class="smkv-albumhead">
            <div class="smkv-poster sq big">${a.cover ? `<img src="${esc(coverUrl(a.cover))}">` : `<span>${esc(a.album)}</span>`}</div>
            <div><div class="smkv-dim2">ALBUM</div><h2>${esc(a.album)}</h2>
              <div class="smkv-facts"><a href="#/artist/${encodeURIComponent(lib)}/${encodeURIComponent(a.artist)}">${esc(a.artist)}</a>${a.year ? ' · ' + a.year : ''} · ${a.tracks.length} songs · ${fmtTime(total)}</div>
              ${fromTxt(a.owners) ? `<div class="smkv-dim2" style="margin:2px 0 6px">📦 ${esc(fromTxt(a.owners))}</div>` : ''}
              <div class="smkv-chips">${[...a.genres].map((g) => `<a href="${mbase(lib)}/genres/${encodeURIComponent(g)}">${esc(g)}</a>`).join('')}</div>
              <button class="smkv-primary" id="smkv-playall">▶ Play</button> <button id="smkv-shufall">🔀 Shuffle</button> <button id="smkv-pladd" title="Play next, add to queue, or add to a playlist">＋ Queue / playlist</button>${canSave() ? ' <button id="smkv-zip" title="Save the album to this computer (.zip)">⬇ Download</button>' : ''}
              ${a.tracks.every((t) => canEditPath(t.path)) ? '<button id="smkv-aedit">✎ Edit album</button>' : ''}${BR.me && BR.me.admin ? ' <button id="smkv-atr" title="Translate the album\'s lyrics (admins)">🌐 Lyrics</button>' : ''}</div></div>
          ${trackTable(a.tracks.filter((t) => matchQ(t.title, t.artist)), false, lib)}`;
        const ae = $('#smkv-aedit');
        if (ae) ae.onclick = () => editDialog({ lib: lib !== '_all' ? lib : a.tracks[0].path.split('/')[0], title: a.album, keys: a.tracks.map((t) => t.path),
          fields: { album: a.album, albumArtist: a.artist, year: a.year || '', genres: [...a.genres].join(', '), cover: '' } });
        bindTracks(view, a.tracks.filter((t) => matchQ(t.title, t.artist)), lib);
        $('#smkv-playall').onclick = () => playQueue(a.tracks, 0);
        $('#smkv-shufall').onclick = () => playQueue(shuffle([...a.tracks]), 0);
        $('#smkv-pladd').onclick = (e) => addToPlaylist(a.tracks, e.currentTarget);
        if ($('#smkv-zip')) $('#smkv-zip').onclick = () => downloadZip(a.tracks, `${a.artist} - ${a.album}`);
        if ($('#smkv-atr')) $('#smkv-atr').onclick = () => subtrDialog({ music: true, paths: a.tracks.map((t) => t.path), title: a.album });
      }
      draw();
    }

    async function artistView(lib, name) {
      const d = await libData(lib);
      const albums = albumsOf(d.items).filter((a) => a.artist === name).sort((a, b) => (b.year || 0) - (a.year || 0));
      const songs = d.items.filter((t) => t.artist === name || t.albumArtist === name).sort((a, b) => (a.album || '').localeCompare(b.album || '') || trackSort(a, b));
      setToolbar(`<a class="smkv-back" href="${mbase(lib)}/artists">← Artists</a>`, draw);
      function draw() {
        view.innerHTML = `<div class="smkv-albumhead"><div class="smkv-poster sq big round">${albums[0]?.cover ? `<img src="${esc(coverUrl(albums[0].cover))}">` : `<span>${esc(name)}</span>`}</div>
            <div><div class="smkv-dim2">ARTIST</div><h2>${esc(name)}</h2><div class="smkv-facts">${albums.length} albums · ${songs.length} songs</div>
            <button class="smkv-primary" id="smkv-playall">▶ Play</button> <button id="smkv-shufall">🔀 Shuffle</button> <button id="smkv-pladd" title="Play next, add to queue, or add to a playlist">＋ Queue / playlist</button>${canSave() ? ' <button id="smkv-zip" title="Save every song to this computer (.zip)">⬇ Download</button>' : ''}</div></div>
          <h3 class="smkv-h">Albums</h3><div class="smkv-grid sq">${albums.map((a) => posterCard({ key: a.key, title: a.album, sub: String(a.year || ''), img: coverUrl(a.cover), square: true, badge: ownerBadge(a) })).join('')}</div>
          <h3 class="smkv-h">Songs</h3>${trackTable(songs.filter((t) => matchQ(t.title, t.album)), true, lib)}`;
        bindCards(view, (k) => (location.hash = `#/album/${encodeURIComponent(lib)}/${encodeURIComponent(k)}`));
        bindTracks(view, songs.filter((t) => matchQ(t.title, t.album)), lib);
        $('#smkv-playall').onclick = () => playQueue(songs, 0);
        $('#smkv-shufall').onclick = () => playQueue(shuffle([...songs]), 0);
        $('#smkv-pladd').onclick = (e) => addToPlaylist(songs, e.currentTarget);
        if ($('#smkv-zip')) $('#smkv-zip').onclick = () => downloadZip(songs, name);
      }
      draw();
    }

    // ------------------------------------------------------------ music: playlists
    // ctx: the list one song is in ({list, index}) — Play on… plays on from it
    async function addToPlaylist(tracks, anchor, ctx) {
      tracks = tracks.filter(Boolean);
      if (!tracks.length) return;
      closePops();
      let pls = [];
      try { pls = (await api('playlists')).playlists; } catch (x) { return toast(x.message); }
      const pop = document.createElement('div');
      pop.className = 'smkv-pop smkv-plpop';
      pop.innerHTML = `<div class="smkv-plh">${tracks.length > 1 ? tracks.length + ' songs' : 'Queue'}</div>
        <button data-q="next">⏭ Play next</button><button data-q="end">☰ Add to queue</button>${guest() ? '' : '<button data-po>📺 Play on…</button>'}
        <div class="smkv-plh">Add to playlist</div>
        <button data-new>＋ New playlist…</button>${pls.map((p) => `<button data-id="${esc(p.id)}">${esc(p.name)} <small>${p.count}</small></button>`).join('')}`;
      document.body.appendChild(pop);
      placePop(pop, anchor);
      const paths = tracks.map((t) => t.path);
      pop.querySelectorAll('[data-q]').forEach((b) => b.onclick = () => { closePops(); enqueue(tracks, b.dataset.q === 'next'); });
      const po = pop.querySelector('[data-po]');
      if (po) po.onclick = () => {
        closePops();
        const t = tracks[0], name = t.title || t.name;
        // several songs: those; one song from a list: that list from there on; else (no list) the TV plays its album
        const list = tracks.length > 1 ? tracks : ctx && ctx.list && ctx.list.length > 1 ? ctx.list.slice(ctx.index) : null;
        playOn(t.path, tracks.length > 1 ? `${name} + ${tracks.length - 1} more` : name, list ? list.slice(0, 500).map((x) => x.path) : null);
      };
      pop.querySelector('[data-new]').onclick = async () => {
        closePops();
        const name = prompt('Playlist name', tracks.length > 1 && tracks[0].album && tracks.every((t) => t.album === tracks[0].album) ? tracks[0].album : '');
        if (!name || !name.trim()) return;
        try { await apiPost('playlists', { name: name.trim(), tracks: paths }); toast(`Created “${name.trim()}”`); renderNav(); } catch (x) { toast(x.message); }
      };
      pop.querySelectorAll('[data-id]').forEach((b) => b.onclick = async () => {
        closePops();
        try {
          const r = await apiPost(`playlists/${encodeURIComponent(b.dataset.id)}/add`, { tracks: paths });
          toast(r.added ? `Added ${r.added > 1 ? r.added + ' songs' : ''} to “${r.playlist.name}”`.replace('Added  to', 'Added to') : `Already in “${r.playlist.name}”`);
        } catch (x) { toast(x.message); }
      });
    }
    async function playlistsView() {
      setToolbar('<button id="smkv-plnew" class="smkv-primary">＋ New playlist</button>', draw);
      const [d, r] = await Promise.all([libData('_all'), api('playlists')]);
      const byPath = new Map(d.items.map((t) => [t.path, t]));
      $('#smkv-plnew').onclick = async () => {
        const name = prompt('Playlist name');
        if (!name || !name.trim()) return;
        try { const p = await apiPost('playlists', { name: name.trim(), tracks: [] }); location.hash = '#/playlist/' + encodeURIComponent(p.id); } catch (x) { toast(x.message); }
      };
      function draw() {
        const list = r.playlists.filter((p) => matchQ(p.name));
        view.innerHTML = list.length ? `<div class="smkv-grid sq">${list.map((p) => {
          const cover = p.first.map((x) => byPath.get(x)).find((t) => t && t.cover);
          return posterCard({ key: p.id, title: p.name, sub: `${p.public ? '🌐 ' : ''}${p.count} song${p.count === 1 ? '' : 's'}`, img: cover ? coverUrl(cover.cover) : '', square: true });
        }).join('')}</div>` : '<div class="smkv-dim">No playlists yet. Press ＋ next to any song, album or artist (or on Now playing) to start one.</div>';
        bindCards(view, (k) => (location.hash = '#/playlist/' + encodeURIComponent(k)));
      }
      draw();
    }
    async function playlistView(id) {
      const [d, pl] = await Promise.all([libData('_all'), api('playlists/' + encodeURIComponent(id))]);
      const byPath = new Map(d.items.map((t) => [t.path, t]));
      const theirs = !!pl.owner; // someone else's public playlist: play it, or keep a copy
      setToolbar(theirs ? '<a class="smkv-back" href="#/music">← Listen now</a>' : '<a class="smkv-back" href="#/music/playlists">← Playlists</a>', draw);
      const counted = () => { if (theirs && !pl.counted) { pl.counted = true; api('playlists/' + encodeURIComponent(id), { play: 1 }).catch(() => {}); } };
      const save = async (tracks) => {
        try { Object.assign(pl, await apiSend('PUT', 'playlists/' + encodeURIComponent(id), { tracks })); } catch (x) { toast(x.message); }
        draw();
      };
      function draw() {
        const tracks = pl.tracks.map((p) => byPath.get(p)).filter(Boolean);
        const missing = pl.tracks.length - tracks.length;
        const total = tracks.reduce((s, t) => s + (t.duration || 0), 0);
        const cover = tracks.find((t) => t.cover);
        const shown = tracks.filter((t) => matchQ(t.title, t.artist, t.album));
        view.innerHTML = `<div class="smkv-albumhead">
            <div class="smkv-poster sq big">${cover ? `<img src="${esc(coverUrl(cover.cover))}">` : '<span>📃</span>'}</div>
            <div><div class="smkv-dim2">${theirs ? `PUBLIC PLAYLIST · BY <a href="#/u/${encodeURIComponent(pl.owner)}">${esc(pl.owner)}</a>` : pl.public ? 'PLAYLIST · 🌐 PUBLIC' : 'PLAYLIST · 🔒 PRIVATE'}</div><h2>${esc(pl.name)}</h2>
              <div class="smkv-facts">${tracks.length} songs · ${fmtTime(total)}${missing ? ` · <span title="Their files are gone, or you can't open their library any more">${missing} unavailable</span>` : ''}${theirs && pl.plays ? ` · played ${pl.plays}×` : ''}</div>
              <button class="smkv-primary" id="smkv-playall" ${tracks.length ? '' : 'disabled'}>▶ Play</button> <button id="smkv-shufall" ${tracks.length ? '' : 'disabled'}>🔀 Shuffle</button>
              <button id="smkv-plq" ${tracks.length ? '' : 'disabled'} title="Play next or add to the queue">＋ Queue</button> ${theirs ? '<button id="smkv-plcopy" title="Keep your own copy of this playlist">＋ Save a copy</button>' : `${feat('publicPlaylists') && !guest() ? `<button id="smkv-plpub" title="${pl.public ? 'Others see it now (Listen now → Playlists from others). Make it private again' : 'Let others see it in Listen now → Playlists from others (they only get the songs they can open)'}">${pl.public ? '🌐 Public' : '🔒 Private'}</button> ` : ''}<button id="smkv-plren">✎ Rename</button> <button id="smkv-pldel">🗑 Delete</button>`}${canSave() && tracks.length ? ' <button id="smkv-zip" title="Save the playlist to this computer (.zip, in playlist order)">⬇ Download</button>' : ''}${BR.me && BR.me.admin && tracks.length ? ' <button id="smkv-pltr" title="Translate the lyrics of the playlist\'s songs (admins)">🌐 Lyrics</button>' : ''}</div></div>
          ${shown.length ? `<table class="smkv-tracks smkv-pltracks">${shown.map((t, i) => `<tr data-i="${i}" draggable="true" class="${A.cur && A.cur.path === t.path ? 'on' : ''}">
            <td class="n smkv-grip" title="Drag to reorder">⠿</td><td><b>${esc(t.title || t.name)}</b><div class="smkv-dim2">${esc(t.artist || '')}${t.album ? ' · ' + esc(t.album) : ''}${ownerOfPath(t.path) ? ` · <span class="smkv-from">👤 ${esc(ownerOfPath(t.path))}</span>` : ''}</div></td>
            <td class="d">${t.duration ? fmtTime(t.duration) : ''}</td>
            <td class="e"><button data-mv="-1" title="Move up">↑</button><button data-mv="1" title="Move down">↓</button><button data-rm title="Remove from the playlist">✕</button></td></tr>`).join('')}</table>`
            : '<div class="smkv-dim">Empty — press ＋ next to songs, albums or artists to add them here.</div>'}`;
        $('#smkv-playall').onclick = () => { counted(); playQueue(tracks, 0); };
        $('#smkv-shufall').onclick = () => { counted(); playQueue(shuffle([...tracks]), 0); };
        if ($('#smkv-plpub')) $('#smkv-plpub').onclick = async () => {
          try { Object.assign(pl, await apiSend('PUT', 'playlists/' + encodeURIComponent(id), { public: !pl.public })); toast(pl.public ? '🌐 Public — others see it in Listen now' : '🔒 Private again'); draw(); } catch (x) { toast(x.message); }
        };
        if ($('#smkv-zip')) $('#smkv-zip').onclick = () => downloadZip(tracks, pl.name, true);
        if ($('#smkv-pltr')) $('#smkv-pltr').onclick = () => subtrDialog({ music: true, paths: tracks.map((t) => t.path), title: pl.name });
        $('#smkv-plq').onclick = (e) => addToPlaylist(tracks, e.currentTarget);
        if (theirs) {
          $('#smkv-plcopy').onclick = async () => {
            try { const p = await apiPost('playlists', { name: pl.name, tracks: tracks.map((t) => t.path) }); toast('Saved to your playlists'); location.hash = '#/playlist/' + encodeURIComponent(p.id); } catch (x) { toast(x.message); }
          };
          view.querySelectorAll('.smkv-pltracks tr').forEach((tr) => {
            const i = +tr.dataset.i;
            tr.draggable = false; tr.querySelector('.smkv-grip').textContent = i + 1; tr.querySelector('td.e').innerHTML = '';
            tr.onclick = () => { counted(); playQueue(shown, i); };
          });
          return;
        }
        $('#smkv-plren').onclick = async () => {
          const n = prompt('Rename playlist', pl.name);
          if (!n || !n.trim() || n.trim() === pl.name) return;
          try { Object.assign(pl, await apiSend('PUT', 'playlists/' + encodeURIComponent(id), { name: n.trim() })); draw(); } catch (x) { toast(x.message); }
        };
        $('#smkv-pldel').onclick = async () => {
          if (!confirm(`Delete the playlist “${pl.name}”? (The songs stay in your library.)`)) return;
          try { await apiSend('DELETE', 'playlists/' + encodeURIComponent(id)); location.hash = '#/music/playlists'; } catch (x) { toast(x.message); }
        };
        // reorder / remove work on the full list (unavailable entries keep their place)
        const idxOf = (i) => pl.tracks.indexOf(shown[i].path);
        const move = (from, to) => { const t = [...pl.tracks]; const [x] = t.splice(from, 1); t.splice(to, 0, x); save(t); };
        view.querySelectorAll('.smkv-pltracks tr').forEach((tr) => {
          const i = +tr.dataset.i;
          tr.onclick = (e) => { if (!e.target.closest('button')) playQueue(shown, i); };
          tr.querySelector('[data-rm]').onclick = () => save(pl.tracks.filter((_, k) => k !== idxOf(i)));
          tr.querySelectorAll('[data-mv]').forEach((b) => b.onclick = () => {
            const j = i + +b.dataset.mv;
            if (j < 0 || j >= shown.length) return;
            move(idxOf(i), idxOf(j));
          });
          tr.ondragstart = (e) => { e.dataTransfer.setData('text/plain', String(i)); tr.classList.add('drag'); };
          tr.ondragend = () => tr.classList.remove('drag');
          tr.ondragover = (e) => { e.preventDefault(); tr.classList.add('over'); };
          tr.ondragleave = () => tr.classList.remove('over');
          tr.ondrop = (e) => {
            e.preventDefault(); tr.classList.remove('over');
            const from = +e.dataTransfer.getData('text/plain');
            if (!Number.isNaN(from) && from !== i) move(idxOf(from), idxOf(i));
          };
        });
      }
      draw();
    }

    // ------------------------------------------------------------ music: listen now
    async function musicHome() {
      setToolbar('<button id="smkv-shuffle" title="Shuffle every song">🔀 Shuffle all</button>', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      if (!BR.libs.some((l) => l.type === 'music')) {
        view.innerHTML = '<div class="smkv-dim">No music library yet — an admin can add one (type <b>Music</b>) in the dashboard.</div>';
        $('#smkv-shuffle').hidden = true;
        return;
      }
      const [d, pub] = await Promise.all([libData('_all'), feat('publicPlaylists') ? api('playlists-public').catch(() => ({ playlists: [] })) : { playlists: [] }]);
      $('#smkv-shuffle').onclick = () => { playQueue(shuffle([...d.items]), 0); location.hash = '#/music/now'; };
      const albums = albumsOf(d.items).sort((a, b) => b.added - a.added);
      const artists = new Map();
      for (const a of albums) if (!artists.has(a.artist)) artists.set(a.artist, a);
      const genres = new Map();
      for (const a of albums) for (const g of a.genres) genres.set(g, (genres.get(g) || 0) + 1);
      let html = '';
      if (A.cur) {
        const img = coverUrl(A.cur.cover);
        html += `<a class="smkv-npbanner" href="#/music/now"><div class="smkv-poster sq">${img ? `<img src="${esc(img)}">` : '<span>♪</span>'}</div>
          <div><div class="smkv-dim2">${A.el.paused ? 'PAUSED' : 'NOW PLAYING'}</div><b>${esc(A.cur.title || A.cur.name)}</b><div class="smkv-dim2">${esc(A.cur.artist || '')}</div></div></a>`;
      }
      html += `<h3 class="smkv-h">Recently added · <a href="#/music/albums">all albums</a></h3><div class="smkv-row">${albums.slice(0, 18).map((a) =>
        posterCard({ key: 'a:' + a.key, title: a.album, sub: a.artist, img: coverUrl(a.cover), square: true, badge: ownerBadge(a) })).join('')}</div>`;
      if (pub.playlists.length) {
        const byPath = new Map(d.items.map((t) => [t.path, t]));
        html += `<h3 class="smkv-h">Playlists from others</h3><div class="smkv-row">${pub.playlists.slice(0, 18).map((p) => {
          const cover = p.first.map((x) => byPath.get(x)).find((t) => t && t.cover);
          return posterCard({ key: 'p:' + p.id, title: p.name, sub: `by ${p.owner} · ${p.count} song${p.count === 1 ? '' : 's'}`, img: cover ? coverUrl(cover.cover) : '', square: true });
        }).join('')}</div>`;
      }
      html += `<h3 class="smkv-h">Artists · <a href="#/music/artists">all</a></h3><div class="smkv-row smkv-artists">${[...artists.values()].slice(0, 18).map((a) =>
        posterCard({ key: 'r:' + a.artist, title: a.artist, img: coverUrl(a.cover), square: true })).join('')}</div>`;
      if (genres.size) html += `<h3 class="smkv-h">Genres</h3><div class="smkv-chips big">${[...genres.entries()].sort((a, b) => b[1] - a[1]).slice(0, 30).map(([n, c]) =>
        `<a href="#/music/genres/${encodeURIComponent(n)}">${esc(n)} <small>${c}</small></a>`).join('')}</div>`;
      view.innerHTML = html;
      view.querySelectorAll('.smkv-artists .smkv-poster').forEach((p) => p.classList.add('round'));
      bindCards(view, (k) => {
        const id = k.slice(2);
        location.hash = k[0] === 'a' ? `#/album/_all/${encodeURIComponent(id)}` : k[0] === 'p' ? `#/playlist/${encodeURIComponent(id)}` : `#/artist/_all/${encodeURIComponent(id)}`;
      });
    }

    // ------------------------------------------------------------ music: now playing
    function nowView() {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      if (!A.cur) { view.innerHTML = '<div class="smkv-dim">Nothing is playing — pick an album, an artist or a song.</div>'; return; }
      view.innerHTML = `<div class="smkv-now">
          <div class="smkv-poster sq big" id="smkv-np-cover"></div>
          <div class="smkv-now-info"><div class="smkv-dim2" id="smkv-np-state">NOW PLAYING</div><h2 id="smkv-np-title"></h2><div class="smkv-facts" id="smkv-np-sub"></div>
            <input id="smkv-np-seek" type="range" min="0" max="0" step="0.1" value="0">
            <div class="smkv-np-times"><span id="smkv-np-t">0:00</span><span id="smkv-np-d">0:00</span></div>
            <div class="smkv-np-btns"><button id="smkv-np-shuf" title="Shuffle what's left">🔀</button><button id="smkv-np-prev" title="Previous">⏮</button>
              <button id="smkv-np-pp" class="big" title="Play/Pause">▶</button><button id="smkv-np-next" title="Next">⏭</button><button id="smkv-np-rep"></button>
              <button id="smkv-np-lyrb" title="Lyrics">🎤</button><button id="smkv-np-lyrfs" title="Lyrics on the whole screen (L)">⛶</button></div>
          </div>
          <div class="smkv-lyrics" id="smkv-np-lyr" hidden></div></div>
        <h3 class="smkv-h">Up next <button id="smkv-np-clear" title="Remove the songs after this one">Clear upcoming</button> <button id="smkv-np-save" title="Save the whole queue as a playlist">＋ Save as playlist</button></h3><div id="smkv-np-queue"></div>`;
      $('#smkv-np-save').onclick = (e) => addToPlaylist(A.queue, e.currentTarget);
      $('#smkv-np-lyrb').onclick = () => { lsSet('lyrOn', !lsGet('lyrOn', true)); LY.path = null; drawNow(); };
      $('#smkv-np-pp').onclick = aToggle;
      $('#smkv-np-lyrfs').hidden = !(feat('lyrics') && feat('lyricsFull')); $('#smkv-np-lyrfs').onclick = lfOpen;
      $('#smkv-np-prev').onclick = aPrev;
      $('#smkv-np-next').onclick = () => aNext(true);
      $('#smkv-np-rep').onclick = () => { $('#smkv-arep').click(); drawNow(); };
      $('#smkv-np-shuf').onclick = () => { A.queue = A.queue.slice(0, A.idx + 1).concat(shuffle(A.queue.slice(A.idx + 1))); drawNow(); toast('Shuffled'); aSave(); };
      $('#smkv-np-clear').onclick = () => { A.queue = A.queue.slice(0, A.idx + 1); drawNow(); renderNav(); aSave(); };
      const sk = $('#smkv-np-seek');
      sk.addEventListener('input', () => { A.dragging = true; $('#smkv-np-t').textContent = fmtTime(+sk.value); });
      sk.addEventListener('change', () => { A.dragging = false; aSeek(+sk.value); });
      drawNow();
      mpWake();
    }
    function drawNow() {
      const title = $('#smkv-np-title');
      if (!title || !A.cur) return;
      const t = A.cur, img = coverUrl(t.cover);
      $('#smkv-np-cover').innerHTML = img ? `<img src="${esc(img)}">` : '<span>♪</span>';
      title.textContent = t.title || t.name;
      const artist = t.artist || t.albumArtist;
      $('#smkv-np-sub').innerHTML = [artist ? `<a href="#/artist/_all/${encodeURIComponent(t.albumArtist || artist)}">${esc(artist)}</a>` : '',
        t.album ? `<a href="#/album/_all/${encodeURIComponent(albumKey(t))}">${esc(t.album)}</a>` : '', t.year || ''].filter(Boolean).join(' · ');
      $('#smkv-np-state').textContent = A.el.paused ? 'PAUSED' : 'NOW PLAYING';
      $('#smkv-np-pp').textContent = A.el.paused ? '▶' : '❚❚';
      const rb = $('#smkv-np-rep');
      rb.textContent = A.repeat === 'one' ? '🔂' : '🔁'; rb.classList.toggle('on', A.repeat !== 'off'); rb.title = 'Repeat: ' + A.repeat;
      const q = $('#smkv-np-queue');
      q.innerHTML = A.queue.length ? trackTable(A.queue, true) : '';
      q.querySelectorAll('.smkv-tracks tr').forEach((tr, i) => {
        tr.classList.toggle('on', i === A.idx);
        tr.classList.toggle('played', i < A.idx);
        tr.onclick = () => { A.idx = i; loadTrack(0); };
      });
      bindAdd(q, A.queue);
      q.querySelectorAll('.smkv-tracks tr').forEach((tr, i) => { // remove from the queue
        if (i === A.idx) return;
        const td = document.createElement('td'); td.className = 'e';
        td.innerHTML = '<button class="smkv-qrm" title="Remove from the queue">✕</button>';
        td.firstChild.onclick = (e) => { e.stopPropagation(); A.queue.splice(i, 1); if (i < A.idx) A.idx--; drawNow(); renderNav(); aSave(); };
        tr.appendChild(td);
      });
      const on = q.querySelector('tr.on');
      if (on && !drawNow.scrolled) { on.scrollIntoView({ block: 'nearest' }); drawNow.scrolled = true; }
      drawLyrics();
    }

    // ------------------------------------------------------------ lyrics (synced when we can get them)
    const LY = { path: null, data: null, lines: [], tr: [], mode: 'orig', idx: -1, cache: new Map(), userScroll: 0 };
    function parseLrc(text) {
      let offset = 0; const out = [];
      for (const raw of String(text || '').replace(/\r/g, '').split('\n')) {
        const om = raw.match(/^\[offset:\s*([+-]?\d+)\]/i); if (om) { offset = +om[1] / 1000; continue; }
        const times = []; let rest = raw, m;
        while ((m = rest.match(/^\[(\d+):(\d+(?:[.:]\d+)?)\]/))) { times.push(+m[1] * 60 + parseFloat(m[2].replace(':', '.'))); rest = rest.slice(m[0].length); }
        for (const t of times) out.push({ t: Math.max(0, t - offset), text: rest.trim() });
      }
      return out.sort((a, b) => a.t - b.t);
    }
    async function drawLyrics(refresh) {
      const box = $('#smkv-np-lyr');
      if (!box || !A.cur) return;
      if ($('#smkv-np-lyrb')) $('#smkv-np-lyrb').hidden = !feat('lyrics');
      const on = lsGet('lyrOn', true) && feat('lyrics');
      $('#smkv-np-lyrb') && $('#smkv-np-lyrb').classList.toggle('on', on);
      box.hidden = !on;
      if (!on) return;
      const path = A.cur.path;
      // same song and this very box is already filled: nothing to do
      // (coming back to Now playing builds a new, empty box — fill it again, from the cache)
      if (LY.path === path && !refresh && box.dataset.p === path) return;
      box.dataset.p = path;
      LY.path = path; LY.data = null; LY.lines = []; LY.idx = -1;
      box.innerHTML = '<div class="smkv-dim2 smkv-lyr-msg">Looking for lyrics…</div>';
      let d = !refresh && LY.cache.get(path);
      if (!d) {
        try { d = await api('lyrics', { path, ...(refresh ? { refresh: 1 } : {}) }); } catch { d = {}; }
        LY.cache.set(path, d);
      }
      if (LY.path !== path) return; // the song changed meanwhile
      LY.data = d; LY.lines = d.synced ? parseLrc(d.synced) : [];
      // a translation (subtr.go): its lines line up with the original's (same times); the song's
      // own default mode, which a listener can switch for as long as it plays
      LY.tr = d.tr && d.tr.synced ? parseLrc(d.tr.synced).map((l) => l.text) : [];
      if (LY.tr.length !== LY.lines.length) LY.tr = [];
      LY.mode = d.tr ? d.tr.mode || 'orig' : 'orig';
      paintLyrics(box, path, d);
    }
    function paintLyrics(box, path, d) {
      const trPlain = d.tr && d.tr.plain ? d.tr.plain.split('\n') : [];
      const hasTr = !!(d.tr && (LY.tr.length || trPlain.length));
      const line = (orig, tr) => LY.mode === 'tr' && tr ? esc(tr) : LY.mode === 'both' && tr ? `${esc(orig)}<span class="smkv-lyr-tr">${esc(tr)}</span>` : esc(orig);
      const modes = hasTr ? `<div class="smkv-lyr-modes" title="How to show the lyrics now (the song's default comes back next time)">${[['orig', 'Original'], ['both', 'Both'], ['tr', 'Translation']].map(([k, n]) => `<button data-lm="${k}" class="${LY.mode === k ? 'on' : ''}">${n}</button>`).join('')}${BR.me && BR.me.admin && LY.mode !== (d.tr.mode || 'orig') ? ' <button class="smkv-link" data-lmset title="Make this how the song shows for everyone">✓ default for this song</button>' : ''}</div>` : '';
      const admin = BR.me && BR.me.admin && A.cur ? ` · <button class="smkv-link" data-lyrtr title="Translate these lyrics (admins)">🌐 ${hasTr ? 'Translated (' + esc(d.tr.lang) + ')' : 'Translate'}</button>` : '';
      const edit = canEdit() ? ` · <button class="smkv-link" data-lyrfind title="Search LRCLIB yourself — for songs whose title or artist differ from the original">🔎 ${d.source ? 'Wrong lyrics? Find' : 'Find lyrics'}</button> · <button class="smkv-link" data-lyredit>✎ ${d.source ? 'Edit' : 'Add lyrics'}</button>` : '';
      const srcName = { lrclib: 'Lyrics from LRCLIB', file: 'Lyrics from a .lrc file', manual: 'Lyrics added by hand', picked: 'Lyrics from LRCLIB, chosen by hand' }[d.source] || 'Lyrics from the file';
      const src = d.source ? `${modes}<div class="smkv-lyr-src">${srcName}${d.pick ? `: <i>${esc(d.pick)}</i>` : ''}${LY.lines.length ? ' · synced' : ''}${edit}${admin}</div>` : '';
      if (LY.lines.length) {
        box.innerHTML = `<div class="smkv-lyr-lines">${LY.lines.map((l, i) => `<p data-i="${i}" class="${l.text ? '' : 'gap'}">${l.text ? line(l.text, LY.tr[i]) : '♪'}</p>`).join('')}</div>${src}`;
        box.querySelectorAll('p[data-i]').forEach((p) => p.onclick = () => aSeek(LY.lines[+p.dataset.i].t + 0.05));
        const sc = box.querySelector('.smkv-lyr-lines');
        sc.addEventListener('wheel', () => { LY.userScroll = Date.now(); }, { passive: true });
        sc.addEventListener('touchmove', () => { LY.userScroll = Date.now(); }, { passive: true });
        lyrTick(true);
      } else if (d.plain) {
        const tl = trPlain.length === d.plain.split('\n').length ? trPlain : [];
        box.innerHTML = `<div class="smkv-lyr-lines plain">${d.plain.split('\n').map((l, i) => line(l, tl[i])).join('\n')}</div>${src}`;
      } else {
        box.innerHTML = `<div class="smkv-dim2 smkv-lyr-msg">No lyrics found for this song.<br><button class="smkv-link" id="smkv-lyr-again">Search again</button>${canEdit() ? ' · <button class="smkv-link" data-lyrfind>🔎 Find lyrics</button> · <button class="smkv-link" data-lyredit>✎ Add lyrics</button>' : ''}</div>`;
        box.querySelector('#smkv-lyr-again').onclick = () => drawLyrics(true);
      }
      const eb = box.querySelector('[data-lyredit]');
      if (eb) eb.onclick = () => lyricsEditor(box, path, d);
      const fb = box.querySelector('[data-lyrfind]');
      if (fb) fb.onclick = () => lyricsFinder(box, path, d);
      box.querySelectorAll('[data-lm]').forEach((b) => b.onclick = () => { LY.mode = b.dataset.lm; LY.idx = -1; paintLyrics(box, path, d); });
      const ms = box.querySelector('[data-lmset]');
      if (ms) ms.onclick = async () => {
        try { await apiPost('admin/lyrics/mode', { paths: [path], mode: LY.mode }); d.tr.mode = LY.mode; toast('Default changed'); paintLyrics(box, path, d); } catch (x) { toast(x.message); }
      };
      const tb = box.querySelector('[data-lyrtr]');
      if (tb) tb.onclick = () => subtrDialog({ music: true, paths: [path], title: A.cur.title || A.cur.name, done: () => { LY.cache.delete(path); LY.path = ''; drawLyrics(); } });
    }
    // admins / editors: search LRCLIB by hand (a song tagged with a Thai title, "Track 01", a typo…)
    // and pick the right one — saved like lyrics written in by hand, for everyone (lyrics.go)
    function lyricsFinder(box, path, d) {
      const t = A.cur && A.cur.path === path ? A.cur : {};
      const dur = t.duration || (A.el && isFinite(A.el.duration) ? A.el.duration : 0);
      box.innerHTML = `<div class="smkv-lyr-find">
        <div class="smkv-dim2">Search <a href="https://lrclib.net" target="_blank" rel="noopener">LRCLIB</a> with the song's original title and artist. What you pick is kept by the server, for everyone.</div>
        <form class="row"><input name="title" placeholder="Title" value="${esc(t.title || '')}"><input name="artist" placeholder="Artist" value="${esc(t.artist || t.albumArtist || '')}">
          <button class="smkv-primary">Search</button><button type="button" data-a="cancel">Cancel</button></form>
        <div class="res"></div></div>`;
      const form = box.querySelector('form'), res = box.querySelector('.res');
      box.querySelector('[data-a=cancel]').onclick = () => { LY.path = ''; drawLyrics(); };
      const pick = async (h) => {
        try {
          await apiPost('lyrics/edit', { path, text: h.synced || h.plain, pick: [h.artist, h.track].filter(Boolean).join(' – ') });
          LY.cache.delete(path); drawLyrics(true); toast('Lyrics saved');
        } catch (x) { toast(x.message); }
      };
      form.onsubmit = async (e) => {
        e.preventDefault();
        const title = form.title.value.trim(), artist = form.artist.value.trim();
        if (!title && !artist) return;
        res.innerHTML = '<div class="smkv-dim2">Searching…</div>';
        let list;
        try { list = (await api('lyrics/search', { path, title, artist })).results; } catch (x) { res.innerHTML = `<div class="smkv-dim2">${esc(x.message)}</div>`; return; }
        if (!box.contains(res)) return;
        // the same length as this song first, then synced before plain
        const off = (h) => (dur && h.duration ? Math.abs(h.duration - dur) : 999);
        const near = (h) => off(h) <= 3;
        list.sort((a, b) => a.instrumental - b.instrumental || near(b) - near(a) || !!b.synced - !!a.synced || off(a) - off(b));
        res.innerHTML = list.length ? `<div class="smkv-dim2">${list.length} found — click one to see its words</div>` + list.map((h, i) => `<div class="hit" data-i="${i}">
            <div class="hd"><div><b>${esc(h.track)}</b> <span class="smkv-dim2">${esc(h.artist)}${h.album ? ' · ' + esc(h.album) : ''}</span></div>
              <span class="smkv-dim2">${h.duration ? fmtTime(h.duration) : ''}${off(h) <= 3 ? ' <span class="ok" title="The same length as this song">✓</span>' : ''} · ${h.instrumental ? 'instrumental' : h.synced ? 'synced' : 'plain'}</span></div>
            <div class="pv" hidden></div></div>`).join('')
          : '<div class="smkv-dim2">Nothing found. Try the original title alone, or fewer words.</div>';
        res.querySelectorAll('.hit').forEach((el) => {
          const h = list[+el.dataset.i], pv = el.querySelector('.pv');
          el.querySelector('.hd').onclick = () => {
            if (!pv.hidden) { pv.hidden = true; return; }
            res.querySelectorAll('.pv').forEach((p) => { p.hidden = true; });
            const words = h.plain || lrcPlainJs(h.synced);
            pv.innerHTML = h.instrumental ? '<div class="smkv-dim2">Instrumental — no words to use.</div>'
              : `<pre>${esc(words.split('\n').slice(0, 14).join('\n'))}${words.split('\n').length > 14 ? '\n…' : ''}</pre><button class="smkv-primary">Use these</button>`;
            const b = pv.querySelector('button'); if (b) b.onclick = () => pick(h);
            pv.hidden = false;
          };
        });
      };
      form.onsubmit(new Event('submit'));
    }
    const lrcPlainJs = (s) => String(s || '').split('\n').map((l) => l.replace(/^(\[[^\]]*\])+/, '').trim()).join('\n').trim();
    // admins / editors: write a song's lyrics in (lyrics.go) — LRC for synced lines, or plain text
    function lyricsEditor(box, path, d) {
      box.innerHTML = `<div class="smkv-lyr-edit">
        <div class="smkv-dim2">Paste LRC — <code>[01:02.30] a line</code> — for lyrics that follow the song, or plain text. Everyone sees them; nothing on the server's music folders changes.</div>
        <textarea spellcheck="false" placeholder="[00:12.00] First line…">${esc(d.synced || d.plain || '')}</textarea>
        <div class="row"><button class="smkv-primary" data-a="save">Save</button><button data-a="cancel">Cancel</button>${d.source === 'manual' || d.source === 'picked' ? '<button data-a="del" title="Back to the .lrc file, the tags or LRCLIB">Remove mine</button>' : ''}
          <span class="smkv-dim2" data-a="now" title="Puts the song's time now in front of the line the cursor is on, then goes to the next line: play the song and click as each line starts">⏱ <span>${fmtLrc(aTime())}</span> — click: time this line</span></div></div>`;
      const ta = box.querySelector('textarea'), nowEl = box.querySelector('[data-a=now] span');
      const tick = setInterval(() => { if (!box.isConnected || !box.contains(ta)) return clearInterval(tick); nowEl.textContent = fmtLrc(aTime()); }, 250);
      const send = async (text) => {
        try {
          await apiPost('lyrics/edit', { path, text });
          LY.cache.delete(path); clearInterval(tick); drawLyrics(true);
          toast(text ? 'Lyrics saved' : 'Back to the lyrics found automatically');
        } catch (x) { toast(x.message); }
      };
      box.querySelector('[data-a=save]').onclick = () => send(ta.value);
      box.querySelector('[data-a=cancel]').onclick = () => { clearInterval(tick); LY.path = ''; drawLyrics(); };
      const del = box.querySelector('[data-a=del]'); if (del) del.onclick = () => send('');
      box.querySelector('[data-a=now]').onclick = () => {
        // put the current time at the start of the line the cursor is on
        const t = `[${fmtLrc(aTime())}] `, v = ta.value, at = ta.selectionStart, ls = v.lastIndexOf('\n', at - 1) + 1;
        const line = v.slice(ls).replace(/^\[\d+:\d+(?:\.\d+)?\]\s*/, '');
        ta.value = v.slice(0, ls) + t + line; ta.focus();
        const nl = ta.value.indexOf('\n', ls); ta.selectionStart = ta.selectionEnd = nl < 0 ? ta.value.length : nl + 1;
      };
    }
    const fmtLrc = (s) => { s = Math.max(0, s || 0); const m = Math.floor(s / 60); return `${String(m).padStart(2, '0')}:${(s - m * 60).toFixed(2).padStart(5, '0')}`; };
    function lyrTick(force) {
      if (!LY.lines.length || !A.cur || LY.path !== A.cur.path) return;
      const box = $('#smkv-np-lyr'); if (!box || box.hidden) return;
      const t = aTime() + 0.25;
      let i = -1; for (let k = 0; k < LY.lines.length && LY.lines[k].t <= t; k++) i = k;
      if (i === LY.idx && !force) return;
      LY.idx = i;
      box.querySelectorAll('p.on').forEach((p) => p.classList.remove('on'));
      const cur = box.querySelector(`p[data-i="${i}"]`);
      if (!cur) return;
      cur.classList.add('on');
      const sc = box.querySelector('.smkv-lyr-lines');
      if (Date.now() - LY.userScroll > 4000) sc.scrollTo({ top: cur.offsetTop - sc.clientHeight / 2 + cur.clientHeight / 2, behavior: force ? 'auto' : 'smooth' });
    }

    // ------------------------------------------------------------ full-screen lyrics (web only)
    // ⛶ / L: the synced lyrics over the whole screen, in an effect style the listener picks (kept in
    // this browser). Everything is drawn here — the server only sends the lyrics it already has.
    // The bass (the player's analyser, when the song comes from this site) kicks the effects; Calm
    // turns the movement down. Words get their time from enhanced LRC (<mm:ss.xx>) when it's there,
    // else the line's time is shared out between them.
    const LF_STYLES = [['punk', 'Pop-punk'], ['glitch', 'Glitch'], ['matrix', 'Matrix'], ['karaoke', 'Karaoke'], ['neon', 'Neon'], ['typewriter', 'Typewriter'], ['minimal', 'Minimal'],
      ['blood', 'Blood'], ['cult', 'Cult'], ['doom', 'Doom']];
    // the metal styles' lettering: free fonts kept on this server (web/fonts, SIL OFL), loaded when first used
    function lfFonts() {
      if (LF.fonts || !window.FontFace || !document.fonts) return;
      LF.fonts = true;
      for (const [fam, file] of [['DelosFraktur', 'UnifrakturMaguntia.woff2'], ['DelosMetal', 'MetalMania.woff2']]) {
        const f = new FontFace(fam, `url(${new URL('fonts/' + file, BASE).href})`);
        f.load().then((x) => document.fonts.add(x)).catch(() => {});
      }
    }
    const LF = { el: null, raf: 0, idx: -2, path: null, words: [], bass: 0, avg: 0, kickAt: 0, last: 0, rain: null, scr: null, hideT: 0,
      calm: lsGet('lfCalm', !!(window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches)), bg: lsGet('lfBg', 'cover') };
    const lfAllowed = () => { const a = (BR.me && BR.me.lyricStyles) || []; return a.length ? LF_STYLES.filter(([k]) => a.includes(k)) : LF_STYLES; };
    const lfStyle = () => { const ok = lfAllowed(), s = lsGet('lfStyle', 'punk'); return ok.some(([k]) => k === s) ? s : ok[0][0]; };
    const lfSeg = (txt, by) => { // words / letters, Thai included (no spaces between its words)
      try { if (window.Intl && Intl.Segmenter) return [...new Intl.Segmenter(undefined, { granularity: by }).segment(txt)].map((x) => x.segment); } catch {}
      return by === 'word' ? txt.split(/(\s+)/) : [...txt];
    };
    // a line's words with their times: [{w, t}], spaces kept as their own (t of the word before)
    function lfWords(i) {
      const l = LY.lines[i], next = LY.lines.slice(i + 1).find((x) => x.text);
      const end = Math.min(next ? next.t : l.t + 6, l.t + 8);
      const raw = l.text || '';
      if (/<\d+:\d+(?:\.\d+)?>/.test(raw)) { // enhanced LRC
        const out = []; let t = l.t;
        for (const part of raw.split(/(<\d+:\d+(?:\.\d+)?>)/)) {
          const m = part.match(/^<(\d+):(\d+(?:\.\d+)?)>$/);
          if (m) { t = +m[1] * 60 + parseFloat(m[2]); continue; }
          for (const w of lfSeg(part, 'word')) if (w) out.push({ w, t });
        }
        return { words: out, end, text: out.map((x) => x.w).join('') };
      }
      const segs = lfSeg(raw, 'word').filter((w) => w !== '');
      const n = Math.max(1, segs.filter((w) => w.trim()).length), span = Math.max(0.3, (end - l.t) * 0.8);
      let k = 0;
      return { words: segs.map((w) => ({ w, t: l.t + (w.trim() ? (k++ / n) * span : Math.max(0, k - 1) / n * span) })), end, text: raw };
    }
    const lfClean = (s) => String(s || '').replace(/<\d+:\d+(?:\.\d+)?>/g, '');
    async function lfLoad() { // the lyrics of what's playing, when the lyrics box hasn't fetched them
      const path = A.cur && A.cur.path;
      if (!path || LY.path === path && LY.data) return;
      let d = LY.cache.get(path);
      if (!d) { try { d = await api('lyrics', { path }); } catch { d = {}; } LY.cache.set(path, d); }
      if (!A.cur || A.cur.path !== path) return;
      LY.path = path; LY.data = d; LY.lines = d.synced ? parseLrc(d.synced) : []; LY.idx = -1;
      LY.tr = d.tr && d.tr.synced ? parseLrc(d.tr.synced).map((l) => l.text) : [];
      if (LY.tr.length !== LY.lines.length) LY.tr = [];
      LY.mode = d.tr ? d.tr.mode || 'orig' : 'orig';
    }
    function lfOpen() {
      if (LF.el || !A.cur || !feat('lyrics') || !feat('lyricsFull')) return;
      const el = document.createElement('div');
      el.id = 'smkv-lf';
      el.innerHTML = `<div class="lf-bg"></div><canvas class="lf-cv"></canvas><div class="lf-fx"></div>
        <div class="lf-stage"><div class="lf-prev"></div><div class="lf-line"></div><div class="lf-tr"></div><div class="lf-next"></div></div>
        <div class="lf-bar"><div class="lf-song"></div><span class="lf-sp"></span>
          <select class="lf-style" title="Style">${lfAllowed().map(([k, n]) => `<option value="${k}">${n}</option>`).join('')}</select>
          <select class="lf-bgsel" title="Behind the words"><option value="cover">Album cover</option><option value="dark">Dark</option><option value="bars">Spectrum</option></select>
          <label title="Less movement: no shaking or flicker"><input type="checkbox" class="lf-calm"> Calm</label>
          <button class="lf-pv" title="Previous">⏮</button><button class="lf-pp" title="Play/Pause (space)">⏯</button><button class="lf-nx" title="Next">⏭</button>
          <button class="lf-x" title="Close (Esc / L)">✕</button></div>`;
      document.body.appendChild(el);
      LF.el = el; LF.idx = -2; LF.path = null; LF.rain = null; LF.splats = []; LF.drips = []; LF.embers = [];
      lfFonts();
      const st = el.querySelector('.lf-style'), bg = el.querySelector('.lf-bgsel'), calm = el.querySelector('.lf-calm');
      st.value = lfStyle(); bg.value = LF.bg; calm.checked = LF.calm;
      st.onchange = () => { lsSet('lfStyle', st.value); LF.idx = -2; LF.rain = null; LF.splats = []; LF.drips = []; LF.embers = []; };
      bg.onchange = () => { LF.bg = bg.value; lsSet('lfBg', LF.bg); lfBg(); };
      calm.onchange = () => { LF.calm = calm.checked; lsSet('lfCalm', LF.calm); };
      el.querySelector('.lf-pv').onclick = aPrev; el.querySelector('.lf-nx').onclick = () => aNext(true); el.querySelector('.lf-pp').onclick = aToggle;
      el.querySelector('.lf-x').onclick = lfClose;
      const wake = () => { el.classList.add('ui'); clearTimeout(LF.hideT); LF.hideT = setTimeout(() => el.classList.remove('ui'), 2500); };
      el.addEventListener('mousemove', wake); el.addEventListener('touchstart', wake, { passive: true }); wake();
      if (el.requestFullscreen) el.requestFullscreen().catch(() => {});
      lfLoad().then(() => { LF.idx = -2; });
      LF.raf = requestAnimationFrame(lfFrame);
    }
    function lfClose() {
      if (!LF.el) return;
      cancelAnimationFrame(LF.raf); LF.raf = 0; clearTimeout(LF.hideT);
      if (document.fullscreenElement === LF.el) document.exitFullscreen().catch(() => {});
      LF.el.remove(); LF.el = null;
    }
    document.addEventListener('fullscreenchange', () => { if (LF.el && !document.fullscreenElement && LF.wasFs) lfClose(); LF.wasFs = !!(LF.el && document.fullscreenElement === LF.el); });
    document.addEventListener('keydown', (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey || (e.target.closest && e.target.closest('input,select,textarea'))) return;
      if (LF.el) {
        if (e.key === 'Escape' || e.key === 'l' || e.key === 'L') { e.preventDefault(); e.stopPropagation(); lfClose(); }
        else if (e.key === ' ') { e.preventDefault(); e.stopPropagation(); aToggle(); }
        return;
      }
      if ((e.key === 'l' || e.key === 'L') && A.cur && !$('#smkv-watch').classList.contains('show') && feat('lyricsFull') && feat('lyrics')) { e.preventDefault(); lfOpen(); }
    }, true);
    function lfBg() {
      const b = LF.el && LF.el.querySelector('.lf-bg'); if (!b) return;
      const img = A.cur && A.cur.cover ? coverUrl(A.cur.cover) : '';
      b.style.backgroundImage = LF.bg === 'cover' && img ? `url("${img}")` : 'none';
      LF.el.dataset.bg = LF.bg;
    }
    // a new line: drawn by its style
    function lfLine(i) {
      const el = LF.el, style = lfStyle(), stage = el.querySelector('.lf-stage');
      el.dataset.style = style;
      const lineEl = el.querySelector('.lf-line'), trEl = el.querySelector('.lf-tr'), prevEl = el.querySelector('.lf-prev'), nextEl = el.querySelector('.lf-next');
      const l = i >= 0 ? LY.lines[i] : null;
      const tr = i >= 0 ? LY.tr[i] || '' : '';
      const showTr = LY.mode === 'tr' && tr; // the translation in place of the words
      const nextI = LY.lines.findIndex((x, k) => k > i && x.text);
      nextEl.textContent = nextI >= 0 && (style === 'karaoke' || style === 'minimal') ? lfClean(LY.mode === 'tr' && LY.tr[nextI] ? LY.tr[nextI] : LY.lines[nextI].text) : '';
      // the old line leaves
      if (LF.drawn !== style) { prevEl.textContent = ''; lineEl.textContent = ''; LF.drawn = style; } // another style: start clean
      if (style === 'typewriter') {
        const old = lineEl.textContent.replace(/▌$/, ''); if (old) { const p = document.createElement('div'); p.textContent = old; prevEl.appendChild(p); while (prevEl.children.length > 5) prevEl.firstChild.remove(); }
      } else prevEl.textContent = '';
      stage.classList.remove('in'); void stage.offsetWidth; stage.classList.add('in');
      trEl.textContent = LY.mode === 'both' && tr ? lfClean(tr) : '';
      if (!l || !l.text) { LF.words = []; lineEl.innerHTML = l ? '<span class="lf-gap">♪</span>' : ''; return; }
      const W = lfWords(i);
      if (showTr) { // the translation's own words, shared over the line's time
        const segs = lfSeg(lfClean(tr), 'word').filter((w) => w !== ''), n = Math.max(1, segs.length), span = Math.max(0.3, (W.end - l.t) * 0.8);
        W.words = segs.map((w, k) => ({ w, t: l.t + (k / n) * span })); W.text = lfClean(tr);
      }
      LF.words = W.words; LF.line = W; LF.chars = null;
      const PAL = ['#ff2d75', '#ffe600', '#19e3ff', '#a3ff12', '#ff7a00'];
      if (style === 'punk') {
        const tilt = LF.calm ? 0 : (Math.random() * 6 - 3);
        lineEl.style.transform = `rotate(${tilt.toFixed(1)}deg)`;
        lineEl.innerHTML = W.words.map((x, k) => x.w.trim() ? `<span class="w${k % 4 === 1 ? ' blk' : ''}" style="--c:${PAL[(i + k) % PAL.length]};--r:${LF.calm ? 0 : (Math.random() * 14 - 7).toFixed(1)}deg">${esc(x.w)}</span>` : ' ').join('');
      } else if (style === 'karaoke' || style === 'minimal' || style === 'neon' || style === 'blood' || style === 'cult' || style === 'doom') {
        lineEl.style.transform = '';
        lineEl.innerHTML = W.words.map((x) => x.w.trim() ? `<span class="w">${esc(x.w)}</span>` : esc(x.w)).join('');
        if (style === 'blood') LF.dripLine = true; // blood runs down from the new words
      } else { // glitch, matrix, typewriter: letter by letter, drawn each frame
        lineEl.style.transform = '';
        LF.chars = lfSeg(W.text, 'grapheme'); LF.lineT = l.t; LF.lineEnd = W.end;
        lineEl.dataset.text = W.text;
        lineEl.textContent = '';
      }
    }
    const LF_GLYPHS = 'アイウエオカキクケコサシスセソタチツテトナニヌネノ0123456789#$%&@ABCDEFXZ';
    const lfRnd = () => LF_GLYPHS[Math.floor(Math.random() * LF_GLYPHS.length)];
    function lfFrame(now) {
      if (!LF.el) return;
      LF.raf = requestAnimationFrame(lfFrame);
      if (LF.last && now - LF.last < 30) return; // ~30 a second is plenty
      const dt = LF.last ? Math.min(0.1, (now - LF.last) / 1000) : 0.03; LF.last = now;
      const el = LF.el;
      if (!A.cur) return lfClose();
      // another song: its lyrics, its cover, its name
      if (LF.path !== A.cur.path) {
        LF.path = A.cur.path; LF.idx = -2; lfBg();
        el.querySelector('.lf-song').innerHTML = `<b>${esc(A.cur.title || A.cur.name || '')}</b> <span>${esc(A.cur.artist || '')}</span>`;
        lfLoad().then(() => { LF.idx = -2; });
      }
      // the bass, and a kick when it jumps
      const an = !A.el.paused ? mpAudio() : null;
      if (an) {
        if (MP.ctx.state === 'suspended') MP.ctx.resume().catch(() => {});
        an.getByteFrequencyData(MP.freq);
        let b = 0; for (let k = 1; k < 9; k++) b += MP.freq[k];
        LF.bass = LF.bass * 0.4 + (b / 8 / 255) * 0.6;
      } else LF.bass *= 0.85;
      LF.avg = LF.avg * 0.95 + LF.bass * 0.05;
      const kick = !LF.calm && LF.bass > 0.45 && LF.bass > LF.avg * 1.25 && now - LF.kickAt > 220;
      if (kick) { LF.kickAt = now; el.classList.remove('kick'); void el.offsetWidth; el.classList.add('kick'); LF.kicked = true; }
      el.style.setProperty('--bass', LF.calm ? 0.2 : LF.bass.toFixed(3));
      // the line now
      const t = aTime() + 0.05, style = lfStyle();
      if (!LY.lines.length) {
        if (LF.idx !== -3) { LF.idx = -3; el.dataset.style = style; el.querySelector('.lf-line').innerHTML = `<span class="lf-gap">${LY.data && LY.data.plain ? 'These lyrics aren’t synced to the song' : LY.data ? 'No lyrics for this song' : 'Looking for lyrics…'}</span>`; el.querySelector('.lf-tr').textContent = ''; }
      } else {
        let i = -1; for (let k = 0; k < LY.lines.length && LY.lines[k].t <= t; k++) i = k;
        if (i !== LF.idx) { LF.idx = i; lfLine(i); }
      }
      const lineEl = el.querySelector('.lf-line');
      // words as they're sung
      if (style === 'punk' || style === 'karaoke' || style === 'minimal' || style === 'neon' || style === 'blood' || style === 'cult' || style === 'doom') {
        const spans = lineEl.querySelectorAll('.w'); let k = 0;
        LF.words.forEach((x) => { if (!x.w.trim()) return; const s = spans[k++]; if (!s) return;
          if (style === 'karaoke') { const nx = LF.words.find((y) => y.t > x.t && y.w.trim()); const end = nx ? nx.t : (LF.line ? LF.line.end : x.t + 1); s.style.setProperty('--p', Math.max(0, Math.min(100, (t - x.t) / Math.max(0.15, end - x.t) * 100)).toFixed(1) + '%'); }
          else s.classList.toggle('on', t >= x.t || style === 'minimal' || style === 'neon' || style === 'doom'); });
      } else if (LF.chars && style !== 'punk') {
        const n = LF.chars.length, span = Math.max(0.4, ((LF.lineEnd || LF.lineT + 3) - LF.lineT) * (style === 'typewriter' ? 0.7 : 0.35));
        const done = Math.max(0, Math.min(n, Math.floor((t - LF.lineT) / span * n)));
        if (style === 'typewriter') lineEl.innerHTML = esc(LF.chars.slice(0, done).join('')) + '<span class="cur">▌</span>';
        else { // glitch / matrix: the rest still scrambled
          const settled = LF.calm ? n : done, out = [];
          for (let k = 0; k < n; k++) out.push(k < settled || !LF.chars[k].trim() ? esc(LF.chars[k]) : `<span class="sc">${lfRnd()}</span>`);
          lineEl.innerHTML = out.join('');
          if (style === 'glitch') lineEl.dataset.text = LF.chars.slice(0, settled).join('');
        }
      }
      lfCanvas(style, dt);
    }
    // the drawn backgrounds: matrix rain, the neon grid, spectrum bars
    function lfCanvas(style, dt) {
      const cv = LF.el.querySelector('.lf-cv'), W = cv.clientWidth, H = cv.clientHeight;
      if (!W || !H) return;
      if (cv.width !== W || cv.height !== H) { cv.width = W; cv.height = H; LF.rain = null; }
      const g = cv.getContext('2d');
      if (style === 'matrix') {
        const fs = 18, cols = Math.ceil(W / fs);
        if (!LF.rain || LF.rain.length !== cols) { LF.rain = Array.from({ length: cols }, () => Math.random() * H / fs); g.fillStyle = '#000'; g.fillRect(0, 0, W, H); }
        g.fillStyle = 'rgba(0,0,0,0.12)'; g.fillRect(0, 0, W, H);
        g.font = fs + 'px monospace';
        const sp = (LF.calm ? 0.25 : 0.6 + LF.bass * 1.6) * dt * 30;
        for (let c = 0; c < cols; c++) {
          const y = LF.rain[c] * fs;
          g.fillStyle = Math.random() < 0.08 ? '#d8ffd8' : `rgba(0,${170 + Math.floor(LF.bass * 85)},70,0.9)`;
          g.fillText(lfRnd(), c * fs, y);
          LF.rain[c] = y > H && Math.random() > 0.97 ? 0 : LF.rain[c] + sp;
        }
        return;
      }
      g.clearRect(0, 0, W, H);
      if (style === 'blood') return lfBlood(g, W, H, dt);
      if (style === 'cult') return lfCult(g, W, H, dt);
      if (style === 'doom') return lfDoom(g, W, H);
      if (style === 'neon') { // synthwave: a sun, a moving grid
        const hz = H * 0.62;
        const sun = g.createLinearGradient(0, hz - H * 0.32, 0, hz); sun.addColorStop(0, 'rgba(255,214,0,.55)'); sun.addColorStop(1, 'rgba(255,0,140,.35)');
        g.fillStyle = sun; g.beginPath(); g.arc(W / 2, hz, H * 0.26, Math.PI, 0); g.fill();
        g.strokeStyle = `rgba(255,40,200,${0.35 + LF.bass * 0.5})`; g.lineWidth = 1.5;
        LF.grid = ((LF.grid || 0) + dt * (LF.calm ? 0.15 : 0.5 + LF.bass)) % 1;
        for (let k = 0; k < 14; k++) { const f = (k + LF.grid) / 14, y = hz + (H - hz) * f * f; g.beginPath(); g.moveTo(0, y); g.lineTo(W, y); g.stroke(); }
        for (let k = -12; k <= 12; k++) { g.beginPath(); g.moveTo(W / 2 + k * 18, hz); g.lineTo(W / 2 + k * W / 6, H); g.stroke(); }
        return;
      }
      if (LF.bg === 'bars' && MP.freq) {
        const n = 64, bw = W / n;
        for (let k = 0; k < n; k++) { const v = MP.freq[Math.floor(k * 180 / n) + 1] / 255, h = v * H * 0.45;
          g.fillStyle = `hsla(${(k * 5 + 300) % 360},90%,60%,0.35)`; g.fillRect(k * bw + 1, H - h, bw - 2, h); }
      }
    }

    // blood: splatters on the drums (and on each new line), fading; drips running down from the words
    function lfSplat(x, y, size) {
      const drops = [];
      for (let k = 0, n = 10 + Math.floor(Math.random() * 14); k < n; k++) {
        const a = Math.random() * Math.PI * 2, d = size * (0.8 + Math.random() * 2.4);
        drops.push({ x: x + Math.cos(a) * d, y: y + Math.sin(a) * d * 0.8, r: size * (0.06 + Math.random() * 0.22) });
      }
      LF.splats.push({ x, y, r: size * (0.55 + Math.random() * 0.4), drops, a: 0.95, tone: 110 + Math.floor(Math.random() * 70) });
      if (LF.splats.length > 14) LF.splats.shift();
      for (let k = 0; k < 2; k++) LF.drips.push({ x: x + (Math.random() - 0.5) * size, y: y + size * 0.3, len: 0, max: 40 + Math.random() * 160, w: 2 + Math.random() * 4, a: 0.9 });
    }
    function lfBlood(g, W, H, dt) {
      if (LF.kicked || LF.dripLine) {
        const line = LF.el.querySelector('.lf-line').getBoundingClientRect();
        if (LF.kicked && (!LF.calm)) lfSplat(Math.random() * W, Math.random() * H, 30 + Math.random() * 60 + LF.bass * 40);
        if (LF.dripLine && line.width) {
          if (LF.calm || Math.random() < 0.7) lfSplat(line.left + Math.random() * line.width, line.top + line.height * Math.random(), 22 + Math.random() * 30);
          for (let k = 0, n = 3 + Math.floor(line.width / 160); k < n; k++)
            LF.drips.push({ x: line.left + Math.random() * line.width, y: line.bottom - 6, len: 0, max: 30 + Math.random() * 220, w: 2 + Math.random() * 5, a: 0.95 });
        }
        LF.kicked = false; LF.dripLine = false;
      }
      for (const sp of LF.splats) {
        sp.a -= dt * 0.12;
        g.fillStyle = `rgba(${sp.tone},0,0,${Math.max(0, sp.a)})`;
        g.beginPath(); g.arc(sp.x, sp.y, sp.r, 0, Math.PI * 2); g.fill();
        for (const d of sp.drops) { g.beginPath(); g.arc(d.x, d.y, d.r, 0, Math.PI * 2); g.fill(); }
      }
      LF.splats = LF.splats.filter((x) => x.a > 0);
      for (const d of LF.drips) {
        d.len = Math.min(d.max, d.len + dt * (25 + d.w * 6)); if (d.len >= d.max) d.a -= dt * 0.25;
        g.fillStyle = `rgba(140,0,0,${Math.max(0, d.a)})`;
        g.fillRect(d.x - d.w / 2, d.y, d.w, d.len);
        g.beginPath(); g.arc(d.x, d.y + d.len, d.w * 0.9, 0, Math.PI * 2); g.fill();
      }
      LF.drips = LF.drips.filter((x) => x.a > 0).slice(-60);
    }
    // cult: a slow ritual circle with runes, fog drifting, embers rising
    const LF_RUNES = 'ᚠᚢᚦᚨᚱᚲᚷᚹᚺᚾᛁᛃᛇᛈᛉᛊᛏᛒᛖᛗᛚᛜᛞᛟ';
    function lfCult(g, W, H, dt) {
      LF.rot = ((LF.rot || 0) + dt * (LF.calm ? 0.03 : 0.08 + LF.bass * 0.25)) % (Math.PI * 2);
      const cx = W / 2, cy = H / 2, R = Math.min(W, H) * 0.42 * (1 + (LF.calm ? 0 : LF.bass * 0.04));
      const glow = 0.18 + LF.bass * 0.45;
      g.save(); g.translate(cx, cy); g.rotate(LF.rot);
      g.strokeStyle = `rgba(190,30,20,${glow})`; g.lineWidth = 2;
      g.shadowColor = 'rgba(255,60,20,.8)'; g.shadowBlur = 12 + LF.bass * 30;
      for (const f of [1, 0.86]) { g.beginPath(); g.arc(0, 0, R * f, 0, Math.PI * 2); g.stroke(); }
      g.beginPath(); // a seven-pointed star, drawn in one line
      for (let k = 0; k <= 7; k++) { const a = -Math.PI / 2 + k * (3 * 2 * Math.PI / 7), p = [Math.cos(a) * R * 0.84, Math.sin(a) * R * 0.84]; k ? g.lineTo(...p) : g.moveTo(...p); }
      g.stroke();
      g.shadowBlur = 0; g.fillStyle = `rgba(210,60,40,${glow + 0.1})`; g.font = `${Math.round(R * 0.08)}px serif`; g.textAlign = 'center'; g.textBaseline = 'middle';
      for (let k = 0; k < 24; k++) { const a = k / 24 * Math.PI * 2; g.save(); g.rotate(a); g.fillText(LF_RUNES[k % LF_RUNES.length], 0, -R * 0.93); g.restore(); }
      g.restore();
      // fog: big soft grey blobs, drifting
      LF.fog = (LF.fog || 0) + dt * 0.04;
      for (let k = 0; k < 5; k++) {
        const x = (Math.sin(LF.fog + k * 1.7) * 0.5 + 0.5) * W, y = H * (0.55 + 0.4 * Math.cos(LF.fog * 0.7 + k)), r = Math.max(W, H) * 0.35;
        const f = g.createRadialGradient(x, y, 0, x, y, r); f.addColorStop(0, 'rgba(120,110,110,.10)'); f.addColorStop(1, 'rgba(120,110,110,0)');
        g.fillStyle = f; g.fillRect(0, 0, W, H);
      }
      // embers
      if (LF.embers.length < (LF.calm ? 25 : 70)) LF.embers.push({ x: Math.random() * W, y: H + 10, v: 20 + Math.random() * 50, r: 1 + Math.random() * 2.2, ph: Math.random() * 6 });
      for (const e of LF.embers) {
        e.y -= e.v * dt * (1 + LF.bass); e.x += Math.sin(e.y / 40 + e.ph) * 0.6; e.ph += dt;
        g.fillStyle = `rgba(255,${120 + Math.floor(Math.random() * 60)},40,${Math.min(1, e.y / H + 0.2)})`;
        g.beginPath(); g.arc(e.x, e.y, e.r, 0, Math.PI * 2); g.fill();
      }
      LF.embers = LF.embers.filter((e) => e.y > -10);
    }
    // doom: an old horror reel — grain, scratches, the light breathing
    function lfDoom(g, W, H) {
      for (let k = 0; k < 420; k++) { const v = Math.random() < 0.5 ? 0 : 255; g.fillStyle = `rgba(${v},${v},${v},${0.05 + Math.random() * 0.07})`; g.fillRect(Math.random() * W, Math.random() * H, 1.5, 1.5); }
      if (!LF.calm) {
        if (Math.random() < 0.35) { g.fillStyle = 'rgba(255,240,210,.10)'; g.fillRect(Math.random() * W, 0, 1, H); }
        if (Math.random() < 0.12) { g.fillStyle = 'rgba(0,0,0,.25)'; g.fillRect(Math.random() * W, 0, 2, H); }
        LF.el.style.setProperty('--flick', (0.86 + Math.random() * 0.14 - LF.bass * 0.1).toFixed(3));
      } else LF.el.style.setProperty('--flick', 1);
    }


    // ------------------------------------------------------------ watchlist + profiles
    const wlKey = (q) => q.show ? `${q.lib}/s/${q.show}` : `${q.lib}/m/${q.movie}`;
    function wlLoad(force) {
      if (!BR.me) return Promise.resolve();
      if (!WL.loaded || force) WL.loaded = api('watchlist').then((d) => { WL.keys = new Set(d.keys); renderNav(); return d; }).catch(() => null);
      return WL.loaded;
    }
    async function wlButton(slot, q) {
      if (!slot || q.lib === '_legacy' || guest()) return;
      await wlLoad();
      if (!slot.isConnected) return;
      const draw = () => {
        const on = WL.keys.has(wlKey(q));
        slot.innerHTML = `<button class="smkv-wlbtn${on ? ' on' : ''}" title="${on ? 'Remove from your watchlist' : 'Add to your watchlist (others see it on your profile)'}">${on ? '★ On watchlist' : '☆ Watchlist'}</button>`;
        slot.firstChild.onclick = async () => {
          const want = !WL.keys.has(wlKey(q));
          try { await apiPost('watchlist', { ...q, on: want }); } catch (e) { toast(e.message); return; }
          want ? WL.keys.add(wlKey(q)) : WL.keys.delete(wlKey(q));
          WL.loaded = null; draw(); renderNav();
          toast(want ? 'Added to your watchlist' : 'Removed from your watchlist');
        };
      };
      draw();
    }
    // a card on a profile / the watchlist → its page
    function openCard(c) {
      if (c.album != null && c.kind !== 'movie' && c.kind !== 'show') return (location.hash = `#/album/${encodeURIComponent(c.lib)}/${encodeURIComponent(c.album)}`);
      if (c.kind === 'show') location.hash = `#/show/${encodeURIComponent(c.lib)}/${encodeURIComponent(c.show)}`;
      else movieDetail(c.lib, c.movie ? String(c.movie) : c.path);
    }
    const cardRow = (list, opts = {}) => list.map((c, i) => posterCard({ key: String(i), title: c.title, img: c.poster || coverUrl(c.cover),
      square: c.album != null && c.kind !== 'movie' && c.kind !== 'show',
      sub: [c.sub, c.plays ? `${c.plays} play${c.plays > 1 ? 's' : ''}` : '', opts.when && c.at ? ago(c.at) : ''].filter(Boolean).join(' · '),
      bar: c.pos ? progressBar({ pos: c.pos, duration: c.duration }) : '' })).join('');
    // this month's top songs: a numbered list (cover, title, artist, plays) — opens the album
    const songList = (list) => `<div class="smkv-topsongs">${list.map((c, i) => `<a href="#/album/${encodeURIComponent(c.lib)}/${encodeURIComponent(c.album)}">
      <b>${i + 1}</b>${c.cover ? `<img loading="lazy" src="${esc(coverUrl(c.cover))}" alt="">` : '<i>🎵</i>'}<span><span>${esc(c.title)}</span><small class="smkv-dim2">${esc(c.sub || '')}</small></span>
      <small class="smkv-dim2">${c.plays} play${c.plays > 1 ? 's' : ''}</small></a>`).join('')}</div>`;
    function bindCardList(root, list) {
      root.querySelectorAll('.smkv-card').forEach((el) => el.onclick = () => openCard(list[+el.dataset.k]));
    }
    async function profileView(name) {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      const p = await api('profile/' + encodeURIComponent(name));
      const av = p.me
        ? `<div class="smkv-profav"><button class="smkv-profpic" title="Change your picture">${avatarHtml(p.user, 76)}<i>📷</i></button>
            <div><button class="smkv-link" id="smkv-pavset">Change picture</button>${BR.me.avatar ? `<br><button class="smkv-link" id="smkv-pavdel">Remove</button>` : ''}</div></div>`
        : avatarHtml(p.user, 76);
      const head = `<div class="smkv-prof">${av}<div><h2>${esc(p.user)}${p.admin ? ' <span class="smkv-dim2" style="font-size:13px;font-weight:400">admin</span>' : ''}</h2>
        ${p.private ? '' : `${badgeIcons(p.badges)}<div class="smkv-dim2">${[
          `🎬 ${fmtHrs((p.totals || {}).video || 0)}`, `${(p.counts || {}).films || 0} films`, `${(p.counts || {}).episodes || 0} episodes`,
          `🎵 ${fmtHrs((p.totals || {}).music || 0)}`, p.streak ? `🔥 ${p.streak}-day streak` : '', p.since ? 'since ' + new Date(p.since).toLocaleDateString(undefined, { month: 'short', year: 'numeric' }) : ''].filter(Boolean).join(' · ')}</div>`}
        </div></div>`;
      if (p.private) {
        view.innerHTML = head + `<div class="smkv-dim" style="margin-top:18px">🔒 ${esc(p.user)} keeps what they watch private.</div>`;
        return;
      }
      const sec = (title, list, empty, opts) => `<h3 class="smkv-h">${title} <span class="smkv-dim2">${list.length || ''}</span></h3>` + (list.length
        ? `<div class="${opts && opts.grid ? 'smkv-grid' : 'smkv-row'}" data-sec="${title}">${cardRow(list, opts)}</div>` : `<div class="smkv-dim2">${empty}</div>`);
      const tm = p.topMusic || {};
      const monthName = tm.month ? new Date(tm.month + '-01T12:00').toLocaleDateString(undefined, { month: 'long' }) : 'this month';
      const music = (p.nowPlaying ? sec('🎧 Listening now', [p.nowPlaying], '', {}) : '')
        + sec('🎵 Recently played', p.listening || [], 'Nothing played yet (songs count from Delos 2.8.54 on).', { when: true })
        + ((tm.songs || []).length ? `<h3 class="smkv-h">🏆 Top of ${esc(monthName)}</h3>
            <div class="smkv-topmusic">
              <div><h4 class="smkv-dim2">Artists</h4><div class="smkv-row" data-sec="top-artists">${cardRow(tm.artists || [])}</div></div>
              <div><h4 class="smkv-dim2">Albums</h4><div class="smkv-row" data-sec="top-albums">${cardRow(tm.albums || [])}</div></div>
              <div><h4 class="smkv-dim2">Songs</h4>${songList(tm.songs)}</div>
            </div>` : '');
      view.innerHTML = head
        + sec('▶ Watching now', p.watching, p.me ? 'Nothing started.' : 'Nothing started.', { when: true })
        + music
        + sec('⭐ Watchlist', p.watchlist, p.me ? 'Add films and series with ☆ Watchlist on their page.' : 'Empty.', {})
        + sec('✓ Watched', p.watched, 'Nothing watched to the end yet.', { grid: true, when: true })
        + (p.me && p.watched.length ? '<div style="margin-top:6px"><button class="smkv-btn2" id="smkv-donaclr" title="Take the ✓ off everything you watched — where you stopped in unfinished ones stays">Clear all ✓ watched…</button></div>' : '')
        + (p.me ? `<div class="smkv-dim2" style="margin-top:18px">Everyone signed in to this server can see this page (titles in libraries they can't open are left out).
            To keep it private, turn on <i>Hide what I'm watching from others</i> in 💬 Chat.</div>` : '');
      const dclr = $('#smkv-donaclr');
      if (dclr) dclr.onclick = async () => {
        if (!confirm('Take the ✓ off everything you watched?\n\nFilms and episodes show as not watched again (your "Watched" list empties, and badges for finished titles go too).')) return;
        try { const r = await apiPost('watched/clear', {}); BR.data = {}; toast(`Cleared ${r.cleared} ✓`, 3000); profileView(name); } catch (x) { toast(x.message); }
      };
      if (p.me) {
        const again = () => profileView(name);
        view.querySelector('.smkv-profpic').onclick = () => changeAvatar(again);
        $('#smkv-pavset').onclick = () => changeAvatar(again);
        const del = $('#smkv-pavdel'); if (del) del.onclick = () => removeAvatar(again);
      }
      const lists = { '▶ Watching now': p.watching, '⭐ Watchlist': p.watchlist, '✓ Watched': p.watched,
        '🎧 Listening now': p.nowPlaying ? [p.nowPlaying] : [], '🎵 Recently played': p.listening || [], 'top-artists': tm.artists || [], 'top-albums': tm.albums || [] };
      view.querySelectorAll('[data-sec]').forEach((el) => bindCardList(el, lists[el.dataset.sec]));
      if (p.me) { WL.keys = new Set(p.watchlist.map((c) => wlKey(c))); renderNav(); }
    }
    async function watchlistView() {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      const d = await wlLoad(true);
      if (!d) throw new Error("couldn't load your watchlist");
      view.innerHTML = `<h2 class="smkv-pageh">⭐ Watchlist</h2>` + (d.items.length
        ? `<div class="smkv-grid" id="smkv-wl">${cardRow(d.items)}</div>`
        : '<div class="smkv-dim">Nothing yet — open a film or a series and press ☆ Watchlist.</div>');
      const g = $('#smkv-wl'); if (g) bindCardList(g, d.items);
    }

    // ------------------------------------------------------------ ranking
    const badgeIcons = (list, max) => (list || []).length ? `<span class="smkv-badges">${list.slice(0, max || 99).map((b) => `<i title="${esc(b.name + ' — ' + b.desc)}">${esc(b.icon)}</i>`).join('')}</span>` : '';
    const fmtHrs = (sec) => sec >= 3600 ? `${(sec / 3600).toFixed(sec >= 36000 ? 0 : 1)} h` : `${Math.max(1, Math.round(sec / 60))} min`;
    async function rankingView(period) {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      const r = await api('ranking', { period });
      const periods = { week: 'This week', month: 'This month', year: 'This year', all: 'All time' };
      const medal = (i) => ['🥇', '🥈', '🥉'][i] || `<span class="smkv-rk">${i + 1}</span>`;
      const board = (rows, kind) => {
        if (!rows.length) return `<div class="smkv-dim2" style="padding:12px 0">Nobody yet ${period === 'all' ? '' : periods[period].toLowerCase()} — press play!</div>`;
        const top = kind === 'video' ? rows[0].video : rows[0].music;
        return rows.map((x, i) => {
          const v = kind === 'video' ? x.video : x.music;
          return `<div class="smkv-rank${x.user === BR.me.user ? ' me' : ''}">
            <span class="smkv-rkm">${medal(i)}</span>${avatarHtml(x.user, 30)}
            <div class="smkv-rkb"><div><a class="smkv-ulink" href="#/u/${encodeURIComponent(x.user)}"><b>${esc(x.user)}</b></a>${badgeIcons(r.badges[x.user])}</div>
              <div class="smkv-rkbar"><i style="width:${(v / top * 100).toFixed(1)}%"></i></div></div>
            <div class="smkv-rkv"><b>${fmtHrs(v)}</b><span class="smkv-dim2">${kind === 'video' ? `${x.titles} finished` : `${x.songs} songs`}</span></div></div>`;
        }).join('');
      };
      const mine = r.badges[BR.me.user] || [];
      const me = r.me || {};
      view.innerHTML = `<h2 class="smkv-pageh">🏆 Ranking</h2>
        <div class="smkv-tabs">${Object.entries(periods).map(([k, v]) => `<a href="#/ranking/${k}" class="${k === r.period ? 'on' : ''}">${v}</a>`).join('')}</div>
        <div class="smkv-ranks">
          <section><h3 class="smkv-h">🎬 Watched the most</h3>${board(r.video, 'video')}</section>
          <section><h3 class="smkv-h">🎵 Listened the most</h3>${board(r.music, 'music')}</section>
        </div>
        <h3 class="smkv-h">Your badges</h3>
        ${r.hidden ? '<div class="smkv-dim2">You hide what you watch, so you are not on the ranking and get no badges. Change it in Settings.</div>' : `
        <div class="smkv-mybadges">${mine.length ? mine.map((b) => `<div class="smkv-mybadge"><span>${esc(b.icon)}</span><div><b>${esc(b.name)}</b><div class="smkv-dim2">${esc(b.desc)}</div></div></div>`).join('') : '<div class="smkv-dim2">No badges yet — watch or listen for an hour to get your first.</div>'}</div>
        <div class="smkv-dim2" style="margin-top:10px">${periods[r.period]}: 🎬 ${fmtHrs(me.video || 0)} · ${me.titles || 0} finished · 🎵 ${fmtHrs(me.music || 0)} · ${me.songs || 0} songs${r.streak ? ` · 🔥 ${r.streak}-day streak` : ''}</div>`}
        <details class="smkv-howrank"><summary>How it works</summary><div class="smkv-dim2">Time counts while something is actually playing (paused or skipped-over time doesn't).
          A movie or episode counts as finished once you've watched 90 % of it. Badges come from your all-time totals:
          ${(r.tiers || []).map((t) => `${esc(t.video)} / ${esc(t.music)} at ${t.hours} h`).join(' · ')} · 📺 25 / 📼 100 finished · 📻 1000 songs · 🔥 7+ days in a row · 👑 / 🎤 the most this month.
          People who hide their activity aren't ranked.</div></details>`;
    }

    // ------------------------------------------------------------ requests (ask for films / series that aren't here)
    const RQ = { kind: lsGet('rqKind', 'movie'), q: '', results: null, seq: 0 };
    const rqStatus = { pending: ['⏳', 'Waiting'], approved: ['👍', 'Approved'], available: ['✅', 'Available'], declined: ['✕', 'Declined'] };
    const ago = (ts) => {
      const s = Date.now() / 1000 - ts;
      if (s < 3600) return Math.max(1, Math.round(s / 60)) + ' min ago';
      if (s < 86400) return Math.round(s / 3600) + ' h ago';
      if (s < 86400 * 30) return Math.round(s / 86400) + ' d ago';
      return new Date(ts * 1000).toLocaleDateString();
    };
    const rqPill = (st) => `<span class="smkv-rqpill ${st}">${rqStatus[st][0]} ${rqStatus[st][1]}</span>`;
    function rqOpen(x) {
      if (x.kind === 'tv') location.hash = `#/show/${encodeURIComponent(x.lib)}/${encodeURIComponent(x.where)}`;
      else movieDetail(x.lib, String(x.tmdbId));
    }
    // admins see how many requests wait for them (in the menu)
    // menu badge: news about requests you asked / voted for, plus (admins) requests waiting
    function rqCount() {
      if (!BR.me || !feat('requests')) return;
      api('requests/counts').then((c) => {
        const n = (c.unread || 0) + (c.pending || 0);
        if (n !== BR.rqOpen) { BR.rqOpen = n; renderNav(); }
      }).catch(() => {});
    }
    async function requestsView() {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      const d = await api('requests');
      if (d.requests.some((x) => x.new)) apiPost('requests/seen', {}).then(rqCount).catch(() => {}); else rqCount();
      const open = d.requests.filter((x) => x.status === 'pending' || x.status === 'approved');
      const done = d.requests.filter((x) => x.status === 'available');
      const no = d.requests.filter((x) => x.status === 'declined');
      const row = (x) => `<div class="smkv-rq${x.new ? ' new' : ''}" data-id="${esc(x.id)}">
          <div class="smkv-rqp">${x.poster ? `<img src="${esc(x.poster)}" loading="lazy" alt="">` : '<span>🎬</span>'}</div>
          ${x.new ? '<span class="smkv-rqnew" title="Changed since you last looked">NEW</span>' : ''}
          <div class="smkv-rqb">
            <div class="smkv-rqt"><b>${esc(x.title)}</b>${x.year ? ` <span class="smkv-dim2">${x.year}</span>` : ''} <span class="smkv-dim2">· ${x.kind === 'tv' ? 'Series' : 'Film'}</span></div>
            <div class="smkv-rqm">${rqPill(x.status)}<span class="smkv-dim2">${x.mine ? 'You asked' : `${avatarHtml(x.by, 16)} ${esc(x.by)} asked`} · ${ago(x.created)}</span></div>
            ${x.note ? `<div class="smkv-rqnote">💬 ${esc(x.note)}</div>` : ''}
            ${x.overview ? `<div class="smkv-rqo smkv-dim2">${esc(x.overview)}</div>` : ''}
          </div>
          <div class="smkv-rqa">
            ${x.status === 'available' ? (x.canOpen ? '<button class="smkv-primary" data-a="open">▶ Open</button>' : '') : `<button class="smkv-btn2 smkv-vote${x.voted ? ' on' : ''}" data-a="vote" ${x.mine ? 'disabled title="You asked for it"' : 'title="I want this too"'}>👍 ${x.voteCount}</button>`}
            ${x.mine && x.status === 'pending' && !d.manage ? '<button class="smkv-btn2" data-a="del" title="Withdraw">Withdraw</button>' : ''}
            ${d.manage ? `<select class="smkv-btn2" data-a="st" title="Change the status">${Object.entries(rqStatus).map(([k, v]) => `<option value="${k}"${k === x.status ? ' selected' : ''}>${v[0]} ${v[1]}</option>`).join('')}</select>
              <button class="smkv-btn2" data-a="del" title="Delete the request">🗑</button>` : ''}
          </div></div>`;
      const sect = (title, list, empty) => `<h3 class="smkv-h">${title} <span class="smkv-dim2">${list.length || ''}</span></h3>${list.length ? `<div class="smkv-rqs">${list.map(row).join('')}</div>` : `<div class="smkv-dim2" style="padding:4px 0 10px">${empty}</div>`}`;
      view.innerHTML = `<h2 class="smkv-pageh">🙋 Requests</h2>
        ${d.tmdb ? `<form class="smkv-rqsearch" id="smkv-rqf">
          <div class="smkv-seg"><button type="button" data-k="movie">🎬 Films</button><button type="button" data-k="tv">📺 Series</button></div>
          <input class="smkv-inp" name="q" placeholder="Find a film or a series to ask for…" autocomplete="off" value="${esc(RQ.q)}">
        </form><div id="smkv-rqres"></div>` : '<div class="smkv-dim2">Searching needs a TMDB API key — an admin can add one in the dashboard.</div>'}
        ${sect('Open', open, 'Nothing asked for yet — search above.')}
        ${done.length ? sect('Here now', done.slice(0, 30), '') : ''}
        ${no.length ? `<details class="smkv-rqdecl"><summary class="smkv-h">Declined <span class="smkv-dim2">${no.length}</span></summary><div class="smkv-rqs">${no.map(row).join('')}</div></details>` : ''}`;
      const f = $('#smkv-rqf');
      if (f) {
        const seg = () => f.querySelectorAll('.smkv-seg button').forEach((b) => b.classList.toggle('on', b.dataset.k === RQ.kind));
        seg();
        f.querySelectorAll('.smkv-seg button').forEach((b) => b.onclick = () => { RQ.kind = b.dataset.k; lsSet('rqKind', RQ.kind); seg(); rqSearch(); });
        let t = 0;
        f.q.oninput = () => { RQ.q = f.q.value; clearTimeout(t); t = setTimeout(rqSearch, 350); };
        f.onsubmit = (e) => { e.preventDefault(); clearTimeout(t); rqSearch(); };
        if (RQ.q) rqSearch(); else if (!open.length) f.q.focus();
      }
      view.querySelectorAll('.smkv-rq').forEach((el) => {
        const x = d.requests.find((r) => r.id === el.dataset.id);
        el.querySelectorAll('[data-a]').forEach((b) => {
          const act = async () => {
            try {
              if (b.dataset.a === 'open') return rqOpen(x);
              if (b.dataset.a === 'vote') await apiSend('POST', `requests/${x.id}/vote`, { on: !x.voted });
              if (b.dataset.a === 'del') {
                if (!confirm(x.mine && !d.manage ? `Withdraw your request for “${x.title}”?` : `Delete the request for “${x.title}”?`)) return;
                await apiSend('DELETE', `requests/${x.id}`);
              }
              if (b.dataset.a === 'st') {
                let note = x.note || '';
                if (b.value === 'declined') { const n = prompt('Why? (shown to the people who asked — optional)', note); if (n === null) { b.value = x.status; return; } note = n; }
                await apiSend('POST', `requests/${x.id}/status`, { status: b.value, note });
              }
              requestsView();
            } catch (e) { toast(e.message); }
          };
          if (b.tagName === 'SELECT') b.onchange = act; else b.onclick = act;
        });
      });
    }
    async function rqSearch() {
      const box = $('#smkv-rqres'); if (!box) return;
      const q = RQ.q.trim(), seq = ++RQ.seq;
      if (!q) { box.innerHTML = ''; return; }
      box.innerHTML = '<div class="smkv-dim2" style="padding:10px 0">Searching…</div>';
      let r;
      try { r = await api('requests/search', { q, kind: RQ.kind }); } catch (e) { box.innerHTML = `<div class="smkv-dim2">${esc(e.message)}</div>`; return; }
      if (seq !== RQ.seq) return;
      if (!r.results.length) { box.innerHTML = `<div class="smkv-dim2" style="padding:10px 0">Nothing found for “${esc(q)}”. Try the original title, or add the year (e.g. “Dune 2021”).</div>`; return; }
      box.innerHTML = `<div class="smkv-rqgrid">${r.results.map((x, i) => {
        const rq = x.request;
        let btn;
        if (x.have) btn = '<button class="smkv-btn2" data-i="' + i + '" data-a="open">✓ Here — open</button>';
        else if (rq && rq.status === 'declined') btn = `<span class="smkv-dim2">${rqPill('declined')}</span>`;
        else if (rq) btn = rq.voted ? `${rqPill(rq.status)}<span class="smkv-dim2"> · 👍 ${rq.voteCount}</span>` : `<button class="smkv-btn2" data-i="${i}" data-a="vote">👍 Me too · ${rq.voteCount}</button>`;
        else btn = `<button class="smkv-primary" data-i="${i}" data-a="ask">＋ Request</button>`;
        return `<div class="smkv-rqc"><div class="smkv-poster">${x.poster ? `<img src="${esc(x.poster)}" loading="lazy" alt="">` : `<span>${esc(x.title)}</span>`}</div>
          <div class="smkv-rqct" title="${esc(x.overview || '')}"><b>${esc(x.title)}</b> <span class="smkv-dim2">${x.year || ''}</span></div><div class="smkv-rqcb">${btn}</div></div>`;
      }).join('')}</div>`;
      box.querySelectorAll('button[data-i]').forEach((b) => b.onclick = async () => {
        const x = r.results[+b.dataset.i];
        try {
          if (b.dataset.a === 'open') return rqOpen({ kind: x.kind, lib: x.lib, where: x.where, tmdbId: x.id });
          b.disabled = true;
          if (b.dataset.a === 'ask') await apiSend('POST', 'requests', { kind: x.kind, tmdbId: x.id });
          else await apiSend('POST', `requests/${x.request.id}/vote`, { on: true });
          toast(b.dataset.a === 'ask' ? `Asked for “${x.title}” — you'll hear when it's here` : `Added your vote for “${x.title}”`);
          requestsView();
        } catch (e) { b.disabled = false; toast(e.message); }
      });
    }

    // ------------------------------------------------------------ downloads
    // "Show.Name.S01E07-S01E08.1080p…", "Show Name Season 2", "Show.Name.2x05" → the series it belongs to
    function seriesOf(name) {
      const m = /^(.+?)[\s._\-[(]+(?:S\d{1,2}(?:[\s._-]?E\d{1,3})?|Season[\s._-]?\d{1,2}|\d{1,2}x\d{2,3})(?![\p{L}\p{N}])/iu.exec(name || '');
      if (!m) return null;
      const title = m[1].replace(/[._]+/g, ' ').replace(/\s*[[(]?(19|20)\d{2}[\])]?\s*$/, '').replace(/[\s-]+$/, '').trim();
      const key = title.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
      return key ? { key, title } : null;
    }
    // groups of 2+ jobs of the same series (episodes sorted), plus byJob: job id → group key
    function seriesGroups(jobs) {
      const all = new Map();
      for (const j of jobs) {
        const s = seriesOf(j.name);
        if (!s) continue;
        if (!all.has(s.key)) all.set(s.key, { title: s.title, jobs: [] });
        all.get(s.key).jobs.push(j);
      }
      const out = new Map(); out.byJob = new Map();
      for (const [k, g] of all) {
        if (g.jobs.length < 2) continue;
        g.jobs.sort((a, b) => (a.name || '').localeCompare(b.name || '', undefined, { numeric: true, sensitivity: 'base' }));
        out.set(k, g); g.jobs.forEach((j) => out.byJob.set(j.id, k));
      }
      return out;
    }
    // the library picker of the download form; "＋ New library…" makes a typed one on the spot
    const libOptions = (libs) => libs.map((l) => `<option value="${esc(l.id)}">${typeIcon[l.type] || '📁'} ${esc(l.name)}${esc(ownerTag(l))}</option>`).join('')
      + '<option value="__new">＋ New library (movies / TV / music)…</option>';
    function newLibraryDialog() {
      return new Promise((res) => detailModal(`<h2>New library</h2>
        <div class="smkv-dim2">A folder of its own in your space. Movies and TV series get posters and details from TMDB; episode files are grouped into series in any video library.</div>
        <form id="smkv-nlf" style="display:flex;flex-direction:column;gap:10px;margin-top:12px">
          <input class="smkv-inp" name="name" placeholder="Name, e.g. Korean series" autocomplete="off" required>
          <select class="smkv-inp" name="type"><option value="tv">📺 TV series</option><option value="movies">🎬 Movies</option><option value="music">🎵 Music</option><option value="videos">📁 Other videos</option></select>
          <label class="smkv-check"><input type="checkbox" name="shared" ${BR.me.admin ? 'checked' : ''}> Share with everyone</label>
          <div style="display:flex;gap:8px;justify-content:flex-end"><button type="button" class="smkv-btn2" id="smkv-nlno">Cancel</button><button class="smkv-primary">＋ Create</button></div>
        </form>`, (root, close) => {
        const f = root.querySelector('#smkv-nlf');
        f.name.focus();
        root.querySelector('#smkv-nlno').onclick = () => { close(); res(null); };
        f.onsubmit = async (e) => {
          e.preventDefault();
          if (!f.name.value.trim()) return;
          try {
            const r = await fetch(new URL('api/my/libraries', BASE), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ name: f.name.value.trim(), type: f.type.value, shared: f.shared.checked }) });
            const j = await r.json().catch(() => ({}));
            if (!r.ok) throw new Error(j.error || r.statusText);
            close(); res(j.id);
          } catch (x) { toast(x.message, 5000); }
        };
      }));
    }
    // give a personal library to everyone: as a server library, or moved into one
    function giveLibrary(l, all) {
      const music = l.type === 'music';
      const targets = all.filter((x) => !x.owner && (x.type === 'music') === music);
      return new Promise((res) => detailModal(`<h2>🎁 Give “${esc(l.name)}” to everyone</h2>
        <div class="smkv-dim2">It stops being yours: it no longer counts toward your space, and only admins can change or delete it.</div>
        <form id="smkv-gvf" class="smkv-pform">
          <label class="smkv-check"><input type="radio" name="mode" value="own" checked> As its own library — everyone sees “${esc(l.name)}”</label>
          <label class="smkv-check"><input type="radio" name="mode" value="into" ${targets.length ? '' : 'disabled'}> Into a library everyone has${targets.length ? '' : ' (none of this kind)'}</label>
          <div id="smkv-gvinto" hidden style="display:flex;flex-direction:column;gap:8px;padding-left:24px">
            <select class="smkv-inp" name="into">${targets.map((x) => `<option value="${esc(x.id)}">${typeIcon[x.type] || '📁'} ${esc(x.name)}</option>`).join('')}</select>
            <label>as the folder <input class="smkv-inp" name="folder" value="${esc(l.name)}"></label>
            <div class="smkv-dim2">The files move there and this library is removed. Torrents still seeding from it stop (the files stay). Watch positions and playlists follow.</div>
          </div>
          <div style="display:flex;gap:8px;justify-content:flex-end"><button type="button" class="smkv-btn2" id="smkv-gvno">Cancel</button><button class="smkv-primary">🎁 Give</button></div>
        </form>`, (root, close) => {
        const f = root.querySelector('#smkv-gvf');
        f.onchange = () => { root.querySelector('#smkv-gvinto').hidden = f.mode.value !== 'into'; };
        root.querySelector('#smkv-gvno').onclick = () => { close(); res(false); };
        f.onsubmit = async (e) => {
          e.preventDefault();
          const body = { mode: f.mode.value, into: f.into ? f.into.value : '', folder: f.folder.value };
          if (!confirm(body.mode === 'own' ? `Give “${l.name}” to everyone? You can't take it back yourself.` : `Move everything in “${l.name}” into “${(targets.find((x) => x.id === body.into) || {}).name}”? You can't take it back yourself.`)) return;
          try {
            await apiPost(`my/libraries/${encodeURIComponent(l.id)}/give`, body);
            close(); toast(body.mode === 'own' ? `🎁 “${l.name}” is now everyone's` : '🎁 Moved — the library is being scanned', 5000);
            await loadLibs(); res(true);
          } catch (x) { toast(x.message, 6000); }
        };
      }));
    }
    // simple pages for long lists: pager(key, list, redraw) → {items, bar, bind(root)}; page size remembered
    const PG = {};
    function pager(key, list, redraw) {
      const st = PG[key] || (PG[key] = { p: 0, n: lsGet('pg:' + key, 20) });
      const pages = Math.max(1, Math.ceil(list.length / st.n));
      st.p = Math.min(st.p, pages - 1);
      const items = list.slice(st.p * st.n, st.p * st.n + st.n);
      const bar = list.length > 10 ? `<div class="smkv-pager" data-pg="${esc(key)}">
          <button data-go="0" ${st.p ? '' : 'disabled'}>«</button><button data-go="${st.p - 1}" ${st.p ? '' : 'disabled'}>‹</button>
          <span>${st.p * st.n + 1}–${Math.min(list.length, (st.p + 1) * st.n)} of ${list.length}</span>
          <button data-go="${st.p + 1}" ${st.p < pages - 1 ? '' : 'disabled'}>›</button><button data-go="${pages - 1}" ${st.p < pages - 1 ? '' : 'disabled'}>»</button>
          <select>${[10, 20, 50, 100].map((n) => `<option ${n === st.n ? 'selected' : ''}>${n}</option>`).join('')}</select><span class="smkv-dim2">per page</span></div>` : '';
      return {
        items, bar,
        bind(root) {
          const b = root.querySelector(`.smkv-pager[data-pg="${key}"]`);
          if (!b) return;
          b.querySelectorAll('[data-go]').forEach((x) => x.onclick = () => { st.p = +x.dataset.go; Promise.resolve(redraw()).then(() => requestAnimationFrame(() => root.isConnected && root.scrollIntoView({ block: 'start' }))).catch(() => {}); });
          b.querySelector('select').onchange = (e) => { st.n = +e.target.value; st.p = 0; lsSet('pg:' + key, st.n); redraw(); };
        },
      };
    }
    // ⬆ Upload (upload.go, web/upload.js): admins, and users with FTP access "upload" — into the
    // libraries they can see, as over FTP (they may replace only what they uploaded themselves)
    async function uploadView(path) {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      if (!BR.me || !BR.me.upload) { view.innerHTML = '<div class="smkv-dim">Uploading needs FTP access “upload” — ask an admin.</div>'; return; }
      if (!window.DelosUpload) await new Promise((ok) => { const x = document.createElement('script'); x.src = new URL('upload.js', BASE).href; x.onload = ok; x.onerror = ok; document.head.appendChild(x); });
      const top = await api('upload/list');
      if (!path && top.libs.length === 1) path = top.libs[0].id;
      const d = path ? await api('upload/list?path=' + encodeURIComponent(path)) : null;
      const parts = path ? path.split('/') : [];
      const libName = (id) => (top.libs.find((l) => l.id === id) || {}).name || id;
      const go = (p) => { location.hash = '#/upload' + (p ? '/' + p.split('/').map(encodeURIComponent).join('/') : ''); };
      view.innerHTML = `<h2 class="smkv-pageh">⬆ Upload</h2>
        <div class="smkv-dim2" style="margin:-4px 0 12px">Into the libraries you can see, as over FTP: you can replace only what you uploaded yourself.${top.maxMB ? ` Files up to ${fmtSize(top.maxMB * 1048576)}.` : ''} A file that stopped half way carries on when you send it again.</div>
        <div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:10px">
          <span><a href="#/upload" data-p="">Libraries</a>${parts.map((x, i) => ` / <a href="#" data-p="${esc(parts.slice(0, i + 1).join('/'))}">${esc(i ? x : libName(x))}</a>`).join('')}</span>
          <span style="flex:1"></span>
          ${d ? '<button class="smkv-btn2" id="up-mk">＋ New folder</button><label class="smkv-primary" style="cursor:pointer">⬆ Choose files<input type="file" id="up-f" multiple hidden></label>' : ''}</div>
        <div id="up-rows"></div>
        <div id="up-drop" style="border:1px dashed #3a4456;border-radius:10px;padding:6px 10px;min-height:120px">
          ${!d ? top.libs.map((l) => `<div style="padding:6px 0"><a href="#" data-p="${esc(l.id)}">📚 ${esc(l.name)}</a> <span class="smkv-dim2">${esc(l.type)}</span></div>`).join('') || '<div class="smkv-dim">No library you can upload into.</div>'
            : (d.entries.map((e) => e.dir ? `<div style="padding:5px 0"><a href="#" data-p="${esc(path + '/' + e.name)}">📁 ${esc(e.name)}</a></div>`
              : `<div style="padding:5px 0" class="smkv-dim2">📄 ${esc(e.name)} · ${fmtSize(e.size)}${e.mine ? ' · yours' : ''}</div>`).join('') || '<div class="smkv-dim2" style="padding:6px 0">Empty folder</div>')
              + `<div class="smkv-dim2" style="padding:8px 0 2px">Drop files here, or ⬆ Choose files.${d.free ? ' ' + fmtSize(d.free) + ' free on this disk.' : ''}</div>`}</div>`;
      view.querySelectorAll('[data-p]').forEach((a) => { a.onclick = (e) => { e.preventDefault(); go(a.dataset.p); }; });
      if (!d) return;
      const rows = view.querySelector('#up-rows');
      async function send(files) {
        if (!window.DelosUpload) return toast("Couldn't load the uploader");
        for (const f of files) {
          const row = document.createElement('div');
          row.style.cssText = 'display:flex;gap:10px;align-items:center;font-size:13px;padding:4px 0';
          row.innerHTML = `<span style="flex:0 1 45%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">⬆ ${esc(f.name)}</span><span class="smkv-pbar" style="position:relative;flex:1;height:6px;border-radius:3px"><i style="width:0"></i></span><span class="smkv-dim2" data-t style="min-width:140px;text-align:right">waiting…</span><button class="smkv-btn2" title="Stop — sending it again carries on">✕</button>`;
          rows.appendChild(row); f._row = row;
        }
        for (const f of files) {
          const row = f._row, bar = row.querySelector('i'), txt = row.querySelector('[data-t]'), ac = new AbortController();
          row.querySelector('button').onclick = () => ac.abort();
          let t0 = 0, b0 = 0;
          const attempt = async (overwrite) => {
            try {
              await window.DelosUpload.send(BASE, f, path, { overwrite, signal: ac.signal, onProgress: (s, t) => {
                if (!t0) { t0 = Date.now(); b0 = s; }
                bar.style.width = (t ? s / t * 100 : 100) + '%'; const sec = (Date.now() - t0) / 1000;
                txt.textContent = `${fmtSize(s)} / ${fmtSize(t)}${sec > 2 && s > b0 ? ' · ' + fmtSize((s - b0) / sec) + '/s' : ''}`; } });
              txt.textContent = '✓ ' + fmtSize(f.size); row.querySelector('button').remove();
            } catch (x) {
              if (x.name === 'AbortError') { txt.textContent = 'stopped'; return; }
              if (x.status === 409 && /there already/.test(x.message) && !overwrite) {
                if (confirm(`“${f.name}” is there already. Replace it?`)) return attempt(true);
                txt.textContent = 'skipped — there already'; return;
              }
              txt.textContent = '✗ ' + x.message;
            }
          };
          await attempt(false);
        }
        toast('Done — the library picks the new files up in a minute', 3500);
        if (location.hash.startsWith('#/upload')) { const keep = rows; await uploadView(path); view.querySelector('#up-rows').replaceWith(keep); }
      }
      view.querySelector('#up-f').onchange = (e) => { const fs = [...e.target.files]; e.target.value = ''; if (fs.length) send(fs); };
      const drop = view.querySelector('#up-drop');
      drop.ondragover = (e) => { if ([...e.dataTransfer.types].includes('Files')) { e.preventDefault(); drop.style.borderColor = '#4f8cff'; } };
      drop.ondragleave = () => { drop.style.borderColor = '#3a4456'; };
      drop.ondrop = (e) => { e.preventDefault(); drop.style.borderColor = '#3a4456'; const fs = [...e.dataTransfer.files]; if (fs.length) send(fs); };
      view.querySelector('#up-mk').onclick = async () => {
        const n = prompt('New folder name'); if (!n) return;
        try { await apiPost('upload/mkdir', { dir: path, name: n }); } catch (x) { return toast(x.message); }
        go(path + '/' + n.trim());
      };
    }

    async function downloadsView() {
      setToolbar('', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      if (!canDownload()) { view.innerHTML = '<div class="smkv-dim">Ask an admin for the downloader role.</div>'; return; }
      let d = await api('downloads');
      const libs = [...d.libraries].sort((a, b) => ((a.type === 'music') === (BR.mode === 'music') ? 0 : 1) - ((b.type === 'music') === (BR.mode === 'music') ? 0 : 1));
      view.innerHTML = `<h2 class="smkv-pageh">Downloads</h2>
        <form id="smkv-dlf" class="smkv-dlform">
          <input name="source" placeholder="https://… link, YouTube link / playlist, or magnet:?xt=…" autocomplete="off">
          <label class="smkv-check" id="smkv-ytpl" hidden title="This YouTube link is in a playlist: download every video of it"><input type="checkbox" name="playlist"> Whole playlist</label>
          <select name="afmt" id="smkv-afmt" hidden title="YouTube into a music library: the audio as M4A (YouTube's AAC as it is) or MP3 (re-encoded, plays everywhere)"><option value="m4a">M4A</option><option value="mp3">MP3</option></select>
          <label class="smkv-tfile" title="Upload .torrent files (you can pick several)"><input type="file" name="file" multiple accept=".torrent,application/x-bittorrent"><span>📎 .torrent</span></label>
          <select name="lib">${libOptions(libs)}</select>
          <input name="subdir" list="smkv-dldirs" placeholder="folder (optional)" autocomplete="off"><datalist id="smkv-dldirs"></datalist>
          <button class="smkv-primary">⬇ Download</button>
        </form>
        <div class="smkv-dim2" id="smkv-dlrt"></div>
        <div id="smkv-dllist"></div>
        <h3 class="smkv-h">My libraries <span class="smkv-dim2" id="smkv-myuse"></span></h3>
        <div id="smkv-mylibs"></div>
        <form id="smkv-mynew" class="smkv-dlform">
          <input name="name" placeholder="New library name" autocomplete="off" style="flex:1;min-width:180px">
          <select name="type"><option value="movies">🎬 Movies</option><option value="tv">📺 TV series</option><option value="music">🎵 Music</option><option value="videos">📁 Other videos</option></select>
          <label class="smkv-check"><input type="checkbox" name="shared"> Share with everyone</label>
          <button>＋ Create</button>
        </form>`;
      const f = $('#smkv-dlf');
      const loadDirs = async () => {
        try { const r = await api('downloads/dirs', { lib: f.lib.value }); $('#smkv-dldirs').innerHTML = r.dirs.map((x) => `<option value="${esc(x)}">`).join(''); } catch (_) {}
      };
      let lastLib = f.lib.value;
      f.lib.onchange = async () => {
        if (f.lib.value !== '__new') { lastLib = f.lib.value; return loadDirs(); }
        f.lib.value = lastLib;
        const id = await newLibraryDialog();
        if (!id) return;
        toast('Library created'); await loadLibs();
        d = await api('downloads');
        f.lib.innerHTML = libOptions(d.libraries);
        f.lib.value = lastLib = id; loadDirs(); drawMine();
      };
      loadDirs();
      try { f.afmt.value = localStorage.getItem('smkv-afmt') || 'm4a'; } catch { /* no storage */ }
      f.afmt.onchange = () => { try { localStorage.setItem('smkv-afmt', f.afmt.value); } catch { /* no storage */ } };
      const ytForm = () => { // a YouTube video that's part of a playlist: offer the whole playlist; into music: M4A or MP3
        let u = null; try { u = new URL(f.source.value.trim()); } catch { /* not a URL */ }
        const yt = !!(u && /(^|\.)(youtube\.com|youtu\.be)$/.test(u.hostname));
        $('#smkv-ytpl').hidden = !(yt && u.searchParams.get('list') && u.searchParams.get('v'));
        $('#smkv-afmt').hidden = !(yt && (d.libraries.find((l) => l.id === f.lib.value) || {}).type === 'music');
      };
      f.source.oninput = ytForm;
      f.lib.addEventListener('change', ytForm);
      f.file.onchange = () => {
        const n = f.file.files.length;
        f.querySelector('.smkv-tfile span').textContent = n > 1 ? `📎 ${n} files` : n ? '📎 ' + f.file.files[0].name : '📎 .torrent';
        f.querySelector('.smkv-tfile').title = n ? [...f.file.files].map((x) => x.name).join('\n') : 'Upload .torrent files (you can pick several)';
      };
      const sendFile = (file) => (force) => {
        const fd = new FormData(); fd.append('file', file); fd.append('lib', f.lib.value); fd.append('subdir', f.subdir.value);
        if (force) fd.append('force', '1');
        return fetch(new URL('api/downloads/torrent', BASE), { method: 'POST', body: fd, credentials: 'same-origin' });
      };
      const sendLink = (force) => fetch(new URL('api/downloads', BASE), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ source: f.source.value.trim(), lib: f.lib.value, subdir: f.subdir.value, force, playlist: !$('#smkv-ytpl').hidden && f.playlist.checked,
          audio: $('#smkv-afmt').hidden ? '' : f.afmt.value }) });
      // one download; a duplicate asks first (409 = may download anyway, 422 = can't, e.g. already in rtorrent). false = skipped
      async function addOne(send, label) {
        let r = await send(false);
        if (r.status === 409 || r.status === 422) {
          const j = await r.json().catch(() => ({}));
          const items = ((j.duplicate && j.duplicate.items) || []).slice(0, 6).map((i) => `• ${i.libName} · ${i.name}`).join('\n');
          if (!j.canForce) throw new Error(j.error || 'Already downloaded');
          if (!confirm(`${label ? label + '\n\n' : ''}${j.error}${items ? '\n\n' + items : ''}\n\nDownload anyway?`)) return false;
          r = await send(true);
        }
        if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
        return true;
      }
      f.onsubmit = async (e) => {
        e.preventDefault();
        const files = [...f.file.files], link = f.source.value.trim();
        if (!files.length && !link) return toast('Paste a link or choose .torrent files');
        const btn = f.querySelector('button.smkv-primary'); btn.disabled = true;
        let added = 0; const failed = [];
        try {
          for (const [i, file] of files.entries()) {
            if (files.length > 1) btn.textContent = `⬇ ${i + 1} / ${files.length}…`;
            try { if (await addOne(sendFile(file), files.length > 1 ? file.name : '')) added++; } catch (x) { failed.push(`${file.name}: ${x.message}`); }
          }
          if (link) { try { if (await addOne(sendLink, '')) added++; } catch (x) { failed.push(x.message); } }
        } finally { btn.disabled = false; btn.textContent = '⬇ Download'; }
        if (added) { f.source.value = ''; f.file.value = ''; f.file.onchange(); f.source.oninput(); refresh(); }
        if (failed.length) toast(`${added ? `${added} added · ` : ''}${failed.length} failed — ${failed.slice(0, 3).join(' · ')}${failed.length > 3 ? ' …' : ''}`, 8000);
        else if (added) toast(added > 1 ? `${added} downloads added` : 'Download added');
      };
      async function drawMine() {
        let m;
        try { m = await api('my/libraries'); } catch (_) { return; }
        const u = m.usage || {};
        $('#smkv-myuse').textContent = `· ${u.items || 0}${m.maxItems ? '/' + m.maxItems : ''} items · ${fmtSize(u.bytes || 0)}${m.maxBytes ? ' / ' + fmtSize(m.maxBytes) : ''}`;
        $('#smkv-mylibs').innerHTML = m.libraries.length ? m.libraries.map((l) => `<div class="smkv-dl" data-id="${esc(l.id)}">
            <div class="smkv-dlf2"><span><b>${typeIcon[l.type] || '📁'} ${esc(l.name)}</b> <span class="smkv-dim2">${l.count} items · ${fmtSize(l.size || 0)}</span></span>
              <label class="smkv-check"><input type="checkbox" data-a="share" ${l.shared ? 'checked' : ''}> Shared</label>
              <a href="#/lib/${encodeURIComponent(l.id)}">Open</a><button data-a="scan">Scan</button><button data-a="give" title="Give it to everyone: a library of the server, or into one">🎁 Give…</button><button data-a="del">Delete…</button></div></div>`).join('')
          : '<div class="smkv-dim2">Create a library to download into your own space. Private libraries are only visible to you; shared ones are visible to everyone, labelled with your name.</div>';
        $('#smkv-mylibs').querySelectorAll('[data-a]').forEach((el) => {
          const id = el.closest('.smkv-dl').dataset.id, l = m.libraries.find((x) => x.id === id);
          const call = async (method, path, body) => {
            const r = await fetch(new URL('api/' + path, BASE), { method, credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
            if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
          };
          const act = async () => {
            try {
              if (el.dataset.a === 'share') { await call('PUT', 'my/libraries/' + encodeURIComponent(id), { shared: el.checked }); toast(el.checked ? 'Shared with everyone' : 'Now private'); }
              else if (el.dataset.a === 'scan') { await call('POST', `my/libraries/${encodeURIComponent(id)}/scan`); toast('Scanning…'); }
              else if (el.dataset.a === 'give') { if (!(await giveLibrary(l, d.libraries))) return; }
              else {
                if (!confirm(`Delete the library “${l.name}”?`)) return;
                const files = confirm(`Also delete its ${l.count} files from the server (${fmtSize(l.size || 0)})?\n\nOK = delete files · Cancel = keep them on disk`);
                await call('DELETE', `my/libraries/${encodeURIComponent(id)}${files ? '?files=1' : ''}`); toast('Library deleted');
              }
              await loadLibs(); drawMine();
            } catch (x) { toast(x.message, 5000); if (el.dataset.a === 'share') el.checked = !el.checked; }
          };
          if (el.tagName === 'INPUT') el.onchange = act; else el.onclick = act;
        });
      }
      $('#smkv-mynew').onsubmit = async (e) => {
        e.preventDefault();
        const f = e.target;
        if (!f.name.value.trim()) return toast('Name the library');
        try {
          const r = await fetch(new URL('api/my/libraries', BASE), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name: f.name.value.trim(), type: f.type.value, shared: f.shared.checked }) });
          const j = await r.json().catch(() => ({}));
          if (!r.ok) throw new Error(j.error || r.statusText);
          f.reset(); toast('Library created'); await loadLibs();
          d = await api('downloads');
          $('#smkv-dlf').lib.innerHTML = libOptions(d.libraries);
          $('#smkv-dlf').lib.value = j.id; loadDirs(); drawMine();
        } catch (x) { toast(x.message, 5000); }
      };
      drawMine();
      const state = { queued: 'Queued', downloading: 'Downloading', done: 'Done', failed: 'Failed', canceled: 'Canceled' };
      const tName = { checking: 'Checking', downloading: 'Downloading', seeding: 'Seeding', paused: 'Paused', stopped: 'Stopped', finished: 'Finished (not seeding)', removed: 'Removed from rtorrent' };
      const torBtns = (st) => [
        (st === 'downloading' || st === 'seeding') && '<button data-a="pause">⏸ Pause</button>',
        st === 'paused' && '<button data-a="resume">▶ Resume</button>',
        st === 'seeding' && '<button data-a="stop">⏹ Stop seeding</button>',
        (st === 'downloading' || st === 'paused') && '<button data-a="stop">⏹ Stop</button>',
        st === 'finished' && '<button data-a="start">🌱 Seed</button>',
        st === 'stopped' && '<button data-a="start">▶ Start</button>',
      ].filter(Boolean).join('');
      const limTxt = (r, h) => [r > 0 ? `ratio ${r}` : '', h > 0 ? `${h} h` : ''].filter(Boolean).join(' or ') || 'no limit';
      const seedHrs = (sec) => { const h = (sec || 0) / 3600; return h < 10 ? h.toFixed(1) : Math.floor(h); };
      // the limit that applies now (own, a tracker rule, the server's) and the time actually seeded
      const seedTxt = (j) => j.seedRatio === -1 && j.seedHours === -1 ? 'seeds without limit'
        : j.limit ? (j.limit.from === 'none' ? 'seeds without limit' : `seed limit: ${limTxt(j.limit.ratio, j.limit.hours)} (${j.limit.from === 'own' ? 'own' : j.limit.from === 'default' ? 'server default' : j.limit.from})${j.seeded ? ` · seeded ${seedHrs(j.seeded)} h` : ''}`)
        : (j.seedRatio || j.seedHours) ? `seed limit: ${limTxt(Math.max(j.seedRatio || 0, 0), Math.max(j.seedHours || 0, 0))}` : 'seed limit: server default';
      function torMore(j) {
        detailModal(`<h2>Torrent</h2><div class="smkv-dim2">${esc(j.name || j.source)}</div>
          <div style="margin:12px 0"><button class="smkv-btn2" id="smkv-rc">🔁 Recheck files</button></div>
          <h3 style="margin:14px 0 6px">Seeding limit</h3>
          <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center">
            <select id="smkv-sm" class="smkv-inp" style="width:170px;flex:none"><option value="def">Server default</option><option value="none">No limit</option><option value="own">Custom</option></select>
            <span id="smkv-so">ratio <input id="smkv-sr" class="smkv-inp" type="number" min="0" step="0.1" style="width:80px"> or <input id="smkv-sh" class="smkv-inp" type="number" min="0" style="width:80px"> h</span>
            <button class="smkv-btn2" id="smkv-sv">Save</button></div>
          <h3 style="margin:14px 0 6px">Trackers & files</h3><div id="smkv-det" class="smkv-dim2" style="max-height:240px;overflow:auto">Loading…</div>`,
          async (root, close) => {
            const q = (x) => root.querySelector(x), mode = q('#smkv-sm');
            mode.value = j.seedRatio === -1 && j.seedHours === -1 ? 'none' : (j.seedRatio || j.seedHours ? 'own' : 'def');
            q('#smkv-sr').value = j.seedRatio > 0 ? j.seedRatio : ''; q('#smkv-sh').value = j.seedHours > 0 ? j.seedHours : '';
            const sync = () => { q('#smkv-so').style.display = mode.value === 'own' ? '' : 'none'; };
            mode.onchange = sync; sync();
            q('#smkv-rc').onclick = async () => { close(); try { await apiPost(`downloads/${encodeURIComponent(j.id)}/torrent`, { action: 'recheck' }); refresh(); } catch (x) { toast(x.message, 5000); } };
            q('#smkv-sv').onclick = async () => {
              let ratio = 0, hours = 0;
              if (mode.value === 'none') { ratio = -1; hours = -1; }
              if (mode.value === 'own') { ratio = +q('#smkv-sr').value || -1; hours = +q('#smkv-sh').value || -1; }
              try { await apiPost(`downloads/${encodeURIComponent(j.id)}/seed`, { ratio, hours }); close(); toast('Seeding limit saved'); refresh(); } catch (x) { toast(x.message, 5000); }
            };
            try {
              const dd = await api(`downloads/${encodeURIComponent(j.id)}/detail`);
              q('#smkv-det').innerHTML = dd.trackers.map((t) => `<div>📡 ${esc(t.url)} · ${t.seeds} seeds · ${t.leechers} leechers${t.failed ? ` · ${t.failed} failed` : ''}</div>`).join('')
                + dd.files.map((f) => `<div>📄 ${esc(f.path)} · ${fmtSize(f.size)} · ${(f.progress * 100).toFixed(0)}%</div>`).join('');
            } catch (x) { q('#smkv-det').textContent = x.message; }
          });
      }
      function removeDlg(j) {
        const running = j.state === 'queued' || j.state === 'downloading';
        return new Promise((res) => detailModal(`<h2>${running ? 'Cancel' : 'Remove'} ${j.kind === 'torrent' ? 'torrent' : 'download'}</h2><div class="smkv-dim2">${esc(j.name || j.source)}</div>
          <label style="display:flex;gap:8px;align-items:center;margin-top:12px"><input type="radio" name="smkv-rm" value="keep" checked> Remove ${j.kind === 'torrent' ? 'the torrent' : 'from the list'} only — keep the files</label>
          <label style="display:flex;gap:8px;align-items:center;margin-top:6px"><input type="radio" name="smkv-rm" value="data"> …and <b style="color:#ff7a7a">delete ${running ? 'what was downloaded so far' : 'the files'}</b></label>
          <div style="margin-top:14px;display:flex;gap:8px;justify-content:flex-end"><button class="smkv-btn2" id="smkv-rmno">Cancel</button><button class="smkv-btn2" id="smkv-rmok" style="background:#a33">Remove</button></div>`,
          (root, close) => {
            root.querySelector('#smkv-rmno').onclick = () => { close(); res(null); };
            root.querySelector('#smkv-rmok').onclick = () => { const v = root.querySelector('input[name=smkv-rm]:checked').value; close(); res(v === 'data'); };
          }));
      }
      function ytLine(j) {
        const n = j.items > 1 ? ` · ${j.state === 'done' ? j.itemsDone || 0 : Math.max(j.itemIndex || 0, j.itemsDone || 0)} / ${j.items}` : '';
        const cur = j.state === 'downloading' && j.current && j.current !== j.name ? ` · ${esc(j.current)}` : '';
        return `${j.playlist ? ' · ▶ playlist' : ''}${n}${cur}`;
      }
      const dlOpen = new Set(lsGet('dlOpen', []));
      const mineJ = (j) => BR.me.admin || j.user === BR.me.user;
      const isTor = (j) => j.kind === 'torrent' && j.hash && j.tstate && j.tstate !== 'removed';
      const BULK = { pause: ['downloading', 'seeding'], resume: ['paused'], stop: ['seeding'], start: ['stopped', 'finished'] };
      let groups = new Map();
      function groupHtml(key, g, one) {
        const js = g.jobs, size = js.reduce((a, j) => a + (j.size || 0), 0), got = js.reduce((a, j) => a + Math.min(j.done || 0, j.size || 0), 0);
        const rate = js.reduce((a, j) => a + (j.rate || 0), 0), up = js.reduce((a, j) => a + (j.up || 0), 0);
        const counts = {};
        js.forEach((j) => { const st = j.kind === 'torrent' && j.tstate ? tName[j.tstate] || j.tstate : state[j.state] || j.state; counts[st] = (counts[st] || 0) + 1; });
        const tors = js.filter((j) => mineJ(j) && isTor(j)), has = (a) => tors.some((j) => BULK[a].includes(j.tstate));
        const lbl = { pause: '⏸ Pause all', resume: '▶ Resume all', stop: '⏹ Stop seeding all', start: '▶ Start all' };
        const bulk = Object.keys(BULK).filter(has).map((a) => `<button data-g="${a}">${lbl[a]}</button>`).join('');
        const failed = js.some((j) => j.state === 'failed');
        const allDone = js.every((j) => j.state === 'done');
        return `<details class="smkv-dlg${failed ? ' failed' : ''}${allDone ? ' alldone' : ''}" data-k="${esc(key)}" ${dlOpen.has(key) ? 'open' : ''}><summary>
          <div class="smkv-dlgh"><b>📺 ${esc(g.title)}</b><span class="smkv-dim2">${js.length} downloads${size ? ` · ${fmtSize(got)} / ${fmtSize(size)}` : ''} · ${Object.entries(counts).map(([k, n]) => `${n} ${esc(k.toLowerCase())}`).join(' · ')}${rate > 0 ? ` · ↓ ${fmtSize(rate)}/s` : ''}${up > 0 ? ` · ↑ ${fmtSize(up)}/s` : ''}</span></div>
          ${bulk ? `<span class="smkv-dlgb">${bulk}</span>` : ''}
          <div class="smkv-pbar big"><i style="width:${(size ? got / size * 100 : 0).toFixed(1)}%"></i></div></summary>${js.map(one).join('')}</details>`;
      }
      function draw() {
        const t = d.torrent || {};
        $('#smkv-dlrt').innerHTML = t.ok ? `Torrents go to rtorrent ${esc(t.version || '')}` : `⚠ Torrents unavailable: ${esc(t.error || '')} — http(s) links still work`;
        const names = Object.fromEntries(d.libraries.map((l) => [l.id, l.name]));
        groups = seriesGroups(d.jobs);
        const one = (j) => {
          const yt = j.kind === 'youtube';
          const itemFrac = j.size > 0 ? Math.min(1, j.done / j.size) : 0;
          const pct = yt ? (j.state === 'done' ? 100 : j.items > 0 ? Math.min(100, ((j.itemIndex || 1) - 1 + itemFrac) / j.items * 100) : itemFrac * 100)
            : j.size > 0 ? Math.min(100, j.done / j.size * 100) : 0;
          const mine = BR.me.admin || j.user === BR.me.user;
          const tor = j.kind === 'torrent' && j.hash && j.tstate && j.tstate !== 'removed';
          const st = j.kind === 'torrent' && j.tstate ? tName[j.tstate] || j.tstate : state[j.state] || j.state;
          return `<div class="smkv-dl ${esc(j.state)}" data-id="${esc(j.id)}">
            <div class="smkv-dlh"><b>${esc(j.name || j.source)}</b><span class="smkv-dim2">${j.kind} → ${esc(names[j.lib] || j.lib)}${j.subdir ? ' / ' + esc(j.subdir) : ''} · ${esc(j.user)}</span></div>
            <div class="smkv-pbar big"><i style="width:${pct.toFixed(1)}%"></i></div>
            <div class="smkv-dlf2"><span class="smkv-dim2">${st}${yt ? ytLine(j) : j.size > 0 ? ` · ${fmtSize(j.done)} / ${fmtSize(j.size)}` : ''}${j.rate > 0 ? ` · ↓ ${fmtSize(j.rate)}/s` : ''}${j.up > 0 ? ` · ↑ ${fmtSize(j.up)}/s` : ''}${j.kind === 'torrent' && j.tstate ? `<br>ratio <b>${(j.ratio || 0).toFixed(2)}</b> · ↑ ${fmtSize(j.uploaded || 0)}${tor ? ` · ${j.peers || 0} peers (${j.seeds || 0} seeds)` : ''} · ${seedTxt(j)}${j.autoStopped ? ` · <span style="color:#f5a623">auto-stopped: ${esc(j.autoStopped)}</span>` : ''}` : ''}${j.error ? ` · <span class="smkv-err">${esc(j.error)}</span>` : ''}${j.dupes && j.dupes.length ? `<br><span style="color:#f5a623" title="${esc(j.dupes.join('\n'))}">⚠ Also in the library: ${esc(j.dupes.slice(0, 2).join(' · '))}${j.dupes.length > 2 ? ` +${j.dupes.length - 2}` : ''}</span>` : ''}</span>
              ${mine ? `${(j.kind === 'http' || yt) && (j.state === 'failed' || j.state === 'canceled') ? '<button data-a="retry">Retry</button>' : ''}${yt && j.playlist && j.state === 'done' ? '<button data-a="retry" title="Download what was added to the playlist since">🔄 Update</button>' : ''}${tor ? torBtns(j.tstate) + '<button data-a="more" title="Recheck, seeding limit, trackers & files">⋯</button>' : ''}<button data-a="rm">${j.state === 'queued' || j.state === 'downloading' ? 'Cancel' : 'Remove'}</button>` : ''}</div></div>`;
        };
        // episodes / seasons of the same series sit together under one fold-out
        // one entry per download or per series group, then paged
        const shown = new Set(), entries = [];
        for (const j of d.jobs) {
          const k = groups.byJob.get(j.id);
          if (!k) entries.push({ j });
          else if (!shown.has(k)) { shown.add(k); entries.push({ k }); }
        }
        const pg = pager('downloads', entries, draw);
        $('#smkv-dllist').innerHTML = entries.length ? pg.items.map((e) => e.j ? one(e.j) : groupHtml(e.k, groups.get(e.k), one)).join('') + pg.bar
          : '<div class="smkv-dim">No downloads yet.</div>';
        pg.bind($('#smkv-dllist'));
        $('#smkv-dllist').querySelectorAll('details.smkv-dlg').forEach((el) => el.ontoggle = () => {
          if (el.open) dlOpen.add(el.dataset.k); else dlOpen.delete(el.dataset.k);
          lsSet('dlOpen', [...dlOpen].slice(-100));
        });
        $('#smkv-dllist').querySelectorAll('button[data-g]').forEach((b) => b.onclick = async (e) => {
          e.preventDefault(); e.stopPropagation();
          const g = groups.get(b.closest('.smkv-dlg').dataset.k), a = b.dataset.g;
          const ts = g.jobs.filter((j) => mineJ(j) && isTor(j) && BULK[a].includes(j.tstate));
          b.disabled = true;
          let bad = 0;
          for (const j of ts) { try { await apiPost(`downloads/${encodeURIComponent(j.id)}/torrent`, { action: a }); } catch (_) { bad++; } }
          toast(bad ? `${ts.length - bad} done, ${bad} failed` : `${ts.length} torrents: ${b.textContent.replace(/^\S+\s/, '').toLowerCase()}`);
          refresh();
        });
        $('#smkv-dllist').querySelectorAll('button[data-a]').forEach((b) => b.onclick = async () => {
          const j = d.jobs.find((x) => x.id === b.closest('.smkv-dl').dataset.id);
          try {
            const a = b.dataset.a;
            if (a === 'retry') {
              await apiPost(`downloads/${encodeURIComponent(j.id)}/retry`, {});
            } else if (a === 'more') {
              return torMore(j);
            } else if (a !== 'rm') {
              await apiPost(`downloads/${encodeURIComponent(j.id)}/torrent`, { action: a });
            } else {
              const files = await removeDlg(j);
              if (files === null) return;
              const r = await fetch(new URL(`api/downloads/${encodeURIComponent(j.id)}${files ? '?files=1' : ''}`, BASE), { method: 'DELETE', credentials: 'same-origin' });
              if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
            }
            refresh();
          } catch (x) { toast(x.message, 5000); }
        });
      }
      let timer = null;
      async function refresh() {
        clearTimeout(timer);
        if (!location.hash.startsWith('#/downloads')) return;
        try { d = await api('downloads'); draw(); } catch (_) {}
        if (d.jobs.some((j) => j.state === 'queued' || j.state === 'downloading' || j.seeding || j.tstate === 'checking' || j.tstate === 'paused')) timer = setTimeout(refresh, 3000);
      }
      draw();
      if (d.jobs.some((j) => j.state === 'queued' || j.state === 'downloading')) timer = setTimeout(refresh, 3000);
    }

    // ------------------------------------------------------------ plain folders
    async function filesView(lib) {
      const d = await libData(lib);
      setToolbar(canEditLib(lib) ? '<button id="smkv-selbtn" title="Pick several files, then group them into a series">☑ Select</button>' : '', draw);
      let sel = null; // Set of picked paths while selecting
      const sb = $('#smkv-selbtn');
      if (sb) sb.onclick = () => { sel = sel ? null : new Set(); sb.classList.toggle('on', !!sel); sb.textContent = sel ? '✕ Done' : '☑ Select'; draw(); };
      function draw() {
        const files = d.items.filter((f) => !f.show && matchQ(f.path, f.name)).sort((a, b) => (a.dir || '').localeCompare(b.dir || '') || a.name.localeCompare(b.name));
        const series = seriesRow(lib, d, '', sel);
        let html = series ? series + (files.length ? '<h3 class="smkv-h">📁 Files</h3>' : '') : '', lastDir = null;
        for (const f of files) {
          if (f.dir !== lastDir) { lastDir = f.dir; html += `<div class="smkv-dir">${esc(f.dir || '/')}</div>`; }
          html += `<div class="smkv-item${sel && sel.has(f.path) ? ' picked' : ''}" data-path="${esc(f.path)}"><div class="smkv-name">${sel ? `<input type="checkbox" class="smkv-pick" ${sel.has(f.path) ? 'checked' : ''}>` : ''}${esc(f.name)}${!sel && !guest() ? `<button class="smkv-epedit smkv-epdone smkv-fdone${f.done ? ' on' : ''}" title="${f.done ? esc(doneWhen(f.done)) + ' — click to mark it not watched' : 'Mark watched'}">${f.done ? '✓' : '○'}</button>` : ''}${canEditLib(lib) && !sel ? '<button class="smkv-epedit smkv-fser" title="Put this file in a series">📺</button>' : ''}${canDelete(lib) ? '<button class="smkv-epedit smkv-fdel" title="Delete this file">🗑</button>' : ''}</div>
            <div class="smkv-sub">${fmtSize(f.size)}${f.pos ? ` · <span class="smkv-resume">⏵ ${fmtTime(f.pos)}</span>` : ''}</div></div>`;
        }
        const nSeries = seriesOfLib(d).size;
        view.innerHTML = countLine(files.length, d.items.filter((f) => !f.show).length, 'file', 'files', nSeries ? `${fmtN(nSeries)} series` : '') + (html || '<div class="smkv-dim">No files</div>') + (sel ? selBar([...sel].filter((k) => !k.startsWith('show:')).length + pickedEps(d, sel).length) : '');
        bindSeries(lib, sel, draw);
        view.querySelectorAll('.smkv-item').forEach((el) => el.onclick = () => {
          if (!sel) return playVideo(el.dataset.path);
          const p = el.dataset.path;
          if (sel.has(p)) sel.delete(p); else sel.add(p);
          draw();
        });
        if (sel) bindSelBar(lib, d, () => [...[...sel].map((p) => d.items.find((f) => f.path === p)).filter(Boolean), ...pickedEps(d, sel)], () => { sel.clear(); draw(); }, () => sb.click());
        view.querySelectorAll('.smkv-fser').forEach((b) => b.onclick = (ev) => {
          ev.stopPropagation();
          const f = d.items.find((x) => x.path === b.closest('.smkv-item').dataset.path);
          editDialog({ lib, title: f.name, keys: [f.path], fields: { showTitle: '', season: 1, episode: '', episodeTitle: '' } });
        });
        view.querySelectorAll('.smkv-fdel').forEach((b) => b.onclick = (ev) => { ev.stopPropagation(); const p = b.closest('.smkv-item').dataset.path; deleteFiles([p], p.split('/').pop()); });
        view.querySelectorAll('.smkv-fdone').forEach((b) => b.onclick = async (ev) => {
          ev.stopPropagation();
          const f = d.items.find((x) => x.path === b.closest('.smkv-item').dataset.path);
          if (await setWatched(lib, [f.path], !f.done)) draw();
        });
      }
      draw();
    }

    // ------------------------------------------------------------ video overlay
    async function playVideo(path, opts = {}) {
      let item = null, lib = path.split('/')[0];
      for (const [id, d] of Object.entries(BR.data)) {
        const it = d.items && d.items.find((x) => x.path === path);
        if (it) { item = it; lib = id; break; }
      }
      const d = BR.data[lib];
      const f = { path, name: item ? itemLabel(item, d) : path.split('/').pop() };
      if (item && (item.introEnd || item.creditsStart)) f.marks = { a: item.introStart || 0, b: item.introEnd || 0, c: item.creditsStart || 0 };
      // what to play next (tv): following episode of the same show
      BR.ctx = null;
      if (item && item.show && d) {
        const eps = d.items.filter((x) => x.show === item.show).sort(epSort);
        const i = eps.findIndex((x) => x.path === path);
        if (i >= 0 && eps[i + 1]) BR.ctx = { next: eps[i + 1], lib };
      }
      if (!A.el.paused) A.el.pause();
      $('#smkv-watch').classList.add('show');
      document.body.classList.add('smkv-watching');
      await openFile(f, opts);
    }

    // ---- keep the screen on while a video plays. A playing <video> usually does that by itself,
    // but the in-browser engine draws on a canvas with Web Audio, so a phone dimmed and locked
    // mid-film. The lock goes when the tab is hidden: take it again on coming back.
    let wakeLock = null, wantWake = false;
    async function wake(on) {
      wantWake = on;
      if (!navigator.wakeLock) return;
      if (on) {
        if (wakeLock || document.visibilityState !== 'visible') return;
        try {
          const l = await navigator.wakeLock.request('screen');
          l.addEventListener('release', () => { if (wakeLock === l) wakeLock = null; });
          if (wantWake && !wakeLock) wakeLock = l; else l.release().catch(() => {});
        } catch { /* low battery, not allowed, not https: the screen may sleep */ }
      } else if (wakeLock) {
        const l = wakeLock; wakeLock = null;
        l.release().catch(() => {});
      }
    }
    document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible' && wantWake) wake(true); });

    function closeVideo() {
      lockSet(false);
      wake(false);
      setTimeout(installNudge, 1200);
      savePos(true);
      stopServerStream();
      if (wp) { wp.pause(); wp.destroy(); wp = null; S.engFile = null; }
      media = video;
      S.file = null; S.info = null; S.cues = []; renderSubs(true);
      $('#smkv-watch').classList.remove('show');
      document.body.classList.remove('smkv-watching');
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      document.title = 'Delos';
      route();
      heartbeat(true); // no longer watching
    }
    $('#smkv-close').onclick = closeVideo;

    // ------------------------------------------------------------ announcements
    const AN = { items: [], shown: new Set() };
    const linkify = (t) => esc(t).replace(/https?:\/\/[^\s<]+[^\s<.,;:!?)\]'"]/g, (u) => `<a href="${u}" target="_blank" rel="noopener noreferrer">${u}</a>`).replace(/\n/g, '<br>');
    const annIcon = { info: 'ℹ️', warning: '⚠️', important: '🔴' };
    async function loadAnnouncements() {
      let d;
      try { d = await api('announcements'); } catch { return; }
      AN.items = d.items || [];
      const unread = AN.items.filter((a) => !a.read);
      const badge = $('#smkv-ann i');
      badge.hidden = !unread.length; badge.textContent = unread.length;
      // important ones pop up (one at a time); the rest go to the banner
      const imp = unread.find((a) => a.level === 'important' && !AN.shown.has(a.id));
      if (imp && !$('#smkv-detail').classList.contains('show')) { AN.shown.add(imp.id); annDialog(imp); }
      drawAnnBar();
    }
    function annMarkRead(a) {
      a.read = true;
      apiPost(`announcements/${encodeURIComponent(a.id)}/read`, {}).catch(() => {});
      const n = AN.items.filter((x) => !x.read).length, badge = $('#smkv-ann i');
      badge.hidden = !n; badge.textContent = n;
      drawAnnBar();
    }
    function drawAnnBar() {
      const bar = $('#smkv-annbar');
      const unread = AN.items.filter((a) => !a.read && a.level !== 'important');
      const a = unread[0];
      bar.hidden = !a;
      if (!a) return;
      bar.className = 'lvl-' + a.level;
      bar.innerHTML = `<span>${annIcon[a.level] || 'ℹ️'}</span><div><b>${esc(a.title)}</b>${a.body ? `<div>${linkify(a.body)}</div>` : ''}</div>
        ${unread.length > 1 ? `<button data-a="all">+${unread.length - 1} more</button>` : ''}<button data-a="ok" title="Mark as read">✕</button>`;
      bar.querySelector('[data-a=ok]').onclick = () => annMarkRead(a);
      const all = bar.querySelector('[data-a=all]'); if (all) all.onclick = annList;
    }
    function annDialog(a) {
      detailModal(`<div class="smkv-ann-d lvl-${esc(a.level)}"><div class="smkv-ann-h">${annIcon[a.level] || 'ℹ️'} ${esc(a.title || 'Announcement')}</div>
        ${a.body ? `<div class="smkv-ann-b">${linkify(a.body)}</div>` : ''}
        <div class="smkv-dim2">From ${esc(a.author)} · ${new Date(a.created * 1000).toLocaleString()}</div>
        <div style="text-align:right;margin-top:16px"><button class="smkv-primary" id="smkv-annok">OK</button></div></div>`,
        (root, close) => {
          root.querySelector('.smkv-dbox').classList.add('smkv-ann-box');
          const done = () => { close(); annMarkRead(a); setTimeout(loadAnnouncements, 200); };
          root.querySelector('#smkv-annok').onclick = done;
          root.querySelector('.smkv-x').onclick = done;
        });
    }
    async function annList() {
      let d; try { d = await api('announcements', { all: 1 }); } catch (e) { toast(e.message); return; }
      const items = d.items || [];
      detailModal(`<h2 style="margin:24px 0 12px">📣 Announcements</h2>
        ${items.length ? items.map((a) => `<div class="smkv-ann-item lvl-${esc(a.level)} ${a.read ? 'read' : ''}"><div class="smkv-ann-h">${annIcon[a.level] || 'ℹ️'} ${esc(a.title || 'Announcement')}${a.pinned ? ' 📌' : ''}${a.read ? '' : ' <i class="smkv-new">new</i>'}</div>
          ${a.body ? `<div class="smkv-ann-b">${linkify(a.body)}</div>` : ''}<div class="smkv-dim2">${esc(a.author)} · ${new Date(a.created * 1000).toLocaleString()}</div></div>`).join('')
          : '<div class="smkv-dim2">Nothing right now.</div>'}
        ${items.some((a) => !a.read) ? '<div style="text-align:right;margin-top:12px"><button id="smkv-annall">Mark all as read</button></div>' : ''}`,
        (root, close) => {
          root.querySelector('.smkv-dbox').classList.add('smkv-ann-box');
          const b = root.querySelector('#smkv-annall');
          if (b) b.onclick = async () => { await apiPost('announcements/read-all', {}).catch(() => {}); close(); loadAnnouncements(); };
        });
    }
    $('#smkv-ann').onclick = annList;

    // ------------------------------------------------------------ people & chat
    const SO = { people: [], convs: [], open: null, msgs: [], es: null, hb: null, lastAct: '', hide: false };
    function myActivity() {
      if (S.file && S.info) {
        const it = Object.values(BR.data).flatMap((d) => d.items || []).find((x) => x.path === S.file.path);
        const m = it && it.movieId && BR.data[it.path.split('/')[0]]?.movies?.[it.movieId];
        const sh = it && it.show && BR.data[it.path.split('/')[0]]?.shows?.[it.show];
        return { kind: 'video', path: S.file.path, title: sh ? sh.title : (m ? m.title : S.file.name),
          sub: it && it.show ? `S${it.season}E${it.episode}${it.episodeTitle ? ' · ' + it.episodeTitle : ''}` : (m && m.year ? String(m.year) : ''),
          image: (sh && sh.poster) || (m && m.poster) || '', pos: Math.round(cur()), dur: Math.round(S.info.duration || 0), playing: !media.paused };
      }
      if (A.cur && !A.el.paused) {
        return { kind: 'music', path: A.cur.path, title: A.cur.title || A.cur.name, sub: [A.cur.artist, A.cur.album].filter(Boolean).join(' — '),
          image: A.cur.cover ? 'cover:' + A.cur.cover : '', pos: Math.round(aTime()), dur: Math.round(A.cur.duration || 0), playing: true };
      }
      try { return tvbActivity(); } catch (_) { return null; } // nothing here: a TV this page drives (Delos Bridge)
    }
    async function heartbeat(force) {
      // the in-browser engine isn't the <video> the remote listens to: tell it here too (admin's Players, remotes)
      if (force && !guest()) try { remoteChanged(); } catch (_) { /* not started yet */ }
      const a = myActivity(), key = a ? a.kind + a.path + a.title + a.playing : '';
      discordSend(a);
      if (!force && key === SO.lastAct && heartbeat.at && Date.now() - heartbeat.at < 30000) return;
      SO.lastAct = key; heartbeat.at = Date.now();
      // open house: no presence (no account of their own) — tell the admin's "Watching now" instead
      // (guestnow.go: memory only, this browser's random id; nothing when there's nothing playing)
      if (guest()) {
        if (!a && !heartbeat.guestSent) return;
        heartbeat.guestSent = !!a;
        try { await apiPost('guest/now', { id: guestId(), activity: a ? Object.assign({}, a, { image: '' }) : null }); } catch (_) {}
        return;
      }
      try { await apiPost('presence', { activity: a, device: lsGet('deviceId', '') || '' }); } catch (_) {}
    }
    function guestId() {
      if (guestId.v) return guestId.v;
      try { guestId.v = sessionStorage.getItem('delos.guestId'); } catch (_) {}
      if (!guestId.v) {
        guestId.v = Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, '0')).join('');
        try { sessionStorage.setItem('delos.guestId', guestId.v); } catch (_) {}
      }
      return guestId.v;
    }
    // ------------------------------------------------------------ Discord status (through Delos Bridge)
    // A web page can't reach the Discord client, so a small program on this computer (Delos Bridge,
    // bridge/ in the repo) passes what we play on to it — the same presence the desktop app shows.
    // It listens on 127.0.0.1; each Delos site is allowed once on the bridge's own page.
    const DB = { url: 'http://127.0.0.1:26481', on: !!lsGet('discordBridge', false), tab: Math.random().toString(36).slice(2, 12),
      st: null, key: '', start: 0, sentNull: false, draw: null, poll: 0 };
    const DB_LOGO = 'https://raw.githubusercontent.com/un4ckn0wl3z/delos/main/app/assets/icon.png';
    const discordCfg = () => (BR.me && BR.me.discord) || {};
    const discordAppId = () => { const id = discordCfg().appId || (BR.me && BR.me.discordAppId) || ''; return id === 'off' ? '' : (id || '1576887610863919255'); };
    const discordPossible = () => !!discordAppId() && !/Android|iPhone|iPad|iPod|Web0S|webOS|Tizen/i.test(navigator.userAgent);
    const discordRepo = () => { const g = discordCfg().getUrl || ''; return /^https:\/\/github\.com\/[\w.-]+\/[\w.-]+\/?$/.test(g) ? g.replace(/\/$/, '') : 'https://github.com/un4ckn0wl3z/delos'; };
    async function bridgeCall(path, body, keepalive) {
      // text/plain: a "simple" request, so no CORS preflight before each update
      const r = await fetch(DB.url + '/v1/' + path, body === undefined ? { cache: 'no-store' }
        : { method: 'POST', body: JSON.stringify(body), headers: { 'Content-Type': 'text/plain' }, cache: 'no-store', keepalive: !!keepalive });
      const st = await r.json();
      if (st.app !== 'delos-bridge') throw new Error('not a bridge');
      return st;
    }
    function bridgeStatus(st) { DB.st = st; if (DB.draw) DB.draw(); }
    const dText = (s, fb) => { s = String(s || '').trim(); if (s.length < 2) s = fb.length >= 2 ? fb : s + '  '; return s.length > 128 ? s.slice(0, 127) + '…' : s; };
    function discordButtons(a) {
      const d = discordCfg(), out = [];
      let web = d.url || BASE; if (!web.endsWith('/')) web += '/';
      const add = (label, url) => { if (out.length < 2 && url && url.length <= 512 && /^https?:\/\//.test(url) && !out.some((b) => b.url === url)) out.push({ label, url }); };
      for (const b of d.buttons || []) {
        if (b === 'open') add(a.path ? (a.kind === 'music' ? 'Listen on Delos' : 'Watch on Delos') : 'Visit Delos', a.path ? web + '#/open/' + encodeURIComponent(a.path) : web);
        else if (b === 'web') add('Visit Delos', web);
        else if (b === 'get') add('Get Delos', discordRepo());
        else if (b === 'join' && d.invite) add('Join our Discord', d.invite);
      }
      return out;
    }
    // the activity, like the desktop app's (app/lib/discord.dart)
    function discordActivity(a) {
      const music = a.kind === 'music', playing = a.playing !== false;
      const key = [a.kind, a.path, a.title, a.sub, playing].join('|');
      const start = playing ? Date.now() - (a.pos || 0) * 1000 : 0;
      if (key !== DB.key || Math.abs(start - DB.start) > 10000) { DB.key = key; DB.start = start; } // keep it steady, except after a seek
      const title = dText(a.title, music ? 'Music' : 'A film');
      const poster = String(a.image || '').startsWith('https://') ? a.image : ''; // covers on the server need a login
      const state = [a.sub, playing ? '' : 'Paused'].filter(Boolean).join(' · ');
      const o = { type: music ? 2 : 3, status_display_type: 2, details: title };
      if (state) o.state = dText(state, '');
      if (playing && DB.start > 0) o.timestamps = a.dur > 0 ? { start: DB.start, end: DB.start + a.dur * 1000 } : { start: DB.start };
      o.assets = poster ? { large_image: poster, large_text: dText(title, 'Delos'), small_image: DB_LOGO, small_text: 'Delos' } : { large_image: DB_LOGO, large_text: 'Delos' };
      const b = discordButtons(a); if (b.length) o.buttons = b;
      return o;
    }
    // called on every heartbeat (every 15 s, and on play / pause): the bridge forgets a tab after 90 s of silence
    async function discordSend(a, keepalive) {
      if (!DB.on || !discordPossible() || (DB.st && DB.st.paired === false)) return;
      if (!a && DB.sentNull && !keepalive) return;
      DB.sentNull = !a;
      try { bridgeStatus(await bridgeCall('activity', { clientId: discordAppId(), tab: DB.tab, activity: a ? discordActivity(a) : null }, keepalive)); }
      catch (_) { bridgeStatus({ down: true }); DB.sentNull = false; }
      if (!keepalive) discordFollow();
    }
    // what I play on my other devices (the phone, a TV it drives, another computer) shows through
    // the bridge too, when nothing plays here — even with no tab open: the bridge asks the server
    // itself, with a token that can read only that (presence_mine.go)
    async function discordFollow(force) {
      const st = DB.st;
      if (!st || st.down || !st.paired || DB.following || guest()) return;
      const want = DB.on && discordPossible() && lsGet('discordOthers', true);
      const stale = want && Date.now() - (+lsGet('discordFollowAt', 0) || 0) > 30 * 864e5; // the token lasts 90 days
      if (!force && !stale && !!st.following === want) return;
      DB.following = true;
      try {
        let body = { url: '' };
        if (want) {
          const tok = await apiPost('presence/token', {});
          const u = new URL('api/presence/mine', BASE);
          u.search = new URLSearchParams({ discord: '1', pt: tok.token, web: BASE }).toString();
          body = { url: u.href, clientId: discordAppId() };
        }
        bridgeStatus(await bridgeCall('follow', body));
        if (want) lsSet('discordFollowAt', Date.now());
      } catch (_) { /* an older bridge: only this browser shows */ }
      DB.following = false;
    }
    addEventListener('pagehide', () => { if (DB.on && DB.st && DB.st.paired) discordSend(null, true); });

    async function discordDialog() {
      toggleChat(false); // the drawer would cover the dialog
      const ua = navigator.userAgent, rel = discordRepo() + '/releases/latest/download/';
      const dl = /Windows/.test(ua) ? [['Windows', 'delos-bridge-windows-amd64.exe']]
        : /Mac OS X/.test(ua) ? [['Mac (Apple silicon)', 'delos-bridge-macos-arm64'], ['Mac (Intel)', 'delos-bridge-macos-amd64']]
          : [['Linux (x64)', 'delos-bridge-linux-amd64'], ['Linux (ARM64)', 'delos-bridge-linux-arm64']];
      const dlHtml = dl.map(([n, f]) => `<a class="smkv-btnlink" style="display:inline-block;margin:2px 4px 2px 0" href="${esc(rel + f)}">⬇ Delos Bridge for ${esc(n)}</a>`).join(' ')
        + ` <a style="color:#7cc4ff;font-size:13px" href="${esc(discordRepo() + '/releases/latest')}" target="_blank" rel="noopener">other systems</a>`;
      const help = /Windows/.test(ua) ? 'Run it once: it installs itself, starts with Windows and stays out of the way (no window).'
        : /Mac OS X/.test(ua) ? 'In Terminal: <code>chmod +x delos-bridge-macos-*; xattr -d com.apple.quarantine delos-bridge-macos-*; ./delos-bridge-macos-* -install</code>'
          : 'In a terminal: <code>chmod +x delos-bridge-linux-*; ./delos-bridge-linux-* -install</code>';
      let lnaDenied = false;
      for (const name of ['loopback-network', 'local-network-access']) {
        try { if ((await navigator.permissions.query({ name })).state === 'denied') lnaDenied = true; } catch (_) { /* not in this browser */ }
      }
      const close = detailModal(`<h2 style="margin:24px 0 8px">🎮 Discord status</h2>
        <p class="smkv-dim2" style="margin:0 0 14px">Show <i>Watching …</i> / <i>Listening to …</i> on your Discord profile while you use Delos in this browser.
          It needs the Discord app running on this computer and <b>Delos Bridge</b>, a small program that passes it on (a web page can't reach Discord by itself).</p>
        <label class="smkv-check" style="font-size:14px;color:#d7dce4"><input type="checkbox" id="smkv-dbon" ${DB.on ? 'checked' : ''}> Show what I play on Discord (this browser)</label>
        <label class="smkv-check" style="font-size:14px;color:#d7dce4;margin-top:6px"><input type="checkbox" id="smkv-dbothers" ${lsGet('discordOthers', true) ? 'checked' : ''}> …and what I play on my other devices (phone, a TV, another computer) when nothing plays here — Delos Bridge keeps showing it with no tab open</label>
        <div id="smkv-dbst" style="margin:14px 0 4px;line-height:1.7"></div>`, (root) => {
        const box = root.querySelector('#smkv-dbst');
        DB.draw = () => {
          if (!box.isConnected) { DB.draw = null; clearInterval(DB.poll); return; }
          const st = DB.st;
          if (!DB.on) { box.innerHTML = '<span class="smkv-dim2">Off.</span>'; return; }
          if (!st) { box.innerHTML = '<span class="smkv-dim2">Looking for Delos Bridge…</span>'; return; }
          if (st.down) {
            box.innerHTML = `<div>Delos Bridge isn't running on this computer.</div><div style="margin:6px 0">${dlHtml}</div><div class="smkv-dim2">${help}</div>
              ${lnaDenied ? '<div style="color:#f0c674;margin-top:6px">Your browser blocks this site from reaching programs on this computer — allow <b>Local network access</b> for it in the site settings (🔒 next to the address).</div>'
                : '<div class="smkv-dim2" style="margin-top:6px">If the browser asks to let this site reach devices on your network, allow it — that\'s how it talks to the bridge.</div>'}`;
            return;
          }
          if (!st.paired) {
            box.innerHTML = `<div>Delos Bridge ${esc(st.version || '')} found — allow this site once:</div>
              <div style="margin:8px 0"><button class="smkv-primary" id="smkv-dbpair">🔗 Connect ${esc(location.host)}</button></div>`;
            box.querySelector('#smkv-dbpair').onclick = () => {
              window.open(DB.url + '/pair?origin=' + encodeURIComponent(location.origin), 'delos-bridge', 'width=560,height=520');
              clearInterval(DB.poll);
              let n = 0;
              DB.poll = setInterval(async () => {
                if (++n > 90 || !DB.draw) { clearInterval(DB.poll); return; }
                try { const s = await bridgeCall('status'); if (s.paired) { clearInterval(DB.poll); DB.st = s; DB.sentNull = false; toast('🎮 Connected to Discord'); discordSend(myActivity()); } }
                catch (_) { /* keep waiting */ }
              }, 1500);
            };
            return;
          }
          const d = { connected: `✅ Connected${st.user ? ` — showing on <b>${esc(st.user)}</b>'s profile` : ''}`, connecting: 'Connecting to Discord…',
            notRunning: '⚠️ Discord isn\'t running on this computer (or isn\'t signed in).', idle: '✅ Ready — it shows up when you play something.' }[st.discord] || esc(st.discord || '');
          box.innerHTML = `<div>${d}</div><div class="smkv-dim2">Delos Bridge ${esc(st.version || '')} · <a style="color:#7cc4ff" href="${DB.url}/" target="_blank" rel="noopener">bridge settings</a></div>`;
        };
        DB.draw();
        root.querySelector('#smkv-dbothers').onchange = (e) => { lsSet('discordOthers', e.target.checked); discordFollow(true); };
        root.querySelector('#smkv-dbon').onchange = async (e) => {
          DB.on = e.target.checked; lsSet('discordBridge', DB.on);
          if (!DB.on) { // take it off the profile now
            if (DB.st && DB.st.paired) {
              bridgeCall('activity', { clientId: discordAppId(), tab: DB.tab, activity: null }).catch(() => {});
              bridgeCall('follow', { url: '' }).catch(() => {});
            }
            DB.st = null; DB.draw(); return;
          }
          DB.st = null; DB.sentNull = false; DB.draw();
          try { bridgeStatus(await bridgeCall('status')); if (DB.st.paired) discordSend(myActivity()); } catch (_) { bridgeStatus({ down: true }); }
        };
        if (DB.on) bridgeCall('status').then(bridgeStatus, () => bridgeStatus({ down: true }));
      });
      return close;
    }
    const actImg = (img) => img.startsWith('cover:') ? coverUrl(img.slice(6)) : tmdbLocal(img);
    function actLine(a) {
      if (!a) return '';
      const t = a.kind === 'music' ? '♪ ' : '▶ ';
      return `${t}${esc(a.title)}${a.sub ? ' · ' + esc(a.sub) : ''}${a.kind === 'video' && a.dur ? ` <span class="smkv-dim2">${fmtTime(a.pos)} / ${fmtTime(a.dur)}</span>` : ''}`;
    }
    // profile pictures (initials when there's none) and the admin badge
    const AV_COLORS = ['#3b6fd6', '#2f9e74', '#b8569a', '#c9752c', '#7b5cd6', '#2e8fa8', '#b54a4a', '#5f8f2e'];
    function avatarHtml(name, size = 30, dot = null) {
      const p = SO.people.find((x) => x.name === name) || (name === BR.me.user ? { avatar: BR.me.avatar } : {});
      let h = 0; for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
      const inner = p.avatar ? `<img src="${esc(new URL(`api/avatar/${encodeURIComponent(name)}?v=${p.avatar}`, BASE).href)}" alt="">`
        : `<span style="background:${AV_COLORS[h % AV_COLORS.length]};font-size:${Math.round(size * 0.42)}px">${esc((name[0] || '?').toUpperCase())}</span>`;
      return `<span class="smkv-pav" style="width:${size}px;height:${size}px">${inner}${dot === null ? '' : `<i class="smkv-pdot ${dot ? 'on' : ''}"></i>`}</span>`;
    }
    const adminBadge = (name) => (SO.people.find((x) => x.name === name) || {}).admin ? '<span class="smkv-adm" title="Admin">ADMIN</span>' : '';
    // someone's roles, compact: the first one, +N for the rest (all in the tooltip)
    const roleBadge = (name) => {
      const r = (SO.people.find((x) => x.name === name) || {}).roles || [];
      if (!r.length) return '';
      const g = r[0] === 'Guest' && r.length === 1;
      return `<span class="smkv-role sm ${g ? 'guest' : ''}" title="${esc(g ? 'Guest — no role yet' : 'Roles: ' + r.join(', '))}">${g ? '' : '🏷 '}${esc(r[0])}${r.length > 1 ? ` +${r.length - 1}` : ''}</span>`;
    };
    // my roles (what decides which libraries I see); no role = Guest
    const myRoles = () => (BR.me && BR.me.admin ? '<span class="smkv-role adm" title="Admin: sees everything">Admin</span>' : '')
      + ((BR.me && BR.me.roles) || []).map((r) => `<span class="smkv-role ${r.id === 'guest' ? 'guest' : ''}" title="${r.id === 'guest' ? 'No role yet — ask the admin for one' : 'Your role'}">${r.id === 'guest' ? '' : '🏷 '}${esc(r.name)}</span>`).join('');
    function drawWhoami() {
      const el = $('#smkv-whoami');
      if (!el || !BR.me || !BR.me.user) return;
      el.hidden = false;
      if (guest()) {
        el.innerHTML = `<span class="smkv-pav" style="width:24px;height:24px;display:grid;place-items:center;font-size:16px">🎪</span><b>Guest</b><span class="smkv-roles">· Sign in</span>`;
        el.title = 'Open house: anyone can watch without signing in. Sign in for chat, watchlist, playlists and more.';
        el.onclick = signIn;
        return;
      }
      el.innerHTML = `${avatarHtml(BR.me.user, 24)}<b>${esc(BR.me.user)}</b><span class="smkv-roles">${myRoles()}</span>`;
      el.title = `Signed in as ${BR.me.user}`;
      el.onclick = () => toggleChat(true);
    }
    async function changeAvatar(done) {
      const inp = document.createElement('input');
      inp.type = 'file'; inp.accept = 'image/jpeg,image/png,image/gif';
      inp.onchange = async () => {
        const f = inp.files[0];
        if (!f) return;
        if (f.size > 10 * 1024 * 1024) return toast('Pictures can be up to 10 MB');
        const fd = new FormData(); fd.append('file', f);
        try {
          const r = await fetch(new URL('api/me/avatar', BASE), { method: 'POST', body: fd, credentials: 'same-origin' });
          const j = await r.json().catch(() => ({}));
          if (!r.ok) throw new Error(j.error || r.statusText);
          BR.me.avatar = j.avatar; toast('Profile picture updated');
          const me = SO.people.find((x) => x.name === BR.me.user); if (me) me.avatar = j.avatar;
          drawPeople(); if (!SO.open) drawConvs(); else drawMsgs();
          if (typeof done === 'function') done();
        } catch (x) { toast(x.message, 5000); }
      };
      inp.click();
    }
    async function removeAvatar(done) {
      try {
        const r = await fetch(new URL('api/me/avatar', BASE), { method: 'DELETE', credentials: 'same-origin' });
        if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
        BR.me.avatar = 0; const me = SO.people.find((x) => x.name === BR.me.user); if (me) me.avatar = 0;
        drawPeople(); if (!SO.open) drawConvs();
        if (typeof done === 'function') done();
      } catch (x) { toast(x.message); }
    }
    function drawPeople() {
      const el = $('#smkv-people');
      if (!el) return;
      const others = SO.people.filter((p) => p.name !== BR.me.user);
      const on = others.filter((p) => p.online);
      el.innerHTML = `<div class="smkv-ph">People <span class="smkv-dim2">${on.length} online</span><button id="smkv-chat-open" title="Chats">💬<i id="smkv-unread" hidden></i></button></div>` +
        others.map((p) => `<div class="smkv-person ${p.online ? 'on' : ''}" data-u="${esc(p.name)}" title="${esc(p.name)} · ${p.online ? 'Online' : p.lastSeen ? 'Last seen ' + new Date(p.lastSeen * 1000).toLocaleString() : 'Offline'}">
          ${avatarHtml(p.name, 30, p.online)}<div style="min-width:0;flex:1"><b>${esc(p.name)}</b>${adminBadge(p.name)}${roleBadge(p.name)}${badgeIcons(p.badges, 3)}${p.online && p.activity && p.activity.path ? `<button class="smkv-askj" data-ask="${esc(p.name)}" title="Ask ${esc(p.name)} to ${p.activity.kind === 'music' ? 'listen' : 'watch'} together">🎉</button>` : ''}${p.activity ? `<div class="smkv-act ${p.activity.path ? 'link' : ''}" data-p="${esc(p.activity.path || '')}" data-k="${esc(p.activity.kind)}">${actLine(p.activity)}</div>` : ''}</div></div>`).join('');
      el.querySelectorAll('.smkv-person').forEach((r) => r.onclick = (e) => {
        const ask = e.target.closest('[data-ask]');
        if (ask) { e.stopPropagation(); return askToJoin(ask.dataset.ask); }
        const act = e.target.closest('.smkv-act.link');
        if (act) { e.stopPropagation(); return openRef({ path: act.dataset.p, kind: act.dataset.k }); }
        openDM(r.dataset.u);
      });
      $('#smkv-chat-open').onclick = (e) => { e.stopPropagation(); toggleChat(); };
      drawUnread();
    }
    function drawUnread() {
      const n = SO.convs.reduce((t, c) => t + (c.unread || 0), 0), b = $('#smkv-unread');
      if (b) { b.hidden = !n; b.textContent = n > 99 ? '99+' : n; }
      const m = $('#smkv-mchat i');
      if (m) { m.hidden = !n; m.textContent = n > 99 ? '99+' : n; }
    }
    function startSocial() {
      if (SO.es || !BR.me || !window.EventSource) return;
      const es = SO.es = new EventSource(new URL('api/events', BASE), { withCredentials: true });
      partySocial(es);
      es.addEventListener('remote-cmd', (e) => {
        const c = JSON.parse(e.data);
        if (c.to === RM.id) remoteCmd(c).catch((x) => toast(x.message, 3000));
        else if (tvbOwns(c.to)) tvbHandle(c); // a TV this page drives through Delos Bridge
      });
      es.addEventListener('remote-state', poState);
      es.addEventListener('open', () => remoteHello(true));
      es.addEventListener('people', (e) => { SO.people = JSON.parse(e.data); drawPeople(); });
      es.addEventListener('announcement', () => loadAnnouncements());
      es.addEventListener('lib-changed', (e) => { try { libChanged(JSON.parse(e.data).lib); } catch (_) {} });
      es.addEventListener('request', (e) => {
        const x = JSON.parse(e.data);
        const msg = { available: `✅ “${x.title}” is here now`, approved: `👍 Your request for “${x.title}” was approved`, declined: `✕ Your request for “${x.title}” was declined${x.note ? ' — ' + x.note : ''}`, pending: `⏳ “${x.title}” is waiting again` }[x.status];
        if (msg) toast(msg, 9000, x.status === 'available' && x.lib ? { label: 'Open', fn: () => rqOpen(x) } : null);
        if (location.hash.startsWith('#/requests')) requestsView(); else rqCount();
      });
      es.addEventListener('request-new', (e) => {
        const x = JSON.parse(e.data);
        toast(`🙋 ${x.by} asked for “${x.title}”${x.year ? ` (${x.year})` : ''}`, 8000, { label: 'See', fn: () => (location.hash = '#/requests') });
        if (location.hash.startsWith('#/requests')) requestsView(); else rqCount();
      });
      es.addEventListener('open', () => loadAnnouncements()); // also catches up after a reconnect
      es.addEventListener('conversation', (e) => {
        const c = JSON.parse(e.data);
        const i = SO.convs.findIndex((x) => x.id === c.id);
        if (!c.members) SO.convs = SO.convs.filter((x) => x.id !== c.id); // removed from it
        else if (i >= 0) SO.convs[i] = c; else SO.convs.unshift(c);
        SO.convs.sort((a, b) => (b.last ? b.last.ts : b.created) - (a.last ? a.last.ts : a.created));
        drawUnread();
        if ($('#smkv-chat').classList.contains('show') && !SO.open) drawConvs();
        if (SO.open && SO.open.id === c.id) { SO.open = c; drawChatHead(); }
      });
      es.addEventListener('message', (e) => {
        const { conv, message: m } = JSON.parse(e.data);
        if (SO.open && SO.open.id === conv && $('#smkv-chat').classList.contains('show')) {
          if (!SO.msgs.some((x) => x.seq === m.seq)) { SO.msgs.push(m); drawMsgs(true); }
          apiPost(`chat/${encodeURIComponent(conv)}/read`, { seq: m.seq }).catch(() => {});
        } else if (m.from !== BR.me.user && !m.sys) {
          const c = SO.convs.find((x) => x.id === conv);
          toast(`💬 ${m.from}${c && c.kind === 'group' ? ' in ' + c.title : ''}: ${msgPreview(m)}`, 6000, { label: 'Open', fn: () => openConv(conv) });
        }
      });
      es.addEventListener('reaction', (e) => {
        const r = JSON.parse(e.data);
        if (!SO.open || SO.open.id !== r.conv) return;
        const m = SO.msgs.find((x) => x.seq === r.seq);
        if (m) { m.reactions = r.reactions || null; drawMsgs(false); }
      });
      api('chat').then((r) => { SO.convs = r.conversations; drawUnread(); }).catch(() => {});
      api('people').then((r) => { SO.hide = r.hideActivity; }).catch(() => {});
      heartbeat(true);
      SO.hb = setInterval(() => heartbeat(false), 15000);
      ['play', 'pause'].forEach((ev) => { A.el.addEventListener(ev, () => heartbeat(true)); }); // video: in bindMedia
    }

    // chat drawer
    function toggleChat(show) {
      const c = $('#smkv-chat'), on = show ?? !c.classList.contains('show');
      c.classList.toggle('show', on);
      if (on && !SO.open) drawConvs();
    }
    function drawConvs() {
      SO.open = null;
      const c = $('#smkv-chat');
      c.innerHTML = `<div class="smkv-ch"><b>Chats</b><span class="smkv-sp"></span><button id="smkv-newgroup">＋ Group</button><button class="smkv-x">✕</button></div>
        <div class="smkv-me">${avatarHtml(BR.me.user, 40)}<div style="flex:1;min-width:0"><b>${esc(BR.me.user)}</b>${adminBadge(BR.me.user)}<div class="smkv-roles">${(BR.me.roles || []).map((r) => `<span class="smkv-role ${r.id === 'guest' ? 'guest' : ''}">${r.id === 'guest' ? '' : '🏷 '}${esc(r.name)}</span>`).join('')}</div>
          <div><button class="smkv-link" id="smkv-avset">Change picture</button>${BR.me.avatar ? ' · <button class="smkv-link" id="smkv-avdel">Remove</button>' : ''}</div></div></div>
        <label class="smkv-check smkv-priv" title="Others still see that you are online; your profile shows only your name"><input type="checkbox" id="smkv-hideact" ${SO.hide ? 'checked' : ''}> Hide what I'm watching from others</label>
        <div style="margin:0 0 8px 2px"><a class="smkv-link" href="#/u/${encodeURIComponent(BR.me.user)}">👤 My profile</a>${discordPossible() ? ' · <button class="smkv-link" id="smkv-discord" title="Show what you play on your Discord profile">🎮 Discord status</button>' : ''}</div>
        <div class="smkv-convs">${SO.convs.length ? SO.convs.map((v) => `<div class="smkv-conv" data-id="${esc(v.id)}">
          ${v.kind === 'group' ? '<div class="smkv-av">👥</div>' : avatarHtml(v.title, 36, (SO.people.find((x) => x.name === v.title) || {}).online || false)}
          <div class="smkv-cm"><b>${esc(v.title)}${v.kind === 'group' ? '' : adminBadge(v.title)}</b><span class="smkv-dim2">${v.last ? esc((v.last.sys ? '' : v.last.from + ': ') + msgPreview(v.last)) : 'No messages yet'}</span></div>
          ${v.unread ? `<i class="smkv-badge">${v.unread}</i>` : ''}</div>`).join('') : '<div class="smkv-dim" style="padding:16px">No chats yet — click someone in People to start one.</div>'}</div>`;
      c.querySelector('.smkv-x').onclick = () => toggleChat(false);
      c.querySelector('#smkv-newgroup').onclick = () => groupDialog();
      c.querySelector('#smkv-avset').onclick = changeAvatar;
      const avdel = c.querySelector('#smkv-avdel'); if (avdel) avdel.onclick = removeAvatar;
      const dsb = c.querySelector('#smkv-discord'); if (dsb) dsb.onclick = discordDialog;
      c.querySelector('#smkv-hideact').onchange = async (e) => {
        try { await apiPost('me/privacy', { hideActivity: e.target.checked }); SO.hide = e.target.checked; toast(SO.hide ? "Others won't see what you play" : "Others can see what you play"); }
        catch (x) { toast(x.message); }
      };
      c.querySelectorAll('.smkv-conv').forEach((r) => r.onclick = () => openConv(r.dataset.id));
    }
    async function openDM(user) {
      try { const v = await apiPost('chat/dm', { user }); upsertConv(v); openConv(v.id); } catch (x) { toast(x.message); }
    }
    function upsertConv(v) {
      const i = SO.convs.findIndex((x) => x.id === v.id);
      if (i >= 0) SO.convs[i] = v; else SO.convs.unshift(v);
    }
    async function openConv(id) {
      toggleChat(true);
      const c = $('#smkv-chat');
      let r;
      try { r = await api(`chat/${encodeURIComponent(id)}/messages`); } catch (x) { return toast(x.message); }
      SO.open = r.conversation; SO.msgs = r.messages;
      upsertConv(r.conversation);
      c.innerHTML = `<div class="smkv-ch"><button class="smkv-back">←</button><b id="smkv-ctitle"></b><span class="smkv-sp"></span><button class="smkv-cmore" title="Group settings" hidden>⋯</button><button class="smkv-x">✕</button></div>
        <div class="smkv-msgs"></div>
        <div class="smkv-uploads"></div>
        <form class="smkv-send"><button type="button" class="smkv-cbtn" data-a="emo" title="Emoji">😊</button>
          ${BR.me.chatMaxMB > 0 ? `<label class="smkv-cbtn" title="Attach pictures or files (max ${BR.me.chatMaxMB} MB) — you can also paste or drop them"><input type="file" multiple hidden>📎</label>` : ''}
          <input placeholder="Message…" autocomplete="off" maxlength="4000"><button class="smkv-sendb" title="Send">➤</button></form>`;
      c.querySelector('.smkv-back').onclick = drawConvs;
      c.querySelector('.smkv-x').onclick = () => toggleChat(false);
      c.querySelector('.smkv-cmore').onclick = () => groupDialog(SO.open);
      const inpEl = c.querySelector('.smkv-send input:not([type])');
      c.querySelector('[data-a=emo]').onclick = (e) => emojiPicker(e.currentTarget, (em) => {
        const a = inpEl.selectionStart ?? inpEl.value.length, b = inpEl.selectionEnd ?? a;
        inpEl.value = inpEl.value.slice(0, a) + em + inpEl.value.slice(b);
        inpEl.focus(); inpEl.setSelectionRange(a + em.length, a + em.length);
      }, { keepOpen: true });
      const fileInp = c.querySelector('.smkv-send input[type=file]');
      if (fileInp) fileInp.onchange = () => { uploadFiles(id, [...fileInp.files], inpEl); fileInp.value = ''; };
      inpEl.addEventListener('paste', (e) => {
        const files = [...(e.clipboardData?.files || [])];
        if (files.length && BR.me.chatMaxMB > 0) { e.preventDefault(); uploadFiles(id, files, inpEl); }
      });
      c.ondragover = (e) => { if (SO.open && BR.me.chatMaxMB > 0 && [...e.dataTransfer.types].includes('Files')) { e.preventDefault(); c.classList.add('smkv-drop'); } };
      c.ondragleave = (e) => { if (!c.contains(e.relatedTarget)) c.classList.remove('smkv-drop'); };
      c.ondrop = (e) => {
        c.classList.remove('smkv-drop');
        if (!SO.open || !e.dataTransfer.files.length) return;
        e.preventDefault(); uploadFiles(SO.open.id, [...e.dataTransfer.files], inpEl);
      };
      c.querySelector('.smkv-send').onsubmit = async (e) => {
        e.preventDefault();
        const inp = inpEl, text = inp.value.trim();
        if (!text) return;
        inp.value = '';
        try { const r = await apiPost(`chat/${encodeURIComponent(id)}/messages`, { text }); if (!SO.msgs.some((x) => x.seq === r.message.seq)) { SO.msgs.push(r.message); drawMsgs(true); } }
        catch (x) { toast(x.message); inp.value = text; }
      };
      drawChatHead(); drawMsgs(true);
      inpEl.focus();
      if (SO.open.unread) apiPost(`chat/${encodeURIComponent(id)}/read`, { seq: SO.open.seq }).catch(() => {});
      SO.open.unread = 0; drawUnread();
    }
    function drawChatHead() {
      const t = $('#smkv-ctitle');
      if (!t || !SO.open) return;
      const p = SO.people.find((x) => x.name === SO.open.title);
      t.innerHTML = SO.open.kind === 'group' ? `👥 ${esc(SO.open.title)} <span class="smkv-dim2">${SO.open.members.length}</span>`
        : `${avatarHtml(SO.open.title, 26)} ${esc(SO.open.title)}${adminBadge(SO.open.title)}${roleBadge(SO.open.title)} <span class="smkv-dim2">${p && p.online ? '● online' : ''}</span>`;
      $('#smkv-chat .smkv-cmore').hidden = SO.open.kind !== 'group';
    }
    function drawMsgs(scroll) {
      const box = $('#smkv-chat .smkv-msgs');
      if (!box) return;
      const keep = scroll ? null : box.scrollTop;
      let lastDay = '';
      box.innerHTML = SO.msgs.map((m) => {
        const d = new Date(m.ts * 1000), day = d.toLocaleDateString();
        const sep = day !== lastDay ? `<div class="smkv-day">${esc(day)}</div>` : '';
        lastDay = day;
        if (m.sys) return sep + `<div class="smkv-sys">${esc(m.text)}</div>`;
        const mine = m.from === BR.me.user;
        const ref = m.ref ? `<div class="smkv-ref" data-p="${esc(m.ref.path)}" data-k="${esc(m.ref.kind || 'video')}">
            ${m.ref.image ? `<img src="${esc(actImg(m.ref.image))}" onerror="this.remove()">` : `<span>${m.ref.kind === 'music' ? '♪' : '🎬'}</span>`}
            <div><b>${esc(m.ref.title)}</b>${m.ref.sub ? `<small>${esc(m.ref.sub)}</small>` : ''}<em>${m.ref.kind === 'music' ? '▶ Play' : '▶ Watch'}</em></div></div>` : '';
        const rx = m.reactions ? `<div class="smkv-rxs">${Object.entries(m.reactions).map(([e, us]) =>
          `<button class="smkv-rx${us.includes(BR.me.user) ? ' on' : ''}" data-e="${esc(e)}" title="${esc(us.join(', '))}">${esc(e)}${us.length > 1 ? ` <b>${us.length}</b>` : ''}</button>`).join('')}</div>` : '';
        const body = `${!mine && SO.open.kind === 'group' ? `<small class="smkv-from">${esc(m.from)}${adminBadge(m.from)}</small>` : ''}
          ${ref}${attHtml(m)}${m.text ? `<div class="smkv-bubble">${linkify(m.text).replace(/<br>/g, "\n")}</div>` : ''}${rx}
          <small class="smkv-time">${d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}<button class="smkv-rxadd" title="React">☺︎+</button></small>`;
        return sep + (mine ? `<div class="smkv-msg me" data-seq="${m.seq}">${body}</div>`
          : `<div class="smkv-mrow">${avatarHtml(m.from, 28)}<div class="smkv-msg" data-seq="${m.seq}">${body}</div></div>`);
      }).join('') || '<div class="smkv-dim" style="padding:16px">Say hi 👋</div>';
      box.querySelectorAll('.smkv-ref').forEach((r) => r.onclick = () => openRef({ path: r.dataset.p, kind: r.dataset.k }));
      const seqOf = (el) => +el.closest('.smkv-msg').dataset.seq;
      box.querySelectorAll('.smkv-rx').forEach((b) => b.onclick = () => react(seqOf(b), b.dataset.e));
      box.querySelectorAll('.smkv-rxadd').forEach((b) => b.onclick = (e) => { e.stopPropagation(); quickReact(b, seqOf(b)); });
      box.querySelectorAll('.smkv-msg').forEach((el) => el.onclick = (e) => { // touch: tap a message to show its react button
        if (e.target.closest('button,a,img,.smkv-ref')) return;
        box.querySelectorAll('.smkv-msg.act').forEach((x) => x !== el && x.classList.remove('act'));
        el.classList.toggle('act');
      });
      box.querySelectorAll('.smkv-attimg').forEach((im) => {
        im.onclick = () => viewImage(im.dataset.full, im.dataset.name, im.dataset.dl);
        if (scroll) im.onload = () => { if (box.scrollHeight - box.scrollTop - box.clientHeight < im.height + 80) box.scrollTop = box.scrollHeight; };
      });
      if (scroll) box.scrollTop = box.scrollHeight;
      else if (keep != null) box.scrollTop = keep;
    }
    async function openRef(ref) {
      const lib = ref.path.split('/')[0];
      if (!BR.libs.some((l) => l.id === lib)) return toast("You don't have access to that library");
      if (ref.kind === 'music') {
        try {
          const d = await libData(lib);
          const t = d.items.find((x) => x.path === ref.path);
          if (!t) return toast('That song is gone');
          playQueue([t], 0); location.hash = '#/music/now';
        } catch (x) { toast(x.message); }
        return;
      }
      toggleChat(false);
      await libData(lib).catch(() => {});
      playVideo(ref.path);
    }
    // ---- chat: attachments, reactions, emoji
    function msgPreview(m) {
      if (!m) return '';
      if (m.ref) return '📎 ' + m.ref.title;
      if (m.att) return (m.att.image ? '🖼 Photo' : '📎 ' + m.att.name) + (m.text ? ' · ' + m.text : '');
      return m.text || '';
    }
    const fileUrl = (conv, att, q = '') => new URL(`api/chat/${encodeURIComponent(conv)}/files/${att.id}${q}`, BASE).href;
    function attHtml(m) {
      const a = m.att;
      if (!a) return '';
      if (a.gone) return `<div class="smkv-attf gone">📎 <span>${esc(a.name)}</span><small>expired</small></div>`;
      const conv = SO.open.id;
      if (a.image) {
        const w = Math.min(240, a.w || 240), h = a.w && a.h ? Math.round(w * a.h / a.w) : 0;
        return `<img class="smkv-attimg" loading="lazy" src="${esc(fileUrl(conv, a, a.thumb ? '?thumb=1' : ''))}" ${h ? `width="${w}" height="${Math.min(h, 360)}"` : ''}
          alt="${esc(a.name)}" data-full="${esc(fileUrl(conv, a))}" data-dl="${esc(fileUrl(conv, a, '?dl=1'))}" data-name="${esc(a.name)}">`;
      }
      const ic = /^video\//.test(a.mime) ? '🎞' : /^audio\//.test(a.mime) ? '🎵' : /pdf/.test(a.mime) ? '📄' : /zip|rar|7z|tar|gzip/.test(a.mime) ? '🗜' : '📎';
      return `<a class="smkv-attf" href="${esc(fileUrl(conv, a, '?dl=1'))}" download="${esc(a.name)}" title="Download">${ic} <span>${esc(a.name)}</span><small>${fmtSize(a.size)} ⬇</small></a>`;
    }
    function viewImage(src, name, dl) {
      detailModal(`<div class="smkv-imgview"><img src="${esc(src)}" alt="${esc(name)}"></div>
        <div class="smkv-row" style="margin-top:10px"><span class="smkv-dim2" style="flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(name)}</span><a class="smkv-btnlink" href="${esc(dl)}" download="${esc(name)}">⬇ Download</a></div>`);
    }
    async function react(seq, emoji) {
      if (!SO.open) return;
      try {
        const r = await apiPost(`chat/${encodeURIComponent(SO.open.id)}/messages/${seq}/react`, { emoji });
        const m = SO.msgs.find((x) => x.seq === seq);
        if (m) { m.reactions = r.reactions || null; drawMsgs(false); }
        rememberEmoji(emoji);
      } catch (x) { toast(x.message); }
    }
    function quickReact(anchor, seq) {
      closePops();
      const quick = [...new Set([...lsGet('emojiRecent', []), '👍', '❤️', '😂', '😮', '😢', '🙏'])].slice(0, 6);
      const pop = document.createElement('div');
      pop.className = 'smkv-pop smkv-quick';
      pop.innerHTML = quick.map((e) => `<button data-e="${esc(e)}">${esc(e)}</button>`).join('') + '<button data-more title="More">＋</button>';
      document.body.appendChild(pop);
      placePop(pop, anchor);
      pop.querySelectorAll('[data-e]').forEach((b) => b.onclick = () => { closePops(); react(seq, b.dataset.e); });
      pop.querySelector('[data-more]').onclick = () => { closePops(); emojiPicker(anchor, (e) => react(seq, e)); };
    }
    function closePops() { document.querySelectorAll('.smkv-pop').forEach((p) => p.remove()); }
    document.addEventListener('pointerdown', (e) => { if (!e.target.closest('.smkv-pop,[data-a=emo],.smkv-rxadd')) closePops(); });
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && document.querySelector('.smkv-pop')) { closePops(); e.stopPropagation(); } }, true);
    function placePop(pop, anchor) {
      const r = anchor.getBoundingClientRect(), pw = pop.offsetWidth, ph = pop.offsetHeight;
      let x = Math.min(Math.max(8, anchor.classList.contains('smkv-rxadd') ? r.right - pw : r.left), innerWidth - pw - 8);
      let y = r.top - ph - 6;
      if (y < 8) y = Math.min(r.bottom + 6, innerHeight - ph - 8);
      pop.style.left = x + 'px'; pop.style.top = y + 'px';
    }
    function rememberEmoji(e) { lsSet('emojiRecent', [e, ...lsGet('emojiRecent', []).filter((x) => x !== e)].slice(0, 24)); }
    let emojiData = null;
    async function emojiPicker(anchor, onPick, opts = {}) {
      if (document.querySelector('.smkv-emo')) { closePops(); return; }
      closePops();
      const pop = document.createElement('div');
      pop.className = 'smkv-pop smkv-emo';
      pop.innerHTML = '<div class="smkv-dim2" style="padding:20px">Loading…</div>';
      document.body.appendChild(pop);
      placePop(pop, anchor);
      if (!emojiData) {
        try { emojiData = await (await fetch(new URL('emoji.json?v=' + (window.SMKV_VERSION || ''), BASE))).json(); }
        catch { pop.remove(); return toast("Couldn't load emoji"); }
      }
      if (!pop.isConnected) return;
      const groups = [{ name: 'Recent', icon: '🕘', items: lsGet('emojiRecent', []).map((e) => [e, '']) }, ...emojiData.groups].filter((g) => g.items.length);
      pop.innerHTML = `<input class="smkv-emoq" placeholder="Search emoji" autocomplete="off">
        <div class="smkv-emotabs">${groups.map((g, i) => `<button data-g="${i}" title="${esc(g.name)}">${g.icon}</button>`).join('')}</div>
        <div class="smkv-emogrid"></div>`;
      const grid = pop.querySelector('.smkv-emogrid'), q = pop.querySelector('.smkv-emoq');
      const cell = (e, kw) => `<button data-e="${esc(e)}" title="${esc(kw.split(' ').slice(0, 3).join(' '))}">${esc(e)}</button>`;
      const show = () => {
        const t = q.value.trim().toLowerCase();
        if (t) {
          const hits = [];
          for (const g of emojiData.groups) for (const [e, kw] of g.items) if (kw.includes(t)) hits.push(cell(e, kw));
          grid.innerHTML = hits.slice(0, 240).join('') || '<div class="smkv-dim2" style="padding:12px">No emoji found</div>';
        } else {
          grid.innerHTML = groups.map((g, i) => `<div class="smkv-emoh" data-h="${i}">${esc(g.name)}</div>${g.items.map(([e, kw]) => cell(e, kw)).join('')}`).join('');
        }
      };
      show();
      q.oninput = show;
      pop.querySelectorAll('.smkv-emotabs button').forEach((b) => b.onclick = () => {
        q.value = ''; show();
        const h = grid.querySelector(`[data-h="${b.dataset.g}"]`); if (h) grid.scrollTop = h.offsetTop - grid.offsetTop;
      });
      grid.onclick = (e) => {
        const b = e.target.closest('[data-e]');
        if (!b) return;
        rememberEmoji(b.dataset.e);
        onPick(b.dataset.e);
        if (!opts.keepOpen) closePops();
      };
      placePop(pop, anchor);
      if (matchMedia('(pointer:fine)').matches) q.focus();
    }
    // Uploads: one at a time per file, with a progress row above the composer.
    function uploadFiles(conv, files, captionInput) {
      const max = (BR.me.chatMaxMB || 0) * 1048576;
      for (const f of files) {
        if (max && f.size > max) { toast(`${f.name} is too big (max ${BR.me.chatMaxMB} MB)`, 4000); continue; }
        const caption = captionInput && files.length === 1 ? captionInput.value.trim() : '';
        if (caption) captionInput.value = '';
        const row = document.createElement('div');
        row.className = 'smkv-up';
        row.innerHTML = `<span>${esc(f.name || 'pasted image')}</span><progress max="100" value="0"></progress><button title="Cancel">✕</button>`;
        $('#smkv-chat .smkv-uploads')?.appendChild(row);
        const fd = new FormData();
        if (caption) fd.append('text', caption);
        fd.append('file', f, f.name || 'image.png');
        const x = new XMLHttpRequest();
        x.open('POST', new URL(`api/chat/${encodeURIComponent(conv)}/attachments`, BASE));
        x.withCredentials = true;
        x.upload.onprogress = (e) => { if (e.lengthComputable) row.querySelector('progress').value = e.loaded / e.total * 100; };
        x.onload = () => {
          row.remove();
          let r = {}; try { r = JSON.parse(x.responseText); } catch { /* ignore */ }
          if (x.status !== 200) return toast(`${f.name}: ${r.error || x.statusText}`, 5000);
          if (SO.open && SO.open.id === conv && r.message && !SO.msgs.some((m) => m.seq === r.message.seq)) { SO.msgs.push(r.message); drawMsgs(true); }
        };
        x.onerror = () => { row.remove(); toast(`${f.name}: upload failed`, 4000); };
        row.querySelector('button').onclick = () => { x.abort(); row.remove(); };
        x.send(fd);
      }
    }

    function groupDialog(conv) {
      const others = SO.people.filter((p) => p.name !== BR.me.user);
      detailModal(`<h2>${conv ? 'Group: ' + esc(conv.title) : 'New group'}</h2>
        <label class="smkv-dim2">Name</label><input id="smkv-gname" class="smkv-inp" value="${conv ? esc(conv.name || conv.title) : ''}" maxlength="80">
        <label class="smkv-dim2" style="display:block;margin-top:10px">Members</label>
        <div class="smkv-gmembers">${others.map((p) => `<label class="smkv-check"><input type="checkbox" value="${esc(p.name)}" ${conv && conv.members.includes(p.name) ? 'checked' : ''}> ${esc(p.name)}${p.online ? ' <span class="smkv-dot on"></span>' : ''}</label>`).join('')}</div>
        <div class="smkv-row" style="margin-top:14px">${conv ? '<button id="smkv-gleave" class="smkv-danger">Leave group</button>' : ''}<span class="smkv-sp"></span><button id="smkv-gsave" class="smkv-primary">${conv ? 'Save' : 'Create'}</button></div>`,
        (root, close) => {
          root.querySelector('#smkv-gsave').onclick = async () => {
            const name = root.querySelector('#smkv-gname').value.trim();
            const picked = [...root.querySelectorAll('.smkv-gmembers input:checked')].map((i) => i.value);
            try {
              if (!conv) {
                if (!name) return toast('Name the group');
                const v = await apiPost('chat/groups', { name, members: picked });
                upsertConv(v); close(); openConv(v.id);
              } else {
                const add = picked.filter((u) => !conv.members.includes(u));
                const remove = conv.members.filter((u) => u !== BR.me.user && !picked.includes(u));
                const r = await fetch(new URL(`api/chat/${encodeURIComponent(conv.id)}`, BASE), { method: 'PUT', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({ name, add, remove }) });
                if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
                close(); openConv(conv.id);
              }
            } catch (x) { toast(x.message, 4000); }
          };
          const lv = root.querySelector('#smkv-gleave');
          if (lv) lv.onclick = async () => {
            if (!confirm(`Leave “${conv.title}”?`)) return;
            try { await apiPost(`chat/${encodeURIComponent(conv.id)}/leave`, {}); SO.convs = SO.convs.filter((x) => x.id !== conv.id); close(); drawConvs(); }
            catch (x) { toast(x.message); }
          };
        });
    }
    // "Send to a friend": pick a person or a chat, share the movie/episode/song card
    function shareDialog(ref) {
      const others = SO.people.filter((p) => p.name !== BR.me.user);
      const groups = SO.convs.filter((c) => c.kind === 'group');
      detailModal(`<h2>Send to…</h2><div class="smkv-dim2">${esc(ref.title)}${ref.sub ? ' · ' + esc(ref.sub) : ''}</div>
        <input id="smkv-snote" class="smkv-inp" placeholder="Add a message (optional)" maxlength="500" style="margin-top:10px">
        <div class="smkv-share">${groups.map((g) => `<button data-c="${esc(g.id)}">👥 ${esc(g.title)}</button>`).join('')}
          ${others.map((p) => `<button data-u="${esc(p.name)}"><span class="smkv-dot ${p.online ? 'on' : ''}"></span> ${esc(p.name)}</button>`).join('')}</div>`,
        (root, close) => {
          root.querySelectorAll('.smkv-share button').forEach((b) => b.onclick = async () => {
            try {
              let id = b.dataset.c;
              if (!id) { const v = await apiPost('chat/dm', { user: b.dataset.u }); upsertConv(v); id = v.id; }
              const r = await apiPost(`chat/${encodeURIComponent(id)}/messages`, { text: root.querySelector('#smkv-snote').value.trim(), ref });
              close();
              toast(r.warning ? '⚠ Sent, but ' + r.warning : `Sent to ${b.textContent.trim()}`, r.warning ? 6000 : 2500);
            } catch (x) { toast(x.message, 4000); }
          });
        });
    }

    // ------------------------------------------------------------ audio player
    const A = { el: $('#smkv-aud'), queue: [], idx: -1, cur: null, offset: 0, transcoded: false, repeat: lsGet('repeat', 'off') };
    const aMime = { mp3: 'audio/mpeg', flac: 'audio/flac', m4a: 'audio/mp4', aac: 'audio/aac', ogg: 'audio/ogg', oga: 'audio/ogg', opus: 'audio/ogg; codecs=opus', wav: 'audio/wav' };
    A.el.volume = lsGet('avolume', 1);
    function shuffle(a) { for (let i = a.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [a[i], a[j]] = [a[j], a[i]]; } return a; }

    function playQueue(list, i) {
      A.queue = list.slice(); A.idx = i; A.quiet = false;
      loadTrack(0);
    }
    // Queue songs: "next" plays them right after the current song, otherwise at the end of the queue.
    function enqueue(list, next) {
      list = list.filter(Boolean);
      if (!list.length) return;
      if (!A.cur) { playQueue(list, 0); toast(`Playing ${list.length > 1 ? list.length + ' songs' : list[0].title || list[0].name}`); return; }
      if (next) A.queue.splice(A.idx + 1, 0, ...list); else A.queue.push(...list);
      renderNav();
      if (location.hash.startsWith('#/music/now')) drawNow();
      aSave();
      toast(`${next ? 'Playing next' : 'Added to queue'}: ${list.length > 1 ? list.length + ' songs' : list[0].title || list[0].name}`);
    }
    function loadTrack(start, play = true) {
      const t = A.queue[A.idx];
      if (!t) return;
      A.cur = t; A.want = play;
      const adl = $('#smkv-adl');
      adl.hidden = !canSave(); adl.href = dlUrl(t.path);
      const ext = (t.name.split('.').pop() || '').toLowerCase();
      A.transcoded = !(aMime[ext] && A.el.canPlayType(aMime[ext]));
      A.offset = A.transcoded ? start : 0;
      if (A.transcoded) {
        const u = new URL('api/audio', BASE); u.searchParams.set('path', t.path); u.searchParams.set('fmt', 'mp3');
        if (start) u.searchParams.set('start', start.toFixed(2));
        A.el.src = u.href;
      } else {
        A.el.src = rawUrl(t.path);
        if (start) A.el.currentTime = start;
      }
      if (play) A.el.play().catch(() => { if (A.restoring) toast('Press ▶ to continue where you left off', 4000); });
      else $('#smkv-app-pp').textContent = '▶';
      A.restoring = false;
      $('#smkv-abar').classList.add('show');
      document.body.classList.add('smkv-audio-on');
      const img = coverUrl(t.cover);
      $('#smkv-acover').innerHTML = img ? `<img src="${esc(img)}">` : '♪';
      $('#smkv-atitle').textContent = t.title || t.name;
      $('#smkv-aartist').textContent = [t.artist, t.album].filter(Boolean).join(' · ');
      if ('mediaSession' in navigator) {
        navigator.mediaSession.metadata = new MediaMetadata({ title: t.title || t.name, artist: t.artist || '', album: t.album || '', artwork: img ? [{ src: img, sizes: '512x512' }] : [] });
      }
      document.querySelectorAll('.smkv-tracks tr').forEach((tr) => tr.classList.remove('on'));
      document.title = `♪ ${t.title || t.name} — Delos`;
      drawNow.scrolled = false;
      drawNow(); drawMini(); aSave();
      aRemote(true);
    }
    // Remember the queue, the song and the spot in it, so a page refresh carries on where it was.
    function aSave() {
      if (!A.cur) return lsSet('aState', null);
      const lo = Math.max(0, A.idx - 200);
      lsSet('aState', { u: BR.me?.user || '', q: A.queue.slice(lo, A.idx + 800), i: A.idx - lo, t: Math.floor(aTime()), p: !A.el.paused || A.want, at: Date.now() });
    }
    // Carry on on another device: the server keeps the newest state of every player
    // (web, apps); see musicstate.go. Sent when the song or play / pause changes, every
    // 15 s while playing, and when the page goes away.
    const devId = lsGet('deviceId', '') || (() => { const v = Math.random().toString(36).slice(2) + Date.now().toString(36); lsSet('deviceId', v); return v; })();
    function aRemote(now) {
      if (P.party || A.quiet) return; // a party drives the music then; just restored: nothing new
      clearTimeout(A.rTimer);
      const send = (leaving) => {
        A.rAt = Date.now();
        let body = { queue: [] };
        if (A.cur) {
          // the page going away: a small request (browsers cap those at 64 KB)
          const lo = Math.max(0, A.idx - (leaving ? 10 : 100)), q = A.queue.slice(lo, A.idx + (leaving ? 40 : 400));
          body = { queue: q, index: A.idx - lo, pos: Math.floor(aTime()), playing: !A.el.paused, device: 'Web', deviceId: devId };
        }
        fetch(new URL('api/music/state', BASE), { method: 'POST', credentials: 'same-origin', keepalive: !!leaving,
          headers: Object.assign({ 'Content-Type': 'application/json' }, clientHdr()), body: JSON.stringify(body) }).catch(() => {});
      };
      if (now === 'leaving') return send(true);
      if (now) A.rTimer = setTimeout(() => send(false), 800);
      else if (!A.el.paused && Date.now() - (A.rAt || 0) > 15000) send(false);
    }
    window.addEventListener('pagehide', () => aRemote('leaving'));
    document.addEventListener('visibilitychange', () => { if (document.hidden) aRemote('leaving'); });
    async function aRestore() {
      let s = lsGet('aState', null);
      if (s && ((s.u && BR.me?.user && s.u !== BR.me.user) || Date.now() - (s.at || 0) > 14 * 864e5)) { lsSet('aState', null); s = null; }
      // played somewhere else since: pick that up, paused where it was
      let from = '';
      try {
        const r = (await api('music/state')).state;
        if (r && Array.isArray(r.queue) && r.queue.length && r.deviceId !== devId && (!s || (r.at || 0) > (s.at || 0) + 3000)
            && Date.now() - (r.at || 0) < 30 * 864e5) {
          s = { q: r.queue, i: r.index, t: r.pos, p: false, at: r.at };
          from = r.device || 'another device';
        }
      } catch { /* old server */ }
      if (!s || !Array.isArray(s.q) || !s.q.length || A.cur) return;
      A.queue = s.q; A.idx = Math.min(Math.max(0, s.i | 0), s.q.length - 1);
      A.restoring = !!s.p;
      A.quiet = true; // until it plays
      loadTrack(Math.max(0, (s.t || 0) - 2), !!s.p);
      if (from) toast(`Continue listening from ${from}: ${A.cur.title || A.cur.name} — press ▶`, 6000);
      renderNav();
      if (location.hash.startsWith('#/music/now') && !$('#smkv-np-cover')) route(); // it said "nothing is playing" before we restored
    }
    const aTime = () => A.offset + (A.el.currentTime || 0);
    const aDur = () => A.cur?.duration || (isFinite(A.el.duration) ? A.el.duration : 0);
    function aNext(manual) {
      if (manual && partyLocked('music')) return;
      if (!manual && P.party && P.party.kind === 'music' && !partyHost()) return; // the host says what's next
      if (A.repeat === 'one' && !manual) return loadTrack(0);
      if (A.idx + 1 < A.queue.length) { A.idx++; loadTrack(0); }
      else if (A.repeat === 'all' && A.queue.length) { A.idx = 0; loadTrack(0); }
      else { A.want = false; aSave(); }
    }
    function aPrev() {
      if (partyLocked('music')) return;
      if (aTime() > 4 || A.idx === 0) return aSeek(0);
      A.idx--; loadTrack(0);
    }
    function aSeek(t) {
      if (!A.cur || partyLocked('music')) return;
      t = Math.max(0, Math.min(t, aDur() - 0.5));
      if (A.transcoded) loadTrack(t); else A.el.currentTime = t;
    }
    function aToggle() { if (!A.cur || partyLocked('music')) return; A.el.paused ? A.el.play().catch(() => {}) : A.el.pause(); }
    A.el.addEventListener('ended', () => aNext(false));
    A.el.addEventListener('play', () => { A.want = true; A.quiet = false; $('#smkv-app-pp').textContent = '❚❚'; drawMini(); drawNow(); aSave(); aRemote(true); });
    A.el.addEventListener('pause', () => { if (!A.el.ended) A.want = false; $('#smkv-app-pp').textContent = '▶'; drawMini(); drawNow(); aSave(); if (!A.el.ended) aRemote(true); });
    window.addEventListener('pagehide', aSave);
    document.addEventListener('visibilitychange', () => { if (document.hidden) aSave(); });
    A.el.addEventListener('timeupdate', () => lyrTick());
    A.el.addEventListener('timeupdate', () => {
      const t = aTime(), dd = aDur();
      if (Date.now() - (A.savedAt || 0) > 5000) { A.savedAt = Date.now(); aSave(); aRemote(false); }
      const s = $('#smkv-aseek');
      if (!A.dragging) { s.max = String(dd || 0); s.value = String(t); s.style.setProperty('--p', (dd ? t / dd * 100 : 0) + '%'); }
      $('#smkv-atime').textContent = `${fmtTime(t)} / ${fmtTime(dd)}`;
      const ns = $('#smkv-np-seek');
      if (ns && !A.dragging) { ns.max = String(dd || 0); ns.value = String(t); ns.style.setProperty('--p', (dd ? t / dd * 100 : 0) + '%'); $('#smkv-np-t').textContent = fmtTime(t); $('#smkv-np-d').textContent = fmtTime(dd); }
    });
    A.el.addEventListener('error', () => {
      if (!A.cur || !A.el.getAttribute('src')) return;
      if (!A.transcoded) { // browser could not decode it after all: let the server convert it
        A.transcoded = true; A.offset = 0;
        const u = new URL('api/audio', BASE); u.searchParams.set('path', A.cur.path); u.searchParams.set('fmt', 'mp3');
        A.el.src = u.href; if (A.want) A.el.play().catch(() => {});
      } else { toast('Cannot play ' + (A.cur.title || A.cur.name), 4000); aNext(true); }
    });
    $('#smkv-app-pp').onclick = aToggle;
    $('#smkv-anext').onclick = () => aNext(true);
    $('#smkv-aprev').onclick = aPrev;
    // ------------------------------------------------------------ music player looks (per browser)
    // A spectrum behind the player bar (and on Now playing) that moves with the music, and a seek
    // bar on fire, dripping blood, crackling with lightning… Each listener picks in 🎨; it's all
    // drawn here (Web Audio's analyser reads the song as it plays — nothing on the server), at
    // ~30 frames a second and only while the bar shows, the tab is open and a song plays.
    const MP_PALS = {
      rainbow: null, // hues that move
      fire: ['#7a0000', '#ff3300', '#ff9a00', '#fff3a0'],
      blood: ['#2a0000', '#7a0000', '#c40000', '#ff3b3b'],
      ice: ['#071d4a', '#1f6fd1', '#4ab8ff', '#eafcff'],
      toxic: ['#062b06', '#1b8f1b', '#39ff14', '#efff8a'],
      neon: ['#5b00ff', '#ff00d4', '#00e5ff'],
      mono: ['#2a2a2a', '#777777', '#e8e8e8'],
      custom: null, // the listener's two colours
    };
    const MP_PRESETS = {
      classic: { label: 'Classic', viz: 'off', pal: 'rainbow', seek: 'classic' },
      thrash: { label: '🔥 Thrash', viz: 'bars', pal: 'fire', seek: 'fire' },
      groove: { label: '🩸 Groove', viz: 'bars', pal: 'blood', seek: 'blood' },
      black: { label: '🖤 Black metal', viz: 'mirror', pal: 'mono', seek: 'lightning' },
      death: { label: '☣️ Death', viz: 'wave', pal: 'toxic', seek: 'neon' },
      doom: { label: '🧊 Doom', viz: 'mirror', pal: 'ice', seek: 'lightning' },
      synth: { label: '🌆 Synthwave', viz: 'mirror', pal: 'neon', seek: 'neon' },
      party: { label: '🌈 Party', viz: 'bars', pal: 'rainbow', seek: 'rainbow' },
    };
    const MP_DEF = { viz: 'off', pal: 'rainbow', c1: '#ff2a2a', c2: '#ffd000', seek: 'classic', bgFit: 'cover', bgMove: 'still', bgDim: 35 };
    const MP = { cfg: Object.assign({}, MP_DEF, lsGet('mpLook', {})), bg: 0, bgOn: false, bgMax: 8, saveT: 0,
      ctx: null, an: null, freq: null, wave: null, raf: 0, last: 0, bass: 0, lvl: 0, t: 0, fx: [], drips: [], noAudio: false };
    const mpHex = (h) => { const n = parseInt(String(h).replace('#', ''), 16) || 0; return [(n >> 16) & 255, (n >> 8) & 255, n & 255]; };
    // mpCol: the palette at f (0…1), as rgba
    function mpCol(f, a = 1) {
      const c = MP.cfg;
      if (c.pal === 'rainbow') return `hsla(${Math.round((f * 300 + MP.t * 40) % 360)},95%,60%,${a})`;
      const stops = c.pal === 'custom' ? [c.c1, c.c2] : (MP_PALS[c.pal] || MP_PALS.fire);
      f = Math.max(0, Math.min(1, f)) * (stops.length - 1);
      const i = Math.min(stops.length - 2, Math.floor(f)), k = f - i, x = mpHex(stops[i]), y = mpHex(stops[i + 1]);
      return `rgba(${Math.round(x[0] + (y[0] - x[0]) * k)},${Math.round(x[1] + (y[1] - x[1]) * k)},${Math.round(x[2] + (y[2] - x[2]) * k)},${a})`;
    }
    // the analyser: only for a song from this same site (from another, the browser would mute it)
    function mpAudio() {
      if (MP.an || MP.noAudio) return MP.an;
      try {
        if (new URL(BASE).origin !== location.origin || !window.AudioContext) { MP.noAudio = true; return null; }
        MP.ctx = new AudioContext();
        const src = MP.ctx.createMediaElementSource(A.el);
        MP.an = MP.ctx.createAnalyser();
        MP.an.fftSize = 1024; MP.an.smoothingTimeConstant = 0.78;
        src.connect(MP.an); MP.an.connect(MP.ctx.destination);
        MP.freq = new Uint8Array(MP.an.frequencyBinCount); MP.wave = new Uint8Array(MP.an.fftSize);
        if (!A.el.paused) MP.ctx.resume().catch(() => {});
      } catch { MP.noAudio = true; MP.an = null; }
      return MP.an;
    }
    const mpOn = () => MP.cfg.viz !== 'off' || MP.cfg.seek !== 'classic';
    // the listener's picture / GIF behind the player bar (playerlook.go), with its fit, motion, darkening
    function mpBg() {
      const bar = $('#smkv-abar'); if (!bar) return;
      let el = bar.querySelector('.smkv-abg');
      if (!MP.bg || !MP.bgOn) { el?.remove(); return; }
      if (!el) { el = document.createElement('div'); el.className = 'smkv-abg'; bar.prepend(el); }
      const c = MP.cfg, src = new URL('api/me/look/bg?v=' + MP.bg, BASE).href;
      el.style.backgroundImage = `url("${src}")`;
      el.dataset.fit = c.bgFit; el.dataset.move = c.bgMove;
      el.style.setProperty('--dim', String(Math.max(0, Math.min(85, +c.bgDim || 0)) / 100));
    }
    // kept with the account: every browser gets the same look (a second after the last change)
    function mpSave() {
      lsSet('mpLook', MP.cfg);
      if (!BR.me || guest()) return;
      clearTimeout(MP.saveT);
      MP.saveT = setTimeout(() => apiPost('me/look', MP.cfg).catch(() => {}), 1000);
    }
    // from /api/me: the account's look wins; none yet → this browser's goes up
    function mpFromServer(l) {
      if (!l) return;
      MP.bgOn = !!l.bgOn; MP.bgMax = l.bgMaxMB || 8; MP.bg = l.bg || 0;
      if (l.style && typeof l.style === 'object') { MP.cfg = Object.assign({}, MP_DEF, l.style); lsSet('mpLook', MP.cfg); }
      else if (JSON.stringify(MP.cfg) !== JSON.stringify(MP_DEF)) mpSave();
      mpApply();
    }
    function mpApply() {
      mpBg();
      const on = mpOn();
      document.body.classList.toggle('smkv-mpfx', MP.cfg.seek !== 'classic');
      document.querySelectorAll('.smkv-viz').forEach((c) => (c.style.display = MP.cfg.viz === 'off' ? 'none' : 'block'));
      if (on && !A.el.paused) mpAudio();
      mpWake();
    }
    // the canvases: behind the bar, on Now playing, and over each seek bar
    function mpCanvases() {
      const bar = $('#smkv-abar');
      if (bar && !bar.querySelector('.smkv-viz')) { const c = document.createElement('canvas'); c.className = 'smkv-viz'; bar.prepend(c); }
      for (const id of ['#smkv-aseek', '#smkv-np-seek']) {
        const s = $(id);
        if (s && !s.parentElement.classList.contains('smkv-seekfx')) {
          const w = document.createElement('span'); w.className = 'smkv-seekfx';
          s.before(w); w.appendChild(s);
          const c = document.createElement('canvas'); w.appendChild(c);
        }
      }
      const np = $('#smkv-np-seek');
      if (np && !$('#smkv-np-viz')) { const c = document.createElement('canvas'); c.id = 'smkv-np-viz'; c.className = 'smkv-viz'; np.parentElement.before(c); }
      document.querySelectorAll('.smkv-viz').forEach((c) => (c.style.display = MP.cfg.viz === 'off' ? 'none' : 'block'));
    }
    const mpCanRun = () => mpOn() && !document.hidden && $('#smkv-abar')?.classList.contains('show');
    function mpWake() {
      mpCanvases();
      if (MP.raf || !mpCanRun()) return;
      MP.last = 0;
      MP.raf = requestAnimationFrame(mpFrame);
    }
    function mpFit(c) {
      const r = c.getBoundingClientRect(), d = Math.min(devicePixelRatio || 1, 2);
      const w = Math.round(r.width * d), h = Math.round(r.height * d);
      if (!w || !h) return null;
      if (c.width !== w || c.height !== h) { c.width = w; c.height = h; }
      const cx = c.getContext('2d');
      cx.setTransform(d, 0, 0, d, 0, 0);
      return [cx, r.width, r.height];
    }
    function mpFrame(now) {
      MP.raf = 0;
      if (!mpCanRun()) return;
      MP.raf = requestAnimationFrame(mpFrame);
      if (MP.last && now - MP.last < 32) return;
      const dt = MP.last ? Math.min(0.1, (now - MP.last) / 1000) : 0.016;
      MP.last = now; MP.t += dt;
      const playing = !A.el.paused;
      // the music: levels, and the bass for what reacts to it
      const an = playing ? mpAudio() : null;
      if (an) {
        if (MP.ctx.state === 'suspended') MP.ctx.resume().catch(() => {});
        an.getByteFrequencyData(MP.freq); an.getByteTimeDomainData(MP.wave);
        let b = 0; for (let i = 1; i < 9; i++) b += MP.freq[i];
        let l = 0; for (let i = 0; i < 200; i++) l += MP.freq[i];
        MP.bass = MP.bass * 0.5 + (b / 8 / 255) * 0.5; MP.lvl = l / 200 / 255;
      } else {
        if (MP.freq) MP.freq.forEach((v, i) => (MP.freq[i] = v * 0.85)); // falls to silence
        MP.bass *= 0.85; MP.lvl *= 0.85;
      }
      if (MP.cfg.viz !== 'off') document.querySelectorAll('.smkv-viz').forEach((c) => { if (c.offsetParent) mpViz(c); });
      if (MP.cfg.seek !== 'classic') document.querySelectorAll('.smkv-seekfx canvas').forEach((c) => { if (c.offsetParent) mpSeek(c, dt); });
      // paused: settle, then stop (nothing moves)
      if (!playing && MP.bass < 0.01 && !MP.fx.length && MP.drips.every((d) => !d.fall)) { cancelAnimationFrame(MP.raf); MP.raf = 0; }
    }
    function mpViz(c) {
      const f = mpFit(c); if (!f) return;
      const [cx, W, H] = f, big = c.id === 'smkv-np-viz', mode = MP.cfg.viz;
      cx.clearRect(0, 0, W, H);
      if (!MP.freq) return;
      cx.globalAlpha = big ? 0.95 : 0.85;
      if (mode === 'wave') {
        cx.lineWidth = big ? 3 : 2; cx.shadowBlur = big ? 12 : 6; cx.shadowColor = mpCol(0.7);
        const g = cx.createLinearGradient(0, 0, W, 0); for (let i = 0; i <= 4; i++) g.addColorStop(i / 4, mpCol(i / 4));
        cx.strokeStyle = g; cx.beginPath();
        const n = MP.wave ? MP.wave.length : 0, amp = A.el.paused ? 0 : 1;
        for (let i = 0; i < n; i += 4) { const x = (i / n) * W, y = H / 2 + ((MP.wave[i] - 128) / 128) * (H / 2) * 0.9 * amp; i ? cx.lineTo(x, y) : cx.moveTo(x, y); }
        cx.stroke(); cx.shadowBlur = 0; cx.globalAlpha = 1; return;
      }
      const bars = big ? 64 : Math.max(24, Math.min(96, Math.round(W / 14))), gap = 2, bw = W / bars - gap;
      for (let i = 0; i < bars; i++) {
        // log-spaced: the low end gets its share
        const lo = Math.floor(Math.pow(i / bars, 2) * 300) + 1, hi = Math.max(lo + 1, Math.floor(Math.pow((i + 1) / bars, 2) * 300) + 1);
        let v = 0; for (let k = lo; k < hi; k++) v = Math.max(v, MP.freq[k] || 0);
        v = Math.pow(v / 255, 1.4);
        const x = i * (bw + gap) + gap / 2, col = mpCol(i / bars);
        if (mode === 'mirror' && big) {
          const h = v * H * 0.48;
          cx.fillStyle = col; cx.fillRect(x, H / 2 - h, bw, h * 2 || 1);
        } else if (mode === 'mirror') {
          // on the bar's top edge: the low end in the middle, mirrored out to both sides
          const h = Math.max(1, v * H * 0.95), half = W / 2, w2 = half / bars - gap, o = i * (w2 + gap);
          cx.fillStyle = col; cx.fillRect(half + o, H - h, w2, h); cx.fillRect(half - o - w2, H - h, w2, h);
        } else {
          const h = Math.max(1, v * H * 0.95);
          const g = cx.createLinearGradient(0, H, 0, H - h); g.addColorStop(0, mpCol(0, 1)); g.addColorStop(1, col);
          cx.fillStyle = MP.cfg.pal === 'rainbow' ? col : g; cx.fillRect(x, H - h, bw, h);
        }
      }
      cx.globalAlpha = 1;
    }
    // a seek bar's look: the track, the part played, and its effect
    function mpSeek(c, dt) {
      const f = mpFit(c); if (!f) return;
      const [cx, W, H] = f, s = c.parentElement.querySelector('input');
      const max = +s.max || 0, p = max ? Math.min(1, (+s.value || 0) / max) : 0, y = H / 2, hx = p * W, mode = MP.cfg.seek, beat = MP.bass;
      cx.clearRect(0, 0, W, H);
      cx.fillStyle = 'rgba(255,255,255,.18)'; cx.beginPath(); cx.roundRect(0, y - 2.5, W, 5, 3); cx.fill();
      if (hx < 1) return;
      const grad = (cols) => { const g = cx.createLinearGradient(0, 0, hx, 0); cols.forEach((col, i) => g.addColorStop(i / (cols.length - 1), col)); return g; };
      if (mode === 'rainbow') {
        const g = cx.createLinearGradient(0, 0, W, 0); for (let i = 0; i <= 6; i++) g.addColorStop(i / 6, `hsl(${(i * 60 + MP.t * 90) % 360},95%,60%)`);
        cx.shadowBlur = 6 + beat * 14; cx.shadowColor = `hsl(${(MP.t * 90) % 360},95%,60%)`;
        cx.fillStyle = g; cx.beginPath(); cx.roundRect(0, y - 3, hx, 6, 3); cx.fill(); cx.shadowBlur = 0;
      } else if (mode === 'neon') {
        cx.shadowBlur = 8 + beat * 24; cx.shadowColor = mpCol(0.8);
        cx.fillStyle = grad([mpCol(0.2), mpCol(0.6), mpCol(1)]); cx.beginPath(); cx.roundRect(0, y - 2.5, hx, 5, 3); cx.fill();
        cx.fillStyle = 'rgba(255,255,255,.8)'; cx.fillRect(0, y - 0.5, hx, 1); cx.shadowBlur = 0;
      } else if (mode === 'fire') {
        cx.fillStyle = grad(['#7a0000', '#ff3300', '#ff9a00', '#fff3a0']); cx.beginPath(); cx.roundRect(0, y - 3, hx, 6, 3); cx.fill();
        // flames from the part played, most at its head; taller with the bass
        const n = Math.round((4 + 10 * beat) * (A.el.paused ? 0 : 1));
        for (let i = 0; i < n; i++) {
          const near = Math.random() < 0.55;
          MP.fx.push({ k: 'f', x: near ? hx - Math.random() * 30 : Math.random() * hx, y: y - 2, vx: (Math.random() - 0.5) * 12, vy: -(30 + Math.random() * 50) * (1 + beat * 1.6), life: 0.3 + Math.random() * 0.45, age: 0, r: 1.1 + Math.random() * 1.8 });
        }
      } else if (mode === 'blood') {
        cx.fillStyle = grad(['#2a0000', '#8f0006', '#c40000']); cx.beginPath(); cx.roundRect(0, y - 3.5, hx, 7, 3.5); cx.fill();
        cx.fillStyle = 'rgba(255,120,120,.35)'; cx.fillRect(0, y - 2.5, hx, 1.2);
        // drips hang from the part played, swell, and fall
        if (MP.drips.length < 6 && !A.el.paused && Math.random() < 0.05 + beat * 0.1) MP.drips.push({ x: Math.random() * hx, len: 0, max: 3 + Math.random() * 7, w: 1.6 + Math.random() * 1.6, fall: false, fy: 0 });
        MP.drips = MP.drips.filter((d) => d.x <= hx + 1);
        for (const d of MP.drips) {
          if (!d.fall) { d.len = Math.min(d.max, d.len + dt * (3 + beat * 8)); if (d.len >= d.max && Math.random() < 0.02) { d.fall = true; d.fy = y + d.len; } }
          else d.fy += dt * 90;
          cx.fillStyle = '#9b0006';
          cx.beginPath(); cx.moveTo(d.x - d.w, y + 2); cx.quadraticCurveTo(d.x - d.w * 0.4, y + d.len * 0.6, d.x, y + 2 + d.len); cx.quadraticCurveTo(d.x + d.w * 0.4, y + d.len * 0.6, d.x + d.w, y + 2); cx.fill();
          cx.beginPath(); cx.arc(d.x, y + 2 + d.len, d.w * 0.8, 0, 6.2832); cx.fill();
          if (d.fall) { cx.beginPath(); cx.ellipse(d.x, d.fy, d.w * 0.7, d.w, 0, 0, 6.2832); cx.fill(); }
        }
        MP.drips = MP.drips.filter((d) => !d.fall || d.fy < H + 6);
      } else if (mode === 'lightning') {
        cx.fillStyle = 'rgba(120,190,255,.35)'; cx.fillRect(0, y - 1.5, hx, 3);
        // a bolt along the part played, new every frame; it jumps further with the bass
        const jit = A.el.paused ? 0.6 : 2 + beat * 7;
        cx.shadowBlur = 10 + beat * 14; cx.shadowColor = '#7cc8ff'; cx.strokeStyle = '#e8f6ff'; cx.lineWidth = 1.6; cx.lineJoin = 'round';
        cx.beginPath(); cx.moveTo(0, y);
        for (let x = 6; x < hx; x += 6) cx.lineTo(x, y + (Math.random() - 0.5) * 2 * jit);
        cx.lineTo(hx, y); cx.stroke();
        if (!A.el.paused && Math.random() < 0.25 + beat * 0.5) { // a branch off the head
          cx.lineWidth = 1; cx.beginPath(); cx.moveTo(hx, y);
          let bx = hx, by = y; for (let i = 0; i < 4; i++) { bx -= 3 + Math.random() * 6; by += (Math.random() < 0.5 ? -1 : 1) * (2 + Math.random() * 5); cx.lineTo(bx, by); }
          cx.stroke();
        }
        cx.shadowBlur = 0;
      } else { // custom: the listener's palette, glowing a little with the bass
        cx.shadowBlur = 4 + beat * 12; cx.shadowColor = mpCol(1);
        cx.fillStyle = grad([mpCol(0), mpCol(1)]); cx.beginPath(); cx.roundRect(0, y - 3, hx, 6, 3); cx.fill(); cx.shadowBlur = 0;
      }
      // sparks / flames
      if (MP.fx.length) {
        cx.globalCompositeOperation = 'lighter';
        for (let i = MP.fx.length - 1; i >= 0; i--) {
          const q = MP.fx[i]; q.age += dt / 2; // two seek bars can share one list: half each
          if (q.age > q.life) { MP.fx.splice(i, 1); continue; }
          q.x += q.vx * dt / 2; q.y += q.vy * dt / 2;
          const k = q.age / q.life;
          const al = (1 - k) * 0.55;
          cx.fillStyle = k < 0.18 ? `rgba(255,215,120,${al})` : k < 0.5 ? `rgba(255,110,15,${al})` : `rgba(190,25,0,${al})`;
          cx.beginPath(); cx.arc(q.x, q.y, q.r * (1 - k * 0.6), 0, 6.2832); cx.fill();
        }
        cx.globalCompositeOperation = 'source-over';
        if (MP.fx.length > 400) MP.fx.splice(0, MP.fx.length - 400);
      }
    }
    // 🎨: the listener's choices
    function mpPanel(btn) {
      const old = $('#smkv-lookpop'); if (old) { old.remove(); return; }
      const c = MP.cfg, chip = (k, v, label) => `<button data-k="${k}" data-v="${v}" class="${c[k] === v ? 'on' : ''}">${label}</button>`;
      const pop = document.createElement('div');
      pop.id = 'smkv-lookpop';
      pop.innerHTML = `<b>Player style</b>
        <div class="row">${Object.entries(MP_PRESETS).map(([k, p]) => `<button data-preset="${k}">${p.label}</button>`).join('')}</div>
        <label>Spectrum</label><div class="row">${chip('viz', 'off', 'Off')}${chip('viz', 'bars', 'Bars')}${chip('viz', 'mirror', 'Mirror')}${chip('viz', 'wave', 'Wave')}</div>
        <label>Colours</label><div class="row">${chip('pal', 'rainbow', '🌈 Rainbow')}${chip('pal', 'fire', '🔥 Fire')}${chip('pal', 'blood', '🩸 Blood')}${chip('pal', 'ice', '🧊 Ice')}${chip('pal', 'toxic', '☣️ Toxic')}${chip('pal', 'neon', '💜 Neon')}${chip('pal', 'mono', '🖤 Mono')}${chip('pal', 'custom', '🎨 Mine:')}
          <input type="color" data-c="c1" value="${esc(c.c1)}"><input type="color" data-c="c2" value="${esc(c.c2)}"></div>
        <label>Seek bar</label><div class="row">${chip('seek', 'classic', 'Classic')}${chip('seek', 'fire', '🔥 Fire')}${chip('seek', 'blood', '🩸 Blood')}${chip('seek', 'lightning', '⚡ Lightning')}${chip('seek', 'neon', '💡 Neon')}${chip('seek', 'rainbow', '🌈 Rainbow')}${chip('seek', 'custom', '🎨 My colours')}</div>
        ${MP.bgOn && !guest() ? `<label>Background</label>
        <div class="row"><button data-bg="file">📁 Picture or GIF…</button><input type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden>
          <input class="bgurl" placeholder="…or a link: https://…/banner.gif"><button data-bg="url">Use</button>${MP.bg ? '<button data-bg="del">✕ Remove</button>' : ''}</div>
        <div class="row">${chip('bgFit', 'cover', 'Fill')}${chip('bgFit', 'contain', 'Fit')}${chip('bgFit', 'repeat', 'Tile')} <span class="sep"></span>${chip('bgMove', 'still', 'Still')}${chip('bgMove', 'pan', '↔ Pan')}${chip('bgMove', 'zoom', '🔍 Zoom')}</div>
        <div class="row">Darken <input type="range" class="bgdim" min="0" max="85" step="5" value="${+c.bgDim || 0}"></div>
        <div class="dim">Up to ${MP.bgMax} MB. GIFs move; Pan / Zoom make a still picture move.</div>` : ''}
        ${MP.noAudio || new URL(BASE).origin !== location.origin ? '<div class="dim">The spectrum and the beat need Delos opened from its own address.</div>' : `<div class="dim">${guest() ? 'Kept in this browser.' : 'Kept with your account — the same in every browser.'} Moves only while a song plays.</div>`}`;
      document.body.appendChild(pop);
      const r = btn.getBoundingClientRect();
      pop.style.right = Math.max(8, innerWidth - r.right) + 'px'; pop.style.bottom = (innerHeight - r.top + 8) + 'px';
      const save = () => { mpSave(); mpApply(); pop.querySelectorAll('[data-k]').forEach((b) => b.classList.toggle('on', MP.cfg[b.dataset.k] === b.dataset.v)); };
      const setBg = async (body, type) => {
        try {
          const r = await fetch(new URL('api/me/look/bg', BASE), { method: body ? 'POST' : 'DELETE', credentials: 'same-origin', headers: type ? { 'Content-Type': type } : {}, body });
          const d = await r.json().catch(() => ({}));
          if (!r.ok) throw new Error(d.error || r.statusText);
          MP.bg = d.bg || 0; mpApply(); pop.remove(); mpPanel(btn);
          toast(MP.bg ? 'Background set' : 'Background removed');
        } catch (x) { toast(x.message, 5000); }
      };
      const file = pop.querySelector('input[type=file]');
      if (file) file.onchange = () => { const f = file.files[0]; if (!f) return; if (f.size > MP.bgMax * 1048576) return toast(`Pictures can be up to ${MP.bgMax} MB`); toast('Uploading…'); setBg(f, f.type || 'application/octet-stream'); };
      const dim = pop.querySelector('.bgdim');
      if (dim) dim.oninput = () => { MP.cfg.bgDim = +dim.value; save(); };
      pop.addEventListener('click', (e) => {
        const b = e.target.closest('button'); if (!b) return;
        if (b.dataset.bg === 'file') return file.click();
        if (b.dataset.bg === 'url') { const u = pop.querySelector('.bgurl').value.trim(); if (!/^https?:\/\//i.test(u)) return toast('Give a link that starts with https://'); toast('Getting the picture…'); return setBg(JSON.stringify({ url: u }), 'application/json'); }
        if (b.dataset.bg === 'del') return setBg(null);
        if (b.dataset.preset) Object.assign(MP.cfg, MP_PRESETS[b.dataset.preset], { label: undefined });
        else if (b.dataset.k) MP.cfg[b.dataset.k] = b.dataset.v;
        delete MP.cfg.label;
        if (!A.el.paused) mpAudio();
        save();
      });
      pop.querySelectorAll('input[type=color]').forEach((i) => (i.oninput = () => { MP.cfg[i.dataset.c] = i.value; MP.cfg.pal = 'custom'; save(); }));
      setTimeout(() => {
        const off = (e) => { if (!pop.contains(e.target) && e.target !== btn) { pop.remove(); removeEventListener('mousedown', off, true); } };
        addEventListener('mousedown', off, true);
      });
    }
    A.el.addEventListener('play', () => { if (mpOn()) { mpAudio(); MP.ctx?.resume().catch(() => {}); } mpWake(); });
    document.addEventListener('visibilitychange', mpWake);
    addEventListener('hashchange', () => setTimeout(mpWake, 300));
    $('#smkv-alook').onclick = (e) => mpPanel(e.currentTarget);
    mpApply();

    $('#smkv-aseek').addEventListener('input', () => { A.dragging = true; });
    $('#smkv-aseek').addEventListener('change', (e) => { A.dragging = false; aSeek(+e.target.value); });
    $('#smkv-avol').value = String(A.el.volume);
    $('#smkv-avol').addEventListener('input', (e) => { A.el.volume = +e.target.value; lsSet('avolume', A.el.volume); });
    const repeatIcon = { off: '🔁', all: '🔁', one: '🔂' };
    function drawRepeat() { const b = $('#smkv-arep'); b.textContent = repeatIcon[A.repeat]; b.classList.toggle('on', A.repeat !== 'off'); b.title = 'Repeat: ' + A.repeat; }
    $('#smkv-arep').onclick = () => { A.repeat = { off: 'all', all: 'one', one: 'off' }[A.repeat]; lsSet('repeat', A.repeat); drawRepeat(); };
    drawRepeat();
    $('#smkv-aclose').onclick = () => { A.el.pause(); A.el.removeAttribute('src'); A.cur = null; A.queue = []; lsSet('aState', null); A.quiet = false; aRemote(true); $('#smkv-abar').classList.remove('show'); document.body.classList.remove('smkv-audio-on'); drawMini(); if (location.hash.startsWith('#/music/now')) route(); };
    // the bar opens the full player; the sidebar pill (videos side) jumps back to music
    $('#smkv-acover').onclick = () => (location.hash = '#/music/now');
    $('.smkv-ainfo').onclick = () => (location.hash = '#/music/now');
    $('#smkv-mini').onclick = (e) => { if (e.target.tagName === 'BUTTON') { e.stopPropagation(); aToggle(); } else location.hash = '#/music/now'; };
    $('#smkv-aqueue').onclick = () => { location.hash = '#/music/now'; };
    $('#smkv-aqueue').ondblclick = () => {
      detailModal(`<h2>Queue</h2>${trackTable(A.queue, true)}`, (root, close) => {
        root.querySelectorAll('.smkv-tracks tr').forEach((tr, i) => { tr.classList.toggle('on', i === A.idx); tr.onclick = () => { A.idx = +tr.dataset.i; loadTrack(0); close(); }; });
      });
    };
    if ('mediaSession' in navigator) {
      navigator.mediaSession.setActionHandler('play', () => A.el.play());
      navigator.mediaSession.setActionHandler('pause', () => A.el.pause());
      navigator.mediaSession.setActionHandler('nexttrack', () => aNext(true));
      navigator.mediaSession.setActionHandler('previoustrack', aPrev);
    }

    // fold the sidebar to a rail of icons (remembered; Ctrl/⌘+B)
    function setFold(on) {
      document.body.classList.toggle('smkv-side-mini', on);
      lsSet('sideMini', on);
      $('#smkv-fold').title = on ? 'Unfold the sidebar (Ctrl+B)' : 'Fold the sidebar (Ctrl+B)';
      renderNav();
    }
    document.body.classList.toggle('smkv-side-mini', !!lsGet('sideMini', false));
    $('#smkv-fold').onclick = () => setFold(!document.body.classList.contains('smkv-side-mini'));
    document.addEventListener('keydown', (e) => {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'b' && !e.target.closest('input,textarea,[contenteditable]')) {
        e.preventDefault(); setFold(!document.body.classList.contains('smkv-side-mini'));
      }
    });
    $('#smkv-settings').onclick = () => openSettings((n) => { S.maxh = n.maxh || S.maxh; selH.value = String(S.maxh); });
    $('#smkv-logout').onclick = async () => {
      if (guest()) return signIn();
      await fetch(new URL('api/logout', BASE), { method: 'POST', credentials: 'same-origin' });
      location.reload();
    };
    $('#smkv-refresh').onclick = async () => { BR.data = {}; await loadLibs(); route(); };

    // ------------------------------------------------------------ track selection
    function canCopy(v) {
      if (!v) return false;
      const pf = v.pixFmt || '';
      const deep = /p1[02]/.test(pf);
      const ok = (t) => (window.MediaSource && MediaSource.isTypeSupported(t)) || !!video.canPlayType(t);
      switch (v.codec) {
        case 'h264': return !deep && (pf === '' || /^yuvj?420p$/.test(pf));
        case 'hevc': return ok(deep ? 'video/mp4; codecs="hvc1.2.4.L153.B0"' : 'video/mp4; codecs="hvc1.1.6.L153.B0"');
        case 'av1': return ok(deep ? 'video/mp4; codecs="av01.0.12M.10"' : 'video/mp4; codecs="av01.0.12M.08"');
        case 'vp9': return ok(deep ? 'video/mp4; codecs="vp09.02.51.10"' : 'video/mp4; codecs="vp09.00.51.08"');
        default: return false;
      }
    }
    // in-browser engine: needs WebCodecs + WebAssembly (Chrome/Edge/Firefox/Safari recent)
    const engineOK = typeof VideoDecoder !== 'undefined' && typeof AudioDecoder !== 'undefined' && typeof WebAssembly !== 'undefined' && typeof AudioContext !== 'undefined';
    const burnSub = () => !!(S.sub && !S.sub.text && !S.sub.pic);
    function effectiveMode() {
      if (burnSub()) return 'transcode'; // picture subs other than PGS (VobSub, DVB…) are burned in by the server
      if (S.vmode === 'browser') return engineOK && !S.browserFail ? 'browser' : (canCopy(S.info && S.info.video) ? 'copy' : 'transcode');
      if (S.vmode !== 'auto') return S.vmode;
      if (engineOK && !S.browserFail && getSettings().engine !== 'server') return 'browser';
      if (S.forceTranscode) return 'transcode';
      return canCopy(S.info && S.info.video) ? 'copy' : 'transcode';
    }

    function trackLabel(t, i, kind) {
      const parts = [`${i + 1}.`, (t.language || 'und').toUpperCase()];
      if (t.title) parts.push(t.title);
      const codec = t.profile && /^DTS-HD|^DTS:X|^DTS-ES|^DTS 96/.test(t.profile) ? t.profile : t.codec; // "DTS-HD MA", not just "dts"
      if (kind === 'a') parts.push(`· ${codec} ${t.layout || (t.channels ? t.channels + 'ch' : '')}`.trim());
      else parts.push(`· ${t.codec}${t.text || picKind(t) ? '' : ' (burn-in)'}`);
      if (t.forced) parts.push('[forced]');
      if (t.default) parts.push('★');
      return parts.join(' ');
    }

    function pickTracks(info, path, server) {
      let saved = lsGet('tracks:' + path, null);
      if (server && (server.audio != null || server.sub != null)) {
        saved = { audio: server.audio ?? null };
        if (server.sub != null) saved.sub = server.sub < 0 ? null : server.sub;
      }
      const s = getSettings();
      // audio
      let audio = 0;
      if (saved && saved.audio != null && saved.audio < info.audio.length) audio = saved.audio;
      else if (info.audio.length) {
        const ranked = info.audio.map((a, i) => ({ i, r: langMatch(a.language, s.audioLang) })).filter((x) => x.r >= 0).sort((a, b) => a.r - b.r);
        if (ranked.length) audio = ranked[0].i;
        else { const d = info.audio.findIndex((a) => a.default); audio = d >= 0 ? d : 0; }
      }
      // subtitles
      let sub = null;
      if (saved && 'sub' in saved) sub = saved.sub != null && saved.sub < info.subs.length ? saved.sub : null;
      else if (info.subs.length) {
        const ranked = info.subs.map((t, i) => ({ i, r: langMatch(t.language, s.subLang), text: t.text, forced: t.forced }))
          .filter((x) => x.r >= 0)
          .sort((a, b) => a.r - b.r || (b.text - a.text) || (a.forced - b.forced));
        if (ranked.length) sub = ranked[0].i;
      }
      // volume boost: this film's, from the server (any device) or this browser
      const local = lsGet('tracks:' + path, null);
      const gain = server && server.gain ? server.gain : local && local.gain ? local.gain : 1;
      return { audio, sub, gain };
    }

    function saveTracks() {
      if (!S.file) return;
      lsSet('tracks:' + S.file.path, { audio: S.audio, sub: S.sub ? S.sub.idx : null, ...(S.gain > 1 ? { gain: S.gain } : {}) });
      pushProgress({ path: S.file.path, audio: S.audio, sub: S.sub ? S.sub.idx : -1, gain: S.gain || 1 });
    }

    // ------------------------------------------------------------ open file
    async function openFile(f, opts = {}) {
      savePos(true);
      { const v = $('#smkv-vdl'); v.hidden = !canSave(); v.href = dlUrl(f.path); }
      S.file = f; S.info = null; S.cues = []; S.sub = null; S.forceTranscode = false; S.errCount = 0; S.subDelay = 0;
      S.browserFail = null;
      S.loadSeq++;
      stopServerStream();
      if (wp) wp.pause();
      S.engFile = null;
      renderSubs(true); updateSubDelay();
      $('#smkv-title').textContent = f.name;
      $('#smkv-meta').textContent = 'Probing…';
      document.title = f.name + ' — Delos';
      spinner(true);
      let info, server = null;
      try {
        [info, server] = await Promise.all([
          api('probe', { path: f.path }),
          api('progress', { path: f.path }).catch(() => null),
        ]);
      } catch (e) {
        spinner(false); $('#smkv-meta').textContent = 'Probe failed: ' + e.message; return;
      }
      if (S.file !== f) return;
      S.info = info;
      const v = info.video;
      const pick = pickTracks(info, f.path, server);
      S.audio = pick.audio;
      boostSet(pick.gain);
      S.sub = pick.sub != null ? { idx: pick.sub, text: info.subs[pick.sub].text, pic: picKind(info.subs[pick.sub]), ass: isAss(info.subs[pick.sub]) } : null;
      syncPgs();

      selAudio.innerHTML = info.audio.length
        ? info.audio.map((a, i) => `<option value="${i}">${esc(trackLabel(a, i, 'a'))}</option>`).join('')
        : '<option value="-1">No audio</option>';
      selAudio.value = String(info.audio.length ? S.audio : -1);
      selSub.innerHTML = '<option value="">Off</option>' +
        info.subs.map((t, i) => `<option value="${i}">${esc(trackLabel(t, i, 's'))}</option>`).join('');
      selSub.value = S.sub ? String(S.sub.idx) : '';
      seek.max = String(info.duration || 0);
      tpLoad(f);
      updateMeta();

      // resume (a party says where instead)
      let start = 0;
      const pos = opts.fromStart ? 0 : ((server && server.pos) || lsGet('pos:' + f.path, 0));
      if (opts.fromStart && ((server && server.pos) || lsGet('pos:' + f.path, 0))) forgetPos();
      if (opts.start != null) start = opts.start;
      else if (pos > 30 && pos < (info.duration || 0) - 120) {
        start = pos;
        toast(`Resumed at ${fmtTime(pos)}`, 6000, { label: 'Start over', fn: () => { forgetPos(); playAt(0, true); } });
      }
      playAt(start, opts.autoplay !== false);
      subEditBtn();
      if (S.sub && S.sub.ass) loadAss();
      else if (S.sub && S.sub.text) loadSubCues();
      if (v) $('#smkv-meta').title = JSON.stringify(v);
    }

    function updateMeta() {
      const i = S.info;
      if (!i) return;
      const v = i.video;
      const mode = effectiveMode();
      $('#smkv-meta').innerHTML = [
        fmtTime(i.duration),
        v ? `${v.width}×${v.height} ${esc(v.codec)}${v.pixFmt ? ' ' + esc(v.pixFmt) : ''}` : 'no video',
        `${i.audio.length} audio · ${i.subs.length} subs`,
        `<span class="smkv-badge ${mode}" title="${mode === 'browser' ? 'Decoded by this browser from the original file — the server only sends bytes' : mode === 'copy' ? 'The server repackages the video and converts the audio' : 'The server re-encodes the video'}">${mode === 'browser' ? 'direct · in browser' : mode === 'copy' ? 'remux · server' : 'transcode ≤' + S.maxh + 'p'}</span>`,
        S.browserFail && S.vmode !== 'copy' && S.vmode !== 'transcode' ? `<span class="smkv-dim2" title="${esc(S.browserFail)}">in-browser: ${esc(S.browserFail)}</span>` : '',
      ].filter(Boolean).join(' · ');
    }

    // ------------------------------------------------------------ playback
    async function playAt(t, autoplay = true) {
      if (!S.file || !S.info) return;
      const seq = ++S.loadSeq;
      const dur = S.info.duration || 0;
      t = Math.max(0, dur ? Math.min(t, dur - 1) : t);
      const mode = effectiveMode();
      spinner(true);
      if (mode === 'browser') return playInBrowser(t, autoplay, seq);
      if (media === wp && wp) { wp.pause(); }
      media = video;
      player.classList.remove('engine');
      let start = t;
      if (mode === 'copy' && t > 0) {
        try { start = (await api('keyframe', { path: S.file.path, t: t.toFixed(3) })).t; } catch { /* use t */ }
      }
      if (seq !== S.loadSeq) return;
      S.offset = start;
      S.pendingTarget = null;
      const u = new URL('api/stream', BASE);
      const q = { path: S.file.path, audio: S.audio, start: start.toFixed(3), v: mode, maxh: S.maxh };
      if (burnSub()) {
        q.burn = S.sub.idx;
        if (S.subSize !== 100) q.subscale = S.subSize;
        if (S.subPos) q.subpos = S.subPos;
      }
      for (const [k, v] of Object.entries(q)) u.searchParams.set(k, v);
      video.src = u.href;
      if (autoplay) video.play().catch(() => {});
      updateMeta();
      updateTime();
    }

    // ---- in-browser engine (original file → Mediabunny demux → WebCodecs / WASM audio)
    async function playInBrowser(t, autoplay, seq) {
      const f = S.file;
      try {
        if (!wp) {
          const m = await import(new URL('player-wasm.mjs?v=' + (window.SMKV_VERSION || ''), BASE).href);
          wp = new m.WasmPlayer(canvas, BASE);
          bindMedia(wp);
          enhEngine();
          wp.volume = video.volume; wp.muted = video.muted; wp.boost = S.gain || 1;
        }
        stopServerStream();
        media = wp;
        player.classList.add('engine');
        const raw = new URL('api/raw', BASE);
        raw.searchParams.set('path', f.path);
        if (S.engFile !== f.path) {
          S.engFile = null;
          await wp.load(raw.href, { audioIndex: S.audio, start: t, duration: S.info.duration || 0 });
          if (wp.audioTracks.length !== S.info.audio.length) console.warn('audio track count differs', wp.audioTracks.length, S.info.audio.length);
          S.engFile = f.path; S.engAudio = S.audio;
        } else if (S.engAudio !== S.audio) {
          await wp.setAudioTrack(S.audio); S.engAudio = S.audio;
          if (Math.abs(wp.currentTime - t) > 0.5) await wp.seek(t);
        } else {
          await wp.seek(t);
        }
        if (seq !== S.loadSeq || S.file !== f) return;
        S.offset = 0; S.pendingTarget = null;
        spinner(false);
        if (autoplay) await wp.play();
        updateMeta(); updateTime();
      } catch (e) {
        if (S.file !== f || seq !== S.loadSeq) return; // a load that was replaced: its failure isn't this one's
        S.engFile = null;
        S.browserFail = (e && e.message) || String(e);
        console.warn('in-browser playback:', e);
        toast(`Playing through the server (${S.browserFail})`, 5000);
        media = video; player.classList.remove('engine');
        if (seq === S.loadSeq) playAt(t, autoplay);
      }
    }
    function stopServerStream() {
      video.pause();
      if (video.getAttribute('src')) { video.removeAttribute('src'); video.load(); }
    }

    function seekTo(t) {
      if (!S.info) return;
      if (partyLocked('video')) return;
      if (media === wp && wp && effectiveMode() === 'browser') { // instant
        S.pendingTarget = Math.max(0, Math.min(t, (S.info.duration || 0) - 1));
        updateTime();
        clearTimeout(S.pendingTimer);
        S.pendingTimer = setTimeout(async () => { const x = S.pendingTarget; await wp.seek(x); if (S.pendingTarget === x) S.pendingTarget = null; updateTime(); }, 80);
        return;
      }
      S.pendingTarget = Math.max(0, Math.min(t, (S.info.duration || 0) - 1));
      updateTime();
      clearTimeout(S.pendingTimer);
      S.pendingTimer = setTimeout(() => playAt(S.pendingTarget, true), 350);
    }
    const seekBy = (d) => seekTo(cur() + d);

    function togglePlay() {
      if (!S.file) return;
      if (partyLocked('video')) return;
      if (media.paused) Promise.resolve(media.play()).catch(() => {}); else media.pause();
    }

    function updateTime() {
      const d = S.info ? S.info.duration : 0;
      const t = S.dragging ? +seek.value : cur();
      timeEl.textContent = `${fmtTime(t)} / ${fmtTime(d)}`;
      if (!S.dragging) seek.value = String(t);
      const pct = d ? (t / d) * 100 : 0;
      seek.style.setProperty('--p', pct + '%');
      skipTick(t, d);
    }

    // ⏭ skip intro / next episode: times an admin found for this series (intro.go)
    // ------------------------------------------------------------ stats (i): how it plays, read once a second while shown
    const ST = { on: false, timer: 0, last: null };
    function statsSet(on) {
      ST.on = !!on; lsSet('stats', ST.on);
      $('#smkv-statsc').checked = ST.on;
      $('#smkv-stats').hidden = !ST.on;
      clearInterval(ST.timer); ST.timer = 0; ST.last = null;
      if (ST.on) { statsTick(); ST.timer = setInterval(statsTick, 1000); }
    }
    const mbps = (bits) => bits >= 1e6 ? (bits / 1e6).toFixed(1) + ' Mbps' : Math.round(bits / 1e3) + ' kbps';
    function statsTick() {
      const box = $('#smkv-stats');
      if (!S.file || !S.info || !$('#smkv-watch').classList.contains('show')) return;
      const i = S.info, v = i.video, a = i.audio[S.audio], mode = effectiveMode(), now = performance.now();
      const rows = [];
      let why = '';
      if (mode === 'transcode') why = burnSub() ? 'burning in the picture subtitles' : S.forceTranscode ? 'remux didn\'t play here' : S.vmode === 'transcode' ? 'chosen' : v && !canCopy(v) ? `this browser can't play ${v.codec}${v.pixFmt ? ' ' + v.pixFmt : ''}` : '';
      else if (mode === 'copy') why = S.vmode === 'copy' ? 'chosen' : S.browserFail ? 'in-browser: ' + S.browserFail : 'picture copied, sound converted';
      else why = 'the server only sends the file';
      rows.push(['Mode', (mode === 'browser' ? 'direct · in this browser' : mode === 'copy' ? 'remux · server' : `transcode · server ≤${S.maxh}p`) + (why ? ` — ${why}` : '')]);
      if (v) rows.push(['Source', `${v.width}×${v.height} ${v.codec}${v.profile ? ' ' + v.profile : ''}${v.pixFmt ? ' ' + v.pixFmt : ''}${i.size && i.duration ? ' · ' + mbps(i.size * 8 / i.duration) + ' average' : ''}`]);
      if (a) rows.push(['Audio', `${(a.profile || a.codec)} ${a.layout || (a.channels ? a.channels + 'ch' : '')}${mode === 'browser' ? '' : mode === 'copy' || mode === 'transcode' ? ' → AAC stereo (server)' : ''}`]);
      const cur = { t: now, frames: 0, dropped: 0, bytes: -1 };
      if (media === wp && wp) {
        const x = wp.stats();
        cur.frames = x.drawn; cur.dropped = x.dropped;
        rows.push(['Picture', `${x.width}×${x.height} ${x.codec} · decoded by this device`]);
        rows.push(['Ahead', `${x.ahead.toFixed(1)} s loaded${x.stalled ? ' · waiting for data' : ''}`]);
        // what the engine fetched (its range requests show up as finished requests)
        let bytes = 0;
        for (const e of performance.getEntriesByType('resource')) if (e.name.includes('/api/raw')) bytes += e.transferSize || e.encodedBodySize || 0;
        performance.clearResourceTimings();
        cur.bytes = bytes;
      } else {
        const q = video.getVideoPlaybackQuality ? video.getVideoPlaybackQuality() : null;
        if (q) { cur.frames = q.totalVideoFrames; cur.dropped = q.droppedVideoFrames; }
        rows.push(['Picture', `${video.videoWidth}×${video.videoHeight}`]);
        let ahead = 0;
        for (let k = 0; k < video.buffered.length; k++) if (video.buffered.start(k) <= video.currentTime + 0.1 && video.buffered.end(k) > video.currentTime) ahead = video.buffered.end(k) - video.currentTime;
        rows.push(['Ahead', `${ahead.toFixed(1)} s loaded`]);
        if (video.webkitVideoDecodedByteCount != null) cur.dec = video.webkitVideoDecodedByteCount + (video.webkitAudioDecodedByteCount || 0);
      }
      const l = ST.last, dt = l ? (now - l.t) / 1000 : 0;
      if (l && dt > 0.3) {
        const fps = (cur.frames - l.frames) / dt;
        rows.push(['Frames', `${fps >= 0 ? fps.toFixed(1) : '—'} fps · dropped ${cur.dropped} of ${cur.frames}${cur.dropped - l.dropped > 0 ? ` (+${cur.dropped - l.dropped} now)` : ''}`]);
        if (cur.bytes >= 0) rows.push(['Download', mbps(cur.bytes * 8 / dt)]);
        else if (cur.dec != null && l.dec != null) rows.push(['Bitrate', mbps((cur.dec - l.dec) * 8 / dt) + ' (being played)']);
      } else rows.push(['Frames', `dropped ${cur.dropped} of ${cur.frames}`]);
      const c = navigator.connection;
      if (c && c.downlink) rows.push(['Network', `${c.effectiveType || ''} · ~${c.downlink} Mbps (the browser's estimate)`]);
      ST.last = cur;
      box.innerHTML = `<button class="smkv-statsx" title="Close (i)">✕</button><table>${rows.map(([k, val]) => `<tr><th>${k}</th><td>${esc(val)}</td></tr>`).join('')}</table>`;
      box.querySelector('.smkv-statsx').onclick = () => statsSet(false);
    }
    $('#smkv-statsc').onchange = (e) => statsSet(e.target.checked);
    if (lsGet('stats', false)) statsSet(true);

    const skipBtn = $('#smkv-skip'), autoSkip = $('#smkv-autoskip');
    autoSkip.checked = !!lsGet('autoskip', false);
    autoSkip.onchange = () => lsSet('autoskip', autoSkip.checked);
    const SK = { path: '', auto: '' }; // file of the last automatic skip (once per file)
    function skipTick(t, d) {
      const m = S.file && S.file.marks;
      let what = '';
      if (m && !S.dragging && !LOCK.on && !partyLocked('video')) {
        if (m.b > m.a && t >= m.a && t < m.b - 2) what = 'intro';
        else if (m.c && t >= m.c && (!d || t < d - 1) && BR.ctx && BR.ctx.next) what = 'next';
      }
      if (what === 'intro' && autoSkip.checked && SK.auto !== S.file.path) {
        SK.auto = S.file.path;
        const back = t;
        seekTo(m.b);
        toast('⏭ Skipped the intro', 6000, { label: 'Watch it', fn: () => seekTo(back) });
        what = '';
      }
      if (skipBtn.dataset.what === what) return;
      skipBtn.dataset.what = what;
      skipBtn.hidden = !what;
      if (what === 'intro') skipBtn.textContent = '⏭ Skip intro';
      else if (what === 'next') { const n = BR.ctx.next; skipBtn.textContent = `⏭ Next: S${n.season}E${n.episode}`; }
    }
    skipBtn.onclick = (e) => {
      e.stopPropagation();
      const m = S.file && S.file.marks;
      if (!m) return;
      if (skipBtn.dataset.what === 'intro') seekTo(m.b);
      else if (skipBtn.dataset.what === 'next' && BR.ctx && BR.ctx.next) playVideo(BR.ctx.next.path);
    };

    // back at the start (Start over, or seeked there): "continue watching" forgets the old spot
    function forgetPos() {
      if (!S.file) return;
      lsDel('pos:' + S.file.path);
      setItemPos(S.file.path, 0);
      pushProgress({ path: S.file.path, pos: 0, duration: (S.info && S.info.duration) || 0 });
    }
    function savePos(force) {
      if (!S.file || !S.info) return;
      const now = Date.now();
      if (!force && now - S.lastSave < 5000) return;
      S.lastSave = now;
      const t = cur(), dur = S.info.duration || 0;
      if (t > dur - 120) lsDel('pos:' + S.file.path);
      else if (t > 30) lsSet('pos:' + S.file.path, Math.floor(t));
      if (t > 30) {
        setItemPos(S.file.path, t > dur - 120 ? 0 : t);
        pushProgress({ path: S.file.path, pos: t, duration: dur });
      }
    }
    window.addEventListener('pagehide', () => savePos(true));

    // The in-browser engine keeps stalling mid-play (the device can't decode this audio — e.g. lossless
    // DTS-HD MA / TrueHD in WebAssembly — or the file reads too slowly): carry on through the server.
    const ENG = { calm: 0, stalls: [] };
    function engStall() {
      const now = performance.now();
      if (now < ENG.calm || !S.file) return; // starting up / just seeked: normal
      ENG.stalls = ENG.stalls.filter((x) => now - x < 60000).concat(now);
      if (ENG.stalls.length < 3) return;
      ENG.stalls = [];
      const t = cur(), a = S.info && S.info.audio && S.info.audio[S.audio];
      S.browserFail = 'too slow on this device';
      S.engFile = null;
      toast(`In-browser playback keeps pausing${a ? ` (${(a.profile && a.codec === 'dts' ? a.profile : a.codec).toUpperCase()} ${a.channels || ''}ch audio)` : ''} — continuing through the server`, 7000);
      playAt(t, true);
    }

    function bindMedia(el) {
      const mine = (fn) => (e) => { if (media === el) fn(e); };
      el.addEventListener('timeupdate', mine(() => { updateTime(); savePos(false); }));
      el.addEventListener('play', mine(() => { ppBtn.textContent = '❚❚'; heartbeat(true); wake(true); }));
      el.addEventListener('pause', mine(() => { ppBtn.textContent = '▶'; savePos(true); showControls(); heartbeat(true); wake(false); }));
      el.addEventListener('waiting', mine(() => { spinner(true); if (el !== video) engStall(); }));
      if (el !== video) {
        el.addEventListener('play', mine(() => { ENG.calm = performance.now() + 5000; }));
        el.addEventListener('seeked', mine(() => { ENG.calm = performance.now() + 5000; }));
      }
      el.addEventListener('playing', mine(() => { spinner(false); S.errCount = 0; }));
      el.addEventListener('canplay', mine(() => spinner(false)));
      el.addEventListener('ended', mine(() => { wake(false); onEnded(); }));
      if (el !== video) el.addEventListener('error', mine((e) => { // engine failed mid-play → server
        const t = cur();
        S.browserFail = (e && e.detail) || 'decode error';
        S.engFile = null;
        toast(`In-browser playback stopped (${S.browserFail}) — continuing through the server`, 6000);
        playAt(t, true);
      }));
    }
    bindMedia(video);
    function onEnded() {
      if (!S.file) return;
      lsDel('pos:' + S.file.path);
      pushProgress({ path: S.file.path, done: true });
      setItemPos(S.file.path, 0);
      if (BR.ctx && BR.ctx.next) {
        const n = BR.ctx.next;
        toast(`Up next: S${n.season}E${n.episode}${n.episodeTitle ? ' · ' + n.episodeTitle : ''}`, 15000, { label: '▶ Play next', fn: () => playVideo(n.path) });
      }
    }
    video.addEventListener('error', async () => {
      if (!S.file || !video.getAttribute('src') || media !== video) return;
      const t = cur();
      S.errCount++;
      if (S.errCount > 3) { spinner(false); toast('Playback failed: ' + (video.error?.message || 'unknown error'), 8000); return; }
      const me = await fetch(new URL('api/me', BASE), { credentials: 'same-origin' });
      if (!me.ok) { await ensureLogin(); return playAt(t, true); }
      // a stream limit? show the server's reason instead of retrying
      try { await api('stream/check', { path: S.file.path, kind: effectiveMode() }); }
      catch (e) { spinner(false); S.errCount = 99; toast(e.message, 12000); return; }
      if (effectiveMode() === 'copy' && S.vmode === 'auto') {
        S.forceTranscode = true;
        toast('Direct play failed — switching to transcode');
      }
      setTimeout(() => playAt(t, true), 800);
    });

    // ------------------------------------------------------------ controls
    ppBtn.onclick = togglePlay;
    $('#smkv-back').onclick = () => seekBy(-10);
    $('#smkv-fwd').onclick = () => seekBy(30);
    seek.addEventListener('input', () => { S.dragging = true; updateTime(); tpAt(+seek.value); });
    seek.addEventListener('change', () => { S.dragging = false; seekTo(+seek.value); tpHide(); });
    seek.addEventListener('mousemove', (e) => {
      const r = seek.getBoundingClientRect(), d = +seek.max || 0;
      if (d && r.width) tpAt(Math.max(0, Math.min(1, (e.clientX - r.left) / r.width)) * d, e.clientX);
    });
    seek.addEventListener('mouseleave', () => { if (!S.dragging) tpHide(); });

    // ---------------------------------------------------------- seek-bar previews (sprite sheets made by the server)
    const TP = { path: null, info: null, timer: 0, pending: null };
    function tpLoad(f) {
      clearTimeout(TP.timer); TP.path = f.path; TP.info = null; TP.pending = null;
      if (!feat('trickplay')) return;
      const go = async (n) => {
        if (TP.path !== f.path) return;
        let d; try { d = await api('trickplay', { path: f.path }); } catch { return; } // no video / turned off
        if (TP.path !== f.path) return;
        TP.pending = d.pending ? d.progress || 0 : null;
        if (d.ready) { TP.info = d; [...Array(Math.min(d.sheets, 3)).keys()].forEach((n) => { new Image().src = tpSheet(n); }); }
        else if (d.pending && n < 400) TP.timer = setTimeout(() => go(n + 1), 3000);
      };
      go(0);
    }
    function tpSheet(n) { const u = new URL('api/trickplay/sheet', BASE); u.searchParams.set('path', TP.path); u.searchParams.set('n', n); return u.href; }
    function tpHide() { $('#smkv-tp').hidden = true; }
    function tpAt(t, clientX) {
      const box = $('#smkv-tp'), ctl = $('#smkv-controls').getBoundingClientRect(), r = seek.getBoundingClientRect(), d = +seek.max || 0;
      if (!d) return;
      if (clientX == null) clientX = r.left + 6 + (r.width - 12) * (t / d); // where the thumb is
      const i = TP.info, img = box.querySelector('.img');
      box.querySelector('span').textContent = fmtTime(t) + (!i && TP.pending != null ? ` · preparing previews ${Math.round(TP.pending * 100)}%` : '');
      let w = !i && TP.pending != null ? 220 : 56;
      if (i && i.count) {
        const k = Math.min(i.count - 1, Math.max(0, Math.round(t / i.interval))), per = i.cols * i.rows, c = k % per;
        const sc = ctl.width < 560 ? 0.6 : 1; w = i.w * sc;
        img.style.cssText = `display:block;width:${w}px;height:${i.h * sc}px;background-image:url("${tpSheet(Math.floor(k / per))}");`
          + `background-size:${i.cols * w}px auto;background-position:-${(c % i.cols) * w}px -${Math.floor(c / i.cols) * i.h * sc}px`;
      } else img.style.display = 'none';
      box.style.left = Math.max(6, Math.min(ctl.width - w - 6, clientX - ctl.left - w / 2)) + 'px';
      box.hidden = false;
    }

    const vol = $('#smkv-vol');
    const setVolume = (v) => { video.volume = v; if (wp) wp.volume = v; vol.value = String(v); lsSet('volume', v); };
    const setMuted = (m) => { video.muted = m; if (wp) wp.muted = m; muteIcon(); };
    const muteIcon = () => { $('#smkv-mute').textContent = video.muted ? '🔇' : S.gain > 1 ? '🔊⁺' : '🔊'; };

    // a limiter: only peaks near full scale are squeezed; off (ratio 1) when there's no boost
    function limiter(c, on) {
      c.threshold.value = -2; c.knee.value = 2; c.ratio.value = on ? 20 : 1;
      c.attack.value = 0.002; c.release.value = 0.15;
    }
    // 🔊 boost: some films are mixed too quietly. Up to ×5, then a limiter so loud scenes don't distort.
    // The in-browser engine has its own gain (player-wasm.mjs); a <video> goes through Web Audio, set
    // up the first time a boost is wanted (after that its sound always goes through it — at ×1 unchanged).
    const BOOST = { ac: null, gain: null, lim: null };
    const BOOSTS = [1, 1.5, 2, 2.5, 3, 4, 5];
    const boostSel = $('#smkv-boost');
    function boostGraph() {
      if (BOOST.ac) return true;
      try {
        const ac = new AudioContext({ latencyHint: 'playback' });
        const src = ac.createMediaElementSource(video);
        const gain = ac.createGain(), lim = ac.createDynamicsCompressor();
        src.connect(gain); gain.connect(lim); lim.connect(ac.destination);
        Object.assign(BOOST, { ac, gain, lim });
        return true;
      } catch (e) { console.warn('boost:', e); return false; }
    }
    function boostApply() {
      const g = S.gain || 1;
      if (wp) wp.boost = g;
      if (g > 1 && !boostGraph()) return;
      if (!BOOST.ac) return;
      BOOST.gain.gain.value = g;
      limiter(BOOST.lim, g > 1);
      if (BOOST.ac.state !== 'running') BOOST.ac.resume().catch(() => {});
    }
    function boostSet(g) {
      g = BOOSTS.includes(+g) ? +g : 1;
      S.gain = g;
      boostSel.value = String(g);
      boostApply(); muteIcon();
    }
    boostSel.onchange = () => { boostSet(+boostSel.value); saveTracks(); };
    // a sound graph made before the first click may start paused: any touch / key / play wakes it
    for (const ev of ['pointerdown', 'keydown']) document.addEventListener(ev, () => { if (BOOST.ac && BOOST.ac.state === 'suspended') BOOST.ac.resume().catch(() => {}); }, true);
    video.addEventListener('play', () => { if (BOOST.ac && BOOST.ac.state === 'suspended') BOOST.ac.resume().catch(() => {}); });
    video.volume = lsGet('volume', 1);
    vol.value = String(video.volume);
    vol.addEventListener('input', () => { setVolume(+vol.value); setMuted(false); });
    $('#smkv-mute').onclick = () => setMuted(!video.muted);

    // ---- Fill screen (crop): each picture surface (<video>, the engine's canvas, the Enhance canvas)
    // is made bigger than the player — by just enough that its letterboxed picture covers it — and
    // the player clips the rest. Canvases render at that size, so nothing is stretched.
    const FILL = { on: !!lsGet('fill', false) };
    const fillBox = $('#smkv-fill');
    fillBox.checked = FILL.on;
    function fillApply() {
      player.classList.toggle('fill', FILL.on);
      const st = player.style;
      const r = player.getBoundingClientRect();
      let vw = 0, vh = 0;
      if (media === video && video.videoWidth) { vw = video.videoWidth; vh = video.videoHeight; }
      else if (S.info && S.info.video) { vw = S.info.video.width; vh = S.info.video.height; }
      if (!FILL.on || !vw || !vh || !r.width || !r.height) {
        for (const k of ['--fw', '--fh', '--fx', '--fy']) st.removeProperty(k);
        return;
      }
      const a = vw / vh, p = r.width / r.height, k = Math.max(a / p, p / a);
      const w = r.width * k, h = r.height * k;
      st.setProperty('--fw', w + 'px'); st.setProperty('--fh', h + 'px');
      st.setProperty('--fx', (r.width - w) / 2 + 'px'); st.setProperty('--fy', (r.height - h) / 2 + 'px');
    }
    function fillSet(on) {
      FILL.on = !!on; fillBox.checked = FILL.on; lsSet('fill', FILL.on);
      fillApply();
    }
    fillBox.onchange = () => fillSet(fillBox.checked);
    new ResizeObserver(fillApply).observe(player);
    video.addEventListener('loadedmetadata', fillApply);
    video.addEventListener('playing', fillApply);
    canvas.addEventListener('smkv-fill', fillApply);

    const toggleFs = () => (document.fullscreenElement ? document.exitFullscreen() : player.requestFullscreen()).catch?.(() => {});
    $('#smkv-fs').onclick = toggleFs;
    video.addEventListener('click', togglePlay);
    video.addEventListener('dblclick', toggleFs);
    canvas.addEventListener('click', togglePlay);
    canvas.addEventListener('dblclick', toggleFs);

    let hideTimer = 0;
    function showControls() {
      if (LOCK.on) return;
      player.classList.add('ctl');
      clearTimeout(hideTimer);
      hideTimer = setTimeout(() => { if (!media.paused) player.classList.remove('ctl'); }, 2500);
    }
    player.addEventListener('mousemove', showControls);
    player.addEventListener('touchstart', showControls, { passive: true });

    // 🔒 lock, like the app: the screen ignores touches, clicks, keys and Back while a film plays
    // (a child, a pocket, a cat on the keyboard). Tap the screen → a 🔒 shows on the left for 3s → tap it to unlock.
    const LOCK = { on: false, t: 0, skipPop: false };
    const lockEl = $('#smkv-lock'), lockBtn = $('#smkv-lockbtn');
    function lockPoke() {
      lockEl.classList.add('hint');
      clearTimeout(LOCK.t);
      LOCK.t = setTimeout(() => lockEl.classList.remove('hint'), 3000);
    }
    function lockSet(on) {
      if (on === LOCK.on) return;
      LOCK.on = on;
      clearTimeout(LOCK.t);
      lockEl.classList.remove('hint');
      lockEl.hidden = !on;
      if (on) {
        clearTimeout(hideTimer);
        player.classList.remove('ctl');
        if (document.activeElement && document.activeElement.blur) document.activeElement.blur();
        history.pushState({ smkvLock: 1 }, ''); // Back is caught while locked (same address: the page doesn't change)
        toast('🔒 Screen locked — tap the screen, then 🔒 to unlock', 3000);
      } else {
        if (history.state && history.state.smkvLock) { LOCK.skipPop = true; history.back(); }
        if (S.file) showControls();
      }
    }
    $('#smkv-lk').onclick = (e) => { e.stopPropagation(); lockSet(true); };
    lockBtn.onclick = (e) => { e.stopPropagation(); lockSet(false); };
    lockEl.addEventListener('pointerdown', (e) => { if (e.target !== lockBtn) lockPoke(); });
    for (const ev of ['click', 'dblclick', 'contextmenu', 'wheel', 'touchstart', 'touchmove', 'mousemove']) {
      lockEl.addEventListener(ev, (e) => {
        e.stopPropagation();
        if (e.target !== lockBtn && ev !== 'touchstart' && ev !== 'mousemove') e.preventDefault();
      }, { passive: false });
    }
    window.addEventListener('keydown', (e) => {
      if (!LOCK.on) return;
      e.preventDefault(); e.stopImmediatePropagation();
      lockPoke();
    }, true);
    window.addEventListener('popstate', () => {
      if (LOCK.skipPop) { LOCK.skipPop = false; return; }
      if (LOCK.on) { history.pushState({ smkvLock: 1 }, ''); lockPoke(); }
    });

    selAudio.onchange = () => {
      S.audio = +selAudio.value;
      saveTracks();
      // the in-browser engine gave up on the other track's audio: this one may be fine — try again
      if (S.browserFail && /audio/.test(S.browserFail)) S.browserFail = null;
      playAt(cur(), !media.paused || media.readyState < 2);
    };
    selSub.onchange = () => setSub(selSub.value);
    selV.onchange = () => { S.vmode = selV.value; S.forceTranscode = false; if (S.vmode === 'browser') S.browserFail = null; if (S.file) playAt(cur(), !media.paused); };
    selH.value = String(S.maxh);
    selH.onchange = () => { S.maxh = +selH.value; if (S.file && effectiveMode() === 'transcode') playAt(cur(), !media.paused); else updateMeta(); };

    $('#smkv-sedit').onclick = () => subEdit();
    $('#smkv-sd-minus').onclick = () => { S.subDelay -= 0.1; updateSubDelay(); };
    $('#smkv-sd-plus').onclick = () => { S.subDelay += 0.1; updateSubDelay(); };
    // Subtitle size / position: text subs are styled here; burned-in picture subs restart the stream.
    let subLookTimer = 0;
    function updateSubLook(changed) {
      S.subSize = Math.min(200, Math.max(50, Math.round(S.subSize)));
      S.subPos = Math.min(60, Math.max(-10, Math.round(S.subPos)));
      lsSet('subSize', S.subSize); lsSet('subPos', S.subPos);
      $('#smkv-ss').textContent = S.subSize + '%';
      $('#smkv-sp').textContent = (S.subPos > 0 ? '+' : '') + S.subPos + '%';
      player.style.setProperty('--sraise', S.subPos + '%');
      sizeSubs();
      if (changed && S.file && burnSub()) {
        clearTimeout(subLookTimer);
        subLookTimer = setTimeout(() => { if (S.file && burnSub()) playAt(cur(), !media.paused); }, 700);
      }
    }
    $('#smkv-ss-minus').onclick = () => { S.subSize -= 10; updateSubLook(true); };
    $('#smkv-ss-plus').onclick = () => { S.subSize += 10; updateSubLook(true); };
    $('#smkv-sp-down').onclick = () => { S.subPos -= 2; updateSubLook(true); };
    $('#smkv-sp-up').onclick = () => { S.subPos += 2; updateSubLook(true); };
    $('#smkv-ss').ondblclick = () => { S.subSize = 100; updateSubLook(true); };
    $('#smkv-sp').ondblclick = () => { S.subPos = 0; updateSubLook(true); };

    function updateSubDelay() {
      if (Math.abs(S.subDelay) < 0.001) S.subDelay = 0;
      $('#smkv-sd').textContent = (S.subDelay > 0 ? '+' : '') + S.subDelay.toFixed(1) + 's';
      S.lastCueKey = '';
    }

    document.addEventListener('keydown', (e) => {
      if (e.target.closest('input,select,textarea') && e.target.type !== 'range') return;
      if (e.ctrlKey || e.metaKey || e.altKey) return;
      if (!$('#smkv-watch').classList.contains('show')) {
        if (e.key === 'Escape' && $('#smkv-detail').classList.contains('show')) { $('#smkv-detail').classList.remove('show'); return; }
        if (e.key === ' ' && A.cur) { e.preventDefault(); aToggle(); }
        return;
      }
      if (e.key === 'Escape' && !document.fullscreenElement) { closeVideo(); return; }
      const k = e.key;
      const handled = {
        ' ': togglePlay, k: togglePlay,
        ArrowLeft: () => seekBy(-10), ArrowRight: () => seekBy(10),
        j: () => seekBy(-30), l: () => seekBy(30),
        ArrowUp: () => setVolume(Math.min(1, video.volume + 0.05)),
        ArrowDown: () => setVolume(Math.max(0, video.volume - 0.05)),
        f: toggleFs, m: () => $('#smkv-mute').click(),
        b: () => { boostSet(BOOSTS[(BOOSTS.indexOf(S.gain || 1) + 1) % BOOSTS.length]); saveTracks(); toast(S.gain > 1 ? `🔊 Boost ×${S.gain}` : 'Boost off', 1200); },
        w: () => { fillSet(!FILL.on); toast(FILL.on ? 'Fill screen (crop)' : 'Whole picture', 1200); },
        i: () => statsSet(!ST.on),
        e: () => { if (!$('#smkv-sedit').hidden) subEdit(); },
        z: () => $('#smkv-sd-minus').click(), x: () => $('#smkv-sd-plus').click(),
        '[': () => { $('#smkv-ss-minus').click(); toast('Subtitle size ' + S.subSize + '%', 1000); },
        ']': () => { $('#smkv-ss-plus').click(); toast('Subtitle size ' + S.subSize + '%', 1000); },
        '{': () => { $('#smkv-sp-down').click(); toast('Subtitle position ' + $('#smkv-sp').textContent, 1000); },
        '}': () => { $('#smkv-sp-up').click(); toast('Subtitle position ' + $('#smkv-sp').textContent, 1000); },
        c: () => { // cycle subtitles
          const opts = [...selSub.options].map((o) => o.value);
          const n = opts[(opts.indexOf(selSub.value) + 1) % opts.length];
          selSub.value = n; setSub(n);
          toast('Subtitles: ' + selSub.selectedOptions[0].textContent, 1500);
        },
        a: () => { // cycle audio
          if (selAudio.options.length < 2) return;
          selAudio.selectedIndex = (selAudio.selectedIndex + 1) % selAudio.options.length;
          selAudio.onchange();
          toast('Audio: ' + selAudio.selectedOptions[0].textContent, 1500);
        },
      }[k];
      if (handled) { e.preventDefault(); handled(); showControls(); }
    });

    // ------------------------------------------------------------ subtitles
    async function setSub(value) {
      if (!S.info) return;
      const wasBurn = burnSub();
      S.cues = []; renderSubs(true);
      S.sub = value === '' ? null : { idx: +value, text: S.info.subs[+value].text, pic: picKind(S.info.subs[+value]), ass: isAss(S.info.subs[+value]) };
      saveTracks();
      syncPgs();
      const isBurn = burnSub();
      if (wasBurn || isBurn) playAt(cur(), !media.paused || media.readyState < 2);
      else updateMeta();
      subEditBtn();
      if (S.sub && S.sub.ass) loadAss();
      else if (S.sub && S.sub.text) loadSubCues();
    }

    // ✎ fixing a translation Delos made, while watching (admins): the line on screen, find & replace,
    // every line; saved lines show at once, and stay when the same translator translates it again
    const subRef = () => { const t = S.info && S.sub && S.info.subs[S.sub.idx]; return t && (t.extra === 'translated' || t.extra === 'stt') && t.ref ? t : null; };
    function subEditBtn() { $('#smkv-sedit').hidden = !(BR.me && BR.me.admin && subRef()); }
    async function subEdit() {
      const tr = subRef();
      if (!tr || !S.file) return;
      const file = S.file, path = file.path, id = tr.ref;
      if (!media.paused) media.pause();
      if (document.fullscreenElement) await document.exitFullscreen().catch(() => {});
      let d;
      try { d = await api('admin/subtr/lines', { path, id }); } catch (x) { return toast(x.message); }
      const L = d.lines, now = cur() - (S.subDelay || 0);
      let at = L.findIndex((c) => now >= c.s && now <= c.e);
      if (at < 0) { at = 0; L.forEach((c, i) => { if (c.s <= now) at = i; }); } // none on screen: the one before
      const fix = new Map(); // start → new text
      const txt = (i) => fix.has(L[i].s) ? fix.get(L[i].s) : L[i].t;
      const ts = (t) => { t = Math.max(0, t); const h = Math.floor(t / 3600), m = Math.floor(t / 60) % 60, x = Math.floor(t % 60); return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(x).padStart(2, '0'); };
      detailModal(`<h2>✎ Fix the translation</h2>
        <div class="smkv-dim2">${esc(String(d.lang).toUpperCase())} · ${esc(d.by)}${d.main ? ' · ★ main' : ''} — saved lines show at once, and stay if it's translated again by the same translator</div>
        <div id="se-near" style="margin-top:12px"></div>
        <details id="se-fr" style="margin-top:12px"><summary style="cursor:pointer"><b>Find &amp; replace</b> <span class="smkv-dim2">— in this whole ${esc(file.show ? 'episode' : 'film')}</span></summary>
          <div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:8px"><input class="smkv-inp" id="se-f" placeholder="Find (e.g. แม่)" style="flex:1;min-width:120px"><input class="smkv-inp" id="se-r" placeholder="Replace with (e.g. พ่อ)" style="flex:1;min-width:120px"><button id="se-fgo">Find</button></div>
          <div id="se-fl" style="max-height:240px;overflow:auto;margin-top:8px"></div></details>
        <details id="se-all" style="margin-top:8px"><summary style="cursor:pointer"><b>Every line</b> <span class="smkv-dim2">(${L.length}) — click the time to see it, the words to fix them</span></summary><div id="se-al" style="max-height:320px;overflow:auto;margin-top:8px"></div></details>
        ${d.sheet ? `<div style="margin-top:12px"><b>Note for next time</b> <span class="smkv-dim2">(optional — added to the ${file.show ? "series'" : "film's"} characters sheet, which goes with every translation of it)</span>
          <textarea class="smkv-inp" id="se-note" rows="2" placeholder="e.g. Mr. Dinkley is Velma's father" style="width:100%;margin-top:4px"></textarea></div>` : ''}
        <div style="display:flex;gap:8px;justify-content:flex-end;align-items:center;margin-top:14px"><span id="se-n" class="smkv-dim2" style="margin-right:auto"></span><button class="smkv-btn2" id="se-no">Close</button><button class="smkv-primary" id="se-ok">Save</button></div>`,
      (root, close) => {
        const n = root.querySelector('#se-n');
        const changed = () => { n.textContent = fix.size ? `${fix.size} line${fix.size > 1 ? 's' : ''} changed` : ''; };
        const set = (i, v) => { v = v.replace(/\r/g, ''); if (v === L[i].t) fix.delete(L[i].s); else fix.set(L[i].s, v); changed(); };
        const rows = (v) => Math.min(4, Math.max(1, v.split('\n').length));
        function near() {
          const box = root.querySelector('#se-near'), from = Math.max(0, at - 2), to = Math.min(L.length, at + 3);
          box.innerHTML = L.length ? L.slice(from, to).map((c, k) => { const i = from + k;
            return i === at ? `<div style="margin:6px 0"><span class="smkv-dim2">${ts(c.s)}${c.ed ? ' · fixed before' : ''}</span><textarea class="smkv-inp" id="se-cur" rows="${rows(txt(i))}" style="width:100%;font-size:16px">${esc(txt(i))}</textarea></div>`
              : `<div class="smkv-dim2 se-go" data-i="${i}" style="cursor:pointer;padding:3px 0" title="Fix this one">${ts(c.s)} · ${esc(txt(i)).replace(/\n/g, ' / ')}</div>`; }).join('') : '<div class="smkv-dim2">No lines.</div>';
          const ta = box.querySelector('#se-cur');
          if (ta) { ta.oninput = () => set(at, ta.value); ta.focus(); ta.setSelectionRange(ta.value.length, ta.value.length); }
          box.querySelectorAll('.se-go').forEach((x) => { x.onclick = () => { at = +x.dataset.i; near(); }; });
        }
        near();
        // find & replace: every line with it, ticked; only the ticked ones change
        const fl = root.querySelector('#se-fl'), ff = root.querySelector('#se-f'), fr = root.querySelector('#se-r');
        function findAll() {
          const f = ff.value; if (!f) { fl.innerHTML = ''; return; }
          const hits = L.map((c, i) => i).filter((i) => txt(i).includes(f));
          fl.innerHTML = hits.length ? `<div class="smkv-dim2" style="margin-bottom:4px">${hits.length} line${hits.length > 1 ? 's' : ''} — untick any that are right as they are</div>${hits.map((i) => `<label style="display:flex;gap:8px;align-items:flex-start;padding:3px 0"><input type="checkbox" data-i="${i}" checked><span><span class="smkv-dim2">${ts(L[i].s)}</span> ${esc(txt(i)).split(esc(f)).join(`<mark>${esc(f)}</mark>`).replace(/\n/g, ' / ')}</span></label>`).join('')}
            <button id="se-rgo" style="margin-top:6px">Replace in the ticked lines</button>` : '<div class="smkv-dim2">Not found.</div>';
          const go = fl.querySelector('#se-rgo');
          if (go) go.onclick = () => { let k = 0; fl.querySelectorAll('input[data-i]:checked').forEach((cb) => { const i = +cb.dataset.i; set(i, txt(i).split(ff.value).join(fr.value)); k++; });
            toast(`Replaced in ${k} line${k === 1 ? '' : 's'} — Save to keep it`, 2500); findAll(); near(); drawAll(); };
        }
        root.querySelector('#se-fgo').onclick = findAll;
        ff.onkeydown = (e) => { if (e.key === 'Enter') findAll(); };
        // every line: the time seeks the video there, the words open for fixing
        const al = root.querySelector('#se-al');
        let open = -1;
        function drawAll() {
          if (!root.querySelector('#se-all').open) return;
          al.innerHTML = L.map((c, i) => `<div style="display:flex;gap:8px;padding:2px 0${fix.has(c.s) ? ';background:rgba(43,111,214,.15)' : ''}"><a href="#" class="se-t" data-i="${i}" style="min-width:52px">${ts(c.s)}</a>${i === open
            ? `<textarea class="smkv-inp se-ta" rows="${rows(txt(i))}" style="flex:1">${esc(txt(i))}</textarea>` : `<span class="se-w" data-i="${i}" style="flex:1;cursor:text">${esc(txt(i)).replace(/\n/g, ' / ') || '<i class="smkv-dim2">(taken out)</i>'}${c.ed ? ' <span class="smkv-dim2">✎</span>' : ''}</span>`}</div>`).join('');
          al.querySelectorAll('.se-t').forEach((a) => { a.onclick = (e) => { e.preventDefault(); const i = +a.dataset.i; seekTo(L[i].s + (S.subDelay || 0) + 0.05); at = i; near(); }; });
          al.querySelectorAll('.se-w').forEach((w) => { w.onclick = () => { open = +w.dataset.i; drawAll(); }; });
          const ta = al.querySelector('.se-ta');
          if (ta) { ta.focus(); ta.oninput = () => set(open, ta.value); ta.onblur = () => { open = -1; setTimeout(drawAll, 0); near(); }; }
        }
        root.querySelector('#se-all').ontoggle = drawAll;
        root.querySelector('#se-no').onclick = close;
        root.querySelector('#se-ok').onclick = async () => {
          const note = (root.querySelector('#se-note') || {}).value || '';
          if (!fix.size && !note.trim()) return close();
          const ok = root.querySelector('#se-ok'); ok.disabled = true;
          let r;
          try { r = await apiPost('admin/subtr/lines', { path, id, set: [...fix].map(([s0, t]) => ({ s: s0, t })), note }); }
          catch (x) { ok.disabled = false; return toast(x.message, 5000); }
          close();
          toast([r.changed ? `Saved ${r.changed} line${r.changed > 1 ? 's' : ''}` : '', r.noted ? 'note added to the characters sheet' : ''].filter(Boolean).join(' · ') || 'Nothing changed', 2500);
          if (S.file === file && subRef() && subRef().ref === id) loadSubCues();
        };
        changed();
      });
    }

    async function loadSubCues() {
      const file = S.file, idx = S.sub.idx;
      toast('Loading subtitles… (first load extracts the track from the MKV)', 0);
      try {
        const txt = await api('subtitle', { path: file.path, sub: idx }, { text: true });
        if (S.file !== file || !S.sub || S.sub.idx !== idx) return;
        S.cues = parseVTT(txt);
        S.lastCueKey = '';
        toast(`Subtitles loaded (${S.cues.length} lines)`, 2000);
      } catch (e) {
        toast('Subtitle error: ' + e.message, 6000);
      }
    }

    function parseTs(s) {
      const p = s.replace(',', '.').split(':').map(Number);
      return p.length === 3 ? p[0] * 3600 + p[1] * 60 + p[2] : p[0] * 60 + p[1];
    }
    function cleanCue(t) {
      t = t.replace(/\{\\[^}]*\}/g, '');                                       // leftover ASS override tags
      t = t.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
      t = t.replace(/&lt;(\/?)(i|b|u)&gt;/gi, '<$1$2>');                       // keep basic styling
      t = t.replace(/&lt;\/?[a-z][^&]*?&gt;/gi, '');                           // drop <c.x>, <font>, <v> …
      return t.replace(/\\N/g, '<br>').replace(/\n/g, '<br>');
    }
    function parseVTT(txt) {
      const cues = [];
      for (const block of txt.replace(/\r/g, '').split(/\n{2,}/)) {
        const lines = block.split('\n');
        const i = lines.findIndex((l) => l.includes('-->'));
        if (i < 0) continue;
        const m = lines[i].match(/([\d:.,]+)\s*-->\s*([\d:.,]+)/);
        if (!m) continue;
        const text = lines.slice(i + 1).join('\n').trim();
        if (!text) continue;
        cues.push({ start: parseTs(m[1]), end: parseTs(m[2]), html: cleanCue(text) });
      }
      cues.sort((a, b) => a.start - b.start);
      return cues;
    }

    // ------------------------------------------------------------ PGS picture subtitles, drawn here
    // The track comes from api/pgs a few minutes at a time (cut out of the file, no re-encode)
    // and is drawn on #smkv-pgs over the picture — no server burn-in, any playback mode.
    const isPgs = (t) => !!t && !t.text && /pgs/i.test(t.codec || '');
    const isVob = (t) => !!t && t.codec === 'dvd_subtitle';
    const isAss = (t) => !!t && /^(ass|ssa)$/i.test(t.codec || ''); // drawn with their styles (renderAss)
    const picKind = (t) => (isPgs(t) ? 'pgs' : isVob(t) ? 'vobsub' : null); // picture subs drawn here
    function ycc(y, cb, cr, a, bt709) {
      const yy = 1.164 * (y - 16), u = cb - 128, v = cr - 128;
      const r = bt709 ? yy + 1.793 * v : yy + 1.596 * v;
      const g = bt709 ? yy - 0.213 * u - 0.533 * v : yy - 0.392 * u - 0.813 * v;
      const b = bt709 ? yy + 2.112 * u : yy + 2.017 * u;
      const c = (x) => (x < 0 ? 0 : x > 255 ? 255 : Math.round(x));
      return [c(r), c(g), c(b), a];
    }
    // .sup → captions [{start, end, w, h, pieces:[{x, y, w, h, rle, sw, cx, cy, pal}]}] (ms)
    function parsePgs(b) {
      const ev = [], objs = new Map(), pals = new Map();
      let comps = [], palId = 0, cw = 0, ch = 0, pts = 0, p = 0;
      const u16 = (o) => (b[o] << 8) | b[o + 1];
      while (p + 13 <= b.length && b[p] === 0x50 && b[p + 1] === 0x47) {
        const segPts = ((b[p + 2] << 24) | (b[p + 3] << 16) | (b[p + 4] << 8) | b[p + 5]) >>> 0;
        const type = b[p + 10], size = u16(p + 11), d = p + 13;
        if (d + size > b.length) break;
        if (type === 0x16 && size >= 11) { // PCS
          pts = segPts; cw = u16(d); ch = u16(d + 2);
          if (b[d + 7] & 0x80) { objs.clear(); pals.clear(); } // epoch start
          palId = b[d + 9];
          comps = [];
          for (let k = 0, n = b[d + 10], o = d + 11; k < n && o + 8 <= d + size; k++) {
            const c = { id: u16(o), x: u16(o + 4), y: u16(o + 6), crop: null };
            const fl = b[o + 3];
            o += 8;
            if (fl & 0x80 && o + 8 <= d + size) { c.crop = [u16(o), u16(o + 2), u16(o + 4), u16(o + 6)]; o += 8; }
            comps.push(c);
          }
        } else if (type === 0x14 && size >= 2) { // PDS
          let pal = pals.get(b[d]);
          if (!pal) { pal = new Uint8Array(256 * 4); pals.set(b[d], pal); }
          const bt709 = !ch || ch > 576;
          for (let o = d + 2; o + 5 <= d + size; o += 5) pal.set(ycc(b[o + 1], b[o + 3], b[o + 2], b[o + 4], bt709), b[o] * 4);
        } else if (type === 0x15 && size >= 4) { // ODS
          const id = u16(d);
          let o = d + 4;
          if (b[d + 3] & 0x80) {
            if (size < 11) { p = d + size; continue; }
            objs.set(id, { w: u16(o + 3), h: u16(o + 5), parts: [] });
            o += 7;
          }
          const ob = objs.get(id);
          if (ob) ob.parts.push(b.subarray(o, d + size));
        } else if (type === 0x80) { // END
          const ms = Math.round(pts / 90);
          const last = ev[ev.length - 1];
          if (last && (last.end == null || last.end > ms)) last.end = ms;
          const pal = pals.get(palId);
          if (comps.length && pal) {
            const pieces = [];
            for (const c of comps) {
              const ob = objs.get(c.id);
              if (!ob || !ob.w || !ob.h) continue;
              if (!ob.rle) { let n = 0; for (const q of ob.parts) n += q.length; ob.rle = new Uint8Array(n); n = 0; for (const q of ob.parts) { ob.rle.set(q, n); n += q.length; } }
              const cr = c.crop;
              pieces.push({ x: c.x, y: c.y, w: cr ? Math.min(Math.max(cr[2], 1), ob.w) : ob.w, h: cr ? Math.min(Math.max(cr[3], 1), ob.h) : ob.h,
                rle: ob.rle, sw: ob.w, cx: cr ? cr[0] : 0, cy: cr ? cr[1] : 0, pal: pal.slice() });
            }
            if (pieces.length) ev.push({ start: ms, end: null, w: cw, h: ch, pieces });
          }
        }
        p = d + size;
      }
      return ev;
    }
    // one picture → a canvas (decoded once)
    function pgsPicture(pc) {
      if (pc.cv) return pc.cv;
      const img = new ImageData(pc.w, pc.h), px = img.data, b = pc.rle, pal = pc.pal;
      let x = 0, y = 0, i = 0;
      const put = (col, n) => {
        for (let k = 0; k < n; k++, x++) {
          const X = x - pc.cx, Y = y - pc.cy;
          if (X < 0 || Y < 0 || X >= pc.w || Y >= pc.h) continue;
          const o = (Y * pc.w + X) * 4, q = col * 4;
          px[o] = pal[q]; px[o + 1] = pal[q + 1]; px[o + 2] = pal[q + 2]; px[o + 3] = pal[q + 3];
        }
      };
      while (i < b.length && y < pc.cy + pc.h) {
        const v = b[i++];
        if (v) { put(v, 1); continue; }
        if (i >= b.length) break;
        const f = b[i++];
        if (!f) { x = 0; y++; continue; }
        let n = f & 0x3f;
        if (f & 0x40) n = (n << 8) | b[i++];
        put(f & 0x80 ? b[i++] : 0, n);
        if (x > pc.sw + 64) x = pc.sw + 64;
      }
      const cv = document.createElement('canvas');
      cv.width = pc.w; cv.height = pc.h;
      cv.getContext('2d').putImageData(img, 0, 0);
      pc.rle = null; // the canvas is all that's needed now
      return (pc.cv = cv);
    }
    // VobSub (DVD): one SPU per packet — 2-bit run-length picture, 4 colours from the track's
    // 16-colour palette, start/stop delays in its control sequence
    function decodeSpu(b, pal16) {
      const u16 = (o) => (b[o] << 8) | b[o + 1];
      if (b.length < 4) return null;
      let ctrl = u16(2), start = null, stop = null, cols = [0, 1, 2, 3], alph = [0, 15, 15, 15], x1 = 0, x2 = -1, y1 = 0, y2 = -1, off = [4, 4];
      for (let n = 0; ctrl + 4 <= b.length && n < 32; n++) {
        const delay = u16(ctrl), next = u16(ctrl + 2);
        let p = ctrl + 4;
        while (p < b.length) {
          const c = b[p++];
          if (c === 0x00 || c === 0x01) { if (start == null) start = delay; }
          else if (c === 0x02) stop = delay;
          else if (c === 0x03) { cols = [b[p + 1] & 15, b[p + 1] >> 4, b[p] & 15, b[p] >> 4]; p += 2; }
          else if (c === 0x04) { alph = [b[p + 1] & 15, b[p + 1] >> 4, b[p] & 15, b[p] >> 4]; p += 2; }
          else if (c === 0x05) { x1 = (b[p] << 4) | (b[p + 1] >> 4); x2 = ((b[p + 1] & 15) << 8) | b[p + 2]; y1 = (b[p + 3] << 4) | (b[p + 4] >> 4); y2 = ((b[p + 4] & 15) << 8) | b[p + 5]; p += 6; }
          else if (c === 0x06) { off = [u16(p), u16(p + 2)]; p += 4; }
          else break; // 0xff: end of this sequence
        }
        if (next <= ctrl) break;
        ctrl = next;
      }
      const w = x2 - x1 + 1, h = y2 - y1 + 1;
      if (w <= 0 || h <= 0 || w > 4096 || h > 4096) return null;
      const img = new ImageData(w, h), px = img.data;
      const rgba = [0, 1, 2, 3].map((i) => { const c = pal16[cols[i]] || 0; return [(c >> 16) & 255, (c >> 8) & 255, c & 255, alph[i] * 17]; });
      for (let field = 0; field < 2; field++) { // interlaced: even lines, then odd
        let pos = off[field] * 2; // in nibbles
        const nib = () => { const v = pos & 1 ? b[pos >> 1] & 15 : b[pos >> 1] >> 4; pos++; return v; };
        for (let y = field; y < h && (pos >> 1) < b.length; y += 2) {
          for (let x = 0; x < w && (pos >> 1) < b.length;) {
            let v = nib();
            if (v < 0x4) { v = (v << 4) | nib(); if (v < 0x10) { v = (v << 4) | nib(); if (v < 0x40) { v = (v << 4) | nib(); if (v < 4) v |= (w - x) << 2; } } }
            const len = Math.min(v >> 2, w - x), c = rgba[v & 3];
            if (c[3]) for (let k = 0; k < len; k++) { const o = (y * w + x + k) * 4; px[o] = c[0]; px[o + 1] = c[1]; px[o + 2] = c[2]; px[o + 3] = c[3]; }
            if (!len) break;
            x += len;
          }
          if (pos & 1) pos++; // each line starts on a byte
        }
      }
      const cv = document.createElement('canvas');
      cv.width = w; cv.height = h;
      cv.getContext('2d').putImageData(img, 0, 0);
      const ms = (d) => Math.round((d * 1024) / 90); // delays count 1024/90000 s
      return { start: ms(start || 0), stop: stop == null ? null : ms(stop), x: x1, y: y1, w, h, cv };
    }
    // The server cuts each stretch out of the file — reading everything in it, video included — so on a
    // high-bitrate remux a long stretch takes a while: 60 s at a time, the next ones fetched ahead.
    function picTrack(path, idx, kind) {
      const WIN = 60, BACK = 10, T = { path, idx, kind, ev: [], loaded: new Set(), done: new Set(), dead: false };
      const first = (ms) => { let lo = 0, hi = T.ev.length; while (lo < hi) { const m = (lo + hi) >> 1; if (T.ev[m].start < ms) lo = m + 1; else hi = m; } return lo; };
      async function load(i) {
        if (T.dead || T.loaded.has(i)) return;
        T.loaded.add(i);
        try {
          const from = Math.max(0, i * WIN - BACK);
          const u = new URL('api/' + kind, BASE);
          for (const [k, v] of Object.entries({ path, sub: idx, from, dur: i * WIN + WIN - from })) u.searchParams.set(k, v);
          const r = await fetch(u, { credentials: 'same-origin', headers: clientHdr() });
          if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || r.statusText);
          let evs;
          if (kind === 'pgs') evs = parsePgs(new Uint8Array(await r.arrayBuffer()));
          else {
            const j = await r.json();
            evs = [];
            for (const [t, d] of j.packets) {
              const s = decodeSpu(Uint8Array.from(atob(d), (c) => c.charCodeAt(0)), j.palette);
              if (!s) continue;
              const at = Math.round(t * 1000);
              evs.push({ start: at + s.start, end: s.stop == null ? null : at + s.stop, w: j.width || s.w, h: j.height || s.h, pieces: [{ x: s.x, y: s.y, w: s.w, h: s.h, cv: s.cv }] });
            }
            evs.sort((a, b) => a.start - b.start);
          }
          if (T.dead) return;
          for (const e of evs) {
            const k = first(e.start), o = T.ev[k];
            if (o && o.start === e.start) { if (e.end != null && (o.end == null || e.end < o.end)) o.end = e.end; continue; }
            T.ev.splice(k, 0, e);
          }
          for (let k = 0; k + 1 < T.ev.length; k++) if (T.ev[k].end == null || T.ev[k].end > T.ev[k + 1].start) T.ev[k].end = T.ev[k + 1].start;
          T.done.add(i);
          pgsKey = '';
        } catch (e) {
          console.warn('pgs', i * WIN, e);
          if (i === 0 || !T.warned) { T.warned = true; toast('Picture subtitles: ' + e.message, 5000); }
          setTimeout(() => T.loaded.delete(i), 15000);
        }
      }
      let ahead = false;
      T.need = (t) => {
        t = Math.max(0, t);
        const i = Math.floor(t / WIN);
        if (!T.loaded.has(i)) load(i); // what's on screen: straight away
        if (ahead || !T.done.has(i)) return; // then the next two, one at a time
        const j = [i + 1, i + 2].find((n) => !T.loaded.has(n));
        if (j == null) return;
        ahead = true;
        load(j).finally(() => { ahead = false; });
      };
      T.at = (ms) => { const k = first(ms + 1) - 1; if (k < 0) return null; const e = T.ev[k]; return ms < (e.end ?? e.start + 10000) ? e : null; };
      return T;
    }
    // ---- Enhance: Anime4K on WebGPU (web/enhance.mjs), drawn on #smkv-enhcv over the picture and
    // under the subtitles. Frames come from the <video> (requestVideoFrameCallback) or from the
    // in-browser engine as it draws them. Kept per browser; off when there's no WebGPU.
    // Smooth motion (the same canvas): frames go into a short history and every screen refresh
    // draws what's due — two frames mixed at a change (see enhance.mjs).
    const enhCv = $('#smkv-enhcv'), enhSel = $('#smkv-enhsel'), enhSmo = $('#smkv-smo');
    let enh = null, enhOn = false, enhVfc = 0, enhN = 0, enhSlow = 0, enhWarned = false, enhLast = [0, 0], enhRaf = 0;
    if (window.isSecureContext && navigator.gpu) { $('#smkv-enhl').hidden = false; $('#smkv-smol').hidden = false; }
    enhSel.value = (navigator.gpu && lsGet('enhance', 'off')) || 'off';
    if (!enhSel.value) enhSel.value = 'off';
    enhSmo.checked = !!(navigator.gpu && lsGet('smooth', false));
    function enhLoop(now) {
      enhRaf = 0;
      if (!enhOn || !enh || !enh.smooth || !document.body.classList.contains('smkv-watching')) return; // starts again with the next frame
      try { if (enh.tick(now, enhLast[0], enhLast[1])) player.classList.add('enh'); } catch (e) { console.warn('smooth motion:', e); }
      enhRaf = requestAnimationFrame(enhLoop);
    }
    function enhDraw(src, w, h, at) {
      if (!enhOn || !enh) return;
      if (!enh.device) { // the GPU went away (driver reset, tab in the background too long…)
        enhOn = false; player.classList.remove('enh');
        toast('Enhance stopped: ' + (enh.lost || 'the GPU is gone') + '. Pick it again to restart.', 5000);
        enh = null; enhSel.value = 'off';
        return;
      }
      let ok = false;
      try { ok = enh.frame(src, w, h, at); } catch (e) { console.warn('enhance:', e); }
      if (!ok || ok === 'busy') return; // busy: the GPU is still on the last one; onIdle draws the newest
      if (src) enhLast = [w, h];
      if (enh.smooth) { if (!enhRaf) enhRaf = requestAnimationFrame(enhLoop); } // the loop shows it when it's due
      else player.classList.add('enh');
      if (src && ++enhN % 48 === 0 && !enhWarned) {
        // about 2 s at 24 fps, three times running: this GPU can't keep up at this level
        enhSlow = enh.ms > 45 ? enhSlow + 1 : 0;
        if (enhSlow >= 3) {
          enhWarned = true;
          toast(`Enhance is too heavy for this GPU (${Math.round(enh.ms)} ms a frame)${enhSel.value !== 'light' ? ': try a lighter level' : ''}.`, 6000);
        }
      }
    }
    function enhFromVideo() {
      cancelVfc();
      if (!enhOn || !video.requestVideoFrameCallback) return;
      const cb = (_now, meta) => {
        if (media === video) enhDraw(video, meta.width || video.videoWidth, meta.height || video.videoHeight, meta.expectedDisplayTime);
        enhVfc = video.requestVideoFrameCallback(cb);
      };
      enhVfc = video.requestVideoFrameCallback(cb);
    }
    function cancelVfc() { if (enhVfc && video.cancelVideoFrameCallback) video.cancelVideoFrameCallback(enhVfc); enhVfc = 0; }
    function enhEngine() { // the engine hands over each frame it draws
      if (!wp) return;
      wp.onFrame = enhOn ? (s) => {
        if (media !== wp) return;
        const vf = s.toVideoFrame();
        try { enhDraw(vf, vf.displayWidth, vf.displayHeight, performance.now()); } finally { vf.close(); }
      } : null;
    }
    /** The frame on screen right now, into the enhancer (on turning it on, or a new mode). */
    function enhNow() {
      if (media === video && video.readyState >= 2 && video.videoWidth) enhDraw(video, video.videoWidth, video.videoHeight);
      else if (wp && media === wp && wp.lastSample) {
        const vf = wp.lastSample.toVideoFrame();
        try { enhDraw(vf, vf.displayWidth, vf.displayHeight); } finally { vf.close(); }
      }
    }
    // ---- Picture: brightness, contrast, colour, sharpness, temperature — on the GPU canvas (the same
    // formula as the apps); without WebGPU a CSS filter does the first three
    const PIC_PRESETS = {
      standard: { b: 0, c: 0, s: 0, sh: 0, t: 0 },
      vivid: { b: 4, c: 15, s: 35, sh: 50, t: 25 }, // like a TV's Vivid: punchy colour and contrast, crisp, a cool white
      cinema: { b: -2, c: 5, s: 0, sh: 0, t: -20 }, // calm, a warm white
    };
    const picSel = $('#smkv-pic'), picBox = $('#smkv-picc');
    let picSaved = lsGet('picture', null) || { preset: 'standard', custom: { ...PIC_PRESETS.standard } };
    if (!PIC_PRESETS[picSaved.preset] && picSaved.preset !== 'custom') picSaved.preset = 'standard';
    picSel.value = picSaved.preset;
    const picNow = () => picSaved.preset === 'custom' ? { ...PIC_PRESETS.standard, ...picSaved.custom } : PIC_PRESETS[picSaved.preset];
    const picPlain = (p) => ['b', 'c', 's', 'sh', 't'].every((k) => !p[k]);
    let gpuFailed = false; // WebGPU is there but gave no adapter / failed: the CSS filter instead
    const gpuOk = () => !gpuFailed && !!(window.isSecureContext && navigator.gpu);
    function picCss() { // no WebGPU (or it failed): brightness, contrast and colour as a CSS filter
      const p = picNow();
      const f = !enhOn && !picPlain(p) ? `brightness(${(1 + p.b / 125).toFixed(3)}) contrast(${(1 + p.c / 100).toFixed(3)}) saturate(${(1 + p.s / 100).toFixed(3)})` : '';
      player.style.setProperty('--smkv-picf', f || 'none');
      $('#smkv-picnote').textContent = !gpuOk() && (p.sh || p.t) ? "Sharpness and temperature need WebGPU, which this browser doesn't have." : '';
    }
    function picShow() {
      picBox.hidden = picSaved.preset !== 'custom';
      const p = picNow();
      picBox.querySelectorAll('input[type=range]').forEach((i) => { i.value = p[i.dataset.k]; });
      picBox.querySelectorAll('output').forEach((o) => { const v = p[o.dataset.o]; o.textContent = v > 0 ? '+' + v : String(v); });
    }
    let picRaf = 0;
    function picApply() {
      lsSet('picture', picSaved);
      picShow();
      if (picRaf) return;
      picRaf = requestAnimationFrame(async () => {
        picRaf = 0;
        const want = !picPlain(picNow());
        if (gpuOk() && (want || enhOn)) await enhApply(); else picCss();
      });
    }
    picSel.onchange = () => { picSaved.preset = picSel.value; picApply(); };
    picBox.querySelectorAll('input[type=range]').forEach((i) => i.oninput = () => {
      picSaved.custom = { ...picNow(), [i.dataset.k]: +i.value };
      picApply();
    });
    $('#smkv-picreset').onclick = () => { picSaved.custom = { ...PIC_PRESETS.standard }; picApply(); };
    picShow();

    async function enhApply() {
      const mode = enhSel.value, smooth = enhSmo.checked, pic = picNow();
      lsSet('enhance', mode); lsSet('smooth', smooth);
      if (mode === 'off' && !smooth && picPlain(pic)) {
        enhOn = false; cancelVfc(); enhEngine();
        player.classList.remove('enh');
        if (enh) { enh.setSmooth(false); enh.setPicture(null); enh.destroy(); }
        picCss();
        return;
      }
      try {
        if (!enh) {
          const m = await import(new URL('enhance.mjs?v=' + (window.SMKV_VERSION || ''), BASE).href);
          enh = new m.Enhancer(enhCv, BASE);
          enh.onIdle = () => { if (enhOn) enhNow(); }; // frames were skipped: show the newest
        }
        await enh.init();
        const was = enhOn && enh.mode === mode && enh.smooth === smooth; // only the picture changed: no restart
        enh.setMode(mode);
        enh.setSmooth(smooth);
        enh.setPicture(pic);
        picCss();
        if (was) { enhNow(); return; }
        enhOn = true; enhN = 0; enhSlow = 0; enhWarned = false;
        picCss();
        player.classList.remove('enh'); // until the first frame is drawn the new way
        enhFromVideo(); enhEngine(); enhNow();
      } catch (e) {
        const onlyPic = mode === 'off' && !smooth;
        enhOn = false; player.classList.remove('enh'); enhSel.value = 'off'; enhSmo.checked = false;
        lsSet('enhance', 'off'); lsSet('smooth', false);
        gpuFailed = true;
        picCss();
        if (!onlyPic) toast('Enhance: ' + ((e && e.message) || e), 5000);
      }
    }
    enhSel.onchange = () => enhApply();
    enhSmo.onchange = () => enhApply();
    // kept on from last time: start the GPU side once the page has settled
    if (enhSel.value !== 'off' || enhSmo.checked || (gpuOk() && !picPlain(picNow()))) (window.requestIdleCallback || setTimeout)(() => enhApply());
    else picCss();
    new ResizeObserver(() => {
      if (!enhOn || !enh) return;
      enhDraw(null, enhLast[0], enhLast[1]);
      if (enh.smooth && enh.mode !== 'off') enhNow(); // the networks were rebuilt for the new size: feed them the frame
    }).observe(enhCv);
    const pgsCv = $('#smkv-pgs'), pgsCtx = pgsCv.getContext('2d');
    let pgsKey = '';
    function syncPgs() {
      const want = S.file && S.sub && S.sub.pic ? S.sub.idx : null;
      if (S.pgs && S.pgs.idx === want && S.pgs.path === (S.file && S.file.path)) return;
      if (S.pgs) S.pgs.dead = true;
      S.pgs = want == null ? null : picTrack(S.file.path, want, S.sub.pic);
      pgsKey = '';
    }
    function renderPgs() {
      const T = S.pgs;
      let e = null;
      if (T && S.file && S.sub && S.sub.pic) {
        const t = cur() - S.subDelay;
        T.need(t);
        e = T.at(Math.round(t * 1000));
      }
      const W = player.clientWidth, H = player.clientHeight, dpr = window.devicePixelRatio || 1;
      const ctl = player.classList.contains('ctl');
      const key = e ? `${e.start}|${W}x${H}@${dpr}|${S.subSize}|${S.subPos}|${ctl}` : '';
      if (key === pgsKey) return;
      pgsKey = key;
      if (pgsCv.width !== Math.round(W * dpr) || pgsCv.height !== Math.round(H * dpr)) { pgsCv.width = Math.round(W * dpr); pgsCv.height = Math.round(H * dpr); }
      pgsCtx.setTransform(1, 0, 0, 1, 0, 0);
      pgsCtx.clearRect(0, 0, pgsCv.width, pgsCv.height);
      if (!e || !e.w || !e.h || !W || !H) return;
      pgsCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
      // the picture's place (contain), as on screen; the canvas spans its width, centred on it
      const v = S.info && S.info.video;
      const ar = v && v.width && v.height ? v.width / v.height : e.w / e.h;
      const pw = Math.min(W, H * ar), ph = pw / ar, pcx = W / 2, pcy = H / 2;
      // PGS pixels are square. A DVD's (VobSub) aren't: its 720×576/480 frame is shown 16:9 (4:3 for
      // a 4:3 film), so it's squeezed to that height — else everything is ~1.4× too tall and low.
      const sx = pw / e.w, sy = S.pgs && S.pgs.kind === 'vobsub' ? pw / (ar > 1.5 ? 16 / 9 : 4 / 3) / e.h : sx;
      const h0 = e.h * sy, k = S.subSize / 100, fx = sx * k, fy = sy * k;
      const left = pcx - (e.w * fx) / 2, top = pcy + h0 / 2 - (S.subPos / 100) * ph - e.h * fy;
      const rects = e.pieces.map((pc) => [left + pc.x * fx, top + pc.y * fy, pc.w * fx, pc.h * fy]);
      let dy = 0;
      const low = Math.max(...rects.map((r) => r[1] + r[3])), high = Math.min(...rects.map((r) => r[1]));
      const floor = H - (ctl ? 78 : 4); // above the control bar while it shows
      if (low > floor) dy = floor - low;
      if (high + dy < 4) dy = 4 - high;
      pgsCtx.imageSmoothingQuality = 'high';
      e.pieces.forEach((pc, k) => { const r = rects[k]; pgsCtx.drawImage(pgsPicture(pc), r[0], r[1] + dy, r[2], r[3]); });
    }

    // ------------------------------------------------------------ ASS/SSA subtitles, drawn as made
    // The script (api/ass) is parsed here and laid out on a stage the size of its PlayRes,
    // scaled onto the picture: styles, colours, outlines, shadows, \pos, \move, \an, \fad,
    // \frz, \fscx/\fscy, \b \i \u \s, \fn \fs, \alpha, \r. Drawings (\p) and \clip are left out.
    function assParse(txt) {
      const S = { resX: 0, resY: 0, wrap: 0, styles: new Map(), events: [] };
      let sec = '', fmt = null, v4 = false;
      const num = (v, d = 0) => { const n = parseFloat(v); return Number.isFinite(n) ? n : d; };
      for (const raw of txt.replace(/^﻿/, '').split(/\r?\n/)) {
        const line = raw.trim();
        if (!line || line[0] === ';') continue;
        if (line[0] === '[') { sec = line.toLowerCase(); fmt = null; v4 = sec === '[v4 styles]'; continue; }
        const i = line.indexOf(':');
        if (i < 0) continue;
        const key = line.slice(0, i).trim().toLowerCase(), val = line.slice(i + 1).trim();
        if (sec === '[script info]') {
          if (key === 'playresx') S.resX = num(val);
          else if (key === 'playresy') S.resY = num(val);
          else if (key === 'wrapstyle') S.wrap = num(val);
        } else if (key === 'format') {
          fmt = val.split(',').map((f) => f.trim().toLowerCase());
        } else if (key === 'style' && fmt) {
          const f = val.split(','), g = (n, d) => { const k = fmt.indexOf(n); return k >= 0 && k < f.length ? f[k].trim() : d; };
          let an = num(g('alignment', '2'), 2);
          if (v4) an = assLegacyAlign(an);
          S.styles.set(g('name', 'Default'), {
            font: g('fontname', 'Arial'), size: num(g('fontsize', '20'), 20),
            c1: assColor(g('primarycolour', '&H00FFFFFF')), c2: assColor(g('secondarycolour', '&H000000FF')),
            c3: assColor(g('outlinecolour', g('tertiarycolour', '&H00000000'))), c4: assColor(g('backcolour', '&H80000000')),
            bold: num(g('bold', '0')), italic: num(g('italic', '0')) !== 0, under: num(g('underline', '0')) !== 0, strike: num(g('strikeout', '0')) !== 0,
            sx: num(g('scalex', '100'), 100), sy: num(g('scaley', '100'), 100), sp: num(g('spacing', '0')), angle: num(g('angle', '0')),
            bs: num(g('borderstyle', '1'), 1), bord: num(g('outline', '2'), 2), shad: num(g('shadow', '0')), an,
            ml: num(g('marginl', '10')), mr: num(g('marginr', '10')), mv: num(g('marginv', '10')),
          });
        } else if (key === 'dialogue' && fmt) {
          const n = fmt.length, f = val.split(','), head = f.slice(0, n - 1), text = f.slice(n - 1).join(',');
          const g = (name, d) => { const k = fmt.indexOf(name); return k >= 0 && k < n - 1 ? (head[k] || '').trim() : d; };
          const st = g('style', 'Default').replace(/^\*/, '');
          S.events.push({ id: S.events.length, start: assTime(g('start', '0')), end: assTime(g('end', '0')), layer: num(g('layer', '0')),
            style: st, ml: num(g('marginl', '0')), mr: num(g('marginr', '0')), mv: num(g('marginv', '0')), text });
        }
      }
      if (!S.resX && !S.resY) { S.resX = 384; S.resY = 288; }
      else if (!S.resY) S.resY = S.resX === 1280 ? 1024 : Math.round((S.resX * 3) / 4);
      else if (!S.resX) S.resX = S.resY === 1024 ? 1280 : Math.round((S.resY * 4) / 3);
      if (!S.styles.has('Default')) S.styles.set('Default', { font: 'Arial', size: 20, c1: assColor('&H00FFFFFF'), c2: assColor('&H000000FF'), c3: assColor('&H00000000'), c4: assColor('&H80000000'), bold: 0, italic: false, under: false, strike: false, sx: 100, sy: 100, sp: 0, angle: 0, bs: 1, bord: 2, shad: 0, an: 2, ml: 10, mr: 10, mv: 10 });
      S.events.sort((a, b) => a.start - b.start || a.id - b.id);
      return S;
    }
    function assTime(s) {
      const m = /(\d+):(\d+):(\d+)(?:[.:](\d+))?/.exec(s);
      return m ? ((+m[1] * 60 + +m[2]) * 60 + +m[3]) * 1000 + Math.round(+('0.' + (m[4] || '0')) * 1000) : 0;
    }
    // "&HAABBGGRR" (alpha 00 = opaque) → [r, g, b, opacity]
    function assColor(v) {
      v = String(v).trim();
      let n = /^&?h/i.test(v) ? parseInt(v.replace(/^&?h/i, '').replace(/&$/, ''), 16) : parseInt(v, 10);
      if (!Number.isFinite(n)) n = 0xffffff;
      return [n & 255, (n >>> 8) & 255, (n >>> 16) & 255, 1 - ((n >>> 24) & 255) / 255];
    }
    const assLegacyAlign = (a) => (a & 3) + (a & 8 ? 3 : a & 4 ? 6 : 0) || 2;
    const assRgba = (c, a = c[3]) => `rgba(${c[0]},${c[1]},${c[2]},${Math.max(0, Math.min(1, a)).toFixed(3)})`;

    // one event → runs of text with their look, and the line's placement
    function assEvent(S, e) {
      if (e.parsed) return e.parsed;
      const base = S.styles.get(e.style) || S.styles.get('Default');
      const L = { an: base.an, pos: null, move: null, fad: null, frz: base.angle, org: null, runs: [], hasDraw: false };
      let st = { ...base };
      let anSet = false, drawing = false;
      const parts = e.text.split(/(\{[^}]*\})/);
      for (const part of parts) {
        if (!part) continue;
        if (part[0] === '{' && part.endsWith('}')) {
          const re = /\\(\d?[a-z]+)(\([^)]*\)|[^\\]*)/gi;
          let m;
          while ((m = re.exec(part))) {
            const tag = m[1].toLowerCase(), arg = m[2].trim();
            const args = arg.startsWith('(') ? arg.slice(1, -1).split(',').map((x) => x.trim()) : [arg];
            const n = parseFloat(args[0]), ok = Number.isFinite(n);
            if (tag === 'pos' && args.length >= 2 && !L.pos) L.pos = [+args[0], +args[1]];
            else if (tag === 'move' && args.length >= 4 && !L.move) L.move = args.map(Number);
            else if (tag === 'an' && ok && !anSet) { L.an = n; anSet = true; }
            else if (tag === 'a' && ok && !anSet) { L.an = assLegacyAlign(n); anSet = true; }
            else if (tag === 'fad' && args.length >= 2) L.fad = [+args[0], +args[1]];
            else if (tag === 'fade' && args.length >= 7) L.fad = args.map(Number);
            else if ((tag === 'frz' || tag === 'fr') && ok) L.frz = n;
            else if (tag === 'org' && args.length >= 2) L.org = [+args[0], +args[1]];
            else if (tag === 'p') drawing = ok && n > 0;
            else if (tag === 'r') st = { ...(S.styles.get(arg) || base) };
            else if (tag === 'b') st.bold = ok ? n : 0;
            else if (tag === 'i') st.italic = n === 1;
            else if (tag === 'u') st.under = n === 1;
            else if (tag === 's') st.strike = n === 1;
            else if (tag === 'fn') st.font = arg || base.font;
            else if (tag === 'fs' && ok) st.size = /^[+-]/.test(arg) ? st.size * (1 + n / 10) : n;
            else if (tag === 'fscx' && ok) st.sx = n;
            else if (tag === 'fscy' && ok) st.sy = n;
            else if (tag === 'fsp' && ok) st.sp = n;
            else if ((tag === 'bord' || tag === 'xbord' || tag === 'ybord') && ok) st.bord = n;
            else if ((tag === 'shad' || tag === 'xshad' || tag === 'yshad') && ok) st.shad = n;
            else if ((tag === 'c' || tag === '1c') && arg) st.c1 = [...assColor(arg).slice(0, 3), st.c1[3]];
            else if (tag === '3c' && arg) st.c3 = [...assColor(arg).slice(0, 3), st.c3[3]];
            else if (tag === '4c' && arg) st.c4 = [...assColor(arg).slice(0, 3), st.c4[3]];
            else if (/^[1-4]a$|^alpha$/.test(tag) && arg) {
              const a = 1 - (parseInt(arg.replace(/[&h]/gi, ''), 16) & 255) / 255;
              const set = (k) => { st[k] = [...st[k].slice(0, 3), a]; };
              if (tag === 'alpha') ['c1', 'c2', 'c3', 'c4'].forEach(set);
              else set('c' + tag[0]);
            }
          }
          continue;
        }
        if (drawing) { L.hasDraw = true; continue; }
        const text = part.replace(/\\N/g, '\n').replace(/\\n/g, S.wrap === 2 ? '\n' : ' ').replace(/\\h/g, ' ');
        if (text) L.runs.push({ text, st: { ...st } });
      }
      return (e.parsed = L);
    }

    const assStage = (() => { const d = document.createElement('div'); d.id = 'smkv-ass'; return d; })();
    let assKey = '', assAnim = [];
    function renderAss() {
      const A = S.ass;
      const on = A && A.script && S.file && S.sub && S.sub.ass && A.idx === S.sub.idx && A.path === S.file.path;
      if (!assStage.isConnected) { const subs = $('#smkv-subs'); if (subs) subs.after(assStage); }
      if (!on) { if (assKey) { assStage.innerHTML = ''; assKey = ''; } return; }
      const sc = A.script, t = (cur() - S.subDelay) * 1000;
      const act = sc.events.filter((e) => e.start <= t && t < e.end);
      const W = player.clientWidth, H = player.clientHeight;
      const ctl = player.classList.contains('ctl');
      const key = act.map((e) => e.id).join(',') + `|${W}x${H}|${S.subSize}|${S.subPos}|${ctl}`;
      if (key !== assKey) {
        assKey = key;
        assBuild(sc, act, W, H, ctl);
      }
      for (const a of assAnim) a(t); // \fad, \move
    }
    function assBuild(sc, act, W, H, ctl) {
      assStage.innerHTML = '';
      assAnim = [];
      if (!act.length || !W || !H) return;
      // the picture (contain), and the script's PlayRes stretched over it
      const v = S.info && S.info.video, ar = v && v.width && v.height ? v.width / v.height : sc.resX / sc.resY;
      const pw = Math.min(W, H * ar), ph = pw / ar;
      const stage = document.createElement('div');
      stage.style.cssText = `position:absolute;left:${(W - pw) / 2}px;top:${(H - ph) / 2}px;width:${sc.resX}px;height:${sc.resY}px;transform-origin:0 0;transform:scale(${pw / sc.resX},${ph / sc.resY})`;
      assStage.appendChild(stage);
      // the user's raise, and room for the control bar while it shows (as for text subtitles)
      const k = S.subSize / 100, raise = (S.subPos / 100) * sc.resY + (ctl ? Math.max(0, 78 - ((H - ph) / 2)) * (sc.resY / ph) : 0);
      const groups = new Map(); // un-positioned lines of the same placement stack together
      for (const e of act) {
        const L = assEvent(sc, e);
        if (!L.runs.length) continue;
        const base = sc.styles.get(e.style) || sc.styles.get('Default');
        const ml = e.ml || base.ml, mr = e.mr || base.mr, mv = e.mv || base.mv;
        const free = !L.pos && !L.move; // ordinary dialogue: the user's size and position apply
        const el = assLine(L, free ? k : 1, sc.resX - ml - mr);
        el.style.zIndex = String(e.layer);
        const h = ((L.an - 1) % 3), vtc = L.an >= 7 ? 'top' : L.an >= 4 ? 'mid' : 'bot';
        if (free) {
          const gk = `${L.an}|${ml}|${mr}|${mv}`;
          let g = groups.get(gk);
          if (!g) {
            g = document.createElement('div');
            const align = ['flex-start', 'center', 'flex-end'][h];
            g.style.cssText = `position:absolute;left:${ml}px;right:${mr}px;display:flex;align-items:${align};text-align:${['left', 'center', 'right'][h]};` +
              (vtc === 'bot' ? `bottom:${mv + raise}px;flex-direction:column-reverse` : vtc === 'top' ? `top:${mv}px;flex-direction:column` : `top:50%;transform:translateY(-50%);flex-direction:column`);
            groups.set(gk, g);
            stage.appendChild(g);
          }
          g.appendChild(el);
        } else {
          // anchored at a point: a zero-size holder there, the line placed by its alignment
          const hold = document.createElement('div');
          hold.style.cssText = 'position:absolute;width:0;height:0';
          el.style.position = 'absolute';
          el.style.left = '0'; el.style.top = '0';
          el.style.width = 'max-content';
          el.style.transform = `translate(${['0', '-50%', '-100%'][h]},${vtc === 'top' ? '0' : vtc === 'mid' ? '-50%' : '-100%'})`;
          el.style.textAlign = ['left', 'center', 'right'][h];
          hold.appendChild(el);
          stage.appendChild(hold);
          const place = (x, y) => { hold.style.left = x + 'px'; hold.style.top = y + 'px'; };
          if (L.move) {
            const [x1, y1, x2, y2, t1 = 0, t2 = 0] = L.move;
            assAnim.push((t) => {
              const d = t - e.start, a = t2 > t1 ? t1 : 0, b = t2 > t1 ? t2 : e.end - e.start;
              const p = Math.max(0, Math.min(1, b > a ? (d - a) / (b - a) : 1));
              place(x1 + (x2 - x1) * p, y1 + (y2 - y1) * p);
            });
          } else place(L.pos[0], L.pos[1]);
          if (L.frz) {
            hold.style.transformOrigin = '0 0';
            hold.style.transform = `rotate(${-L.frz}deg)`;
          }
        }
        if (L.fad) {
          const f = L.fad;
          assAnim.push((t) => {
            const d = t - e.start, len = e.end - e.start;
            let o = 1;
            if (f.length === 2) { if (f[0] > 0 && d < f[0]) o = d / f[0]; if (f[1] > 0 && d > len - f[1]) o = Math.min(o, (len - d) / f[1]); }
            else {
              const [a1, a2, a3, t1, t2, t3, t4] = f, lerp = (x, y, p) => x + (y - x) * Math.max(0, Math.min(1, p));
              const al = d < t1 ? a1 : d < t2 ? lerp(a1, a2, (d - t1) / (t2 - t1 || 1)) : d < t3 ? a2 : d < t4 ? lerp(a2, a3, (d - t3) / (t4 - t3 || 1)) : a3;
              o = 1 - al / 255;
            }
            el.style.opacity = String(Math.max(0, Math.min(1, o)));
          });
        }
      }
    }
    function assLine(L, k, wrapW) {
      const el = document.createElement('div');
      el.style.cssText = `max-width:${wrapW}px;white-space:pre-wrap;line-height:1.2;overflow-wrap:break-word`;
      const r0 = L.runs[0].st;
      if (r0.sx !== 100 || r0.sy !== 100) el.style.scale = `${r0.sx / 100} ${r0.sy / 100}`;
      for (const r of L.runs) {
        const st = r.st, sp = document.createElement('span');
        const size = st.size * k, bord = st.bord * k, shad = st.shad * k;
        sp.textContent = r.text;
        const css = [
          `font-family:"${st.font.replace(/"/g, '')}",system-ui,sans-serif`, `font-size:${size}px`,
          `font-weight:${st.bold === 1 || st.bold === -1 ? 700 : st.bold > 1 ? st.bold : 400}`,
          `font-style:${st.italic ? 'italic' : 'normal'}`, `color:${assRgba(st.c1)}`,
          `text-decoration:${[st.under && 'underline', st.strike && 'line-through'].filter(Boolean).join(' ') || 'none'}`,
          st.sp ? `letter-spacing:${st.sp * k}px` : '',
        ];
        if (st.bs === 3) css.push(`background:${assRgba(st.c3)}`, `padding:0 ${bord}px`, 'box-decoration-break:clone', '-webkit-box-decoration-break:clone');
        else if (bord > 0) css.push(`-webkit-text-stroke:${bord * 2}px ${assRgba(st.c3)}`, 'paint-order:stroke fill');
        if (shad > 0) css.push(`text-shadow:${shad}px ${shad}px 0 ${assRgba(st.c4)}`);
        sp.style.cssText = css.filter(Boolean).join(';');
        el.appendChild(sp);
      }
      return el;
    }
    async function loadAss() {
      const file = S.file, idx = S.sub.idx;
      toast('Loading subtitles…', 0);
      try {
        const txt = await api('ass', { path: file.path, sub: idx }, { text: true });
        if (S.file !== file || !S.sub || S.sub.idx !== idx) return;
        S.ass = { path: file.path, idx, script: assParse(txt) };
        assKey = '';
        toast(`Subtitles loaded (${S.ass.script.events.length} lines)`, 2000);
      } catch (e) {
        toast('Subtitle error: ' + e.message, 6000);
      }
    }

    function renderSubs(force) {
      const cues = S.cues;
      let key = '', html = '';
      if (cues.length && S.file) {
        const t = cur() - S.subDelay; // ffmpeg already rebases VTT cues to the container start
        // binary search: last cue with start <= t
        let lo = 0, hi = cues.length - 1, idx = -1;
        while (lo <= hi) { const mid = (lo + hi) >> 1; if (cues[mid].start <= t) { idx = mid; lo = mid + 1; } else hi = mid - 1; }
        const active = [];
        for (let i = idx; i >= 0 && i > idx - 30; i--) if (cues[i].end > t) active.unshift(i);
        key = active.join(',');
        html = active.map((i) => `<span>${cues[i].html}</span>`).join('<br>');
      }
      if (force || key !== S.lastCueKey) { S.lastCueKey = key; subsEl.innerHTML = html; }
    }
    (function loop() { renderSubs(false); renderPgs(); renderAss(); if (S.dragging || S.pendingTarget != null) updateTime(); requestAnimationFrame(loop); })();

    function sizeSubs() {
      const h = player.clientHeight;
      subsEl.style.fontSize = Math.max(12, Math.round(h * 0.048 * S.subSize / 100)) + 'px';
    }
    new ResizeObserver(sizeSubs).observe(player);
    updateSubLook(false);

    // ------------------------------------------------------------ https hint
    // On plain http the browser hides WebCodecs, so in-browser playback can't work. The server
    // also speaks https on the same port: offer a one-click switch (the login cookie carries over).
    function drawSecBar() {
      const bar = $('#smkv-secbar');
      const later = +lsGet('secbarLater', 0);
      const show = location.protocol === 'http:' && !window.isSecureContext && BR.me && BR.me.https
        && getSettings().engine !== 'server' && Date.now() > later;
      bar.hidden = !show;
      if (!show) return;
      const url = 'https://' + location.host + location.pathname + location.search + location.hash;
      bar.innerHTML = `<span>🔒</span><div><b>Play original files right in this browser</b>
        <div>Browsers only allow it on a secure page. Switch to https — the first time, the browser may warn: choose <i>Advanced → Proceed</i>,
        or <a href="${esc(new URL('tls', BASE).href)}" target="_blank">install the certificate</a> to skip the warning.</div></div>
        <button data-a="go" class="smkv-primary">Switch to https</button><button data-a="later" title="Hide for 30 days">✕</button>`;
      bar.querySelector('[data-a=go]').onclick = () => { location.href = url; };
      bar.querySelector('[data-a=later]').onclick = () => { lsSet('secbarLater', Date.now() + 30 * 864e5); bar.hidden = true; };
    }

    // ------------------------------------------------------------ watch party
    // One host plays, everyone in the party follows. Chat + floating emoji beside the player.
    const P = { party: null, skew: 0, applying: false, last: null, hostTimer: 0, driftTimer: 0, muted: !!lsGet('partyMute', false), min: false };
    const REACTS = ['😂', '❤️', '👏', '😮', '😢', '🔥', '🎉', '👍'];
    const partyHost = () => !!(P.party && P.party.host === BR.me.user);
    // a viewer may not pause / seek / skip what the party is playing
    function partyLocked(kind) {
      if (!P.party || P.applying || partyHost()) return false;
      if (kind && P.party.kind !== kind) return false;
      if (kind === 'video' && !(S.file && S.file.path === P.party.path)) return false;
      if (kind === 'music' && !(A.cur && A.cur.path === P.party.path)) return false;
      toast(`🎉 ${P.party.host} controls playback in this party`, 1800);
      return true;
    }
    const serverNow = () => Date.now() + P.skew;
    document.body.insertAdjacentHTML('beforeend', '<aside id="smkv-party" hidden></aside><div id="smkv-pnotes"></div><div id="smkv-floats"></div>');

    // --- notices with buttons (invites, requests, reminders…)
    function partyNote(html, buttons, ms = 20000) {
      const box = document.createElement('div');
      box.className = 'smkv-pnote';
      box.innerHTML = `<div>${html}</div><div class="smkv-pnb">${buttons.map((b, i) => `<button data-i="${i}" class="${b.primary ? 'smkv-primary' : ''}">${esc(b.label)}</button>`).join('')}<button data-x title="Dismiss">✕</button></div>`;
      const close = () => box.remove();
      box.querySelectorAll('button[data-i]').forEach((el) => el.onclick = () => { close(); buttons[+el.dataset.i].fn(); });
      box.querySelector('[data-x]').onclick = close;
      $('#smkv-pnotes').appendChild(box);
      if (ms) setTimeout(close, ms);
    }

    async function enterParty(id, password) {
      try {
        let d = await api(`parties/${encodeURIComponent(id)}`);
        if (!d.msgs) { // not a member yet
          try { d = await apiPost(`parties/${encodeURIComponent(id)}/join`, password != null ? { password } : {}); }
          catch (x) {
            if (/password/.test(x.message)) {
              const pw = prompt(`🔒 “${d.title}” has a password${/wrong/.test(x.message) ? ' (that one was wrong)' : ''}:`);
              if (pw != null && pw !== '') return enterParty(id, pw);
              return;
            }
            if (/private/.test(x.message)) {
              if (confirm(`“${d.title}” is private. Ask ${d.host} to let you in?`)) { await apiPost(`parties/${encodeURIComponent(id)}/request`, {}); toast(`Asked ${d.host} — you'll get in when they say yes`, 5000); }
              return;
            }
            throw x;
          }
        }
        setParty(d);
        if (partyHost()) hostTakeOver(); else applyState(d, true);
      } catch (x) { toast(x.message, 5000); }
    }
    function setParty(d) {
      const was = P.party && P.party.id;
      if (d && d.now) P.skew = d.now - Date.now();
      P.party = d;
      if (d) lsSet('partyId', d.id); else lsSet('partyId', null);
      document.body.classList.toggle('smkv-in-party', !!d);
      if (d && !was) P.min = false;
      clearInterval(P.hostTimer); clearInterval(P.driftTimer);
      if (d && partyHost()) P.hostTimer = setInterval(() => hostPush(false), 5000);
      if (d && !partyHost()) P.driftTimer = setInterval(() => applyState(P.last || P.party, false), 4000);
      drawParty();
    }
    async function leaveParty(silent) {
      const d = P.party;
      if (!d) return;
      setParty(null);
      if (!silent) { try { await apiPost(`parties/${encodeURIComponent(d.id)}/leave`, {}); } catch (_) { /* gone */ } }
      if (location.hash.startsWith('#/party')) route();
    }

    // --- host: tell the party what's playing
    function hostState() {
      if ((P.party && P.party.kind === 'music' && A.cur) || (!S.file && A.cur)) {
        if (!A.cur) return null;
        return { kind: 'music', path: A.cur.path, name: [A.cur.title || A.cur.name, A.cur.artist].filter(Boolean).join(' · '), playing: !A.el.paused, pos: aTime() };
      }
      if (!S.file) return null;
      return { kind: 'video', path: S.file.path, name: S.file.name, playing: !media.paused, pos: cur() };
    }
    let lastPushKey = '';
    async function hostPush(force) {
      if (!partyHost()) return;
      const st = hostState();
      if (!st) return;
      const key = `${st.path}|${st.playing}`;
      if (!force && key === lastPushKey && !st.playing) return; // paused and nothing changed
      lastPushKey = key;
      try { await apiPost(`parties/${encodeURIComponent(P.party.id)}/state`, st); if (st.path !== P.party.path) { P.party.path = st.path; P.party.kind = st.kind; P.party.name = st.name; drawParty(); } }
      catch (x) { if (/ended|not found/i.test(x.message)) leaveParty(true); }
    }
    // the host opens what the party is about (or keeps what's already playing)
    function hostTakeOver() {
      const d = P.party;
      if (S.file || A.cur) { hostPush(true); return; }
      if (d.path) applyState(d, true, true);
    }
    const partyEvents = () => {
      ['play', 'pause', 'seeked'].forEach((ev) => { video.addEventListener(ev, () => { if (partyHost() && P.party.kind === 'video') hostPush(true); }); A.el.addEventListener(ev, () => { if (partyHost() && P.party.kind === 'music') hostPush(true); }); });
      video.addEventListener('loadeddata', () => { if (partyHost()) hostPush(true); });
      A.el.addEventListener('loadeddata', () => { if (partyHost() && P.party.kind === 'music') hostPush(true); });
    };
    partyEvents();

    // --- viewer: follow the host
    async function applyState(st, hard, asHost) {
      if (!P.party || !st || !st.path) return;
      if (!asHost && partyHost()) return;
      P.last = st;
      const target = Math.max(0, (st.pos || 0) + (st.playing ? Math.max(0, serverNow() - (st.at || serverNow())) / 1000 : 0));
      P.applying = true;
      try {
        if (st.kind === 'music') {
          if (S.file) closeVideo();
          if (!A.cur || A.cur.path !== st.path) {
            const lib = st.path.split('/')[0];
            let t = null;
            try { const d = await libData(lib); t = d.items.find((x) => x.path === st.path); } catch (_) { /* no access */ }
            if (!t) { toast('Can’t open the song the party is playing', 4000); return; }
            A.queue = [t]; A.idx = 0;
            loadTrack(target, st.playing);
            return;
          }
          if (Math.abs(aTime() - target) > 2.5) { if (A.transcoded) loadTrack(target, st.playing); else A.el.currentTime = target; }
          if (st.playing && A.el.paused) A.el.play().catch(() => partyNote('▶ Tap to start playing with the party', [{ label: '▶ Play', primary: true, fn: () => { P.applying = true; A.el.play().catch(() => {}); P.applying = false; } }], 0));
          if (!st.playing && !A.el.paused) A.el.pause();
        } else {
          if (!S.file || S.file.path !== st.path) {
            if (A.cur && !A.el.paused) A.el.pause();
            await playVideo(st.path, { start: target, autoplay: st.playing });
            return;
          }
          if (!S.info) return;
          if (Math.abs(cur() - target) > 2.5) seekTo(target);
          if (st.playing && media.paused) Promise.resolve(media.play()).catch(() => partyNote('▶ Tap to start playing with the party', [{ label: '▶ Play', primary: true, fn: () => { P.applying = true; Promise.resolve(media.play()).catch(() => {}); P.applying = false; } }], 0));
          if (!st.playing && !media.paused) media.pause();
        }
      } finally { setTimeout(() => { P.applying = false; }, 300); }
    }

    // --- floating emoji over the player
    function floatEmoji(e, from) {
      if (P.muted) return;
      const el = document.createElement('div');
      el.className = 'smkv-float';
      el.innerHTML = `<span>${esc(e)}</span><small>${esc(from)}</small>`;
      el.style.left = (10 + Math.random() * 70) + '%';
      $('#smkv-floats').appendChild(el);
      setTimeout(() => el.remove(), 3200);
    }

    // --- the panel
    function msgHtml(m) {
      if (m.sys) return `<div class="smkv-pm sys">${esc(m.text)}</div>`;
      return `<div class="smkv-pm${m.from === BR.me.user ? ' me' : ''}">${avatarHtml(m.from, 22)}<div><b>${esc(m.from)}</b> ${linkify(m.text)}</div></div>`;
    }
    function drawParty() {
      const el = $('#smkv-party'), d = P.party;
      el.hidden = !d;
      if (!d) { el.innerHTML = ''; return; }
      const host = partyHost();
      el.classList.toggle('min', P.min);
      document.body.classList.toggle('smkv-party-min', P.min);
      if (P.min) {
        el.innerHTML = `<button class="smkv-pmin" title="Open the party">🎉 ${esc(d.title)} · ${d.members.length}</button>`;
        el.querySelector('.smkv-pmin').onclick = () => { P.min = false; drawParty(); };
        return;
      }
      const reqs = host ? (d.requests || []) : [];
      el.innerHTML = `
        <header><div><b>🎉 ${esc(d.title)}</b><div class="smkv-dim2">${d.visibility === 'public' ? '🌐 public' : '🔒 private'}${d.locked ? ' · 🔑 password' : ''} · ${d.live ? (d.playing ? '▶ playing' : '⏸ paused') : '🗓 ' + new Date(d.scheduled * 1000).toLocaleString()}</div></div>
          <button data-a="min" title="Minimise">—</button></header>
        <div class="smkv-pnow">${d.name ? `${d.kind === 'music' ? '🎵' : '🎬'} ${esc(d.name)}` : '<span class="smkv-dim2">Nothing chosen yet</span>'}
          ${host ? '' : `<div class="smkv-dim2">👑 ${esc(d.host)} controls playback${S.file || A.cur ? '' : ' · <a href="#" data-a="sync">▶ open it</a>'}</div>`}
          ${host && !d.live ? '<button class="smkv-primary" data-a="start">🎉 Start the party now</button>' : ''}</div>
        <div class="smkv-pmembers">${d.members.map((m) => `<span class="smkv-pmem${m.online ? ' on' : ''}" title="${esc(m.name)}${m.name === d.host ? ' — host' : ''}">${avatarHtml(m.name, 26, m.online)}${m.name === d.host ? '<i>👑</i>' : ''}${host && m.name !== d.host ? `<button data-kick="${esc(m.name)}" title="Remove ${esc(m.name)}">✕</button>` : ''}</span>`).join('')}
          ${host || d.visibility === 'public' ? '<button data-a="invite" class="smkv-pinv" title="Invite people">＋</button>' : ''}</div>
        ${reqs.length ? `<div class="smkv-preqs">${reqs.map((r) => `<div>${avatarHtml(r.name, 22)} <b>${esc(r.name)}</b> wants to join <button class="smkv-primary" data-ok="${esc(r.name)}">Let in</button><button data-no="${esc(r.name)}">No</button></div>`).join('')}</div>` : ''}
        ${(d.invitedUsers || []).length ? `<div class="smkv-dim2" style="padding:0 12px 6px">Invited: ${d.invitedUsers.map(esc).join(', ')}</div>` : ''}
        <div class="smkv-pmsgs">${P.muted ? '<div class="smkv-pm sys">🔕 Chat muted for you — the party goes on</div>' : (d.msgs || []).map(msgHtml).join('')}</div>
        <div class="smkv-preact">${REACTS.map((e) => `<button data-r="${e}">${e}</button>`).join('')}</div>
        <form class="smkv-psend"><input placeholder="${d.chatOn || host ? 'Say something…' : '🤫 The host turned chat off'}" maxlength="1000" ${d.chatOn || host ? '' : 'disabled'}><button class="smkv-primary" ${d.chatOn || host ? '' : 'disabled'}>➤</button></form>
        <footer>
          <button data-a="mute" title="Hide chat and emoji for yourself">${P.muted ? '🔔 Show chat' : '🔕 Mute chat'}</button>
          ${host ? `<button data-a="settings">⚙ Party</button>` : ''}
          <button data-a="leave">${host ? 'Leave' : '🚪 Leave'}</button>
          ${host ? '<button data-a="end" class="smkv-danger">End</button>' : ''}
        </footer>`;
      const msgs = el.querySelector('.smkv-pmsgs'); msgs.scrollTop = msgs.scrollHeight;
      const id = encodeURIComponent(d.id);
      const act = async (a, body) => { try { const r = await apiPost(`parties/${id}/${a}`, body || {}); if (r && r.msgs) setParty(r); } catch (x) { toast(x.message, 4000); } };
      el.querySelectorAll('[data-a]').forEach((b) => b.onclick = async (e) => {
        e.preventDefault();
        const a = b.dataset.a;
        if (a === 'min') { P.min = true; drawParty(); }
        if (a === 'sync') applyState(P.last || d, true);
        if (a === 'start') { await act('start'); hostTakeOver(); }
        if (a === 'mute') { P.muted = !P.muted; lsSet('partyMute', P.muted); drawParty(); }
        if (a === 'leave') leaveParty();
        if (a === 'end') { if (confirm('End the party for everyone?')) { try { await apiSend('DELETE', `parties/${id}`); } catch (_) { /* gone */ } setParty(null); } }
        if (a === 'invite') invitePeople(d, (users) => act('invite', { users }));
        if (a === 'settings') partySettings(d);
      });
      el.querySelectorAll('[data-kick]').forEach((b) => b.onclick = () => { if (confirm(`Remove ${b.dataset.kick} from the party?`)) act('kick', { user: b.dataset.kick }); });
      el.querySelectorAll('[data-ok]').forEach((b) => b.onclick = () => act('answer', { user: b.dataset.ok, accept: true }));
      el.querySelectorAll('[data-no]').forEach((b) => b.onclick = () => act('answer', { user: b.dataset.no, accept: false }));
      el.querySelectorAll('[data-r]').forEach((b) => b.onclick = () => { floatEmoji(b.dataset.r, BR.me.user); apiPost(`parties/${id}/react`, { emoji: b.dataset.r }).catch((x) => toast(x.message, 3000)); });
      const f = el.querySelector('.smkv-psend');
      f.onsubmit = async (e) => {
        e.preventDefault();
        const inp = f.querySelector('input'), text = inp.value.trim();
        if (!text) return;
        inp.value = '';
        try { await apiPost(`parties/${id}/msg`, { text }); } catch (x) { toast(x.message, 4000); inp.value = text; }
      };
    }
    function invitePeople(d, send) {
      const others = SO.people.filter((p) => p.name !== BR.me.user && !d.members.some((m) => m.name === p.name));
      if (!others.length) return toast('Everyone is already here', 2500);
      detailModal(`<h2>Invite to “${esc(d.title)}”</h2><div class="smkv-share">${others.map((p) => `<label class="smkv-check"><input type="checkbox" value="${esc(p.name)}"> <span class="smkv-dot ${p.online ? 'on' : ''}"></span> ${esc(p.name)}</label>`).join('')}</div>
        <div style="display:flex;justify-content:flex-end;margin-top:12px"><button class="smkv-primary" id="smkv-pinvok">Invite</button></div>`, (root, close) => {
        root.querySelector('#smkv-pinvok').onclick = () => { const u = [...root.querySelectorAll('input:checked')].map((i) => i.value); close(); if (u.length) { send(u); toast(`Invited ${u.join(', ')}`); } };
      });
    }
    function partySettings(d) {
      detailModal(`<h2>⚙ Party settings</h2>
        <form id="smkv-psf" class="smkv-pform">
          <label>Title <input class="smkv-inp" name="title" value="${esc(d.title)}" maxlength="120"></label>
          <label>Who can find it <select class="smkv-inp" name="visibility"><option value="private">🔒 Private — invited people only</option><option value="public" ${d.visibility === 'public' ? 'selected' : ''}>🌐 Public — everyone sees it in Party</option></select></label>
          <label>Password <input class="smkv-inp" name="password" type="password" placeholder="${d.locked ? '•••••• (leave as is) — type to change' : 'none'}" autocomplete="new-password"></label>
          ${d.locked ? '<label class="smkv-check"><input type="checkbox" name="nopw"> Remove the password</label>' : ''}
          <label class="smkv-check"><input type="checkbox" name="chatOn" ${d.chatOn ? 'checked' : ''}> Chat and emoji on (off: only you can write)</label>
          <label>Hand over to <select class="smkv-inp" name="host"><option value="">— keep hosting —</option>${d.members.filter((m) => m.name !== d.host).map((m) => `<option>${esc(m.name)}</option>`).join('')}</select></label>
          <div style="display:flex;justify-content:flex-end"><button class="smkv-primary">Save</button></div>
        </form>`, (root, close) => {
        const f = root.querySelector('#smkv-psf');
        f.onsubmit = async (e) => {
          e.preventDefault();
          const body = { title: f.title.value, visibility: f.visibility.value, chatOn: f.chatOn.checked };
          if (f.password.value) body.password = f.password.value;
          if (f.nopw && f.nopw.checked) body.password = '';
          if (f.host.value) body.host = f.host.value;
          try { const r = await apiPost(`parties/${encodeURIComponent(d.id)}/settings`, body); close(); if (r.msgs) setParty(r); toast('Saved'); } catch (x) { toast(x.message, 4000); }
        };
      });
    }

    // --- new party (now or scheduled) from anything in the libraries
    async function allPlayable() {
      const libs = BR.libs.filter((l) => l.id !== '_legacy');
      const out = [];
      await Promise.all(libs.map(async (l) => {
        try {
          const d = await libData(l.id);
          for (const it of d.items) out.push({ path: it.path, kind: l.type === 'music' ? 'music' : 'video', label: l.type === 'music' ? [it.title || it.name, it.artist].filter(Boolean).join(' · ') : itemLabel(it, d), lib: l.name });
        } catch (_) { /* skip */ }
      }));
      return out;
    }
    async function newPartyDialog(pre = {}) {
      const nowItem = pre.path ? pre : S.file ? { path: S.file.path, kind: 'video', label: S.file.name } : A.cur ? { path: A.cur.path, kind: 'music', label: [A.cur.title || A.cur.name, A.cur.artist].filter(Boolean).join(' · ') } : null;
      let pick = nowItem;
      const dt = new Date(Date.now() + 3600e3); dt.setMinutes(0, 0, 0);
      const local = new Date(dt.getTime() - dt.getTimezoneOffset() * 60e3).toISOString().slice(0, 16);
      detailModal(`<h2>🎉 New party</h2>
        <form id="smkv-npf" class="smkv-pform">
          <label>Title <input class="smkv-inp" name="title" placeholder="${esc(BR.me.user)}'s party" maxlength="120"></label>
          <label>What to watch / listen <input class="smkv-inp" name="q" placeholder="Search movies, episodes, songs…" autocomplete="off"></label>
          <div id="smkv-npick" class="smkv-dim2">${pick ? `Chosen: <b>${esc(pick.label)}</b>` : 'Nothing chosen yet (you can pick later by playing something)'}</div>
          <div id="smkv-nres" class="smkv-nres"></div>
          <label>When <select class="smkv-inp" name="when"><option value="now">Now</option><option value="later">Later…</option></select></label>
          <input class="smkv-inp" type="datetime-local" name="at" value="${local}" hidden>
          <label>Note <input class="smkv-inp" name="note" placeholder="e.g. bring snacks 🍿" maxlength="500"></label>
          <label>Who can find it <select class="smkv-inp" name="visibility"><option value="private">🔒 Private — invited people only</option><option value="public">🌐 Public — everyone sees it</option></select></label>
          <label>Password (optional) <input class="smkv-inp" name="password" type="password" autocomplete="new-password"></label>
          <div><div class="smkv-dim2" style="margin-bottom:4px">Invite</div><div class="smkv-share">${SO.people.filter((p) => p.name !== BR.me.user).map((p) => `<label class="smkv-check"><input type="checkbox" name="inv" value="${esc(p.name)}"> <span class="smkv-dot ${p.online ? 'on' : ''}"></span> ${esc(p.name)}</label>`).join('')}</div></div>
          <div style="display:flex;justify-content:flex-end"><button class="smkv-primary">🎉 Create</button></div>
        </form>`, async (root, close) => {
        const f = root.querySelector('#smkv-npf');
        f.when.onchange = () => { f.at.hidden = f.when.value !== 'later'; };
        let all = null;
        f.q.oninput = async () => {
          const q = f.q.value.trim().toLowerCase();
          const box = root.querySelector('#smkv-nres');
          if (q.length < 2) { box.innerHTML = ''; return; }
          all = all || await allPlayable();
          const words = q.split(/\s+/);
          const hits = all.filter((x) => words.every((w) => (x.label + ' ' + x.path).toLowerCase().includes(w))).slice(0, 30);
          box.innerHTML = hits.length ? hits.map((x, i) => `<div data-i="${i}">${x.kind === 'music' ? '🎵' : '🎬'} ${esc(x.label)} <span class="smkv-dim2">${esc(x.lib)}</span></div>`).join('') : '<div class="smkv-dim2">Nothing found</div>';
          box.querySelectorAll('[data-i]').forEach((el) => el.onclick = () => { pick = hits[+el.dataset.i]; root.querySelector('#smkv-npick').innerHTML = `Chosen: <b>${esc(pick.label)}</b>`; box.innerHTML = ''; f.q.value = ''; });
        };
        f.onsubmit = async (e) => {
          e.preventDefault();
          const later = f.when.value === 'later';
          const body = { title: f.title.value.trim(), visibility: f.visibility.value, password: f.password.value, note: f.note.value,
            invite: [...f.querySelectorAll('input[name=inv]:checked')].map((i) => i.value) };
          if (pick) Object.assign(body, { path: pick.path, kind: pick.kind, name: pick.label });
          if (later) {
            const t = new Date(f.at.value).getTime();
            if (!(t > Date.now() + 60e3)) return toast('Pick a time in the future', 3000);
            body.scheduled = Math.floor(t / 1000);
          } else if (pick && ((S.file && S.file.path === pick.path) || (A.cur && A.cur.path === pick.path))) {
            const st = hostState(); if (st) { body.pos = st.pos; body.playing = st.playing; }
          }
          try {
            const d = await apiPost('parties', body);
            close();
            if (later) { toast(`🗓 Scheduled for ${new Date(body.scheduled * 1000).toLocaleString()}`, 5000); if (location.hash.startsWith('#/party')) route(); return; }
            setParty(d);
            if (pick && !((S.file && S.file.path === pick.path) || (A.cur && A.cur.path === pick.path))) applyState({ path: pick.path, kind: pick.kind, pos: 0, playing: false, at: serverNow() }, true, true);
            else hostPush(true);
            toast('🎉 Party started — invite people with ＋', 5000);
          } catch (x) { toast(x.message, 5000); }
        };
      });
    }

    // --- the Party page
    async function partyView() {
      setToolbar('<button id="smkv-pnew" class="smkv-primary">🎉 New party</button>', null);
      toolbar.querySelector('#smkv-q').style.display = 'none'; $('#smkv-rawbtn').hidden = true;
      $('#smkv-pnew').onclick = () => newPartyDialog();
      const r = await api('parties');
      if (r.now) P.skew = r.now - Date.now();
      const live = r.parties.filter((x) => x.live), soon = r.parties.filter((x) => !x.live);
      const card = (x) => {
        const mine = x.member, when = x.live ? '' : `🗓 ${new Date(x.scheduled * 1000).toLocaleString()}`;
        const btn = mine ? (P.party && P.party.id === x.id ? '<span class="smkv-dim2">You’re here</span>' : `<button class="smkv-primary" data-go="${esc(x.id)}">${x.live ? 'Open' : 'Open'}</button>`)
          : x.kicked ? '<span class="smkv-dim2">Removed by the host</span>'
          : x.invited || x.visibility === 'public' ? `<button class="smkv-primary" data-go="${esc(x.id)}">${x.locked && !x.invited ? '🔑 ' : ''}${x.live ? 'Join' : 'I’m in'}</button>`
          : x.requested ? '<span class="smkv-dim2">Asked to join…</span>' : `<button data-req="${esc(x.id)}">Ask to join</button>`;
        return `<div class="smkv-pcard">
          <div class="smkv-pcl">${avatarHtml(x.host, 34)}<div><b>${esc(x.title)}</b>${x.invited ? ' <span class="smkv-tag">invited</span>' : ''}
            <div class="smkv-dim2">👑 ${esc(x.host)} · ${x.visibility === 'public' ? '🌐 public' : '🔒 private'}${x.locked ? ' · 🔑' : ''} · ${x.members.length} in${when ? ' · ' + when : ''}</div>
            ${x.name ? `<div>${x.kind === 'music' ? '🎵' : '🎬'} ${esc(x.name)}${x.live ? (x.playing ? ' · ▶' : ' · ⏸') : ''}</div>` : ''}
            ${x.note ? `<div class="smkv-dim2">“${esc(x.note)}”</div>` : ''}
            <div class="smkv-pav">${x.members.slice(0, 12).map((m) => avatarHtml(m.name, 20, m.online)).join('')}</div></div></div>
          <div class="smkv-pcb">${btn}</div></div>`;
      };
      view.innerHTML = `<h2 class="smkv-pageh">🎉 Party</h2>
        <div class="smkv-dim2" style="margin:-6px 0 14px">Watch or listen together: the host plays, everyone follows, with chat and emoji. Friends who are watching something have a 🎉 next to their name — ask to join them.</div>
        <h3 class="smkv-h">Live now</h3>${live.length ? live.map(card).join('') : '<div class="smkv-dim2">No party right now — start one!</div>'}
        <h3 class="smkv-h">Coming up</h3>${soon.length ? soon.map(card).join('') : '<div class="smkv-dim2">Nothing scheduled.</div>'}`;
      view.querySelectorAll('[data-go]').forEach((b) => b.onclick = () => enterParty(b.dataset.go).then(() => route()));
      view.querySelectorAll('[data-req]').forEach((b) => b.onclick = async () => { try { await apiPost(`parties/${encodeURIComponent(b.dataset.req)}/request`, {}); toast('Asked — the host will let you in', 4000); route(); } catch (x) { toast(x.message, 4000); } });
    }

    // --- "can I watch with you?" (from the People list)
    async function askToJoin(user) {
      try {
        const r = await apiPost('parties/ask', { user });
        if (r.party) { setParty(r.party); applyState(r.party, true); return; }
        toast(r.requested ? `Asked ${user}'s party — waiting for a yes` : `🎉 Asked ${user} — waiting for a yes`, 5000);
      } catch (x) { toast(x.message, 5000); }
    }

    // --- live events
    function partySocial(es) {
      es.addEventListener('party', (e) => {
        const d = JSON.parse(e.data).party;
        if (!P.party || d.id !== P.party.id) return;
        const wasHost = partyHost();
        setParty(d);
        if (!wasHost && partyHost()) { toast('👑 You are the host now', 4000); hostPush(true); }
      });
      es.addEventListener('party-state', (e) => {
        const st = JSON.parse(e.data);
        if (!P.party || st.id !== P.party.id) return;
        if (st.now) P.skew = st.now - Date.now();
        Object.assign(P.party, { path: st.path, kind: st.kind, name: st.name, playing: st.playing, pos: st.pos, at: st.at });
        applyState(st, true);
        drawParty();
      });
      es.addEventListener('party-msg', (e) => {
        const v = JSON.parse(e.data);
        if (!P.party || v.id !== P.party.id) return;
        if (!(P.party.msgs || []).some((m) => m.seq === v.msg.seq)) (P.party.msgs = P.party.msgs || []).push(v.msg);
        if (P.muted) return;
        const box = $('#smkv-party .smkv-pmsgs');
        if (box) { box.insertAdjacentHTML('beforeend', msgHtml(v.msg)); box.scrollTop = box.scrollHeight; }
        if (P.min && !v.msg.sys && v.msg.from !== BR.me.user) toast(`🎉 ${v.msg.from}: ${v.msg.text}`, 3000);
      });
      es.addEventListener('party-react', (e) => {
        const v = JSON.parse(e.data);
        if (P.party && v.id === P.party.id && v.from !== BR.me.user) floatEmoji(v.emoji, v.from);
      });
      es.addEventListener('parties', () => { if (location.hash.startsWith('#/party')) route(); });
      es.addEventListener('party-notice', (e) => {
        const n = JSON.parse(e.data), x = n.party || {}, t = esc(x.title || '');
        switch (n.kind) {
          case 'invite': partyNote(`🎉 <b>${esc(n.from)}</b> invited you to <b>${t}</b>${x.live ? '' : ` · 🗓 ${new Date(x.scheduled * 1000).toLocaleString()}`}`, [{ label: x.live ? 'Join' : 'Open Party', primary: true, fn: () => (x.live ? enterParty(x.id) : (location.hash = '#/party')) }]); break;
          case 'request': partyNote(`🙋 <b>${esc(n.from)}</b> wants to join <b>${t}</b>`, [{ label: 'Let in', primary: true, fn: () => apiPost(`parties/${encodeURIComponent(x.id)}/answer`, { user: n.from, accept: true }).catch((y) => toast(y.message)) }, { label: 'No', fn: () => apiPost(`parties/${encodeURIComponent(x.id)}/answer`, { user: n.from, accept: false }).catch(() => {}) }], 60000); break;
          case 'accepted': toast(`🎉 ${n.from} let you in — joining`, 4000); enterParty(x.id); break;
          case 'declined': toast(`${n.from} said no this time`, 4000); break;
          case 'ask-declined': toast(`${n.from} wants to watch alone right now`, 4000); break;
          case 'kicked': if (P.party && P.party.id === x.id) setParty(null); toast(`🚫 ${n.from} removed you from the party`, 5000); break;
          case 'ended': if (P.party && P.party.id === x.id) { setParty(null); toast('🎉 The party has ended', 4000); } break;
          case 'reminder': if (!(P.party && P.party.id === x.id)) partyNote(`⏰ <b>${t}</b> is starting${x.name ? ` — ${esc(x.name)}` : ''}`, [{ label: 'Join', primary: true, fn: () => enterParty(x.id) }], 0); break;
          case 'ask': {
            const a = n.activity || {};
            partyNote(`🎉 <b>${esc(n.from)}</b> wants to ${a.kind === 'music' ? 'listen' : 'watch'} with you${a.title ? ` — ${esc(a.title)}` : ''}`, [
              { label: 'Let them join', primary: true, fn: async () => { const st = hostState() || {}; try { const d = await apiPost('parties/ask/answer', { user: n.from, accept: true, pos: st.pos || 0, playing: !!st.playing }); setParty(d); hostPush(true); } catch (y) { toast(y.message, 4000); } } },
              { label: 'No', fn: () => apiPost('parties/ask/answer', { user: n.from, accept: false }).catch(() => {}) }], 60000);
            break;
          }
        }
      });
    }
    // back in after a page refresh
    $('#smkv-vparty').onclick = () => (P.party ? (P.min = false, drawParty()) : newPartyDialog());
    $('#smkv-aparty').onclick = () => (P.party ? (P.min = false, drawParty()) : newPartyDialog());
    // ------------------------------------------------------------ horizontal rows: arrows + fades instead of a scrollbar
    function enhanceRow(row) {
      if (row.dataset.rw || !row.parentNode || !(row.classList.contains('smkv-cast') || row.querySelector('.smkv-card'))) return;
      row.dataset.rw = '1';
      const wrap = document.createElement('div'); wrap.className = 'smkv-rowwrap';
      row.parentNode.insertBefore(wrap, row); wrap.appendChild(row);
      const mk = (cls, txt, dir) => {
        const b = document.createElement('button'); b.type = 'button'; b.className = 'smkv-rowbtn ' + cls;
        b.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="${dir < 0 ? 'M15 5l-7 7 7 7' : 'M9 5l7 7-7 7'}"/></svg>`;
        b.setAttribute('aria-label', dir < 0 ? 'Scroll left' : 'Scroll right');
        b.onclick = (e) => { e.stopPropagation(); row.scrollBy({ left: dir * Math.max(200, row.clientWidth * 0.85), behavior: 'smooth' }); };
        wrap.appendChild(b); return b;
      };
      const l = mk('l', '‹', -1), r = mk('r', '›', 1);
      const bar = document.createElement('div'); bar.className = 'smkv-rowbar'; bar.appendChild(document.createElement('i')); wrap.appendChild(bar);
      const upd = () => {
        const max = row.scrollWidth - row.clientWidth, x = row.scrollLeft;
        const start = x > 4, more = x < max - 4;
        l.classList.toggle('on', start); r.classList.toggle('on', more);
        wrap.classList.toggle('fade-l', start); wrap.classList.toggle('fade-r', more);
        bar.classList.toggle('on', max > 4);
        if (max > 4) { const w = row.clientWidth / row.scrollWidth; bar.firstChild.style.width = (w * 100) + '%'; bar.firstChild.style.left = (x / row.scrollWidth * 100) + '%'; }
        // arrows sit in the middle of the pictures, not of the captions
        const img = row.querySelector('.smkv-poster,.smkv-face');
        if (img) wrap.style.setProperty('--rb-top', (img.offsetTop - row.offsetTop + img.offsetHeight / 2) + 'px');
      };
      row.addEventListener('scroll', upd, { passive: true });
      // the bar: drag the thumb, or click / drag anywhere on it; the wheel over it scrolls sideways
      const barTo = (clientX, grabOff) => {
        const r0 = bar.getBoundingClientRect(), tw = bar.firstChild.offsetWidth;
        const f = (clientX - r0.left - grabOff) / Math.max(1, r0.width - tw);
        row.style.scrollBehavior = 'auto';
        row.scrollLeft = Math.max(0, Math.min(1, f)) * (row.scrollWidth - row.clientWidth);
        row.style.scrollBehavior = '';
      };
      bar.addEventListener('pointerdown', (e) => {
        if (e.button !== 0) return;
        e.preventDefault(); e.stopPropagation();
        const th = bar.firstChild.getBoundingClientRect();
        const off = e.clientX >= th.left && e.clientX <= th.right ? e.clientX - th.left : th.width / 2;
        bar.classList.add('drag'); bar.setPointerCapture(e.pointerId);
        barTo(e.clientX, off);
        const mv = (ev) => barTo(ev.clientX, off);
        const up = () => { bar.classList.remove('drag'); bar.removeEventListener('pointermove', mv); bar.removeEventListener('pointerup', up); bar.removeEventListener('pointercancel', up); };
        bar.addEventListener('pointermove', mv); bar.addEventListener('pointerup', up); bar.addEventListener('pointercancel', up);
      });
      bar.addEventListener('wheel', (e) => { const d = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY; if (!d) return; e.preventDefault(); row.scrollBy({ left: d * 2 }); }, { passive: false });
      // mouse: click-and-drag the row itself (a drag doesn't open the card)
      let drag = null;
      row.addEventListener('pointerdown', (e) => {
        if (e.pointerType !== 'mouse' || e.button !== 0) return;
        drag = { x: e.clientX, left: row.scrollLeft, id: e.pointerId, moved: false };
      });
      row.addEventListener('pointermove', (e) => {
        if (!drag || e.pointerId !== drag.id) return;
        const dx = e.clientX - drag.x;
        if (!drag.moved && Math.abs(dx) < 6) return;
        if (!drag.moved) { drag.moved = true; row.classList.add('grab'); try { row.setPointerCapture(e.pointerId); } catch (_) { /* fine */ } }
        row.scrollLeft = drag.left - dx;
      });
      const endDrag = () => {
        if (!drag) return;
        const moved = drag.moved; drag = null;
        row.classList.remove('grab');
        if (moved) { const stop = (ev) => { ev.stopPropagation(); ev.preventDefault(); }; row.addEventListener('click', stop, { capture: true, once: true }); setTimeout(() => row.removeEventListener('click', stop, { capture: true }), 50); }
      };
      row.addEventListener('pointerup', endDrag); row.addEventListener('pointercancel', endDrag);
      row.addEventListener('dragstart', (e) => e.preventDefault());
      if (window.ResizeObserver) new ResizeObserver(upd).observe(row);
      requestAnimationFrame(upd); setTimeout(upd, 600);
    }
    function enhanceRows(root) { (root.querySelectorAll ? root : document).querySelectorAll('.smkv-row,.smkv-cast').forEach(enhanceRow); }
    new MutationObserver((ms) => {
      for (const m of ms) for (const n of m.addedNodes) {
        if (n.nodeType !== 1) continue;
        if (n.matches('.smkv-row,.smkv-cast')) enhanceRow(n); else if (n.querySelector('.smkv-row,.smkv-cast')) enhanceRows(n);
      }
    }).observe(document.body, { childList: true, subtree: true });
    enhanceRows(document);

    // ------------------------------------------------------------ remote control
    // This page is a device your phone (the Delos app) can drive: open, play/pause, seek, volume…
    // ------------------------------------------------------------ Play on… another device / a TV
    // Your other devices (apps, web pages) and the TVs they see: a TV a PC at home drives ("through
    // the PC") and / or a phone drives ("straight from the server"). A TV reachable both ways is one
    // entry, and you pick the way — never the page. Then this dialog is the remote.
    const PO = { dev: null, state: null, draw: null };
    const poDirect = (d) => d.state && d.state.route === 'direct';
    const poRoute = (d) => poDirect(d) ? 'Straight from the server' : `Through ${(d.state && d.state.via) || 'your computer'} (PC)`;
    const poRouteText = (d) => poDirect(d)
      ? `The TV fetches the film from the server itself; ${(d.state && d.state.via) || 'a phone'} is the remote. Sound the TV can't play is converted on the server; a picture it can't play can't be sent this way.`
      : `${(d.state && d.state.via) || 'The PC'} passes the film on and converts sound and picture the TV can't play (graphics card), using its TV copies. It has to stay on.`;
    const poIcon = (d) => d.kind === 'dlna' ? '📺' : d.kind === 'web' ? '🌐' : /android|ios/i.test(d.platform || '') ? '📱' : '💻';
    function poSub(d) {
      const s = d.state || {};
      const kind = d.kind === 'dlna' ? (poDirect(d) ? `TV · straight from the server (via ${s.via || 'a phone'})` : `TV via ${s.via || 'your computer'} (PC)`) : d.kind === 'web' ? 'Web' : 'App';
      if (s.idle || !s.title) return kind + (s.error ? ' · ' + s.error : ' · idle');
      return `${kind} · ${s.playing ? '▶' : '⏸'} ${s.title}`;
    }
    async function playOn(path, title, queue) {
      let devs = [];
      try { devs = (await api('remote/devices', { self: RM.id })).devices || []; } catch (x) { return toast(x.message); }
      const groups = [], by = {};
      for (const d of devs) {
        const u = d.kind === 'dlna' && d.state && d.state.udn;
        if (!u) groups.push([d]);
        else if (by[u]) by[u].push(d);
        else groups.push(by[u] = [d]);
      }
      groups.forEach((g) => g.sort((a, b) => (poDirect(a) ? 1 : 0) - (poDirect(b) ? 1 : 0)));
      const list = (items, sub) => items.map((x, i) => `<button class="smkv-pon" data-i="${i}"><b>${x.icon} ${esc(x.title)}</b><small>${esc(sub(x))}</small></button>`).join('');
      detailModal(`<h2>📺 Play on…</h2><div class="smkv-dim2" style="margin:4px 0 12px">${esc(title)}</div><div class="smkv-ponlist"></div>`, (root, close) => {
        const box = root.querySelector('.smkv-ponlist');
        const start = async (d) => {
          try {
            await apiPost(`remote/devices/${encodeURIComponent(d.id)}/cmd`, Object.assign({ cmd: 'open', path, from: deviceName() }, queue && queue.length > 1 ? { queue } : {}));
          } catch (x) { return toast(x.message, 5000); }
          PO.dev = d; PO.state = d.state || {};
          poRemote(root, close);
        };
        const pickRoute = (g) => {
          root.querySelector('h2').textContent = `📺 ${g[0].name}: how should it play?`;
          box.innerHTML = list(g.map((d) => ({ icon: poDirect(d) ? '☁' : '💻', title: poRoute(d), d })), (x) => poRouteText(x.d));
          box.querySelectorAll('.smkv-pon').forEach((b) => b.onclick = () => start(g[+b.dataset.i]));
        };
        const tvLink = `<div class="smkv-dim2" style="margin-top:8px">${TVB.on ? '' : 'TVs on this computer\'s network, straight from this browser: '}<a href="#" id="smkv-tvbset" style="color:#7cc4ff">📺 ${TVB.on ? 'TVs through Delos Bridge' : 'set up'}</a></div>`;
        if (!groups.length) {
          box.innerHTML = '<p class="smkv-dim2">No other device is online. Open Delos on your PC, phone or TV, signed in as you. TVs show up while Delos on a computer at home runs its DLNA server, while the Android app is open on the TV\'s Wi-Fi, or through Delos Bridge on this computer.</p>' + tvLink;
        } else {
          box.innerHTML = list(groups.map((g) => ({ icon: poIcon(g[0]), title: g[0].name, g })), (x) => x.g.length > 1 ? `${x.g.length} ways: ${x.g.map(poRoute).join(' · ')}` : poSub(x.g[0])) + tvLink;
          box.querySelectorAll('.smkv-pon').forEach((b) => b.onclick = () => { const g = groups[+b.dataset.i]; g.length > 1 ? pickRoute(g) : start(g[0]); });
        }
        box.querySelector('#smkv-tvbset').onclick = (e) => { e.preventDefault(); tvbDialog(); };
      });
    }
    // the remote, in the same dialog: follows the device's state (remote-state events)
    function poRemote(root, close) {
      const d = PO.dev;
      const send = (cmd, args = {}) => apiPost(`remote/devices/${encodeURIComponent(d.id)}/cmd`, Object.assign({ cmd, from: deviceName() }, args)).catch((x) => toast(x.message, 4000));
      root.querySelector('h2').textContent = `${poIcon(d)} ${d.name}`;
      const box = root.querySelector('.smkv-ponlist');
      PO.draw = () => {
        if (!box.isConnected || !root.classList.contains('show') || PO.dev !== d) { PO.draw = null; return; }
        const s = PO.state || {};
        const pos = (s.pos || 0) + (s.playing && PO.at ? (Date.now() - PO.at) / 1000 : 0);
        box.innerHTML = `<div class="smkv-dim2" style="margin-bottom:8px">${esc(d.kind === 'dlna' ? poRoute(d) : poSub(d))}</div>
          <div><b>${esc(s.idle || !s.title ? (s.error || 'Starting…') : s.title)}</b>${s.sub ? `<div class="smkv-dim2">${esc(s.sub)}</div>` : ''}</div>
          ${s.dur ? `<div class="smkv-dim2" style="margin:6px 0">${fmtTime(Math.min(pos, s.dur))} / ${fmtTime(s.dur)}</div>` : ''}
          <div class="smkv-ponctl"><button data-c="seekBy" data-by="-30">⏪ 30</button><button data-c="toggle">${s.playing ? '⏸ Pause' : '▶ Play'}</button><button data-c="seekBy" data-by="30">30 ⏩</button><button data-c="stop">⏹ Stop</button>${s.kind === 'music' && s.prev ? '<button data-c="previous">⏮</button>' : ''}${s.next ? `<button data-c="${s.kind === 'music' ? 'next' : 'nextEp'}">⏭ ${esc(s.next)}</button>` : ''}</div>`;
        box.querySelectorAll('[data-c]').forEach((b) => b.onclick = () => send(b.dataset.c, b.dataset.by ? { by: +b.dataset.by } : {}));
      };
      PO.at = Date.now();
      PO.draw();
      clearInterval(PO.tick);
      PO.tick = setInterval(() => { if (PO.draw) PO.draw(); else clearInterval(PO.tick); }, 1000);
    }
    function poState(e) {
      try {
        const x = JSON.parse(e.data);
        if (!PO.dev || x.id !== PO.dev.id) return;
        PO.state = x.state || {}; PO.at = Date.now();
        if (PO.draw) PO.draw();
      } catch (_) {}
    }

    const RM = { id: lsGet('deviceId', null), timer: 0, last: 0 };
    if (!RM.id) { RM.id = 'w' + Math.random().toString(36).slice(2, 12); lsSet('deviceId', RM.id); }
    function deviceName() {
      const ua = navigator.userAgent;
      const b = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Browser';
      const os = /Web0S|webOS/i.test(ua) ? 'LG TV' : /Tizen/i.test(ua) ? 'Samsung TV' : /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iOS' : /Windows/.test(ua) ? 'Windows' : /Mac OS X/.test(ua) ? 'Mac' : /Linux/.test(ua) ? 'Linux' : '';
      return lsGet('deviceName', '') || `${b}${os ? ' on ' + os : ''}`;
    }
    function remoteState() {
      let a = myActivity();
      if (!a && A.cur) a = { kind: 'music', path: A.cur.path, title: A.cur.title || A.cur.name, sub: [A.cur.artist, A.cur.album].filter(Boolean).join(' — '),
        image: A.cur.cover ? 'cover:' + A.cur.cover : '', pos: Math.round(aTime()), dur: Math.round(A.cur.duration || 0) };
      if (!a) return { idle: true };
      if (S.file && S.info) {
        const n = BR.ctx && BR.ctx.next;
        Object.assign(a, {
          audios: [...selAudio.options].map((o) => o.textContent), audioSel: S.audio || 0,
          subs: [...selSub.options].filter((o) => o.value !== '').map((o) => o.textContent), subSel: S.sub ? S.sub.idx : -1,
          subDelay: Math.round(S.subDelay * 10) / 10, fs: !!document.fullscreenElement,
          next: n ? `S${n.season}E${n.episode}${n.episodeTitle ? ' · ' + n.episodeTitle : ''}` : null,
        });
      } else if (A.cur) a.queue = A.queue.length > 1;
      return Object.assign({}, a, { playing: S.file ? !media.paused : !A.el.paused, volume: Math.round(((S.file ? video.volume : A.el.volume) || 0) * 100) });
    }
    function remoteHello(withState) {
      const body = { id: RM.id, name: deviceName(), platform: navigator.platform || '', kind: 'web' };
      if (withState) body.state = remoteState();
      apiPost('remote/hello', body).catch(() => {});
    }
    // state goes out at most once a second, and on every play / pause / seek / new file
    function remoteChanged() {
      const now = Date.now();
      clearTimeout(RM.timer);
      if (now - RM.last > 1000) { RM.last = now; remoteHello(true); } else RM.timer = setTimeout(() => remoteChanged(), 1000 - (now - RM.last));
    }
    document.addEventListener('fullscreenchange', () => remoteChanged());
    ['play', 'pause', 'seeked', 'loadeddata', 'volumechange'].forEach((ev) => { video.addEventListener(ev, remoteChanged); A.el.addEventListener(ev, remoteChanged); });
    setInterval(() => remoteHello(true), 30000);
    window.addEventListener('pagehide', () => { try { navigator.sendBeacon && navigator.sendBeacon(new URL('api/remote/bye', BASE), new Blob([JSON.stringify({ id: RM.id })], { type: 'application/json' })); } catch (_) { /* gone */ } });
    // what an admin's command looks like on this screen (they always show: nothing happens unexplained)
    const ADMIN_SAYS = { toggle: '⏯ Play / pause', play: '▶ Played', pause: '⏸ Paused', seek: '⏩ Moved', seekBy: '⏩ Moved', stop: '⏹ Stopped',
      next: '⏭ Next', previous: '⏮ Previous', volume: '🔉 Volume set', fullscreen: '⛶ Full screen', audio: '🎧 Audio changed', subs: '💬 Subtitles changed',
      subDelay: '💬 Subtitle timing changed', nextEp: '⏭ Next episode', home: '🏠 Closed the player', open: '▶ Opened' };
    async function remoteCmd(c) {
      const vid = !!S.file;
      if (c.admin) {
        if (c.cmd === 'toast') {
          const m = String(c.message || '');
          return toast(`📣 ${c.admin}: ${m}`, Math.min(20000, 6000 + m.length * 60));
        }
        toast(`🛡 ${ADMIN_SAYS[c.cmd] || c.cmd} by ${c.admin} (admin)${c.cmd === 'volume' ? ' — ' + (+c.volume || 0) + '%' : ''}`, 4000);
      }
      switch (c.cmd) {
        case 'open': {
          const lib = String(c.path || '').split('/')[0];
          if (libType(lib) === 'music') {
            const d = await libData(lib), t = d.items.find((x) => x.path === c.path);
            if (!t) return toast('Remote: song not found', 3000);
            if (S.file) closeVideo();
            let q = [t];
            if (Array.isArray(c.queue) && c.queue.length > 1) { // a list, from that song on
              const all = await libData('_all').catch(() => d), by = new Map(all.items.map((x) => [x.path, x]));
              const l = c.queue.map((p) => by.get(p)).filter(Boolean);
              if (l.some((x) => x.path === t.path)) q = l;
            }
            A.queue = q; A.idx = Math.max(0, q.findIndex((x) => x.path === t.path)); loadTrack(+c.pos || 0, true);
          } else {
            if (A.cur && !A.el.paused) A.el.pause();
            await playVideo(c.path, c.pos != null ? { start: +c.pos } : {});
          }
          if (!c.admin) toast(`📱 ${c.from || 'Remote'}: playing here`, 2500);
          break;
        }
        case 'toggle': vid ? togglePlay() : aToggle(); break;
        case 'play': if (vid ? media.paused : A.el.paused) (vid ? togglePlay() : aToggle()); break;
        case 'pause': if (!(vid ? media.paused : A.el.paused)) (vid ? togglePlay() : aToggle()); break;
        case 'seek': vid ? seekTo(+c.pos || 0) : aSeek(+c.pos || 0); break;
        case 'seekBy': vid ? seekBy(+c.by || 0) : aSeek(aTime() + (+c.by || 0)); break;
        case 'stop': if (vid) closeVideo(); else if (A.cur) A.el.pause(); break;
        case 'next': if (!vid) aNext(true); break;
        case 'previous': if (!vid) aPrev(); break;
        case 'volume': { const v = Math.max(0, Math.min(100, +c.volume || 0)) / 100; if (vid) setVolume(v); else { A.el.volume = v; $('#smkv-avol').value = String(v); } break; }
        case 'fullscreen': try { if (document.fullscreenElement) await document.exitFullscreen(); else await (vid ? player : document.documentElement).requestFullscreen(); } catch (_) { toast('Full screen needs one click on this screen first (browser rule)', 4000); } break;
        case 'audio': if (vid && S.info && +c.index >= 0 && +c.index < selAudio.options.length) { selAudio.value = String(+c.index); selAudio.onchange(); toast('Audio: ' + selAudio.selectedOptions[0].textContent, 2000); } break;
        case 'subs': if (vid && S.info) { const v = +c.index >= 0 && S.info.subs[+c.index] ? String(+c.index) : ''; selSub.value = v; await setSub(v); toast(v === '' ? 'Subtitles off' : 'Subtitles: ' + selSub.selectedOptions[0].textContent, 2000); } break;
        case 'subDelay': if (vid) { S.subDelay = c.by == null ? 0 : S.subDelay + (+c.by || 0); updateSubDelay(); toast(`Subtitle delay ${(S.subDelay > 0 ? '+' : '') + S.subDelay.toFixed(1)}s`, 1500); } break;
        case 'nextEp': if (vid && BR.ctx && BR.ctx.next) await playVideo(BR.ctx.next.path); break;
        case 'home': if (vid) closeVideo(); location.hash = '#/'; break;
      }
      remoteChanged();
    }

    // ------------------------------------------------------------ TVs through Delos Bridge (no PC, no phone)
    // A page can't speak UPnP, so Delos Bridge (the same small program as for Discord) finds the TVs
    // on this computer's network and passes our commands on. Like the phone (direct_cast.dart): each
    // TV is a device of the account ("straight from the server, via <this browser>"), the TV fetches
    // the file from the server itself with a TV token, commands come back through the server, and a
    // TV still playing one of our TV-token URLs is taken back when the page opens again.
    const TVB = { on: !!lsGet('tvBridge', false), tvs: [], now: {}, sent: {}, tick: 0, err: null, adopting: {} };
    const TVB_AUDIO = [['dts', 'DTS'], ['truehd', 'TrueHD / Atmos'], ['eac3', 'E-AC3'], ['flac', 'FLAC'], ['opus', 'Opus']];
    const TVB_VIDEO = [['h264_10bit', 'H.264 10-bit'], ['hevc', 'HEVC'], ['av1', 'AV1'], ['vp9', 'VP9'], ['vc1', 'VC-1'], ['mpeg2', 'MPEG-2'], ['mpeg4', 'Xvid / DivX'], ['wmv', 'WMV'], ['old', 'Other old']];
    const tvbBadAudio = () => lsGet('tvBadAudio', ['dts', 'truehd']);
    const tvbBadVideo = () => lsGet('tvBadVideo', ['h264_10bit', 'mpeg4', 'wmv', 'old']);
    function tvbHash(s) { let h = 0x811c9dc5; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 0x01000193) >>> 0; } return h.toString(36); }
    function tvbDev(udn) { return 'tvb-' + tvbHash(RM.id + '|' + udn); }
    function tvbOwns(id) { return TVB.on && TVB.tvs.some((t) => tvbDev(t.id) === id); }
    // the kind of a video codec, as in the apps (app/lib/dlna/video_conv.dart)
    function tvbVideoKind(v) {
      const c = String(v.codec || '').toLowerCase(), ten = /(p010|1[02]le|1[02]be)/.test(v.pixFmt || '') || /main ?10|high ?10|\b(10|12)\b/i.test(v.profile || '');
      if (c === 'h264') return ten ? 'h264_10bit' : '';
      if (['hevc', 'av1', 'vp9', 'vc1'].includes(c)) return c;
      if (c === 'mpeg2video' || c === 'mpeg1video') return 'mpeg2';
      if (/^(mpeg4|msmpeg4v[123])$/.test(c)) return 'mpeg4';
      if (/^wmv[123]$/.test(c)) return 'wmv';
      if (/^(flv1|h263|rv[1-4]0|theora|vp6f?|vp8|cinepak|svq3)$/.test(c)) return 'old';
      return '';
    }
    async function tvbCall(path, body) {
      const r = await fetch(DB.url + '/v1/' + path, body === undefined ? { cache: 'no-store' }
        : { method: 'POST', body: JSON.stringify(body), headers: { 'Content-Type': 'text/plain' }, cache: 'no-store' });
      const j = await r.json().catch(() => ({}));
      if (j.app !== 'delos-bridge') throw new Error("Delos Bridge isn't running on this computer");
      if (!r.ok) throw new Error(j.error || (r.status === 403 ? "This site isn't connected to Delos Bridge yet" : 'Delos Bridge: ' + r.status));
      return j;
    }
    function tvbHello(t, state) { apiPost('remote/hello', { id: tvbDev(t.id), name: t.name, platform: 'tv', kind: 'dlna', state }).catch(() => {}); }
    async function tvbTick() {
      if (!TVB.on || guest()) return;
      TVB.tick++;
      if (TVB.tick % 30 === 1) {
        try { TVB.tvs = (await tvbCall('tvs' + (TVB.tick === 1 ? '?search=1' : ''))).tvs || []; TVB.err = null; }
        catch (x) { TVB.err = x.message; TVB.tvs = []; }
        TVB.sent = {};
        if (TVB.draw) TVB.draw();
      }
      for (const t of TVB.tvs) if (TVB.now[tvbDev(t.id)] || TVB.tick % 5 === 1) tvbReport(t);
    }
    setInterval(tvbTick, 2000);
    // what a TV this page drives plays, for Discord and friends ("📺 on LG C6")
    function tvbActivity() {
      for (const t of TVB.tvs) {
        const c = TVB.now[tvbDev(t.id)];
        if (c && c.active) return { kind: c.kind === 'music' ? 'music' : 'video', path: c.path, title: c.title, sub: [c.sub, '📺 ' + t.name].filter(Boolean).join(' · '),
          image: c.image || '', pos: Math.round(c.pos || 0), dur: Math.round(c.dur || 0), playing: !!c.playing };
      }
      return null;
    }
    async function tvbItem(path) {
      const lib = String(path).split('/')[0], out = { title: String(path).split('/').pop(), sub: '', kind: 'video', dur: 0, image: '' };
      try {
        const d = await libData(lib), t = d.items.find((x) => x.path === path);
        if (!t) return out;
        out.dur = +t.duration || 0;
        if (libType(lib) === 'music') {
          out.kind = 'music'; out.title = t.title || t.name; out.sub = [t.albumArtist, t.album].filter(Boolean).join(' — ');
          const k = albumKey(t);
          out.album = d.items.filter((x) => albumKey(x) === k).sort(trackSort).map((x) => x.path);
        } else {
          out.kind = t.show && t.episode ? 'episode' : 'movie'; out.title = itemLabel(t, d);
          if (out.kind === 'episode') { // the one after it, for ⏭ on the remote
            let n = null;
            for (const x of d.items) {
              if (x.show !== t.show || !x.episode || !(x.season > t.season || (x.season === t.season && x.episode > t.episode))) continue;
              if (!n || x.season < n.season || (x.season === n.season && x.episode < n.episode)) n = x;
            }
            if (n) out.next = { path: n.path, label: `S${String(n.season).padStart(2, '0')}E${String(n.episode).padStart(2, '0')}${n.episodeTitle ? ' · ' + n.episodeTitle : ''}` };
          }
          const m = t.movieId && d.movies ? d.movies[t.movieId] : null, sh = t.show && d.shows ? d.shows[t.show] : null;
          if (m && m.year) out.sub = String(m.year);
          const img = (sh && sh.poster) || (m && m.poster) || '';
          if (/^https:\/\//.test(img)) out.image = img;
        }
      } catch (_) { /* the file name will do */ }
      return out;
    }
    async function tvbReport(t, force) {
      const id = tvbDev(t.id);
      let st;
      try { st = await tvbCall('tv', { id: t.id, action: 'state' }); } catch (_) { return; }
      let c = TVB.now[id];
      if (!c && (st.state === 'PLAYING' || st.state === 'PAUSED_PLAYBACK')) c = tvbAdopt(t, st);
      if (c && c.queue) {
        if (st.qi == null) c.queue = null; // the bridge's list is done
        else if (st.qi !== c.qi && c.queue[st.qi]) { // the bridge moved on to another song
          const x = c.queue[st.qi];
          Object.assign(c, { qi: st.qi, uri: x.uri, path: x.path, title: x.title, sub: x.sub, dur: x.dur, starting: false, lastPos: 0 });
          heartbeat(true);
        }
      }
      const route = { via: deviceName(), route: 'direct', udn: t.id };
      let s;
      if (c && (!st.uri || st.uri === c.uri || st.state === 'TRANSITIONING') && st.state !== 'NO_MEDIA_PRESENT' && !(st.state === 'STOPPED' && !c.starting)) {
        const pos = c.offset + (st.pos || 0), dur = c.dur || st.duration || 0;
        s = Object.assign({ kind: c.kind === 'music' ? 'music' : 'video', path: c.path, title: c.title, sub: c.sub, pos: Math.round(pos), dur: Math.round(dur),
          playing: st.state === 'PLAYING', volume: st.volume < 0 ? 100 : st.volume }, route, c.audios.length > 1 ? { audios: c.audios, audioSel: c.audio } : {});
        if (c.queue) { const n = c.queue[c.qi + 1]; if (n) s.next = n.title; if (c.qi > 0) s.prev = true; }
        else if (c.next) s.next = c.next.label;
        if (st.state === 'PLAYING') c.starting = false;
        if (st.pos > 0) c.lastPos = pos;
        const was = c.active && c.playing;
        Object.assign(c, { active: true, playing: st.state === 'PLAYING', pos });
        if (was !== c.playing) heartbeat(true); // Discord / friends follow play / pause on the TV
        if (c.kind !== 'music' && st.pos > 0 && Date.now() - c.saved > 30000) { c.saved = Date.now(); pushProgress({ path: c.path, pos, duration: dur || undefined }); }
      } else {
        if (c && c.active) { c.active = false; heartbeat(true); }
        if (c && !c.starting && st.state === 'STOPPED') {
          if (c.kind !== 'music' && c.dur > 0 && c.lastPos > c.dur - 90) pushProgress({ path: c.path, pos: c.dur, duration: c.dur, done: true });
          delete TVB.now[id];
        }
        s = Object.assign({ idle: true }, route, st.volume >= 0 ? { volume: st.volume } : {});
      }
      const key = [s.path, s.playing, s.volume, s.idle, s.audioSel, route.via, s.next].join('|'), last = TVB.sent[id], pos = s.pos || 0;
      const expect = last ? last.pos + (s.playing ? (Date.now() - last.at) / 1000 : 0) : 0;
      if (!force && last && last.key === key && Math.abs(pos - expect) <= 4 && Date.now() - last.at < 25000) return;
      TVB.sent[id] = { key, at: Date.now(), pos };
      tvbHello(t, s);
    }
    // a TV still playing a TV-token URL of this server (sent from here before the page was closed)
    function tvbAdopt(t, st) {
      let u;
      try { u = new URL(st.uri); } catch (_) { return null; }
      // ours: this server's address (the TV may have been given it over plain http — tvBase), or the TV address set
      const ours = [new URL(BASE).host, location.host, lsGet('tvHost', '')].filter(Boolean);
      if (!ours.includes(u.host) || !u.searchParams.get('tvt') || !u.searchParams.get('path')) return null;
      const id = tvbDev(t.id), path = u.searchParams.get('path'), live = u.pathname.endsWith('/stream');
      const c = TVB.now[id] = { uri: st.uri, path, title: path.split('/').pop(), sub: '', kind: 'video', dur: st.duration || 0, audios: [], audio: +u.searchParams.get('audio') || 0,
        live, offset: live ? +u.searchParams.get('start') || 0 : 0, starting: false, lastPos: 0, saved: Date.now() };
      if (!TVB.adopting[id]) {
        TVB.adopting[id] = true;
        tvbItem(path).then((x) => { if (TVB.now[id] === c) Object.assign(c, { title: x.title, sub: x.sub, kind: x.kind, image: x.image, dur: x.dur || c.dur }); delete TVB.sent[id]; }).finally(() => delete TVB.adopting[id]);
      }
      return c;
    }
    const tvbX = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
    function tvbDidl(title, kind, uri, mime, live, dur) {
      const cls = kind === 'music' ? 'object.item.audioItem.musicTrack' : kind === 'movie' ? 'object.item.videoItem.movie' : 'object.item.videoItem';
      const feat = live ? 'DLNA.ORG_OP=00;DLNA.ORG_CI=1;DLNA.ORG_FLAGS=01700000000000000000000000000000' : 'DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000';
      const d = Math.round(dur || 0), hms = `${Math.floor(d / 3600)}:${String(Math.floor(d / 60) % 60).padStart(2, '0')}:${String(d % 60).padStart(2, '0')}.000`;
      return '<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns:dlna="urn:schemas-dlna-org:metadata-1-0/">'
        + `<item id="delos" parentID="0" restricted="1"><dc:title>${tvbX(title)}</dc:title><upnp:class>${cls}</upnp:class>`
        + `<res protocolInfo="http-get:*:${mime}:${feat}"${!live && d > 0 ? ` duration="${hms}"` : ''}>${tvbX(uri)}</res></item></DIDL-Lite>`;
    }
    // where the TV fetches from: the server's TV address when it gives one (plain http — many TVs can't open
    // https links: "716 Resource not found"), else this site's
    function tvbBase(tok) {
      if (!tok || !tok.base) return BASE;
      try { lsSet('tvHost', new URL(tok.base).host); } catch (_) {}
      return tok.base.endsWith('/') ? tok.base : tok.base + '/';
    }
    const TVB_MIME = { mkv: 'video/x-matroska', mp4: 'video/mp4', m4v: 'video/mp4', mov: 'video/quicktime', avi: 'video/x-msvideo', webm: 'video/webm', ts: 'video/mp2t', m2ts: 'video/mp2t',
      wmv: 'video/x-ms-wmv', mpg: 'video/mpeg', mpeg: 'video/mpeg', flac: 'audio/flac', mp3: 'audio/mpeg', m4a: 'audio/mp4', aac: 'audio/aac', ogg: 'audio/ogg', opus: 'audio/ogg', wav: 'audio/wav' };
    async function tvbOpen(t, path, pos, audio, queue) {
      const x = await tvbItem(path);
      if (x.kind === 'music') return tvbOpenSongs(t, path, Array.isArray(queue) && queue.includes(path) ? queue : x.album || [path]);
      const info = x.kind === 'music' ? null : await api('probe', { path }).catch(() => null);
      const v = info && info.video, vk = v ? tvbVideoKind(v) : '';
      if (vk && tvbBadVideo().includes(vk)) throw new Error(`The TV can't play this file's picture (${(TVB_VIDEO.find((k) => k[0] === vk) || [vk, vk])[1]}) — play it through a PC at home (Delos on the PC converts it)`);
      const tracks = (info && info.audio) || [];
      let def = tracks.findIndex((a) => a.default); if (def < 0) def = 0;
      const idx = Math.max(0, Math.min(audio != null ? audio : def, Math.max(0, tracks.length - 1)));
      const bad = tvbBadAudio(), isBad = (c) => { c = String(c || '').toLowerCase(); return bad.some((b) => c === b || (b === 'truehd' && c === 'mlp') || (b === 'dts' && c === 'dca')); };
      const conv = x.kind !== 'music' && tracks.length > 0 && (idx !== def || tracks.some((a) => isBad(a.codec)));
      const tok = await apiPost('tvtoken', { path });
      if (conv && tok.convert === false) throw new Error("This file's sound needs converting for the TV, and the server doesn't do that for TVs — play it through a PC at home");
      let start = pos;
      if (start == null || start < 0) { const p = await api('progress', { path }).catch(() => null); start = (p && p.pos) || 0; }
      const q = new URLSearchParams({ path, tvt: tok.token });
      const tvb = tvbBase(tok);
      let uri, mime;
      if (conv) {
        Object.entries({ v: 'copy', fmt: 'mkv', audio: String(idx), aall: '1', abad: bad.join(','), start: String(start > 5 ? start : 0), acodec: 'ac3' }).forEach(([k, val]) => q.set(k, val));
        uri = new URL('api/stream?' + q, tvb).href; mime = 'video/x-matroska';
      } else {
        uri = new URL('api/raw?' + q, tvb).href; mime = TVB_MIME[(path.split('.').pop() || '').toLowerCase()] || 'video/x-matroska';
      }
      const id = tvbDev(t.id);
      TVB.now[id] = { uri, path, title: x.title, sub: x.sub, kind: x.kind, image: x.image, dur: x.dur || (info && info.duration) || 0, audios: tracks.map((a, i) => a.title || a.language || 'Track ' + (i + 1)),
        audio: idx, live: conv, offset: conv && start > 5 ? start : 0, starting: true, lastPos: start, saved: Date.now(), next: x.next || null };
      await tvbCall('tv', { id: t.id, action: 'play', uri, meta: tvbDidl(x.title, x.kind, uri, mime, conv, x.dur) });
      if (!conv && start > 5) {
        for (let i = 0; i < 30; i++) {
          await new Promise((r) => setTimeout(r, 500));
          try { if ((await tvbCall('tv', { id: t.id, action: 'state' })).state === 'PLAYING') { await tvbCall('tv', { id: t.id, action: 'seek', pos: start }); break; } } catch (_) { /* not yet */ }
        }
      }
    }
    // songs: the whole list goes to the bridge (a TV token each), which plays it through by itself
    async function tvbOpenSongs(t, path, paths) {
      paths = paths.slice(Math.max(0, paths.indexOf(path) - 100)).slice(0, 500);
      const tok = await apiPost('tvtoken', { paths });
      const d = await libData('_all').catch(() => ({ items: [] })), by = new Map(d.items.map((x) => [x.path, x]));
      const queue = [];
      for (const p of paths) {
        const it = by.get(p), tk = tok.tokens && tok.tokens[p];
        if (!tk) continue;
        const uri = new URL('api/raw?' + new URLSearchParams({ path: p, tvt: tk }), tvbBase(tok)).href;
        const title = (it && (it.title || it.name)) || p.split('/').pop(), dur = (it && +it.duration) || 0;
        queue.push({ path: p, uri, title, sub: it ? [it.albumArtist || it.artist, it.album].filter(Boolean).join(' — ') : '', dur,
          meta: tvbDidl(title, 'music', uri, TVB_MIME[(p.split('.').pop() || '').toLowerCase()] || 'audio/mpeg', false, dur) });
      }
      const qi = queue.findIndex((x) => x.path === path);
      if (qi < 0) throw new Error("Can't open that song");
      const x = queue[qi], id = tvbDev(t.id);
      TVB.now[id] = { uri: x.uri, path, title: x.title, sub: x.sub, kind: 'music', image: '', dur: x.dur, audios: [], audio: 0, live: false, offset: 0,
        starting: true, lastPos: 0, saved: Date.now(), queue: queue.length > 1 ? queue : null, qi };
      await tvbCall('tv', queue.length > 1 ? { id: t.id, action: 'play', uri: x.uri, meta: x.meta, queue: queue.map((q) => ({ uri: q.uri, meta: q.meta })), index: qi } // uri: an older bridge plays this one
        : { id: t.id, action: 'play', uri: x.uri, meta: x.meta });
    }
    // a remote command for a TV this page drives
    async function tvbHandle(c) {
      const t = TVB.tvs.find((x) => tvbDev(x.id) === c.to);
      if (!t) return;
      const cur = TVB.now[c.to], call = (action, more) => tvbCall('tv', Object.assign({ id: t.id, action }, more || {}));
      try {
        switch (c.cmd) {
          case 'open': await tvbOpen(t, String(c.path || ''), c.pos != null ? +c.pos : -1, undefined, c.queue); break;
          case 'next': case 'previous': // songs: the bridge's list
            if (cur && cur.queue) await call(c.cmd === 'next' ? 'next' : 'prev');
            else if (cur && c.cmd === 'next' && cur.next) await tvbOpen(t, cur.next.path, 0);
            break;
          case 'nextEp': if (cur && cur.next) await tvbOpen(t, cur.next.path, 0); else if (cur && cur.queue) await call('next'); break;
          case 'toggle': await call((await call('state')).state === 'PLAYING' ? 'pause' : 'resume'); break;
          case 'play': await call('resume'); break;
          case 'pause': await call('pause'); break;
          case 'stop': {
            const st = await call('state').catch(() => ({}));
            await call('stop');
            if (cur && cur.kind !== 'music') pushProgress({ path: cur.path, pos: st.pos > 0 ? cur.offset + st.pos : cur.lastPos, duration: cur.dur || undefined });
            delete TVB.now[c.to];
            break;
          }
          case 'seek': case 'seekBy': {
            const st = await call('state');
            let to = c.cmd === 'seek' ? +c.pos || 0 : (cur ? cur.offset : 0) + (st.pos || 0) + (+c.by || 0);
            if (to < 0) to = 0;
            if (cur && cur.live) await tvbOpen(t, cur.path, to, cur.audio); // the converted stream can't seek: start it again there
            else await call('seek', { pos: to });
            break;
          }
          case 'volume': await call('volume', { volume: Math.round(+c.volume || 0) }); break;
          case 'audio': if (cur) { const st = await call('state'); await tvbOpen(t, cur.path, cur.offset + (st.pos || 0), +c.index || 0); } break;
        }
      } catch (x) {
        tvbHello(t, { idle: true, via: deviceName(), route: 'direct', udn: t.id, error: x.message });
        if (String(c.from || '') === deviceName()) toast('📺 ' + t.name + ': ' + x.message, 6000);
        return;
      }
      await new Promise((r) => setTimeout(r, 400));
      tvbReport(t, true);
    }
    // Settings → the TV part of Delos Bridge (from Play on…)
    function tvbDialog() {
      detailModal(`<h2 style="margin:24px 0 8px">📺 TVs on this computer's network</h2>
        <p class="smkv-dim2" style="margin:0 0 14px">Play on the TVs on this network straight from this browser — no PC app, no phone: the TV fetches the film from the server itself.
          It needs <b>Delos Bridge</b> on this computer (the same small program as for the Discord status), and the page open while you use the remote.</p>
        <label class="smkv-check" style="font-size:14px;color:#d7dce4"><input type="checkbox" id="smkv-tvbon" ${TVB.on ? 'checked' : ''}> Find the TVs through Delos Bridge (this browser)</label>
        <div id="smkv-tvbst" style="margin:12px 0;line-height:1.7"></div>
        <div class="smkv-dim2" style="margin-top:10px">Sound the TV can't play (sent as the server's AC3 stream):</div>
        <div id="smkv-tvba" style="display:flex;flex-wrap:wrap;gap:8px;margin:4px 0 10px">${TVB_AUDIO.map(([k, l]) => `<label class="smkv-check"><input type="checkbox" value="${k}" ${tvbBadAudio().includes(k) ? 'checked' : ''}> ${l}</label>`).join('')}</div>
        <div class="smkv-dim2">Picture the TV can't play (those files need a PC at home):</div>
        <div id="smkv-tvbv" style="display:flex;flex-wrap:wrap;gap:8px;margin:4px 0 10px">${TVB_VIDEO.map(([k, l]) => `<label class="smkv-check"><input type="checkbox" value="${k}" ${tvbBadVideo().includes(k) ? 'checked' : ''}> ${l}</label>`).join('')}</div>`, (root) => {
        const box = root.querySelector('#smkv-tvbst');
        TVB.draw = () => {
          if (!box.isConnected) { TVB.draw = null; return; }
          if (!TVB.on) { box.innerHTML = '<span class="smkv-dim2">Off.</span>'; return; }
          if (TVB.err) {
            box.innerHTML = `<div>⚠️ ${esc(TVB.err)}</div><div style="margin-top:6px"><button class="smkv-primary" id="smkv-tvbsetup">🎮 Set up Delos Bridge</button></div>`;
            box.querySelector('#smkv-tvbsetup').onclick = () => discordDialog();
            return;
          }
          box.innerHTML = TVB.tvs.length ? `✅ ${TVB.tvs.map((t) => esc(t.name)).join(', ')} <button class="smkv-epedit" id="smkv-tvbre" title="Look again">↻</button>`
            : `<span class="smkv-dim2">${TVB.tick ? 'No TV found — turn it on, on the same network as this computer.' : 'Looking…'}</span> <button class="smkv-epedit" id="smkv-tvbre" title="Look again">↻</button>`;
          box.querySelector('#smkv-tvbre').onclick = async () => {
            box.innerHTML = '<span class="smkv-dim2">Looking…</span>';
            try { TVB.tvs = (await tvbCall('tvs?search=1')).tvs || []; TVB.err = null; } catch (x) { TVB.err = x.message; }
            TVB.sent = {}; TVB.draw && TVB.draw();
          };
        };
        TVB.draw();
        root.querySelector('#smkv-tvbon').onchange = (e) => {
          TVB.on = e.target.checked; lsSet('tvBridge', TVB.on); TVB.tick = 0; TVB.err = null;
          if (!TVB.on) { for (const t of TVB.tvs) apiPost('remote/bye', { id: tvbDev(t.id) }).catch(() => {}); TVB.tvs = []; TVB.now = {}; }
          else tvbTick();
          TVB.draw();
        };
        const keep = (sel, key) => root.querySelectorAll(sel + ' input').forEach((i) => i.onchange = () => lsSet(key, [...root.querySelectorAll(sel + ' input:checked')].map((x) => x.value)));
        keep('#smkv-tvba', 'tvBadAudio'); keep('#smkv-tvbv', 'tvBadVideo');
      });
    }

    async function partyResume() {
      const id = lsGet('partyId', null);
      if (!id) return;
      try { const d = await api(`parties/${encodeURIComponent(id)}`); if (d.msgs) { setParty(d); if (partyHost()) toast('🎉 You’re hosting — press play to carry on', 5000); else applyState(d, true); } else lsSet('partyId', null); }
      catch (_) { lsSet('partyId', null); }
    }

    // ------------------------------------------------------------ splash screen (splash.go)
    // A film or series from the library for a moment when Delos opens, while the libraries load
    // underneath — never longer than the admin's seconds, gone at a click or key, and not at all
    // if its picture isn't here within 1.5 s.
    function splashShow(sp) {
      const prev = new URLSearchParams(location.search).get('splash'); // /admin's Preview
      if (prev && SPLASH_INTROS[prev]) return SPLASH_INTROS[prev](Math.max(3, (sp && sp.secs) || 4), { user: BR.me?.user });
      if (!sp || !sp.web || (!sp.pick && !sp.intro) || lsGet('splashOff', false)) return;
      if (location.hash && location.hash !== '#/' && location.hash !== '#') return; // a link to somewhere: go there
      const day = new Date().toDateString();
      if (sp.every === 'day' && lsGet('splashDay', '') === day) return;
      try { if (sp.every === 'session' && sessionStorage.getItem('smkvSplash')) return; } catch { /* private mode */ }
      const secs = Math.max(1, Math.min(10, sp.secs || 3));
      const seen = () => { lsSet('splashDay', day); try { sessionStorage.setItem('smkvSplash', '1'); } catch { /* private mode */ } };
      const intro = () => { if (sp.intro && SPLASH_INTROS[sp.intro]) { seen(); SPLASH_INTROS[sp.intro](Math.max(3, secs), sp); } };
      const p = sp.pick;
      if (!p || !p.backdrop) return intro();
      const img = new Image();
      let gone = false;
      const giveUp = setTimeout(() => { gone = true; img.src = ''; intro(); }, 1500); // slow picture: an intro instead
      img.onerror = () => { if (!gone) { gone = true; clearTimeout(giveUp); intro(); } };
      img.onload = () => {
        clearTimeout(giveUp);
        if (gone) return;
        seen();
        const meta = [p.year, ...(p.genres || []).slice(0, 3), p.director ? 'dir. ' + p.director : ''].filter(Boolean).map(esc).join(' · ');
        splashFrame('film', `<div class="bg" style="background-image:url('${esc(img.src)}')"></div><div class="shade"></div>
          <div class="txt"><small>Delos presents</small><h1>${esc(p.title)}</h1>${meta ? `<div class="meta">${meta}</div>` : ''}${p.tagline ? `<i>${esc(p.tagline)}</i>` : ''}
          <div class="act"><button type="button" data-a="open">${p.kind === 'show' ? '▶ Open the series' : '▶ Open the film'}</button><button type="button" data-a="skip">Skip</button></div></div>`, secs, () => {
          if (p.kind === 'show') location.hash = `#/show/${encodeURIComponent(p.lib)}/${encodeURIComponent(p.key)}`;
          else movieDetail(p.lib, p.key).catch(() => {});
        });
      };
      img.src = tmdbLocal(p.backdrop);
    }

    // splashFrame: the full-screen layer every splash uses — gone after secs, at a click or a key.
    function splashFrame(kind, inner, secs, onOpen, onClose) {
      const el = document.createElement('div');
      el.id = 'smkv-splash';
      el.className = 'k-' + kind;
      el.style.setProperty('--secs', secs + 's');
      el.innerHTML = inner + `<a class="off" href="javascript:void 0" data-a="off" title="Settings (⚙) turns it back on">Don't show in this browser</a><div class="bar"></div>`;
      document.body.appendChild(el);
      let t = 0;
      const close = () => {
        if (!el.isConnected || el.classList.contains('out')) return;
        clearTimeout(t); removeEventListener('keydown', onKey, true);
        el.classList.add('out'); setTimeout(() => { el.remove(); onClose && onClose(); }, 450);
      };
      const onKey = (e) => { e.preventDefault(); e.stopPropagation(); close(); };
      addEventListener('keydown', onKey, true);
      el.addEventListener('click', (e) => {
        const a = e.target.closest('[data-a]')?.dataset.a;
        close();
        if (a === 'off') { lsSet('splashOff', true); toast('The splash screen won’t show in this browser'); }
        if (a === 'open' && onOpen) onOpen();
      });
      t = setTimeout(close, secs * 1000);
      return el;
    }

    // ---- the intros: Delos's own, drawn here (nothing to download)
    const splashLogo = '<div class="logo">Delos</div>';
    // a canvas the size of the window, redrawn until the splash goes
    function splashCanvas(el, draw) {
      const cv = el.querySelector('canvas'), cx = cv.getContext('2d'), t0 = performance.now();
      const fit = () => { cv.width = innerWidth; cv.height = innerHeight; };
      fit();
      const loop = (now) => { if (!el.isConnected) return; draw(cx, cv.width, cv.height, (now - t0) / 1000); requestAnimationFrame(loop); };
      requestAnimationFrame(loop);
    }
    const SPLASH_INTROS = {
      // a ship's computer comes up, line by line
      terminal(secs, sp) {
        const who = String(sp.user || 'guest').toUpperCase();
        const lines = [
          `DELOS MEDIA CORE · ${BR.me?.version || ''}`,
          'DELOS SYSTEMS — SEEDBOX DIVISION',
          '',
          '> POWER ................................ OK',
          '> MOUNTING ARCHIVE ..................... OK',
          '> CALIBRATING PROJECTOR ................ OK',
          `> CREW: ${who} `.padEnd(39, '.') + ' AUTHORIZED',
          '> OPENING THE VAULT',
        ];
        const el = splashFrame('terminal', `<div class="term"><pre></pre></div>${splashLogo}`, secs);
        const pre = el.querySelector('pre'), all = lines.join('\n'), typeFor = secs * 1000 * 0.62;
        const t0 = performance.now();
        const tick = () => {
          if (!el.isConnected) return;
          const n = Math.min(all.length, Math.round(all.length * (performance.now() - t0) / typeFor));
          pre.textContent = all.slice(0, n) + (Math.floor(performance.now() / 400) % 2 ? '█' : ' ');
          if (n >= all.length) el.classList.add('done');
          setTimeout(tick, 30);
        };
        tick();
      },
      // stars, then streaks, then a flash — and the logo
      hyperspace(secs) {
        const el = splashFrame('hyperspace', `<canvas></canvas><div class="flash"></div>${splashLogo}`, secs);
        const stars = Array.from({ length: 420 }, () => ({ a: Math.random() * 6.2832, d: Math.random() * 0.9 + 0.02, z: Math.random() }));
        const jump = secs * 0.55;
        splashCanvas(el, (cx, W, H, t) => {
          const cxm = W / 2, cym = H / 2, R = Math.hypot(W, H) / 2;
          const speed = t < jump ? 0.03 + 0.5 * Math.pow(t / jump, 3) : 2.2;
          cx.fillStyle = t < jump ? 'rgba(0,0,8,0.55)' : 'rgba(0,0,8,0.25)';
          cx.fillRect(0, 0, W, H);
          cx.lineCap = 'round';
          for (const s of stars) {
            const d0 = s.d;
            s.d *= 1 + speed * 0.06 * (0.5 + s.z);
            if (s.d > 1.2) { s.d = Math.random() * 0.05 + 0.01; continue; }
            const x0 = cxm + Math.cos(s.a) * d0 * R, y0 = cym + Math.sin(s.a) * d0 * R;
            const x1 = cxm + Math.cos(s.a) * s.d * R, y1 = cym + Math.sin(s.a) * s.d * R;
            cx.strokeStyle = `rgba(${200 + 55 * s.z},${220 + 35 * s.z},255,${Math.min(1, s.d * 1.6)})`;
            cx.lineWidth = 0.6 + s.d * 2.4;
            cx.beginPath(); cx.moveTo(x0, y0); cx.lineTo(x1 + 0.1, y1 + 0.1); cx.stroke();
          }
        });
        el.style.setProperty('--jump', jump + 's');
      },
      // three titles slam in, the screen shakes, sparks fly
      action(secs) {
        const step = secs / 4;
        const words = ['ONE SERVER.', 'EVERY STORY.', 'DELOS'];
        const el = splashFrame('action', `<canvas></canvas><div class="flare"></div><div class="slams">${words.map((w, i) => `<b style="animation-delay:${(i * step).toFixed(2)}s${i === 2 ? `;animation-duration:${step * 1.6}s;animation-fill-mode:forwards` : `;animation-duration:${step}s`}" class="${i === 2 ? 'last' : ''}">${w}</b>`).join('')}</div>`, secs);
        el.style.setProperty('--step', step + 's');
        const sparks = [];
        splashCanvas(el, (cx, W, H, t) => {
          cx.clearRect(0, 0, W, H);
          if (sparks.length < 160) for (let i = 0; i < 4; i++) sparks.push({ x: Math.random() * W, y: H + 10, vx: (Math.random() - 0.5) * 120, vy: -(150 + Math.random() * 380), life: 1 + Math.random() * 1.6, age: 0 });
          cx.globalCompositeOperation = 'lighter';
          for (let i = sparks.length - 1; i >= 0; i--) {
            const s = sparks[i];
            s.age += 1 / 60; s.x += s.vx / 60; s.y += s.vy / 60; s.vy += 140 / 60;
            if (s.age > s.life) { sparks.splice(i, 1); continue; }
            cx.fillStyle = `rgba(255,${150 + Math.floor(80 * (1 - s.age / s.life))},40,${1 - s.age / s.life})`;
            cx.fillRect(s.x, s.y, 2.2, 2.2);
          }
          cx.globalCompositeOperation = 'source-over';
        });
      },
      // static, a flicker, a red glitch… something's in the library
      horror(secs) {
        const el = splashFrame('horror', `<canvas></canvas><div class="glitch" data-t="Delos">Delos</div><div class="whisper">it was in the library all along…</div>`, secs);
        const cv = el.querySelector('canvas');
        cv.width = 240; cv.height = 135; // tiny, scaled up: grainy and cheap
        const cx = cv.getContext('2d'), im = cx.createImageData(240, 135);
        let last = 0;
        const loop = (now) => {
          if (!el.isConnected) return;
          requestAnimationFrame(loop);
          if (now - last < 50) return;
          last = now;
          const d = im.data;
          for (let i = 0; i < d.length; i += 4) { const v = Math.random() * 90 | 0; d[i] = v + 20; d[i + 1] = v * 0.4; d[i + 2] = v * 0.4; d[i + 3] = 255; }
          cx.putImageData(im, 0, 0);
        };
        requestAnimationFrame(loop);
      },
    };

    // ------------------------------------------------------------ seasonal decorations (decor.go)
    // One see-through canvas over the page (clicks go through), ~30 frames a second, a few dozen
    // sprites drawn once. It stops while a film or episode plays, in a hidden tab, after 3 idle
    // minutes, with "reduce motion" (the logo stays dressed) and when the viewer hides it.
    const DECOR_THEMES = {
      newyear: { badge: '🎆', hello: 'Happy New Year!', kind: 'fireworks', logo: 'linear-gradient(90deg,#ffd76a,#fff3c4,#ffb347)' },
      cny: { badge: '🧧', hello: 'Happy Chinese New Year!', kind: 'rise', em: ['🏮', '🏮', '🧧'], logo: 'linear-gradient(90deg,#ff4d4d,#ffd24d)' },
      valentine: { badge: '💝', hello: 'Happy Valentine’s Day!', kind: 'rise', em: ['❤️', '💕', '💖', '🌹'], logo: 'linear-gradient(90deg,#ff7eb3,#ff4d6d)' },
      songkran: { badge: '💦', hello: 'สุขสันต์วันสงกรานต์!', kind: 'rain', em: ['💧'], logo: 'linear-gradient(90deg,#5ee7ff,#3b8bff)' },
      halloween: { badge: '🎃', hello: 'Happy Halloween!', kind: 'fly', em: ['👻', '🦇', '🦇', '🦇'], logo: 'linear-gradient(90deg,#ff9a1f,#b45cff)' },
      horror: { badge: '🩸', hello: 'Happy Halloween… 🔪', kind: 'blood', em: ['🦇', '🦇', '🦇', '💀'], logo: 'linear-gradient(180deg,#ff6b6b 0%,#ff1f1f 55%,#b00000 100%)' },
      loykrathong: { badge: '🪷', hello: 'สุขสันต์วันลอยกระทง!', kind: 'rise', em: ['🏮'], glow: '#ffb84d', logo: 'linear-gradient(90deg,#ffd27a,#ff9f43)' },
      xmas: { badge: '🎄', hello: 'Merry Christmas!', kind: 'snow', logo: 'linear-gradient(90deg,#ff5e5e,#ffffff,#3ddc84)' },
    };
    const DECOR = { id: '', t: null, cv: null, cx: null, raf: 0, last: 0, parts: [], spr: {}, w: 0, h: 0, dpr: 1, mul: 1, idle: 0, boom: 0 };

    // decorToday: the theme for today (the viewer's date), or ?decor=<id> (the /admin preview).
    function decorToday(d) {
      const q = new URLSearchParams(location.search).get('decor');
      if (q && DECOR_THEMES[q]) return q;
      if (!d || !d.themes) return '';
      const now = new Date(), p = (n) => String(n).padStart(2, '0');
      const md = p(now.getMonth() + 1) + '-' + p(now.getDate()), ymd = now.getFullYear() + '-' + md;
      const inside = (t) => t.from.length === 10 ? ymd >= t.from && ymd <= t.to
        : t.from <= t.to ? md >= t.from && md <= t.to : md >= t.from || md <= t.to; // 12-31 → 01-02 goes over New Year
      const hit = d.themes.filter((t) => DECOR_THEMES[t.id] && inside(t));
      hit.sort((a, b) => b.from.length - a.from.length); // this year's dates win over every year's
      return hit.length ? hit[0].id : '';
    }

    function decorStart(d) {
      const id = d && d.web === false && !new URLSearchParams(location.search).get('decor') ? '' : decorToday(d);
      document.getElementById('smkv-decor-badge')?.remove();
      const logo = $('#smkv-side header b');
      if (logo) logo.style.backgroundImage = '';
      document.body.classList.toggle('smkv-decor', !!id);
      document.body.classList.toggle('smkv-decor-horror', id === 'horror');
      DECOR.id = id; DECOR.t = DECOR_THEMES[id] || null; DECOR.always = !!(d && d.always);
      if (!id) { decorStop(); return; }
      const amount = new URLSearchParams(location.search).get('decoramount') || (d && d.amount) || 'normal';
      DECOR.mul = { light: 0.5, normal: 1, lots: 1.8 }[amount] || 1;
      // the logo, dressed for the day; a click on the badge hides / shows the animation
      if (logo) {
        logo.style.backgroundImage = DECOR.t.logo;
        const b = document.createElement('button');
        b.id = 'smkv-decor-badge'; b.type = 'button'; b.textContent = DECOR.t.badge;
        // a computer set to reduce motion gets the logo only — unless the server says always, or
        // the viewer clicks the badge to have them anyway
        const still = () => !DECOR.always && !lsGet('decorForce', false) && matchMedia('(prefers-reduced-motion: reduce)').matches;
        const tip = () => b.title = `${DECOR.t.hello} — click to ${lsGet('decorHide', false) || still() ? 'show' : 'hide'} the decorations${still() ? ' (this computer is set to reduce motion)' : ''}`;
        tip();
        b.onclick = () => {
          if (still() && !lsGet('decorHide', false)) lsSet('decorForce', true);
          else lsSet('decorHide', !lsGet('decorHide', false));
          tip(); decorWake();
        };
        // the badge sits on the logo's corner (like a hat), taking no room from the header
        let wrap = logo.parentElement;
        if (!wrap.classList.contains('smkv-logo-wrap')) { wrap = document.createElement('span'); wrap.className = 'smkv-logo-wrap'; logo.before(wrap); wrap.appendChild(logo); }
        wrap.appendChild(b);
      }
      const seen = DECOR.id + new Date().getFullYear();
      if (lsGet('decorHello', '') !== seen) { lsSet('decorHello', seen); setTimeout(() => toast(DECOR.t.badge + ' ' + DECOR.t.hello), 1200); }
      if (!DECOR.cv) {
        const cv = document.createElement('canvas');
        cv.id = 'smkv-decor';
        document.body.appendChild(cv);
        DECOR.cv = cv; DECOR.cx = cv.getContext('2d');
        addEventListener('resize', () => { if (DECOR.raf) decorSize(); }, { passive: true });
        document.addEventListener('visibilitychange', decorWake);
        for (const ev of ['pointermove', 'keydown', 'wheel', 'touchstart']) addEventListener(ev, () => { DECOR.idle = performance.now(); if (!DECOR.raf) decorWake(); }, { passive: true });
        const w = $('#smkv-watch');
        if (w) new MutationObserver(decorWake).observe(w, { attributes: true, attributeFilter: ['class'] });
        try { matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change', decorWake); } catch { /* old browser */ }
      }
      DECOR.parts = []; DECOR.filled = false; DECOR.boom = 0; DECOR.idle = performance.now();
      decorWake();
    }

    // decorCanRun: everything that stops the animation (none of it costs anything while stopped).
    const decorCanRun = () => !!DECOR.t && !document.hidden && !lsGet('decorHide', false)
      && !$('#smkv-watch')?.classList.contains('show')
      && performance.now() - DECOR.idle < 180000
      && (DECOR.always || lsGet('decorForce', false) || !matchMedia('(prefers-reduced-motion: reduce)').matches);

    function decorWake() {
      if (!decorCanRun()) { decorStop(); return; }
      if (DECOR.raf) return;
      DECOR.cv.style.display = 'block';
      decorSize();
      DECOR.last = 0;
      DECOR.raf = requestAnimationFrame(decorFrame);
    }

    function decorStop() {
      if (DECOR.raf) cancelAnimationFrame(DECOR.raf);
      DECOR.raf = 0;
      if (DECOR.cv) { DECOR.cv.style.display = 'none'; DECOR.cx.clearRect(0, 0, DECOR.cv.width, DECOR.cv.height); }
    }

    function decorSize() {
      DECOR.dpr = Math.min(devicePixelRatio || 1, 1.5);
      DECOR.w = innerWidth; DECOR.h = innerHeight;
      DECOR.cv.width = Math.round(DECOR.w * DECOR.dpr); DECOR.cv.height = Math.round(DECOR.h * DECOR.dpr);
      DECOR.cx.setTransform(DECOR.dpr, 0, 0, DECOR.dpr, 0, 0);
    }

    // decorSprite: an emoji drawn once onto its own little canvas.
    function decorSprite(e, glow) {
      const k = e + (glow || '');
      if (DECOR.spr[k]) return DECOR.spr[k];
      const s = 64, c = document.createElement('canvas');
      c.width = c.height = s;
      const g = c.getContext('2d');
      g.font = `${s * 0.7}px "Apple Color Emoji","Segoe UI Emoji","Noto Color Emoji",sans-serif`;
      g.textAlign = 'center'; g.textBaseline = 'middle';
      if (glow) { g.shadowColor = glow; g.shadowBlur = 14; }
      g.fillText(e, s / 2, s / 2 + 2);
      return (DECOR.spr[k] = c);
    }

    // how many at a time: by screen size, times the admin's amount
    const decorCount = (base) => Math.max(3, Math.round(base * DECOR.mul * Math.min(1.4, (DECOR.w * DECOR.h) / (1600 * 900))));
    const rnd = (a, b) => a + Math.random() * (b - a);

    function decorNew(kind, fresh) {
      const W = DECOR.w, H = DECOR.h, em = DECOR.t.em || [];
      const e = em[Math.floor(Math.random() * em.length)];
      switch (kind) {
        case 'snow': {
          const flake = Math.random() < 0.12;
          return { x: rnd(0, W), y: fresh ? rnd(-H, 0) : rnd(0, H), r: flake ? rnd(14, 22) : rnd(1.2, 3.4), vy: rnd(18, 55), ph: rnd(0, 6.3), sw: rnd(0.4, 1.2), a: rnd(0.5, 0.95), img: flake ? decorSprite('❄️') : null };
        }
        case 'rain':
          return { x: rnd(-40, W), y: fresh ? rnd(-H, -20) : rnd(0, H), r: rnd(12, 20), vy: rnd(220, 360), vx: rnd(30, 60), a: rnd(0.55, 0.9), img: decorSprite(e) };
        case 'rise':
          return { x: rnd(0, W), y: fresh ? H + rnd(10, H * 0.6) : rnd(0, H), r: rnd(18, 32), vy: -rnd(14, 34), ph: rnd(0, 6.3), sw: rnd(0.3, 0.8), a: rnd(0.6, 0.95), img: decorSprite(e, DECOR.t.glow) };
        case 'fly': {
          const bat = e === '🦇', dir = Math.random() < 0.5 ? 1 : -1;
          return { x: fresh ? (dir > 0 ? -60 : W + 60) : rnd(0, W), y: rnd(H * 0.08, H * 0.85), r: bat ? rnd(16, 24) : rnd(26, 40), vx: dir * (bat ? rnd(70, 130) : rnd(22, 45)), ph: rnd(0, 6.3), bat, dir, a: bat ? 0.85 : 0.7, img: decorSprite(e) };
        }
      }
    }

    function decorFrame(now) {
      DECOR.raf = requestAnimationFrame(decorFrame);
      if (DECOR.last && now - DECOR.last < 32) return; // ~30 frames a second is plenty
      const dt = DECOR.last ? Math.min(0.1, (now - DECOR.last) / 1000) : 0.016;
      DECOR.last = now;
      if (now - DECOR.idle > 180000) { decorStop(); return; } // nobody's here: stop until they are
      const cx = DECOR.cx, W = DECOR.w, H = DECOR.h, t = DECOR.t, P = DECOR.parts;
      if (t.kind === 'fireworks') return decorFireworks(cx, W, H, dt, now);
      if (t.kind === 'blood') return decorBlood(cx, W, H, dt);
      cx.clearRect(0, 0, W, H);
      const want = decorCount({ snow: 70, rain: 40, rise: 14, fly: 7 }[t.kind]);
      while (P.length < want) P.push(decorNew(t.kind, DECOR.filled)); // the first ones spread over the screen
      DECOR.filled = true;
      if (P.length > want) P.length = want;
      for (let i = 0; i < P.length; i++) {
        const p = P[i];
        p.ph = (p.ph || 0) + dt;
        if (t.kind === 'fly') { p.x += p.vx * dt; p.y += Math.sin(p.ph * (p.bat ? 6 : 1.4)) * (p.bat ? 30 : 14) * dt; }
        else { p.y += p.vy * dt; p.x += (p.vx || 0) * dt + (p.sw ? Math.sin(p.ph * p.sw) * 12 * dt : 0); }
        const gone = t.kind === 'fly' ? (p.dir > 0 ? p.x > W + 80 : p.x < -80) : t.kind === 'rise' ? p.y < -p.r * 2 : p.y > H + p.r * 2;
        if (gone) { P[i] = decorNew(t.kind, true); continue; }
        let a = p.a;
        if (t.kind === 'rise') a *= Math.min(1, p.y / (H * 0.25)); // lanterns fade away near the top
        cx.globalAlpha = Math.max(0, a);
        if (p.img) {
          const s = p.r * 2;
          if (p.bat || (t.kind === 'fly' && p.dir < 0)) {
            // bats flap (squash), and everything faces the way it flies
            cx.save(); cx.translate(p.x, p.y); cx.scale(p.dir < 0 ? -1 : 1, p.bat ? 0.55 + 0.45 * Math.abs(Math.sin(p.ph * 12)) : 1);
            cx.drawImage(p.img, -p.r, -p.r, s, s); cx.restore();
          } else cx.drawImage(p.img, p.x - p.r, p.y - p.r, s, s);
        } else {
          cx.fillStyle = '#fff';
          cx.beginPath(); cx.arc(p.x, p.y, p.r, 0, 6.2832); cx.fill();
        }
      }
      cx.globalAlpha = 1;
    }

    // gory Halloween: blood runs down from the top of the window, drops fall off and splatter on
    // the page, then soak away; bats and a skull fly over it all.
    function decorBlood(cx, W, H, dt) {
      cx.clearRect(0, 0, W, H);
      const B = DECOR.blood || (DECOR.blood = { drips: [], drops: [], splats: [], fly: [] });
      if (!DECOR.filled) { B.drips = []; B.drops = []; B.splats = []; B.fly = []; DECOR.filled = true; }
      const red = (a) => `rgba(${150 + Math.floor(Math.random() * 3)},0,6,${a})`;
      const wantDrips = decorCount(14), wantFly = decorCount(4);
      while (B.drips.length < wantDrips) B.drips.push({ x: rnd(0, W), len: 0, max: rnd(30, H * 0.3), v: rnd(8, 26), w: rnd(3, 9), a: 0.95, next: rnd(0.5, 3) });
      while (B.fly.length < wantFly) B.fly.push(decorNew('fly', B.fly.length >= wantFly));
      // drips: a tapering run of blood with a fat drop at its end
      for (let i = B.drips.length - 1; i >= 0; i--) {
        const d = B.drips[i];
        if (d.len < d.max) d.len = Math.min(d.max, d.len + d.v * dt * (1 - d.len / (d.max * 1.15)));
        else d.a -= dt * 0.06; // dried up: fades, and a new one starts somewhere else
        if ((d.next -= dt) <= 0 && d.len > 20 && d.a > 0.5) { d.next = rnd(1.5, 5); B.drops.push({ x: d.x, y: d.len + d.w, vy: 20, r: d.w * 0.8, stop: rnd(H * 0.35, H * 0.97) }); }
        if (d.a <= 0) { B.drips.splice(i, 1); continue; }
        cx.globalAlpha = d.a;
        cx.fillStyle = '#8f0006';
        cx.beginPath();
        cx.moveTo(d.x - d.w * 1.6, 0);
        cx.quadraticCurveTo(d.x - d.w * 0.5, d.len * 0.25, d.x - d.w * 0.45, d.len);
        cx.arc(d.x, d.len, d.w * 0.9, Math.PI, 0, true);
        cx.quadraticCurveTo(d.x + d.w * 0.5, d.len * 0.25, d.x + d.w * 1.6, 0);
        cx.fill();
        cx.fillStyle = 'rgba(255,120,120,.35)'; // a little shine on the drop
        cx.beginPath(); cx.arc(d.x - d.w * 0.3, d.len - d.w * 0.2, d.w * 0.25, 0, 6.2832); cx.fill();
      }
      // falling drops → a splat where they land
      for (let i = B.drops.length - 1; i >= 0; i--) {
        const p = B.drops[i];
        p.vy += 900 * dt; p.y += p.vy * dt;
        if (p.y >= p.stop) {
          B.drops.splice(i, 1);
          if (B.splats.length < decorCount(8)) {
            const dots = [], n = 6 + Math.floor(Math.random() * 10), R = p.r * rnd(2.5, 4.5);
            for (let k = 0; k < n; k++) { const ang = rnd(0, 6.2832), dist = R * rnd(0.9, 2.6); dots.push([Math.cos(ang) * dist, Math.sin(ang) * dist * 0.8, rnd(0.8, R * 0.32)]); }
            B.splats.push({ x: p.x, y: p.y, R, dots, age: 0, life: rnd(4, 8), grow: 0 });
          }
          continue;
        }
        cx.globalAlpha = 0.95; cx.fillStyle = red(1);
        cx.beginPath(); cx.ellipse(p.x, p.y, p.r, p.r * 1.5, 0, 0, 6.2832); cx.fill();
      }
      for (let i = B.splats.length - 1; i >= 0; i--) {
        const s = B.splats[i];
        s.age += dt; s.grow = Math.min(1, s.grow + dt * 9);
        if (s.age >= s.life) { B.splats.splice(i, 1); continue; }
        cx.globalAlpha = 0.85 * Math.min(1, (s.life - s.age) / 2); // soaks away over the last 2 s
        cx.fillStyle = '#7d0005';
        cx.beginPath(); cx.ellipse(s.x, s.y, s.R * s.grow, s.R * 0.75 * s.grow, 0, 0, 6.2832); cx.fill();
        for (const [dx, dy, r] of s.dots) { cx.beginPath(); cx.arc(s.x + dx * s.grow, s.y + dy * s.grow, r, 0, 6.2832); cx.fill(); }
      }
      // bats and a skull
      for (let i = 0; i < B.fly.length; i++) {
        const p = B.fly[i];
        p.ph += dt; p.x += p.vx * dt; p.y += Math.sin(p.ph * (p.bat ? 6 : 1.4)) * (p.bat ? 30 : 14) * dt;
        if (p.dir > 0 ? p.x > W + 80 : p.x < -80) { B.fly[i] = decorNew('fly', true); continue; }
        cx.globalAlpha = p.a;
        cx.save(); cx.translate(p.x, p.y); cx.scale(p.dir < 0 ? -1 : 1, p.bat ? 0.55 + 0.45 * Math.abs(Math.sin(p.ph * 12)) : 1);
        cx.drawImage(p.img, -p.r, -p.r, p.r * 2, p.r * 2); cx.restore();
      }
      cx.globalAlpha = 1;
    }

    // fireworks: a rocket goes up and bursts into sparks that fall and fade (with short trails)
    function decorFireworks(cx, W, H, dt, now) {
      cx.globalCompositeOperation = 'destination-out';
      cx.fillStyle = 'rgba(0,0,0,0.2)';
      cx.fillRect(0, 0, W, H);
      cx.globalCompositeOperation = 'lighter';
      const P = DECOR.parts;
      if (now > DECOR.boom) {
        DECOR.boom = now + rnd(700, 1700) / DECOR.mul;
        P.push({ rocket: true, x: rnd(W * 0.1, W * 0.9), y: H + 5, vx: rnd(-25, 25), vy: -rnd(H * 0.75, H * 1.05), top: rnd(H * 0.12, H * 0.45), hue: Math.floor(rnd(0, 360)) });
      }
      for (let i = P.length - 1; i >= 0; i--) {
        const p = P[i];
        p.x += p.vx * dt; p.y += p.vy * dt;
        if (p.rocket) {
          p.vy += H * 0.35 * dt;
          if (p.y <= p.top || p.vy >= -30) {
            P.splice(i, 1);
            const n = Math.round(rnd(50, 80) * Math.min(1.3, DECOR.mul)), sp = rnd(130, 230), two = Math.random() < 0.35;
            for (let k = 0; k < n; k++) {
              const ang = (k / n) * 6.2832 + rnd(-0.05, 0.05), v = sp * rnd(0.6, 1);
              P.push({ x: p.x, y: p.y, vx: Math.cos(ang) * v, vy: Math.sin(ang) * v, life: rnd(1.3, 2.1), age: 0, hue: two && k % 2 ? (p.hue + 150) % 360 : p.hue });
            }
            continue;
          }
          cx.fillStyle = `hsla(${p.hue},100%,80%,1)`;
          cx.fillRect(p.x - 2, p.y - 2, 4, 4);
          continue;
        }
        p.age += dt; p.vy += 70 * dt; p.vx *= 0.985; p.vy *= 0.985;
        if (p.age >= p.life) { P.splice(i, 1); continue; }
        const f = 1 - p.age / p.life;
        cx.fillStyle = `hsla(${p.hue},100%,${62 + 25 * f}%,${Math.min(1, f * 1.4)})`;
        cx.fillRect(p.x - 1.6, p.y - 1.6, 3.2, 3.2);
      }
      cx.globalCompositeOperation = 'source-over';
    }

    // ------------------------------------------------------------ start
    document.body.classList.toggle('smkv-raw-on', !!lsGet('rawNames', false));
    (async () => {
      await ensureLogin();
      try {
        BR.me = await api('me');
        splashShow(BR.me.splash);
        mpFromServer(BR.me.look);
        $('#smkv-admin').hidden = !BR.me.admin;
        document.body.classList.toggle('smkv-guest', guest());
        if (guest()) {
          const till = BR.me.guestUntil ? ` until ${new Date(BR.me.guestUntil * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}` : '';
          toast(`🎪 Open house${till} — enjoy! Sign in for chat, watchlist and more.`, 7000, { label: 'Sign in', fn: signIn });
          // what's playing, every 15 s (signed-in people do this in startSocial)
          if (!SO.hb) {
            SO.hb = setInterval(() => heartbeat(false), 15000);
            ['play', 'pause'].forEach((ev) => { A.el.addEventListener(ev, () => heartbeat(true)); });
          }
        } else { rqCount(); wlLoad(); }
        $('#smkv-side header b').title = `Signed in as ${BR.me.user} · server ${BR.me.version || '?'}`;
        const ver = $('#smkv-ver'), v = BR.me.version || '';
        ver.textContent = v ? (/^\d/.test(v) ? 'v' + v : v) : '';
        ver.title = `Delos ${v} · signed in as ${BR.me.user}`;
        drawSecBar();
        drawWhoami();
        decorStart(BR.me.decor);
      } catch { /* old server */ }
      await loadLibs();
      route();
      aRestore();
      if (!guest()) { startSocial(); partyResume(); }
    })();
  }

  // ================================================================= markup
  const HTML = `
<div id="smkv-app">
  <aside id="smkv-side">
    <header>
      <b title="Delos — Artemis for films, Apollo for music">Delos</b><small id="smkv-ver"></small><span class="smkv-sp"></span>
      <a id="smkv-admin" class="smkv-hb" href="admin" target="_blank" title="Admin dashboard" hidden><svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l7 3v5c0 4.6-3 8.4-7 10-4-1.6-7-5.4-7-10V6z"/><path d="M9 12l2 2 4-4"/></svg></a>
      <button id="smkv-refresh" class="smkv-hb" title="Reload libraries" hidden><svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12a8 8 0 1 1-2.34-5.66"/><path d="M20 4v5h-5"/></svg></button>
      <button id="smkv-ann" class="smkv-hb" title="Announcements"><svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 10v4a1 1 0 0 0 1 1h2l6 4V5L7 9H5a1 1 0 0 0-1 1z"/><path d="M17 9.5a3.5 3.5 0 0 1 0 5"/><path d="M19.5 7a7 7 0 0 1 0 10"/></svg><i hidden></i></button>
      <button id="smkv-settings" class="smkv-hb" title="Settings · reload libraries · log out"><svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/></svg></button>
      <button id="smkv-logout" class="smkv-hb" title="Log out" hidden><svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4"/><path d="M10 16l-4-4 4-4"/><path d="M6 12h10"/></svg></button>
    </header>
    <div id="smkv-whoami" hidden></div>
    <nav id="smkv-nav"></nav>
    <div id="smkv-people"></div>
    <div id="smkv-mini" hidden title="Music is playing — open the music player"><span class="smkv-mini-i">🎵</span><div><b></b><span></span></div><button title="Play/Pause">❚❚</button></div>
    <footer id="smkv-sidefoot"><button id="smkv-fold" title="Fold the sidebar (Ctrl+B)"><svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/><path class="smkv-fold-ar" d="M15.5 10l-2 2 2 2"/></svg><span>Fold sidebar</span><kbd>Ctrl B</kbd></button></footer>
  </aside>
  <section id="smkv-chat"></section>
  <main id="smkv-browse">
    <div id="smkv-secbar" hidden></div>
    <div id="smkv-annbar" hidden></div>
    <div id="smkv-toolbar"></div>
    <div id="smkv-view"></div>
  </main>
</div>
<header id="smkv-mtop"><button id="smkv-mmenu" aria-label="Menu"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16M4 12h16M4 17h16"/></svg></button><b id="smkv-mtitle">Delos</b><span class="smkv-sp"></span><button id="smkv-mchat" aria-label="Chats"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 18l-1 3 4-2h9a3 3 0 0 0 3-3V8a3 3 0 0 0-3-3H7a3 3 0 0 0-3 3v7"/></svg><i hidden></i></button><button id="smkv-mme" aria-label="Menu"></button></header>
<div id="smkv-scrim"></div>
<nav id="smkv-mtabs">
  <a data-t="home" href="#/"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 11l8-7 8 7"/><path d="M6 10v10h12V10"/></svg><span>Home</span></a>
  <a data-t="music" href="#/music"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18V6l11-2v12"/><circle cx="6.5" cy="18" r="2.5"/><circle cx="17.5" cy="16" r="2.5"/></svg><span>Music</span></a>
  <a data-t="watchlist" href="#/watchlist"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4l2.4 5 5.6.8-4 3.9.9 5.5L12 16.6 7.1 19.2l.9-5.5-4-3.9 5.6-.8z"/></svg><span>Watchlist</span></a>
  <a data-t="party" href="#/party"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20l5-14 9 9z"/><path d="M14 5l1-2M18 9l2-1M16 6l2-2"/></svg><span>Party</span></a>
  <a data-t="more" href="#" id="smkv-mmore"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="12" r="1.4"/><circle cx="12" cy="12" r="1.4"/><circle cx="19" cy="12" r="1.4"/></svg><span>More</span></a>
</nav>
<div id="smkv-watch">
  <div id="smkv-player">
    <video id="smkv-video" playsinline preload="auto"></video>
    <canvas id="smkv-canvas"></canvas>
    <canvas id="smkv-enhcv"></canvas>
    <canvas id="smkv-pgs"></canvas>
    <div id="smkv-subs"></div>
    <div id="smkv-spinner"></div>
    <button id="smkv-skip" hidden></button>
    <div id="smkv-stats" hidden></div>
    <div id="smkv-lock" hidden><button id="smkv-lockbtn" title="Unlock" aria-label="Unlock">🔒</button></div>
    <div id="smkv-controls">
      <div id="smkv-tp" hidden><div class="img"></div><span></span></div>
      <input id="smkv-seek" type="range" min="0" max="0" step="0.1" value="0">
      <div class="smkv-row">
        <button id="smkv-pp" title="Play/Pause (space)">▶</button>
        <button id="smkv-back" title="Back 10s (←)">↺10</button>
        <button id="smkv-fwd" title="Forward 30s (l)">30↻</button>
        <span id="smkv-time">0:00 / 0:00</span>
        <span class="smkv-sp"></span>
        <button id="smkv-sedit" title="Fix this subtitle line (e) — admins, on a translation Delos made" hidden>✎</button>
        <button id="smkv-lk" title="Lock the screen: touches, clicks and keys do nothing until you unlock">🔒</button>
        <button id="smkv-mute" title="Mute (m)">🔊</button>
        <input id="smkv-vol" type="range" min="0" max="1" step="0.05">
        <button id="smkv-fs" title="Fullscreen (f)">⛶</button>
      </div>
    </div>
  </div>
  <section id="smkv-bar">
    <div class="smkv-titlerow"><button id="smkv-close" title="Back to library (Esc)">← Back</button><h2 id="smkv-title"></h2><a id="smkv-vdl" class="smkv-dlbtn" title="Save this file to this computer" download hidden>⬇ Save</a><button id="smkv-vparty" class="smkv-dlbtn" title="Watch this together: start a party">🎉 Watch together</button></div>
    <div id="smkv-meta"></div>
    <div class="smkv-opts">
      <label>Audio <select id="smkv-audio"><option>—</option></select></label>
      <label title="Louder than 100% for films mixed too quietly — a limiter keeps loud scenes from distorting. Remembered for this film (b)">Boost <select id="smkv-boost">
        <option value="1">Off</option><option value="1.5">×1.5</option><option value="2">×2</option><option value="2.5">×2.5</option><option value="3">×3</option><option value="4">×4</option><option value="5">×5</option>
      </select></label>
      <label>Subtitles <select id="smkv-sub"><option value="">Off</option></select></label>
      <label>Sub delay <span class="smkv-group"><button id="smkv-sd-minus" title="z">−</button><span id="smkv-sd">0.0s</span><button id="smkv-sd-plus" title="x">+</button></span></label>
      <label>Sub size <span class="smkv-group"><button id="smkv-ss-minus" title="Smaller subtitles">−</button><span id="smkv-ss" title="Double-click to reset">100%</span><button id="smkv-ss-plus" title="Bigger subtitles">+</button></span></label>
      <label>Sub position <span class="smkv-group"><button id="smkv-sp-down" title="Move subtitles down">↓</button><span id="smkv-sp" title="Double-click to reset">0</span><button id="smkv-sp-up" title="Move subtitles up">↑</button></span></label>
      <label>Video <select id="smkv-vmode">
        <option value="auto">Auto</option><option value="browser">In browser (original file)</option><option value="copy">Server remux</option><option value="transcode">Server transcode H.264</option>
      </select></label>
      <label>Max height <select id="smkv-maxh">
        <option value="2160">2160p</option><option value="1440">1440p</option><option value="1080">1080p</option>
        <option value="720">720p</option><option value="480">480p</option>
      </select></label>
      <label id="smkv-enhl" hidden title="Anime4K on your GPU (WebGPU): cleans up and sharpens drawn animation, in this browser">Enhance <select id="smkv-enhsel">
        <option value="off">Off</option><option value="light">Anime · light</option><option value="balanced">Anime · balanced</option><option value="quality">Anime · quality</option>
      </select></label>
      <label id="smkv-smol" hidden title="Draws at your screen's refresh, blending the two frames at each change: pans lose the 24 fps judder on a 60 Hz screen. Not new frames; the picture runs a frame behind. Uses the GPU (WebGPU); HDR shows as SDR."><input type="checkbox" id="smkv-smo"> Smooth motion</label>
      <label title="Series with intros found by an admin: jump over the intro by itself, instead of showing the ⏭ Skip intro button"><input type="checkbox" id="smkv-autoskip"> Skip intros by itself</label>
      <label title="Crop the picture to fill the screen — no black bars (w)"><input type="checkbox" id="smkv-fill"> Fill screen (crop)</label>
      <label title="How it plays: direct / remux / transcode and why, the picture, dropped frames, what's loaded ahead, the speed (i). Off: nothing is measured."><input type="checkbox" id="smkv-statsc"> Stats</label>
      <label title="Vivid: punchy colour and contrast, crisp, a cool white (like a TV's Vivid) · Cinema: calm, a warm white · Custom: your own">Picture <select id="smkv-pic">
        <option value="standard">Standard</option><option value="vivid">Vivid</option><option value="cinema">Cinema</option><option value="custom">Custom…</option>
      </select></label>
    </div>
    <div class="smkv-picc" id="smkv-picc" hidden>
      ${[['b', 'Brightness', -50, 50], ['c', 'Contrast', -50, 50], ['s', 'Colour', -100, 100], ['sh', 'Sharpness', 0, 100], ['t', 'Temperature', -50, 50]]
        .map(([k, n, lo, hi]) => `<label>${n} <input type="range" data-k="${k}" min="${lo}" max="${hi}" step="1"><output data-o="${k}"></output></label>`).join('')}
      <button class="smkv-btn2" id="smkv-picreset">Reset</button>
      <span class="smkv-dim2" id="smkv-picnote"></span>
    </div>
    <div class="smkv-keys">Keys: space play · ←/→ ±10s · j/l ±30s · a audio · c subs · z/x sub delay · [/] sub size · {/} sub position · f fullscreen · w fill screen · m mute · b boost · i stats · Esc back</div>
  </section>
</div>
<div id="smkv-abar">
  <div id="smkv-acover">♪</div>
  <div class="smkv-ainfo"><b id="smkv-atitle"></b><span id="smkv-aartist"></span></div>
  <div class="smkv-actl">
    <div class="smkv-abtns"><button id="smkv-aprev" title="Previous">⏮</button><button id="smkv-app-pp" class="big" title="Play/Pause (space)">▶</button><button id="smkv-anext" title="Next">⏭</button><button id="smkv-arep">🔁</button></div>
    <div class="smkv-aseekrow"><input id="smkv-aseek" type="range" min="0" max="0" step="0.1" value="0"><span id="smkv-atime">0:00 / 0:00</span></div>
  </div>
 <div class="smkv-aright"><button id="smkv-alook" title="Player style: a spectrum that moves with the music, a seek bar on fire…">🎨</button><button id="smkv-aparty" title="Listen together: start a party">🎉</button><a id="smkv-adl" class="smkv-dlbtn" title="Save this song to this computer" download hidden>⬇</a><button id="smkv-aqueue" title="Queue">☰</button><input id="smkv-avol" type="range" min="0" max="1" step="0.05"><button id="smkv-aclose" title="Stop">✕</button></div>
  <audio id="smkv-aud" preload="auto"></audio>
</div>
<div id="smkv-detail"></div>
<div id="smkv-toast"></div>
<div id="smkv-login"><div class="smkv-lwrap">
  <div class="smkv-lhero"><img class="smkv-llogo" src="icon-192.png" alt=""><h1>Delos</h1><div class="smkv-lmotto">🌙 Artemis for films · ☀️ Apollo for music</div></div>
  <div class="smkv-lnotice" hidden></div>
  <form>
  <h2>Sign in</h2>
  <input name="username" placeholder="Username" autocomplete="username">
  <input name="password" type="password" placeholder="Password" autocomplete="current-password">
  <button type="submit">Sign in</button>
  <button type="button" class="smkv-lstay" hidden>Keep watching as a guest</button>
  <div class="msg"></div>
  </form>
  <div class="smkv-ldl" hidden><div class="smkv-ldlh">Get the app</div><div class="smkv-ldlrow"></div></div>
  <div class="smkv-lver"></div>
</div></div>`;

  const CSS = `
@supports not selector(::-webkit-scrollbar){*{scrollbar-width:thin;scrollbar-color:rgba(255,255,255,.18) transparent}}
*::-webkit-scrollbar{width:10px;height:10px;background:transparent}
*::-webkit-scrollbar-track,*::-webkit-scrollbar-corner{background:transparent}
*::-webkit-scrollbar-button{display:none;width:0;height:0}
*::-webkit-scrollbar-thumb{background:rgba(255,255,255,.16);border-radius:10px;border:3px solid transparent;background-clip:padding-box;min-height:40px}
*::-webkit-scrollbar-thumb:hover{background-color:rgba(255,255,255,.32)}
*::-webkit-scrollbar-thumb:active{background-color:rgba(255,255,255,.45)}
html,body{margin:0;height:100%;background:#0d0f13;color:#c9cfd8;font:14px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif}
a{color:#7cc4ff;text-decoration:none}
#smkv-app{display:grid;grid-template-columns:230px 1fr;height:100vh}
body.smkv-audio-on #smkv-app{height:calc(100vh - 76px)}
#smkv-side{display:flex;flex-direction:column;border-right:1px solid #1f242d;background:#11141a;min-height:0}
#smkv-side header{display:flex;align-items:center;gap:5px;padding:12px 10px 10px 14px}
#smkv-side header b{color:#fff;font-size:16px;letter-spacing:.3px}
#smkv-side header b[style*="gradient"]{-webkit-background-clip:text;background-clip:text;color:transparent}
.smkv-logo-wrap{position:relative;display:inline-flex;flex:none;margin-right:9px}
#smkv-app #smkv-decor-badge{position:absolute;right:-14px;top:-10px;background:none;border:0;border-radius:0;padding:0;font-size:14px;line-height:1;cursor:pointer;animation:smkv-decor-pop 1.2s ease-out 1;filter:drop-shadow(0 0 4px rgba(255,255,255,.25))}
#smkv-app #smkv-decor-badge:hover{background:none;transform:scale(1.2)}
@keyframes smkv-decor-pop{0%{transform:scale(.2) rotate(-30deg)}60%{transform:scale(1.35) rotate(10deg)}100%{transform:none}}
#smkv-splash{position:fixed;inset:0;z-index:2147483000;background:#000;overflow:hidden;cursor:pointer;animation:smkv-sp-in .5s ease-out}
#smkv-splash.out{opacity:0;transition:opacity .45s}
#smkv-splash .bg{position:absolute;inset:-2%;background:center/cover no-repeat;animation:smkv-sp-zoom calc(var(--secs) + 1.5s) ease-out forwards}
#smkv-splash .shade{position:absolute;inset:0;background:linear-gradient(0deg,rgba(0,0,0,.92) 0%,rgba(0,0,0,.35) 45%,rgba(0,0,0,.1) 70%),linear-gradient(90deg,rgba(0,0,0,.65),transparent 60%)}
#smkv-splash .txt{position:absolute;left:clamp(20px,6vw,90px);right:20px;bottom:clamp(40px,11vh,120px);color:#fff;max-width:900px}
#smkv-splash .txt>*{opacity:0;animation:smkv-sp-up .7s ease-out forwards}
#smkv-splash small{display:block;font-size:12px;letter-spacing:.35em;text-transform:uppercase;color:#cfd6e2;animation-delay:.15s}
#smkv-splash h1{margin:8px 0 6px;font-size:clamp(34px,7vw,84px);line-height:1.02;font-weight:800;letter-spacing:-.01em;text-shadow:0 4px 30px rgba(0,0,0,.6);animation-delay:.3s}
#smkv-splash .meta{font-size:15px;color:#d7dce4;animation-delay:.45s}
#smkv-splash i{display:block;margin-top:10px;font-size:clamp(16px,2.2vw,22px);color:#f0e6c8;animation-delay:.6s}
#smkv-splash .act{display:flex;gap:10px;margin-top:22px;animation-delay:.75s}
#smkv-splash .act button{background:rgba(255,255,255,.14);border:1px solid rgba(255,255,255,.25);color:#fff;border-radius:8px;padding:9px 16px;font-size:14px;cursor:pointer;backdrop-filter:blur(6px)}
#smkv-splash .act button[data-a=open]{background:#fff;color:#111;border-color:#fff;font-weight:600}
#smkv-splash .off{position:absolute;right:18px;bottom:16px;font-size:12px;color:#8b95a5;text-decoration:none}
#smkv-splash .off:hover{color:#fff}
#smkv-splash .bar{position:absolute;left:0;bottom:0;height:3px;background:#4a9eff;width:100%;transform-origin:left;animation:smkv-sp-bar var(--secs) linear forwards}
@keyframes smkv-sp-in{from{opacity:0}}
@keyframes smkv-sp-zoom{from{transform:scale(1.12)}to{transform:scale(1)}}
@keyframes smkv-sp-up{from{opacity:0;transform:translateY(14px)}to{opacity:1;transform:none}}
@keyframes smkv-sp-bar{from{transform:scaleX(0)}to{transform:scaleX(1)}}
@media (prefers-reduced-motion:reduce){#smkv-splash .bg,#smkv-splash .txt>*{animation:none;opacity:1}}
#smkv-splash canvas{position:absolute;inset:0;width:100%;height:100%}
#smkv-splash .logo{position:absolute;inset:0;display:grid;place-items:center;font-size:clamp(56px,12vw,150px);font-weight:800;letter-spacing:-.02em;color:#fff;opacity:0;pointer-events:none}
#smkv-splash.k-terminal{background:radial-gradient(ellipse at center,#14100a 0%,#000 75%)}
#smkv-splash.k-terminal::after{content:"";position:absolute;inset:0;pointer-events:none;background:repeating-linear-gradient(0deg,rgba(0,0,0,.35) 0 1px,transparent 1px 3px)}
#smkv-splash .term{position:absolute;left:clamp(16px,8vw,120px);top:clamp(30px,14vh,160px);right:16px}
#smkv-splash .term pre{margin:0;font:clamp(12px,1.7vw,19px)/1.6 ui-monospace,"Cascadia Mono",Menlo,Consolas,monospace;color:#ffb000;text-shadow:0 0 8px rgba(255,176,0,.6);white-space:pre-wrap}
#smkv-splash.k-terminal .logo{color:#ffb000;text-shadow:0 0 24px rgba(255,176,0,.7);font-family:ui-monospace,Menlo,Consolas,monospace;letter-spacing:.2em}
#smkv-splash.k-terminal.done .logo{animation:smkv-sp-flick .7s steps(6) forwards}
#smkv-splash.k-terminal.done .term{opacity:.25;transition:opacity .4s}
@keyframes smkv-sp-flick{0%{opacity:0}20%{opacity:.8}30%{opacity:.1}55%{opacity:1}70%{opacity:.4}100%{opacity:1}}
#smkv-splash.k-hyperspace{background:#000008}
#smkv-splash .flash{position:absolute;inset:0;background:#fff;opacity:0;pointer-events:none;animation:smkv-sp-flash .9s ease-out var(--jump) forwards}
@keyframes smkv-sp-flash{0%{opacity:0}12%{opacity:.95}100%{opacity:0}}
#smkv-splash.k-hyperspace .logo{text-shadow:0 0 30px #4a9eff,0 0 80px #4a9eff;animation:smkv-sp-logo 1s ease-out calc(var(--jump) + .15s) forwards}
@keyframes smkv-sp-logo{from{opacity:0;transform:scale(.4);filter:blur(10px)}to{opacity:1;transform:none;filter:none}}
#smkv-splash.k-action{background:radial-gradient(ellipse at 50% 120%,#5a1d00 0%,#160600 50%,#000 80%)}
#smkv-splash.k-action .slams{position:absolute;inset:0;display:grid;place-items:center}
#smkv-splash.k-action .slams b{grid-area:1/1;font-size:clamp(40px,9vw,120px);font-weight:900;font-style:italic;letter-spacing:.02em;color:#fff;text-shadow:0 0 30px rgba(255,120,0,.8),4px 4px 0 #ff5a00;opacity:0;animation-name:smkv-sp-slam;animation-timing-function:cubic-bezier(.2,1.4,.4,1)}
#smkv-splash.k-action .slams b.last{font-size:clamp(64px,15vw,190px);color:#ffd27a}
@keyframes smkv-sp-slam{0%{opacity:0;transform:scale(3.2)}18%{opacity:1;transform:scale(1)}80%{opacity:1;transform:scale(1.05)}100%{opacity:0;transform:scale(1.1)}}
#smkv-splash.k-action .slams{animation:smkv-sp-shake var(--step) linear infinite}
@keyframes smkv-sp-shake{0%,16%,100%{transform:none}3%{transform:translate(-9px,5px)}6%{transform:translate(8px,-6px)}9%{transform:translate(-5px,-3px)}12%{transform:translate(4px,4px)}}
#smkv-splash .flare{position:absolute;left:-40%;top:50%;width:80%;height:6px;margin-top:-3px;background:radial-gradient(ellipse at center,rgba(255,220,160,.95),rgba(255,140,0,.35) 40%,transparent 70%);filter:blur(2px);animation:smkv-sp-flare var(--secs) linear forwards}
@keyframes smkv-sp-flare{to{left:70%}}
#smkv-splash.k-horror{background:#000}
#smkv-splash.k-horror canvas{image-rendering:pixelated;opacity:.35;animation:smkv-sp-fl 1.6s steps(1) infinite}
#smkv-splash.k-horror::after{content:"";position:absolute;inset:0;pointer-events:none;box-shadow:inset 0 0 200px 60px #000;background:radial-gradient(ellipse at center,transparent 40%,rgba(90,0,0,.45))}
@keyframes smkv-sp-fl{0%{opacity:.35}7%{opacity:.08}9%{opacity:.5}40%{opacity:.3}43%{opacity:.6}46%{opacity:.25}}
#smkv-splash .glitch{position:absolute;inset:0;display:grid;place-items:center;font-size:clamp(60px,13vw,170px);font-weight:900;color:#d40000;font-family:Georgia,"Times New Roman",serif;letter-spacing:.05em;text-shadow:3px 0 rgba(0,255,255,.35),-3px 0 rgba(255,0,0,.6);animation:smkv-sp-gl 2.2s steps(1) infinite,smkv-sp-in 1.4s ease-in}
#smkv-splash .glitch::before,#smkv-splash .glitch::after{content:attr(data-t);position:absolute;inset:0;display:grid;place-items:center}
#smkv-splash .glitch::before{color:#0ff;opacity:.25;clip-path:inset(30% 0 52% 0);transform:translate(-8px)}
#smkv-splash .glitch::after{color:#f00;opacity:.6;clip-path:inset(62% 0 18% 0);transform:translate(9px)}
@keyframes smkv-sp-gl{0%{transform:none;opacity:1}8%{transform:translate(4px,-2px) skewX(8deg);opacity:.7}10%{transform:none;opacity:1}47%{opacity:.15}49%{opacity:1}73%{transform:translate(-6px,1px);opacity:.85}75%{transform:none}}
#smkv-splash .whisper{position:absolute;left:0;right:0;bottom:22%;text-align:center;color:#9a1b1b;font:italic clamp(14px,2vw,20px) Georgia,serif;letter-spacing:.2em;opacity:0;animation:smkv-sp-up 1.2s ease-out 1s forwards}
@media (prefers-reduced-motion:reduce){#smkv-splash .slams,#smkv-splash .glitch,#smkv-splash.k-horror canvas{animation:none}}
#smkv-decor{position:fixed;inset:0;width:100vw;height:100vh;pointer-events:none;z-index:28;display:none}
body.smkv-decor-horror #smkv-decor{box-shadow:inset 0 0 140px rgba(110,0,0,.55)}
.smkv-sp{flex:1}
button{font:inherit}
#smkv-app button,#smkv-login button,#smkv-watch button,#smkv-abar button,#smkv-detail button{background:#1c212a;color:#c9cfd8;border:1px solid #2a313c;border-radius:6px;padding:5px 9px;cursor:pointer;font:inherit}
#smkv-app button:hover,#smkv-detail button:hover{background:#262c37}
button.smkv-primary,#smkv-detail .smkv-play{background:#2b6fd6!important;border-color:#2b6fd6!important;color:#fff!important}
#smkv-admin{font-size:13px}
#smkv-admin[hidden]{display:none}
#smkv-nav{display:flex;flex-direction:column;padding:4px 8px;overflow:auto}
#smkv-nav a{color:#c9cfd8;padding:8px 10px;border-radius:7px;display:flex;gap:6px;align-items:center}
#smkv-nav a:hover{background:#181c24}
#smkv-nav a.on{background:#1b2533;color:#fff}
.smkv-modes{display:flex;gap:4px;background:#0c0f14;border:1px solid #1f242d;border-radius:9px;padding:3px;margin:2px 0 10px}
.smkv-navh{font-size:11px;text-transform:uppercase;letter-spacing:.06em;color:#6f7988;padding:12px 10px 4px}
#smkv-nav details.smkv-ngrp>summary{list-style:none;display:flex;gap:8px;align-items:center;padding:7px 10px;border-radius:7px;color:#c9cfd8;cursor:pointer;user-select:none}
#smkv-nav details.smkv-ngrp>summary::-webkit-details-marker{display:none}
#smkv-nav details.smkv-ngrp>summary::before{content:'▸';color:#6f7988;font-size:11px;width:10px;transition:transform .15s}
#smkv-nav details.smkv-ngrp[open]>summary::before{transform:rotate(90deg)}
#smkv-nav details.smkv-ngrp>summary:hover{background:#1a1f27}
#smkv-nav details.smkv-ngrp>summary .smkv-gn{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-weight:500}
#smkv-nav details.smkv-ngrp>a{padding-left:38px}
#smkv-nav .smkv-modes a{flex:1;justify-content:center;padding:7px 6px;border-radius:6px;font-weight:600}
#smkv-nav .smkv-modes a.on{background:#2b6fd6;color:#fff}
body.smkv-music-mode #smkv-nav .smkv-modes a.on{background:#c2417a}
body.smkv-music-mode #smkv-nav a.on:not(.smkv-modes a){background:#2c1b26}
.smkv-navsep{height:1px;background:#1f242d;margin:8px 4px}
#smkv-mini{margin:auto 10px 10px;display:flex;align-items:center;gap:8px;background:#1a1420;border:1px solid #3a2333;border-radius:10px;padding:8px 10px;cursor:pointer}
#smkv-mini[hidden]{display:none}
#smkv-mini div{flex:1;min-width:0;display:flex;flex-direction:column}
#smkv-mini b,#smkv-mini div span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-size:12.5px}
#smkv-mini div span{color:#8b95a5;font-size:11.5px}
#smkv-mini button{background:#fff!important;color:#000!important;border-radius:50%!important;width:28px;height:28px;padding:0!important;font-size:11px}
body.smkv-video-mode #smkv-abar{display:none!important}
body.smkv-video-mode.smkv-audio-on #smkv-app{height:100vh}
#smkv-acover,.smkv-ainfo{cursor:pointer}
.smkv-npbanner{display:flex;gap:14px;align-items:center;background:linear-gradient(90deg,#2a1622,#151920);border:1px solid #3a2333;border-radius:12px;padding:12px;margin:14px 0;color:#e6e9ee;max-width:560px}
.smkv-npbanner .smkv-poster{width:72px;flex:none}
.smkv-now{display:flex;gap:28px;align-items:center;margin:22px 0 10px;flex-wrap:wrap}
.smkv-now .smkv-poster.big{width:min(300px,70vw);flex:none;box-shadow:0 18px 50px rgba(0,0,0,.55)}
.smkv-now-info{flex:1 1 300px;min-width:300px;max-width:620px}
.smkv-now-info h2{font-size:28px;margin:4px 0}
#smkv-np-seek{width:100%;margin:0}
.smkv-now-info>.smkv-seekfx{margin-top:18px}
.smkv-np-times{display:flex;justify-content:space-between;color:#8b95a5;font-size:12px}
.smkv-np-btns{display:flex;gap:12px;align-items:center;margin-top:10px;flex-wrap:wrap}
#smkv-np-lyrb:not(.on){opacity:.4;filter:grayscale(1)}
.smkv-np-btns button{background:transparent!important;border:none!important;font-size:22px!important;color:#c9cfd8!important}
.smkv-np-btns button.on{color:#ff7eb6!important}
.smkv-lyrics{flex:1 1 320px;min-width:260px;max-width:520px;align-self:stretch;display:flex;flex-direction:column;background:linear-gradient(180deg,rgba(255,255,255,.035),rgba(255,255,255,.015));border:1px solid #1f242d;border-radius:16px;padding:6px 4px 8px;min-height:300px;max-height:min(62vh,460px)}
.smkv-lyr-lines{flex:1;overflow-y:auto;padding:28% 18px 40%;scrollbar-width:none;-webkit-mask-image:linear-gradient(180deg,transparent,#000 18%,#000 80%,transparent);mask-image:linear-gradient(180deg,transparent,#000 18%,#000 80%,transparent)}
.smkv-lyr-lines::-webkit-scrollbar{display:none}
#smkv-lf{position:fixed;inset:0;z-index:60;background:#05060a;color:#fff;overflow:hidden;font-family:system-ui,'Segoe UI',sans-serif;cursor:none}
#smkv-lf.ui{cursor:default}
#smkv-lf .lf-bg{position:absolute;inset:-40px;background:center/cover no-repeat;filter:blur(34px) brightness(.38) saturate(1.3);transform:scale(calc(1.05 + var(--bass,0)*.06));transition:transform .12s}
#smkv-lf .lf-cv{position:absolute;inset:0;width:100%;height:100%}
#smkv-lf .lf-fx{position:absolute;inset:0;pointer-events:none}
#smkv-lf .lf-stage{position:absolute;inset:0;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:6vh 7vw;text-align:center}
#smkv-lf .lf-line{font-size:clamp(28px,6.2vw,92px);font-weight:800;line-height:1.15;max-width:92vw;word-break:break-word}
#smkv-lf .lf-tr{font-size:clamp(16px,2.6vw,36px);opacity:.75;margin-top:2.2vh;max-width:85vw}
#smkv-lf .lf-next{font-size:clamp(16px,2.4vw,32px);opacity:.3;margin-top:5vh;font-weight:700}
#smkv-lf .lf-prev{opacity:.35}
#smkv-lf .lf-gap{opacity:.5}
#smkv-lf .lf-bar{position:absolute;left:0;right:0;top:0;display:flex;align-items:center;gap:10px;padding:14px 18px;background:linear-gradient(180deg,rgba(0,0,0,.7),transparent);opacity:0;transition:opacity .3s;font-size:14px;flex-wrap:wrap}
#smkv-lf.ui .lf-bar{opacity:1}
#smkv-lf .lf-bar .lf-sp{flex:1}
#smkv-lf .lf-bar select,#smkv-lf .lf-bar button{background:rgba(20,22,28,.85);color:#e8ecf2;border:1px solid #3a4250;border-radius:6px;padding:5px 9px;font:inherit;cursor:pointer}
#smkv-lf .lf-song span{opacity:.65;margin-left:6px}
#smkv-lf.kick .lf-stage{animation:lf-kick .18s}
@keyframes lf-kick{0%{transform:scale(1)}40%{transform:scale(1.035)}100%{transform:scale(1)}}
/* pop-punk: words slam in, tilted, on torn colour blocks, halftone dots, the screen shakes on the drums */
#smkv-lf[data-style=punk]{background:#111}
#smkv-lf[data-style=punk] .lf-fx{background:radial-gradient(rgba(255,255,255,.09) 1.2px,transparent 1.6px) 0 0/9px 9px}
#smkv-lf[data-style=punk] .lf-line{font-family:Impact,'Anton','Arial Black','Haettenschweiler',sans-serif;font-weight:900;text-transform:uppercase;letter-spacing:.01em;font-size:clamp(34px,8vw,128px);line-height:1.02}
#smkv-lf[data-style=punk] .lf-line .w{display:inline-block;opacity:0;transform:scale(2.4) rotate(var(--r));margin:0 .08em;text-shadow:.06em .06em 0 #000,-.02em -.02em 0 var(--c)}
#smkv-lf[data-style=punk] .lf-line .w.on{opacity:1;transform:rotate(var(--r));transition:transform .16s cubic-bezier(.2,1.6,.4,1),opacity .08s}
#smkv-lf[data-style=punk] .lf-line .w.blk{background:var(--c);color:#111;padding:0 .14em;text-shadow:none;clip-path:polygon(2% 6%,98% 0,100% 92%,4% 100%,0 40%)}
#smkv-lf[data-style=punk].kick .lf-stage{animation:lf-shake .2s}
@keyframes lf-shake{0%,100%{transform:translate(0)}20%{transform:translate(-8px,4px) rotate(-.6deg)}40%{transform:translate(7px,-5px)}60%{transform:translate(-5px,-3px) rotate(.5deg)}80%{transform:translate(4px,5px)}}
/* glitch: split colours, sliced, scrambled letters, scanlines */
#smkv-lf[data-style=glitch]{background:#07070b}
#smkv-lf[data-style=glitch] .lf-fx{background:repeating-linear-gradient(0deg,rgba(255,255,255,.05) 0 1px,transparent 1px 3px)}
#smkv-lf[data-style=glitch] .lf-line{font-family:'Courier New',monospace;position:relative;letter-spacing:.02em}
#smkv-lf[data-style=glitch] .lf-line::before,#smkv-lf[data-style=glitch] .lf-line::after{content:attr(data-text);position:absolute;inset:0;pointer-events:none}
#smkv-lf[data-style=glitch] .lf-line::before{color:#ff004c;transform:translate(calc(-3px - var(--bass)*10px),0);clip-path:inset(10% 0 55% 0);animation:lf-g1 2.3s infinite steps(1)}
#smkv-lf[data-style=glitch] .lf-line::after{color:#00e5ff;transform:translate(calc(3px + var(--bass)*10px),0);clip-path:inset(55% 0 8% 0);animation:lf-g2 1.7s infinite steps(1)}
@keyframes lf-g1{0%{clip-path:inset(10% 0 55% 0)}30%{clip-path:inset(40% 0 30% 0)}60%{clip-path:inset(70% 0 5% 0)}80%{clip-path:inset(5% 0 80% 0)}}
@keyframes lf-g2{0%{clip-path:inset(55% 0 8% 0)}25%{clip-path:inset(20% 0 60% 0)}55%{clip-path:inset(80% 0 2% 0)}85%{clip-path:inset(35% 0 40% 0)}}
#smkv-lf[data-style=glitch] .sc{color:#7cf;opacity:.8}
#smkv-lf[data-style=glitch].kick .lf-line{animation:lf-jit .15s steps(2)}
@keyframes lf-jit{0%{transform:translate(6px,-2px) skewX(8deg)}50%{transform:translate(-6px,2px) skewX(-6deg)}100%{transform:none}}
/* matrix: green, decoding from falling glyphs */
#smkv-lf[data-style=matrix] .lf-bg{display:none}
#smkv-lf[data-style=matrix] .lf-line{font-family:'Courier New',monospace;color:#b9ffc9;text-shadow:0 0 8px #00ff66,0 0 22px #00aa44;background:rgba(0,0,0,.55);padding:.15em .4em;border-radius:6px}
#smkv-lf[data-style=matrix] .sc{color:#00ff66;opacity:.7}
#smkv-lf[data-style=matrix] .lf-tr{color:#7dffa6;font-family:'Courier New',monospace}
/* karaoke: each word fills as it's sung */
#smkv-lf[data-style=karaoke] .lf-line .w{background:linear-gradient(90deg,#ffd84d var(--p,0%),rgba(255,255,255,.38) var(--p,0%));-webkit-background-clip:text;background-clip:text;color:transparent;-webkit-text-stroke:.5px rgba(0,0,0,.25)}
/* neon: glowing tubes over a synthwave grid */
#smkv-lf[data-style=neon]{background:linear-gradient(180deg,#120024 0%,#2a0040 55%,#07000f 62%)}
#smkv-lf[data-style=neon] .lf-bg{display:none}
#smkv-lf[data-style=neon] .lf-stage{justify-content:flex-start;padding-top:16vh}
#smkv-lf[data-style=neon] .lf-line{color:#fff;text-shadow:0 0 4px #fff,0 0 calc(10px + var(--bass)*30px) #ff2bd6,0 0 calc(24px + var(--bass)*40px) #ff2bd6,0 0 48px #7a00ff;animation:lf-flick 4s infinite}
#smkv-lf[data-style=neon] .lf-tr{color:#7ff6ff;text-shadow:0 0 8px #00e5ff}
@keyframes lf-flick{0%,19%,22%,62%,64%,100%{opacity:1}20%,63%{opacity:.55}}
/* typewriter: a terminal, letter by letter, the lines before scrolling up */
#smkv-lf[data-style=typewriter]{background:#0b0c0a}
#smkv-lf[data-style=typewriter] .lf-bg{display:none}
#smkv-lf[data-style=typewriter] .lf-fx{background:radial-gradient(ellipse at center,transparent 60%,rgba(0,0,0,.6)),repeating-linear-gradient(0deg,rgba(255,176,0,.04) 0 1px,transparent 1px 3px)}
#smkv-lf[data-style=typewriter] .lf-stage{align-items:flex-start;text-align:left;justify-content:flex-end;padding-bottom:30vh}
#smkv-lf[data-style=typewriter] .lf-line,#smkv-lf[data-style=typewriter] .lf-prev{font-family:'Courier New',monospace;color:#ffb000;text-shadow:0 0 6px rgba(255,176,0,.6);font-weight:700}
#smkv-lf[data-style=typewriter] .lf-line{font-size:clamp(24px,4.4vw,64px)}
#smkv-lf[data-style=typewriter] .lf-prev{font-size:clamp(16px,2.4vw,32px);opacity:.45;margin-bottom:2vh}
#smkv-lf[data-style=typewriter] .cur{animation:lf-blink 1s steps(1) infinite}
@keyframes lf-blink{50%{opacity:0}}
/* minimal: big, clean, fading in */
#smkv-lf[data-style=minimal] .lf-stage.in .lf-line{animation:lf-fade .55s ease-out}
@keyframes lf-fade{from{opacity:0;filter:blur(10px);transform:translateY(18px)}to{opacity:1;filter:none;transform:none}}
#smkv-lf[data-style=punk] .lf-stage.in .lf-tr,#smkv-lf[data-style=karaoke] .lf-stage.in .lf-line{animation:lf-fade .35s ease-out}

/* blood: dark red lettering, splatters on the drums, drips, a red flash */
#smkv-lf[data-style=blood]{background:#0c0101}
#smkv-lf[data-style=blood] .lf-bg{filter:blur(30px) brightness(.25) saturate(.6) sepia(.6) hue-rotate(-30deg)}
#smkv-lf[data-style=blood] .lf-fx{background:radial-gradient(ellipse at center,transparent 45%,rgba(0,0,0,.85))}
#smkv-lf[data-style=blood] .lf-line{font-family:DelosMetal,Impact,'Arial Black',sans-serif;font-weight:400;color:#c40c0c;text-shadow:0 2px 0 #3a0000,0 0 18px rgba(255,0,0,.35);font-size:clamp(34px,7.4vw,118px);letter-spacing:.02em}
#smkv-lf[data-style=blood] .lf-line .w{display:inline-block;opacity:0;transform:scale(1.25);filter:blur(2px)}
#smkv-lf[data-style=blood] .lf-line .w.on{opacity:1;transform:none;filter:none;transition:all .14s ease-out}
#smkv-lf[data-style=blood] .lf-tr{color:#ff6b6b}
#smkv-lf[data-style=blood].kick .lf-fx{animation:lf-red .3s ease-out}
@keyframes lf-red{0%{background-color:rgba(180,0,0,.35)}100%{background-color:transparent}}
#smkv-lf[data-style=blood].kick .lf-stage{animation:lf-shake .2s}
/* cult: blackletter, pale as bone, candlelight, out of the dark */
#smkv-lf[data-style=cult]{background:#030203}
#smkv-lf[data-style=cult] .lf-bg{filter:blur(40px) brightness(.18) grayscale(.8)}
#smkv-lf[data-style=cult] .lf-fx{background:radial-gradient(ellipse at center,transparent 35%,rgba(0,0,0,.9))}
#smkv-lf[data-style=cult] .lf-line{font-family:DelosFraktur,'Old English Text MT',serif;font-weight:400;color:#e9e1d2;font-size:clamp(34px,7vw,112px);text-shadow:0 0 6px rgba(255,150,60,.5),0 0 calc(14px + var(--bass)*30px) rgba(255,80,20,.45);animation:lf-candle 3.2s infinite}
#smkv-lf[data-style=cult] .lf-line .w{display:inline-block;opacity:0;filter:blur(8px);transform:translateY(10px)}
#smkv-lf[data-style=cult] .lf-line .w.on{opacity:1;filter:none;transform:none;transition:all .7s ease-out}
#smkv-lf[data-style=cult] .lf-tr{font-family:Georgia,serif;font-style:italic;color:#b9a98f}
@keyframes lf-candle{0%,100%{opacity:1}45%{opacity:.88}50%{opacity:.97}72%{opacity:.9}}
/* doom: an old horror reel — sepia, grain, scratches, the light breathing, a heavy title card */
#smkv-lf[data-style=doom]{background:#120d08}
#smkv-lf[data-style=doom] .lf-bg{filter:blur(18px) sepia(1) brightness(.35) contrast(1.2)}
#smkv-lf[data-style=doom] .lf-stage{filter:brightness(var(--flick,1)) sepia(.5)}
#smkv-lf[data-style=doom] .lf-fx{background:radial-gradient(ellipse at center,transparent 40%,rgba(0,0,0,.9))}
#smkv-lf[data-style=doom] .lf-line{font-family:DelosFraktur,'Times New Roman',serif;color:#e8d9b8;font-size:clamp(36px,7.6vw,124px);text-shadow:0 3px 0 #000,0 0 24px rgba(0,0,0,.9);letter-spacing:.02em}
#smkv-lf[data-style=doom] .lf-stage.in .lf-line{animation:lf-slow 1.6s ease-out}
@keyframes lf-slow{from{opacity:0;transform:scale(1.08)}to{opacity:1;transform:none}}
#smkv-lf[data-style=doom].kick .lf-stage{animation:lf-jolt .25s}
@keyframes lf-jolt{0%,100%{transform:none}30%{transform:translateY(-6px)}60%{transform:translateY(3px)}}
#smkv-lf[data-style=doom] .lf-tr{color:#cdb98f;font-family:Georgia,serif}
#smkv-lf[data-bg=dark] .lf-bg{background-image:none!important}
@media (prefers-reduced-motion:reduce){#smkv-lf *{animation-duration:.01s!important}}

.smkv-lyr-lines p{margin:0;padding:7px 6px;font-size:21px;font-weight:700;line-height:1.3;color:rgba(255,255,255,.32);cursor:pointer;border-radius:8px;transition:color .25s,transform .25s;transform-origin:left center}
.smkv-lyr-lines p:hover{color:rgba(255,255,255,.6)}
.smkv-lyr-lines p.on{color:#fff;transform:scale(1.03)}
.smkv-lyr-lines p.gap{font-size:16px}
.smkv-lyr-lines.plain{white-space:pre-wrap;font-size:16px;line-height:1.7;color:#d6dbe3;padding:16px 18px;-webkit-mask-image:none;mask-image:none}
.smkv-lyrics[hidden]{display:none}
.smkv-lyr-src{font-size:11px;color:#6f7988;text-align:center;padding-top:4px}
.smkv-lyr-msg{margin:auto;text-align:center;line-height:1.8}
.smkv-np-btns button.big{background:#fff!important;color:#000!important;border-radius:50%!important;width:56px;height:56px;font-size:20px!important}
.smkv-tracks tr.played td{opacity:.55}
.smkv-pageh{margin:18px 0 12px}
.smkv-rqsearch{display:flex;gap:10px;align-items:center;max-width:760px;margin-bottom:6px}
.smkv-seg{display:flex;background:#151920;border:1px solid #2a313c;border-radius:9px;padding:3px;flex:none}
.smkv-seg button{background:transparent;border:0;color:#aab3c0;padding:6px 12px;border-radius:6px;cursor:pointer;font:inherit;font-size:13px;white-space:nowrap}
.smkv-seg button.on{background:#2a313c;color:#fff}
.smkv-rqgrid{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:16px;margin:14px 0 20px}
.smkv-rqc .smkv-poster img{width:100%;height:100%;object-fit:cover}
.smkv-rqct{font-size:13px;margin:7px 0 6px;line-height:1.3;overflow:hidden;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical}
.smkv-rqcb{font-size:12px}.smkv-rqcb button{width:100%;font-size:12.5px;padding:6px 8px}
.smkv-rqs{display:flex;flex-direction:column;gap:10px;margin-bottom:16px}
.smkv-rq{display:flex;gap:14px;align-items:flex-start;background:#12161d;border:1px solid #1f242d;border-radius:12px;padding:10px;position:relative}
.smkv-rq.new{border-color:#3b6fd6;box-shadow:0 0 0 1px #3b6fd6 inset}
.smkv-rqnew{position:absolute;top:6px;left:6px;background:#3b6fd6;color:#fff;font-size:10px;font-weight:700;letter-spacing:.06em;padding:2px 6px;border-radius:6px}
.smkv-rqp{width:64px;flex:none;aspect-ratio:2/3;border-radius:7px;overflow:hidden;background:#1a2029;display:flex;align-items:center;justify-content:center}
.smkv-rqp img{width:100%;height:100%;object-fit:cover}
.smkv-rqb{flex:1;min-width:0}
.smkv-rqt{font-size:15px}
.smkv-rqm{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-top:5px;font-size:12.5px}
.smkv-rqm .smkv-av{vertical-align:-3px}
.smkv-rqo{font-size:12.5px;margin-top:6px;overflow:hidden;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical}
.smkv-rqnote{font-size:13px;margin-top:6px;color:#d6dbe3}
.smkv-rqa{display:flex;gap:6px;align-items:center;flex:none;flex-wrap:wrap;justify-content:flex-end}
.smkv-vote.on{border-color:#3b6fd6;background:#1b2a45;color:#cfe0ff}
.smkv-rqpill{display:inline-block;font-size:11.5px;font-weight:600;padding:2px 8px;border-radius:20px;background:#2a313c;color:#d6dbe3;white-space:nowrap}
.smkv-rqpill.pending{background:#3a3218;color:#ffd77a}.smkv-rqpill.approved{background:#1b2a45;color:#9cc2ff}
.smkv-rqpill.available{background:#163222;color:#7fe0a5}.smkv-rqpill.declined{background:#3a1c1c;color:#ff9a9a}
.smkv-rqdecl summary{cursor:pointer;list-style:none}
@media (max-width:600px){.smkv-rq{flex-wrap:wrap}.smkv-rqa{width:100%;justify-content:flex-start}.smkv-rqsearch{flex-wrap:wrap}.smkv-rqgrid{grid-template-columns:repeat(auto-fill,minmax(110px,1fr))}}
.smkv-dlform{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:6px}
.smkv-dlform input[name=source]{flex:1;min-width:260px}
.smkv-dlform input,.smkv-dlform select{background:#151920;color:#e6e9ee;border:1px solid #2a313c;border-radius:6px;padding:7px 9px;font:inherit}
.smkv-tfile{position:relative;overflow:hidden;background:#1c212a;border:1px solid #2a313c;border-radius:6px;padding:6px 10px;cursor:pointer;white-space:nowrap;max-width:200px;text-overflow:ellipsis}
.smkv-tfile input{position:absolute;inset:0;opacity:0;cursor:pointer}
.smkv-dl{background:#141820;border:1px solid #20262f;border-radius:10px;padding:10px 12px;margin:8px 0}
.smkv-dlg{background:#10141a;border:1px solid #232a34;border-radius:12px;padding:0 12px;margin:8px 0}
.smkv-dlg[open]{padding-bottom:4px}
.smkv-dlg.failed{border-color:#5a2a2a}
.smkv-dlg>summary{list-style:none;display:flex;flex-wrap:wrap;align-items:center;gap:8px 10px;padding:11px 0;cursor:pointer;user-select:none}
.smkv-dlg>summary::-webkit-details-marker{display:none}
.smkv-dlg>summary::before{content:'▸';color:#6f7988;font-size:12px;width:10px;transition:transform .15s}
.smkv-dlg[open]>summary::before{transform:rotate(90deg)}
.smkv-dlgh{flex:1;min-width:220px;display:flex;flex-direction:column;gap:2px;word-break:break-word}
.smkv-dlgb{display:flex;gap:6px;flex-wrap:wrap}
.smkv-dlg>summary .smkv-pbar{flex-basis:100%;margin:0}
.smkv-dlg .smkv-dl{margin:6px 0 6px 18px}
.smkv-dlg.alldone>summary .smkv-pbar i{background:#3ecf8e}
.smkv-ep.smkv-skel{cursor:default;opacity:.55;outline:1px dashed #2a313c;outline-offset:-1px}
.smkv-ep.smkv-skel:hover{background:transparent}
.smkv-ep.smkv-skel .smkv-still{background:repeating-linear-gradient(135deg,#171b22 0 10px,#1b2028 10px 20px)}
.smkv-ep.smkv-skel .smkv-still span{color:#5d6675;font-size:22px}
.smkv-ep.smkv-skel.future{opacity:.4}
.smkv-miss{color:#f5a623}
.smkv-pager{display:flex;align-items:center;gap:6px;flex-wrap:wrap;justify-content:center;margin:12px 0;font-size:13px}
.smkv-pager button{min-width:32px}
.smkv-pager button:disabled{opacity:.35;cursor:default}
.smkv-pager select{background:#151920;color:#c9cfd8;border:1px solid #2a313c;border-radius:6px;padding:3px 6px}
.smkv-pager button.on{background:#2b6fd6 !important;border-color:#2b6fd6 !important;color:#fff !important}
.smkv-pager .smkv-pgn{color:#8a93a3;margin:0 6px}
.smkv-lpg.top{margin-top:6px}
.smkv-count{color:#8a93a3;font-size:13px;margin:4px 0 -4px}
/* ---- party */
#smkv-party{position:fixed;right:12px;top:12px;bottom:88px;width:330px;z-index:18;display:flex;flex-direction:column;background:rgba(16,20,27,.97);border:1px solid #2a313c;border-radius:14px;box-shadow:0 10px 40px rgba(0,0,0,.5);overflow:hidden;color:#c9cfd8;font-size:13.5px}
#smkv-party[hidden]{display:none}
#smkv-party.min{top:auto;bottom:96px;width:auto;background:transparent;border:none;box-shadow:none}
.smkv-pmin{background:#3b2a6e!important;border:1px solid #7b5cd6!important;color:#fff!important;border-radius:20px!important;padding:8px 14px!important;box-shadow:0 6px 20px rgba(0,0,0,.4)}
#smkv-party header{display:flex;gap:8px;align-items:flex-start;padding:12px 12px 8px;border-bottom:1px solid #20262f}
#smkv-party header>div{flex:1;min-width:0}
#smkv-party header b{font-size:15px}
#smkv-party button{background:#1c212a;color:#c9cfd8;border:1px solid #2a313c;border-radius:7px;padding:4px 9px;cursor:pointer;font:inherit}
#smkv-party button.smkv-primary{background:#3b6fd6;border-color:#3b6fd6;color:#fff}
#smkv-party button.smkv-danger{background:#5a1f24;border-color:#7a2a30;color:#ffb3b8}
.smkv-pnow{padding:8px 12px;border-bottom:1px solid #20262f;display:flex;flex-direction:column;gap:4px}
.smkv-pnow a{color:#8ab4ff}
.smkv-pmembers{display:flex;flex-wrap:wrap;gap:6px;padding:8px 12px;align-items:center}
.smkv-pmem{position:relative;display:inline-flex}
.smkv-pmem i{position:absolute;top:-9px;left:6px;font-style:normal;font-size:11px}
.smkv-pmem button{position:absolute;top:-6px;right:-8px;padding:0 4px!important;font-size:10px!important;line-height:14px;border-radius:50%!important;display:none}
.smkv-pmem:hover button{display:block}
.smkv-pinv{border-radius:50%!important;width:26px;height:26px;padding:0!important}
.smkv-preqs{padding:4px 12px 8px;display:flex;flex-direction:column;gap:6px}
.smkv-preqs>div{display:flex;align-items:center;gap:6px;flex-wrap:wrap;background:#1a2233;border-radius:8px;padding:6px 8px}
.smkv-pmsgs{flex:1;overflow:auto;padding:8px 12px;display:flex;flex-direction:column;gap:7px;border-top:1px solid #20262f}
.smkv-pm{display:flex;gap:7px;align-items:flex-start;line-height:1.4;word-break:break-word}
.smkv-pm b{color:#e6e9ee}
.smkv-pm.me b{color:#8ab4ff}
.smkv-pm.sys{color:#7d8696;font-size:12px;justify-content:center;text-align:center}
.smkv-preact{display:flex;justify-content:space-between;padding:6px 10px;border-top:1px solid #20262f}
.smkv-preact button{background:transparent!important;border:none!important;font-size:19px!important;padding:2px 4px!important;transition:transform .1s}
.smkv-preact button:hover{transform:scale(1.25)}
.smkv-psend{display:flex;gap:6px;padding:8px 10px}
.smkv-psend input{flex:1;background:#0d1015;border:1px solid #2a313c;border-radius:8px;color:#e6e9ee;padding:7px 10px;font:inherit;min-width:0}
#smkv-party footer{display:flex;gap:6px;padding:8px 10px;border-top:1px solid #20262f;flex-wrap:wrap}
#smkv-floats{position:fixed;inset:0;pointer-events:none;z-index:19;overflow:hidden}
.smkv-float{position:absolute;bottom:90px;display:flex;flex-direction:column;align-items:center;animation:smkvfloat 3.2s ease-out forwards}
.smkv-float span{font-size:38px;filter:drop-shadow(0 2px 6px rgba(0,0,0,.5))}
.smkv-float small{font-size:11px;color:#fff;background:rgba(0,0,0,.55);border-radius:8px;padding:0 6px}
@keyframes smkvfloat{0%{transform:translateY(0) scale(.6);opacity:0}12%{opacity:1;transform:translateY(-40px) scale(1.1)}100%{transform:translateY(-55vh) scale(1);opacity:0}}
#smkv-pnotes{position:fixed;top:14px;left:50%;transform:translateX(-50%);z-index:60;display:flex;flex-direction:column;gap:8px;width:min(440px,92vw)}
.smkv-pnote{background:#1a2030;border:1px solid #7b5cd6;border-radius:12px;padding:10px 12px;box-shadow:0 8px 28px rgba(0,0,0,.5);color:#e6e9ee;display:flex;flex-direction:column;gap:8px;font-size:14px}
.smkv-pnb{display:flex;gap:6px;justify-content:flex-end}
.smkv-pnote button{background:#262d3a;color:#e6e9ee;border:1px solid #333c4b;border-radius:7px;padding:5px 11px;cursor:pointer;font:inherit}
.smkv-pnote button.smkv-primary{background:#7b5cd6;border-color:#7b5cd6}
.smkv-pcard{display:flex;gap:12px;align-items:center;background:#141820;border:1px solid #20262f;border-radius:12px;padding:12px;margin:8px 0}
.smkv-pcl{display:flex;gap:10px;flex:1;min-width:0}
.smkv-pcl>div{display:flex;flex-direction:column;gap:3px;min-width:0}
.smkv-pav{display:flex;gap:3px;margin-top:3px}
.smkv-tag{font-size:11px;background:#3b2a6e;color:#d6c8ff;border-radius:8px;padding:1px 7px}
.smkv-pform{display:flex;flex-direction:column;gap:10px;margin-top:10px}
.smkv-pform label{display:flex;flex-direction:column;gap:4px}
.smkv-pform label.smkv-check{flex-direction:row;align-items:center}
.smkv-nres{max-height:200px;overflow:auto;display:flex;flex-direction:column}
.smkv-nres>div{padding:6px 8px;border-radius:6px;cursor:pointer}
.smkv-nres>div:hover{background:#1c2638}
.smkv-askj{background:none!important;border:none!important;padding:0 2px!important;font-size:14px;cursor:pointer;margin-left:4px;vertical-align:1px}
.smkv-askj:hover{transform:scale(1.2)}
body.smkv-in-party:not(.smkv-party-min).smkv-watching #smkv-watch{padding-right:350px}
body.smkv-in-party:not(.smkv-party-min) #smkv-browse{padding-right:350px}
.smkv-pcl .smkv-pav{display:flex!important;flex-direction:row!important;flex-wrap:wrap;gap:3px}
@media (max-width:820px){#smkv-party{left:8px;right:8px;width:auto;top:auto;height:52vh}body.smkv-in-party.smkv-watching #smkv-watch,body.smkv-in-party #smkv-browse{padding-right:0}}
.smkv-splitrow{display:flex;gap:8px;align-items:flex-start;padding:6px 0;cursor:pointer;line-height:1.4}
.smkv-splitrow input{margin-top:3px}
.smkv-topmusic{display:grid;gap:6px 22px}
.smkv-topmusic h4{margin:6px 0 2px;font-weight:600;font-size:13px}
.smkv-topsongs a{display:flex;align-items:center;gap:10px;padding:6px 4px;border-radius:8px;color:inherit;text-decoration:none}
.smkv-topsongs a:hover{background:rgba(255,255,255,.05)}
.smkv-topsongs b{width:18px;text-align:right;color:#8b95a5;font-weight:600}
.smkv-topsongs img,.smkv-topsongs i{width:40px;height:40px;border-radius:6px;object-fit:cover;flex:none;display:grid;place-items:center;background:#1c2230;font-style:normal}
.smkv-topsongs a>span{flex:1;min-width:0;display:flex;flex-direction:column}
.smkv-topsongs a>span>span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
#smkv-inst{position:fixed;left:10px;right:10px;bottom:calc(var(--mtabs, 0px) + 12px + env(safe-area-inset-bottom));z-index:38;display:flex;align-items:center;gap:10px;padding:10px 10px 10px 12px;border-radius:14px;background:#1d2430;border:1px solid #2c3546;box-shadow:0 10px 30px rgba(0,0,0,.45);animation:smkv-instin .25s ease-out}
#smkv-inst img{width:40px;height:40px;border-radius:10px;flex:none}
#smkv-inst>div{flex:1;min-width:0;display:flex;flex-direction:column;line-height:1.3}
#smkv-inst>div span{font-size:12.5px;color:#8b95a5}
#smkv-inst .smkv-primary{flex:none;padding:8px 14px}
.smkv-instx{flex:none;background:none!important;border:0!important;color:#8b95a5;font-size:16px;padding:6px 8px!important}
@keyframes smkv-instin{from{transform:translateY(20px);opacity:0}}
.smkv-isteps{padding-left:20px;line-height:1.7}
.smkv-ishare{display:inline-block;border:1px solid #556;border-radius:4px;padding:0 4px;font-size:12px}
#smkv-selbar{position:sticky;bottom:12px;z-index:5;display:flex;gap:8px;align-items:center;flex-wrap:wrap;background:#1a2030;border:1px solid #3b6fd6;border-radius:12px;padding:10px 14px;margin-top:16px;box-shadow:0 6px 24px rgba(0,0,0,.45)}
#smkv-selbar span{flex:1;min-width:140px}
#smkv-selbtn.on{background:#2a4a7a!important;border-color:#3b6fd6!important;color:#fff!important}
.smkv-pickwrap{position:relative;border-radius:10px;outline:2px solid transparent;outline-offset:3px}
.smkv-pickwrap::after{content:'';position:absolute;top:8px;left:8px;width:20px;height:20px;border-radius:6px;border:2px solid #fff;background:rgba(0,0,0,.45);pointer-events:none}
.smkv-pickwrap.picked{outline-color:#3b6fd6}
.smkv-pickwrap.picked::after{content:'✓';background:#3b6fd6;border-color:#3b6fd6;color:#fff;font-size:13px;line-height:20px;text-align:center}
.smkv-item.picked{background:#1c2638;outline:1px solid #3b6fd6}
.smkv-pick{margin-right:8px;vertical-align:-2px;pointer-events:none}
#smkv-whoami{display:flex;align-items:center;gap:7px;margin:0 10px 8px;padding:6px 8px;border-radius:10px;background:rgba(255,255,255,.04);cursor:pointer;min-width:0;flex-wrap:wrap}
#smkv-whoami:hover{background:rgba(255,255,255,.08)}
#smkv-whoami b{font-size:13px;color:#e8ecf2;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:110px}
.smkv-roles{display:inline-flex;flex-wrap:wrap;gap:4px}
.smkv-role{font-size:10.5px;font-weight:600;padding:1px 7px;border-radius:999px;background:rgba(160,120,255,.18);color:#cdb6ff;white-space:nowrap}
.smkv-role.guest{background:rgba(255,255,255,.09);color:#aab3c0}
.smkv-role.sm{font-size:9.5px;padding:0 6px;margin-left:5px;vertical-align:1px;font-weight:600}
.smkv-role.adm{background:#4a3a1c;color:#ffcf7a}
#smkv-ver{font-size:11px;color:#6f7988;margin-left:6px;align-self:center;font-weight:500;letter-spacing:.2px}
.smkv-badges{display:inline-flex;gap:1px;margin-left:5px;font-size:12px;vertical-align:1px}
.smkv-badges i{font-style:normal;cursor:default}
.smkv-ranks{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:8px 28px}
.smkv-rank{display:flex;align-items:center;gap:10px;padding:8px 10px;border-radius:10px;margin:4px 0;background:#141820;border:1px solid #20262f}
.smkv-rank.me{border-color:#3b6fd6}
.smkv-rkm{width:26px;text-align:center;font-size:18px;flex:none}
.smkv-rk{font-size:13px;color:#8b95a5;font-weight:600}
.smkv-rkb{flex:1;min-width:0}
.smkv-rkb>div:first-child{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.smkv-rkbar{height:5px;border-radius:3px;background:#252b35;margin-top:6px;overflow:hidden}
.smkv-rkbar i{display:block;height:100%;background:linear-gradient(90deg,#3b6fd6,#7b5cd6);border-radius:3px}
.smkv-rkv{display:flex;flex-direction:column;align-items:flex-end;flex:none;font-size:13px}
.smkv-mybadges{display:flex;flex-wrap:wrap;gap:10px}
.smkv-mybadge{display:flex;gap:10px;align-items:center;background:#141820;border:1px solid #20262f;border-radius:10px;padding:8px 12px}
.smkv-mybadge>span{font-size:24px}
.smkv-howrank{margin-top:18px}.smkv-howrank summary{cursor:pointer;color:#8b95a5}
.smkv-raw{display:none;font:11px/1.35 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;color:#7d8696;word-break:break-all;margin-top:2px}
.smkv-raw i{font-style:normal;color:#5d6675}
body.smkv-raw-on .smkv-raw{display:block}
#smkv-rawbtn{white-space:nowrap}
#smkv-rawbtn.on{background:#2a4a7a!important;border-color:#3b6fd6!important;color:#fff!important}
.smkv-dlh{display:flex;flex-direction:column;gap:2px;word-break:break-all}
.smkv-pbar.big{position:relative;height:6px;border-radius:3px;margin:8px 0 6px;background:#252b35}
.smkv-pbar.big i{display:block;height:100%;border-radius:3px;background:#4a9eff}
.smkv-dl.done .smkv-pbar.big i{background:#3ecf8e}.smkv-dl.failed .smkv-pbar.big i{background:#ff6b6b}
.smkv-dlf2{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.smkv-dlf2 span{flex:1;min-width:220px}
.smkv-btn2{background:#1c212a;color:#e6e9ee;border:1px solid #2a313c;border-radius:6px;padding:6px 12px;cursor:pointer;font:inherit}
.smkv-err{color:#ff7b7b}
#smkv-side header{gap:4px!important}
#smkv-side header .smkv-hb{display:inline-flex;align-items:center;justify-content:center;flex:none;width:30px;height:30px;padding:0!important;min-width:0;
  background:transparent!important;border:1px solid transparent!important;border-radius:8px;color:#aab3c0!important;cursor:pointer;text-decoration:none}
#smkv-side header .smkv-hb:hover{background:#1c212a!important;border-color:#2a313c!important;color:#fff!important}
#smkv-side header .smkv-hb[hidden]{display:none}
#smkv-side header b{white-space:nowrap}
#smkv-side header>b{flex:none}
#smkv-ver{flex:0 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
#smkv-side header .smkv-sp{min-width:0}
#smkv-sidefoot{margin-top:auto;padding:6px 8px 8px;border-top:1px solid #1f242d}
#smkv-mini:not([hidden])~#smkv-sidefoot{margin-top:0}
#smkv-app #smkv-sidefoot #smkv-fold{display:flex;align-items:center;gap:9px;width:100%;padding:7px 10px;background:transparent;border:1px solid transparent;border-radius:7px;color:#8b95a5;font-size:13px;text-align:left}
#smkv-app #smkv-sidefoot #smkv-fold:hover{background:#181c24;color:#fff}
#smkv-sidefoot #smkv-fold svg{flex:none}
#smkv-sidefoot #smkv-fold span{flex:1}
#smkv-sidefoot kbd{font:11px/1 system-ui,sans-serif;color:#6f7988;border:1px solid #2a313c;border-radius:4px;padding:3px 5px}
#smkv-people{border-top:1px solid #1f242d;padding:6px 8px;max-height:38vh;overflow:auto}
.smkv-ph{display:flex;align-items:center;gap:6px;font-size:12px;text-transform:uppercase;letter-spacing:.06em;color:#8b95a5;padding:4px 4px 6px}
.smkv-ph button{margin-left:auto;position:relative;background:transparent!important;border:none!important;font-size:16px!important;padding:2px 4px!important}
.smkv-ph i,.smkv-badge{background:#e5484d;color:#fff;font-style:normal;font-size:10px;border-radius:9px;padding:1px 5px;font-weight:700}
.smkv-ph i{position:absolute;top:-4px;right:-6px}
.smkv-person{display:flex;gap:8px;align-items:flex-start;padding:5px 6px;border-radius:7px;cursor:pointer;opacity:.55}
.smkv-person.on{opacity:1}.smkv-person{align-items:center}.smkv-person:hover{background:#171c24}
.smkv-person b{font-size:13px;color:#dfe4ea;font-weight:600}
.smkv-dot{width:8px;height:8px;border-radius:50%;background:#4a5260;flex:none;margin-top:6px;display:inline-block}
.smkv-person.on .smkv-dot,.smkv-dot.on{background:#3ecf8e;box-shadow:0 0 0 2px rgba(62,207,142,.18)}
.smkv-pav{position:relative;display:inline-block;flex:none;border-radius:50%;vertical-align:middle}
.smkv-pav img,.smkv-pav>span{width:100%;height:100%;border-radius:50%;object-fit:cover;display:flex;align-items:center;justify-content:center;color:#fff;font-weight:700}
.smkv-pdot{position:absolute;right:-1px;bottom:-1px;width:10px;height:10px;border-radius:50%;background:#4a5260;border:2px solid #0f1217}
.smkv-pdot.on{background:#3ecf8e}
.smkv-adm{display:inline-block;font-size:9px;font-weight:800;letter-spacing:.5px;color:#ffcf7a;background:#4a3a1c;border-radius:6px;padding:0 5px;margin-left:6px;vertical-align:2px;font-style:normal}
.smkv-me{display:flex;gap:10px;align-items:center;padding:10px 14px;border-bottom:1px solid #1f242d}
#smkv-chat .smkv-link{background:none!important;border:none!important;color:#7cc4ff!important;padding:0!important;min-width:0!important;cursor:pointer;font:inherit;font-size:12px}
.smkv-mrow{display:flex;gap:7px;align-items:flex-end;max-width:88%}
.smkv-mrow .smkv-msg{max-width:100%}
.smkv-act{font-size:11.5px;color:#9aa3b2;line-height:1.35;margin-top:1px}
.smkv-act.link:hover{color:#fff;text-decoration:underline}
#smkv-chat{position:fixed;top:0;right:0;bottom:0;width:min(380px,100vw);background:#10131a;border-left:1px solid #222935;z-index:2147483600;display:none;flex-direction:column;box-shadow:-10px 0 40px rgba(0,0,0,.5)}
#smkv-chat.show{display:flex}
body.smkv-audio-on.smkv-music-mode #smkv-chat{bottom:72px}
.smkv-ch{display:flex;align-items:center;gap:8px;padding:12px;border-bottom:1px solid #1f242d}
/* the chat panel's ✕ sits in the header row (the global .smkv-x floats over dialogs) */
.smkv-ch .smkv-x{position:static!important;flex:none;width:30px;height:30px;background:transparent!important;font-size:15px}
.smkv-ch .smkv-x:hover{background:rgba(255,255,255,.08)!important}
.smkv-ch b{font-size:15px}
.smkv-priv{padding:8px 14px;font-size:12px;color:#9aa3b2;display:flex;gap:6px;align-items:center}
.smkv-convs{overflow:auto;flex:1}
.smkv-conv{display:flex;gap:10px;align-items:center;padding:10px 14px;cursor:pointer;border-bottom:1px solid #161b22}
.smkv-conv:hover{background:#151a22}
.smkv-av{width:36px;height:36px;border-radius:50%;background:#253043;display:flex;align-items:center;justify-content:center;font-weight:700;flex:none}
.smkv-cm{flex:1;min-width:0;display:flex;flex-direction:column}.smkv-cm span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.smkv-msgs{flex:1;overflow:auto;padding:10px 12px;display:flex;flex-direction:column;gap:6px}
.smkv-msg{max-width:82%;align-self:flex-start;display:flex;flex-direction:column;gap:3px}
.smkv-msg.me{align-self:flex-end;align-items:flex-end}
.smkv-bubble{background:#1d2430;padding:7px 11px;border-radius:14px;white-space:pre-wrap;word-break:break-word;font-size:14px}
.smkv-msg.me .smkv-bubble{background:#2b6fd6;color:#fff}
.smkv-time,.smkv-from{font-size:10.5px;color:#7d8696}
.smkv-sys,.smkv-day{align-self:center;font-size:11.5px;color:#7d8696;padding:2px 8px}
.smkv-day{background:#171c24;border-radius:9px;margin:6px 0}
.smkv-ref{display:flex;gap:10px;background:#1a202a;border:1px solid #2a3240;border-radius:12px;padding:8px;cursor:pointer;max-width:280px}
.smkv-ref:hover{border-color:#4a9eff}
.smkv-ref img,.smkv-ref>span{width:46px;height:68px;object-fit:cover;border-radius:5px;flex:none;background:#252c38;display:flex;align-items:center;justify-content:center}
.smkv-ref div{display:flex;flex-direction:column;gap:2px;min-width:0}
.smkv-ref small{color:#9aa3b2}.smkv-ref em{font-style:normal;color:#6ab0ff;font-size:12px;margin-top:auto}
.smkv-send{display:flex;gap:6px;padding:10px;border-top:1px solid #1f242d;align-items:center}
#smkv-chat .smkv-cbtn{background:none!important;border:none!important;font-size:19px;padding:4px 5px!important;cursor:pointer;line-height:1;opacity:.85;flex:none}
#smkv-chat .smkv-cbtn:hover{opacity:1}
#smkv-chat.smkv-drop .smkv-msgs{outline:2px dashed #4a9eff;outline-offset:-8px;background:#121a26}
.smkv-uploads{display:flex;flex-direction:column;gap:4px;padding:0 10px}
.smkv-up{display:flex;gap:8px;align-items:center;font-size:12px;color:#9aa3b2;padding:4px 0}.smkv-up span{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.smkv-up progress{width:90px}
.smkv-attimg{display:block;max-width:240px;max-height:360px;width:auto;height:auto;border-radius:12px;cursor:zoom-in;background:#1a202a;object-fit:cover}
.smkv-attf{display:flex;gap:8px;align-items:center;background:#1a202a;border:1px solid #2a3240;border-radius:12px;padding:9px 11px;color:#d7dce4!important;text-decoration:none;max-width:260px;font-size:13.5px}
.smkv-attf:hover{border-color:#4a9eff}.smkv-attf span{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.smkv-attf small{color:#8b95a5;flex:none}
.smkv-attf.gone{opacity:.6}
.smkv-imgview{display:flex;justify-content:center}.smkv-imgview img{max-width:100%;max-height:78vh;border-radius:8px}
.smkv-btnlink{color:#fff;background:#2b6fd6;border-radius:6px;padding:6px 12px;text-decoration:none;font-size:13px}
.smkv-rxs{display:flex;flex-wrap:wrap;gap:4px}
#smkv-chat .smkv-rx{padding:1px 7px!important;border-radius:11px!important;font-size:13px;background:#1a202a!important;border:1px solid #2a3240!important}
#smkv-chat .smkv-rx.on{border-color:#4a9eff!important;background:#16263d!important}#smkv-chat .smkv-rx b{font-size:11px;color:#c9cfd8}
#smkv-chat .smkv-rxadd{visibility:hidden;background:none!important;border:none!important;padding:0 4px!important;margin-left:6px;color:#8b95a5;font-size:12px;cursor:pointer}
#smkv-chat .smkv-msg:hover .smkv-rxadd,#smkv-chat .smkv-msg.act .smkv-rxadd{visibility:visible}
@media (hover:none){#smkv-chat .smkv-rxadd{visibility:visible;opacity:.55}}
.smkv-from{color:#9db7d8}
.smkv-dlbtn{color:#c9cfd8;text-decoration:none;border:1px solid #2a313c;border-radius:6px;padding:4px 10px;font-size:13px;white-space:nowrap}
.smkv-dlbtn:hover{color:#fff;border-color:#4a9eff}.smkv-dlbtn[hidden]{display:none}
.smkv-titlerow .smkv-dlbtn{margin-left:auto}
.smkv-tagline{color:#8b95a5;font-size:13px;margin:-4px 0 14px}
.smkv-plpop{display:flex;flex-direction:column;min-width:220px;max-height:min(60vh,420px);overflow:auto;padding:6px}
.smkv-plpop .smkv-plh{font:600 11px system-ui,sans-serif;color:#7d8696;text-transform:uppercase;letter-spacing:.5px;padding:6px 10px 4px}
.smkv-pop.smkv-plpop button{font-size:14px;text-align:left;padding:8px 10px;display:flex;justify-content:space-between;gap:12px}
.smkv-plpop button small{color:#7d8696}
.smkv-tracks .smkv-tadd{opacity:.35;background:none!important;border:none!important;font-size:16px;cursor:pointer;color:#c9cfd8;padding:2px 6px!important}
.smkv-tracks tr:hover .smkv-tadd,.smkv-tracks tr:hover .smkv-tdl{opacity:1}
.smkv-tracks .smkv-qrm{opacity:.4;background:none!important;border:none!important;color:#c9cfd8;cursor:pointer;padding:2px 6px!important}
.smkv-tracks tr:hover .smkv-qrm{opacity:1}
.smkv-tracks .smkv-tdl{opacity:.35;color:#c9cfd8;text-decoration:none;font-size:14px;padding:2px 6px}
@media (hover:none){.smkv-tracks .smkv-tadd{opacity:.7}}
.smkv-pltracks .smkv-grip{cursor:grab;color:#5d6675}
.smkv-pltracks td.e{white-space:nowrap}.smkv-pltracks td.e button{background:none;border:none;color:#9aa3b2;cursor:pointer;font-size:14px;padding:2px 6px}
.smkv-pltracks td.e button:hover{color:#fff}
.smkv-pltracks tr.drag{opacity:.4}.smkv-pltracks tr.over td{border-top:2px solid #4a9eff}
.smkv-pop{position:fixed;z-index:2147483646;background:#161b23;border:1px solid #2c3442;border-radius:12px;box-shadow:0 10px 40px rgba(0,0,0,.55)}
.smkv-quick{display:flex;gap:2px;padding:4px}
.smkv-pop button{background:none;border:none;font-size:22px;line-height:1;padding:6px;border-radius:8px;cursor:pointer;color:#c9cfd8}
.smkv-pop button:hover{background:#252c38}
.smkv-emo{width:min(330px,94vw);display:flex;flex-direction:column}
.smkv-emoq{margin:8px 8px 4px;background:#0f1217;color:#e6e9ee;border:1px solid #2a313c;border-radius:8px;padding:7px 10px;font:13px system-ui,sans-serif}
.smkv-emotabs{display:flex;justify-content:space-between;padding:0 6px;border-bottom:1px solid #222935}
.smkv-emotabs button{font-size:17px;padding:5px}
.smkv-emogrid{height:250px;overflow:auto;display:grid;grid-template-columns:repeat(8,1fr);padding:4px 6px 8px;align-content:start}
.smkv-emogrid button{font-size:23px;padding:4px 0}
.smkv-emoh{grid-column:1/-1;font:600 11px system-ui,sans-serif;color:#7d8696;text-transform:uppercase;letter-spacing:.5px;padding:8px 2px 4px}
.smkv-send input,.smkv-inp{flex:1;width:100%;box-sizing:border-box;background:#151920;color:#e6e9ee;border:1px solid #2a313c;border-radius:18px;padding:9px 14px;font:inherit}
.smkv-inp{border-radius:8px}
.smkv-gmembers{display:flex;flex-wrap:wrap;gap:6px 14px;margin-top:6px}
.smkv-share{display:flex;flex-wrap:wrap;gap:8px;margin-top:12px}
.smkv-share .smkv-dot{margin:0}
.smkv-sharebtn{margin-top:12px}
.smkv-danger{color:#ff7b7b!important}
.smkv-own{margin-left:6px;font-size:10.5px;color:#8b95a5;background:#1c222b;border-radius:8px;padding:1px 6px;font-weight:normal}
.smkv-file .smkv-del{margin-left:auto;opacity:.6}.smkv-file .smkv-del:hover{opacity:1;color:#ff7b7b}
.smkv-dlf2 .smkv-check{display:flex;align-items:center;gap:4px;color:#c9cfd8;font-size:13px}
.smkv-n{margin-left:auto;color:#5f6876;font-size:12px}
#smkv-browse{overflow:auto;min-width:0}
#smkv-toolbar{position:sticky;top:0;z-index:2;display:flex;gap:8px;align-items:center;flex-wrap:wrap;padding:12px 22px;background:rgba(13,15,19,.94);backdrop-filter:blur(6px);border-bottom:1px solid #191d24}
#smkv-toolbar input,#smkv-toolbar select{padding:7px 10px;background:#0b0d11;border:1px solid #2a313c;border-radius:7px;color:#fff;font:inherit}
#smkv-q{width:min(320px,50vw)}
.smkv-back{color:#9aa3b2;padding:6px 8px}
#smkv-view{padding:6px 22px 40px}
.smkv-h{color:#fff;font-size:16px;margin:22px 0 10px}
.smkv-h a{color:#9cc8ff}
.smkv-dim{padding:24px 0;color:#6f7988}
.smkv-dim2{color:#7d8696;font-size:13px}
.smkv-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:18px 16px;margin-top:14px}
.smkv-grid.sq{grid-template-columns:repeat(auto-fill,minmax(160px,1fr))}
.smkv-row{display:grid;grid-auto-flow:column;grid-auto-columns:150px;gap:14px;overflow-x:auto;padding-bottom:8px}
.smkv-row,.smkv-cast{scrollbar-width:none;scroll-behavior:smooth;scroll-snap-type:x proximity;overscroll-behavior-x:contain}
.smkv-cx{position:absolute;top:6px;right:6px;width:28px;height:28px;border-radius:50%;border:0;background:rgba(0,0,0,.62);color:#fff;font-size:13px;line-height:28px;padding:0;cursor:pointer;opacity:0;transition:opacity .15s}
.smkv-card:hover .smkv-cx,.smkv-cx:focus-visible{opacity:1}
@media (pointer:coarse){.smkv-cx{opacity:.85}}
.smkv-hx{font-size:13px;font-weight:400;color:#8b95a5;margin-left:10px;text-decoration:none}
.smkv-hx:hover{color:#fff}
#smkv-ptr{position:fixed;left:50%;top:calc(var(--mtop,0px) + 8px);z-index:45;width:40px;height:40px;border-radius:50%;background:#1d232c;color:#c9cfd8;display:grid;place-items:center;font-size:22px;box-shadow:0 4px 14px rgba(0,0,0,.45);opacity:0;transform:translate(-50%,-50px);pointer-events:none}
#smkv-ptr.ready{color:#fff;background:#2b6cb0}
#smkv-ptr.back{transition:transform .25s,opacity .25s}
#smkv-ptr.spin span{animation:smkv-ptrspin .8s linear infinite}
@keyframes smkv-ptrspin{to{transform:rotate(360deg)}}
.smkv-row::-webkit-scrollbar,.smkv-cast::-webkit-scrollbar{display:none}
.smkv-row>*,.smkv-cast>*{scroll-snap-align:start}
.smkv-rowwrap{position:relative;min-width:0}
.smkv-rowwrap.fade-l>.smkv-row,.smkv-rowwrap.fade-l>.smkv-cast{-webkit-mask-image:linear-gradient(90deg,transparent 0,#000 48px);mask-image:linear-gradient(90deg,transparent 0,#000 48px)}
.smkv-rowwrap.fade-r>.smkv-row,.smkv-rowwrap.fade-r>.smkv-cast{-webkit-mask-image:linear-gradient(90deg,#000 calc(100% - 48px),transparent);mask-image:linear-gradient(90deg,#000 calc(100% - 48px),transparent)}
.smkv-rowwrap.fade-l.fade-r>.smkv-row,.smkv-rowwrap.fade-l.fade-r>.smkv-cast{-webkit-mask-image:linear-gradient(90deg,transparent 0,#000 48px,#000 calc(100% - 48px),transparent);mask-image:linear-gradient(90deg,transparent 0,#000 48px,#000 calc(100% - 48px),transparent)}
.smkv-rowwrap>button.smkv-rowbtn{padding:0!important;min-width:0!important;width:44px!important;height:44px!important;border-radius:50%!important;margin:0}
.smkv-rowbtn svg{width:22px;height:22px;display:block}
.smkv-rowbtn{position:absolute;top:var(--rb-top,40%);transform:translateY(-50%);z-index:3;width:42px;height:42px;border-radius:50%;border:1px solid rgba(255,255,255,.14);background:rgba(18,21,27,.82);color:#fff;font-size:22px;line-height:1;display:flex;align-items:center;justify-content:center;cursor:pointer;opacity:0;pointer-events:none;transition:opacity .18s,transform .18s,background .18s;backdrop-filter:blur(8px);-webkit-backdrop-filter:blur(8px);box-shadow:0 4px 18px rgba(0,0,0,.45)}
.smkv-rowbtn.l{left:-6px}.smkv-rowbtn.r{right:-6px}
.smkv-rowbtn:hover{background:rgba(40,46,58,.95);transform:translateY(-50%) scale(1.08)}
.smkv-rowwrap:hover>.smkv-rowbtn.on,.smkv-rowbtn.on:focus-visible{opacity:1;pointer-events:auto}
@media (hover:none){.smkv-rowbtn{display:none}}
.smkv-rowbar{position:absolute;left:0;right:0;bottom:-7px;height:16px;opacity:0;transition:opacity .2s;pointer-events:none;cursor:pointer;touch-action:none}
.smkv-rowbar::before{content:"";position:absolute;left:0;right:0;top:6px;height:4px;border-radius:4px;background:rgba(255,255,255,.07);transition:height .15s,top .15s}
.smkv-rowbar>i{position:absolute;top:6px;height:4px;border-radius:4px;background:rgba(255,255,255,.35);transition:height .15s,top .15s,background .15s}
.smkv-rowbar.on{opacity:.55;pointer-events:auto}
.smkv-rowwrap:hover>.smkv-rowbar.on,.smkv-rowbar.drag{opacity:1}
.smkv-rowbar:hover::before,.smkv-rowbar.drag::before{top:4px;height:8px}
.smkv-rowbar:hover>i,.smkv-rowbar.drag>i{top:4px;height:8px;background:rgba(255,255,255,.55)}
.smkv-row.grab,.smkv-cast.grab{cursor:grabbing;scroll-behavior:auto;scroll-snap-type:none;user-select:none}
.smkv-row.grab *,.smkv-cast.grab *{pointer-events:none}
.smkv-row:has(.wide){grid-auto-columns:260px}
.smkv-card{cursor:pointer;min-width:0}
.smkv-card:hover .smkv-poster{outline:2px solid #4a9eff}
.smkv-poster{position:relative;aspect-ratio:2/3;background:linear-gradient(135deg,#1d2430,#11151c);border-radius:8px;overflow:hidden;display:grid;place-items:center;text-align:center}
.smkv-poster.sq{aspect-ratio:1}
.smkv-poster.wide{aspect-ratio:16/9}
.smkv-poster.round{border-radius:50%}
.smkv-poster img{width:100%;height:100%;object-fit:cover;display:block}
.smkv-poster span{padding:10px;color:#8b95a5;font-size:13px;word-break:break-word}
.smkv-poster em{position:absolute;top:6px;right:6px;font-style:normal;font-size:11px;background:rgba(0,0,0,.7);color:#fff;border-radius:6px;padding:1px 6px}
.smkv-pbar{position:absolute;left:0;right:0;bottom:0;height:4px;background:rgba(0,0,0,.5)}
.smkv-intro-t{width:100%;border-collapse:collapse;font-size:13px;margin-top:8px}.smkv-intro-t td,.smkv-intro-t th{padding:5px 6px;border-bottom:1px solid #242a33;text-align:left}
.smkv-intro-t input{width:64px;background:#0d0f13;border:1px solid #2c333e;color:inherit;border-radius:6px;padding:4px 6px}
.smkv-done{position:absolute;top:6px;left:6px;width:22px;height:22px;border-radius:50%;background:#2f9e5b;color:#fff;font-style:normal;font-size:13px;font-weight:700;display:grid;place-items:center;box-shadow:0 1px 6px rgba(0,0,0,.5)}
.smkv-epdone.on{color:#3ec27a!important;font-weight:700;opacity:1}
.smkv-donebtn.on{border-color:#2f9e5b!important;color:#7de3a6!important}
.smkv-pbar i{display:block;height:100%;background:#4a9eff}
.smkv-ct{color:#e3e7ed;margin-top:7px;font-size:13.5px;line-height:1.3;overflow:hidden;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical}
.smkv-cs{color:#6f7988;font-size:12px}
.smkv-chips{display:flex;flex-wrap:wrap;gap:6px;margin:8px 0}
.smkv-chips a{background:#1c2430;color:#c4d4ea;border-radius:12px;padding:2px 10px;font-size:12px}
.smkv-chips.big a{font-size:14px;padding:6px 14px}
.smkv-chips small{color:#6f7988}
.smkv-tabs{display:flex;gap:6px;margin:18px 0 6px;flex-wrap:wrap}
.smkv-tabs.inline{margin:0}
.smkv-tabs button,.smkv-tabs a{background:#151920!important;border:1px solid #232a34!important;border-radius:16px!important;padding:5px 12px!important;color:#c9cfd8}
.smkv-tabs .on{background:#2b6fd6!important;border-color:#2b6fd6!important;color:#fff!important}
.smkv-facts{color:#9aa3b2;margin:4px 0}
.smkv-ov{color:#b7bfcb;line-height:1.55;max-width:860px}
.smkv-cast{display:grid;grid-auto-flow:column;grid-auto-columns:92px;gap:12px;overflow-x:auto;padding:6px 0 10px}
.smkv-cast>div{text-align:center;font-size:12px}
.smkv-cast b{display:block;color:#e3e7ed;font-weight:500;margin-top:5px}
.smkv-cast span{color:#6f7988}
.smkv-face{width:72px;height:72px;margin:auto;border-radius:50%;overflow:hidden;background:#1d2430;display:grid;place-items:center;color:#8b95a5;font-size:22px}
.smkv-face img{width:100%;height:100%;object-fit:cover}
.smkv-showhead,.smkv-albumhead{display:flex;gap:22px;align-items:flex-start;margin-top:12px;padding:20px;border-radius:12px;background-size:cover;background-position:center right}
.smkv-showhead h2,.smkv-albumhead h2{color:#fff;margin:0;font-size:26px}
.smkv-dposter{width:170px;border-radius:8px;flex:none;box-shadow:0 8px 30px rgba(0,0,0,.5)}
.smkv-albumhead .smkv-poster.big{width:190px;flex:none}
.smkv-eps{display:flex;flex-direction:column;gap:4px;margin-top:8px}
.smkv-ep{display:flex;gap:14px;padding:8px;border-radius:8px;cursor:pointer}
.smkv-ep:hover{background:#151a22}
.smkv-ep b{color:#e3e7ed;font-weight:500}
.smkv-ep p{margin:4px 0 0;color:#8b95a5;font-size:13px;overflow:hidden;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical}
.smkv-still{position:relative;width:180px;aspect-ratio:16/9;flex:none;border-radius:6px;overflow:hidden;background:#1a1f28;display:grid;place-items:center;color:#5d6673}
.smkv-still img{width:100%;height:100%;object-fit:cover}
.smkv-tracks{width:100%;border-collapse:collapse;margin-top:12px}
.smkv-tracks tr{cursor:pointer}
.smkv-tracks tr:hover{background:#151a22}
.smkv-tracks tr.on b{color:#4a9eff}
.smkv-tracks td{padding:7px 10px;border-bottom:1px solid #161a21}
.smkv-tracks td.n{width:32px;color:#6f7988;text-align:right}
.smkv-tracks td.d{width:60px;color:#6f7988;text-align:right;font-variant-numeric:tabular-nums}
.smkv-tracks b{color:#e3e7ed;font-weight:500}
.smkv-dir{padding:14px 0 4px;color:#6f7988;font-size:11px;text-transform:uppercase;letter-spacing:.5px;word-break:break-all}
.smkv-item{padding:7px 10px;cursor:pointer;border-radius:6px}
.smkv-item:hover{background:#171b22}
.smkv-name{color:#e3e7ed;word-break:break-word}
.smkv-sub{font-size:12px;color:#6f7988}
.smkv-resume{color:#7cc4ff}
/* detail modal */
#smkv-trailer{position:fixed;inset:0;z-index:40;background:rgba(3,4,6,.9);display:none;place-items:center;padding:24px}
#smkv-trailer.show{display:grid}
.smkv-trlbox{width:min(1100px,100%,calc((100vh - 140px) * 16 / 9));display:flex;flex-direction:column;gap:10px}
.smkv-trlhead{display:flex;align-items:center;gap:10px;min-width:0}
.smkv-trlhead b{font-size:16px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.smkv-trlhead .smkv-dim2{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;flex:1;min-width:0}
.smkv-trlhead .smkv-x{position:static!important;flex:none;display:grid;place-items:center;width:36px;height:36px;font:16px/1 system-ui,sans-serif;color:#fff;border:1px solid rgba(255,255,255,.18)!important;background:rgba(255,255,255,.08)!important;cursor:pointer;transition:background .15s}
.smkv-trlhead .smkv-x:hover{background:rgba(255,255,255,.2)!important}
.smkv-trlyt{color:#8b95a5;font-size:12px;text-decoration:none;white-space:nowrap}.smkv-trlyt:hover{color:#fff}
.smkv-trlvid{position:relative;aspect-ratio:16/9;background:#000;border-radius:12px;overflow:hidden;box-shadow:0 20px 60px rgba(0,0,0,.6)}
.smkv-trlvid iframe{position:absolute;inset:0;width:100%;height:100%;border:0}
.smkv-trllist{display:flex;gap:8px;overflow-x:auto;padding-bottom:4px}
.smkv-trllist button{flex:none;background:#151920;border:1px solid #2a313c;color:#aab3c0;border-radius:8px;padding:6px 10px;font:inherit;font-size:12.5px;cursor:pointer;max-width:280px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.smkv-trllist button.on{border-color:#3b6fd6;color:#fff;background:#1b2a45}
.smkv-trlslot:empty{display:none}
.smkv-dbtns{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-top:10px}.smkv-dbtns:has(span:empty + span:empty){display:none}
.smkv-dhead .smkv-dbtns .smkv-trlslot{margin-top:0}.smkv-wlslot:empty{display:none}
.smkv-wlbtn{background:#1d2430;border:1px solid #2f3746;color:#e6e9ee;border-radius:8px;padding:7px 12px;cursor:pointer;font:inherit}
.smkv-wlbtn.on{border-color:#d4a72c;color:#f3c94c}.smkv-wlbtn:hover{border-color:#4a9eff}
.smkv-prof{display:flex;gap:18px;align-items:center;margin:6px 0 10px}.smkv-prof h2{margin:0 0 4px}.smkv-prof .smkv-badges{font-size:20px}
.smkv-profav{display:flex;flex-direction:column;align-items:center;gap:4px;font-size:12.5px;text-align:center}
.smkv-prof .smkv-profpic{position:relative;background:none!important;border:0!important;padding:0!important;cursor:pointer;border-radius:50%;box-shadow:none!important}
.smkv-profav .smkv-link{background:none!important;border:0!important;padding:1px 2px!important;color:#7cc4ff!important;cursor:pointer;font:inherit;font-size:12.5px;min-width:0!important}
.smkv-profav .smkv-link:hover{text-decoration:underline}
.smkv-profpic i{position:absolute;right:-2px;bottom:-2px;width:26px;height:26px;border-radius:50%;background:#1d2430;border:1px solid #2f3746;display:grid;place-items:center;font-style:normal;font-size:13px}
.smkv-profpic:hover .smkv-pav{outline:2px solid #4a9eff;outline-offset:2px}
.smkv-ulink{color:inherit;text-decoration:none}.smkv-ulink:hover{text-decoration:underline}
.smkv-dhead .smkv-trlslot{margin-top:10px}
.smkv-trlbtn{display:inline-flex;align-items:center;gap:6px}
.smkv-ponlist{display:flex;flex-direction:column;gap:6px;min-width:min(420px,80vw)}
.smkv-pon{display:flex;flex-direction:column;align-items:flex-start;gap:2px;text-align:left;padding:10px 12px}
.smkv-pon small{color:#8b94a3;font-weight:400}
.smkv-ponctl{display:flex;flex-wrap:wrap;gap:6px;margin-top:10px}
.smkv-trlbtn small{background:#2a313c;border-radius:9px;padding:0 6px;font-size:11px}
.smkv-showbtns{display:flex;gap:10px;align-items:center;flex-wrap:wrap}
#smkv-detail{position:fixed;inset:0;background:rgba(4,5,7,.78);display:none;place-items:center;z-index:20;padding:20px}
#smkv-detail.show{display:grid}
.smkv-dbox{position:relative;box-sizing:border-box;background:#12161d;border:1px solid #232a34;border-radius:14px;width:min(900px,100%);max-height:92vh;overflow:auto;padding:0 24px 24px}
@media (max-width:600px){#smkv-detail{padding:8px}.smkv-dbox{padding:0 14px 16px;max-height:96vh}}
.smkv-dbox h2{color:#fff;margin:0;font-size:24px}
.smkv-x{position:absolute;top:10px;right:10px;z-index:2;border-radius:50%!important;width:34px;height:34px;padding:0!important;background:rgba(0,0,0,.6)!important}
/* a dialog that opens with its heading (no backdrop picture above it): room at the top, and clear of the ✕ */
.smkv-dbox>.smkv-x+h2{margin-top:20px;padding-right:40px}
.smkv-hero{height:260px;margin:0 -24px;background-size:cover;background-position:center;mask-image:linear-gradient(#000 55%,transparent)}
.smkv-dhead{display:flex;gap:20px;align-items:flex-end;margin-top:28px;position:relative;padding-right:40px}
.smkv-hero+.smkv-dhead{margin-top:-90px}
.smkv-files{display:flex;flex-direction:column;gap:8px;margin-top:14px}
.smkv-file{display:flex;gap:10px;align-items:center;background:#171c24;border-radius:8px;padding:8px 10px}
.smkv-file span{color:#c9cfd8;font-size:13px;word-break:break-all;flex:1;min-width:0}
.smkv-file button,.smkv-file a{flex:none}
.smkv-file small{color:#6f7988}
.smkv-admin-row{margin-top:14px;color:#6f7988;font-size:12px}
.smkv-esearch,.smkv-erow{display:flex;gap:8px;flex-wrap:wrap;align-items:center}
.smkv-erow{margin-top:16px}
.smkv-esearch input,.smkv-eform input,.smkv-eform textarea{padding:7px 10px;background:#0b0d11;border:1px solid #2a313c;border-radius:7px;color:#fff;font:inherit}
.smkv-esearch #eq{flex:1;min-width:180px}
.smkv-eres{display:flex;flex-direction:column;gap:6px;margin-top:10px;max-height:340px;overflow:auto}
.smkv-eitem{display:flex;gap:12px;padding:8px;border-radius:8px;cursor:pointer;background:#171c24}
.smkv-eitem:hover{outline:2px solid #4a9eff}
.smkv-eitem img,.smkv-enop{width:54px;height:80px;object-fit:cover;border-radius:5px;flex:none;background:#232a34}
.smkv-eitem b{color:#fff}.smkv-eitem p{margin:4px 0 0;color:#8b95a5;font-size:12px}
.smkv-eform{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:10px 14px}
.smkv-eform label{display:flex;flex-direction:column;gap:4px;color:#8b95a5;font-size:12px}
.smkv-eform label:has(textarea){grid-column:1/-1}
.smkv-epedit,.smkv-tedit{margin-left:8px;padding:1px 7px!important;font-size:12px!important;opacity:.6}
.smkv-ep:hover .smkv-epedit,.smkv-tracks tr:hover .smkv-tedit{opacity:1}
.smkv-tracks td.e{width:36px}
/* video overlay */
#smkv-watch{position:fixed;inset:0;z-index:15;background:#0d0f13;display:none;flex-direction:column;overflow:auto}
#smkv-watch.show{display:flex}
#smkv-player{position:relative;background:#000;aspect-ratio:16/9;max-height:80vh;width:100%;overflow:hidden;user-select:none;flex:none}
#smkv-player:fullscreen{max-height:none;aspect-ratio:auto}
#smkv-video{width:100%;height:100%;display:block;background:#000}
#smkv-canvas{position:absolute;inset:0;width:100%;height:100%;display:none;background:#000}
#smkv-ann{position:relative}#smkv-ann i{position:absolute;top:-4px;right:-4px;background:#e5484d;color:#fff;font-style:normal;font-size:10px;border-radius:9px;padding:0 5px;font-weight:700;line-height:15px}
#smkv-annbar{display:flex;gap:12px;align-items:flex-start;margin:12px 24px 0;padding:10px 12px;border-radius:10px;background:#16263d;border:1px solid #234066;color:#d7e6fb;font-size:13.5px}
#smkv-annbar[hidden]{display:none}
#smkv-secbar{display:flex;gap:12px;align-items:center;margin:12px 24px 0;padding:10px 12px;border-radius:10px;background:#12241a;border:1px solid #1f6f43;color:#cfe9d9;font-size:13.5px}
#smkv-secbar[hidden]{display:none}#smkv-secbar>div{flex:1;min-width:0}#smkv-secbar b{color:#fff}#smkv-secbar a{color:#7cc4ff}
#smkv-secbar button{flex:none;font-size:12px!important}#smkv-secbar .smkv-primary{background:#2b6fd6!important;border-color:#2b6fd6!important;color:#fff!important;font-weight:600}
#smkv-annbar.lvl-warning{background:#2e2514;border-color:#5a4520;color:#f6e3bd}
#smkv-annbar>div{flex:1;min-width:0;word-break:break-word}#smkv-annbar b{color:#fff}
#smkv-annbar a,.smkv-ann-b a{color:#7cc4ff}
#smkv-annbar button{flex:none;font-size:12px!important}
.smkv-ann-box{width:min(560px,100%)!important}
.smkv-ann-d{padding-top:24px}.smkv-ann-h{font-size:18px;font-weight:600;color:#fff;margin-bottom:8px;padding-right:36px}
.smkv-ann-b{color:#d0d6df;line-height:1.55;margin-bottom:10px;word-break:break-word}
.smkv-ann-item{border:1px solid #232a34;border-left:3px solid #3b6fd6;border-radius:8px;padding:10px 12px;margin-bottom:10px}
.smkv-ann-item.lvl-warning{border-left-color:#d9a43b}.smkv-ann-item.lvl-important{border-left-color:#e5484d}
.smkv-ann-item.read{opacity:.7}.smkv-ann-item .smkv-ann-h{font-size:15px}
.smkv-new{font-style:normal;font-size:10px;background:#e5484d;color:#fff;border-radius:8px;padding:0 6px;vertical-align:2px}
@media (max-width:820px){#smkv-annbar,#smkv-secbar{margin:10px 12px 0}#smkv-secbar{flex-wrap:wrap}}
#smkv-player.engine #smkv-canvas{display:block}
#smkv-enhcv{position:absolute;inset:0;width:100%;height:100%;display:none;pointer-events:none;background:#000}
#smkv-player video,#smkv-canvas{filter:var(--smkv-picf,none)}
#smkv-player.fill #smkv-video,#smkv-player.fill #smkv-canvas,#smkv-player.fill #smkv-enhcv{position:absolute;inset:auto;left:var(--fx,0);top:var(--fy,0);width:var(--fw,100%);height:var(--fh,100%)}
.smkv-picc{display:flex;flex-wrap:wrap;align-items:center;gap:10px 18px;margin-top:12px}
.smkv-picc label{display:flex;align-items:center;gap:8px}
.smkv-picc input[type=range]{width:130px}
.smkv-picc output{min-width:30px;text-align:right;font-variant-numeric:tabular-nums;color:#8b95a5}
#smkv-player.enh #smkv-enhcv{display:block}
#smkv-player.engine #smkv-video{visibility:hidden}
#smkv-player:not(.ctl) #smkv-canvas{cursor:none}
#smkv-player:not(.ctl) #smkv-video{cursor:none}
#smkv-pgs{position:absolute;inset:0;width:100%;height:100%;pointer-events:none}
#smkv-ass{position:absolute;inset:0;pointer-events:none;overflow:hidden}
#smkv-ass span{-webkit-font-smoothing:antialiased}
#smkv-subs{position:absolute;left:5%;right:5%;bottom:calc(7% + var(--sraise,0%));text-align:center;pointer-events:none;color:#fff;line-height:1.25;
  text-shadow:0 0 3px #000,0 0 3px #000,1px 1px 2px #000,-1px -1px 2px #000,1px -1px 2px #000,-1px 1px 2px #000;transition:bottom .2s}
#smkv-player.ctl #smkv-subs{bottom:calc(max(7%,78px) + var(--sraise,0%))}
#smkv-subs span{background:rgba(0,0,0,.18);padding:0 .2em;border-radius:3px;font-weight:500}
#smkv-controls{position:absolute;left:0;right:0;bottom:0;padding:24px 12px 8px;background:linear-gradient(transparent,rgba(0,0,0,.85));opacity:0;transition:opacity .2s}
#smkv-player.ctl #smkv-controls{opacity:1}
#smkv-tp{position:absolute;bottom:calc(100% - 14px);display:flex;flex-direction:column;align-items:center;gap:4px;pointer-events:none;z-index:3}
#smkv-tp[hidden]{display:none}
#smkv-tp .img{border-radius:6px;border:2px solid rgba(255,255,255,.85);background:#000 no-repeat;box-shadow:0 6px 24px rgba(0,0,0,.6)}
#smkv-tp span{font:600 12px/1 system-ui,sans-serif;color:#fff;background:rgba(0,0,0,.75);padding:4px 7px;border-radius:5px;font-variant-numeric:tabular-nums}
#smkv-controls .smkv-row{display:flex;align-items:center;gap:8px;margin-top:4px}
#smkv-player #smkv-skip{position:absolute;right:22px;bottom:84px;z-index:6;padding:10px 18px;font:600 15px system-ui,sans-serif;color:#fff;background:rgba(20,22,28,.78);border:1px solid rgba(255,255,255,.55);border-radius:8px;cursor:pointer;backdrop-filter:blur(4px)}
#smkv-player #smkv-stats{position:absolute;left:12px;top:12px;z-index:7;max-width:min(560px,calc(100% - 24px));padding:8px 30px 8px 10px;font:11.5px/1.45 ui-monospace,Menlo,Consolas,monospace;color:#e6e9ef;background:rgba(10,12,16,.72);border:1px solid rgba(255,255,255,.12);border-radius:8px;pointer-events:auto}
#smkv-player #smkv-stats[hidden]{display:none}
#smkv-stats table{border-collapse:collapse}#smkv-stats th{text-align:left;color:#8a93a3;font-weight:500;padding:0 10px 0 0;vertical-align:top;white-space:nowrap}#smkv-stats td{padding:0;word-break:break-word}
#smkv-stats .smkv-statsx{position:absolute;right:4px;top:4px;background:none;border:0;color:#aab2bf;cursor:pointer;font-size:13px;padding:2px 6px}
#smkv-player #smkv-skip:hover{background:rgba(255,255,255,.92);color:#111}#smkv-player #smkv-skip[hidden]{display:none}
#smkv-lock{position:fixed;inset:0;z-index:60;touch-action:none;cursor:none;-webkit-tap-highlight-color:transparent;-webkit-user-select:none;user-select:none}
#smkv-lock.hint{cursor:default}
#smkv-lock #smkv-lockbtn{position:absolute;left:max(5%,calc(env(safe-area-inset-left) + 12px));top:50%;transform:translateY(-50%);width:64px;height:64px;border-radius:50%;border:none;background:rgba(0,0,0,.6);color:#fff;font-size:28px;padding:0;cursor:pointer;opacity:0;pointer-events:none;transition:opacity .2s;box-shadow:0 2px 12px rgba(0,0,0,.4)}
#smkv-lock.hint #smkv-lockbtn{opacity:1;pointer-events:auto}
#smkv-watch #smkv-controls button{background:transparent;border:none;color:#fff;font-size:15px;padding:4px 8px}
#smkv-watch #smkv-controls button:hover{background:rgba(255,255,255,.12)}
#smkv-time,#smkv-atime{color:#e3e7ed;font-variant-numeric:tabular-nums;font-size:13px;white-space:nowrap}
#smkv-seek,#smkv-aseek,#smkv-np-seek{width:100%;margin:0;-webkit-appearance:none;appearance:none;height:5px;border-radius:3px;cursor:pointer;
  background:linear-gradient(to right,#4a9eff var(--p,0%),rgba(255,255,255,.25) var(--p,0%))}
#smkv-seek::-webkit-slider-thumb,#smkv-aseek::-webkit-slider-thumb,#smkv-np-seek::-webkit-slider-thumb{-webkit-appearance:none;width:13px;height:13px;border-radius:50%;background:#fff}
#smkv-seek::-moz-range-thumb,#smkv-aseek::-moz-range-thumb,#smkv-np-seek::-moz-range-thumb{width:13px;height:13px;border-radius:50%;background:#fff;border:none}
#smkv-vol,#smkv-avol{width:90px}
#smkv-spinner{position:absolute;left:50%;top:50%;width:44px;height:44px;margin:-22px;border:4px solid rgba(255,255,255,.2);border-top-color:#fff;border-radius:50%;
  animation:smkv-spin .8s linear infinite;display:none;pointer-events:none}
#smkv-spinner.show{display:block}
@keyframes smkv-spin{to{transform:rotate(360deg)}}
#smkv-toast{position:fixed;top:16px;left:50%;transform:translateX(-50%);z-index:40;background:rgba(20,24,31,.95);border:1px solid #2a313c;color:#e3e7ed;padding:8px 14px;border-radius:8px;
  font-size:13px;opacity:0;transition:opacity .2s;pointer-events:none;max-width:80%;text-align:center}
#smkv-toast.show{opacity:1;pointer-events:auto}
#smkv-toast button{margin-left:8px;padding:2px 8px;background:#2b6fd6;border:none;color:#fff;border-radius:5px;cursor:pointer}
#smkv-bar{padding:14px 18px 24px}
.smkv-titlerow{display:flex;gap:12px;align-items:center}
#smkv-title{margin:0;font-size:17px;color:#fff;word-break:break-word}
#smkv-meta{color:#7d8696;font-size:13px;margin-top:4px}
.smkv-badge{display:inline-block;padding:0 7px;border-radius:9px;font-size:11px;background:#23402a;color:#8fe0a0}
.smkv-badge.transcode{background:#4a3a1c;color:#ffcf7a}
.smkv-badge.copy{background:#1e3352;color:#9cc8ff}
.smkv-opts{display:flex;flex-wrap:wrap;gap:12px 18px;margin-top:14px}
.smkv-opts label{display:flex;flex-direction:column;gap:4px;font-size:11px;color:#7d8696;text-transform:uppercase;letter-spacing:.5px}
.smkv-opts select{background:#151920;color:#e3e7ed;border:1px solid #2a313c;border-radius:6px;padding:6px 8px;font:13px system-ui,sans-serif;max-width:360px;text-transform:none}
.smkv-group{display:flex;align-items:center;gap:6px;text-transform:none}
#smkv-sd{min-width:44px;text-align:center;color:#e3e7ed;font-size:13px;font-variant-numeric:tabular-nums}
.smkv-keys{margin-top:16px;color:#566070;font-size:12px}
/* audio bar */
#smkv-abar{position:fixed;left:0;right:0;bottom:0;height:76px;z-index:12;background:#12161d;border-top:1px solid #232a34;display:none;align-items:center;gap:14px;padding:0 16px}
#smkv-abar.show{display:flex}
#smkv-acover{width:54px;height:54px;border-radius:6px;overflow:hidden;background:#1d2430;display:grid;place-items:center;color:#6f7988;flex:none}
#smkv-acover img{width:100%;height:100%;object-fit:cover}
.smkv-ainfo{width:220px;min-width:0;display:flex;flex-direction:column}
.smkv-ainfo b{color:#fff;font-weight:500;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.smkv-ainfo span{color:#7d8696;font-size:12px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.smkv-actl{flex:1;display:flex;flex-direction:column;align-items:center;gap:4px;min-width:0}
.smkv-abtns{display:flex;gap:6px;align-items:center}
#smkv-abar button{background:transparent;border:none;color:#c9cfd8;font-size:16px}
#smkv-abar button.big{background:#fff;color:#000;border-radius:50%;width:34px;height:34px;padding:0;font-size:13px}
#smkv-arep{opacity:.45}#smkv-arep.on{opacity:1}
#smkv-abar{isolation:isolate}
#smkv-abar>.smkv-abg{position:absolute;inset:0;z-index:-1;pointer-events:none;background-position:center;background-size:cover;background-repeat:no-repeat;overflow:hidden}
#smkv-abar>.smkv-abg::after{content:"";position:absolute;inset:0;background:linear-gradient(90deg,rgba(18,22,29,calc(var(--dim) + .25)) 0%,rgba(18,22,29,var(--dim)) 30%,rgba(18,22,29,var(--dim)) 70%,rgba(18,22,29,calc(var(--dim) + .25)) 100%)}
#smkv-abar>.smkv-abg[data-fit=contain]{background-size:contain}
#smkv-abar>.smkv-abg[data-fit=repeat]{background-size:auto 100%;background-repeat:repeat-x}
#smkv-abar>.smkv-abg[data-move=pan]{background-size:135% auto;background-repeat:no-repeat;animation:smkv-abg-pan 24s ease-in-out infinite alternate}
#smkv-abar>.smkv-abg[data-move=zoom]{background-size:105% auto;background-repeat:no-repeat;animation:smkv-abg-zoom 14s ease-in-out infinite alternate}
@keyframes smkv-abg-pan{from{background-position:0% 50%}to{background-position:100% 50%}}
@keyframes smkv-abg-zoom{from{background-size:105% auto}to{background-size:140% auto}}
@media (prefers-reduced-motion:reduce){#smkv-abar>.smkv-abg{animation:none!important}}
#smkv-lookpop .bgurl{flex:1;min-width:150px;background:#0d1015;border:1px solid #2d3542;border-radius:6px;color:#fff;padding:4px 8px;font:inherit}
#smkv-lookpop .sep{width:10px}
#smkv-lookpop .bgdim{flex:1}
#smkv-abar>.smkv-viz{position:absolute;left:0;right:0;bottom:100%;width:100%;height:42px;pointer-events:none}
#smkv-np-viz{display:block;width:100%;height:90px;margin:14px 0 -12px}
.smkv-seekfx{position:relative;flex:1;display:block;min-width:0}
.smkv-seekfx>canvas{position:absolute;left:0;right:0;top:-16px;height:calc(100% + 32px);width:100%;pointer-events:none;display:none}
.smkv-seekfx>input{position:relative;z-index:1;display:block}
body.smkv-mpfx .smkv-seekfx>canvas{display:block}
body.smkv-mpfx .smkv-seekfx>input{background:transparent!important}
.smkv-lyr-edit{display:flex;flex-direction:column;gap:8px;height:100%}
.smkv-lyr-edit textarea{flex:1;min-height:260px;background:#0d1015;color:#e8ecf2;border:1px solid #2d3542;border-radius:8px;padding:10px;font:13px/1.6 ui-monospace,Menlo,Consolas,monospace;resize:vertical}
.smkv-lyr-edit .row{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.smkv-lyr-edit [data-a=now]{cursor:pointer;margin-left:auto}
.smkv-lyr-find{display:flex;flex-direction:column;gap:8px;height:100%;overflow:auto}
.smkv-lyr-tr{display:block;font-size:.72em;font-weight:500;opacity:.75;margin-top:2px}
.smkv-lyr-modes{display:flex;gap:4px;align-items:center;flex-wrap:wrap;margin:6px 0 0}
.smkv-lyr-modes [data-lm]{background:#1b212b;border:1px solid #2b3442;color:#aeb7c4;border-radius:14px;padding:3px 10px;font-size:12px;cursor:pointer}
.smkv-lyr-modes [data-lm].on{background:#2c5ad8;border-color:#2c5ad8;color:#fff}
.smkv-pv pre{white-space:pre-wrap;font-size:11.5px;max-height:220px;overflow:auto;background:#0d1117;border:1px solid #222a35;border-radius:6px;padding:8px;margin:4px 0 8px}
.smkv-lyr-find .row{display:flex;gap:6px;flex-wrap:wrap}
.smkv-lyr-find input{flex:1;min-width:120px;background:#0d1015;color:#e8ecf2;border:1px solid #2d3542;border-radius:6px;padding:6px 9px;font:inherit}
.smkv-lyr-find .hit{border:1px solid #232a35;border-radius:8px;background:#11151c}
.smkv-lyr-find .hd{display:flex;justify-content:space-between;gap:10px;align-items:center;padding:8px 10px;cursor:pointer;flex-wrap:wrap}
.smkv-lyr-find .hd:hover{background:#171d27}
.smkv-lyr-find .ok{color:#6fd08c}
.smkv-lyr-find .pv{padding:0 10px 10px}
.smkv-lyr-find pre{white-space:pre-wrap;font-family:inherit;font-size:13px;line-height:1.55;color:#cfd6e0;margin:0 0 8px;max-height:260px;overflow:auto}
#smkv-lookpop{position:fixed;z-index:60;width:min(430px,94vw);background:#161a21;border:1px solid #2a313c;border-radius:12px;padding:12px 14px;box-shadow:0 12px 40px rgba(0,0,0,.55);color:#d7dce4;font-size:13px}
#smkv-lookpop label{display:block;margin:10px 0 5px;color:#8b95a5;font-size:11px;text-transform:uppercase;letter-spacing:.06em}
#smkv-lookpop .row{display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin-top:6px}
#smkv-lookpop button{background:#1f2530;border:1px solid #2d3542;color:#d7dce4;border-radius:14px;padding:4px 10px;font-size:12.5px;cursor:pointer}
#smkv-lookpop button.on{background:#2b6fd6;border-color:#2b6fd6;color:#fff}
#smkv-lookpop input[type=color]{width:30px;height:24px;padding:0;border:1px solid #2d3542;border-radius:6px;background:none;cursor:pointer}
#smkv-lookpop .dim{margin-top:10px;color:#6f7988;font-size:12px}
.smkv-aseekrow{display:flex;gap:10px;align-items:center;width:100%;max-width:640px}
.smkv-aright{display:flex;gap:6px;align-items:center}
#smkv-login{position:fixed;inset:0;background:radial-gradient(ellipse at 50% -10%,#1d2a44 0%,rgba(13,15,19,.97) 55%),#0d0f13;display:none;place-items:center;z-index:50;overflow:auto;padding:24px 0;box-sizing:border-box}
.smkv-lwrap{width:min(360px,92vw);display:flex;flex-direction:column;gap:14px;margin:auto}
.smkv-lhero{text-align:center}
.smkv-llogo{width:96px;height:96px;object-fit:contain;border-radius:22px;box-shadow:0 10px 40px rgba(74,158,255,.18)}
.smkv-lhero h1{margin:10px 0 2px;font-size:26px;color:#fff;letter-spacing:.5px}
.smkv-lmotto{color:#9aa4b2;font-size:13.5px;white-space:pre-line}
.smkv-lnotice{background:rgba(74,158,255,.09);border:1px solid rgba(74,158,255,.35);border-radius:10px;padding:10px 13px;color:#dbe6f5;font-size:13.5px;line-height:1.45;white-space:pre-line;overflow-wrap:anywhere}
.smkv-lnotice a,.smkv-lver a{color:#7fb8ff}
.smkv-ldl{text-align:center}
.smkv-ldlh{color:#8b95a5;font-size:12px;text-transform:uppercase;letter-spacing:.8px;margin-bottom:8px}
.smkv-ldlrow{display:flex;flex-wrap:wrap;gap:6px;justify-content:center}
.smkv-ldlb{display:inline-flex;align-items:center;gap:6px;padding:7px 11px;border:1px solid #2a313c;border-radius:8px;background:#151920;color:#c9cfd8;text-decoration:none;font-size:13px}
.smkv-ldlb:hover{border-color:#4a9eff;color:#fff}
.smkv-ldlb.mine{border-color:#2b6fd6;background:rgba(43,111,214,.16);color:#fff}
.smkv-ldlcol{flex-direction:column;align-items:stretch}
.smkv-ldlb.wide{padding:10px 13px;gap:12px;font-size:14px}
.smkv-ldlb.wide>span:first-child{font-size:22px}
.smkv-ldlt{display:flex;flex-direction:column;gap:2px;text-align:left}
.smkv-ldlt small{color:#8b95a5;font-size:12px}
.smkv-ldlt i{font-style:normal;font-size:11px;color:#7fb8ff;margin-left:6px;font-weight:normal}
.smkv-lver{text-align:center;color:#6b7480;font-size:12px}
#smkv-login.show{display:grid}
#smkv-login button.smkv-lstay{background:transparent;border-color:#2a313c;color:#aab3c0}
body.smkv-guest #smkv-mchat,body.smkv-guest #smkv-people,body.smkv-guest #smkv-vparty,body.smkv-guest #smkv-aparty,
body.smkv-guest #smkv-mtabs a[data-t=watchlist],body.smkv-guest #smkv-mtabs a[data-t=party]{display:none!important}
#smkv-login form{background:#151920;border:1px solid #2a313c;border-radius:12px;padding:22px;display:flex;flex-direction:column;gap:10px;box-shadow:0 12px 40px rgba(0,0,0,.35)}
#smkv-login h2{margin:0 0 4px;font-size:17px;color:#fff}
#smkv-login input[name]{padding:9px 10px;background:#0b0d11;border:1px solid #2a313c;border-radius:6px;color:#fff;font:inherit}
#smkv-login button{background:#2b6fd6;border-color:#2b6fd6;color:#fff;padding:9px}
.smkv-check{font-size:13px;color:#8b95a5;display:flex;gap:6px;align-items:center}
#smkv-login .msg{color:#ff8a8a;font-size:13px;min-height:1em}
/* folded sidebar: a rail of icons (desktop widths only) */
@media (min-width:821px){
  body.smkv-side-mini #smkv-app{grid-template-columns:62px 1fr}
  body.smkv-side-mini #smkv-side header{flex-direction:column;padding:10px 0 6px;gap:6px!important}
  body.smkv-side-mini .smkv-logo-wrap{margin:0}
  body.smkv-side-mini .smkv-logo-wrap>b{display:none}
  body.smkv-side-mini #smkv-app #smkv-decor-badge{position:static;font-size:18px}
  body.smkv-side-mini #smkv-side header>b,body.smkv-side-mini #smkv-side header>small,body.smkv-side-mini #smkv-side header>.smkv-sp{display:none}
  body.smkv-side-mini #smkv-sidefoot{padding:6px 7px 8px}
  body.smkv-side-mini #smkv-sidefoot #smkv-fold{justify-content:center;padding:8px 0}
  body.smkv-side-mini #smkv-sidefoot #smkv-fold>span,body.smkv-side-mini #smkv-sidefoot kbd{display:none}
  body.smkv-side-mini .smkv-fold-ar{transform:rotate(180deg);transform-origin:14.5px 12px}
  body.smkv-side-mini #smkv-whoami{justify-content:center;margin:0 8px 8px;padding:6px 0}
  body.smkv-side-mini #smkv-whoami>:not(.smkv-pav){display:none}
  body.smkv-side-mini #smkv-nav{padding:4px 7px;overflow-x:hidden}
  body.smkv-side-mini #smkv-nav a{justify-content:center;padding:9px 0;position:relative;font-size:17px}
  body.smkv-side-mini #smkv-nav .smkv-nt,body.smkv-side-mini .smkv-navh,body.smkv-side-mini #smkv-nav .smkv-gn{display:none}
  body.smkv-side-mini #smkv-nav .smkv-n{position:absolute;top:2px;right:2px;margin:0;font-size:9.5px;line-height:1;padding:2px 4px;border-radius:8px;background:#232a35;color:#aab3c0}
  body.smkv-side-mini .smkv-modes{flex-direction:column}
  body.smkv-side-mini #smkv-nav .smkv-modes a{padding:7px 0}
  body.smkv-side-mini #smkv-nav details.smkv-ngrp>summary{justify-content:center;padding:7px 0;position:relative}
  body.smkv-side-mini #smkv-nav details.smkv-ngrp>summary::before{position:absolute;left:0}
  body.smkv-side-mini #smkv-nav details.smkv-ngrp>summary .smkv-n{display:none}
  body.smkv-side-mini #smkv-nav details.smkv-ngrp>a{padding-left:0}
  body.smkv-side-mini #smkv-people{padding:6px 4px}
  body.smkv-side-mini .smkv-ph{justify-content:center;font-size:0;padding:4px 0 6px}
  body.smkv-side-mini .smkv-ph>:not(#smkv-chat-open){display:none}
  body.smkv-side-mini .smkv-ph #smkv-chat-open{font-size:16px!important;margin:0}
  body.smkv-side-mini .smkv-person{justify-content:center;padding:5px 0}
  body.smkv-side-mini .smkv-person>div{display:none}
  body.smkv-side-mini #smkv-mini{justify-content:center;margin:auto 6px 8px;padding:8px 0}
  body.smkv-side-mini #smkv-mini>div,body.smkv-side-mini #smkv-mini>button{display:none}
}
@media (max-width:820px){#smkv-sidefoot{display:none!important}}
@media (max-width:820px){
  #smkv-app>*{min-width:0}
  #smkv-view,#smkv-toolbar{padding-left:12px;padding-right:12px}
  .smkv-grid{grid-template-columns:repeat(auto-fill,minmax(110px,1fr));gap:12px}
  .smkv-showhead,.smkv-albumhead,.smkv-dhead{flex-direction:column;align-items:flex-start}
  .smkv-dposter{width:120px}
  .smkv-still{width:120px}
  #smkv-vol,.smkv-ainfo,#smkv-avol,#smkv-aqueue{display:none}
}
/* ---------------------------------------------------------------- phones: an app, not a squeezed page
   a short top bar, the sidebar as a drawer (☰ or a swipe from the left edge), tabs at the bottom,
   and room for the notch and the system bars (viewport-fit=cover) */
#smkv-mtop,#smkv-mtabs,#smkv-scrim{display:none}
@media (max-width:820px){
  html,body{height:100%;overflow:hidden;-webkit-tap-highlight-color:transparent}
  body{touch-action:manipulation}
  :root{--mtop:calc(52px + env(safe-area-inset-top));--mtabs:calc(58px + env(safe-area-inset-bottom))}
  #smkv-app{display:block;height:100dvh!important}
  #smkv-mtop{display:flex;position:fixed;left:0;right:0;top:0;z-index:30;align-items:center;gap:4px;height:var(--mtop);padding:env(safe-area-inset-top) calc(6px + env(safe-area-inset-right)) 0 calc(6px + env(safe-area-inset-left));box-sizing:border-box;background:rgba(13,15,19,.92);backdrop-filter:blur(12px);-webkit-backdrop-filter:blur(12px);border-bottom:1px solid #1a1f27}
  #smkv-mtop button{background:none;border:0;color:#c9cfd8;width:44px;height:44px;display:grid;place-items:center;border-radius:50%;padding:0;position:relative}
  #smkv-mtop button:active{background:#1d232c}
  #smkv-mtop i{position:absolute;top:8px;right:6px;min-width:16px;height:16px;border-radius:8px;background:#e5484d;color:#fff;font:600 10px/16px system-ui;font-style:normal;text-align:center;padding:0 3px;box-sizing:border-box}
  #smkv-mtitle{font-size:17px;color:#fff;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;min-width:0;padding-left:2px}
  #smkv-mme .smkv-av,#smkv-mme img{width:30px;height:30px}
  #smkv-browse{position:fixed;inset:0;overflow:auto;overscroll-behavior:contain;-webkit-overflow-scrolling:touch;padding-top:var(--mtop);padding-bottom:var(--mtabs);box-sizing:border-box;padding-left:env(safe-area-inset-left);padding-right:env(safe-area-inset-right)}
  body.smkv-audio-on #smkv-browse{padding-bottom:calc(var(--mtabs) + 76px)}
  #smkv-toolbar{top:0;padding:10px 12px}
  #smkv-toolbar:empty,#smkv-toolbar:not(:has(> :not([hidden]):not([style*="display: none"]))){display:none}
  #smkv-mtabs{display:flex;position:fixed;left:0;right:0;bottom:0;z-index:30;height:var(--mtabs);padding:0 env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left);box-sizing:border-box;background:rgba(15,18,23,.96);backdrop-filter:blur(12px);-webkit-backdrop-filter:blur(12px);border-top:1px solid #1a1f27}
  #smkv-mtabs a{flex:1;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;color:#7d8696;text-decoration:none;font-size:11px;font-weight:500;-webkit-user-select:none;user-select:none}
  #smkv-mtabs a.on{color:#fff}
  #smkv-mtabs a.on svg{color:#4c8dff}
  body.smkv-music-mode #smkv-mtabs a.on svg{color:#e0609a}
  #smkv-abar{bottom:var(--mtabs);padding-left:calc(12px + env(safe-area-inset-left));padding-right:calc(12px + env(safe-area-inset-right));gap:10px}
  /* the sidebar becomes a drawer */
  #smkv-side{position:fixed;top:0;bottom:0;left:0;width:min(86vw,330px);z-index:40;transform:translateX(-102%);transition:transform .22s ease;border-right:1px solid #1f242d!important;border-bottom:none!important;padding-top:env(safe-area-inset-top);padding-bottom:env(safe-area-inset-bottom);padding-left:env(safe-area-inset-left);box-sizing:border-box;overflow-y:auto;overscroll-behavior:contain;box-shadow:10px 0 40px rgba(0,0,0,.45)}
  body.smkv-drawer #smkv-side{transform:none}
  #smkv-scrim{display:block;position:fixed;inset:0;z-index:39;background:rgba(0,0,0,.5);opacity:0;pointer-events:none;transition:opacity .22s}
  body.smkv-drawer #smkv-scrim{opacity:1;pointer-events:auto}
  #smkv-side #smkv-nav{flex-direction:column;overflow:visible;padding:4px 8px}
  #smkv-side #smkv-nav a{padding:11px 10px;font-size:15px}
  #smkv-side #smkv-nav details.smkv-ngrp{display:block}
  #smkv-side #smkv-nav .smkv-navh{display:block}
  #smkv-side .smkv-n{display:inline-block}
  #smkv-side #smkv-people{max-height:none}
  /* watching a video: the player has the whole screen */
  body.smkv-watching #smkv-mtop,body.smkv-watching #smkv-mtabs{display:none}
  #smkv-watch{padding-top:env(safe-area-inset-top);padding-bottom:env(safe-area-inset-bottom);box-sizing:border-box}
  #smkv-chat{padding-top:env(safe-area-inset-top);padding-bottom:env(safe-area-inset-bottom);box-sizing:border-box}
  /* top:auto — with the desktop top:16px still on, top and bottom stretched it into a tall box */
  #smkv-toast{top:auto;bottom:calc(var(--mtabs) + 12px);width:max-content;max-width:calc(100vw - 32px);box-sizing:border-box;text-align:center}
  /* dialogs open over the bars, inside the notch and the system bars, and their ✕ stays in reach when scrolled */
  #smkv-detail{z-index:35;padding:calc(8px + env(safe-area-inset-top)) calc(8px + env(safe-area-inset-right)) calc(8px + env(safe-area-inset-bottom)) calc(8px + env(safe-area-inset-left))}
  .smkv-dbox{max-height:100%!important;overscroll-behavior:contain}
  .smkv-dbox>.smkv-x{position:sticky;top:10px;float:right;margin:10px -4px -44px 0}
  body.smkv-audio-on #smkv-toast{bottom:calc(var(--mtabs) + 88px)}
}
/* touch screens: no keyboard help; a phone turned sideways plays full screen, like a video app */
@media (hover:none){.smkv-keys{display:none}}
@media (max-width:1000px) and (max-height:540px) and (orientation:landscape){
  body.smkv-watching #smkv-player{aspect-ratio:auto;height:100dvh;max-height:none}
  #smkv-watch{padding-top:0!important}
}
/* installed (PWA): no page behaviours — no pull-to-refresh, no text selection on the interface */
@media (display-mode:standalone),(display-mode:fullscreen){
  html,body{overscroll-behavior:none}
  #smkv-app,#smkv-mtabs,#smkv-mtop,#smkv-abar,#smkv-side{-webkit-user-select:none;user-select:none;-webkit-touch-callout:none}
  #smkv-app input,#smkv-app textarea,#smkv-chat input,#smkv-chat textarea,[contenteditable]{-webkit-user-select:text;user-select:text}
}
`;

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', bootApp);
  else bootApp();
})();
