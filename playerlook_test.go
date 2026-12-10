package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestPlayerLooks(t *testing.T) {
	p := NewPlayerLooks(t.TempDir())
	if s, v := p.Get("ann"); s != nil || v != 0 {
		t.Fatal("empty")
	}
	if p.SetStyle("ann", []byte(`{"viz":"bars"}`)) != nil || p.SetStyle("ann", []byte(`nope`)) == nil || p.SetStyle("../x", []byte(`{}`)) == nil {
		t.Fatal("style checks")
	}
	var g bytes.Buffer
	im := image.NewPaletted(image.Rect(0, 0, 4, 4), []color.Color{color.Black, color.White})
	gif.EncodeAll(&g, &gif.GIF{Image: []*image.Paletted{im, im}, Delay: []int{10, 10}})
	if err := p.SetBg("ann", g.Bytes()); err != nil {
		t.Fatal(err)
	}
	if p.SetBg("ann", []byte("<html>")) == nil {
		t.Fatal("took a page as a picture")
	}
	s, v := p.Get("ann")
	if string(s) != `{"viz":"bars"}` || v == 0 {
		t.Fatalf("%s %d", s, v)
	}
	p.Forget("ann")
	if s, v := p.Get("ann"); s != nil || v != 0 {
		t.Fatal("forget")
	}
}
