package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Skip intro: where each episode's intro and end credits are. Nothing runs by itself: an
// admin starts it for one series (POST /api/admin/intro/detect). The job reads each episode's
// first 10 minutes and last 6 of sound (ffmpeg at the lowest priority, one episode at a
// time), fingerprints it (introfp.go) and compares it with the episodes before and after it
// in the season: the long stretch they share at the start is the intro, at the end the
// credits. Results are kept per file in intro.json; an admin can correct or clear them.

const (
	introHead    = 600.0 // seconds read from the start…
	introTail    = 360.0 // …and from the end
	introMin     = 12.0  // an intro is at least this long…
	introMax     = 200.0 // …and at most
	creditsMin   = 20.0
	creditsMax   = introTail
	introJobKeep = 40 // log lines kept for the admin
)

type IntroMark struct {
	IntroStart   float64 `json:"introStart,omitempty"`
	IntroEnd     float64 `json:"introEnd,omitempty"`
	CreditsStart float64 `json:"creditsStart,omitempty"`
	Source       string  `json:"source,omitempty"` // auto | manual
	At           int64   `json:"at,omitempty"`
}

type Intros struct {
	mu   sync.RWMutex
	file string
	m    map[string]*IntroMark // item path → marks
}

func NewIntros(dataDir string) *Intros {
	in := &Intros{file: filepath.Join(dataDir, "intro.json"), m: map[string]*IntroMark{}}
	if b, err := os.ReadFile(in.file); err == nil {
		if err := json.Unmarshal(b, &in.m); err != nil {
			log.Printf("intro: %v", err)
		}
	}
	return in
}

func (in *Intros) saveLocked() {
	b, err := json.Marshal(in.m)
	if err != nil {
		return
	}
	if os.WriteFile(in.file+".tmp", b, 0o600) == nil {
		os.Rename(in.file+".tmp", in.file)
	}
}

func (in *Intros) Get(path string) (IntroMark, bool) {
	in.mu.RLock()
	defer in.mu.RUnlock()
	m, ok := in.m[path]
	if !ok {
		return IntroMark{}, false
	}
	return *m, true
}

func (in *Intros) Set(path string, m *IntroMark) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if m == nil || (m.IntroEnd <= 0 && m.CreditsStart <= 0) {
		delete(in.m, path)
	} else {
		in.m[path] = m
	}
	in.saveLocked()
}

// ---------------------------------------------------------------- the job

type introJob struct {
	Lib      string   `json:"lib"`
	Show     string   `json:"show"`
	Title    string   `json:"title"`
	Path     string   `json:"path,omitempty"` // one episode only (the others nearby are just compared with)
	Total    int      `json:"total"`
	Done     int      `json:"done"`
	Phase    string   `json:"phase"` // reading | comparing | done | cancelled | failed
	Current  string   `json:"current,omitempty"`
	Started  int64    `json:"started"`
	Finished int64    `json:"finished,omitempty"`
	Found    int      `json:"found"`
	Credits  int      `json:"credits"`
	Kept     int      `json:"kept"` // set by hand: left alone
	Log      []string `json:"log"`
	cancel   context.CancelFunc
}

type introRunner struct {
	mu  sync.Mutex
	job *introJob
}

func (j *introJob) logf(format string, a ...any) {
	j.Log = append(j.Log, fmt.Sprintf(format, a...))
	if len(j.Log) > introJobKeep {
		j.Log = j.Log[len(j.Log)-introJobKeep:]
	}
}

// lowPriority: ffmpeg at the lowest CPU (and, on Linux, disk) priority there is
func lowPriority(name string, args ...string) (string, []string) {
	if runtime.GOOS == "windows" {
		return name, args
	}
	if p, err := exec.LookPath("nice"); err == nil {
		args = append([]string{"-n", "19", name}, args...)
		name = p
	}
	if runtime.GOOS == "linux" {
		if p, err := exec.LookPath("ionice"); err == nil {
			args = append([]string{"-c", "3", name}, args...)
			name = p
		}
	}
	return name, args
}

// introPCM: mono 16-bit audio at fpRate, the first (or, fromEnd, the last) secs seconds
func (s *Server) introPCM(ctx context.Context, abs string, secs float64, fromEnd bool) ([]int16, error) {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if fromEnd {
		args = append(args, "-sseof", fmt.Sprintf("-%.0f", secs))
	}
	args = append(args, "-i", abs, "-t", fmt.Sprintf("%.0f", secs), "-map", "0:a:0", "-vn", "-sn", "-dn",
		"-ac", "1", "-ar", fmt.Sprint(fpRate), "-f", "s16le", "-")
	name, args := lowPriority(s.cfg.FFmpeg, args...)
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	raw, rerr := io.ReadAll(io.LimitReader(out, int64(secs*fpRate*2)+1<<16))
	werr := cmd.Wait()
	if rerr != nil {
		return nil, rerr
	}
	if werr != nil && len(raw) == 0 {
		// the last line says what went wrong ("Invalid data found…", "Stream map matches no streams")
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		if len(msg) > 160 {
			msg = msg[:160] + "…"
		}
		return nil, fmt.Errorf("ffmpeg: %s", msg)
	}
	pcm := make([]int16, len(raw)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
	}
	return pcm, nil
}

type introEp struct {
	it        Item
	dur       float64
	head      []uint32
	tail      []uint32
	tailStart float64
	intros    []fpSpan // candidates (as this episode's A side)
	credits   []fpSpan
}

// POST /api/admin/intro/detect {"lib","show","redoManual"[,"path"]}: with a path, only that episode,
// compared with up to four episodes around it (the same as a whole series would; it is redone even
// when it was set by hand — the admin asked for this one)
func (s *Server) handleIntroDetect(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Lib, Show, Path string
		RedoManual      bool `json:"redoManual"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	var eps []Item
	for _, it := range s.index.Items(b.Lib) {
		if it.Show == b.Show && it.Show != "" {
			eps = append(eps, it)
		}
	}
	if len(eps) < 2 {
		httpErr(w, 400, "it needs at least two episodes")
		return
	}
	sortEps(eps)
	label := ""
	if b.Path != "" {
		i := slices.IndexFunc(eps, func(it Item) bool { return it.Path == b.Path })
		if i < 0 {
			httpErr(w, 404, "that episode isn't in this series")
			return
		}
		label = introEpName(eps[i])
		// up to two each side; at the start or end of the series, more from the other side
		from := max(0, min(i-2, len(eps)-5))
		eps = eps[from:min(len(eps), from+5)]
	}
	title := b.Show
	if sh := s.index.Snapshot(b.Lib).Shows[b.Show]; sh != nil && sh.Title != "" {
		title = sh.Title
	}
	s.introRun.mu.Lock()
	if j := s.introRun.job; j != nil && j.Finished == 0 {
		s.introRun.mu.Unlock()
		httpErr(w, 409, "already finding the intros of "+j.Title+" — wait for it, or cancel it")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &introJob{Lib: b.Lib, Show: b.Show, Title: title, Path: b.Path, Total: len(eps), Phase: "reading", Started: time.Now().Unix(), Log: []string{}, cancel: cancel}
	s.introRun.job = j
	s.introRun.mu.Unlock()
	if label != "" {
		log.Printf("intro: %s finds the intro of %s %s", userOf(r), title, label)
	} else {
		log.Printf("intro: %s finds the intros of %s (%d episodes)", userOf(r), title, len(eps))
	}
	go s.runIntroJob(ctx, j, eps, b.RedoManual)
	writeJSON(w, 202, map[string]any{"ok": true})
}

func (s *Server) runIntroJob(ctx context.Context, j *introJob, items []Item, redoManual bool) {
	upd := func(f func()) { s.introRun.mu.Lock(); f(); s.introRun.mu.Unlock() }
	defer j.cancel()
	sortEps(items)
	var eps []*introEp
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		upd(func() { j.Current = it.Name })
		e, err := s.introRead(ctx, it)
		upd(func() {
			j.Done++
			if err != nil {
				j.logf("✗ %s: %v", it.Name, err)
			}
		})
		if err == nil {
			eps = append(eps, e)
		}
	}
	if ctx.Err() != nil {
		upd(func() { j.Phase, j.Finished, j.Current = "cancelled", time.Now().Unix(), ""; j.logf("cancelled") })
		return
	}
	upd(func() { j.Phase, j.Current = "comparing", "" })
	// each episode against the next two (across a new season too: the theme often stays). The one
	// after next too, so one odd episode (a special without the theme) leaves no neighbour unpaired
	near := 2
	if j.Path != "" { // a handful of episodes: every pair
		near = len(eps)
	}
	for i := 0; i+1 < len(eps); i++ {
		for k := i + 1; k <= i+near && k < len(eps); k++ {
			s.introPair(eps[i], eps[k])
		}
	}
	// where two neighbours disagree, the length nearest the season's usual one wins
	pick := func(c []fpSpan, typical float64) (fpSpan, bool) {
		if len(c) == 0 {
			return fpSpan{}, false
		}
		sort.Slice(c, func(x, y int) bool {
			return math.Abs(float64(c[x].A1-c[x].A0)-typical) < math.Abs(float64(c[y].A1-c[y].A0)-typical)
		})
		return c[0], true
	}
	median := func(get func(*introEp) []fpSpan) float64 {
		var l []float64
		for _, e := range eps {
			for _, sp := range get(e) {
				l = append(l, float64(sp.A1-sp.A0))
			}
		}
		if len(l) == 0 {
			return 0
		}
		sort.Float64s(l)
		return l[len(l)/2]
	}
	mi, mc := median(func(e *introEp) []fpSpan { return e.intros }), median(func(e *introEp) []fpSpan { return e.credits })
	now := time.Now().Unix()
	for _, e := range eps {
		if j.Path != "" && e.it.Path != j.Path {
			continue // only compared with
		}
		if old, ok := s.intros.Get(e.it.Path); ok && old.Source == "manual" && !redoManual && j.Path == "" {
			upd(func() { j.Kept++; j.logf("• %s kept: set by hand", introEpName(e.it)) })
			continue
		}
		m := &IntroMark{Source: "auto", At: now}
		if sp, ok := pick(e.intros, mi); ok {
			st, en := float64(sp.A0)*fpSec, float64(sp.A1)*fpSec
			if e.dur <= 0 || en < e.dur/2 {
				m.IntroStart, m.IntroEnd = math.Round(st*10)/10, math.Round(en*10)/10
			}
		}
		if sp, ok := pick(e.credits, mc); ok {
			cs := e.tailStart + float64(sp.A0)*fpSec
			if e.dur <= 0 || cs > e.dur*0.6 {
				m.CreditsStart = math.Round(cs*10) / 10
			}
		}
		if _, had := s.intros.Get(e.it.Path); had && j.Path != "" && m.IntroEnd == 0 && m.CreditsStart == 0 {
			// one episode asked for and nothing matched its neighbours: keep what it had
			upd(func() { j.logf("• %s nothing found — kept what it had", introEpName(e.it)) })
			continue
		}
		s.intros.Set(e.it.Path, m)
		upd(func() {
			if m.IntroEnd > 0 {
				j.Found++
			}
			if m.CreditsStart > 0 {
				j.Credits++
			}
			ep := introEpName(e.it)
			switch {
			case m.IntroEnd > 0 && m.CreditsStart > 0:
				j.logf("✓ %s intro %s–%s, credits from %s", ep, fmtClock(m.IntroStart), fmtClock(m.IntroEnd), fmtClock(m.CreditsStart))
			case m.IntroEnd > 0:
				j.logf("✓ %s intro %s–%s", ep, fmtClock(m.IntroStart), fmtClock(m.IntroEnd))
			case m.CreditsStart > 0:
				j.logf("• %s no intro found; credits from %s", ep, fmtClock(m.CreditsStart))
			default:
				j.logf("• %s nothing found", ep)
			}
		})
	}
	upd(func() { j.Phase, j.Finished = "done", time.Now().Unix() })
	s.libChanged(j.Lib) // the players get the new times
	if j.Path == "" {
		log.Printf("intro: %s — intro in %d of %d, credits in %d", j.Title, j.Found, j.Total, j.Credits)
	}
}

func fmtClock(sec float64) string {
	t := int(sec + 0.5)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}

func (s *Server) introRead(ctx context.Context, it Item) (*introEp, error) {
	abs, st, _, err := s.resolveLib(it.Path)
	if err != nil {
		return nil, err
	}
	e := &introEp{it: it, dur: it.Duration}
	if info, err := s.media.Probe(ctx, abs, st); err == nil && info.Duration > 0 {
		e.dur = info.Duration
	}
	head, err := s.introPCM(ctx, abs, introHead, false)
	if err != nil {
		return nil, err
	}
	e.head = fingerprint(head)
	if e.dur > introHead+introTail/2 { // the end, unless the start already had it
		tail, err := s.introPCM(ctx, abs, introTail, true)
		if err != nil {
			return nil, err
		}
		e.tail = fingerprint(tail)
		e.tailStart = math.Max(0, e.dur-float64(len(tail))/fpRate)
	}
	return e, nil
}

// ---------------------------------------------------------------- API

func (s *Server) introRoutes(mux *http.ServeMux) {
	// POST /api/intros {"paths": [...]} → {"intros": {path: {introStart, introEnd, creditsStart}}}:
	// for episodes the apps saved before they kept these times (offline Skip intro). Only paths
	// in libraries this user may open; ones with nothing known are left out.
	mux.HandleFunc("POST /api/intros", s.auth(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Paths []string `json:"paths"`
		}
		if !decodeJSONMax(w, r, &b, 512<<10) {
			return
		}
		if len(b.Paths) > 2000 {
			b.Paths = b.Paths[:2000]
		}
		out := map[string]any{}
		for _, p := range b.Paths {
			lib, _, _ := strings.Cut(p, "/")
			if lib == "" || !s.canAccess(r, lib) {
				continue
			}
			if m, ok := s.intros.Get(p); ok && (m.IntroEnd > 0 || m.CreditsStart > 0) {
				out[p] = map[string]float64{"introStart": m.IntroStart, "introEnd": m.IntroEnd, "creditsStart": m.CreditsStart}
			}
		}
		writeJSON(w, 200, map[string]any{"intros": out})
	}))
	mux.HandleFunc("POST /api/admin/intro/detect", s.adminOnly(s.handleIntroDetect))
	mux.HandleFunc("GET /api/admin/intro/status", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		s.introRun.mu.Lock()
		defer s.introRun.mu.Unlock()
		if s.introRun.job == nil {
			writeJSON(w, 200, map[string]any{"job": nil})
			return
		}
		j := *s.introRun.job
		j.Log = append([]string(nil), j.Log...)
		writeJSON(w, 200, map[string]any{"job": j})
	}))
	mux.HandleFunc("POST /api/admin/intro/cancel", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		s.introRun.mu.Lock()
		if j := s.introRun.job; j != nil && j.Finished == 0 {
			j.cancel()
		}
		s.introRun.mu.Unlock()
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	// POST /api/admin/intro {"path", "introStart","introEnd","creditsStart"} (all 0: clear)
	mux.HandleFunc("POST /api/admin/intro", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Path                               string
			IntroStart, IntroEnd, CreditsStart float64
		}
		if !decodeJSON(w, r, &b) {
			return
		}
		if _, _, _, err := s.resolveLib(b.Path); err != nil {
			httpErr(w, 404, "no such file")
			return
		}
		if b.IntroEnd > 0 && (b.IntroStart < 0 || b.IntroEnd <= b.IntroStart) {
			httpErr(w, 400, "the intro has to end after it starts")
			return
		}
		if b.CreditsStart < 0 {
			b.CreditsStart = 0
		}
		m := &IntroMark{IntroStart: b.IntroStart, IntroEnd: b.IntroEnd, CreditsStart: b.CreditsStart, Source: "manual", At: time.Now().Unix()}
		if b.IntroEnd <= 0 {
			m.IntroStart, m.IntroEnd = 0, 0
		}
		s.intros.Set(b.Path, m)
		if _, _, lib, err := s.resolveLib(b.Path); err == nil {
			s.libChanged(lib.ID)
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
}

// introPair compares two episodes' starts and ends and notes what they share
func (s *Server) introPair(a, b *introEp) {
	if sp, ok := fpMatch(a.head, b.head, steps(introMin), steps(introMax)); ok {
		a.intros = append(a.intros, sp)
		b.intros = append(b.intros, fpSpan{A0: sp.B0, A1: sp.B1, B0: sp.A0, B1: sp.A1, BER: sp.BER})
	}
	if sp, ok := fpMatch(a.tail, b.tail, steps(creditsMin), steps(creditsMax)); ok {
		a.credits = append(a.credits, sp)
		b.credits = append(b.credits, fpSpan{A0: sp.B0, A1: sp.B1, B0: sp.A0, B1: sp.A1, BER: sp.BER})
	}
}

func introEpName(it Item) string {
	if it.Episode > 0 {
		return fmt.Sprintf("S%02dE%02d", it.Season, it.Episode)
	}
	return it.Name
}

func sortEps(items []Item) {
	sort.Slice(items, func(a, b int) bool {
		if items[a].Season != items[b].Season {
			return items[a].Season < items[b].Season
		}
		if items[a].Episode != items[b].Episode {
			return items[a].Episode < items[b].Episode
		}
		return items[a].Path < items[b].Path
	})
}
