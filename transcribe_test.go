package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSTTCues(t *testing.T) {
	words := func(start float64, txt string) []sttWord {
		var out []sttWord
		for i, w := range strings.Fields(txt) {
			out = append(out, sttWord{Start: start + float64(i)*0.3, End: start + float64(i)*0.3 + 0.25, Word: " " + w})
		}
		return out
	}
	long := "This is a long thing to say, and it goes on and on until it has to be cut into two lines or more."
	r := &sttResult{Segments: []sttSeg{
		{Start: 1, End: 3, Text: " Where have you been?", Words: words(1, "Where have you been?")},
		{Start: 4, End: 15, Text: long, Words: words(4, long)},
		{Start: 20, End: 22, Text: " Thank you.", NoSpeech: 0.1},
		{Start: 23, End: 25, Text: " Thank you."},
		{Start: 26, End: 28, Text: " Thank you."},
		{Start: 30, End: 32, Text: " la la", NoSpeech: 0.9, AvgLogP: -1.5},
		{Start: 40, End: 42, Text: "สวัสดีครับ"},
	}}
	cues := sttCues(r, 42)
	if cues[0].Text != "Where have you been?" || cues[0].Start != 1 {
		t.Fatalf("%+v", cues[0])
	}
	n := 0
	for _, c := range cues {
		for _, l := range strings.Split(c.Text, "\n") {
			if len([]rune(l)) > 60 {
				t.Fatalf("too long: %q", l)
			}
		}
		if strings.Contains(c.Text, "Thank you") {
			n++
		}
		if strings.Contains(c.Text, "la la") {
			t.Fatal("made-up words over music kept")
		}
		if c.End <= c.Start {
			t.Fatalf("%+v", c)
		}
	}
	if n != 2 {
		t.Fatalf("repeats: %d", n)
	}
	if last := cues[len(cues)-1]; last.Text != "สวัสดีครับ" {
		t.Fatalf("thai: %q", last.Text)
	}
	if langCode("english") != "en" || langCode("Japanese") != "ja" || langCode("th") != "th" {
		t.Fatal(langCode("english"), langCode("Japanese"))
	}
}

// How long a 429 says to wait.
func TestSTTWaitOf(t *testing.T) {
	h := http.Header{}
	for body, want := range map[string]time.Duration{
		`{"error":{"message":"Rate limit reached ... Please try again in 19m24s. Need more"}}`: 19*time.Minute + 24*time.Second,
		`Please try again in 2m3.5s.`: 2*time.Minute + 3500*time.Millisecond,
		`try again in 850ms`:          850 * time.Millisecond,
		`slow down`:                   0,
	} {
		if got := waitOf(h, body); got != want {
			t.Errorf("%q: %v, want %v", body, got, want)
		}
	}
	h.Set("Retry-After", "42")
	if got := waitOf(h, "try again in 5s"); got != 42*time.Second {
		t.Error("Retry-After first:", got)
	}
}

// Which sound track is listened to.
func TestSoundTrack(t *testing.T) {
	s := &Server{subtr: &subTr{store: openTrStore(t.TempDir())}}
	audio := []AudioInfo{{Index: 0, Language: "tha"}, {Index: 1, Language: "jpn", Default: true}, {Index: 2, Language: "eng"}}
	check := func(lang string, want int, why string) {
		t.Helper()
		if n, w := s.soundTrack("main/a.mkv", audio, lang); n != want || w != why {
			t.Errorf("%q: %d (%s), want %d (%s)", lang, n, w, want, why)
		}
	}
	check("en", 2, "its language")
	check("", 1, "the default")
	check("ko", 1, "the default")
	two := 0
	s.subtr.store.setSound("main/a.mkv", &two)
	check("en", 0, "picked")
	if n, w := s.soundTrack("main/b.mkv", audio[:1], "ja"); n != 0 || w != "the first" {
		t.Error(n, w)
	}
}

// The hints: the title and characters (English sound only), the sheet's names, the box's words.
func TestSTTHint(t *testing.T) {
	ix := &Indexer{libs: map[string]*LibIndex{"main": {
		Items:  map[string]*Item{"Broly.mkv": {MovieID: 7}},
		Movies: map[int]*MovieMeta{7: {Title: "Dragon Ball Super: Broly", Cast: []Person{{Name: "Masako Nozawa", Role: "Son Goku / Kakarot (voice)"}, {Name: "x", Role: "Vegeta"}}}},
	}}}
	s := &Server{index: ix, cfg: Config{DataDir: t.TempDir()}, subtr: &subTr{store: openTrStore(t.TempDir())}}
	s.subtr.sheets.load(s.cfg.DataDir)
	s.subtr.sheets.put(s.sheetKey("main/Broly.mkv"), charSheet{Text: "Broly — man — Saiyan\nVegeta — man — prince\nWho is the father: Paragus"})
	run := &trRun{hints: "Saiyan, Kamehameha"}
	if h := s.sttHint("main/Broly.mkv", "en", run); h != "Dragon Ball Super: Broly. Son Goku, Kakarot, Vegeta, Broly, Saiyan, Kamehameha." {
		t.Error(h)
	}
	if h := s.sttHint("main/Broly.mkv", "ja", run); h != "Saiyan, Kamehameha." {
		t.Error("ja:", h)
	}
	run.c.STTNoPrompt = true
	if h := s.sttHint("main/Broly.mkv", "en", run); h != "" {
		t.Error("off:", h)
	}
	// each part after the first: the end of the one before; and the hint said back is dropped
	r := &sttResult{Segments: []sttSeg{{Text: "Where is Kakarot?"}}}
	if p := partHint("Broly.", r, false); p != "Broly. Where is Kakarot?" {
		t.Error(p)
	}
	d := dropEchoes(&sttResult{Segments: []sttSeg{{Text: "Son Goku, Kakarot, Vegeta"}, {Text: "Run!"}}}, "Dragon Ball. Son Goku, Kakarot, Vegeta, Broly.")
	if len(d.Segments) != 1 || d.Segments[0].Text != "Run!" {
		t.Error(d.Segments)
	}
}
