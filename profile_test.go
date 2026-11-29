package main

import "testing"

func TestWatchlists(t *testing.T) {
	dir := t.TempDir()
	w := NewWatchlists(dir)
	w.Set("ann", WatchItem{Lib: "films", Movie: 7}, true)
	w.Set("ann", WatchItem{Lib: "tv", Show: "the-office"}, true)
	w.Set("ann", WatchItem{Lib: "films", Movie: 7}, true) // again: moves to the top, no duplicate
	l := w.List("ann")
	if len(l) != 2 || l[0].Movie != 7 || l[1].Show != "the-office" {
		t.Fatalf("list: %+v", l)
	}
	w.Set("ann", WatchItem{Lib: "tv", Show: "the-office"}, false)
	if l := NewWatchlists(dir).List("ann"); len(l) != 1 || l[0].key() != "films/m/7" {
		t.Fatalf("after remove, reloaded: %+v", l)
	}
	w.Delete("ann")
	if len(NewWatchlists(dir).List("ann")) != 0 {
		t.Fatal("deleted user keeps a watchlist")
	}
}
