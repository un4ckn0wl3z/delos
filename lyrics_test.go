package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestLrcHelpers(t *testing.T) {
	lrc := "[ar:Someone]\n[00:01.00]Hello\n[00:05.50][00:20.00]Again\n"
	if !lrcHasTimes(lrc) {
		t.Fatal("timed LRC not recognised")
	}
	if lrcHasTimes("just words\nmore words") {
		t.Fatal("plain text taken for LRC")
	}
	if got := lrcPlain(lrc); got != "Hello\nAgain" {
		t.Fatalf("plain = %q", got)
	}
}

func TestLrclibGetFallsBackToSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/get":
			http.NotFound(w, r)
		case "/api/search":
			json.NewEncoder(w).Encode([]map[string]any{
				{"plainLyrics": "far off", "syncedLyrics": "[00:01.00]far off", "duration": 300.0},
				{"plainLyrics": "plain only", "duration": 181.0},
				{"plainLyrics": "best", "syncedLyrics": "[00:01.00]best", "duration": 183.0},
			})
		}
	}))
	defer srv.Close()
	l, ok := lrclibGet(context.Background(), srv.URL, "Artist", "Song", "Album", 180)
	if !ok || l.Synced != "[00:01.00]best" || l.Source != "lrclib" {
		t.Fatalf("got %+v %v", l, ok)
	}
}

func TestLrclibSearchByHand(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Write([]byte(`[{"id":7,"trackName":"Song","artistName":"Band","albumName":"LP","duration":201,"syncedLyrics":"[00:01.00] hi","plainLyrics":"hi"},
			{"id":8,"trackName":"Empty","artistName":"Band"},
			{"id":9,"trackName":"Intro","artistName":"Band","instrumental":true}]`))
	}))
	defer srv.Close()
	res, err := lrclibSearch(context.Background(), srv.URL, "Song", "Band")
	if err != nil || len(res) != 2 || res[0].ID != 7 || res[0].Synced == "" || !res[1].Instrumental {
		t.Fatalf("results %+v %v", res, err)
	}
	if got.Get("track_name") != "Song" || got.Get("artist_name") != "Band" {
		t.Fatalf("query %v", got)
	}
	lrclibSearch(context.Background(), srv.URL, "", "Band")
	if got.Get("q") != "Band" || got.Get("track_name") != "" {
		t.Fatalf("artist only: %v", got)
	}
}
