package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The HTTP side.
//
//	GET  /v1/status    any site: is a bridge here, is this site paired, Discord's state (paired only)
//	POST /v1/activity  paired sites: {clientId, tab, activity | null}
//	GET  /v1/tvs       paired sites: the TVs on this computer's network (?search=1: look again first)
//	POST /v1/tv        paired sites: {id, action: play|resume|pause|stop|seek|volume|state|next|prev, uri, meta, pos, volume,
//	                   queue: [{uri, meta}], index} — with a queue the bridge plays it through by itself (songs)
//	POST /v1/follow    paired sites: {url, clientId} — show what the user plays on other devices (follow.go); url "" = stop
//	POST /v1/worker    paired sites: {url} — translate subtitles for it with Ollama here (worker.go); url "" = stop
//	GET  /pair?origin= the bridge's own page: "Let <site> set your Discord status?"
//	GET  /             the bridge's own page: Discord, paired sites, start with the computer, stop
//
// The bridge's own pages carry a per-run token in their forms, and their POSTs must come from
// the bridge's own origin, so another site can't pair itself or press the buttons. Host is
// checked against DNS rebinding, and the pages can't be framed (clickjacking).

type Server struct {
	port      int
	self      map[string]bool // the bridge's own origins
	hosts     map[string]bool
	pageToken string // in the forms of the bridge's own pages
	ctlToken  string // for the command line (-quit, upgrades): in a file only this user can read
	store     *Store
	pres      *Presence
	tv        *Finder  // the TVs on this computer's network (tv.go)
	q         tvQueues // songs a TV plays one after the other (tvqueue.go)
	upd       *Updater // updates itself (update.go); nil in tests
	quit      chan struct{}
}

func newServer(port int, st *Store, pres *Presence) *Server {
	s := &Server{port: port, store: st, pres: pres, tv: NewFinder(), quit: make(chan struct{}),
		pageToken: randHex(24), ctlToken: randHex(24), self: map[string]bool{}, hosts: map[string]bool{}}
	for _, h := range []string{"127.0.0.1", "localhost", "[::1]"} {
		hp := h + ":" + strconv.Itoa(port)
		s.hosts[hp] = true
		s.self["http://"+hp] = true
	}
	return s
}

var (
	clientIDRe = regexp.MustCompile(`^[0-9]{17,20}$`)
	tabRe      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// normOrigin: "https://media.example.com:26480" — scheme and host only.
func normOrigin(o string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(o))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), true
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.hosts[strings.ToLower(r.Host)] {
		http.Error(w, "wrong host", http.StatusMisdirectedRequest)
		return
	}
	switch p := r.URL.Path; {
	case strings.HasPrefix(p, "/v1/"):
		s.api(w, r)
	case p == "/control/quit" && r.Method == "POST":
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Bridge-Token")), []byte(s.ctlToken)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		w.WriteHeader(204)
		s.stop()
	case p == "/" && r.Method == "GET":
		s.home(w, r)
	case p == "/pair" && r.Method == "GET":
		s.pairPage(w, r)
	case r.Method == "POST" && (p == "/pair" || p == "/unpair" || p == "/autostart" || p == "/quit" || p == "/autoupdate" || p == "/update" || p == "/voices" || p == "/transcribe"):
		s.action(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) stop() {
	select {
	case <-s.quit:
	default:
		close(s.quit)
	}
}

// ---------------------------------------------------------------- API (for the web app)

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	h := w.Header()
	if origin != "" {
		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Vary", "Origin")
	}
	if r.Method == "OPTIONS" {
		h.Set("Access-Control-Allow-Methods", "GET, POST")
		h.Set("Access-Control-Allow-Headers", "Content-Type")
		h.Set("Access-Control-Allow-Private-Network", "true")
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(204)
		return
	}
	o, _ := normOrigin(origin)
	paired := o != "" && s.store.Has(o)
	status := func(code int) {
		v := map[string]any{"app": "delos-bridge", "version": version, "paired": paired}
		if paired { // only paired sites learn who is signed in to Discord
			v["discord"], v["user"] = s.pres.Status()
			_, v["following"] = s.store.Follows()[o]
			_, v["worker"] = s.store.Workers()[o]
			v["ollama"] = ollamaStatus()
		}
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	switch {
	case r.URL.Path == "/v1/status" && r.Method == "GET":
		status(200)
	case r.URL.Path == "/v1/activity" && r.Method == "POST":
		if !paired {
			status(403)
			return
		}
		var b struct {
			ClientID string          `json:"clientId"`
			Tab      string          `json:"tab"`
			Activity json.RawMessage `json:"activity"`
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 32<<10))
		if err != nil || json.Unmarshal(body, &b) != nil || !tabRe.MatchString(b.Tab) {
			http.Error(w, "bad request", 400)
			return
		}
		act := b.Activity
		if len(act) == 0 || string(act) == "null" {
			act = nil
		} else if act[0] != '{' || len(act) > 16<<10 || !clientIDRe.MatchString(b.ClientID) {
			http.Error(w, "bad activity", 400)
			return
		}
		s.pres.Set(o, b.Tab, b.ClientID, act)
		status(200)
	case r.URL.Path == "/v1/tvs" && r.Method == "GET":
		if !paired {
			status(403)
			return
		}
		if r.URL.Query().Get("search") == "1" {
			s.tv.Search(3 * time.Second)
		} else if time.Since(s.tv.Searched()) > 2*time.Minute {
			go s.tv.Search(3 * time.Second)
		}
		writeJSON(w, 200, map[string]any{"app": "delos-bridge", "tvs": s.tv.List(), "searched": s.tv.Searched().Unix()})
	case r.URL.Path == "/v1/tv" && r.Method == "POST":
		if !paired {
			status(403)
			return
		}
		s.tvAction(w, r, o)
	case r.URL.Path == "/v1/follow" && r.Method == "POST":
		if !paired {
			status(403)
			return
		}
		var b Follow
		body, err := io.ReadAll(io.LimitReader(r.Body, 8<<10))
		if err != nil || json.Unmarshal(body, &b) != nil || (b.URL != "" && (!sameSite(b.URL, o) || !strings.Contains(b.URL, "/api/presence/mine?") || !clientIDRe.MatchString(b.ClientID))) {
			http.Error(w, "bad request", 400)
			return
		}
		if b.URL == "" {
			b.ClientID = ""
		}
		if err := s.store.SetFollow(o, b); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if b.URL == "" {
			s.pres.SetRemote(o, "", nil)
		}
		status(200)
	case r.URL.Path == "/v1/worker" && r.Method == "POST":
		if !paired {
			status(403)
			return
		}
		var b struct{ URL string }
		body, err := io.ReadAll(io.LimitReader(r.Body, 8<<10))
		if err != nil || json.Unmarshal(body, &b) != nil || (b.URL != "" && (!sameSite(b.URL, o) || !strings.Contains(b.URL, "/api/subtr/work?"))) {
			http.Error(w, "bad request", 400)
			return
		}
		if err := s.store.SetWorker(o, b.URL); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		status(200)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// sameSite: u is an address on the site o ("https://host:port") — the only place a page may
// point a TV at. Plain http on the same host and port counts too: Delos answers both there, and
// gives TVs http links (many TVs can't open https).
func sameSite(u, o string) bool {
	x, err := url.Parse(u)
	if err != nil || (x.Scheme != "https" && x.Scheme != "http") || x.User != nil {
		return false
	}
	y, err := url.Parse(o)
	return err == nil && strings.EqualFold(hostPort(x), hostPort(y))
}

// hostPort: host:port, with the scheme's own port when there's none.
func hostPort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return u.Host
	}
	return u.Hostname() + map[string]string{"https": ":443", "http": ":80"}[u.Scheme]
}

func (s *Server) tvAction(w http.ResponseWriter, r *http.Request, origin string) {
	var b struct {
		ID, Action, URI, Meta string
		Pos                   float64
		Volume                int
		Queue                 []Media
		Index                 int
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20)) // a long playlist, with its metadata
	if err != nil || json.Unmarshal(body, &b) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	tv, ok := s.tv.Get(b.ID)
	if !ok {
		writeJSON(w, 404, map[string]any{"app": "delos-bridge", "error": "that TV isn't on this network any more"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	fail := func(err error) { writeJSON(w, 502, map[string]any{"app": "delos-bridge", "error": err.Error()}) }
	switch b.Action {
	case "state":
		st, err := s.tv.State(ctx, tv)
		if err != nil {
			fail(err)
			return
		}
		out := map[string]any{"app": "delos-bridge", "state": st.State, "pos": st.Pos, "duration": st.Duration, "uri": st.URI, "volume": st.Volume}
		if i, n, ok := s.queueAt(tv.ID); ok {
			out["qi"], out["qn"] = i, n
		}
		writeJSON(w, 200, out)
		return
	case "play":
		var q *tvQueue
		if len(b.Queue) > 0 {
			if len(b.Queue) > 500 || b.Index < 0 || b.Index >= len(b.Queue) {
				http.Error(w, "bad queue", 400)
				return
			}
			b.URI, b.Meta = b.Queue[b.Index].URI, b.Queue[b.Index].Meta
			q = &tvQueue{items: b.Queue, i: b.Index}
		}
		for _, m := range append([]Media{{URI: b.URI}}, b.Queue...) {
			if !sameSite(m.URI, origin) {
				writeJSON(w, 403, map[string]any{"app": "delos-bridge", "error": "a TV can only be sent files from the site that asks"})
				return
			}
		}
		s.setQueue(tv.ID, nil)
		err = s.tv.Play(ctx, tv, Media{URI: b.URI, Meta: b.Meta})
		if err == nil {
			s.setQueue(tv.ID, q)
			log.Printf("%s: playing on %s%s", origin, tv.Name, map[bool]string{true: " (a list)", false: ""}[q != nil])
		}
	case "next", "prev":
		err = s.step(ctx, tv, map[string]int{"next": 1, "prev": -1}[b.Action])
	case "resume":
		err = s.tv.Resume(ctx, tv)
	case "pause":
		err = s.tv.Pause(ctx, tv)
	case "stop":
		s.setQueue(tv.ID, nil)
		err = s.tv.Stop(ctx, tv)
	case "seek":
		err = s.tv.Seek(ctx, tv, b.Pos)
	case "volume":
		err = s.tv.SetVolume(ctx, tv, b.Volume)
	default:
		http.Error(w, "bad action", 400)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	writeJSON(w, 200, map[string]any{"app": "delos-bridge", "ok": true})
}

// ---------------------------------------------------------------- the bridge's own pages

func (s *Server) pageHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "same-origin") // not no-referrer: that makes the browser send "Origin: null" with the forms
}

func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	// a form on one of the bridge's own pages: its origin and its token
	if !s.self[r.Header.Get("Origin")] || r.ParseForm() != nil ||
		subtle.ConstantTimeCompare([]byte(r.PostForm.Get("token")), []byte(s.pageToken)) != 1 {
		http.Error(w, "This form has expired — reload the page and try again.", 403)
		return
	}
	switch r.URL.Path {
	case "/pair":
		o, ok := normOrigin(r.PostForm.Get("origin"))
		if !ok {
			http.Error(w, "bad site address", 400)
			return
		}
		if err := s.store.Set(o, true); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		log.Printf("paired %s", o)
		s.pageHeaders(w)
		pageTpl.Execute(w, map[string]any{"Done": o, "Version": version})
		return
	case "/unpair":
		o, _ := normOrigin(r.PostForm.Get("origin"))
		s.store.Set(o, false)
		s.pres.Forget(o)
		log.Printf("unpaired %s", o)
	case "/autostart":
		if err := setAutostart(r.PostForm.Get("on") == "1"); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "/autoupdate":
		if err := s.store.SetAutoUpdate(r.PostForm.Get("on") == "1"); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "/voices":
		if err := s.store.SetVoices(strings.TrimSpace(r.PostForm.Get("cmd"))); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "/transcribe":
		if err := s.store.SetTranscribe(strings.TrimSpace(r.PostForm.Get("cmd"))); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	case "/update":
		if s.upd != nil {
			done := make(chan struct{})
			go func() { s.upd.Check(context.Background(), true); close(done) }()
			select { // a quick answer shows on the page; a download carries on (and restarts the bridge)
			case <-done:
			case <-time.After(8 * time.Second):
			}
		}
	case "/quit":
		s.pageHeaders(w)
		pageTpl.Execute(w, map[string]any{"Stopped": true, "Version": version})
		go s.stop()
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	st, user := s.pres.Status()
	upd := ""
	if s.upd != nil {
		at, latest, status := s.upd.Status()
		switch {
		case at.IsZero():
			upd = "Not checked yet"
		default:
			upd = "Checked " + at.Format("Jan 2 15:04") + ": " + status
			if latest != "" && status != "up to date" && !strings.Contains(status, latest) {
				upd += " (newest: " + latest + ")"
			}
		}
	}
	s.pageHeaders(w)
	pageTpl.Execute(w, map[string]any{
		"Home": true, "Version": version, "Token": s.pageToken, "Sites": s.store.List(), "Follows": followed(s.store.Follows()), "Workers": workerSet(s.store.Workers()),
		"Discord": discordText(st, user), "AutoOK": autostartSupported(), "Auto": autostartEnabled(),
		"Upd": upd, "AutoUpd": s.store.AutoUpdate(), "Voices": s.store.Voices(), "Transcribe": s.store.Transcribe(), "HasWorkers": len(s.store.Workers()) > 0,
	})
}

// followed: the sites whose user's other devices show too, for the page.
func workerSet(m map[string]string) map[string]bool {
	out := map[string]bool{}
	for o := range m {
		out[o] = true
	}
	return out
}

func followed(m map[string]Follow) map[string]bool {
	out := map[string]bool{}
	for o := range m {
		out[o] = true
	}
	return out
}

func (s *Server) pairPage(w http.ResponseWriter, r *http.Request) {
	o, ok := normOrigin(r.URL.Query().Get("origin"))
	s.pageHeaders(w)
	if !ok {
		w.WriteHeader(400)
		pageTpl.Execute(w, map[string]any{"Bad": true, "Version": version})
		return
	}
	pageTpl.Execute(w, map[string]any{"Pair": o, "Already": s.store.Has(o), "Insecure": strings.HasPrefix(o, "http://") && !isLoopbackOrigin(o),
		"Version": version, "Token": s.pageToken})
}

func isLoopbackOrigin(o string) bool {
	u, _ := url.Parse(o)
	h := u.Hostname()
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func discordText(st, user string) string {
	switch st {
	case "connected":
		if user != "" {
			return "Connected — showing on " + user + "'s profile"
		}
		return "Connected"
	case "connecting":
		return "Connecting…"
	case "notRunning":
		return "Discord isn't running (or isn't signed in)"
	}
	return "Waiting — nothing is playing"
}

var pageTpl = template.Must(template.New("p").Funcs(template.FuncMap{"sprintf": fmt.Sprintf}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Delos Bridge</title>
<style>
 body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0d0f13;color:#c9cfd8;font:15px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif}
 .box{background:#161a21;border:1px solid #2a313c;border-radius:12px;padding:24px 26px;width:min(480px,92vw);box-shadow:0 10px 40px rgba(0,0,0,.5)}
 h1{margin:0 0 4px;font-size:19px;color:#fff} .v{color:#6b7482;font-size:12px;margin-bottom:16px}
 h2{font-size:13px;text-transform:uppercase;letter-spacing:.5px;color:#8b95a5;margin:18px 0 6px}
 .site{font-weight:600;color:#fff;word-break:break-all} .dim{color:#8b95a5;font-size:13px} .warn{color:#f0c674;font-size:13px}
 ul{list-style:none;padding:0;margin:0} li{display:flex;align-items:center;gap:8px;padding:6px 0;border-top:1px solid #222833} li:first-child{border-top:none}
 li span{flex:1;word-break:break-all}
 button{padding:8px 14px;border-radius:7px;border:1px solid #2a313c;background:#222833;color:#d7dce4;font:inherit;cursor:pointer}
 button.primary{background:#5865f2;border-color:#5865f2;color:#fff} button.small{padding:3px 10px;font-size:13px}
 .row{display:flex;gap:8px;justify-content:flex-end;margin-top:18px;flex-wrap:wrap} form{margin:0;display:inline}
</style></head><body><div class="box">
<h1>🎮 Delos Bridge</h1><div class="v">{{.Version}} · shows what you play in Delos on your Discord profile, and plays on the TVs on this network</div>
{{if .Pair}}
  {{if .Already}}
    <p><span class="site">{{.Pair}}</span> is already connected. You can close this tab.</p>
  {{else}}
    <p>Let <span class="site">{{.Pair}}</span> use Delos Bridge?</p>
    <p class="dim">It will be able to show <i>Watching …</i> / <i>Listening to …</i> on the Discord account signed in on this computer, and to find the TVs on this network and play its own files on them — nothing else. Only allow your own Delos server.</p>
    {{if .Insecure}}<p class="warn">This address is plain http — browsers only let https sites (or this computer) reach the bridge.</p>{{end}}
    <div class="row">
      <button type="button" onclick="window.close()">Don't allow</button>
      <form method="post" action="/pair"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="origin" value="{{.Pair}}"><button class="primary">Allow</button></form>
    </div>
  {{end}}
{{else if .Done}}
  <p>✅ <span class="site">{{.Done}}</span> is connected. Go back to Delos — your Discord status follows what you play, and Play on… shows the TVs on this network.</p>
  <p class="dim">You can close this tab.</p>
  <script>setTimeout(function(){window.close()},1500)</script>
{{else if .Stopped}}
  <p>Delos Bridge has stopped. Start it again from its program file{{if .AutoOK}}, or sign out and in{{end}}.</p>
{{else if .Bad}}
  <p>This link is broken — open it from Delos (Chats → 🎮 Discord status).</p>
{{else}}
  <h2>Discord</h2><div>{{.Discord}}</div>
  <h2>Connected sites</h2>
  {{if .Sites}}<ul>{{range .Sites}}<li><span>{{.}}{{if index $.Follows .}}<br><span class="dim">also what you play on your other devices (phone, TV…)</span>{{end}}{{if index $.Workers .}}<br><span class="dim">translates its subtitles with Ollama on this computer</span>{{end}}</span><form method="post" action="/unpair"><input type="hidden" name="token" value="{{$.Token}}"><input type="hidden" name="origin" value="{{.}}"><button class="small">Remove</button></form></li>{{end}}</ul>
  {{else}}<div class="dim">None yet — in Delos, open Chats → 🎮 Discord status → Connect.</div>{{end}}
  {{if .AutoOK}}<h2>Startup</h2>
  <form method="post" action="/autostart"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="on" value="{{if .Auto}}0{{else}}1{{end}}">
    <span class="dim">{{if .Auto}}Starts with the computer.{{else}}Doesn't start with the computer.{{end}}</span> <button class="small">{{if .Auto}}Turn off{{else}}Turn on{{end}}</button></form>{{end}}
  {{if .HasWorkers}}<h2>Who speaks (subtitle translation)</h2>
  <div class="dim">A program that works out who speaks when in a film's sound — pyannote or WhisperX through <code>delos-voices.py</code> (see Delos's guide). Delos gives it the sound file as its last argument and reads JSON from it.</div>
  <form method="post" action="/voices" style="display:flex;gap:6px;margin-top:6px"><input type="hidden" name="token" value="{{.Token}}">
    <input name="cmd" value="{{.Voices}}" placeholder="python delos-voices.py --hf-token hf_…" style="flex:1;padding:6px 8px;border-radius:7px;border:1px solid #2a313c;background:#0d0f13;color:#d7dce4;font:13px monospace">
    <button class="small">Save</button></form>
  <h2>Subtitles from the sound</h2>
  <div class="dim">A program that writes down what's said in a film's sound — faster-whisper or WhisperX through <code>delos-transcribe.py</code> (see Delos's guide). Delos adds <code>--model</code>, <code>--language</code>, <code>--diarize</code>… and the sound file last, and reads JSON from it.</div>
  <form method="post" action="/transcribe" style="display:flex;gap:6px;margin-top:6px"><input type="hidden" name="token" value="{{.Token}}">
    <input name="cmd" value="{{.Transcribe}}" placeholder="python delos-transcribe.py" style="flex:1;padding:6px 8px;border-radius:7px;border:1px solid #2a313c;background:#0d0f13;color:#d7dce4;font:13px monospace">
    <button class="small">Save</button></form>{{end}}
  <h2>Updates</h2>
  <div class="dim">{{.Upd}}</div>
  <form method="post" action="/autoupdate"><input type="hidden" name="token" value="{{.Token}}"><input type="hidden" name="on" value="{{if .AutoUpd}}0{{else}}1{{end}}">
    <span class="dim">{{if .AutoUpd}}Updates itself (checks once a day).{{else}}Doesn't update itself.{{end}}</span> <button class="small">{{if .AutoUpd}}Turn off{{else}}Turn on{{end}}</button></form>
  <form method="post" action="/update"><input type="hidden" name="token" value="{{.Token}}"><button class="small">Check now</button></form>
  <div class="row"><form method="post" action="/quit"><input type="hidden" name="token" value="{{.Token}}"><button>Stop the bridge</button></form></div>
{{end}}
</div></body></html>`))
