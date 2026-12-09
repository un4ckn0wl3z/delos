package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Data manager: the admin can read, edit, download and delete the JSON files Delos keeps
// its data in. The running server holds them in memory and would write over an edited file,
// so edits are staged (data dir/.edits/…), and "Apply" takes a snapshot of how things are,
// restarts, and puts them in place before anything loads (applyPendingEdits), like a restore.

const (
	dataEditsDir  = ".edits"
	dataMaxEdit   = 16 << 20 // bigger files can be downloaded but not edited here
	dataDeleteExt = ".delete"
)

// what each file is, for the list
var dataDescriptions = map[string]string{
	"users.json":           "Accounts: password hashes, roles, permissions, limits, avatars",
	"settings.json":        "Server settings (everything under ⚙ Settings)",
	"libraries.json":       "Libraries: names, types, folders, owners, who can see them",
	"progress.json":        "Where everyone stopped, ✓ watched marks, audio/subtitle choices, boost — per user, per file",
	"stats.json":           "Watch time per day, finished titles, song plays (ranking, badges, profiles)",
	"watchlists.json":      "Everyone's watchlists",
	"playlists.json":       "Music playlists",
	"requests.json":        "Film / series requests",
	"announcements.json":   "Announcements",
	"clients.json":         "Apps and browsers each user signed in from",
	"music_state.json":     "Each user's music queue and position",
	"parties.json":         "Watch parties",
	"downloads.json":       "The download queue",
	"traffic_history.json": "What the server sent, per user, per day",
	"later.json":           "Saved for later",
	"hosts.json":           "Known hosts",
	"conversations.json":   "Chat conversations",
}

// dataRel: a data file path from the admin, checked: relative, .json, not in a place that
// isn't data (caches, programs, snapshots, staging) and not the TLS keys.
func (s *Server) dataRel(p string) (string, error) {
	p = filepath.ToSlash(filepath.Clean(strings.TrimSpace(p)))
	if p == "." || p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "../") || p == ".." || filepath.IsAbs(p) {
		return "", errors.New("bad path")
	}
	if !strings.HasSuffix(strings.ToLower(p), ".json") {
		return "", errors.New("only .json files")
	}
	top := strings.SplitN(p, "/", 2)[0]
	if snapshotSkipDirs[top] || top == dataEditsDir || top == "tls" || p == "acme.json" || strings.HasPrefix(top, ".") {
		return "", errors.New("not a data file")
	}
	return p, nil
}

type dataFileInfo struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Desc     string `json:"desc,omitempty"`
	Editable bool   `json:"editable"`
	Staged   string `json:"staged,omitempty"` // "edit" | "delete"
}

func (s *Server) dataStaged() map[string]string {
	out := map[string]string{}
	root := filepath.Join(s.cfg.DataDir, dataEditsDir)
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(rel, dataDeleteExt) {
			out[strings.TrimSuffix(rel, dataDeleteExt)] = "delete"
		} else if strings.HasSuffix(rel, ".json") {
			out[rel] = "edit"
		}
		return nil
	})
	return out
}

func (s *Server) handleDataList(w http.ResponseWriter, r *http.Request) {
	staged := s.dataStaged()
	var out []dataFileInfo
	seen := map[string]bool{}
	filepath.WalkDir(s.cfg.DataDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(s.cfg.DataDir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (snapshotSkipDirs[rel] || rel == dataEditsDir || rel == "tls" || strings.HasPrefix(rel, ".") || rel == "covers" || rel == tmdbImgDir || rel == "avatars") {
				return filepath.SkipDir
			}
			return nil
		}
		if _, err := s.dataRel(rel); err != nil {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		seen[rel] = true
		out = append(out, dataFileInfo{Path: rel, Size: fi.Size(), Modified: fi.ModTime().Unix(), Desc: dataDescriptions[filepath.Base(rel)],
			Editable: fi.Size() <= dataMaxEdit, Staged: staged[rel]})
		return nil
	})
	for rel, st := range staged { // a new file, staged
		if !seen[rel] {
			out = append(out, dataFileInfo{Path: rel, Desc: dataDescriptions[filepath.Base(rel)], Editable: true, Staged: st})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		di, dj := strings.Contains(out[i].Path, "/"), strings.Contains(out[j].Path, "/")
		if di != dj {
			return !di // top-level files first
		}
		return out[i].Path < out[j].Path
	})
	writeJSON(w, 200, map[string]any{"files": out, "pending": len(staged), "restart": restartSupported()})
}

// GET /api/admin/data/file?path=…[&staged=1][&download=1]
func (s *Server) handleDataGet(w http.ResponseWriter, r *http.Request) {
	rel, err := s.dataRel(r.URL.Query().Get("path"))
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	p := filepath.Join(s.cfg.DataDir, filepath.FromSlash(rel))
	if r.URL.Query().Get("staged") != "" {
		if sp := filepath.Join(s.cfg.DataDir, dataEditsDir, filepath.FromSlash(rel)); fileExists(sp) {
			p = sp
		}
	}
	fi, err := os.Stat(p)
	if err != nil {
		httpErr(w, 404, "no such file")
		return
	}
	if r.URL.Query().Get("download") == "" && fi.Size() > dataMaxEdit {
		httpErr(w, 413, "too big to open here — download it instead")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("download") != "" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(rel, "/", "_")+`"`)
	}
	http.ServeFile(w, r, p)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// POST /api/admin/data/stage {"path", "content"} — or {"path","delete":true}, or {"path","unstage":true}
func (s *Server) handleDataStage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, dataMaxEdit+1<<20)
	var b struct {
		Path    string          `json:"path"`
		Content json.RawMessage `json:"content"`
		Delete  bool            `json:"delete"`
		Unstage bool            `json:"unstage"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		httpErr(w, 400, "bad request (or too big)")
		return
	}
	rel, err := s.dataRel(b.Path)
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	stage := filepath.Join(s.cfg.DataDir, dataEditsDir, filepath.FromSlash(rel))
	os.Remove(stage)
	os.Remove(stage + dataDeleteExt)
	switch {
	case b.Unstage:
	case b.Delete:
		os.MkdirAll(filepath.Dir(stage), 0o700)
		if err := os.WriteFile(stage+dataDeleteExt, nil, 0o600); err != nil {
			httpErr(w, 500, err.Error())
			return
		}
	default:
		if len(b.Content) == 0 || !json.Valid(b.Content) {
			httpErr(w, 400, "that isn't valid JSON")
			return
		}
		os.MkdirAll(filepath.Dir(stage), 0o700)
		if err := os.WriteFile(stage, b.Content, 0o600); err != nil {
			httpErr(w, 500, err.Error())
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "pending": len(s.dataStaged())})
}

// POST /api/admin/data/discard — drop every staged change
func (s *Server) handleDataDiscard(w http.ResponseWriter, r *http.Request) {
	os.RemoveAll(filepath.Join(s.cfg.DataDir, dataEditsDir))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// POST /api/admin/data/apply — snapshot, then restart with the staged changes put in place
func (s *Server) handleDataApply(w http.ResponseWriter, r *http.Request) {
	staged := s.dataStaged()
	if len(staged) == 0 {
		httpErr(w, 400, "nothing to apply")
		return
	}
	if !s.snaps.mu.TryLock() {
		httpErr(w, 409, "a snapshot is being made — try again in a moment")
		return
	}
	snap, err := s.snaps.createLocked("pre-edit", false)
	s.snaps.mu.Unlock()
	if err != nil {
		httpErr(w, 500, "couldn't save the current state first: "+err.Error())
		return
	}
	ready := filepath.Join(s.cfg.DataDir, dataEditsDir, ".ready")
	if err := os.WriteFile(ready, []byte(userOf(r)), 0o600); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	names := make([]string, 0, len(staged))
	for k, v := range staged {
		names = append(names, k+" ("+v+")")
	}
	sort.Strings(names)
	log.Printf("data: %s applies %s (snapshot %s first)", userOf(r), strings.Join(names, ", "), snap.Name)
	restart := restartSupported()
	writeJSON(w, 202, map[string]any{"ok": true, "restart": restart, "snapshot": snap.Name})
	if !restart {
		return // put in place at the next start
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		s.flushAll()
		exe, err := os.Executable()
		if err == nil {
			err = restartSelf(exe)
		}
		log.Printf("data: restart failed (%v) — restart the server to apply the changes", err)
	}()
}

// applyPendingEdits runs at start (after a pending restore, before any store loads).
func applyPendingEdits(dataDir string) {
	root := filepath.Join(dataDir, dataEditsDir)
	who, err := os.ReadFile(filepath.Join(root, ".ready"))
	if err != nil {
		return
	}
	n := 0
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".ready" {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		dst := filepath.Join(dataDir, rel)
		if strings.HasSuffix(rel, dataDeleteExt) {
			dst = strings.TrimSuffix(dst, dataDeleteExt)
			if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
				log.Printf("data: delete %s: %v", rel, err)
				return nil
			}
		} else {
			os.MkdirAll(filepath.Dir(dst), 0o700)
			if err := os.Rename(p, dst); err != nil {
				log.Printf("data: %s: %v", rel, err)
				return nil
			}
		}
		n++
		return nil
	})
	os.RemoveAll(root)
	log.Printf("data: %d change(s) by %s are in place", n, strings.TrimSpace(string(who)))
}

func (s *Server) dataRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/data", s.adminOnly(s.handleDataList))
	mux.HandleFunc("GET /api/admin/data/file", s.adminOnly(s.handleDataGet))
	mux.HandleFunc("POST /api/admin/data/stage", s.adminOnly(s.handleDataStage))
	mux.HandleFunc("POST /api/admin/data/discard", s.adminOnly(s.handleDataDiscard))
	mux.HandleFunc("POST /api/admin/data/apply", s.adminOnly(s.handleDataApply))
}
