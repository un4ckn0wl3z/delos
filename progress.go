package main

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Progress is the per-file watch state shared by every client (browser, app).
type Progress struct {
	Pos      float64 `json:"pos"`
	Duration float64 `json:"duration,omitempty"`
	Audio    *int    `json:"audio,omitempty"` // audio-relative index (0:a:N)
	Sub      *int    `json:"sub,omitempty"`   // subtitle-relative index, -1 = off
	Gain     float64 `json:"gain,omitempty"`  // volume boost for this file (×1.5 … ×3); 0 = none
	Done     int64   `json:"done,omitempty"`  // when it was watched to the end or marked watched; 0 = not
	Updated  int64   `json:"updated"`
}

type ProgressStore struct {
	mu    sync.Mutex
	file  string
	users map[string]map[string]*Progress // user → path → progress
	dirty bool
}

type progressFile struct {
	Version int                             `json:"version"`
	Users   map[string]map[string]*Progress `json:"users"`
}

// NewProgressStore loads progress.json. A v1 file (single-user, path → progress)
// is migrated to [legacyOwner].
func NewProgressStore(dir, legacyOwner string) *ProgressStore {
	ps := &ProgressStore{file: filepath.Join(dir, "progress.json"), users: map[string]map[string]*Progress{}}
	if b, err := os.ReadFile(ps.file); err == nil {
		var f progressFile
		if json.Unmarshal(b, &f) == nil && f.Version >= 2 && f.Users != nil {
			ps.users = f.Users
		} else {
			var old map[string]*Progress
			if err := json.Unmarshal(b, &old); err == nil && legacyOwner != "" {
				ps.users[legacyOwner] = old
				ps.dirty = true
				log.Printf("progress.json: migrated %d entries to user %q", len(old), legacyOwner)
			} else if err != nil {
				log.Printf("progress.json unreadable, starting empty: %v", err)
			}
		}
	}
	go func() { // flush at most every 2s
		for range time.Tick(2 * time.Second) {
			ps.flush()
		}
	}()
	return ps
}

func (ps *ProgressStore) flush() {
	ps.mu.Lock()
	if !ps.dirty {
		ps.mu.Unlock()
		return
	}
	b, err := json.Marshal(progressFile{Version: 2, Users: ps.users})
	ps.dirty = false
	ps.mu.Unlock()
	if err != nil {
		return
	}
	tmp := ps.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		os.Rename(tmp, ps.file)
	}
}

func (ps *ProgressStore) Get(user, path string) *Progress {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if p, ok := ps.users[user][path]; ok {
		c := *p
		return &c
	}
	return nil
}

func (ps *ProgressStore) All(user string) map[string]Progress {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := make(map[string]Progress, len(ps.users[user]))
	for k, v := range ps.users[user] {
		out[k] = *v
	}
	return out
}

// Recent returns entries of every user updated within [within].
func (ps *ProgressStore) Recent(within time.Duration) []WatchEntry {
	cut := time.Now().Add(-within).Unix()
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := []WatchEntry{} // never null in JSON (the dashboard reads .length)
	for u, m := range ps.users {
		for path, p := range m {
			if p.Updated >= cut {
				out = append(out, WatchEntry{User: u, Path: path, Progress: *p})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}

type WatchEntry struct {
	User string `json:"user"`
	Path string `json:"path"`
	Progress
}

// List returns one user's entries, newest first.
func (ps *ProgressStore) List(user string) []WatchEntry {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := []WatchEntry{}
	for path, p := range ps.users[user] {
		out = append(out, WatchEntry{User: user, Path: path, Progress: *p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}

func (ps *ProgressStore) Count(user string) (total, inProgress int) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, p := range ps.users[user] {
		total++
		if p.Pos > 0 {
			inProgress++
		}
	}
	return
}

// PrefixKeys rewrites every path key as prefix+key (single-root → library migration).
func (ps *ProgressStore) PrefixKeys(prefix string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for u, m := range ps.users {
		n := make(map[string]*Progress, len(m))
		for k, v := range m {
			n[prefix+k] = v
		}
		ps.users[u] = n
	}
	ps.dirty = true
}

// MovePrefix renames keys starting with from to start with to (a folder moved to another library).
func (ps *ProgressStore) MovePrefix(from, to string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, m := range ps.users {
		for k, v := range m {
			if strings.HasPrefix(k, from) {
				delete(m, k)
				m[to+strings.TrimPrefix(k, from)] = v
				ps.dirty = true
			}
		}
	}
}

func (ps *ProgressStore) Clear(user string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	delete(ps.users, user)
	ps.dirty = true
}

type progressUpdate struct {
	Path     string   `json:"path"`
	Pos      *float64 `json:"pos"`
	Duration float64  `json:"duration"`
	Audio    *int     `json:"audio"`
	Sub      *int     `json:"sub"`
	Gain     *float64 `json:"gain"`
	Done     bool     `json:"done"`
}

func (ps *ProgressStore) Update(user string, u progressUpdate) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	m := ps.users[user]
	if m == nil {
		m = map[string]*Progress{}
		ps.users[user] = m
	}
	p := m[u.Path]
	if p == nil {
		p = &Progress{}
	}
	if u.Duration > 0 {
		p.Duration = u.Duration
	}
	if u.Pos != nil {
		p.Pos = *u.Pos
	}
	if u.Done || (p.Duration > 0 && p.Pos > p.Duration-120) {
		p.Pos = 0 // finished: forget the position but keep track choices
		if p.Done == 0 {
			p.Done = time.Now().Unix()
		}
	}
	if u.Audio != nil {
		p.Audio = u.Audio
	}
	if u.Sub != nil {
		p.Sub = u.Sub
	}
	if u.Gain != nil {
		p.Gain = clampGain(*u.Gain)
	}
	p.Updated = time.Now().Unix()
	m[u.Path] = p
	ps.dirty = true
}

// clampGain: a volume boost of ×1 … ×3 (stored as 0 when there's none)
func clampGain(g float64) float64 {
	if !(g > 1.01) { // also NaN
		return 0
	}
	if g > 3 {
		return 3
	}
	return math.Round(g*100) / 100
}

// SetDone marks files watched (where they stopped is forgotten) or not watched.
func (ps *ProgressStore) SetDone(user string, paths []string, on bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	m := ps.users[user]
	if m == nil {
		m = map[string]*Progress{}
		ps.users[user] = m
	}
	now := time.Now().Unix()
	for _, path := range paths {
		p := m[path]
		if p == nil {
			if !on {
				continue
			}
			p = &Progress{}
			m[path] = p
		}
		if on {
			p.Pos, p.Done = 0, now
		} else {
			p.Done = 0
		}
		p.Updated = now
	}
	ps.dirty = true
}

// ClearDone takes every watched mark of a user off; returns how many.
func (ps *ProgressStore) ClearDone(user string) int {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	n := 0
	for _, p := range ps.users[user] {
		if p.Done != 0 {
			p.Done = 0
			n++
		}
	}
	if n > 0 {
		ps.dirty = true
	}
	return n
}

// DoneOf: path → when, for everything a user has watched or marked watched.
func (ps *ProgressStore) DoneOf(user string) map[string]int64 {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := map[string]int64{}
	for path, p := range ps.users[user] {
		if p.Done != 0 {
			out[path] = p.Done
		}
	}
	return out
}

// GET  /api/progress            → {"items": {path: Progress}}
// GET  /api/progress?path=...   → Progress or {}
// POST /api/progress            {"path","pos","duration","audio","sub","gain","done"}
func (s *Server) handleProgressGet(w http.ResponseWriter, r *http.Request) {
	if p := r.URL.Query().Get("path"); p != "" {
		if pr := s.progress.Get(userOf(r), p); pr != nil {
			writeJSON(w, 200, pr)
		} else {
			writeJSON(w, 200, map[string]any{})
		}
		return
	}
	writeJSON(w, 200, map[string]any{"items": s.progress.All(userOf(r))})
}

func (s *Server) handleProgressPost(w http.ResponseWriter, r *http.Request) {
	var u progressUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&u); err != nil || u.Path == "" {
		httpErr(w, 400, "bad request")
		return
	}
	if _, _, err := s.resolveFor(r, u.Path); err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	s.progress.Update(userOf(r), u)
	if u.Pos != nil || u.Done {
		pos := 0.0
		if u.Pos != nil {
			pos = *u.Pos
		}
		s.stats.Video(userOf(r), u.Path, pos, u.Duration, u.Done)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

var mimeTypes = map[string]string{
	".mkv": "video/x-matroska", ".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm",
	".mov": "video/quicktime", ".avi": "video/x-msvideo", ".ts": "video/mp2t", ".m2ts": "video/mp2t",
	".mp3": "audio/mpeg", ".flac": "audio/flac", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg",
	".oga": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav", ".mka": "audio/x-matroska",
}

// GET /api/raw?path=  — the original file with HTTP Range support (used by the app's mpv player).
func (s *Server) handleRaw(w http.ResponseWriter, r *http.Request) {
	p, st, err := s.resolveFor(r, r.URL.Query().Get("path"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	f, err := os.Open(p)
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	defer f.Close()
	release, ok := s.startStream(w, r, "") // Direct play: no server work, but counts per user
	if !ok {
		return
	}
	defer release()
	defer s.conns.Add(userOf(r), r, r.URL.Query().Get("path"), "direct")()
	if ct, ok := mimeTypes[strings.ToLower(filepath.Ext(p))]; ok {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "private, no-transform")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}
