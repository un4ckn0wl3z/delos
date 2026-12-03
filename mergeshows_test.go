package main

import "testing"

func TestMergeShows(t *testing.T) {
	li := &LibIndex{
		Items: map[string]*Item{
			"a/S01E01.mkv": {Show: "cyberpunk edgerunners", Season: 1, Episode: 1},
			"a/S01E02.mkv": {Show: "cyberpunk edgerunners", Season: 1, Episode: 2},
			"b/S02E01.mkv": {Show: "cyberpunk edgerunners 2", Season: 2, Episode: 1},
			"c/S01E01.mkv": {Show: "the rules (2026)", Season: 1, Episode: 1},
		},
		Shows: map[string]*ShowMeta{
			"cyberpunk edgerunners":   {Key: "cyberpunk edgerunners", TMDBID: 105248, Title: "Cyberpunk: Edgerunners"},
			"cyberpunk edgerunners 2": {Key: "cyberpunk edgerunners 2", TMDBID: 105248, Title: "Cyberpunk: Edgerunners"},
			"the rules (2026)":        {Key: "the rules (2026)", TMDBID: 330613},
		},
	}
	mergeShows(li)
	for p, it := range li.Items {
		want := "cyberpunk edgerunners"
		if p[0] == 'c' {
			want = "the rules (2026)"
		}
		if it.Show != want {
			t.Errorf("%s: show %q, want %q", p, it.Show, want)
		}
	}
	if len(li.Shows) != 2 || li.Shows["cyberpunk edgerunners"] == nil || li.Shows["cyberpunk edgerunners 2"] != nil {
		t.Errorf("shows after merge: %v", li.Shows)
	}
	// unmatched shows (no TMDB id) never merge
	li2 := &LibIndex{
		Items: map[string]*Item{"x": {Show: "a"}, "y": {Show: "b"}},
		Shows: map[string]*ShowMeta{"a": {Key: "a"}, "b": {Key: "b"}},
	}
	mergeShows(li2)
	if li2.Items["x"].Show != "a" || li2.Items["y"].Show != "b" || len(li2.Shows) != 2 {
		t.Errorf("unmatched shows merged: %v", li2.Items)
	}
}
