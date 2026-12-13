package main

// Picture subtitles (PGS from Blu-rays, VobSub from DVDs) as images to read: each subtitle's
// pictures put together, cropped to the words, dark on white — what OCR reads best. Used to
// turn such a track into text before translating it (subtr.go). The track is copied out of
// the file as it is (ffmpeg / ffprobe stream copy, as pgs.go and vobsub.go do for players);
// only the little subtitle bitmaps are decoded here.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"sort"
	"strings"
)

type picCue struct {
	Start, End float64
	Img        *image.Gray
}

// png: the picture as PNG bytes.
func (c picCue) png() []byte {
	var b bytes.Buffer
	png.Encode(&b, c.Img)
	return b.Bytes()
}

// picCues: every subtitle of picture track idx (PGS or VobSub) of the file, in order.
func (s *Server) picCues(ctx context.Context, path string, sub SubInfo, duration float64) ([]picCue, error) {
	switch strings.ToLower(sub.Codec) {
	case "hdmv_pgs_subtitle", "pgssub":
		cmd := exec.CommandContext(ctx, s.cfg.FFmpeg, pgsArgs(path, sub.Index, 0, duration+600)...)
		var stderr bytes.Buffer
		cmd.Stderr = &limitedWriter{buf: &stderr, max: 4096}
		out, err := cmd.Output()
		if err != nil && len(out) == 0 {
			return nil, errors.New("couldn't read the subtitles: " + strings.TrimSpace(stderr.String()))
		}
		return decodePGS(out), nil
	case "dvd_subtitle":
		rep, err := vobsubWindow(ctx, s.cfg.FFprobe, path, sub.Index, 0, duration+600)
		if err != nil {
			return nil, err
		}
		return decodeVobsub(rep), nil
	}
	return nil, fmt.Errorf("can't read %s subtitles", sub.Codec)
}

// ---------------------------------------------------------------- PGS

type pgsObj struct {
	w, h int
	data []byte // RLE, gathered over the object's segments
	need int
}

// decodePGS reads a .sup: each composition that shows objects starts a subtitle, the next
// composition ends it.
func decodePGS(b []byte) []picCue {
	type comp struct {
		pts     float64
		palette int
		objs    []struct{ id, x, y int }
	}
	palettes := map[int][256]color.NRGBA{} // id → entries as Y, Cr, Cb, A (decoded at draw time)
	objs := map[int]*pgsObj{}
	var out []picCue
	var open *picCue
	var pending *pgsPending // shown by the last composition, drawn at the end of its display set
	for len(b) >= 13 {
		if b[0] != 'P' || b[1] != 'G' {
			b = b[1:] // lost: look for the next segment
			continue
		}
		pts := float64(binary.BigEndian.Uint32(b[2:])) / 90000
		typ := b[10]
		size := int(binary.BigEndian.Uint16(b[11:]))
		if len(b) < 13+size {
			break
		}
		d := b[13 : 13+size]
		b = b[13+size:]
		switch typ {
		case 0x14: // palette
			if len(d) < 2 {
				continue
			}
			p := palettes[int(d[0])]
			for i := 2; i+5 <= len(d); i += 5 {
				p[d[i]] = color.NRGBA{R: d[i+1], G: d[i+2], B: d[i+3], A: d[i+4]} // Y, Cr, Cb, A
			}
			palettes[int(d[0])] = p
		case 0x15: // object
			if len(d) < 4 {
				continue
			}
			id := int(binary.BigEndian.Uint16(d))
			seq := d[3]
			if seq&0x80 != 0 && len(d) >= 11 {
				n := int(d[4])<<16 | int(d[5])<<8 | int(d[6])
				o := &pgsObj{w: int(binary.BigEndian.Uint16(d[7:])), h: int(binary.BigEndian.Uint16(d[9:])), need: n - 4}
				o.data = append(o.data, d[11:]...)
				objs[id] = o
			} else if o := objs[id]; o != nil {
				o.data = append(o.data, d[4:]...)
			}
		case 0x16: // composition
			if len(d) < 11 {
				continue
			}
			c := comp{pts: pts, palette: int(d[9])}
			n := int(d[10])
			p := d[11:]
			for i := 0; i < n && len(p) >= 8; i++ {
				o := struct{ id, x, y int }{int(binary.BigEndian.Uint16(p)), int(binary.BigEndian.Uint16(p[4:])), int(binary.BigEndian.Uint16(p[6:]))}
				step := 8
				if p[3]&0x80 != 0 {
					step = 16 // cropped
				}
				c.objs = append(c.objs, o)
				if len(p) < step {
					break
				}
				p = p[step:]
			}
			if open != nil {
				open.End = pts
				out = append(out, *open)
				open = nil
			}
			pending = nil
			if len(c.objs) > 0 {
				open = &picCue{Start: pts}
				pending = &pgsPending{c.palette, c.objs}
			}
		case 0x80: // end of a display set: its objects and palette are in — draw what it shows
			if pending != nil && open != nil {
				open.Img = drawPGS(pending.objs, objs, palettes[pending.palette])
				pending = nil
			}
		}
	}
	if open != nil && open.Img != nil {
		open.End = open.Start + 4
		out = append(out, *open)
	}
	// the same picture shown again right away (a palette change, a new epoch) is one subtitle
	var keep []picCue
	for _, c := range out {
		if c.Img == nil || c.End <= c.Start {
			continue
		}
		if n := len(keep); n > 0 && c.Start-keep[n-1].End < 0.05 && bytes.Equal(keep[n-1].Img.Pix, c.Img.Pix) {
			keep[n-1].End = c.End
			continue
		}
		keep = append(keep, c)
	}
	return keep
}

type pgsPending struct {
	palette int
	objs    []struct{ id, x, y int }
}

// drawPGS puts a composition's objects together and makes it readable: text dark on white.
func drawPGS(list []struct{ id, x, y int }, objs map[int]*pgsObj, pal [256]color.NRGBA) *image.Gray {
	type placed struct {
		x, y int
		img  []byte // palette indexes
		w, h int
	}
	var ps []placed
	minX, minY, maxX, maxY := 1<<30, 1<<30, 0, 0
	for _, o := range list {
		ob := objs[o.id]
		if ob == nil || ob.w <= 0 || ob.h <= 0 || ob.w*ob.h > 4096*4096 {
			continue
		}
		px := pgsRLE(ob.data, ob.w, ob.h)
		ps = append(ps, placed{o.x, o.y, px, ob.w, ob.h})
		minX, minY = min(minX, o.x), min(minY, o.y)
		maxX, maxY = max(maxX, o.x+ob.w), max(maxY, o.y+ob.h)
	}
	if len(ps) == 0 {
		return nil
	}
	canvas := make([]byte, (maxX-minX)*(maxY-minY))
	for i := range canvas {
		canvas[i] = 255
	}
	w := maxX - minX
	for _, p := range ps {
		for y := 0; y < p.h; y++ {
			for x := 0; x < p.w; x++ {
				e := pal[p.img[y*p.w+x]]
				if e.A == 0 {
					continue
				}
				// bright and opaque (the letters) → dark; the dark outline → light
				v := 255 - int(e.R)*int(e.A)/255
				canvas[(p.y-minY+y)*w+(p.x-minX+x)] = byte(v)
			}
		}
	}
	return readable(canvas, w, maxY-minY)
}

// pgsRLE decodes an object's run-length coded pixels (palette indexes).
func pgsRLE(d []byte, w, h int) []byte {
	px := make([]byte, w*h)
	x, y := 0, 0
	put := func(n int, c byte) {
		for ; n > 0 && y < h; n-- {
			if x < w {
				px[y*w+x] = c
			}
			x++
		}
	}
	for i := 0; i < len(d) && y < h; {
		b := d[i]
		i++
		if b != 0 {
			put(1, b)
			continue
		}
		if i >= len(d) {
			break
		}
		f := d[i]
		i++
		switch {
		case f == 0:
			x, y = 0, y+1
		case f&0xC0 == 0x00:
			put(int(f&0x3F), 0)
		case f&0xC0 == 0x40:
			if i >= len(d) {
				return px
			}
			put(int(f&0x3F)<<8|int(d[i]), 0)
			i++
		case f&0xC0 == 0x80:
			if i >= len(d) {
				return px
			}
			put(int(f&0x3F), d[i])
			i++
		default:
			if i+1 >= len(d) {
				return px
			}
			put(int(f&0x3F)<<8|int(d[i]), d[i+1])
			i += 2
		}
	}
	return px
}

// ---------------------------------------------------------------- VobSub

func decodeVobsub(rep *vobsubReply) []picCue {
	var out []picCue
	for i, p := range rep.Packets {
		t, _ := p[0].(float64)
		raw, _ := p[1].(string)
		spu, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			continue
		}
		c, ok := decodeSPU(spu, rep.Palette)
		if !ok {
			continue
		}
		c.Start += t
		// no stop time (or ffmpeg's "until further notice", 0xFFFF): until the next one, at most 6 s
		if c.End > 0 && c.End < 600 {
			c.End += t
		} else {
			c.End = c.Start + 6
			if i+1 < len(rep.Packets) {
				if n, _ := rep.Packets[i+1][0].(float64); n > c.Start && n < c.End {
					c.End = n
				}
			}
		}
		if c.End > c.Start {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Start < out[b].Start })
	return out
}

// decodeSPU: one DVD subtitle unit — its times (relative to the packet), colours and the two
// interlaced fields of 2-bit run-length coded pixels.
func decodeSPU(b []byte, palette []int) (picCue, bool) {
	if len(b) < 4 {
		return picCue{}, false
	}
	ctrl := int(binary.BigEndian.Uint16(b[2:]))
	var col, alpha [4]int
	var x1, x2, y1, y2, off1, off2 int
	start, end := 0.0, 0.0
	got := false
	for seen := 0; ctrl+4 <= len(b) && seen < 32; seen++ {
		delay := float64(binary.BigEndian.Uint16(b[ctrl:])) * 1024 / 90000
		next := int(binary.BigEndian.Uint16(b[ctrl+2:]))
		i := ctrl + 4
	cmds:
		for i < len(b) {
			cmd := b[i]
			i++
			switch cmd {
			case 0x00, 0x01:
				start = delay
			case 0x02:
				end = delay
			case 0x03:
				if i+2 > len(b) {
					break cmds
				}
				col = [4]int{int(b[i+1] & 0xF), int(b[i+1] >> 4), int(b[i] & 0xF), int(b[i] >> 4)}
				i += 2
			case 0x04:
				if i+2 > len(b) {
					break cmds
				}
				alpha = [4]int{int(b[i+1] & 0xF), int(b[i+1] >> 4), int(b[i] & 0xF), int(b[i] >> 4)}
				i += 2
			case 0x05:
				if i+6 > len(b) {
					break cmds
				}
				x1 = int(b[i])<<4 | int(b[i+1])>>4
				x2 = int(b[i+1]&0xF)<<8 | int(b[i+2])
				y1 = int(b[i+3])<<4 | int(b[i+4])>>4
				y2 = int(b[i+4]&0xF)<<8 | int(b[i+5])
				i += 6
			case 0x06:
				if i+4 > len(b) {
					break cmds
				}
				off1, off2 = int(binary.BigEndian.Uint16(b[i:])), int(binary.BigEndian.Uint16(b[i+2:]))
				i += 4
				got = true
			default: // 0xFF: end of this sequence
				break cmds
			}
		}
		if next == ctrl || next < 4 {
			break
		}
		ctrl = next
	}
	w, h := x2-x1+1, y2-y1+1
	if !got || w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return picCue{}, false
	}
	px := make([]byte, w*h)
	for field, off := range []int{off1, off2} {
		n := nibbles{b: b, pos: off * 2}
		for y := field; y < h; y += 2 {
			x := 0
			for x < w && n.pos/2 < len(b) {
				v := n.get()
				if v < 0x4 {
					v = v<<4 | n.get()
					if v < 0x10 {
						v = v<<4 | n.get()
						if v < 0x40 {
							v = v<<4 | n.get()
						}
					}
				}
				run, c := v>>2, byte(v&3)
				if run == 0 {
					run = w - x // to the end of the line
				}
				for ; run > 0 && x < w; run-- {
					px[y*w+x] = c
					x++
				}
			}
			n.align()
		}
	}
	canvas := make([]byte, w*h)
	for i, c := range px {
		a := alpha[c]
		if a == 0 {
			canvas[i] = 255
			continue
		}
		rgb := 0
		if col[c] < len(palette) {
			rgb = palette[col[c]]
		}
		lum := (299*(rgb>>16&255) + 587*(rgb>>8&255) + 114*(rgb&255)) / 1000
		canvas[i] = byte(255 - lum*a/15)
	}
	img := readable(canvas, w, h)
	if img == nil {
		return picCue{}, false
	}
	return picCue{Start: start, End: end, Img: img}, true
}

type nibbles struct {
	b   []byte
	pos int // in nibbles
}

func (n *nibbles) get() int {
	if n.pos/2 >= len(n.b) {
		n.pos++
		return 0
	}
	v := n.b[n.pos/2]
	if n.pos%2 == 0 {
		v >>= 4
	}
	n.pos++
	return int(v & 0xF)
}

func (n *nibbles) align() {
	if n.pos%2 == 1 {
		n.pos++
	}
}

// ---------------------------------------------------------------- shared

// readable: the words cropped out with a margin, small ones made bigger (OCR wants letters
// some 30 px tall); nil when there's nothing on it.
func readable(px []byte, w, h int) *image.Gray {
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if px[y*w+x] < 160 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}
	if maxX < 0 {
		return nil
	}
	const pad = 12
	cw, ch := maxX-minX+1, maxY-minY+1
	scale := 1
	if ch < 50 {
		scale = 2
	}
	if ch*scale < 50 && ch < 25 {
		scale = 3
	}
	img := image.NewGray(image.Rect(0, 0, cw*scale+2*pad, ch*scale+2*pad))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := 0; y < ch*scale; y++ {
		for x := 0; x < cw*scale; x++ {
			img.Pix[(y+pad)*img.Stride+x+pad] = px[(minY+y/scale)*w+minX+x/scale]
		}
	}
	return img
}
