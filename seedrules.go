package main

// Seeding rules for private trackers' hit-and-run: seed until a ratio or a number of hours,
// then stop (or remove the torrent, keeping the files) to save bandwidth.
//
//   - Hours count only the time a torrent is actually seeding (complete, started, not paused),
//     not the time since it finished: paused, rtorrent down or the server off don't count, so
//     a torrent never stops before the tracker has seen the time it wants.
//   - The limit: the torrent's own setting, else a rule for its tracker, else the server default.
//   - Torrents added straight into rtorrent / ruTorrent follow the rules too when the admin
//     turns that on (off by default, so torrents seeded on purpose don't stop all at once).

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// SeedRule: the limit for torrents of one tracker (Tracker matches the host and its subdomains).
// Hours can depend on the torrent's size, e.g. under 1 GB 12 h, under 5 GB 24 h, else 48 h.
type SeedRule struct {
	Tracker string     `json:"tracker"`
	Ratio   float64    `json:"ratio,omitempty"`  // 0: no ratio limit
	Hours   float64    `json:"hours,omitempty"`  // 0: no time limit (for sizes past the tiers)
	Sizes   []SeedSize `json:"sizes,omitempty"`  // smaller torrents: their own hours
	Action  string     `json:"action,omitempty"` // "" = the server's, "stop" | "remove"
}

// SeedSize: torrents under UnderGB (1 GB = 10⁹ bytes) seed Hours.
type SeedSize struct {
	UnderGB float64 `json:"underGB"`
	Hours   float64 `json:"hours"`
}

// hoursFor: the rule's hours for a torrent of this size. GB = 10⁹ bytes: smaller than the
// 2³⁰ some sites mean, so a torrent near a step takes the longer time, never the shorter.
func (r *SeedRule) hoursFor(size int64) float64 {
	for _, t := range r.Sizes {
		if float64(size) < t.UnderGB*1e9 {
			return t.Hours
		}
	}
	return r.Hours
}

// Safety margins: the tracker's count and ours never quite agree (announce intervals,
// rounding), so a limit is passed by a little before the torrent stops.
const (
	seedMarginSec   = 15 * 60
	seedMarginRatio = 0.01
)

var seedRuleHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// cleanSeedRules checks rules from the dashboard; trackers may be pasted as announce URLs.
func cleanSeedRules(in []SeedRule) ([]SeedRule, error) {
	if len(in) > 100 {
		return nil, fmt.Errorf("at most 100 tracker rules")
	}
	out := make([]SeedRule, 0, len(in))
	seen := map[string]bool{}
	for _, r := range in {
		h := strings.ToLower(strings.TrimSpace(r.Tracker))
		if u, err := url.Parse(h); err == nil && u.Host != "" {
			h = u.Hostname()
		}
		h = strings.TrimPrefix(strings.TrimSuffix(h, "."), "*.")
		if !seedRuleHost.MatchString(h) {
			return nil, fmt.Errorf("%q isn't a tracker address (like tracker.example.org)", r.Tracker)
		}
		if seen[h] {
			return nil, fmt.Errorf("two rules for %s", h)
		}
		seen[h] = true
		if r.Ratio < 0 || r.Ratio > 1000 || r.Hours < 0 || r.Hours > 24*365 {
			return nil, fmt.Errorf("%s: ratio 0–1000, hours 0–8760", h)
		}
		var sizes []SeedSize
		last := 0.0
		for _, t := range r.Sizes {
			if t.UnderGB <= last || t.UnderGB > 100000 || t.Hours <= 0 || t.Hours > 24*365 {
				return nil, fmt.Errorf("%s: sizes go up (under 1 GB, under 5 GB…), each with its hours", h)
			}
			last = t.UnderGB
			sizes = append(sizes, t)
		}
		if r.Ratio == 0 && r.Hours == 0 && len(sizes) == 0 {
			return nil, fmt.Errorf("%s: give a ratio, hours or both", h)
		}
		if r.Action != "" && r.Action != "stop" && r.Action != "remove" {
			return nil, fmt.Errorf(`%s: action is "stop" or "remove"`, h)
		}
		out = append(out, SeedRule{Tracker: h, Ratio: r.Ratio, Hours: r.Hours, Sizes: sizes, Action: r.Action})
	}
	return out, nil
}

// matchSeedRule: the first rule whose tracker is one of these hosts (or their parent domain).
func matchSeedRule(rules []SeedRule, hosts []string) *SeedRule {
	for i := range rules {
		for _, h := range hosts {
			if h == rules[i].Tracker || strings.HasSuffix(h, "."+rules[i].Tracker) {
				return &rules[i]
			}
		}
	}
	return nil
}

// seedLimit: what a torrent seeds to and why.
type seedLimit struct {
	Ratio  float64 `json:"ratio"` // 0: none
	Hours  float64 `json:"hours"` // 0: none
	Action string  `json:"action"`
	From   string  `json:"from"` // "own" | "tracker <host>" | "default" | "none"
}

// limitFor: own ratio/hours (0 = take the rule's / default, -1 = none; both -1 = never stop)
func limitFor(set ServerSettings, ownRatio, ownHours float64, hosts []string, size int64) seedLimit {
	l := seedLimit{Ratio: set.SeedRatio, Hours: set.SeedHours, Action: cmp.Or(set.SeedAction, "stop"), From: "default"}
	if r := matchSeedRule(set.SeedRules, hosts); r != nil {
		l.Ratio, l.Hours, l.From = r.Ratio, r.hoursFor(size), "tracker "+r.Tracker
		if r.Action != "" {
			l.Action = r.Action
		}
	}
	if ownRatio == -1 && ownHours == -1 {
		return seedLimit{Action: l.Action, From: "none"}
	}
	if ownRatio != 0 || ownHours != 0 {
		l.From = "own"
		if ownRatio != 0 {
			l.Ratio = ownRatio
		}
		if ownHours != 0 {
			l.Hours = ownHours
		}
	}
	l.Ratio, l.Hours = max(l.Ratio, 0), max(l.Hours, 0)
	if l.Ratio == 0 && l.Hours == 0 {
		l.From = "none"
	}
	return l
}

// reached: why the limit is met ("" = not yet)
func (l seedLimit) reached(ratio, seededSec float64) string {
	switch {
	case l.Ratio > 0 && ratio >= l.Ratio+seedMarginRatio:
		return fmt.Sprintf("ratio %.2f reached", ratio)
	case l.Hours > 0 && seededSec >= l.Hours*3600+seedMarginSec:
		return fmt.Sprintf("seeded for %s", fmtHours(l.Hours))
	}
	return ""
}

// ---------------------------------------------------------------- per-torrent record

type seedTrack struct {
	Name        string   `json:"name,omitempty"`
	Seeded      float64  `json:"seeded"`             // seconds actually seeding
	Trackers    []string `json:"trackers,omitempty"` // hosts
	Ratio       float64  `json:"ratio,omitempty"`    // own limit of a torrent not added through Delos (0 rule/default, -1 none)
	Hours       float64  `json:"hours,omitempty"`
	AutoStopped string   `json:"autoStopped,omitempty"`
	Seen        int64    `json:"seen"` // last time it was in rtorrent
	tick        int64    // last moment counted (not kept: time while Delos is off isn't counted)
	asked       int64    // when its trackers were last asked for
}

// SeedBook: every torrent's seeding time, trackers and own limit, by info hash.
type SeedBook struct {
	mu    sync.Mutex
	file  string
	m     map[string]*seedTrack
	dirty bool
	saved time.Time
}

func NewSeedBook(dataDir string) *SeedBook {
	b := &SeedBook{file: filepath.Join(dataDir, "seeding.json"), m: map[string]*seedTrack{}, saved: time.Now()}
	if raw, err := os.ReadFile(b.file); err == nil {
		json.Unmarshal(raw, &b.m)
	}
	if b.m == nil {
		b.m = map[string]*seedTrack{}
	}
	return b
}

func (b *SeedBook) saveLocked() {
	raw, err := json.Marshal(b.m)
	if err != nil {
		return
	}
	if os.WriteFile(b.file+".tmp", raw, 0o600) == nil {
		os.Rename(b.file+".tmp", b.file)
	}
	b.dirty, b.saved = false, time.Now()
}

func (b *SeedBook) flush() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.dirty {
		b.saveLocked()
	}
}

// Get: a copy of a torrent's record (zero when unknown).
func (b *SeedBook) Get(hash string) seedTrack {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.m[strings.ToUpper(hash)]; t != nil {
		return *t
	}
	return seedTrack{}
}

// SetOwn: a torrent's own limit (not one added through Delos); the new limit applies from now.
func (b *SeedBook) SetOwn(hash string, ratio, hours float64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := strings.ToUpper(hash)
	t := b.m[h]
	if t == nil {
		t = &seedTrack{Seen: time.Now().Unix()}
		b.m[h] = t
	}
	t.Ratio, t.Hours, t.AutoStopped = ratio, hours, ""
	b.saveLocked()
}

func (b *SeedBook) clearAuto(hash string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.m[strings.ToUpper(hash)]; t != nil && t.AutoStopped != "" {
		t.AutoStopped = ""
		b.dirty = true
	}
}

// seedDecision: a torrent whose limit was reached, and what to do with it.
type seedDecision struct {
	hash, why, action string
	job               string // the Delos download it belongs to ("" = added outside)
}

// seedPass counts seeding time for every torrent in rtorrent and returns the ones to stop.
// jobOf maps a torrent to its Delos download (own limit and its "auto-stopped" note); called
// with d.mu held. needTrackers: torrents whose trackers aren't known yet.
func (d *Downloads) seedPass(items []rtItem, jobOf func(rtItem) *DownloadJob) (stop []seedDecision, needTrackers []string) {
	b := d.s.seeds
	if b == nil {
		return nil, nil
	}
	set := d.s.settings.Get()
	now := time.Now().Unix()
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, it := range items {
		h := strings.ToUpper(it.Hash)
		if h == "" {
			continue
		}
		t := b.m[h]
		if t == nil {
			t = &seedTrack{}
			b.m[h] = t
			b.dirty = true
		}
		t.Name, t.Seen = it.Name, now
		seeding := it.Status() == "seeding"
		if seeding {
			if t.tick > 0 {
				// between two looks; a long gap (Delos busy or stopped) counts as at most a minute
				t.Seeded += float64(min(now-t.tick, 60))
				b.dirty = true
			}
			t.tick = now
		} else {
			t.tick = 0
		}
		if t.Trackers == nil && now-t.asked > 600 && len(needTrackers) < 5 {
			t.asked = now // one ask at a time (learnTrackers)
			needTrackers = append(needTrackers, h)
		}
		j := jobOf(it)
		if j != nil {
			l := limitFor(set, j.SeedRatio, j.SeedHours, t.Trackers, it.Size)
			j.Seeded, j.Limit = t.Seeded, &l
		}
		if !seeding || (j == nil && !set.SeedOutside) {
			continue
		}
		if len(set.SeedRules) > 0 && t.Trackers == nil {
			continue // its tracker's rule may apply: wait until its trackers are known
		}
		ownR, ownH, auto := t.Ratio, t.Hours, t.AutoStopped
		if j != nil {
			ownR, ownH, auto = j.SeedRatio, j.SeedHours, j.AutoStopped
		}
		if auto != "" {
			continue // stopped by the rule once; started again by hand, it keeps seeding
		}
		l := limitFor(set, ownR, ownH, t.Trackers, it.Size)
		if why := l.reached(it.Ratio, t.Seeded); why != "" {
			dec := seedDecision{hash: h, why: why, action: l.Action}
			if j != nil {
				j.AutoStopped, dec.job = why, j.ID
			} else {
				t.AutoStopped = why
			}
			b.dirty = true
			stop = append(stop, dec)
		}
	}
	// forget torrents gone from rtorrent for a month
	for h, t := range b.m {
		if now-t.Seen > 30*24*3600 {
			delete(b.m, h)
			b.dirty = true
		}
	}
	if b.dirty && (len(stop) > 0 || time.Since(b.saved) > time.Minute) {
		b.saveLocked()
	}
	return stop, needTrackers
}

// learnTrackers asks rtorrent for a few torrents' trackers (once each; again later when it had none).
func (d *Downloads) learnTrackers(rt *RTorrent, hashes []string) {
	b := d.s.seeds
	for i, h := range hashes {
		if i >= 5 { // a few per look: a big rtorrent gets there over a minute or so
			break
		}
		trs, _, err := rt.Detail(h)
		b.mu.Lock()
		if t := b.m[h]; t != nil {
			t.asked = time.Now().Unix()
			if err == nil {
				hosts := []string{}
				for _, tr := range trs {
					if u, err := url.Parse(tr.URL); err == nil && u.Hostname() != "" {
						hosts = append(hosts, strings.ToLower(u.Hostname()))
					}
				}
				if len(hosts) > 0 || len(trs) == 0 { // DHT-only torrents: no trackers, nothing to wait for
					t.Trackers = hosts
					b.dirty = true
				}
			}
		}
		b.mu.Unlock()
	}
}

// torrentSeedInfo: for the dashboard — seeding time, the limit that applies and why.
func (s *Server) torrentSeedInfo(it rtItem, j *DownloadJob) map[string]any {
	t := s.seeds.Get(it.Hash)
	set := s.settings.Get()
	ownR, ownH, auto := t.Ratio, t.Hours, t.AutoStopped
	if j != nil {
		ownR, ownH, auto = j.SeedRatio, j.SeedHours, j.AutoStopped
	}
	l := limitFor(set, ownR, ownH, t.Trackers, it.Size)
	out := map[string]any{"seeded": t.Seeded, "limit": l, "ratio": ownR, "hours": ownH, "trackers": t.Trackers}
	if auto != "" {
		out["autoStopped"] = auto
	}
	if j == nil && !set.SeedOutside {
		out["off"] = true // added outside Delos and the rules don't cover those
	}
	return out
}

// seedSettings: the seeding default and rules for the dashboard.
func (s *Server) seedSettings() map[string]any {
	cur := s.settings.Get()
	rules := cur.SeedRules
	if rules == nil {
		rules = []SeedRule{}
	}
	return map[string]any{"ratio": cur.SeedRatio, "hours": cur.SeedHours, "action": cmp.Or(cur.SeedAction, "stop"),
		"rules": rules, "outside": cur.SeedOutside}
}

// POST /api/admin/torrents/{hash}/seed {ratio, hours}: one torrent's own limit
// (0 = its tracker's rule / the default, -1 = none; both -1 = seed without limit)
func (s *Server) handleAdminTorrentSeed(w http.ResponseWriter, r *http.Request) {
	hash := strings.ToUpper(r.PathValue("hash"))
	var b struct{ Ratio, Hours float64 }
	if !decodeJSON(w, r, &b) {
		return
	}
	if b.Ratio < -1 || b.Ratio > 1000 || b.Hours < -1 || b.Hours > 24*365 {
		httpErr(w, 400, "ratio 0–1000, hours 0–8760 (0 = default, -1 = no limit)")
		return
	}
	// a Delos download keeps its limit on the download (its owner sees and sets it there)
	s.dl.mu.Lock()
	var job *DownloadJob
	for _, j := range s.dl.jobs {
		if strings.EqualFold(j.Hash, hash) && j.Kind == "torrent" && j.TState != "removed" && j.State != JobFailed {
			job = j
		}
	}
	if job != nil {
		job.SeedRatio, job.SeedHours, job.AutoStopped = b.Ratio, b.Hours, ""
		s.dl.saveLocked()
	}
	s.dl.mu.Unlock()
	if job == nil {
		s.seeds.SetOwn(hash, b.Ratio, b.Hours)
	}
	s.dl.syncTorrents()
	writeJSON(w, 200, map[string]bool{"ok": true})
}
