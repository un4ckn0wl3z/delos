package main

import "testing"

func TestSplashPool(t *testing.T) {
	li := newLibIndex(Library{ID: "films", Type: LibMovies})
	li.Items["a.mkv"] = &Item{Path: "films/a.mkv", MovieID: 1}
	li.Items["b.mkv"] = &Item{Path: "films/b.mkv", MovieID: 2}
	li.Items["s/e1.mkv"] = &Item{Path: "films/s/e1.mkv", Show: "x"}
	li.Movies[1] = &MovieMeta{ID: 1, Title: "Alien", Backdrop: "https://image.tmdb.org/t/p/w1280/a.jpg", Tagline: "t"}
	li.Movies[2] = &MovieMeta{ID: 2, Title: "No picture"}
	li.Movies[3] = &MovieMeta{ID: 3, Title: "Not in the library", Backdrop: "x"}
	li.Shows["x"] = &ShowMeta{Key: "x", TMDBID: 9, Title: "A series", Backdrop: "y"}
	ix := &Indexer{libs: map[string]*LibIndex{"films": li}}
	got := map[string]splashPick{}
	for _, p := range ix.splashPool("films") {
		got[p.id()] = p
	}
	if len(got) != 2 || got["m:films:1"].Title != "Alien" || got["m:films:1"].Tagline != "t" || got["s:films:x"].tmdb != 9 {
		t.Fatalf("%+v", got)
	}
}
