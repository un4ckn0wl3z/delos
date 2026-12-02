package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// writeSup writes a PGS track: a caption every 10 s from 0 s, cleared 3 s later.
func writeSup(t *testing.T, file string, secs int) {
	var b []byte
	seg := func(pts uint32, typ byte, data []byte) {
		h := make([]byte, 13)
		copy(h, "PG")
		binary.BigEndian.PutUint32(h[2:], pts)
		h[10] = typ
		binary.BigEndian.PutUint16(h[11:], uint16(len(data)))
		b = append(append(b, h...), data...)
	}
	be16 := func(v int) []byte { return []byte{byte(v >> 8), byte(v)} }
	n := 0
	for s := 0; s < secs; s += 10 {
		for _, clear := range []bool{false, true} {
			pts := uint32(s * 90000)
			if clear {
				pts = uint32((s + 3) * 90000)
			}
			pcs := append(append(be16(1920), be16(1080)...), 0x10)
			pcs = append(append(pcs, be16(n)...), map[bool]byte{false: 0x80, true: 0}[clear], 0, 0)
			if clear {
				pcs = append(pcs, 0)
			} else {
				pcs = append(append(append(append(pcs, 1), be16(0)...), 0, 0), append(be16(810), be16(900)...)...)
			}
			seg(pts, 0x16, pcs)
			if !clear {
				seg(pts, 0x14, []byte{0, 0, 1, 235, 128, 128, 255})
				rle := []byte{}
				for y := 0; y < 2; y++ {
					rle = append(rle, 0, 0x80|4, 1, 0, 0)
				}
				ods := append(append(be16(0), 0, 0xC0), byte((len(rle)+4)>>16), byte((len(rle)+4)>>8), byte(len(rle)+4))
				ods = append(append(append(ods, be16(4)...), be16(2)...), rle...)
				seg(pts, 0x15, ods)
			}
			seg(pts, 0x80, nil)
			n++
		}
	}
	if err := os.WriteFile(file, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func supTimes(b []byte) []float64 {
	var out []float64
	for p := 0; p+13 <= len(b); {
		size := int(binary.BigEndian.Uint16(b[p+11:]))
		if b[p+10] == 0x16 {
			out = append(out, float64(binary.BigEndian.Uint32(b[p+2:]))/90000)
		}
		p += 13 + size
	}
	return out
}

// A window of the PGS track comes out with the file's own timestamps, start to end.
func TestPGSWindow(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	sup, mkv := filepath.Join(dir, "t.sup"), filepath.Join(dir, "t.mkv")
	writeSup(t, sup, 600)
	if out, err := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10:duration=600",
		"-i", sup, "-map", "0:v", "-map", "1:s", "-c:v", "mpeg4", "-g", "20", "-c:s", "copy", mkv).CombinedOutput(); err != nil {
		t.Fatalf("making the test file: %v %s", err, out)
	}
	out, err := exec.Command(ff, pgsArgs(mkv, 0, 285, 60)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	got := supTimes(out)
	want := []float64{290, 293, 300, 303, 310, 313, 320, 323, 330, 333, 340, 343}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// VobSub: the packets of a stretch come back with their times, plus the palette and size.
func TestVobsubWindow(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	fp, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("no ffprobe")
	}
	dir := t.TempDir()
	sup, mkv := filepath.Join(dir, "t.sup"), filepath.Join(dir, "t.mkv")
	writeSup(t, sup, 600)
	if out, err := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10:duration=600",
		"-i", sup, "-map", "0:v", "-map", "1:s", "-c:v", "mpeg4", "-g", "20", "-c:s", "dvdsub", mkv).CombinedOutput(); err != nil {
		t.Fatalf("making the test file: %v %s", err, out)
	}
	rep, err := vobsubWindow(context.Background(), fp, mkv, 0, 285, 60)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Width != 1920 || rep.Height != 1080 || len(rep.Palette) != 16 || rep.Palette[7] != 0xffffff {
		t.Fatalf("header: %dx%d palette %x", rep.Width, rep.Height, rep.Palette)
	}
	var times []float64
	for _, p := range rep.Packets {
		times = append(times, p[0].(float64))
		if b, _ := base64.StdEncoding.DecodeString(p[1].(string)); len(b) < 20 || int(b[0])<<8|int(b[1]) != len(b) {
			t.Fatalf("packet at %v: %d bytes, SPU says %d", p[0], len(b), int(b[0])<<8|int(b[1]))
		}
	}
	if len(times) < 6 || times[0] > 290 || times[len(times)-1] < 340 {
		t.Fatalf("packet times %v", times)
	}
}
