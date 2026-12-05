package main

// Tools: the third-party programs Delos runs — ffmpeg/ffprobe, yt-dlp, Deno (the JavaScript
// runtime yt-dlp needs for YouTube) and rtorrent. /admin shows which version of each is in
// use and where it comes from, checks for a newer release, installs it into <data>/bin, and
// "probes" a tool with a small real job to show it works.
//
// <data>/bin goes first on PATH, so a copy installed there wins over the system's — unless a
// tool was set explicitly (-ffmpeg / STREAMMKV_FFMPEG, STREAMMKV_YTDLP, STREAMMKV_YTDLP_JS),
// which is then left alone. "Use the system copy" removes Delos's copy again.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type toolLatest struct {
	Version string `json:"version"`
	Newer   bool   `json:"newer"` // newer than what is in use
	At      int64  `json:"at"`
	Error   string `json:"error,omitempty"`
	url     string // what to download
}

type toolJob struct {
	Running  bool    `json:"running"`
	Step     string  `json:"step"`
	Progress float64 `json:"progress"` // 0–1, -1 = unknown
	Error    string  `json:"error,omitempty"`
	At       int64   `json:"at"`
}

type toolProbe struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
	Ms     int64  `json:"ms"`
	At     int64  `json:"at"`
}

type toolView struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Version   string            `json:"version"`
	Path      string            `json:"path"`
	Source    string            `json:"source"` // system | delos | setting | external | missing
	Error     string            `json:"error,omitempty"`
	Updatable bool              `json:"updatable"`
	Note      string            `json:"note,omitempty"`
	Extra     map[string]string `json:"extra,omitempty"`
	Latest    *toolLatest       `json:"latest,omitempty"`
	Job       *toolJob          `json:"job,omitempty"`
	Probe     *toolProbe        `json:"probe,omitempty"`
}

type Tools struct {
	s      *Server
	mu     sync.Mutex
	latest map[string]*toolLatest
	jobs   map[string]*toolJob
	probes map[string]*toolProbe
	vers   map[string]verCache
}

type verCache struct {
	key string // path + mtime
	out string
	err string
}

var toolIDs = []string{"ffmpeg", "ytdlp", "deno", "rtorrent"}

var toolNames = map[string]string{"ffmpeg": "ffmpeg", "ytdlp": "yt-dlp", "deno": "Deno", "rtorrent": "rtorrent"}

func NewTools(s *Server) *Tools {
	bin := filepath.Join(s.cfg.DataDir, "bin")
	os.MkdirAll(bin, 0o755)
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return &Tools{s: s, latest: map[string]*toolLatest{}, jobs: map[string]*toolJob{}, probes: map[string]*toolProbe{}, vers: map[string]verCache{}}
}

func (s *Server) toolRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/tools", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"tools": s.tools.List(), "platform": runtime.GOOS + "/" + runtime.GOARCH})
	}))
	mux.HandleFunc("POST /api/admin/tools/{id}/{action}", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		id, action := r.PathValue("id"), r.PathValue("action")
		if !s.tools.known(id) {
			httpErr(w, 404, "no such tool")
			return
		}
		var err error
		switch action {
		case "check":
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			err = s.tools.Check(ctx, id)
			cancel()
		case "update":
			err = s.tools.Update(id)
		case "probe":
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
			s.tools.Probe(ctx, id)
			cancel()
		case "system":
			err = s.tools.UseSystem(id)
		default:
			httpErr(w, 404, "unknown action")
			return
		}
		if err != nil {
			httpErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, s.tools.View(id))
	}))
}

func (t *Tools) known(id string) bool {
	for _, x := range toolIDs {
		if x == id {
			return true
		}
	}
	return false
}

func (t *Tools) binDir() string { return filepath.Join(t.s.cfg.DataDir, "bin") }

func (t *Tools) own(name string) string { return filepath.Join(t.binDir(), name+exeSuffix()) }

func (t *Tools) isOwn(p string) bool {
	if p == "" {
		return false
	}
	a, err1 := filepath.Abs(p)
	b, err2 := filepath.Abs(t.binDir())
	return err1 == nil && err2 == nil && filepath.Dir(a) == b
}

func (t *Tools) List() []toolView {
	out := make([]toolView, 0, len(toolIDs))
	for _, id := range toolIDs {
		out = append(out, t.View(id))
	}
	return out
}

func (t *Tools) View(id string) toolView {
	var v toolView
	switch id {
	case "ffmpeg":
		v = t.ffmpegView()
	case "ytdlp":
		v = t.ytdlpView()
	case "deno":
		v = t.denoView()
	case "rtorrent":
		v = t.rtorrentView()
	}
	t.mu.Lock()
	if l := t.latest[id]; l != nil {
		c := *l
		c.Newer = c.Error == "" && newerVersion(c.Version, v.Version)
		v.Latest = &c
	}
	if j := t.jobs[id]; j != nil {
		c := *j
		v.Job = &c
	}
	if p := t.probes[id]; p != nil {
		c := *p
		v.Probe = &c
	}
	t.mu.Unlock()
	return v
}

// version runs bin with args once per binary file (path + modification time) and keeps the
// first line of its output.
func (t *Tools) version(bin string, args ...string) (path, line string, err error) {
	path, err = exec.LookPath(bin)
	if err != nil {
		return "", "", err
	}
	key := path
	if fi, e := os.Stat(path); e == nil {
		key += "@" + fi.ModTime().String()
	}
	t.mu.Lock()
	c, ok := t.vers[bin+" "+strings.Join(args, " ")]
	t.mu.Unlock()
	if ok && c.key == key {
		if c.err != "" {
			return path, "", errors.New(c.err)
		}
		return path, c.out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), "TMPDIR="+filepath.Join(t.s.cfg.DataDir, "tmp"))
	b, e := cmd.CombinedOutput()
	c = verCache{key: key}
	if e != nil {
		c.err = e.Error()
		if l := lastLine(string(b)); l != "" {
			c.err += ": " + l
		}
	} else {
		c.out = strings.TrimSpace(strings.SplitN(strings.TrimSpace(string(b)), "\n", 2)[0])
	}
	t.mu.Lock()
	t.vers[bin+" "+strings.Join(args, " ")] = c
	t.mu.Unlock()
	if c.err != "" {
		return path, "", errors.New(c.err)
	}
	return path, c.out, nil
}

func (t *Tools) source(path string, explicit bool) string {
	switch {
	case explicit:
		return "setting"
	case path == "":
		return "missing"
	case t.isOwn(path):
		return "delos"
	}
	return "system"
}

// ---------------------------------------------------------------- ffmpeg

func ffmpegPlatform() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		return "linux64"
	case "linux/arm64":
		return "linuxarm64"
	case "windows/amd64", "windows/arm64": // Windows on ARM runs the x64 build
		return "win64"
	}
	return ""
}

func (t *Tools) ffmpegView() toolView {
	v := toolView{ID: "ffmpeg", Name: "ffmpeg", Extra: map[string]string{}}
	explicit := t.s.cfg.FFmpeg != "ffmpeg" || t.s.cfg.FFprobe != "ffprobe"
	path, line, err := t.version(t.s.cfg.FFmpeg, "-hide_banner", "-version")
	v.Path, v.Source = path, t.source(path, explicit)
	if err != nil {
		v.Error = err.Error()
	} else {
		v.Version = strings.TrimPrefix(line, "ffmpeg version ")
		if i := strings.Index(v.Version, " Copyright"); i > 0 {
			v.Version = v.Version[:i]
		}
	}
	if pp, pl, err := t.version(t.s.cfg.FFprobe, "-hide_banner", "-version"); err != nil {
		v.Extra["ffprobe"] = "not working: " + err.Error()
	} else {
		pv := strings.TrimPrefix(pl, "ffprobe version ")
		if i := strings.Index(pv, " Copyright"); i > 0 {
			pv = pv[:i]
		}
		v.Extra["ffprobe"] = pv + " · " + pp
	}
	switch {
	case explicit:
		v.Note = "set with -ffmpeg / -ffprobe (STREAMMKV_FFMPEG / STREAMMKV_FFPROBE), so Delos leaves it alone"
	case ffmpegPlatform() == "":
		v.Note = "no ready-made builds for " + runtime.GOOS + "/" + runtime.GOARCH + " — update it with your system (e.g. brew upgrade ffmpeg)"
	default:
		v.Updatable = true
		v.Note = "updates come from BtbN's static builds (latest release branch, GPL)"
	}
	return v
}

// ---------------------------------------------------------------- yt-dlp

func (t *Tools) ytdlpView() toolView {
	v := toolView{ID: "ytdlp", Name: "yt-dlp"}
	explicit := os.Getenv("STREAMMKV_YTDLP") != ""
	bin := os.Getenv("STREAMMKV_YTDLP")
	if bin == "" {
		bin = "yt-dlp"
	}
	path, line, err := t.version(bin, "--version")
	v.Path, v.Source = path, t.source(path, explicit)
	switch {
	case path == "" && !explicit:
		v.Note = "not installed yet — Delos fetches it on the first YouTube download, or press Install"
	case err != nil:
		v.Error = err.Error()
	default:
		v.Version = line
	}
	if explicit {
		v.Note = "set with STREAMMKV_YTDLP, so Delos leaves it alone"
	} else {
		v.Updatable = true
		if v.Source == "delos" {
			v.Note = "Delos's own copy, also kept up to date daily"
		}
	}
	return v
}

func ytdlpAsset() string {
	switch {
	case runtime.GOOS == "windows":
		return "yt-dlp.exe"
	case runtime.GOOS == "darwin":
		return "yt-dlp_macos"
	case runtime.GOOS == "linux" && !isMusl() && runtime.GOARCH == "amd64":
		return "yt-dlp_linux"
	case runtime.GOOS == "linux" && !isMusl() && runtime.GOARCH == "arm64":
		return "yt-dlp_linux_aarch64"
	case runtime.GOOS == "linux" && !isMusl() && runtime.GOARCH == "arm":
		return "yt-dlp_linux_armv7l"
	}
	return "yt-dlp" // zipapp, runs on python3
}

// ---------------------------------------------------------------- deno

func denoAsset() string {
	switch {
	case runtime.GOOS == "linux" && !isMusl() && runtime.GOARCH == "amd64":
		return "deno-x86_64-unknown-linux-gnu.zip"
	case runtime.GOOS == "linux" && !isMusl() && runtime.GOARCH == "arm64":
		return "deno-aarch64-unknown-linux-gnu.zip"
	case runtime.GOOS == "darwin" && runtime.GOARCH == "arm64":
		return "deno-aarch64-apple-darwin.zip"
	case runtime.GOOS == "darwin":
		return "deno-x86_64-apple-darwin.zip"
	case runtime.GOOS == "windows":
		return "deno-x86_64-pc-windows-msvc.zip"
	}
	return ""
}

func (t *Tools) denoView() toolView {
	v := toolView{ID: "deno", Name: "Deno", Extra: map[string]string{"for": "yt-dlp: YouTube's JavaScript challenges"}}
	if js := os.Getenv("STREAMMKV_YTDLP_JS"); js != "" {
		v.Source = "setting"
		v.Note = "STREAMMKV_YTDLP_JS = " + js + ", so Delos leaves it alone"
		if kind, p, ok := strings.Cut(js, ":"); ok && kind == "deno" {
			if path, line, err := t.version(p, "--version"); err == nil {
				v.Path, v.Version = path, denoVersion(line)
			}
		}
		return v
	}
	path, line, err := t.version("deno", "--version")
	v.Path, v.Source = path, t.source(path, false)
	switch {
	case path == "":
		if np, nl, err := t.version("node", "--version"); err == nil {
			v.Note = "not installed — yt-dlp uses Node " + nl + " (" + np + ") instead"
		} else {
			v.Note = "not installed yet — Delos fetches it on the first YouTube download, or press Install"
		}
	case err != nil:
		v.Error = err.Error()
	default:
		v.Version = denoVersion(line)
	}
	if denoAsset() != "" {
		v.Updatable = true
	} else if v.Note == "" {
		v.Note = "no ready-made builds for this system — install deno or node yourself"
	}
	return v
}

func denoVersion(line string) string { // "deno 2.5.6 (stable, release, …)"
	f := strings.Fields(line)
	if len(f) >= 2 && f[0] == "deno" {
		return f[1]
	}
	return line
}

// ---------------------------------------------------------------- rtorrent

func (t *Tools) rtorrentView() toolView {
	v := toolView{ID: "rtorrent", Name: "rtorrent", Source: "external", Note: "a separate program Delos talks to; update it with your system or seedbox"}
	st := t.s.dl.TorrentStatus(false)
	if ep, _ := st["endpoint"].(string); ep != "" {
		v.Path = ep
	}
	if ver, _ := st["version"].(string); ver != "" {
		v.Version = ver
	} else if e, _ := st["error"].(string); e != "" {
		v.Error = e
	} else {
		v.Error = "not reachable"
	}
	return v
}

// ---------------------------------------------------------------- latest versions

type ghRelease struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

var ghAPI = "https://api.github.com" // tests point this elsewhere

func (r *ghRelease) asset(name string) string {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL
		}
	}
	return ""
}

func ghReleaseInfo(ctx context.Context, repo, which string) (*ghRelease, error) {
	u := ghAPI + "/repos/" + repo + "/releases/latest"
	if which != "" {
		u = ghAPI + "/repos/" + repo + "/releases/tags/" + which
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Delos/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("GitHub answered %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

var ffAssetRe = regexp.MustCompile(`^ffmpeg-n(\d+\.\d+)-latest-([a-z0-9]+)-gpl-[\d.]+\.(tar\.xz|zip)$`)

// Check looks up the newest release of a tool.
func (t *Tools) Check(ctx context.Context, id string) error {
	l := &toolLatest{At: time.Now().Unix()}
	switch id {
	case "ffmpeg":
		plat := ffmpegPlatform()
		if plat == "" {
			return errors.New("no ready-made ffmpeg builds for this system")
		}
		rel, err := ghReleaseInfo(ctx, "BtbN/FFmpeg-Builds", "latest")
		if err != nil {
			l.Error = err.Error()
			break
		}
		for _, a := range rel.Assets {
			m := ffAssetRe.FindStringSubmatch(a.Name)
			if m == nil || m[2] != plat {
				continue
			}
			if l.Version == "" || newerVersion(m[1], l.Version) {
				l.Version, l.url = m[1], a.URL
			}
		}
		if l.url == "" {
			l.Error = "no " + plat + " build in BtbN's latest release"
		}
	case "ytdlp":
		rel, err := ghReleaseInfo(ctx, "yt-dlp/yt-dlp", "")
		if err != nil {
			l.Error = err.Error()
			break
		}
		l.Version = rel.Tag
		if l.url = rel.asset(ytdlpAsset()); l.url == "" {
			l.Error = "no " + ytdlpAsset() + " in yt-dlp " + rel.Tag
		}
	case "deno":
		asset := denoAsset()
		if asset == "" {
			return errors.New("no ready-made Deno builds for this system")
		}
		rel, err := ghReleaseInfo(ctx, "denoland/deno", "")
		if err != nil {
			l.Error = err.Error()
			break
		}
		l.Version = strings.TrimPrefix(rel.Tag, "v")
		if l.url = rel.asset(asset); l.url == "" {
			l.Error = "no " + asset + " in Deno " + rel.Tag
		}
	default:
		return errors.New("Delos doesn't update " + id)
	}
	t.mu.Lock()
	t.latest[id] = l
	t.mu.Unlock()
	return nil
}

var verNumRe = regexp.MustCompile(`\d+(?:\.\d+)+`)

// newerVersion: is a newer than b? Compares the leading dotted numbers, only as many parts
// as a has ("9.0" vs "9.0.1" is not newer; "2025.11.12" vs "2025.10.22" is).
func newerVersion(a, b string) bool {
	pa, pb := verNumRe.FindString(a), verNumRe.FindString(b)
	if pa == "" {
		return false
	}
	if pb == "" {
		return true
	}
	x, y := strings.Split(pa, "."), strings.Split(pb, ".")
	for i := range x {
		if i >= len(y) {
			return false
		}
		n, _ := strconv.Atoi(x[i])
		m, _ := strconv.Atoi(y[i])
		if n != m {
			return n > m
		}
	}
	return false
}

// ---------------------------------------------------------------- updates

// Update installs the newest release into <data>/bin, in the background.
func (t *Tools) Update(id string) error {
	switch id {
	case "ffmpeg":
		if v := t.ffmpegView(); !v.Updatable {
			return errors.New(v.Note)
		}
	case "ytdlp":
		if os.Getenv("STREAMMKV_YTDLP") != "" {
			return errors.New("yt-dlp is set with STREAMMKV_YTDLP")
		}
	case "deno":
		if os.Getenv("STREAMMKV_YTDLP_JS") != "" || denoAsset() == "" {
			return errors.New("Deno can't be updated here")
		}
	default:
		return errors.New("Delos doesn't update " + id)
	}
	t.mu.Lock()
	if j := t.jobs[id]; j != nil && j.Running {
		t.mu.Unlock()
		return errors.New("already updating")
	}
	t.jobs[id] = &toolJob{Running: true, Step: "Looking for the newest version…", Progress: -1, At: time.Now().Unix()}
	t.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		err := t.update(ctx, id)
		t.mu.Lock()
		j := t.jobs[id]
		j.Running, j.At = false, time.Now().Unix()
		if err != nil {
			j.Error = err.Error()
			j.Step = "Update failed"
			log.Printf("tools: updating %s failed: %v", id, err)
		} else {
			j.Step = "Updated"
			j.Progress = 1
		}
		delete(t.probes, id) // the last probe was of the old version
		t.mu.Unlock()
	}()
	return nil
}

func (t *Tools) step(id, step string, progress float64) {
	t.mu.Lock()
	if j := t.jobs[id]; j != nil {
		j.Step, j.Progress = step, progress
	}
	t.mu.Unlock()
}

func (t *Tools) update(ctx context.Context, id string) error {
	if err := t.Check(ctx, id); err != nil {
		return err
	}
	t.mu.Lock()
	l := *t.latest[id]
	t.mu.Unlock()
	if l.Error != "" {
		return errors.New(l.Error)
	}
	work := filepath.Join(t.binDir(), ".update-"+id)
	os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(work)
	dl := filepath.Join(work, filepath.Base(l.url))
	err := fetchProgress(ctx, l.url, dl, 0o755, func(done, total int64) {
		p := -1.0
		if total > 0 {
			p = float64(done) / float64(total)
		}
		t.step(id, fmt.Sprintf("Downloading %s %s… %d MB", toolNames[id], l.Version, done>>20), p)
	})
	if err != nil {
		return err
	}
	t.step(id, "Installing…", -1)
	// new files go in next to the old ones; the old ones are kept until the new ones run
	var names []string // installed file names in <data>/bin
	switch id {
	case "ffmpeg":
		names = []string{"ffmpeg" + exeSuffix(), "ffprobe" + exeSuffix()}
		if strings.HasSuffix(dl, ".zip") {
			for _, n := range names {
				if err := unzipOne(dl, n, filepath.Join(work, n)); err != nil {
					return err
				}
			}
		} else {
			out, err := exec.CommandContext(ctx, "tar", "-xJf", dl, "-C", work).CombinedOutput()
			if err != nil {
				return fmt.Errorf("unpacking: %v: %s", err, lastLine(string(out)))
			}
			for _, n := range names {
				found := ""
				filepath.WalkDir(work, func(p string, d os.DirEntry, err error) error {
					if err == nil && !d.IsDir() && d.Name() == n && filepath.Base(filepath.Dir(p)) == "bin" {
						found = p
					}
					return nil
				})
				if found == "" {
					return fmt.Errorf("%s is not in the download", n)
				}
				if err := os.Rename(found, filepath.Join(work, n)); err != nil {
					return err
				}
			}
		}
	case "ytdlp":
		names = []string{"yt-dlp" + exeSuffix()}
		if err := os.Rename(dl, filepath.Join(work, names[0])); err != nil {
			return err
		}
	case "deno":
		names = []string{"deno" + exeSuffix()}
		if err := unzipOne(dl, names[0], filepath.Join(work, names[0])); err != nil {
			return err
		}
	}
	for _, n := range names {
		os.Chmod(filepath.Join(work, n), 0o755)
	}
	// the new files must run before they replace anything
	t.step(id, "Checking the new version…", -1)
	for _, n := range names {
		args := []string{"-version"}
		if id != "ffmpeg" {
			args = []string{"--version"}
		}
		vctx, cancel := context.WithTimeout(ctx, time.Minute)
		cmd := exec.CommandContext(vctx, filepath.Join(work, n), args...)
		cmd.Env = append(os.Environ(), "TMPDIR="+filepath.Join(t.s.cfg.DataDir, "tmp"))
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			return fmt.Errorf("the new %s doesn't run here: %v: %s", n, err, lastLine(string(out)))
		}
	}
	for _, n := range names {
		dst := filepath.Join(t.binDir(), n)
		os.Remove(dst + ".old")
		if _, err := os.Stat(dst); err == nil {
			if err := os.Rename(dst, dst+".old"); err != nil {
				return err
			}
		}
		if err := os.Rename(filepath.Join(work, n), dst); err != nil {
			os.Rename(dst+".old", dst)
			return err
		}
		os.Remove(dst + ".old") // fails on Windows while in use; that's fine
	}
	t.forget(id)
	log.Printf("tools: %s %s installed in %s", id, l.Version, t.binDir())
	return nil
}

// forget drops what was worked out about a tool, so the next use finds the new copy.
func (t *Tools) forget(id string) {
	t.mu.Lock()
	t.vers = map[string]verCache{}
	t.mu.Unlock()
	switch id {
	case "ffmpeg":
		resetFFmpegVersion()
	case "ytdlp", "deno":
		yt.mu.Lock()
		yt.bin, yt.js, yt.version, yt.managed = "", "", "", false
		yt.mu.Unlock()
	}
}

// UseSystem removes Delos's own copy, so the system's is used again.
func (t *Tools) UseSystem(id string) error {
	var names []string
	switch id {
	case "ffmpeg":
		names = []string{"ffmpeg", "ffprobe"}
	case "ytdlp":
		names = []string{"yt-dlp"}
	case "deno":
		names = []string{"deno"}
	default:
		return errors.New("nothing to remove")
	}
	removed := 0
	for _, n := range names {
		if err := os.Remove(t.own(n)); err == nil {
			removed++
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if removed == 0 {
		return errors.New("Delos has no copy of its own")
	}
	t.forget(id)
	t.mu.Lock()
	delete(t.probes, id)
	t.mu.Unlock()
	return nil
}

// ---------------------------------------------------------------- probes

// Probe gives a tool a small real job and records how it went.
func (t *Tools) Probe(ctx context.Context, id string) {
	start := time.Now()
	ok, detail := false, ""
	switch id {
	case "ffmpeg":
		ok, detail = t.probeFFmpeg(ctx)
	case "ytdlp":
		ok, detail = t.probeYtdlp(ctx)
	case "deno":
		ok, detail = t.probeDeno(ctx)
	case "rtorrent":
		st := t.s.dl.TorrentStatus(true)
		if v, _ := st["version"].(string); v != "" {
			ok, detail = true, "rtorrent "+v+" answered at "+fmt.Sprint(st["endpoint"])
		} else {
			detail = fmt.Sprint(st["error"])
		}
	}
	t.mu.Lock()
	t.probes[id] = &toolProbe{OK: ok, Detail: detail, Ms: time.Since(start).Milliseconds(), At: time.Now().Unix()}
	t.mu.Unlock()
}

func runOut(ctx context.Context, env []string, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if env != nil {
		cmd.Env = env
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if l := lastLine(string(out)); l != "" {
			return string(out), fmt.Errorf("%v: %s", err, l)
		}
	}
	return string(out), err
}

func (t *Tools) probeFFmpeg(ctx context.Context) (bool, string) {
	dir, err := os.MkdirTemp(filepath.Join(t.s.cfg.DataDir, "tmp"), "probe-")
	if err != nil {
		os.MkdirAll(filepath.Join(t.s.cfg.DataDir, "tmp"), 0o700)
		if dir, err = os.MkdirTemp(filepath.Join(t.s.cfg.DataDir, "tmp"), "probe-"); err != nil {
			return false, err.Error()
		}
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "test.mkv")
	// what playback needs: H.264 video (transcoding) and AAC audio, in an mkv
	if _, err := runOut(ctx, nil, t.s.cfg.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "libx264", "-preset", "veryfast", "-c:a", "aac", "-shortest", out); err != nil {
		return false, "ffmpeg couldn't make an H.264/AAC test video: " + err.Error()
	}
	js, err := runOut(ctx, nil, t.s.cfg.FFprobe, "-v", "error", "-show_entries", "stream=codec_name:format=duration", "-of", "json", out)
	if err != nil {
		return false, "ffprobe couldn't read the test video: " + err.Error()
	}
	var p struct {
		Streams []struct {
			Codec string `json:"codec_name"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	json.Unmarshal([]byte(js), &p)
	var codecs []string
	for _, s := range p.Streams {
		codecs = append(codecs, s.Codec)
	}
	sort.Strings(codecs)
	if strings.Join(codecs, ",") != "aac,h264" {
		return false, "ffprobe read the test video as " + strings.Join(codecs, "+") + ", expected h264+aac"
	}
	detail := "made a 2 s H.264/AAC test video and ffprobe read it back (" + p.Format.Duration + " s)"
	enc, _ := runOut(ctx, nil, t.s.cfg.FFmpeg, "-hide_banner", "-encoders")
	if strings.Contains(enc, "libmp3lame") {
		detail += " · MP3 encoder ✓"
	} else {
		detail += " · no MP3 encoder (YouTube → MP3 won't work)"
	}
	return true, detail
}

const probeVideo = "https://www.youtube.com/watch?v=jNQXAC9IVRw" // "Me at the zoo", the first YouTube video

func (t *Tools) probeYtdlp(ctx context.Context) (bool, string) {
	bin, js, err := t.s.dl.ytdlp(ctx)
	if err != nil {
		return false, err.Error()
	}
	yt.mu.Lock()
	ver := yt.version
	yt.mu.Unlock()
	args := []string{"--ignore-config", "--no-warnings", "--no-playlist", "--skip-download", "--print", "title"}
	if js != "" && ver >= "2025.11.12" {
		args = append(args, "--js-runtimes", js, "--remote-components", "ejs:github")
	}
	args = append(args, probeVideo)
	out, err := runOut(ctx, t.s.dl.ytEnv(), bin, args...)
	if err != nil {
		return false, "yt-dlp " + ver + " couldn't read a YouTube video: " + err.Error()
	}
	return true, fmt.Sprintf("yt-dlp %s read %q from YouTube (JS runtime: %s)", ver, lastLine(out), cmpOr(js, "none"))
}

func (t *Tools) probeDeno(ctx context.Context) (bool, string) {
	path, err := exec.LookPath("deno")
	if js := os.Getenv("STREAMMKV_YTDLP_JS"); js != "" {
		if kind, p, ok := strings.Cut(js, ":"); ok && kind == "deno" {
			path, err = p, nil
		}
	}
	if err != nil {
		if np, nerr := exec.LookPath("node"); nerr == nil { // yt-dlp falls back to Node
			out, err := runOut(ctx, nil, np, "-e", "console.log(6 * 7)")
			if err != nil || strings.TrimSpace(out) != "42" {
				return false, fmt.Sprintf("Deno isn't installed, and Node (%s) couldn't run JavaScript: %v", np, err)
			}
			return true, "Deno isn't installed; yt-dlp uses Node (" + np + "), which ran JavaScript (6 × 7 = 42)"
		}
		return false, "Deno isn't installed (press Install to get it)"
	}
	out, err := runOut(ctx, append(os.Environ(), "NO_COLOR=1"), path, "eval", "console.log(6 * 7)")
	if err != nil {
		return false, "Deno couldn't run JavaScript: " + err.Error()
	}
	if strings.TrimSpace(out) != "42" {
		return false, "Deno answered " + strings.TrimSpace(out) + " instead of 42"
	}
	return true, "Deno ran JavaScript (6 × 7 = 42)"
}

// ---------------------------------------------------------------- download with progress

func fetchProgress(ctx context.Context, src, dst string, mode os.FileMode, fn func(done, total int64)) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", src, nil)
	req.Header.Set("User-Agent", "Delos/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: HTTP %d", src, resp.StatusCode)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	var done int64
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if time.Since(last) > 300*time.Millisecond {
				last = time.Now()
				fn(done, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if resp.ContentLength > 0 && done != resp.ContentLength {
		return fmt.Errorf("download cut short (%d of %d bytes)", done, resp.ContentLength)
	}
	fn(done, resp.ContentLength)
	return nil
}
