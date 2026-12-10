package main

// Music playlists: each user keeps their own, made of track paths ("<library>/<file>").
// Tracks the user can't open (library removed / access taken away) are simply skipped by the apps.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Playlist struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Tracks  []string `json:"tracks"`
	Created int64    `json:"created"`
	Updated int64    `json:"updated"`
	Public  bool     `json:"public,omitempty"` // others see it (Listen now → Playlists from others)
	Plays   int      `json:"plays,omitempty"`  // times others opened it to play
}

type Playlists struct {
	mu   sync.Mutex
	file string
	by   map[string][]*Playlist // user → playlists
}

const maxPlaylists, maxPlaylistTracks = 500, 10000

func NewPlaylists(dataDir string) *Playlists {
	p := &Playlists{file: filepath.Join(dataDir, "playlists.json"), by: map[string][]*Playlist{}}
	if b, err := os.ReadFile(p.file); err == nil {
		if err := json.Unmarshal(b, &p.by); err != nil {
			log.Printf("playlists: %v", err)
		}
	}
	return p
}

func (p *Playlists) saveLocked() error {
	b, err := json.Marshal(p.by)
	if err != nil {
		return err
	}
	if err := os.WriteFile(p.file+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p.file+".tmp", p.file)
}

// MovePrefix: tracks under from now live under to (a folder moved to another library).
func (p *Playlists) MovePrefix(from, to string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	changed := false
	for _, list := range p.by {
		for _, pl := range list {
			for i, t := range pl.Tracks {
				if strings.HasPrefix(t, from) {
					pl.Tracks[i] = to + strings.TrimPrefix(t, from)
					changed = true
				}
			}
		}
	}
	if changed {
		p.saveLocked()
	}
}

func (p *Playlists) find(user, id string) *Playlist {
	for _, x := range p.by[user] {
		if x.ID == id {
			return x
		}
	}
	return nil
}

func cleanPlaylistName(n string) string {
	n = strings.Join(strings.Fields(n), " ")
	if len(n) > 120 {
		n = n[:120]
	}
	return n
}

// cleanTracks keeps paths into libraries the user can open (and drops blanks).
func (s *Server) cleanTracks(r *http.Request, in []string) []string {
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.TrimSpace(t)
		lib, _, ok := strings.Cut(t, "/")
		if t == "" || !ok || strings.Contains(t, "..") || !s.canAccess(r, lib) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (s *Server) playlistRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/playlists", s.auth(s.handlePlaylists))
	mux.HandleFunc("POST /api/playlists", s.auth(s.handlePlaylistCreate))
	mux.HandleFunc("GET /api/playlists/{id}", s.auth(s.handlePlaylistGet))
	mux.HandleFunc("PUT /api/playlists/{id}", s.auth(s.handlePlaylistUpdate))
	mux.HandleFunc("POST /api/playlists/{id}/add", s.auth(s.handlePlaylistAdd))
	mux.HandleFunc("DELETE /api/playlists/{id}", s.auth(s.handlePlaylistDelete))
	mux.HandleFunc("GET /api/playlists-public", s.auth(s.handlePlaylistsPublic))
}

// publicFind: someone else's public playlist with that id, and its owner.
func (p *Playlists) publicFind(id string) (*Playlist, string) {
	for u, list := range p.by {
		for _, x := range list {
			if x.ID == id && x.Public {
				return x, u
			}
		}
	}
	return nil, ""
}

// GET /api/playlists-public → other people's public playlists, as this viewer sees them (only
// songs from libraries they can open; none left → not listed). Newest changes first.
func (s *Server) handlePlaylistsPublic(w http.ResponseWriter, r *http.Request) {
	if !s.features()["publicPlaylists"] {
		writeJSON(w, 200, map[string]any{"playlists": []any{}})
		return
	}
	me := userOf(r)
	type pub struct {
		playlistSummary
		Owner string `json:"owner"`
		Plays int    `json:"plays"`
	}
	p := s.playlists
	p.mu.Lock()
	out := []pub{}
	for u, list := range p.by {
		if u == me {
			continue
		}
		for _, x := range list {
			if !x.Public {
				continue
			}
			ok := s.cleanTracks(r, x.Tracks)
			if len(ok) == 0 {
				continue
			}
			first := ok
			if len(first) > 4 {
				first = first[:4]
			}
			out = append(out, pub{playlistSummary{x.ID, x.Name, len(ok), x.Updated, append([]string{}, first...), true}, u, x.Plays})
		}
	}
	p.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	if len(out) > 60 {
		out = out[:60]
	}
	writeJSON(w, 200, map[string]any{"playlists": out})
}

type playlistSummary struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Count   int      `json:"count"`
	Updated int64    `json:"updated"`
	First   []string `json:"first"` // a few tracks, for cover art
	Public  bool     `json:"public,omitempty"`
}

// GET /api/playlists → my playlists (newest first)
func (s *Server) handlePlaylists(w http.ResponseWriter, r *http.Request) {
	p := s.playlists
	p.mu.Lock()
	list := p.by[userOf(r)]
	out := make([]playlistSummary, 0, len(list))
	for _, x := range list {
		first := x.Tracks
		if len(first) > 4 {
			first = first[:4]
		}
		out = append(out, playlistSummary{x.ID, x.Name, len(x.Tracks), x.Updated, append([]string{}, first...), x.Public})
	}
	p.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	writeJSON(w, 200, map[string]any{"playlists": out})
}

// POST /api/playlists {name, tracks?}
func (s *Server) handlePlaylistCreate(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name   string   `json:"name"`
		Tracks []string `json:"tracks"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	name := cleanPlaylistName(b.Name)
	if name == "" {
		httpErr(w, 400, "name the playlist")
		return
	}
	tracks := s.cleanTracks(r, b.Tracks)
	if len(tracks) > maxPlaylistTracks {
		tracks = tracks[:maxPlaylistTracks]
	}
	me := userOf(r)
	p := s.playlists
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.by[me]) >= maxPlaylists {
		httpErr(w, 400, "too many playlists")
		return
	}
	now := time.Now().Unix()
	x := &Playlist{ID: chatID(), Name: name, Tracks: tracks, Created: now, Updated: now}
	p.by[me] = append(p.by[me], x)
	if err := p.saveLocked(); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, x)
}

func (s *Server) handlePlaylistGet(w http.ResponseWriter, r *http.Request) {
	p := s.playlists
	p.mu.Lock()
	defer p.mu.Unlock()
	x := p.find(userOf(r), r.PathValue("id"))
	if x == nil {
		// someone else's, if it's public: only the songs this viewer can open
		o, owner := p.publicFind(r.PathValue("id"))
		if o == nil || !s.features()["publicPlaylists"] {
			httpErr(w, 404, "no such playlist")
			return
		}
		if r.URL.Query().Get("play") == "1" {
			o.Plays++
			p.saveLocked()
		}
		c := *o
		c.Tracks = s.cleanTracks(r, o.Tracks)
		writeJSON(w, 200, map[string]any{"id": c.ID, "name": c.Name, "tracks": c.Tracks, "created": c.Created, "updated": c.Updated, "public": true, "owner": owner, "plays": c.Plays})
		return
	}
	writeJSON(w, 200, x)
}

// PUT /api/playlists/{id} {name?, tracks?} — rename, or replace the track list (reorder / remove)
func (s *Server) handlePlaylistUpdate(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name   *string   `json:"name"`
		Tracks *[]string `json:"tracks"`
		Public *bool     `json:"public"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if b.Public != nil && *b.Public && (isGuest(r) || !s.features()["publicPlaylists"]) {
		httpErr(w, 403, "public playlists are turned off on this server")
		return
	}
	var tracks []string
	if b.Tracks != nil {
		tracks = s.cleanTracks(r, *b.Tracks)
		if len(tracks) > maxPlaylistTracks {
			httpErr(w, 400, "too many songs in one playlist")
			return
		}
	}
	p := s.playlists
	p.mu.Lock()
	defer p.mu.Unlock()
	x := p.find(userOf(r), r.PathValue("id"))
	if x == nil {
		httpErr(w, 404, "no such playlist")
		return
	}
	if b.Name != nil {
		n := cleanPlaylistName(*b.Name)
		if n == "" {
			httpErr(w, 400, "name the playlist")
			return
		}
		x.Name = n
	}
	if b.Tracks != nil {
		x.Tracks = tracks
	}
	if b.Public != nil {
		x.Public = *b.Public
	}
	x.Updated = time.Now().Unix()
	if err := p.saveLocked(); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, x)
}

// POST /api/playlists/{id}/add {tracks} — append (songs already in it are skipped)
func (s *Server) handlePlaylistAdd(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Tracks []string `json:"tracks"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	add := s.cleanTracks(r, b.Tracks)
	p := s.playlists
	p.mu.Lock()
	defer p.mu.Unlock()
	x := p.find(userOf(r), r.PathValue("id"))
	if x == nil {
		httpErr(w, 404, "no such playlist")
		return
	}
	have := map[string]bool{}
	for _, t := range x.Tracks {
		have[t] = true
	}
	added := 0
	for _, t := range add {
		if !have[t] && len(x.Tracks) < maxPlaylistTracks {
			have[t] = true
			x.Tracks = append(x.Tracks, t)
			added++
		}
	}
	x.Updated = time.Now().Unix()
	if err := p.saveLocked(); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"added": added, "playlist": x})
}

func (s *Server) handlePlaylistDelete(w http.ResponseWriter, r *http.Request) {
	me := userOf(r)
	p := s.playlists
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.by[me]
	for i, x := range list {
		if x.ID == r.PathValue("id") {
			p.by[me] = append(list[:i:i], list[i+1:]...)
			if err := p.saveLocked(); err != nil {
				httpErr(w, 500, err.Error())
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	httpErr(w, 404, "no such playlist")
}
