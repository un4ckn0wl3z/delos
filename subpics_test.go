package main

import (
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The test films: PGS made by tools in /tmp/t/gen (made locally; skipped without them).
func TestPicCues(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	fp, _ := exec.LookPath("ffprobe")
	for _, f := range []string{os.Getenv("PGS_TEST"), os.Getenv("VOB_TEST")} {
		if f == "" {
			continue
		}
		cfg := Config{FFmpeg: ff, FFprobe: fp}
		s := &Server{cfg: cfg, media: NewMedia(&cfg)}
		st, _ := os.Stat(f)
		info, err := s.media.Probe(context.Background(), f, st)
		if err != nil {
			t.Fatal(err)
		}
		cues, err := s.picCues(context.Background(), f, info.Subs[0], info.Duration)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d cues", filepath.Base(f), len(cues))
		for i, c := range cues {
			t.Logf("  %.2f–%.2f %dx%d", c.Start, c.End, c.Img.Bounds().Dx(), c.Img.Bounds().Dy())
			out, _ := os.Create(filepath.Join(os.TempDir(), filepath.Base(f)+"-"+string(rune('0'+i))+".png"))
			png.Encode(out, c.Img)
			out.Close()
		}
		if len(cues) != 4 || cues[0].Start > 0.1 || cues[0].End < 1.9 || cues[0].End > 2.6 {
			t.Fatalf("%+v", cues)
		}
	}
}

// A .sup built by hand: one 4×2 subtitle shown at 1 s, cleared at 3 s.
func TestDecodePGS(t *testing.T) {
	seg := func(pts float64, typ byte, d []byte) []byte {
		b := []byte{'P', 'G', 0, 0, 0, 0, 0, 0, 0, 0, typ, byte(len(d) >> 8), byte(len(d))}
		p := uint32(pts * 90000)
		b[2], b[3], b[4], b[5] = byte(p>>24), byte(p>>16), byte(p>>8), byte(p)
		return append(b, d...)
	}
	pcs := func(n byte) []byte {
		d := []byte{0x07, 0x80, 0x04, 0x38, 0x10, 0, 1, 0x80, 0, 0, n}
		if n > 0 {
			d = append(d, 0, 0, 0, 0, 0, 100, 0, 200)
		}
		return d
	}
	// palette: 1 = white opaque, 2 = black opaque
	pds := []byte{0, 0, 1, 235, 128, 128, 255, 2, 16, 128, 128, 255}
	// rows: [1 1 1 1] [2 1 1 2]
	rle := []byte{0, 0x84, 1, 0, 0, 2, 1, 1, 2, 0, 0}
	ods := append([]byte{0, 0, 0, 0xC0, 0, 0, byte(len(rle) + 4), 0, 4, 0, 2}, rle...)
	var sup []byte
	sup = append(sup, seg(1, 0x16, pcs(1))...)
	sup = append(sup, seg(1, 0x14, pds)...)
	sup = append(sup, seg(1, 0x15, ods)...)
	sup = append(sup, seg(1, 0x80, nil)...)
	sup = append(sup, seg(3, 0x16, pcs(0))...)
	sup = append(sup, seg(3, 0x80, nil)...)
	cues := decodePGS(sup)
	if len(cues) != 1 || cues[0].Start != 1 || cues[0].End != 3 || cues[0].Img == nil {
		t.Fatalf("%+v", cues)
	}
	// white letters come out dark, the black outline light
	img := cues[0].Img
	dark := 0
	for _, v := range img.Pix {
		if v < 100 {
			dark++
		}
	}
	if dark == 0 {
		t.Fatal("no dark pixels")
	}
}

func TestCleanOCR(t *testing.T) {
	if got := cleanOCR("  | don't know.\n\n  Now!  "); got != "I don't know.\nNow!" {
		t.Fatalf("%q", got)
	}
}
