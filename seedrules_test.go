package main

import (
	"strings"
	"testing"
	"time"
)

const gb = int64(1e9)

func bearbit() []SeedRule {
	return []SeedRule{{Tracker: "bearbit.org", Ratio: 1, Hours: 48, Sizes: []SeedSize{{UnderGB: 1, Hours: 12}, {UnderGB: 5, Hours: 24}}}}
}

func TestSeedRuleBearBit(t *testing.T) {
	set := ServerSettings{SeedRatio: 2, SeedHours: 100, SeedRules: bearbit()}
	hosts := []string{"tracker.bearbit.org"}
	for _, c := range []struct {
		size  int64
		hours float64
	}{{gb / 2, 12}, {gb - 1, 12}, {gb, 24}, {3 * gb, 24}, {5*gb - 1, 24}, {5 * gb, 48}, {80 * gb, 48}} {
		l := limitFor(set, 0, 0, hosts, c.size)
		if l.Hours != c.hours || l.Ratio != 1 || !strings.HasPrefix(l.From, "tracker bearbit.org") {
			t.Errorf("size %d: %+v, want %v h ratio 1", c.size, l, c.hours)
		}
	}
	// 1 GiB (1.07e9 bytes) is "1 GB or more" here: the longer time, never the shorter
	if l := limitFor(set, 0, 0, hosts, 1<<30); l.Hours != 24 {
		t.Error("1 GiB:", l.Hours)
	}
	// another tracker: the default
	if l := limitFor(set, 0, 0, []string{"other.example"}, gb); l.Ratio != 2 || l.Hours != 100 || l.From != "default" {
		t.Errorf("other tracker: %+v", l)
	}
	// own limit wins, field by field; -1/-1 = no limit
	if l := limitFor(set, 0, 72, hosts, gb/2); l.Ratio != 1 || l.Hours != 72 || l.From != "own" {
		t.Errorf("own hours: %+v", l)
	}
	if l := limitFor(set, -1, -1, hosts, gb/2); l.From != "none" || l.reached(50, 1e9) != "" {
		t.Errorf("no limit: %+v", l)
	}
	// whichever comes first, with a small margin past the limit
	l := limitFor(set, 0, 0, hosts, 3*gb) // 24 h or ratio 1
	if l.reached(1.0, 0) != "" || l.reached(1.02, 0) == "" {
		t.Error("ratio margin")
	}
	if l.reached(0.3, 24*3600) != "" || l.reached(0.3, 24*3600+16*60) == "" {
		t.Error("time margin")
	}
}

func TestCleanSeedRules(t *testing.T) {
	r, err := cleanSeedRules([]SeedRule{{Tracker: " https://Tracker.BearBit.org:2710/announce?passkey=x ", Ratio: 1, Sizes: []SeedSize{{1, 12}, {5, 24}}, Hours: 48}})
	if err != nil || r[0].Tracker != "tracker.bearbit.org" {
		t.Fatal(r, err)
	}
	for _, bad := range [][]SeedRule{
		{{Tracker: "nope", Ratio: 1}},
		{{Tracker: "a.org"}},
		{{Tracker: "a.org", Ratio: 1}, {Tracker: "A.org", Hours: 2}},
		{{Tracker: "a.org", Sizes: []SeedSize{{5, 24}, {1, 12}}}},
		{{Tracker: "a.org", Hours: 1, Action: "delete"}},
	} {
		if _, err := cleanSeedRules(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// Seeding time counts only while seeding; a long gap (Delos off) counts as a minute at most;
// the rule stops a torrent added outside Delos only when that's turned on.
func TestSeedPass(t *testing.T) {
	dir := t.TempDir()
	s := &Server{cfg: Config{DataDir: dir}, settings: NewSettingsStore(dir)}
	s.seeds = NewSeedBook(dir)
	d := &Downloads{s: s, jobs: map[string]*DownloadJob{}}
	set := s.settings.Get()
	set.SeedRules = bearbit()
	s.settings.Set(set)

	it := rtItem{Hash: "abc", Name: "Film", Size: gb / 2, Complete: true, Started: true, Active: true, Ratio: 0.2}
	noJob := func(rtItem) *DownloadJob { return nil }
	_, need := d.seedPass([]rtItem{it}, noJob)
	if len(need) != 1 || need[0] != "ABC" {
		t.Fatal("trackers not asked for:", need)
	}
	s.seeds.mu.Lock()
	tr := s.seeds.m["ABC"]
	tr.Trackers = []string{"tracker.bearbit.org"}
	tr.tick = time.Now().Unix() - 30 // looked 30 s ago
	s.seeds.mu.Unlock()
	d.seedPass([]rtItem{it}, noJob)
	if got := s.seeds.Get("abc").Seeded; got < 29 || got > 31 {
		t.Fatal("seeded", got)
	}
	// paused: not counted, and the next look starts afresh
	paused := it
	paused.Active = false
	d.seedPass([]rtItem{paused}, noJob)
	s.seeds.mu.Lock()
	tr.tick = 0
	tr.Seeded = 12*3600 + 20*60 // past 12 h (a torrent under 1 GB)
	s.seeds.mu.Unlock()
	stop, _ := d.seedPass([]rtItem{it}, noJob)
	if len(stop) != 0 {
		t.Fatal("stopped a torrent from outside with the rules off for those")
	}
	set.SeedOutside = true
	s.settings.Set(set)
	stop, _ = d.seedPass([]rtItem{it}, noJob)
	if len(stop) != 1 || stop[0].action != "stop" || !strings.Contains(stop[0].why, "seeded for") {
		t.Fatalf("%+v", stop)
	}
	if stop, _ = d.seedPass([]rtItem{it}, noJob); len(stop) != 0 {
		t.Fatal("stopped twice (started again by hand: keeps seeding)")
	}
	// a Delos download: its own limit, on the download
	j := &DownloadJob{ID: "j1", Kind: "torrent", SeedHours: -1, SeedRatio: 0.5}
	it2 := rtItem{Hash: "def", Size: 3 * gb, Complete: true, Started: true, Active: true, Ratio: 0.6, Tag: "smkv:j1"}
	s.seeds.mu.Lock()
	s.seeds.m["DEF"] = &seedTrack{Trackers: []string{"bearbit.org"}}
	s.seeds.mu.Unlock()
	stop, _ = d.seedPass([]rtItem{it2}, func(rtItem) *DownloadJob { return j })
	if len(stop) != 1 || stop[0].job != "j1" || j.AutoStopped == "" || j.Limit == nil || j.Limit.From != "own" {
		t.Fatalf("%+v %+v", stop, j)
	}
}
