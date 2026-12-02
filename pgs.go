package main

// Image subtitles (PGS) for clients that draw them themselves: one stretch of the track as a
// raw .sup, cut straight out of the file (stream copy, no decoding). The video isn't touched,
// so this costs disk reads only — no burn-in re-encode on the server.

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// GET /api/pgs?path=…&sub=N&from=S&dur=D → PGS segments with presentation times in [S, S+D),
// timestamps as in the file.
func (s *Server) handlePGS(w http.ResponseWriter, r *http.Request) {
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
	if c := strings.ToLower(info.Subs[idx].Codec); !strings.Contains(c, "pgs") {
		httpErr(w, 400, "not a PGS subtitle ("+info.Subs[idx].Codec+")")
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
	cmd := exec.CommandContext(ctx, s.cfg.FFmpeg, pgsArgs(path, idx, from, dur)...)
	var stderr bytes.Buffer
	cmd.Stderr = &limitedWriter{buf: &stderr, max: 4096}
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		httpErr(w, 500, "couldn't read the subtitles: "+strings.TrimSpace(stderr.String()))
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(out)
}

// pgsArgs: ffmpeg arguments that copy subtitle stream idx from `from` for `dur` seconds as .sup.
func pgsArgs(path string, idx int, from, dur float64) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if from > 0 {
		args = append(args, "-ss", strconv.FormatFloat(from, 'f', 3, 64)) // input seek: jumps there via the index
	}
	// with -copyts the end is a timestamp in the file, so -to (not -t)
	return append(args, "-i", path, "-to", strconv.FormatFloat(from+dur, 'f', 3, 64),
		"-map", fmt.Sprintf("0:s:%d", idx), "-c", "copy", "-copyts", "-f", "sup", "pipe:1")
}
