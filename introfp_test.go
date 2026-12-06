package main

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os/exec"
	"path/filepath"
	"testing"
)

// synthetic sound: a "melody" of tones changing every quarter second
func melody(seed int64, secs float64) []float64 {
	r := rand.New(rand.NewSource(seed))
	n := int(secs * fpRate)
	out := make([]float64, n)
	note := 0
	var f1, f2 float64
	for i := 0; i < n; i++ {
		if i/(fpRate/4) != note || i == 0 {
			note = i / (fpRate / 4)
			f1 = 200 + r.Float64()*1600
			f2 = 200 + r.Float64()*1600
		}
		t := float64(i) / fpRate
		// tones over a bed of noise (seeded: the same in every copy of this sound), like real music
		out[i] = 0.4*math.Sin(2*math.Pi*f1*t) + 0.25*math.Sin(2*math.Pi*f2*t) + 0.35*r.NormFloat64()
	}
	return out
}

func episode(seed int64, introAt float64, theme []float64, total float64) []int16 {
	body := melody(seed, total)
	at := int(introAt * fpRate)
	copy(body[at:], theme)
	r := rand.New(rand.NewSource(seed + 99))
	gain := 0.8 + 0.4*r.Float64()
	pcm := make([]int16, len(body))
	for i, v := range body {
		pcm[i] = int16((v*gain + 0.02*r.NormFloat64()) * 9000) // another encode: louder or quieter, a little noise
	}
	return pcm
}

func TestFingerprintFindsSharedTheme(t *testing.T) {
	theme := melody(7, 60)
	a := fingerprint(episode(1, 95, theme, 300))
	b := fingerprint(episode(2, 30, theme, 300))
	sp, ok := fpMatch(a, b, steps(15), steps(200))
	if !ok {
		t.Fatal("no match")
	}
	as, ae := float64(sp.A0)*fpSec, float64(sp.A1)*fpSec
	bs, be := float64(sp.B0)*fpSec, float64(sp.B1)*fpSec
	t.Logf("a %.2f–%.2f  b %.2f–%.2f  ber %.3f", as, ae, bs, be, sp.BER)
	near := func(got, want float64) bool { return math.Abs(got-want) < 1.0 }
	if !near(as, 95) || !near(ae, 155) || !near(bs, 30) || !near(be, 90) {
		t.Fatalf("off: a %.2f–%.2f (want 95–155), b %.2f–%.2f (want 30–90)", as, ae, bs, be)
	}
	// two episodes with nothing in common: nothing found
	c := fingerprint(episode(3, 0, nil, 300))
	d := fingerprint(episode(4, 0, nil, 300))
	if sp, ok := fpMatch(c, d, steps(15), 0); ok {
		t.Fatalf("found something in unrelated sound: %+v", sp)
	}
}

// From real files: ffmpeg decodes three episodes (different codecs, the theme at a different
// place in each); each pair agrees on where the shared theme is.
func TestIntroFromFiles(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	s := &Server{cfg: Config{FFmpeg: ff}}
	type ep struct {
		cold  int
		codec []string
	}
	eps := []ep{{0, []string{"-c:a", "aac"}}, {30, []string{"-c:a", "libopus", "-b:a", "64k"}}, {70, []string{"-c:a", "ac3"}}}
	var got []*introEp
	for i, e := range eps {
		f := filepath.Join(dir, fmt.Sprintf("e%d.mka", i))
		body := 200 - e.cold - 40
		var in []string
		fc := ""
		k := 0
		if e.cold > 0 {
			in = append(in, "-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=d=%d:c=brown:seed=%d:a=0.3", e.cold, i+1))
			fc, k = "[0]", 1
		}
		in = append(in, "-f", "lavfi", "-i", "anoisesrc=d=40:c=pink:seed=4242:a=0.5",
			"-f", "lavfi", "-i", fmt.Sprintf("anoisesrc=d=%d:c=white:seed=%d:a=0.2", body, 50+i))
		fc += fmt.Sprintf("[%d][%d]concat=n=%d:v=0:a=1[a]", k, k+1, k+2)
		args := append([]string{"-loglevel", "error", "-y"}, in...)
		args = append(args, "-filter_complex", fc, "-map", "[a]")
		args = append(append(args, e.codec...), f)
		if out, err := exec.Command(ff, args...).CombinedOutput(); err != nil {
			t.Skipf("ffmpeg can't make the test file: %v %s", err, out)
		}
		pcm, err := s.introPCM(context.Background(), f, introHead, false)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, &introEp{head: fingerprint(pcm)})
	}
	for i := 0; i < len(got); i++ {
		for k := i + 1; k < len(got); k++ {
			s.introPair(got[i], got[k])
		}
	}
	for i, e := range got {
		if len(e.intros) != 2 {
			t.Fatalf("episode %d: %d matches, want 2", i, len(e.intros))
		}
		for _, sp := range e.intros {
			st, en := float64(sp.A0)*fpSec, float64(sp.A1)*fpSec
			if math.Abs(st-float64(eps[i].cold)) > 1 || math.Abs(en-float64(eps[i].cold+40)) > 1 {
				t.Errorf("episode %d: theme found at %.1f–%.1f, want %d–%d", i, st, en, eps[i].cold, eps[i].cold+40)
			}
		}
	}
}
