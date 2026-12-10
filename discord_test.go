package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testHook = "https://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz0123456789ABCD"

func TestCleanDiscord(t *testing.T) {
	h, e, err := cleanDiscord([]DiscordHook{{Name: " films ", URL: testHook}},
		map[string]DiscordEvent{"added": {On: true, Hook: "Films", Mention: "<@&123456789012345678>", Text: " {count} new "}})
	if err != nil || h[0].Name != "films" || e["added"].Text != "{count} new" {
		t.Fatal(h, e, err)
	}
	for _, c := range []struct {
		h []DiscordHook
		e map[string]DiscordEvent
	}{
		{[]DiscordHook{{Name: "x", URL: "https://example.com/hook"}}, nil},
		{[]DiscordHook{{Name: "x", URL: testHook}, {Name: "X", URL: testHook}}, nil},
		{[]DiscordHook{{Name: "x", URL: testHook}}, map[string]DiscordEvent{"nope": {}}},
		{[]DiscordHook{{Name: "x", URL: testHook}}, map[string]DiscordEvent{"party": {On: true, Hook: "y"}}},
		{[]DiscordHook{{Name: "x", URL: testHook}}, map[string]DiscordEvent{"party": {On: true, Hook: "x", Mention: "@someone"}}},
	} {
		if _, _, err := cleanDiscord(c.h, c.e); err == nil {
			t.Errorf("accepted %+v %+v", c.h, c.e)
		}
	}
	if got := fillText("🎉 {user} — {what} {unknown}", map[string]string{"user": "sun", "what": "Dune"}); got != "🎉 sun — Dune {unknown}" {
		t.Error(got)
	}
}

// A post: the event's text with its values, only the chosen mention pings, Discord's
// "too many" answer is waited out, and an event that's off posts nothing.
func TestDiscordNotify(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	n := 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		n++
		if n == 1 {
			w.WriteHeader(429)
			io.WriteString(w, `{"retry_after":0.2}`)
			return
		}
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		got = append(got, m)
		w.WriteHeader(204)
	}))
	defer fake.Close()
	dir := t.TempDir()
	s := &Server{cfg: Config{DataDir: dir}, settings: NewSettingsStore(dir)}
	set := s.settings.Get()
	set.DiscordHooks = []DiscordHook{{Name: "films", URL: fake.URL}}
	set.DiscordEvents = map[string]DiscordEvent{
		"request": {On: true, Hook: "films", Mention: "<@&123456789012345678>"},
		"party":   {On: false, Hook: "films"},
		"crash":   {On: true, Hook: "films", Text: "crash: {title} @everyone"},
	}
	s.settings.Set(set)
	d := &Discord{s: s, q: make(chan discordMsg, 10), client: fake.Client()}
	go d.sendLoop()
	d.Notify("request", map[string]string{"user": "sun", "title": "Dune @everyone", "year": "2021"}, nil)
	d.Notify("party", map[string]string{"user": "sun"}, nil)
	d.Notify("crash", map[string]string{"title": "boom"}, nil)
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		k := len(got)
		mu.Unlock()
		if k >= 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("%d posts: %v", len(got), got)
	}
	c0 := got[0]["content"].(string)
	if !strings.HasPrefix(c0, "<@&123456789012345678> 🙋 **sun** asked for **Dune @everyone** (2021)") {
		t.Error(c0)
	}
	if am, _ := json.Marshal(got[0]["allowed_mentions"]); string(am) != `{"roles":["123456789012345678"]}` {
		t.Error("request mentions:", string(am))
	}
	if got[1]["content"] != "crash: boom @everyone" {
		t.Error(got[1]["content"])
	}
	if am, _ := json.Marshal(got[1]["allowed_mentions"]); string(am) != `{"parse":[]}` {
		t.Error("crash pings:", string(am))
	}
}

// New files gathered into one post: films one by one with their poster, a series' episodes
// together; someone's own library stays out unless the admin picks it.
func TestDiscordAdded(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		w.WriteHeader(204)
	}))
	defer fake.Close()
	dir := t.TempDir()
	ls, _, err := NewLibraryStore(dir, dir, map[string]bool{".mkv": true})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: Config{DataDir: dir}, settings: NewSettingsStore(dir), libs: ls}
	main, _ := s.libs.Get("main")
	li := newLibIndex(main)
	li.Movies[438631] = &MovieMeta{Title: "Dune", Year: 2021, Poster: tmdbImg + "w342/dune.jpg", Overview: "A noble family…"}
	li.Shows["the bear"] = &ShowMeta{Title: "The Bear", Poster: "api/img/ext/x.jpg"}
	add := func(it Item) { it.Path = main.ID + "/" + it.Name; li.Items[it.Name] = &it }
	add(Item{Name: "Dune.2021.mkv", MovieID: 438631})
	add(Item{Name: "The.Bear.S03E01.mkv", Show: "the bear", Season: 3, Episode: 1, EpisodeTitle: "Tomorrow"})
	add(Item{Name: "The.Bear.S03E02.mkv", Show: "the bear", Season: 3, Episode: 2})
	s.index = &Indexer{s: s, libs: map[string]*LibIndex{main.ID: li}}
	set := s.settings.Get()
	set.DiscordURL = "https://media.example.org/"
	set.DiscordHooks = []DiscordHook{{Name: "films", URL: fake.URL}}
	set.DiscordEvents = map[string]DiscordEvent{"added": {On: true, Hook: "films"}}
	s.settings.Set(set)
	d := &Discord{s: s, q: make(chan discordMsg, 10), client: fake.Client(), added: map[string]map[string]bool{}}
	s.discord = d
	go d.sendLoop()

	d.Added(main.ID, []string{main.ID + "/Dune.2021.mkv", main.ID + "/The.Bear.S03E02.mkv"})
	d.Added(main.ID, []string{main.ID + "/The.Bear.S03E01.mkv"}) // a later scan: same post
	d.mu.Lock()
	batch := d.added
	d.added = map[string]map[string]bool{}
	d.mu.Unlock()
	d.postAdded(batch)
	for i := 0; i < 100; i++ {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("%d posts", len(got))
	}
	if c := got[0]["content"].(string); c != "🎬 New on media.example.org: Dune (2021), The Bear" {
		t.Error(c)
	}
	em := got[0]["embeds"].([]any)
	dune, bear := em[0].(map[string]any), em[1].(map[string]any)
	if dune["url"] != "https://media.example.org/#/open/"+main.ID+"/Dune.2021.mkv" || dune["thumbnail"].(map[string]any)["url"] != tmdbImg+"w342/dune.jpg" {
		t.Errorf("film: %v", dune)
	}
	if _, has := bear["thumbnail"]; has {
		t.Error("a picture only the server has (it needs a sign-in) was sent to Discord")
	}
	f := bear["fields"].([]any)[0].(map[string]any)
	if f["name"] != "2 new episodes" || f["value"] != "S03E01 · Tomorrow\nS03E02" {
		t.Errorf("episodes: %v", f)
	}

	// someone's own library: not posted unless picked
	own, err := s.libs.Add("Mine", LibMovies, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.libs.SetOwner(own.ID, "sun", false)
	d.Added(own.ID, []string{own.ID + "/x.mkv"})
	d.mu.Lock()
	if len(d.added) != 0 {
		t.Error("a personal library was queued")
	}
	d.mu.Unlock()
}

func TestDiscordMusic(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		w.WriteHeader(204)
	}))
	defer fake.Close()
	dir := t.TempDir()
	ls, _, err := NewLibraryStore(dir, dir, map[string]bool{".mkv": true})
	if err != nil {
		t.Fatal(err)
	}
	mdir := t.TempDir()
	lib, err := ls.Add("Music", LibMusic, mdir, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: Config{DataDir: dir}, settings: NewSettingsStore(dir), libs: ls}
	li := newLibIndex(lib)
	add := func(it Item) { it.Path = lib.ID + "/" + it.Name; li.Items[it.Name] = &it }
	add(Item{Name: "a/02.flac", Title: "Second", Artist: "Daft Punk", AlbumArtist: "Daft Punk", Album: "Discovery", Track: 2, Year: 2001, Dir: "a"})
	add(Item{Name: "a/01.flac", Title: "One More Time", Artist: "Daft Punk", AlbumArtist: "Daft Punk", Album: "Discovery", Track: 1, Dir: "a"})
	add(Item{Name: "b/x.mp3", Title: "Feat", Artist: "Guest", AlbumArtist: "Various", Album: "Mix", Track: 3, Dir: "b"})
	s.index = &Indexer{s: s, libs: map[string]*LibIndex{lib.ID: li}}
	set := s.settings.Get()
	set.DiscordURL = "https://media.example.org/"
	set.DiscordHooks = []DiscordHook{{Name: "music", URL: fake.URL}}
	set.DiscordEvents = map[string]DiscordEvent{"music": {On: true, Hook: "music"}}
	s.settings.Set(set)
	d := &Discord{s: s, q: make(chan discordMsg, 10), client: fake.Client(), added: map[string]map[string]bool{}, music: map[string]map[string]bool{}}
	s.discord = d
	go d.sendLoop()

	d.Added(lib.ID, []string{lib.ID + "/a/02.flac", lib.ID + "/b/x.mp3"})
	d.Added(lib.ID, []string{lib.ID + "/a/01.flac"})
	d.mu.Lock()
	if len(d.added) != 0 {
		t.Fatal("songs went with the films")
	}
	batch := d.music
	d.music = map[string]map[string]bool{}
	d.mu.Unlock()
	d.postMusic(batch)
	for i := 0; i < 100; i++ {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("%d posts", len(got))
	}
	if c := got[0]["content"].(string); c != "🎵 New music on media.example.org: Daft Punk — Discovery, Various — Mix" {
		t.Error(c)
	}
	em := got[0]["embeds"].([]any)
	disc := em[0].(map[string]any)
	if disc["title"] != "Discovery (2001)" || disc["url"] != "https://media.example.org/#/album/"+lib.ID+"/Daft%20Punk%01Discovery" {
		t.Errorf("album: %v", disc)
	}
	f := disc["fields"].([]any)[0].(map[string]any)
	if f["name"] != "2 new songs" || f["value"] != "1. One More Time\n2. Second" {
		t.Errorf("songs: %v", f)
	}
	if v := em[1].(map[string]any)["fields"].([]any)[0].(map[string]any)["value"]; v != "3. Feat — Guest" {
		t.Errorf("other artist: %v", v)
	}
}

func TestDiscordPendingSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	ls, _, err := NewLibraryStore(dir, dir, map[string]bool{".mkv": true})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: Config{DataDir: dir}, settings: NewSettingsStore(dir), libs: ls}
	set := s.settings.Get()
	set.DiscordEvents = map[string]DiscordEvent{"added": {On: true, Hook: "x"}}
	s.settings.Set(set)
	d := &Discord{s: s, added: map[string]map[string]bool{}, music: map[string]map[string]bool{}}
	d.Added("main", []string{"main/Mud.2012.mkv"})
	// a restart: a new Discord finds it waiting
	d2 := &Discord{s: s, added: map[string]map[string]bool{}, music: map[string]map[string]bool{}}
	d2.loadPending()
	if !d2.added["main"]["main/Mud.2012.mkv"] || d2.addedAt.IsZero() {
		t.Fatalf("lost on restart: %v", d2.added)
	}
	if p := d2.Pending(); p == nil || p["films"] != 1 {
		t.Fatalf("pending: %v", p)
	}
}
