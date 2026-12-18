package main

// Uploading in the browser — the web app's ⬆ Upload and Admin → Files: for admins, and users an
// admin gave FTP access "upload" (the same rules as over FTP: into the libraries they can see,
// not someone else's own library; they may overwrite only what they uploaded themselves).
//
// A file goes in parts of up to 16 MB, one after the other, into a hidden ".delos-upload-…part"
// beside where it ends up; a dropped line (or a restart) carries on from what arrived — the same
// file to the same place picks the same part back up. Finished, it takes its name and the library
// is scanned a little later. Settings: on/off, the largest file.

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const uploadChunk = 16 << 20

type upload struct {
	user, lib string
	final     string // where it ends up
	part      string // where it arrives
	size      int64
	overwrite bool
}

type uploads struct {
	mu sync.Mutex
	m  map[string]*upload
}

func (s *Server) uploadRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/upload/list", s.auth(s.uploader(s.handleUploadList)))
	mux.HandleFunc("POST /api/upload/mkdir", s.auth(s.uploader(s.handleUploadMkdir)))
	mux.HandleFunc("POST /api/upload/start", s.auth(s.uploader(s.handleUploadStart)))
	mux.HandleFunc("PUT /api/upload/chunk", s.auth(s.uploader(s.handleUploadChunk)))
	mux.HandleFunc("POST /api/upload/finish", s.auth(s.uploader(s.handleUploadFinish)))
	mux.HandleFunc("POST /api/upload/cancel", s.auth(s.uploader(s.handleUploadCancel)))
}

// mayUpload: who may (admins; users with FTP "upload"), and whether it's on.
func (s *Server) mayUpload(r *http.Request) error {
	if s.settings.Get().UploadOff {
		return errors.New("uploading in the browser is turned off")
	}
	q := r.URL.Query()
	if isGuest(r) || q.Get("tvt") != "" || q.Get("pt") != "" {
		return errors.New("not allowed")
	}
	if l := s.ftpLevel(userOf(r)); l != "full" && l != "upload" {
		return errors.New("you can't upload — an admin can give you FTP access “upload”")
	}
	return nil
}

func (s *Server) uploader(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.mayUpload(r); err != nil {
			httpErr(w, 403, err.Error())
			return
		}
		h(w, r)
	}
}

// upDir: a folder the user may put files in ("lib/rel"), as FTP decides it.
func (s *Server) upDir(r *http.Request, p string) (Library, string, string, error) {
	user, admin := userOf(r), isAdmin(r)
	lib, abs, rel, err := s.libDir(p)
	if err != nil {
		return lib, "", "", err
	}
	if !s.userCanAccess(user, admin, lib.ID) {
		return lib, "", "", errors.New("no such library")
	}
	if !admin && lib.Owner != "" && lib.Owner != user {
		return lib, "", "", errors.New("that is someone else's library")
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return lib, "", "", errors.New("no such folder")
	}
	if !insideLib(&lib, filepath.Join(abs, "x")) {
		return lib, "", "", errors.New("invalid path")
	}
	return lib, abs, rel, nil
}

// mayReplace: an existing file — admins any, others what they uploaded (FTP or here).
func (s *Server) mayReplace(r *http.Request, abs string) bool {
	return isAdmin(r) || s.ftp.ownerOf(abs) == userOf(r)
}

// GET /api/upload/list?path=lib/rel → the libraries (no path), or a folder's folders and files.
func (s *Server) handleUploadList(w http.ResponseWriter, r *http.Request) {
	user, admin := userOf(r), isAdmin(r)
	p := strings.Trim(r.URL.Query().Get("path"), "/")
	maxMB := s.settings.Get().UploadMaxMB
	if p == "" {
		type libRow struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Type string `json:"type"`
		}
		out := []libRow{}
		for _, l := range s.libs.List() {
			if s.userCanAccess(user, admin, l.ID) && (admin || l.Owner == "" || l.Owner == user) {
				out = append(out, libRow{l.ID, l.Name, string(l.Type)})
			}
		}
		writeJSON(w, 200, map[string]any{"libs": out, "maxMB": maxMB, "chunk": uploadChunk})
		return
	}
	_, abs, _, err := s.upDir(r, p)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	ents, err := os.ReadDir(abs)
	if err != nil {
		httpErr(w, 404, "no such folder")
		return
	}
	type row struct {
		Name string `json:"name"`
		Dir  bool   `json:"dir"`
		Size int64  `json:"size,omitempty"`
		Mine bool   `json:"mine,omitempty"`
	}
	out := []row{}
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		x := row{Name: e.Name(), Dir: e.IsDir(), Mine: s.mayReplace(r, filepath.Join(abs, e.Name()))}
		if !x.Dir {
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
	var free uint64
	if _, f, ok := diskUsage(abs); ok {
		free = f
	}
	writeJSON(w, 200, map[string]any{"path": p, "entries": out, "free": free, "maxMB": maxMB, "chunk": uploadChunk})
}

// POST /api/upload/mkdir {dir, name}
func (s *Server) handleUploadMkdir(w http.ResponseWriter, r *http.Request) {
	var b struct{ Dir, Name string }
	if !decodeJSON(w, r, &b) {
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	_, abs, _, err := s.upDir(r, b.Dir)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	if !validFileName(b.Name) || strings.HasPrefix(b.Name, ".") {
		httpErr(w, 400, "give a name without / or \\ (not starting with a dot)")
		return
	}
	p := filepath.Join(abs, b.Name)
	if err := os.Mkdir(p, 0o755); err != nil {
		httpErr(w, 400, "can't make that folder: "+err.Error())
		return
	}
	s.ftp.setOwner(p, userOf(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

// POST /api/upload/start {dir, name, size, overwrite} → {id, have}: have = bytes already there
// from an earlier go at the same file.
func (s *Server) handleUploadStart(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Dir, Name string
		Size      int64
		Overwrite bool
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	b.Name = strings.TrimSpace(b.Name)
	lib, abs, _, err := s.upDir(r, b.Dir)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	if !validFileName(b.Name) || strings.HasPrefix(b.Name, ".") {
		httpErr(w, 400, "that file name can't be used (no / or \\, not starting with a dot)")
		return
	}
	if b.Size < 0 {
		httpErr(w, 400, "size?")
		return
	}
	if mb := s.settings.Get().UploadMaxMB; mb > 0 && b.Size > int64(mb)<<20 {
		httpErr(w, 413, fmt.Sprintf("too big — files up to %s here (Settings → FTP)", fmtBytes(int64(mb)<<20)))
		return
	}
	user := userOf(r)
	final := filepath.Join(abs, b.Name)
	if st, err := os.Stat(final); err == nil {
		if st.IsDir() {
			httpErr(w, 409, "there's a folder with that name")
			return
		}
		if !b.Overwrite {
			httpErr(w, 409, "“"+b.Name+"” is there already")
			return
		}
		if !s.mayReplace(r, final) {
			httpErr(w, 403, "“"+b.Name+"” is there already — you can only replace your own uploads")
			return
		}
		if underAny(final, s.seedingPaths()) {
			httpErr(w, 409, "“"+b.Name+"” is seeding — replacing it would break the torrent")
			return
		}
	}
	if !isAdmin(r) {
		if err := s.checkQuota(user, lib, b.Size); err != nil {
			httpErr(w, 403, err.Error())
			return
		}
	}
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%s|%d", user, final, b.Size)))
	id := hex.EncodeToString(sum[:10])
	part := filepath.Join(abs, ".delos-upload-"+id+".part")
	var have int64
	if st, err := os.Stat(part); err == nil && st.Size() <= b.Size {
		have = st.Size()
	} else {
		os.Remove(part)
	}
	if _, free, ok := diskUsage(abs); ok && uint64(b.Size-have) > free {
		httpErr(w, 507, fmt.Sprintf("not enough room on that disk: %s free", fmtBytes(int64(free))))
		return
	}
	sweepParts(abs)
	s.uploads.mu.Lock()
	if s.uploads.m == nil {
		s.uploads.m = map[string]*upload{}
	}
	s.uploads.m[id] = &upload{user: user, lib: lib.ID, final: final, part: part, size: b.Size, overwrite: b.Overwrite}
	s.uploads.mu.Unlock()
	writeJSON(w, 200, map[string]any{"id": id, "have": have, "chunk": uploadChunk})
}

// sweepParts: parts left in a folder for over three days go.
func sweepParts(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if n := e.Name(); strings.HasPrefix(n, ".delos-upload-") && strings.HasSuffix(n, ".part") {
			if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 72*time.Hour {
				os.Remove(filepath.Join(dir, n))
			}
		}
	}
}

func (s *Server) upOf(r *http.Request, id string) (*upload, error) {
	s.uploads.mu.Lock()
	defer s.uploads.mu.Unlock()
	u := s.uploads.m[id]
	if u == nil || u.user != userOf(r) {
		return nil, errors.New("no such upload — start it again")
	}
	return u, nil
}

// PUT /api/upload/chunk?id=&off= (the bytes) → {have}: parts in order; a part that isn't next
// gets 409 with where to carry on.
func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	u, err := s.upOf(r, r.URL.Query().Get("id"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	off, err := strconv.ParseInt(r.URL.Query().Get("off"), 10, 64)
	if err != nil || off < 0 {
		httpErr(w, 400, "off?")
		return
	}
	fh, err := os.OpenFile(u.part, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		httpErr(w, 500, "can't write there: "+err.Error())
		return
	}
	defer fh.Close()
	st, _ := fh.Stat()
	if have := st.Size(); off != have {
		writeJSON(w, 409, map[string]any{"error": "carry on from where it got to", "have": have})
		return
	}
	if _, err := fh.Seek(off, io.SeekStart); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	max := min(int64(uploadChunk), u.size-off)
	n, err := io.Copy(fh, io.LimitReader(http.MaxBytesReader(w, r.Body, max+1), max))
	if err != nil {
		fh.Truncate(off) // a part that didn't arrive whole: sent again
		httpErr(w, 400, "the part didn't arrive whole: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"have": off + n})
}

// POST /api/upload/finish {id} → {path}: all there — it takes its name.
func (s *Server) handleUploadFinish(w http.ResponseWriter, r *http.Request) {
	var b struct{ ID string }
	if !decodeJSON(w, r, &b) {
		return
	}
	u, err := s.upOf(r, b.ID)
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	st, err := os.Stat(u.part)
	if err != nil && u.size == 0 {
		os.WriteFile(u.part, nil, 0o644) // an empty file: nothing was sent
		st, err = os.Stat(u.part)
	}
	if err != nil || st.Size() != u.size {
		httpErr(w, 409, "not all of it arrived yet")
		return
	}
	if fi, err := os.Stat(u.final); err == nil {
		if !u.overwrite || fi.IsDir() || !s.mayReplace(r, u.final) {
			httpErr(w, 409, "“"+filepath.Base(u.final)+"” is there already")
			return
		}
	}
	if err := os.Rename(u.part, u.final); err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	s.uploads.mu.Lock()
	delete(s.uploads.m, b.ID)
	s.uploads.mu.Unlock()
	s.ftp.setOwner(u.final, u.user)
	s.ftp.rescan(u.lib)
	lib, _ := s.libs.Get(u.lib)
	key := joinKey(u.lib, filepath.ToSlash(mustRel(lib.Path, u.final)))
	log.Printf("upload: %s uploaded %s (%s)", u.user, key, fmtBytes(u.size))
	writeJSON(w, 200, map[string]any{"path": key})
}

// POST /api/upload/cancel {id}: what arrived is thrown away.
func (s *Server) handleUploadCancel(w http.ResponseWriter, r *http.Request) {
	var b struct{ ID string }
	if !decodeJSON(w, r, &b) {
		return
	}
	u, err := s.upOf(r, b.ID)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	os.Remove(u.part)
	s.uploads.mu.Lock()
	delete(s.uploads.m, b.ID)
	s.uploads.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}
