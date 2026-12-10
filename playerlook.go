package main

// Each user's music player look (web/app.js: MP): the 🎨 choices — spectrum, colours, seek bar —
// and a background picture or GIF of their own behind the player bar. Kept per user, so it
// follows them to every browser. <data>/playerlook/<user>.json and <user>.bg (the picture as it
// came: an animated GIF stays animated). /admin can turn the pictures off and cap their size.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type PlayerLooks struct {
	mu  sync.Mutex
	dir string
}

func NewPlayerLooks(dataDir string) *PlayerLooks {
	d := filepath.Join(dataDir, "playerlook")
	os.MkdirAll(d, 0o700)
	return &PlayerLooks{dir: d}
}

func (p *PlayerLooks) styleFile(u string) string { return filepath.Join(p.dir, u+".json") }
func (p *PlayerLooks) bgFile(u string) string    { return filepath.Join(p.dir, u+".bg") }

// For /api/me: the saved style (raw JSON, or nil) and the picture's version (0 = none).
func (p *PlayerLooks) Get(u string) (json.RawMessage, int64) {
	if !reSafeUser.MatchString(u) {
		return nil, 0
	}
	var style json.RawMessage
	if b, err := os.ReadFile(p.styleFile(u)); err == nil && json.Valid(b) {
		style = b
	}
	var v int64
	if fi, err := os.Stat(p.bgFile(u)); err == nil {
		v = fi.ModTime().UnixMilli()
	}
	return style, v
}

func (p *PlayerLooks) SetStyle(u string, b []byte) error {
	if !reSafeUser.MatchString(u) || !json.Valid(b) || len(b) > 4096 {
		return errors.New("not a player style")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	f := p.styleFile(u)
	if err := os.WriteFile(f+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(f+".tmp", f)
}

var playerBgTypes = map[string]bool{"image/gif": true, "image/png": true, "image/jpeg": true, "image/webp": true}

// SetBg keeps the picture as it is (GIFs keep moving); only real pictures.
func (p *PlayerLooks) SetBg(u string, b []byte) error {
	if !reSafeUser.MatchString(u) {
		return errors.New("no")
	}
	if !playerBgTypes[http.DetectContentType(b)] {
		return errors.New("that isn't a picture (PNG, JPEG, GIF or WebP)")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	f := p.bgFile(u)
	if err := os.WriteFile(f+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(f+".tmp", f)
}

func (p *PlayerLooks) DeleteBg(u string) {
	if reSafeUser.MatchString(u) {
		os.Remove(p.bgFile(u))
	}
}

// Forget a user's look (account deleted).
func (p *PlayerLooks) Forget(u string) {
	if reSafeUser.MatchString(u) {
		os.Remove(p.styleFile(u))
		os.Remove(p.bgFile(u))
	}
}

func playerBgMaxMB(n int) int {
	if n <= 0 || n > 50 {
		return 8
	}
	return n
}

// lookFor /api/me
func (s *Server) lookFor(r *http.Request) map[string]any {
	if isGuest(r) {
		return nil
	}
	st := s.settings.Get()
	style, v := s.looks.Get(userOf(r))
	out := map[string]any{"bgOn": !st.PlayerBgOff, "bgMaxMB": playerBgMaxMB(st.PlayerBgMaxMB)}
	if style != nil {
		out["style"] = style
	}
	if v > 0 && !st.PlayerBgOff {
		out["bg"] = v
	}
	return out
}

func (s *Server) playerLookRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/me/look", s.auth(s.handleLookStyle))
	mux.HandleFunc("GET /api/me/look/bg", s.auth(s.handleLookBgGet))
	mux.HandleFunc("POST /api/me/look/bg", s.auth(s.handleLookBgSet))
	mux.HandleFunc("DELETE /api/me/look/bg", s.auth(s.handleLookBgDelete))
}

func (s *Server) handleLookStyle(w http.ResponseWriter, r *http.Request) {
	if isGuest(r) {
		httpErr(w, 403, "guests can't keep a player style")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil || s.looks.SetStyle(userOf(r), b) != nil {
		httpErr(w, 400, "not a player style")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleLookBgGet(w http.ResponseWriter, r *http.Request) {
	if s.settings.Get().PlayerBgOff || isGuest(r) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(s.looks.bgFile(userOf(r)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	f.Seek(0, io.SeekStart)
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", http.DetectContentType(head[:n]))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // ?v=<version>
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// POST /api/me/look/bg — the picture as the body (or multipart "file"), or {"url": "https://…"}:
// the server fetches it once and keeps the copy (the link may not last).
func (s *Server) handleLookBgSet(w http.ResponseWriter, r *http.Request) {
	st := s.settings.Get()
	if st.PlayerBgOff {
		httpErr(w, 403, "player backgrounds are turned off on this server")
		return
	}
	if isGuest(r) {
		httpErr(w, 403, "guests can't keep a background")
		return
	}
	max := int64(playerBgMaxMB(st.PlayerBgMaxMB)) << 20
	tooBig := "pictures can be up to " + itoaMB(playerBgMaxMB(st.PlayerBgMaxMB))
	r.Body = http.MaxBytesReader(w, r.Body, max+(1<<20))
	var data []byte
	var err error
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		f, _, ferr := r.FormFile("file")
		if ferr != nil {
			httpErr(w, 400, "send the picture in the \"file\" field")
			return
		}
		defer f.Close()
		data, err = io.ReadAll(io.LimitReader(f, max+1))
	case strings.HasPrefix(ct, "application/json"):
		var b struct {
			URL string `json:"url"`
		}
		if json.NewDecoder(r.Body).Decode(&b) != nil {
			httpErr(w, 400, "bad request")
			return
		}
		u, perr := url.Parse(strings.TrimSpace(b.URL))
		if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			httpErr(w, 400, "give a link that starts with https://")
			return
		}
		data, err = fetchPicture(u.String(), max)
		if err != nil {
			httpErr(w, 400, "couldn't get that picture: "+err.Error())
			return
		}
	default:
		data, err = io.ReadAll(io.LimitReader(r.Body, max+1))
	}
	if err != nil || int64(len(data)) > max {
		httpErr(w, 413, tooBig)
		return
	}
	if err := s.looks.SetBg(userOf(r), data); err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	_, v := s.looks.Get(userOf(r))
	writeJSON(w, 200, map[string]any{"bg": v})
}

func (s *Server) handleLookBgDelete(w http.ResponseWriter, r *http.Request) {
	s.looks.DeleteBg(userOf(r))
	writeJSON(w, 200, map[string]any{"bg": 0})
}

func itoaMB(n int) string {
	b, _ := json.Marshal(n)
	return string(b) + " MB"
}

// fetchPicture: a picture from a link, with the download rules (no private addresses).
func fetchPicture(src string, max int64) ([]byte, error) {
	req, err := http.NewRequest("GET", src, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Delos/"+version+")")
	req.Header.Set("Accept", "image/*")
	c := httpClientFor(false)
	c.Timeout = 30 * time.Second
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("the site answered " + resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("it's too big")
	}
	return b, nil
}
