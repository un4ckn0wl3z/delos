package main

// VobSub (DVD picture subtitles) for clients that draw them themselves, like PGS (pgs.go):
// ffprobe hands over the raw subtitle packets of a stretch of the file — read straight out of
// it, nothing decoded or re-encoded — and the track's palette and frame size from its header.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type vobsubReply struct {
	Width   int      `json:"width"`
	Height  int      `json:"height"`
	Palette []int    `json:"palette"` // 16 × 0xRRGGBB
	Packets [][2]any `json:"packets"` // [seconds, base64 SPU]
}

// GET /api/vobsub?path=…&sub=N&from=S&dur=D
func (s *Server) handleVobsub(w http.ResponseWriter, r *http.Request) {
	path, st, err := s.resolveFor(r, r.URL.Query().Get("path"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	info, err := s.media.Probe(r.Context(), path, st)
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	idx := qInt(r, "sub", -1)
	if idx < 0 || idx >= len(info.Subs) {
		httpErr(w, 400, "invalid subtitle index")
		return
	}
	if c := info.Subs[idx].Codec; c != "dvd_subtitle" {
		httpErr(w, 400, "not a VobSub subtitle ("+c+")")
		return
	}
	from, _ := strconv.ParseFloat(r.URL.Query().Get("from"), 64)
	dur, _ := strconv.ParseFloat(r.URL.Query().Get("dur"), 64)
	if from < 0 {
		from = 0
	}
	if dur <= 0 || dur > 1800 {
		dur = 300
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	rep, err := vobsubWindow(ctx, s.cfg.FFprobe, path, idx, from, dur)
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	writeJSON(w, 200, rep)
}

func vobsubWindow(ctx context.Context, ffprobe, path string, idx int, from, dur float64) (*vobsubReply, error) {
	sel := fmt.Sprintf("s:%d", idx)
	run := func(args ...string) ([]byte, error) {
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, ffprobe, args...)
		cmd.Stderr = &limitedWriter{buf: &stderr, max: 4096}
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("ffprobe: %v: %s", err, strings.TrimSpace(stderr.String()))
		}
		return out, nil
	}
	// the header: "size: 720x480", "palette: rrggbb, …" (as in a .idx file)
	head, err := run("-v", "error", "-select_streams", sel, "-show_streams", "-show_data", "-of", "json", path)
	if err != nil {
		return nil, err
	}
	var hs struct {
		Streams []struct {
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			Extradata string `json:"extradata"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(head, &hs); err != nil || len(hs.Streams) == 0 {
		return nil, fmt.Errorf("no such subtitle stream")
	}
	rep := &vobsubReply{Width: hs.Streams[0].Width, Height: hs.Streams[0].Height, Packets: [][2]any{}}
	idxText := string(hexDump(hs.Streams[0].Extradata))
	if m := regexp.MustCompile(`size:\s*(\d+)x(\d+)`).FindStringSubmatch(idxText); m != nil {
		rep.Width, _ = strconv.Atoi(m[1])
		rep.Height, _ = strconv.Atoi(m[2])
	}
	if m := regexp.MustCompile(`palette:\s*([0-9a-fA-F, ]+)`).FindStringSubmatch(idxText); m != nil {
		for _, c := range strings.Split(m[1], ",") {
			if v, err := strconv.ParseUint(strings.TrimSpace(c), 16, 32); err == nil {
				rep.Palette = append(rep.Palette, int(v))
			}
		}
	}
	for len(rep.Palette) < 16 { // no palette: greys, as players do
		g := len(rep.Palette) * 17
		rep.Palette = append(rep.Palette, g<<16|g<<8|g)
	}
	// the packets of the stretch: ffprobe seeks to `from` and reads to from+dur
	out, err := run("-v", "error", "-select_streams", sel,
		"-read_intervals", fmt.Sprintf("%.3f%%%.3f", from, from+dur),
		"-show_entries", "packet=pts_time,data", "-show_data", "-of", "json", path)
	if err != nil {
		return nil, err
	}
	var ps struct {
		Packets []struct {
			PTS  string `json:"pts_time"`
			Data string `json:"data"`
		} `json:"packets"`
	}
	if err := json.Unmarshal(out, &ps); err != nil {
		return nil, err
	}
	for _, p := range ps.Packets {
		t, err := strconv.ParseFloat(p.PTS, 64)
		if err != nil {
			continue
		}
		if b := hexDump(p.Data); len(b) > 4 {
			rep.Packets = append(rep.Packets, [2]any{t, base64.StdEncoding.EncodeToString(b)})
		}
	}
	return rep, nil
}

// hexDump reads ffprobe's -show_data dump ("00000000: 009a 007c …  ascii") back into bytes.
func hexDump(s string) []byte {
	var out []byte
	for _, line := range strings.Split(s, "\n") {
		i := strings.Index(line, ": ")
		if i < 0 {
			continue
		}
		h := line[i+2:]
		if len(h) > 39 {
			h = h[:39] // 8 groups of 4 hex digits; the ascii column follows
		}
		if b, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(h), " ", "")); err == nil {
			out = append(out, b...)
		}
	}
	return out
}

// GET /api/ass?path=…&sub=N → the ASS/SSA track as written (styles, positions, effects), so
// players can draw it the way it was made instead of the plain text of the WebVTT version.
// Taken out of the file once and cached, like the WebVTT.
func (s *Server) handleASS(w http.ResponseWriter, r *http.Request) {
	path, st, err := s.resolveFor(r, r.URL.Query().Get("path"))
	if err != nil {
		httpErr(w, 404, err.Error())
		return
	}
	info, err := s.media.Probe(r.Context(), path, st)
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	idx := qInt(r, "sub", -1)
	if idx < 0 || idx >= len(info.Subs) {
		httpErr(w, 400, "invalid subtitle index")
		return
	}
	if c := info.Subs[idx].Codec; c != "ass" && c != "ssa" {
		httpErr(w, 400, "not an ASS subtitle ("+c+")")
		return
	}
	key := cacheKey(path, strconv.FormatInt(st.ModTime().UnixNano(), 10), strconv.Itoa(idx), "ass")
	file := filepath.Join(s.cfg.CacheDir, key+".ass")
	lock := s.media.keyLock(key)
	lock.Lock()
	defer lock.Unlock()
	if _, err := os.Stat(file); err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute) // fills the cache even if the client gives up
		defer cancel()
		cmd := exec.CommandContext(ctx, s.cfg.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin",
			"-i", path, "-map", fmt.Sprintf("0:s:%d", idx), "-c:s", "copy", "-f", "ass", "pipe:1")
		var stderr bytes.Buffer
		cmd.Stderr = &limitedWriter{buf: &stderr, max: 4096}
		out, err := cmd.Output()
		if err != nil {
			httpErr(w, 500, "subtitle extraction failed: "+strings.TrimSpace(stderr.String()))
			return
		}
		if err := os.WriteFile(file+".tmp", out, 0o644); err == nil {
			os.Rename(file+".tmp", file)
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, file)
}
