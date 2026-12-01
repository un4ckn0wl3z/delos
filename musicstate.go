package main

// Carry on listening on another device: each client (web, apps) tells the server what it
// is playing — the queue, the song and the spot in it — and on start a client picks up
// the newest state, paused there, wherever it was played last.
//
//	GET  /api/music/state → {"state": {...}} ({} when nothing)
//	POST /api/music/state {queue: [song…], index, pos, playing, device, deviceId}
//	                      (an empty queue clears it: the player was closed)

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type musicState struct {
	Queue    []json.RawMessage `json:"queue"`
	Index    int               `json:"index"`
	Pos      float64           `json:"pos"`
	Playing  bool              `json:"playing"`
	Device   string            `json:"device"`   // "Web", "Android app", …
	DeviceID string            `json:"deviceId"` // a random id per browser / app install
	At       int64             `json:"at"`       // unix ms, set by the server
}

type MusicStates struct {
	path  string
	mu    sync.Mutex
	m     map[string]*musicState
	timer *time.Timer
}

func NewMusicStates(dataDir string) *MusicStates {
	ms := &MusicStates{path: filepath.Join(dataDir, "music_state.json"), m: map[string]*musicState{}}
	if b, err := os.ReadFile(ms.path); err == nil {
		json.Unmarshal(b, &ms.m)
	}
	return ms
}

func (ms *MusicStates) Get(user string) *musicState {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return ms.m[user]
}

func (ms *MusicStates) Set(user string, st *musicState) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if st == nil {
		delete(ms.m, user)
	} else {
		ms.m[user] = st
	}
	// clients report every few seconds while playing: write the file at most every 10 s
	if ms.timer == nil {
		ms.timer = time.AfterFunc(10*time.Second, ms.flush)
	}
}

func (ms *MusicStates) flush() {
	ms.mu.Lock()
	ms.timer = nil
	b, err := json.Marshal(ms.m)
	ms.mu.Unlock()
	if err != nil {
		return
	}
	tmp := ms.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		err = os.Rename(tmp, ms.path)
		if err != nil {
			log.Printf("music state: %v", err)
		}
	}
}

func (s *Server) musicStateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/music/state", s.auth(func(w http.ResponseWriter, r *http.Request) {
		st := s.musicStates.Get(userOf(r))
		if st == nil {
			writeJSON(w, 200, map[string]any{})
			return
		}
		writeJSON(w, 200, map[string]any{"state": st})
	}))
	mux.HandleFunc("POST /api/music/state", s.auth(func(w http.ResponseWriter, r *http.Request) {
		var b musicState
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&b); err != nil {
			httpErr(w, 400, "bad request")
			return
		}
		user := userOf(r)
		if len(b.Queue) == 0 {
			s.musicStates.Set(user, nil)
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		// keep it to the songs around the one playing
		if len(b.Queue) > 1000 || b.Index < 0 || b.Index >= len(b.Queue) {
			httpErr(w, 400, "queue: at most 1000 songs, index inside it")
			return
		}
		for _, q := range b.Queue {
			if len(q) > 8192 || len(q) == 0 || q[0] != '{' {
				httpErr(w, 400, "bad song in the queue")
				return
			}
		}
		b.Device = strings.TrimSpace(b.Device)
		if len(b.Device) > 60 {
			b.Device = b.Device[:60]
		}
		if len(b.DeviceID) > 64 {
			b.DeviceID = b.DeviceID[:64]
		}
		if b.Pos < 0 {
			b.Pos = 0
		}
		b.At = time.Now().UnixMilli()
		s.musicStates.Set(user, &b)
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
}
