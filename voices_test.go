package main

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A voice-like sound (a fundamental with harmonics) at 120 Hz reads as a man's, 220 Hz a woman's.
func TestPitch(t *testing.T) {
	tone := func(f0 float64, secs float64) []int16 {
		n := int(secs * pitchRate)
		x := make([]int16, n)
		for i := range x {
			tt := float64(i) / pitchRate
			v := 0.0
			for h := 1; h <= 6; h++ {
				v += math.Sin(2*math.Pi*f0*float64(h)*tt) / float64(h)
			}
			x[i] = int16(v * 6000)
		}
		return x
	}
	for _, c := range []struct {
		f0   float64
		want string
	}{{110, "m"}, {125, "m"}, {210, "f"}, {240, "f"}} {
		p := pitchOf(tone(c.f0, 1.5))
		if math.Abs(p-c.f0) > c.f0*0.06 || genderOf(p) != c.want {
			t.Errorf("%v Hz: heard %.1f (%s)", c.f0, p, genderOf(p))
		}
	}
	if pitchOf(make([]int16, 8000)) != 0 {
		t.Error("silence has no pitch")
	}
}

func TestHints(t *testing.T) {
	got := withHints([]string{"Hi", "", "Bye"}, []string{"S1·m", "S2·f", ""})
	if got[0] != "«S1·m» Hi" || got[1] != "" || got[2] != "Bye" {
		t.Fatal(got)
	}
	if strings.TrimSpace(hintRe.ReplaceAllString("[TH] «S1·m» สวัสดี «ฝรั่งเศส»", " ")) != "[TH] สวัสดี «ฝรั่งเศส»" {
		t.Fatal("not taken off")
	}
	v := &pcVoicesResult{}
	v.Segments = append(v.Segments, struct {
		Start, End float64
		Speaker    string
	}{0, 2, "A"}, struct {
		Start, End float64
		Speaker    string
	}{1.8, 5, "B"})
	if v.speakerAt(1.5, 4) != "B" || v.speakerAt(0.2, 1.9) != "A" {
		t.Fatal("overlap")
	}
}

// A long film whose subtitles end early (end credits after the last line): reading stops at the
// last line instead of waiting on ffmpeg for ever.
func TestCuePitchStopsEarly(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	film := filepath.Join(dir, "long.mkv")
	if out, err := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=120:duration=1200",
		"-c:a", "libopus", "-b:a", "24k", film).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	s := &Server{cfg: Config{FFmpeg: ff}}
	done := make(chan error, 1)
	go func() {
		_, err := s.cuePitch(context.Background(), film, 0, []subCue{{Start: 1, End: 2}, {Start: 3, End: 4}})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("still waiting on ffmpeg")
	}
}
