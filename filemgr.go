package main

// /admin → Files: what the libraries hold and how much room they take, and moving things
// between them — a torrent that went into the wrong library, a film into its own folder, a
// series into the TV library… Admins only.
//
// Moving keeps what's tied to the files: watch positions and "watched", plays, playlists, skip-
// intro times, corrections and hand-written lyrics follow them; a torrent still seeding the moved
// files keeps seeding from the new place (rtorrent is told), or — when only part of a torrent
// moves — stops (its files stay). Within one disk a move is instant; between disks the files are
// copied, then removed, as a job with progress.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func (s *Server) fileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/files/overview", s.adminOnly(s.handleFilesOverview))
	mux.HandleFunc("GET /api/admin/files/list", s.adminOnly(s.handleFilesList))
	mux.HandleFunc("POST /api/admin/files/move", s.adminOnly(s.handleFilesMove))
	mux.HandleFunc("GET /api/admin/files/job", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"job": s.fileJob.get()})
	}))
	mux.HandleFunc("POST /api/admin/files/rename", s.adminOnly(s.handleFilesRename))
	mux.HandleFunc("POST /api/admin/files/mkdir", s.adminOnly(s.handleFilesMkdir))
	mux.HandleFunc("POST /api/admin/files/delete", s.adminOnly(s.handleFilesDelete))
	mux.HandleFunc("POST /api/admin/files/addtrack", s.adminOnly(s.handleFilesAddTrack))
}

// libDir: "<lib>" or "<lib>/<rel>" → the library and an absolute path inside it (files or
// folders; "" rel = its root).
func (s *Server) libDir(p string) (Library, string, string, error) {
	libID, rel := splitPath(strings.Trim(p, "/"))
	lib, ok := s.libs.Get(libID)
	if !ok {
		return Library{}, "", "", errors.New("no such library")
	}
	rel = strings.Trim(path.Clean("/"+rel), "/")
	abs := filepath.Join(lib.Path, filepath.FromSlash(rel))
	r2, err := filepath.Rel(lib.Path, abs)
	if err != nil || r2 == ".." || strings.HasPrefix(r2, ".."+string(filepath.Separator)) {
		return Library{}, "", "", errors.New("invalid path")
	}
	return lib, abs, rel, nil
}

func joinKey(lib, rel string) string {
	if rel == "" {
		return lib
	}
	return lib + "/" + rel
}

// ---------------------------------------------------------------- overview (storage)

type fileRow struct {
	Path    string `json:"path"`
	Lib     string `json:"lib"`
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Size    int64  `json:"size"`
	Last    int64  `json:"last,omitempty"` // last watched / played by anyone (unix), 0 = never
	Seeding bool   `json:"seeding,omitempty"`
}

// lastUse: path → when anyone last watched or played it.
func (s *Server) lastUse() map[string]int64 {
	out := map[string]int64{}
	note := func(p string, t int64) {
		if t > out[p] {
			out[p] = t
		}
	}
	s.progress.mu.Lock()
	for _, m := range s.progress.users {
		for p, v := range m {
			note(p, v.Updated)
		}
	}
	s.progress.mu.Unlock()
	s.stats.mu.Lock()
	for _, m := range s.stats.Plays {
		for p, v := range m {
			note(p, v.Last)
		}
	}
	for _, m := range s.stats.Done {
		for p, t := range m {
			note(p, t)
		}
	}
	s.stats.mu.Unlock()
	return out
}

// seedingPaths: the folders / files rtorrent is serving (best effort; none without rtorrent).
func (s *Server) seedingPaths() []string {
	rt, err := s.dl.rt()
	if err != nil {
		return nil
	}
	items, err := rt.List()
	if err != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		if it.BasePath != "" {
			out = append(out, filepath.Clean(it.BasePath))
		}
	}
	return out
}

func underAny(abs string, roots []string) bool {
	for _, r := range roots {
		if abs == r || strings.HasPrefix(abs, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (s *Server) handleFilesOverview(w http.ResponseWriter, r *http.Request) {
	last := s.lastUse()
	seed := s.seedingPaths()
	staleDays, _ := strconv.Atoi(r.URL.Query().Get("stale"))
	if staleDays <= 0 {
		staleDays = 180
	}
	staleBefore := time.Now().AddDate(0, 0, -staleDays).Unix()
	type libRow struct {
		ID, Name, Type, Path string
		Owner                string `json:"owner,omitempty"`
		Size                 int64  `json:"size"`
		Files                int    `json:"files"`
		DiskTotal            uint64 `json:"diskTotal,omitempty"`
		DiskFree             uint64 `json:"diskFree,omitempty"`
	}
	var libs []libRow
	var all []fileRow
	disks := map[string][2]uint64{}
	for _, l := range s.libs.List() {
		row := libRow{ID: l.ID, Name: l.Name, Type: l.Type, Path: l.Path, Owner: l.Owner}
		if t, f, ok := diskUsage(l.Path); ok {
			row.DiskTotal, row.DiskFree = t, f
			disks[fmt.Sprint(t)] = [2]uint64{t, f} // one entry per disk (same size ≈ same disk)
		}
		for _, it := range s.index.Items(l.ID) {
			row.Size += it.Size
			row.Files++
			title := it.Title
			if it.Show != "" && it.EpisodeTitle != "" {
				title = it.Title + " · " + it.EpisodeTitle
			}
			all = append(all, fileRow{Path: it.Path, Lib: l.ID, Name: it.Name, Title: title, Size: it.Size, Last: last[it.Path],
				Seeding: seed != nil && underAny(filepath.Join(l.Path, filepath.FromSlash(strings.TrimPrefix(it.Path, l.ID+"/"))), seed)})
		}
		libs = append(libs, row)
	}
	sort.Slice(libs, func(i, j int) bool { return libs[i].Size > libs[j].Size })
	sort.Slice(all, func(i, j int) bool { return all[i].Size > all[j].Size })
	const per = 50
	page := func(list []fileRow, n int) []fileRow {
		from := n * per
		if from < 0 || from >= len(list) {
			return []fileRow{}
		}
		return list[from:min(len(list), from+per)]
	}
	bigPage, _ := strconv.Atoi(r.URL.Query().Get("bigPage"))
	stalePage, _ := strconv.Atoi(r.URL.Query().Get("stalePage"))
	var staleAll []fileRow
	var staleSize int64
	for _, f := range all {
		if f.Last < staleBefore && !strings.HasPrefix(f.Path, "_") {
			staleAll = append(staleAll, f)
			staleSize += f.Size
		}
	}
	var dl []map[string]uint64
	for _, d := range disks {
		dl = append(dl, map[string]uint64{"total": d[0], "free": d[1]})
	}
	writeJSON(w, 200, map[string]any{"libs": libs, "disks": dl, "rtorrent": seed != nil, "per": per,
		"largest": page(all, bigPage), "largestTotal": len(all), "bigPage": bigPage,
		"stale": page(staleAll, stalePage), "staleTotal": len(staleAll), "stalePage": stalePage, "staleSize": staleSize, "staleDays": staleDays})
}

// ---------------------------------------------------------------- browsing

func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lib, abs, rel, err := s.libDir(q.Get("lib") + "/" + q.Get("dir"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		httpErr(w, 404, "no such folder")
		return
	}
	// folder sizes from the library's index (its media), not by reading the disk
	sizes, counts := map[string]int64{}, map[string]int{}
	prefix := joinKey(lib.ID, rel) + "/"
	last := s.lastUse()
	lastIn := map[string]int64{}
	for _, it := range s.index.Items(lib.ID) {
		rest, ok := strings.CutPrefix(it.Path, prefix)
		if !ok {
			continue
		}
		first, _, _ := strings.Cut(rest, "/")
		sizes[first] += it.Size
		counts[first]++
		if last[it.Path] > lastIn[first] {
			lastIn[first] = last[it.Path]
		}
	}
	seed := s.seedingPaths()
	type ent struct {
		Name    string `json:"name"`
		Dir     bool   `json:"dir"`
		Size    int64  `json:"size"`
		Media   int    `json:"media"` // media files (in a folder: inside it)
		Mod     int64  `json:"mod"`
		Last    int64  `json:"last,omitempty"`
		Seeding bool   `json:"seeding,omitempty"`
	}
	out := []ent{}
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		x := ent{Name: e.Name(), Dir: e.IsDir(), Mod: fi.ModTime().Unix(), Media: counts[e.Name()], Last: lastIn[e.Name()],
			Seeding: seed != nil && underAny(filepath.Join(abs, e.Name()), seed)}
		if e.IsDir() {
			x.Size = sizes[e.Name()]
		} else {
			x.Size = fi.Size()
		}
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	var free, total uint64
	if t, f, ok := diskUsage(abs); ok {
		total, free = t, f
	}
	writeJSON(w, 200, map[string]any{"lib": lib.ID, "dir": rel, "entries": out, "diskFree": free, "diskTotal": total})
}

// ---------------------------------------------------------------- moving

type fileJob struct {
	ID       int64    `json:"id"`
	Phase    string   `json:"phase"`          // moving | copying | adding | done | failed
	What     string   `json:"what,omitempty"` // "" = moving, "add" = a track put into a video (addtrack.go)
	Total    int64    `json:"total"`
	Done     int64    `json:"done"`
	Current  string   `json:"current,omitempty"`
	Log      []string `json:"log"`
	Moved    int      `json:"moved"`
	Failed   int      `json:"failed"`
	Started  int64    `json:"started"`
	Finished int64    `json:"finished,omitempty"`
}

type fileJobs struct {
	mu  sync.Mutex
	cur *fileJob
}

func (f *fileJobs) get() *fileJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cur == nil {
		return nil
	}
	c := *f.cur
	c.Log = append([]string{}, f.cur.Log...)
	return &c
}

func (f *fileJobs) update(fn func(j *fileJob)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cur != nil {
		fn(f.cur)
	}
}

func (f *fileJobs) logf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	log.Print("files: " + msg)
	f.update(func(j *fileJob) {
		j.Log = append(j.Log, msg)
		if len(j.Log) > 300 {
			j.Log = j.Log[len(j.Log)-300:]
		}
	})
}

// POST /api/admin/files/move {"paths": ["lib/rel", …], "to": "lib/rel-folder"}
func (s *Server) handleFilesMove(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Paths []string `json:"paths"`
		To    string   `json:"to"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if len(b.Paths) == 0 || len(b.Paths) > 500 {
		httpErr(w, 400, "nothing to move")
		return
	}
	toLib, toAbs, toRel, err := s.libDir(b.To)
	if err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	if st, err := os.Stat(toAbs); err != nil || !st.IsDir() {
		httpErr(w, 400, "the folder to move into isn't there")
		return
	}
	type src struct {
		lib      Library
		abs, rel string
	}
	var srcs []src
	for _, p := range b.Paths {
		l, abs, rel, err := s.libDir(p)
		if err != nil || rel == "" {
			httpErr(w, 400, "can't move "+p)
			return
		}
		if _, err := os.Lstat(abs); err != nil {
			httpErr(w, 404, "not found: "+p)
			return
		}
		if toAbs == abs || strings.HasPrefix(toAbs, abs+string(filepath.Separator)) {
			httpErr(w, 400, "a folder can't go into itself: "+p)
			return
		}
		if filepath.Dir(abs) == toAbs {
			continue // already there
		}
		srcs = append(srcs, src{l, abs, rel})
	}
	if len(srcs) == 0 {
		httpErr(w, 400, "they're already in that folder")
		return
	}
	s.fileJob.mu.Lock()
	if s.fileJob.cur != nil && s.fileJob.cur.Finished == 0 {
		s.fileJob.mu.Unlock()
		httpErr(w, 409, "another move is still going — wait until it's done")
		return
	}
	job := &fileJob{ID: time.Now().UnixMilli(), Phase: "moving", Started: time.Now().Unix(), Log: []string{}}
	s.fileJob.cur = job
	s.fileJob.mu.Unlock()
	who := userOf(r)
	go func() {
		libs := map[string]bool{toLib.ID: true}
		for _, x := range srcs {
			libs[x.lib.ID] = true
			newAbs, err := s.moveOne(x.lib, x.abs, x.rel, toLib, toAbs, toRel)
			if err != nil {
				s.fileJob.logf("✗ %s: %v", x.rel, err)
				s.fileJob.update(func(j *fileJob) { j.Failed++ })
				continue
			}
			s.fileJob.logf("✓ %s/%s → %s", x.lib.ID, x.rel, joinKey(toLib.ID, filepath.ToSlash(mustRel(toLib.Path, newAbs))))
			s.fileJob.update(func(j *fileJob) { j.Moved++ })
		}
		for id := range libs {
			s.index.Queue(id, false)
			if l, ok := s.libs.Get(id); ok && l.Owner != "" {
				s.usageOf(l.Owner, true)
			}
		}
		s.fileJob.update(func(j *fileJob) {
			j.Phase, j.Finished, j.Current = "done", time.Now().Unix(), ""
			if j.Moved == 0 {
				j.Phase = "failed"
			}
		})
		log.Printf("files: %s moved %d item(s) into %s", who, len(srcs), joinKey(toLib.ID, toRel))
	}()
	writeJSON(w, 200, map[string]any{"job": s.fileJob.get()})
}

func mustRel(base, p string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.Base(p)
	}
	return r
}

// freeName: name in dir, or "name (2)", "name (3)"… when taken.
func freeName(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if st, err := os.Lstat(p); err == nil && st.IsDir() {
		stem, ext = name, ""
	}
	for i := 2; ; i++ {
		p = filepath.Join(dir, stem+" ("+strconv.Itoa(i)+")"+ext)
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

// moveOne moves a file or folder and everything tied to it. Returns where it went.
func (s *Server) moveOne(fromLib Library, abs, rel string, toLib Library, toAbs, toRel string) (string, error) {
	st, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	dest := freeName(toAbs, filepath.Base(abs))
	s.fileJob.update(func(j *fileJob) { j.Current = rel })

	// torrents serving these files: the ones wholly inside move along (rtorrent follows);
	// one that only partly moves stops seeding (its files are kept)
	var follow []movedTorrent
	if rt, err := s.dl.rt(); err == nil {
		if items, err := rt.List(); err == nil {
			for _, it := range items {
				b := filepath.Clean(it.BasePath)
				switch {
				case it.BasePath == "":
				case b == abs || strings.HasPrefix(b, abs+string(filepath.Separator)):
					follow = append(follow, movedTorrent{it.Hash, b, it.Multi, it.Started})
					rt.Do(it.Hash, "stop")
				case strings.HasPrefix(abs, b+string(filepath.Separator)):
					rt.Do(it.Hash, "stop")
					rt.Erase(it.Hash)
					s.fileJob.logf("  %s: only part of the torrent “%s” moved — it stopped seeding (its files stay)", rel, it.Name)
				}
			}
		}
	}

	var side []string
	if !st.IsDir() {
		side = sidecarsBeside(abs)
	}
	if err := os.Rename(abs, dest); err != nil {
		if !isCrossDevice(err) {
			s.restartTorrents(follow)
			return "", err
		}
		// another disk: copy, then remove
		var total int64
		filepath.WalkDir(abs, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if fi, err := d.Info(); err == nil {
					total += fi.Size()
				}
			}
			return nil
		})
		s.fileJob.update(func(j *fileJob) { j.Phase = "copying"; j.Total += total })
		if err := s.copyTree(abs, dest); err != nil {
			os.RemoveAll(dest)
			s.restartTorrents(follow)
			return "", fmt.Errorf("copying: %w", err)
		}
		if err := os.RemoveAll(abs); err != nil {
			s.fileJob.logf("  %s: copied, but the old copy couldn't be removed: %v", rel, err)
		}
		s.fileJob.update(func(j *fileJob) { j.Phase = "moving" })
	}

	// rtorrent: the torrents that moved, from their new place
	if rt, err := s.dl.rt(); err == nil {
		for _, t := range follow {
			nb := dest + strings.TrimPrefix(t.base, abs)
			var serr error
			if t.multi {
				_, serr = rt.Call("d.directory_base.set", t.hash, nb)
			} else if filepath.Base(nb) == filepath.Base(t.base) {
				_, serr = rt.Call("d.directory.set", t.hash, filepath.Dir(nb))
			} else {
				serr = errors.New("renamed")
			}
			if serr != nil {
				rt.Erase(t.hash)
				s.fileJob.logf("  a torrent couldn't follow the files (%v) — it stopped seeding", serr)
				continue
			}
			if t.on {
				rt.Do(t.hash, "start")
			}
		}
	}

	if !st.IsDir() {
		moveSidecars(side, abs, dest)
	}
	// what's tied to the paths follows them
	oldKey := joinKey(fromLib.ID, rel)
	newKey := joinKey(toLib.ID, filepath.ToSlash(mustRel(toLib.Path, dest)))
	s.movePathKeys(oldKey, newKey, st.IsDir())
	return dest, nil
}

type movedTorrent struct {
	hash, base string
	multi, on  bool
}

// restartTorrents: the move didn't happen — they go on seeding where they were.
func (s *Server) restartTorrents(ts []movedTorrent) {
	rt, err := s.dl.rt()
	if err != nil {
		return
	}
	for _, t := range ts {
		if t.on {
			rt.Do(t.hash, "start")
		}
	}
}

func isCrossDevice(err error) bool {
	var le *os.LinkError
	if errors.As(err, &le) && errors.Is(le.Err, syscall.EXDEV) {
		return true
	}
	return strings.Contains(err.Error(), "cross-device") || strings.Contains(err.Error(), "not same device")
}

func (s *Server) copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dst, mustRel(src, p))
		if src == p {
			target = dst
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			l, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(l, target)
		}
		s.fileJob.update(func(j *fileJob) { j.Current = d.Name() })
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		fi, _ := in.Stat()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fi.Mode().Perm())
		if err != nil {
			return err
		}
		buf := make([]byte, 1<<20)
		for {
			n, rerr := in.Read(buf)
			if n > 0 {
				if _, werr := out.Write(buf[:n]); werr != nil {
					out.Close()
					return werr
				}
				s.fileJob.update(func(j *fileJob) { j.Done += int64(n) })
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				out.Close()
				return rerr
			}
		}
		if err := out.Close(); err != nil {
			return err
		}
		os.Chtimes(target, fi.ModTime(), fi.ModTime())
		return nil
	})
}

// movePathKeys: watch state, plays, playlists, skip-intro times, corrections and hand-written
// lyrics of oldKey (a file, or everything under a folder) now belong to newKey.
func (s *Server) movePathKeys(oldKey, newKey string, dir bool) {
	mv := func(k string) (string, bool) {
		if k == oldKey {
			return newKey, true
		}
		if dir {
			if rest, ok := strings.CutPrefix(k, oldKey+"/"); ok {
				return newKey + "/" + rest, true
			}
		}
		return "", false
	}
	// progress (positions, watched)
	s.progress.mu.Lock()
	for _, m := range s.progress.users {
		for k, v := range m {
			if n, ok := mv(k); ok {
				delete(m, k)
				m[n] = v
				s.progress.dirty = true
			}
		}
	}
	s.progress.mu.Unlock()
	// stats (finished, plays)
	s.stats.mu.Lock()
	changed := false
	for _, m := range s.stats.Done {
		for k, v := range m {
			if n, ok := mv(k); ok {
				delete(m, k)
				m[n] = v
				changed = true
			}
		}
	}
	for _, m := range s.stats.Plays {
		for k, v := range m {
			if n, ok := mv(k); ok {
				delete(m, k)
				m[n] = v
				changed = true
			}
		}
	}
	if changed {
		s.stats.dirty = true
	}
	s.stats.mu.Unlock()
	if changed {
		s.stats.save()
	}
	// playlists
	s.playlists.mu.Lock()
	pc := false
	for _, list := range s.playlists.by {
		for _, pl := range list {
			for i, t := range pl.Tracks {
				if n, ok := mv(t); ok {
					pl.Tracks[i] = n
					pc = true
				}
			}
		}
	}
	if pc {
		s.playlists.saveLocked()
	}
	s.playlists.mu.Unlock()
	// skip intro
	s.intros.mu.Lock()
	ic := false
	for k, v := range s.intros.m {
		if n, ok := mv(k); ok {
			delete(s.intros.m, k)
			s.intros.m[n] = v
			ic = true
		}
	}
	if ic {
		s.intros.saveLocked()
	}
	s.intros.mu.Unlock()
	// hand-written lyrics (their files are named after the path)
	for _, it := range s.index.Items(strings.SplitN(oldKey, "/", 2)[0]) {
		if n, ok := mv(it.Path); ok {
			if f := s.manualLyricsFile(it.Path); fileExists(f) {
				os.Rename(f, s.manualLyricsFile(n))
			}
		}
	}
	// translated subtitles
	s.subtr.store.move(mv)
	// corrections made to the files (title, episode… — not a series' own, which go by its key)
	s.index.moveEdits(mv, strings.SplitN(oldKey, "/", 2)[0], strings.SplitN(newKey, "/", 2)[0])
}

// moveEdits: per-file corrections (keyed by path) go with the files, to the other library.
func (ix *Indexer) moveEdits(mv func(string) (string, bool), fromLib, toLib string) {
	ix.mu.Lock()
	from, to := ix.libs[fromLib], ix.libs[toLib]
	if from == nil || to == nil {
		ix.mu.Unlock()
		return
	}
	if to.Edits == nil {
		to.Edits = map[string]map[string]string{}
	}
	for k, v := range from.Edits {
		if n, ok := mv(k); ok {
			delete(from.Edits, k)
			to.Edits[n] = v
		}
	}
	ix.mu.Unlock()
	ix.save(from)
	if to != from {
		ix.save(to)
	}
}

// ---------------------------------------------------------------- rename, new folder, delete

func validFileName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\\\x00") && len(n) < 250
}

func (s *Server) handleFilesRename(w http.ResponseWriter, r *http.Request) {
	var b struct{ Path, Name string }
	if !decodeJSON(w, r, &b) {
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	l, abs, rel, err := s.libDir(b.Path)
	if err != nil || rel == "" || !validFileName(b.Name) {
		httpErr(w, 400, "give a name without / or \\")
		return
	}
	st, err := os.Lstat(abs)
	if err != nil {
		httpErr(w, 404, "not found")
		return
	}
	dest := filepath.Join(filepath.Dir(abs), b.Name)
	if _, err := os.Lstat(dest); err == nil && !strings.EqualFold(dest, abs) {
		httpErr(w, 409, "something there already has that name")
		return
	}
	if underAny(abs, s.seedingPaths()) {
		httpErr(w, 409, "it's seeding — renaming would break the torrent; move it instead, or stop the torrent first")
		return
	}
	var side []string
	if !st.IsDir() {
		side = sidecarsBeside(abs)
	}
	if err := os.Rename(abs, dest); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	moveSidecars(side, abs, dest)
	s.movePathKeys(joinKey(l.ID, rel), joinKey(l.ID, filepath.ToSlash(mustRel(l.Path, dest))), st.IsDir())
	s.index.Queue(l.ID, false)
	log.Printf("files: %s renamed %s/%s to %q", userOf(r), l.ID, rel, b.Name)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleFilesMkdir(w http.ResponseWriter, r *http.Request) {
	var b struct{ Dir, Name string }
	if !decodeJSON(w, r, &b) {
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	_, abs, _, err := s.libDir(b.Dir)
	if err != nil || !validFileName(b.Name) {
		httpErr(w, 400, "give a name without / or \\")
		return
	}
	if err := os.Mkdir(filepath.Join(abs, b.Name), 0o755); err != nil {
		httpErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/admin/files/delete {"paths": [...]} — files or whole folders; torrents serving
// them are removed from rtorrent first.
func (s *Server) handleFilesDelete(w http.ResponseWriter, r *http.Request) {
	var b struct{ Paths []string }
	if !decodeJSON(w, r, &b) {
		return
	}
	libs := map[string]bool{}
	n := 0
	for _, p := range b.Paths {
		l, abs, rel, err := s.libDir(p)
		if err != nil || rel == "" {
			continue
		}
		s.eraseTorrentsUnder(abs)
		// a video's subtitle files next to it go with it
		var side []string
		if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
			side = sidecarsBeside(abs)
		}
		if err := os.RemoveAll(abs); err != nil {
			httpErr(w, 500, err.Error())
			return
		}
		for _, f := range side {
			os.Remove(f)
		}
		s.subtr.store.forget(joinKey(l.ID, rel))
		libs[l.ID] = true
		n++
		log.Printf("files: %s deleted %s/%s", userOf(r), l.ID, rel)
	}
	for id := range libs {
		s.index.Queue(id, false)
	}
	writeJSON(w, 200, map[string]any{"deleted": n})
}
