package main

// A copy of every TMDB picture on the server (posters, backdrops, cast photos, episode
// stills), so the library still looks right when image.tmdb.org is down or the server has
// no internet. The library data keeps TMDB's URLs; clients ask /api/img/<size>/<file>
// instead, which serves the copy (fetching it the first time). After each scan the
// pictures not copied yet are fetched in the background, one at a time.

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const tmdbImgDir = "tmdb-images" // in the data dir (snapshots: with "artwork", like covers)

var tmdbImgFrom = tmdbImg // where copies come from (tests point it elsewhere)

var (
	tmdbImgSizes = map[string]bool{"w92": true, "w154": true, "w185": true, "w300": true, "w342": true, "w500": true,
		"w780": true, "w1280": true, "h632": true, "original": true}
	tmdbImgFile = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}\.(jpg|jpeg|png|webp|svg)$`)
)

type tmdbImages struct {
	s      *Server
	dir    string
	client *http.Client
	mu     sync.Mutex
	flight map[string]*sync.WaitGroup // one download per picture at a time
	ext    map[string]string          // "ext" pictures: file → the URL someone typed in an edit
	kick   chan struct{}
	stats  struct {
		sync.Mutex
		Files    int
		Bytes    int64
		Missing  int // waiting to be copied
		Failed   int // last round: couldn't get them (TMDB down? offline?)
		LastRun  int64
		Running  bool
		Progress int
	}
}

func newTMDBImages(s *Server) *tmdbImages {
	t := &tmdbImages{s: s, dir: filepath.Join(s.cfg.DataDir, tmdbImgDir), client: &http.Client{Timeout: 30 * time.Second},
		flight: map[string]*sync.WaitGroup{}, ext: map[string]string{}, kick: make(chan struct{}, 1)}
	return t
}

// split "https://image.tmdb.org/t/p/w342/abc.jpg" → "w342", "abc.jpg"; "api/img/ext/x.jpg" → "ext", "x.jpg"
func tmdbImgParts(u string) (size, file string, ok bool) {
	if f, found := strings.CutPrefix(u, extImgPrefix); found {
		return "ext", f, tmdbImgFile.MatchString(f)
	}
	rest, found := strings.CutPrefix(u, tmdbImg)
	if !found {
		return "", "", false
	}
	size, file, found = strings.Cut(rest, "/")
	if !found || !tmdbImgSizes[size] || !tmdbImgFile.MatchString(file) {
		return "", "", false
	}
	return size, file, true
}

func (t *tmdbImages) path(size, file string) string { return filepath.Join(t.dir, size, file) }

// get makes sure the picture is on disk; it fetches it from TMDB the first time.
func (t *tmdbImages) get(ctx context.Context, size, file string) (string, error) {
	p := t.path(size, file)
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	key := size + "/" + file
	t.mu.Lock()
	if wg := t.flight[key]; wg != nil {
		t.mu.Unlock()
		wg.Wait()
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("not available")
	}
	wg := &sync.WaitGroup{}
	wg.Add(1)
	t.flight[key] = wg
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		delete(t.flight, key)
		t.mu.Unlock()
		wg.Done()
	}()
	src := tmdbImgFrom + key
	if size == "ext" {
		t.mu.Lock()
		src = t.ext[file]
		t.mu.Unlock()
		if src == "" {
			return "", fmt.Errorf("no address known for %s", file)
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", src, nil)
	if err != nil {
		return "", err
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "image/") {
		return "", fmt.Errorf("%s sent %s, not a picture", req.URL.Host, ct)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	tmp := p + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 20<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n == 0 {
		err = fmt.Errorf("empty")
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	t.stats.Lock()
	t.stats.Files++
	t.stats.Bytes += n
	t.stats.Unlock()
	return p, nil
}

// GET /api/img/{size}/{file}: a TMDB picture from the server's copy
func (s *Server) handleTMDBImg(w http.ResponseWriter, r *http.Request) {
	size, file := r.PathValue("size"), r.PathValue("file")
	if (!tmdbImgSizes[size] && size != "ext") || !tmdbImgFile.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	p, err := s.tmdbImgs.get(r.Context(), size, file)
	if err != nil {
		// no copy and TMDB can't be reached: the clients show their placeholder
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "picture not available", http.StatusNotFound)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	// a TMDB file name never changes its picture: browsers keep it for a year
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, file, st.ModTime(), f)
}

// GET /api/admin/tmdb-images: how much is copied
func (s *Server) handleTMDBImgStats(w http.ResponseWriter, r *http.Request) {
	t := s.tmdbImgs
	t.stats.Lock()
	out := map[string]any{"files": t.stats.Files, "bytes": t.stats.Bytes, "missing": t.stats.Missing, "failed": t.stats.Failed,
		"lastRun": t.stats.LastRun, "running": t.stats.Running, "progress": t.stats.Progress}
	t.stats.Unlock()
	writeJSON(w, 200, out)
}

// POST /api/admin/tmdb-images/fetch: copy the missing ones now
func (s *Server) handleTMDBImgFetch(w http.ResponseWriter, r *http.Request) {
	s.tmdbImgs.Kick()
	writeJSON(w, 202, map[string]any{"ok": true})
}

func (s *Server) tmdbImgRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/img/{size}/{file}", s.auth(s.handleTMDBImg))
	mux.HandleFunc("GET /api/admin/tmdb-images", s.adminOnly(s.handleTMDBImgStats))
	mux.HandleFunc("POST /api/admin/tmdb-images/fetch", s.adminOnly(s.handleTMDBImgFetch))
}

// Kick asks for a round of copying (after a scan); it never waits.
func (t *tmdbImages) Kick() {
	select {
	case t.kick <- struct{}{}:
	default:
	}
}

// Loop: count what's on disk, then copy the missing pictures after every scan.
func (t *tmdbImages) Loop() {
	go func() {
		n, b := dirSize(t.dir, func(n string) bool { return !strings.HasSuffix(n, ".part") })
		t.stats.Lock()
		t.stats.Files, t.stats.Bytes = n, b
		t.stats.Unlock()
		for range t.kick {
			time.Sleep(5 * time.Second) // let a burst of scans settle
			t.round()
		}
	}()
}

// wanted: every TMDB picture the libraries use
func (t *tmdbImages) wanted() []string {
	seen := map[string]bool{}
	var out []string
	add := func(u string) {
		if u == "" || seen[u] {
			return
		}
		if _, _, ok := tmdbImgParts(u); ok {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, l := range t.s.libs.List() {
		snap := t.s.index.Snapshot(l.ID)
		// posters first (the library grid), then backdrops, stills and faces
		for _, m := range snap.Movies {
			add(m.Poster)
		}
		for _, sh := range snap.Shows {
			add(sh.Poster)
		}
		for _, m := range snap.Movies {
			add(m.Backdrop)
		}
		for _, sh := range snap.Shows {
			add(sh.Backdrop)
		}
		for _, eps := range snap.Seasons {
			for _, e := range eps {
				add(e.Still)
			}
		}
		for _, it := range snap.Items {
			add(it.Still) // an episode picture typed into an edit
		}
		for _, m := range snap.Movies {
			for _, c := range m.Cast {
				add(c.Photo)
			}
		}
		for _, sh := range snap.Shows {
			for _, c := range sh.Cast {
				add(c.Photo)
			}
		}
	}
	return out
}

func (t *tmdbImages) round() {
	var todo [][2]string
	for _, u := range t.wanted() {
		size, file, _ := tmdbImgParts(u)
		if _, err := os.Stat(t.path(size, file)); err != nil {
			todo = append(todo, [2]string{size, file})
		}
	}
	t.stats.Lock()
	t.stats.Missing, t.stats.Running, t.stats.Progress = len(todo), len(todo) > 0, 0
	t.stats.Unlock()
	if len(todo) == 0 {
		t.stats.Lock()
		t.stats.LastRun, t.stats.Failed = time.Now().Unix(), 0
		t.stats.Unlock()
		return
	}
	log.Printf("tmdb images: copying %d pictures", len(todo))
	failed, streak := 0, 0
	for i, x := range todo {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		_, err := t.get(ctx, x[0], x[1])
		cancel()
		if err != nil {
			failed++
			streak++
		} else {
			streak = 0
		}
		t.stats.Lock()
		t.stats.Progress, t.stats.Missing = i+1, len(todo)-(i+1)+failed
		t.stats.Unlock()
		if streak >= 10 { // TMDB down or no internet: try again after the next scan
			failed += len(todo) - (i + 1)
			log.Printf("tmdb images: TMDB isn't answering (%v); stopping for now", err)
			break
		}
		time.Sleep(150 * time.Millisecond) // gentle on TMDB and on the server's line
	}
	t.stats.Lock()
	t.stats.Running, t.stats.Failed, t.stats.LastRun, t.stats.Missing = false, failed, time.Now().Unix(), failed
	t.stats.Unlock()
	log.Printf("tmdb images: copied %d, %d not available", len(todo)-failed, failed)
}

// Pictures typed into an edit (a poster from another site): kept here too, served as
// api/img/ext/<file>. The library data carries that relative address instead of the other
// site's; the edit itself keeps what was typed.
const extImgPrefix = "api/img/ext/"

var ownImgPath = regexp.MustCompile(`/api/img/([a-z0-9]+)/([A-Za-z0-9_-]{1,80}\.(?:jpg|jpeg|png|webp|svg))$`)

// local: the address to put in the library data for a picture URL from an edit.
func (t *tmdbImages) local(u string) string {
	u = strings.TrimSpace(u)
	if t == nil || u == "" || strings.HasPrefix(u, tmdbImg) || strings.HasPrefix(u, extImgPrefix) {
		return u
	}
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
		return u
	}
	// one of ours, pasted back (a picture's address copied from the browser)
	if m := ownImgPath.FindStringSubmatch(pu.Path); m != nil {
		if m[1] == "ext" {
			return extImgPrefix + m[2]
		}
		if tmdbImgSizes[m[1]] {
			return tmdbImg + m[1] + "/" + m[2]
		}
	}
	ext := strings.ToLower(filepath.Ext(pu.Path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
	default:
		ext = ".jpg"
	}
	sum := sha1.Sum([]byte(u))
	file := hex.EncodeToString(sum[:10]) + ext
	t.mu.Lock()
	t.ext[file] = u
	t.mu.Unlock()
	return extImgPrefix + file
}
