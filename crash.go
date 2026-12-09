package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Crash reports from the apps. A Dart error is sent as it happens; a native crash
// (libmpv, the engine) kills the app before it can say anything, so Android keeps a
// record of it (ApplicationExitInfo, with the tombstone on Android 12+) and the app
// sends that the next time it starts. Reports with the same top of the stack are one
// group with a count; admins read them under Crash reports.

const (
	crashMaxGroups = 300       // oldest (last seen) go first past this
	crashMaxText   = 512 << 10 // the readable report kept per group
	crashMaxBody   = 16 << 20  // a request (a tombstone can be big; it comes gzipped)
	crashMaxRecent = 30        // occurrences kept per group
	crashPerHour   = 40        // per user
	crashMaxWho    = 200       // user × device × version rows kept per group
)

type CrashOccur struct {
	Time     int64  `json:"time"`
	User     string `json:"user"`
	Version  string `json:"version,omitempty"`
	Platform string `json:"platform,omitempty"`
	Device   string `json:"device,omitempty"`
	OS       string `json:"os,omitempty"`
}

type CrashGroup struct {
	ID       string       `json:"id"`
	Kind     string       `json:"kind"` // native | java | anr | dart
	Platform string       `json:"platform"`
	Title    string       `json:"title"`
	Where    string       `json:"where,omitempty"` // top frame
	Count    int          `json:"count"`
	First    int64        `json:"first"`
	Last     int64        `json:"last"`
	Users    []string     `json:"users"`
	Versions []string     `json:"versions"`
	Devices  []string     `json:"devices,omitempty"`
	Recent   []CrashOccur `json:"recent,omitempty"`
	// Who had it: one row per user × device × OS × version, with its own count, so the
	// admin page can filter by user / device / version and count only what matches.
	// Groups from before this existed start from their Recent list.
	Who  []CrashWho `json:"who,omitempty"`
	Text string     `json:"text,omitempty"` // the latest report, readable
}

type CrashWho struct {
	User    string `json:"user"`
	Device  string `json:"device,omitempty"`
	OS      string `json:"os,omitempty"`
	Version string `json:"version,omitempty"`
	Count   int    `json:"count"`
	Last    int64  `json:"last"`
}

// tally counts one occurrence in g.Who.
func (g *CrashGroup) tally(o CrashOccur) {
	for i := range g.Who {
		w := &g.Who[i]
		if w.User == o.User && w.Device == o.Device && w.OS == o.OS && w.Version == o.Version {
			w.Count++
			w.Last = max(w.Last, o.Time)
			return
		}
	}
	g.Who = append(g.Who, CrashWho{User: o.User, Device: o.Device, OS: o.OS, Version: o.Version, Count: 1, Last: o.Time})
	if len(g.Who) > crashMaxWho { // the one not seen for the longest goes
		old := 0
		for i, w := range g.Who {
			if w.Last < g.Who[old].Last {
				old = i
			}
		}
		g.Who = slices.Delete(g.Who, old, old+1)
	}
}

// ensureWho: a group saved before Who existed gets it from the occurrences it kept.
func (g *CrashGroup) ensureWho() {
	if g.Who != nil || len(g.Recent) == 0 {
		return
	}
	g.Who = []CrashWho{}
	for _, o := range g.Recent {
		g.tally(o)
	}
}

type Crashes struct {
	dir  string
	mu   sync.Mutex
	g    map[string]*CrashGroup
	rate map[string][]int64
}

func NewCrashes(dataDir string) *Crashes {
	c := &Crashes{dir: filepath.Join(dataDir, "crashes"), g: map[string]*CrashGroup{}, rate: map[string][]int64{}}
	ents, _ := os.ReadDir(c.dir)
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.dir, e.Name()))
		var g CrashGroup
		if err == nil && json.Unmarshal(b, &g) == nil && g.ID != "" {
			g.ensureWho()
			c.g[g.ID] = &g
		}
	}
	return c
}

func (c *Crashes) saveLocked(g *CrashGroup) {
	os.MkdirAll(c.dir, 0o700)
	b, _ := json.MarshalIndent(g, "", " ")
	p := filepath.Join(c.dir, g.ID+".json")
	if os.WriteFile(p+".tmp", b, 0o600) == nil {
		os.Rename(p+".tmp", p)
	}
}

func (c *Crashes) removeLocked(id string) {
	delete(c.g, id)
	os.Remove(filepath.Join(c.dir, id+".json"))
}

// allow: under the per-user hourly cap?
func (c *Crashes) allow(user string, now int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.rate[user][:0]
	for _, t := range c.rate[user] {
		if now-t < 3600 {
			l = append(l, t)
		}
	}
	if len(l) >= crashPerHour {
		c.rate[user] = l
		return false
	}
	c.rate[user] = append(l, now)
	return true
}

func addUnique(l []string, v string, max int) []string {
	if v == "" || slices.Contains(l, v) {
		return l
	}
	l = append(l, v)
	if len(l) > max {
		l = l[len(l)-max:]
	}
	return l
}

// Add files a report under its group (made if new); returns the group id.
func (c *Crashes) Add(kind, platform, title, where, sig, text string, o CrashOccur) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + platform + "\x00" + sig))
	id := hex.EncodeToString(sum[:6])
	if len(text) > crashMaxText {
		text = text[:crashMaxText] + "\n… (cut)"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	g := c.g[id]
	if g == nil {
		g = &CrashGroup{ID: id, Kind: kind, Platform: platform, First: o.Time, Users: []string{}, Versions: []string{}, Who: []CrashWho{}}
		c.g[id] = g
	}
	g.ensureWho()
	g.tally(o)
	g.Count++
	g.Title, g.Where, g.Text = title, where, text
	if o.Time > g.Last {
		g.Last = o.Time
	}
	if o.Time < g.First {
		g.First = o.Time
	}
	g.Users = addUnique(g.Users, o.User, 50)
	g.Versions = addUnique(g.Versions, o.Version, 20)
	g.Devices = addUnique(g.Devices, o.Device, 20)
	g.Recent = append(g.Recent, o)
	if len(g.Recent) > crashMaxRecent {
		g.Recent = g.Recent[len(g.Recent)-crashMaxRecent:]
	}
	c.saveLocked(g)
	// too many: drop the ones not seen for the longest
	if len(c.g) > crashMaxGroups {
		all := make([]*CrashGroup, 0, len(c.g))
		for _, x := range c.g {
			all = append(all, x)
		}
		sort.Slice(all, func(i, j int) bool { return all[i].Last < all[j].Last })
		for _, x := range all[:len(all)-crashMaxGroups] {
			c.removeLocked(x.ID)
		}
	}
	return id
}

func (c *Crashes) List() []CrashGroup {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]CrashGroup, 0, len(c.g))
	for _, g := range c.g {
		x := *g
		x.Text, x.Recent = "", nil
		x.Who = slices.Clone(g.Who) // Add changes counts in place
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last > out[j].Last })
	return out
}

func (c *Crashes) Get(id string) (CrashGroup, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.g[id]
	if !ok {
		return CrashGroup{}, false
	}
	x := *g
	x.Who, x.Recent = slices.Clone(g.Who), slices.Clone(g.Recent)
	return x, true
}

func (c *Crashes) Delete(id string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if id == "" {
		n := len(c.g)
		for k := range c.g {
			c.removeLocked(k)
		}
		return n
	}
	if _, ok := c.g[id]; !ok {
		return 0
	}
	c.removeLocked(id)
	return 1
}

// ---------------------------------------------------------------- the report

type crashIn struct {
	Kind     string `json:"kind"` // native | java | anr | dart
	Time     int64  `json:"time"` // ms or s
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Device   string `json:"device"`
	OS       string `json:"os"`
	Title    string `json:"title"`   // dart: the error's first line
	Text     string `json:"text"`    // dart: error + stack; java: the stack; anr/native: Android's description
	TraceGz  string `json:"traceGz"` // base64(gzip(…)): the tombstone (native) or the ANR dump (text)
	Extra    string `json:"extra"`   // anything else worth keeping (memory, importance…)
}

var reHexNum = regexp.MustCompile(`0x[0-9a-fA-F]+|\b[0-9a-f]{8,}\b|\d+`)

// norm: a stack line without its addresses and numbers, for grouping
func norm(s string) string { return strings.TrimSpace(reHexNum.ReplaceAllString(s, "#")) }

func gunzipB64(s string, max int64) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	b, err := io.ReadAll(io.LimitReader(zr, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("too big")
	}
	return b, nil
}

func crashLine(s string, n int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "") + "…"
	}
	return s
}

func (s *Server) handleCrashReport(w http.ResponseWriter, r *http.Request) {
	var in crashIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, crashMaxBody)).Decode(&in); err != nil {
		httpErr(w, 400, "bad request")
		return
	}
	user := userOf(r)
	now := time.Now().Unix()
	if !s.crashes.allow(user, now) {
		httpErr(w, 429, "too many crash reports")
		return
	}
	t := in.Time
	if t > 1e12 {
		t /= 1000
	}
	if t <= 0 || t > now+600 {
		t = now
	}
	plat := crashLine(in.Platform, 20)
	if plat == "" {
		plat = "app"
	}
	o := CrashOccur{Time: t, User: user, Version: crashLine(in.Version, 40), Platform: plat, Device: crashLine(in.Device, 80), OS: crashLine(in.OS, 80)}

	var title, where, sig string
	var body strings.Builder
	fmt.Fprintf(&body, "Delos %s on %s — %s (%s)\nUser %s · %s\n\n", o.Version, plat, o.Device, o.OS, user, time.Unix(t, 0).UTC().Format("2006-01-02 15:04:05 UTC"))
	if in.Extra != "" {
		fmt.Fprintf(&body, "%s\n\n", strings.TrimSpace(in.Extra))
	}
	var trace []byte
	if in.TraceGz != "" {
		b, err := gunzipB64(in.TraceGz, 32<<20)
		if err != nil {
			httpErr(w, 400, "bad trace")
			return
		}
		trace = b
	}
	kind := in.Kind
	switch kind {
	case "native":
		if len(trace) > 0 {
			ts, err := decodeTombstone(trace)
			if err == nil {
				title, where, sig = ts.title(), ts.where(), ts.signature()
				body.WriteString(ts.text())
				break
			}
			fmt.Fprintf(&body, "(the tombstone couldn't be read: %v)\n", err)
		}
		title = "Native crash"
		if d := crashLine(in.Text, 200); d != "" {
			title += ": " + d
		}
		sig = "native:" + norm(in.Text)
		body.WriteString(in.Text + "\n(no backtrace — Android 12 or newer sends one)\n")
	case "anr":
		title = "App not responding"
		if d := crashLine(in.Text, 160); d != "" {
			title += ": " + d
		}
		txt := string(trace)
		where, sig = anrTop(txt)
		body.WriteString(in.Text + "\n\n" + txt)
	case "java", "dart":
		title = crashLine(in.Title, 200)
		if title == "" {
			title = crashLine(in.Text, 200)
		}
		lines := strings.Split(in.Text, "\n")
		var top []string
		for _, l := range lines[1:] {
			if l = strings.TrimSpace(l); l != "" && len(top) < 6 {
				top = append(top, norm(l))
				if where == "" {
					where = crashLine(l, 160)
				}
			}
		}
		// the error's own words vary (paths, numbers); its type and where it came from don't
		head := title
		if i := strings.IndexAny(head, ":("); i > 0 {
			head = head[:i]
		}
		sig = norm(head) + "\n" + strings.Join(top, "\n")
		body.WriteString(in.Text)
	default:
		httpErr(w, 400, "unknown kind")
		return
	}
	if title == "" {
		title = kind + " crash"
	}
	id := s.crashes.Add(kind, plat, title, where, sig, body.String(), o)
	if g, ok := s.crashes.Get(id); ok && g.Count == 1 { // a crash not seen before
		s.discord.Notify("crash", map[string]string{"title": title, "platform": plat, "version": o.Version}, nil)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "id": id})
}

// anrTop: the main thread's first frames from an ANR dump
func anrTop(t string) (where, sig string) {
	i := strings.Index(t, "\"main\"")
	if i < 0 {
		return "", "anr:" + norm(crashLine(t, 200))
	}
	var top []string
	for _, l := range strings.Split(t[i:], "\n")[1:] {
		l = strings.TrimSpace(l)
		if l == "" {
			break
		}
		if strings.HasPrefix(l, "at ") || strings.HasPrefix(l, "native: ") || strings.HasPrefix(l, "#") {
			if where == "" {
				where = crashLine(l, 160)
			}
			if len(top) < 6 {
				top = append(top, norm(l))
			}
		}
	}
	return where, "anr:" + strings.Join(top, "\n")
}

// ---------------------------------------------------------------- admin

func (s *Server) crashRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/crash", s.auth(s.handleCrashReport))
	mux.HandleFunc("GET /api/admin/crashes", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"groups": s.crashes.List()})
	}))
	mux.HandleFunc("GET /api/admin/crashes/{id}", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		g, ok := s.crashes.Get(r.PathValue("id"))
		if !ok {
			httpErr(w, 404, "no such report")
			return
		}
		if r.URL.Query().Get("download") != "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="delos-crash-%s.txt"`, g.ID))
			io.WriteString(w, g.Text)
			return
		}
		writeJSON(w, 200, g)
	}))
	mux.HandleFunc("DELETE /api/admin/crashes/{id}", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "deleted": s.crashes.Delete(r.PathValue("id"))})
	}))
	mux.HandleFunc("DELETE /api/admin/crashes", s.adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "deleted": s.crashes.Delete("")})
	}))
}
