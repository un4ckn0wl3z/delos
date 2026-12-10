package main

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Snapshots: the whole of Delos's data — users, settings, libraries, progress, chat, playlists,
// requests, edits, certificates… — in one .tar.gz, like a VM snapshot. Admins make, download,
// upload, restore and delete them; auto snapshots run on a schedule and old ones are pruned.
// Media files are never in a snapshot: on a new server the admin copies them over and maps
// each library's old folder to the new one when restoring.
//
// Restoring can't swap files under a running server (every store lives in memory), so it stages
// the snapshot in <data>/.restore, restarts, and the swap happens at start before anything loads
// (applyPendingRestore). A "pre-restore" snapshot of the current state is made first.

const snapshotFormat = 1

type SnapshotLibrary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Path  string `json:"path"`
	Owner string `json:"owner,omitempty"`
}

type SnapshotManifest struct {
	App         string            `json:"app"` // "delos"
	Format      int               `json:"format"`
	Version     string            `json:"version"`
	Created     int64             `json:"created"`
	Host        string            `json:"host"`
	Kind        string            `json:"kind"` // manual | auto | pre-restore | pre-edit
	Artwork     bool              `json:"artwork"`
	Users       int               `json:"users"`
	Libraries   []SnapshotLibrary `json:"libraries"`
	UserLibRoot string            `json:"userLibRoot,omitempty"`
	Files       int               `json:"files"`
	Bytes       int64             `json:"bytes"`
}

type SnapshotInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	SnapshotManifest
}

var reSnapshotName = regexp.MustCompile(`^delos-[A-Za-z0-9._-]+\.tar\.gz$`)

// what a snapshot leaves out: caches that are rebuilt, programs, the snapshots themselves,
// the Docker image's rtorrent session (rtorrent runs beside us), half-written files
var snapshotSkipDirs = map[string]bool{"bin": true, "tmp": true, "backups": true, ".restore": true, ".edits": true, "rtorrent": true,
	"lyrics": true, "previews": true, "trailers": true, "trickplay": true, "logs": true}

func snapshotSkipFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".tmp", ".part", ".vtt", ".ass", ".sup":
		return true
	}
	return false
}

type Snapshots struct {
	s    *Server
	mu   sync.Mutex // one snapshot / restore at a time
	busy string
}

func NewSnapshots(s *Server) *Snapshots {
	b := &Snapshots{s: s}
	go func() {
		time.Sleep(2 * time.Minute) // let the server settle first
		for {
			b.autoTick()
			time.Sleep(10 * time.Minute)
		}
	}()
	return b
}

// Dir: where snapshots are kept — <data>/backups, or the admin's folder.
func (b *Snapshots) Dir() string {
	if d := strings.TrimSpace(b.s.settings.Get().BackupDir); d != "" {
		return d
	}
	return filepath.Join(b.s.cfg.DataDir, "backups")
}

// ---------------------------------------------------------------- making one

func (b *Snapshots) Create(kind string, artwork bool) (SnapshotInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.createLocked(kind, artwork)
}

func (b *Snapshots) createLocked(kind string, artwork bool) (SnapshotInfo, error) {
	b.busy = "Making a snapshot"
	defer func() { b.busy = "" }()
	s := b.s
	s.flushAll() // what's waiting in memory goes to disk first
	dir := b.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SnapshotInfo{}, err
	}
	host, _ := os.Hostname()
	now := time.Now()
	m := SnapshotManifest{App: "delos", Format: snapshotFormat, Version: version, Created: now.Unix(), Host: host, Kind: kind,
		Artwork: artwork, Users: s.users.Count(), UserLibRoot: s.userLibRoot()}
	for _, l := range s.libs.List() {
		m.Libraries = append(m.Libraries, SnapshotLibrary{ID: l.ID, Name: l.Name, Type: l.Type, Path: l.Path, Owner: l.Owner})
	}
	files, err := b.dataFiles(artwork)
	if err != nil {
		return SnapshotInfo{}, err
	}
	for _, f := range files {
		m.Files++
		m.Bytes += f.size
	}
	name := fmt.Sprintf("delos-%s-%s.tar.gz", now.Format("2006-01-02_150405"), kind)
	final := filepath.Join(dir, name)
	tmp := final + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return SnapshotInfo{}, err
	}
	err = writeSnapshot(out, m, s.cfg.DataDir, files)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, final)
	}
	if err != nil {
		os.Remove(tmp)
		return SnapshotInfo{}, err
	}
	st, _ := os.Stat(final)
	log.Printf("snapshot: %s (%d files, %s of data, %d bytes packed)", name, m.Files, sizeStr(m.Bytes), st.Size())
	return SnapshotInfo{Name: name, Size: st.Size(), SnapshotManifest: m}, nil
}

type dataFile struct {
	rel  string // slash-separated, relative to the data dir
	size int64
	mod  time.Time
}

// dataFiles: what goes into a snapshot from the data dir.
func (b *Snapshots) dataFiles(artwork bool) ([]dataFile, error) {
	root := b.s.cfg.DataDir
	backupDir, _ := filepath.Abs(b.Dir())
	var out []dataFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil // unreadable: skip
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		top := strings.SplitN(rel, "/", 2)[0]
		if d.IsDir() {
			abs, _ := filepath.Abs(p)
			if snapshotSkipDirs[top] || ((top == "covers" || top == tmdbImgDir) && !artwork) || abs == backupDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || snapshotSkipFile(d.Name()) {
			return nil // links, sockets, caches, half-written files
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		out = append(out, dataFile{rel: rel, size: fi.Size(), mod: fi.ModTime()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, err
}

// writeSnapshot: manifest.json first, then data/<files>.
func writeSnapshot(w io.Writer, m SnapshotManifest, root string, files []dataFile) error {
	gz, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0o600, Size: int64(len(mb)), ModTime: time.Unix(m.Created, 0), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	if _, err := tw.Write(mb); err != nil {
		return err
	}
	for _, f := range files {
		src, err := os.Open(filepath.Join(root, filepath.FromSlash(f.rel)))
		if err != nil {
			continue // gone since the walk
		}
		st, err := src.Stat()
		if err != nil {
			src.Close()
			continue
		}
		hdr := &tar.Header{Name: "data/" + f.rel, Mode: 0o600, Size: st.Size(), ModTime: st.ModTime(), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			src.Close()
			return err
		}
		_, err = io.CopyN(tw, src, st.Size())
		src.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", f.rel, err)
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// ---------------------------------------------------------------- reading one

// readManifest reads the first entry of a snapshot.
func readManifest(file string) (SnapshotManifest, error) {
	var m SnapshotManifest
	f, err := os.Open(file)
	if err != nil {
		return m, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return m, errors.New("not a Delos snapshot (not a .tar.gz)")
	}
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != "manifest.json" || h.Size > 4<<20 {
		return m, errors.New("not a Delos snapshot (no manifest)")
	}
	if err := json.NewDecoder(io.LimitReader(tr, 4<<20)).Decode(&m); err != nil || m.App != "delos" {
		return m, errors.New("not a Delos snapshot (bad manifest)")
	}
	return m, nil
}

func (b *Snapshots) List() []SnapshotInfo {
	entries, _ := os.ReadDir(b.Dir())
	out := []SnapshotInfo{}
	for _, e := range entries {
		if e.IsDir() || !reSnapshotName.MatchString(e.Name()) {
			continue
		}
		p := filepath.Join(b.Dir(), e.Name())
		m, err := readManifest(p)
		if err != nil {
			continue
		}
		if strings.Contains(e.Name(), "-uploaded") {
			m.Kind = "uploaded" // a copy brought in from elsewhere: kept until deleted
		}
		fi, _ := e.Info()
		out = append(out, SnapshotInfo{Name: e.Name(), Size: fi.Size(), SnapshotManifest: m})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

func (b *Snapshots) path(name string) (string, error) {
	if !reSnapshotName.MatchString(name) {
		return "", errors.New("bad snapshot name")
	}
	p := filepath.Join(b.Dir(), name)
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("no such snapshot")
	}
	return p, nil
}

// ---------------------------------------------------------------- schedule

func (b *Snapshots) autoTick() {
	st := b.s.settings.Get()
	if st.BackupEvery <= 0 {
		return
	}
	var newest int64
	for _, x := range b.List() {
		if x.Kind == "auto" && x.Created > newest {
			newest = x.Created
		}
	}
	if time.Since(time.Unix(newest, 0)) < time.Duration(st.BackupEvery)*time.Hour {
		return
	}
	if _, err := b.Create("auto", st.BackupArtwork); err != nil {
		log.Printf("auto snapshot failed: %v", err)
		return
	}
	b.prune()
}

// prune keeps the newest N auto snapshots (and the 3 newest pre-restore ones).
func (b *Snapshots) prune() {
	keep := b.s.settings.Get().BackupKeep
	if keep <= 0 {
		keep = 7
	}
	n := map[string]int{}
	for _, x := range b.List() { // newest first
		limit := map[string]int{"auto": keep, "pre-restore": 3, "pre-edit": 5}[x.Kind]
		if limit == 0 {
			continue // manual and uploaded ones stay until deleted
		}
		if n[x.Kind]++; n[x.Kind] > limit {
			if os.Remove(filepath.Join(b.Dir(), x.Name)) == nil {
				log.Printf("snapshot: pruned %s", x.Name)
			}
		}
	}
}

// ---------------------------------------------------------------- restoring

type PathMap struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// underDir: p is dir or inside it (either separator — the snapshot may come from another OS).
func underDir(p, dir string) bool {
	dir = strings.TrimRight(dir, "/\\")
	return dir != "" && (p == dir || strings.HasPrefix(p, dir+"/") || strings.HasPrefix(p, dir+"\\"))
}

// mapPath rewrites p by the longest matching From prefix (whole path components only).
func mapPath(p string, maps []PathMap) string {
	best, bestLen := "", -1
	for _, m := range maps {
		from := strings.TrimRight(m.From, "/\\")
		if from == "" || m.To == "" {
			continue
		}
		if underDir(p, from) {
			if len(from) > bestLen {
				best, bestLen = strings.TrimRight(m.To, "/\\")+p[len(from):], len(from)
			}
		}
	}
	if bestLen < 0 {
		return p
	}
	return best
}

// Stage unpacks a snapshot into <data>/.restore, maps the library folders, keeps what belongs to
// this machine (rtorrent address, snapshot settings, and — unless asked — its certificates),
// and marks it ready for the next start.
func (b *Snapshots) Stage(file string, maps []PathMap, withTLS bool) (SnapshotManifest, error) {
	m, err := readManifest(file)
	if err != nil {
		return m, err
	}
	if m.Format > snapshotFormat {
		return m, fmt.Errorf("this snapshot is from a newer Delos (%s) — update this server first", m.Version)
	}
	stage := filepath.Join(b.s.cfg.DataDir, ".restore")
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return m, err
	}
	fail := func(err error) (SnapshotManifest, error) { os.RemoveAll(stage); return m, err }
	if err := extractSnapshot(file, stage); err != nil {
		return fail(err)
	}
	if !withTLS {
		os.RemoveAll(filepath.Join(stage, "tls"))
	}
	// libraries: new folders
	lf := filepath.Join(stage, "libraries.json")
	if raw, err := os.ReadFile(lf); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil {
			if libs, ok := doc["libraries"].([]any); ok {
				for _, x := range libs {
					if l, ok := x.(map[string]any); ok {
						if p, ok := l["path"].(string); ok {
							l["path"] = mapPath(p, maps)
						}
					}
				}
			}
			out, _ := json.MarshalIndent(doc, "", "  ")
			if err := os.WriteFile(lf, out, 0o600); err != nil {
				return fail(err)
			}
		}
	}
	// settings: map the personal-library folder; keep this machine's own ones
	sf := filepath.Join(stage, "settings.json")
	if raw, err := os.ReadFile(sf); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil {
			if p, ok := doc["userLibRoot"].(string); ok && p != "" {
				doc["userLibRoot"] = mapPath(p, maps)
			} else if m.UserLibRoot != "" { // the old server used its default: keep the files' new home
				if np := mapPath(m.UserLibRoot, maps); np != m.UserLibRoot {
					doc["userLibRoot"] = np
				}
			}
			cur, _ := json.Marshal(b.s.settings.Get())
			var here map[string]any
			json.Unmarshal(cur, &here)
			for _, k := range []string{"rtorrent", "backupEvery", "backupKeep", "backupDir", "backupArtwork"} {
				if v, ok := here[k]; ok {
					doc[k] = v
				} else {
					delete(doc, k)
				}
			}
			out, _ := json.MarshalIndent(doc, "", "  ")
			if err := os.WriteFile(sf, out, 0o600); err != nil {
				return fail(err)
			}
		}
	}
	mb, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(stage, ".ready"), mb, 0o600); err != nil {
		return fail(err)
	}
	return m, nil
}

// extractSnapshot unpacks data/* of a snapshot into dst — regular files and folders only,
// nothing outside dst.
func extractSnapshot(file, dst string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("the snapshot is damaged: %w", err)
		}
		if h.Name == "manifest.json" || !strings.HasPrefix(h.Name, "data/") {
			continue
		}
		rel := path.Clean(strings.TrimPrefix(h.Name, "data/"))
		if rel == "." || strings.HasPrefix(rel, "../") || rel == ".." || path.IsAbs(rel) || strings.Contains(rel, "\\") {
			return fmt.Errorf("the snapshot has a bad path: %q", h.Name)
		}
		if top := strings.SplitN(rel, "/", 2)[0]; snapshotSkipDirs[top] {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			out.Close()
			if err != nil {
				return fmt.Errorf("the snapshot is damaged: %w", err)
			}
			os.Chtimes(target, h.ModTime, h.ModTime)
		default:
			// links and devices: never
		}
	}
}

// applyPendingRestore runs at start, before any store loads: a staged snapshot replaces the
// data dir's contents. What the snapshot doesn't have is kept only when it's optional here
// (artwork, this machine's certificates); everything Delos doesn't snapshot stays as it is.
func applyPendingRestore(dataDir string) {
	stage := filepath.Join(dataDir, ".restore")
	ready := filepath.Join(stage, ".ready")
	mb, err := os.ReadFile(ready)
	if err != nil {
		return
	}
	var m SnapshotManifest
	json.Unmarshal(mb, &m)
	os.Remove(ready)
	staged := map[string]bool{}
	entries, _ := os.ReadDir(stage)
	for _, e := range entries {
		staged[e.Name()] = true
	}
	keepIfMissing := map[string]bool{"covers": true, tmdbImgDir: true, "tls": true}
	cur, _ := os.ReadDir(dataDir)
	for _, e := range cur {
		n := e.Name()
		if snapshotSkipDirs[n] || (!e.IsDir() && snapshotSkipFile(n)) {
			continue // caches, programs, snapshots, rtorrent: not ours to replace
		}
		if !staged[n] && keepIfMissing[n] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dataDir, n)); err != nil {
			log.Printf("restore: remove %s: %v", n, err)
		}
	}
	moved := 0
	for _, e := range entries {
		if err := os.Rename(filepath.Join(stage, e.Name()), filepath.Join(dataDir, e.Name())); err != nil {
			log.Printf("restore: %s: %v", e.Name(), err)
			continue
		}
		moved++
	}
	os.RemoveAll(stage)
	log.Printf("restore: the snapshot of %s from %s (Delos %s) is in place (%d entries)", time.Unix(m.Created, 0).Format("2006-01-02 15:04"), cmpOr(m.Host, "?"), m.Version, moved)
}

func sizeStr(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%d KB", (n+1023)/1024)
	}
}

// ---------------------------------------------------------------- admin API

func (s *Server) snapshotRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/snapshots", s.adminOnly(s.handleSnapshots))
	mux.HandleFunc("POST /api/admin/snapshots", s.adminOnly(s.handleSnapshotCreate))
	mux.HandleFunc("POST /api/admin/snapshots/settings", s.adminOnly(s.handleSnapshotSettings))
	mux.HandleFunc("POST /api/admin/snapshots/upload", s.adminOnly(s.handleSnapshotUpload))
	mux.HandleFunc("POST /api/admin/snapshots/purge", s.adminOnly(s.handleSnapshotPurge))
	mux.HandleFunc("GET /api/admin/snapshots/{name}", s.adminOnly(s.handleSnapshotInfo))
	mux.HandleFunc("GET /api/admin/snapshots/{name}/download", s.adminOnly(s.handleSnapshotDownload))
	mux.HandleFunc("POST /api/admin/snapshots/{name}/restore", s.adminOnly(s.handleSnapshotRestore))
	mux.HandleFunc("DELETE /api/admin/snapshots/{name}", s.adminOnly(s.handleSnapshotDelete))
}

func (s *Server) snapshotsView() map[string]any {
	st := s.settings.Get()
	os.MkdirAll(s.snaps.Dir(), 0o700)
	_, free, _ := diskUsage(s.snaps.Dir())
	return map[string]any{"items": s.snaps.List(), "dir": s.snaps.Dir(), "defaultDir": filepath.Join(s.cfg.DataDir, "backups"), "free": free,
		"every": st.BackupEvery, "keep": cmpOrInt(st.BackupKeep, 7), "artwork": st.BackupArtwork, "busy": s.snaps.busy,
		"restart": restartSupported(), "version": version}
}

func cmpOrInt(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.snapshotsView())
}

func (s *Server) handleSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Artwork bool `json:"artwork"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	info, err := s.snaps.Create("manual", b.Artwork)
	if err != nil {
		httpErr(w, 500, "couldn't make the snapshot: "+err.Error())
		return
	}
	log.Printf("snapshot: %s made %s", userOf(r), info.Name)
	writeJSON(w, 200, map[string]any{"made": info, "view": s.snapshotsView()})
}

func (s *Server) handleSnapshotSettings(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Every   *int    `json:"every"`
		Keep    *int    `json:"keep"`
		Dir     *string `json:"dir"`
		Artwork *bool   `json:"artwork"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	st := s.settings.Get()
	if b.Every != nil {
		if *b.Every < 0 || *b.Every > 24*31 {
			httpErr(w, 400, "every: 0 (off) to 744 hours")
			return
		}
		st.BackupEvery = *b.Every
	}
	if b.Keep != nil {
		if *b.Keep < 1 || *b.Keep > 365 {
			httpErr(w, 400, "keep: 1 to 365")
			return
		}
		st.BackupKeep = *b.Keep
	}
	if b.Dir != nil {
		d := strings.TrimSpace(*b.Dir)
		if d != "" {
			if !filepath.IsAbs(d) {
				httpErr(w, 400, "the folder must be a full path, e.g. /home/me/delos-snapshots")
				return
			}
			if err := os.MkdirAll(d, 0o700); err != nil {
				httpErr(w, 400, "can't use that folder: "+err.Error())
				return
			}
		}
		st.BackupDir = d
	}
	if b.Artwork != nil {
		st.BackupArtwork = *b.Artwork
	}
	if err := s.settings.Set(st); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	go s.snaps.prune()
	writeJSON(w, 200, s.snapshotsView())
}

// POST /api/admin/snapshots/upload — a snapshot file as the body (from this or another server)
func (s *Server) handleSnapshotUpload(w http.ResponseWriter, r *http.Request) {
	dir := s.snaps.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	tmp, err := os.CreateTemp(dir, ".upload-*.part")
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	_, err = io.Copy(tmp, http.MaxBytesReader(w, r.Body, 16<<30))
	tmp.Close()
	if err != nil {
		os.Remove(tmp.Name())
		httpErr(w, 400, "upload failed: "+err.Error())
		return
	}
	m, err := readManifest(tmp.Name())
	if err != nil {
		os.Remove(tmp.Name())
		httpErr(w, 400, err.Error())
		return
	}
	name := fmt.Sprintf("delos-%s-uploaded.tar.gz", time.Unix(m.Created, 0).Format("2006-01-02_150405"))
	final := filepath.Join(dir, name)
	if _, err := os.Stat(final); err == nil {
		name = fmt.Sprintf("delos-%s-uploaded-%d.tar.gz", time.Unix(m.Created, 0).Format("2006-01-02_150405"), time.Now().Unix())
		final = filepath.Join(dir, name)
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		os.Remove(tmp.Name())
		httpErr(w, 500, err.Error())
		return
	}
	log.Printf("snapshot: %s uploaded %s (from %s, Delos %s)", userOf(r), name, m.Host, m.Version)
	writeJSON(w, 200, map[string]any{"name": name, "view": s.snapshotsView()})
}

func (s *Server) handleSnapshotPurge(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Kind          string   `json:"kind"` // auto | pre-restore | all
		OlderThanDays int      `json:"olderThanDays"`
		Names         []string `json:"names"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	n := 0
	if len(b.Names) > 0 {
		for _, name := range b.Names {
			if p, err := s.snaps.path(name); err == nil && os.Remove(p) == nil {
				n++
			}
		}
	} else {
		cut := time.Now().AddDate(0, 0, -b.OlderThanDays).Unix()
		for _, x := range s.snaps.List() {
			if (b.Kind == "all" || x.Kind == b.Kind) && x.Created < cut && os.Remove(filepath.Join(s.snaps.Dir(), x.Name)) == nil {
				n++
			}
		}
	}
	log.Printf("snapshot: %s deleted %d", userOf(r), n)
	writeJSON(w, 200, map[string]any{"deleted": n, "view": s.snapshotsView()})
}

// GET /api/admin/snapshots/{name} — the manifest, and whether each library folder exists here
func (s *Server) handleSnapshotInfo(w http.ResponseWriter, r *http.Request) {
	p, err := s.snaps.path(r.PathValue("name"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	m, err := readManifest(p)
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	type folder struct {
		Path   string   `json:"path"`
		Exists bool     `json:"exists"`
		Libs   []string `json:"libs"`
	}
	// one row per folder to map: each server library's folder, and the personal-library root
	var folders []folder
	idx := map[string]int{}
	add := func(p, lib string) {
		if p == "" {
			return
		}
		if i, ok := idx[p]; ok {
			folders[i].Libs = append(folders[i].Libs, lib)
			return
		}
		_, err := os.Stat(p)
		idx[p] = len(folders)
		folders = append(folders, folder{Path: p, Exists: err == nil, Libs: []string{lib}})
	}
	for _, l := range m.Libraries {
		if l.Owner != "" && m.UserLibRoot != "" && underDir(l.Path, m.UserLibRoot) {
			continue // follows the personal-library root
		}
		add(l.Path, l.Name)
	}
	personal := false
	for _, l := range m.Libraries {
		personal = personal || l.Owner != ""
	}
	if m.UserLibRoot != "" && personal {
		add(m.UserLibRoot, "👤 personal libraries")
	}
	writeJSON(w, 200, map[string]any{"manifest": m, "folders": folders, "restart": restartSupported()})
}

func (s *Server) handleSnapshotDownload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, err := s.snaps.path(name)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	f, err := os.Open(p)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, st.ModTime(), f)
}

func (s *Server) handleSnapshotDelete(w http.ResponseWriter, r *http.Request) {
	p, err := s.snaps.path(r.PathValue("name"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	if err := os.Remove(p); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.snapshotsView())
}

// POST /api/admin/snapshots/{name}/restore {"paths":[{from,to}], "tls": bool, "force": bool}
func (s *Server) handleSnapshotRestore(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	p, err := s.snaps.path(name)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	var b struct {
		Paths []PathMap `json:"paths"`
		TLS   bool      `json:"tls"`
		Force bool      `json:"force"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	for i := range b.Paths {
		b.Paths[i].To = strings.TrimSpace(b.Paths[i].To)
		if b.Paths[i].To != "" && !filepath.IsAbs(b.Paths[i].To) {
			httpErr(w, 400, "new folders must be full paths: "+b.Paths[i].To)
			return
		}
	}
	if !b.Force { // every library folder should be there (the media copied over)
		m, err := readManifest(p)
		if err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		var missing []string
		for _, l := range m.Libraries {
			np := mapPath(l.Path, b.Paths)
			if _, err := os.Stat(np); err != nil {
				missing = append(missing, l.Name+": "+np)
			}
		}
		if len(missing) > 0 {
			writeJSON(w, 409, map[string]any{"error": "some library folders aren't on this server", "missing": missing})
			return
		}
	}
	if !s.snaps.mu.TryLock() {
		httpErr(w, 409, "a snapshot is being made — try again in a moment")
		return
	}
	defer s.snaps.mu.Unlock()
	if _, err := s.snaps.createLocked("pre-restore", false); err != nil {
		httpErr(w, 500, "couldn't save the current state first: "+err.Error())
		return
	}
	s.snaps.busy = "Restoring"
	m, err := s.snaps.Stage(p, b.Paths, b.TLS)
	s.snaps.busy = ""
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	log.Printf("snapshot: %s is restoring %s (from %s, Delos %s)", userOf(r), name, m.Host, m.Version)
	restart := restartSupported()
	writeJSON(w, 202, map[string]any{"ok": true, "restart": restart})
	if !restart {
		return // applied at the next start
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		s.flushAll()
		exe, err := os.Executable()
		if err == nil {
			err = restartSelf(exe)
		}
		log.Printf("restore: restart failed (%v) — restart the server to finish", err)
	}()
}
