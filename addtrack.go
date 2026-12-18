package main

// Admin → Files → ＋ Add track: a sound or subtitle file (a dub, a .srt someone made) put into a
// video, so every player — web, apps, TVs, offline copies — has it as one of the video's own
// tracks. ffmpeg copies everything (nothing is encoded again: quick, the disk does the work) into
// a Matroska file beside it, with the new track's language, title and a shift in time (a dub
// that starts late), then it takes the video's place. The old video can be kept as "<name>.bak".
// A video that isn't .mkv becomes one (what's tied to it follows, as for a rename).

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var trackSubExts = map[string]bool{".srt": true, ".ass": true, ".ssa": true, ".vtt": true, ".sup": true}

// POST /api/admin/files/addtrack {video, file, lang, title, delay (s), default, keep, remove}
func (s *Server) handleFilesAddTrack(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Video, File, Lang, Title string
		Delay                    float64
		Default, Keep, Remove    bool
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	vlib, vabs, vrel, err := s.libDir(b.Video)
	if err != nil || vrel == "" {
		httpErr(w, 404, "no such video")
		return
	}
	_, fabs, frel, err := s.libDir(b.File)
	if err != nil || frel == "" {
		httpErr(w, 404, "no such file to add")
		return
	}
	vst, err := os.Stat(vabs)
	if err != nil || vst.IsDir() || !s.libs.Accepts(LibMovies, vabs) {
		httpErr(w, 400, "pick a video")
		return
	}
	fst, err := os.Stat(fabs)
	if err != nil || fst.IsDir() {
		httpErr(w, 404, "no such file to add")
		return
	}
	if b.Delay < -3600 || b.Delay > 3600 {
		httpErr(w, 400, "the shift: within an hour either way")
		return
	}
	if underAny(vabs, s.seedingPaths()) {
		httpErr(w, 409, "the video is seeding — changing it would break the torrent; stop the torrent first (Downloads)")
		return
	}
	// what's in the file to add: sound, or subtitles
	kind, codec := s.trackKind(r.Context(), fabs, fst)
	if kind == "" {
		httpErr(w, 400, "that file has no sound or subtitles in it that a video can take")
		return
	}
	info, err := s.media.Probe(r.Context(), vabs, vst)
	if err != nil {
		httpErr(w, 400, "can't read the video: "+err.Error())
		return
	}
	if _, free, ok := diskUsage(vabs); ok && uint64(vst.Size()+fst.Size()) > free {
		httpErr(w, 507, "not enough room on that disk to write the new video beside the old one ("+fmtBytes(vst.Size()+fst.Size())+" needed)")
		return
	}
	s.fileJob.mu.Lock()
	if s.fileJob.cur != nil && s.fileJob.cur.Finished == 0 {
		s.fileJob.mu.Unlock()
		httpErr(w, 409, "busy with another job in Files — wait for it")
		return
	}
	job := &fileJob{ID: time.Now().UnixMilli(), Phase: "adding", What: "add", Total: vst.Size() + fst.Size(), Started: time.Now().Unix(), Log: []string{},
		Current: filepath.Base(vabs)}
	s.fileJob.cur = job
	s.fileJob.mu.Unlock()
	user := userOf(r)
	go func() {
		err := s.addTrack(vlib, vabs, vrel, fabs, kind, codec, info, b.Lang, strings.TrimSpace(b.Title), b.Delay, b.Default, b.Keep, b.Remove)
		s.fileJob.update(func(j *fileJob) {
			j.Finished = time.Now().Unix()
			j.Done = j.Total
			if err != nil {
				j.Phase, j.Failed = "failed", 1
			} else {
				j.Phase, j.Moved = "done", 1
			}
		})
		if err != nil {
			s.fileJob.logf("✗ %v", err)
			return
		}
		log.Printf("files: %s added %s to %s/%s", user, filepath.Base(fabs), vlib.ID, vrel)
	}()
	writeJSON(w, 200, map[string]any{"ok": true, "kind": kind})
}

// trackKind: "audio" or "subtitle" (and its codec), from what ffprobe finds in the file.
func (s *Server) trackKind(ctx context.Context, abs string, st os.FileInfo) (string, string) {
	if info, err := s.media.Probe(ctx, abs, st); err == nil {
		if len(info.Audio) > 0 {
			return "audio", info.Audio[0].Codec
		}
		if len(info.Subs) > 0 {
			return "subtitle", info.Subs[0].Codec
		}
	}
	// a subtitle file ffprobe reads only by its name
	if trackSubExts[strings.ToLower(filepath.Ext(abs))] {
		return "subtitle", strings.TrimPrefix(strings.ToLower(filepath.Ext(abs)), ".")
	}
	return "", ""
}

func (s *Server) addTrack(lib Library, vabs, vrel, fabs, kind, codec string, info *ProbeInfo, lang, title string, delay float64, def, keep, remove bool) error {
	t := "a"
	n := len(info.Audio) // the new track's place among the video's own of its kind
	if kind == "subtitle" {
		t, n = "s", len(info.Subs)
	}
	base := strings.TrimSuffix(filepath.Base(vabs), filepath.Ext(vabs))
	dir := filepath.Dir(vabs)
	tmp := filepath.Join(dir, "."+base+".delos-add.mkv")
	final := filepath.Join(dir, base+".mkv")
	if final != vabs {
		if _, err := os.Stat(final); err == nil {
			return fmt.Errorf("“%s” is there already — the video would become it", filepath.Base(final))
		}
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-i", vabs}
	if delay != 0 {
		args = append(args, "-itsoffset", strconv.FormatFloat(delay, 'f', 3, 64))
	}
	args = append(args, "-i", fabs, "-map", "0", "-map", "-0:d?", "-map", "1:"+t, "-c", "copy")
	for i, sb := range info.Subs { // MP4's own text subtitles can't go into Matroska as they are
		if sb.Codec == "mov_text" {
			args = append(args, fmt.Sprintf("-c:s:%d", i), "srt")
		}
	}
	if kind == "subtitle" && (codec == "mov_text") {
		args = append(args, fmt.Sprintf("-c:s:%d", n), "srt")
	}
	if l := strings.TrimSpace(lang); l != "" {
		args = append(args, fmt.Sprintf("-metadata:s:%s:%d", t, n), "language="+iso3(strings.ToLower(l)))
	}
	if title != "" {
		args = append(args, fmt.Sprintf("-metadata:s:%s:%d", t, n), "title="+title)
	}
	if def {
		count := len(info.Audio)
		if t == "s" {
			count = len(info.Subs)
		}
		for i := 0; i < count; i++ {
			args = append(args, fmt.Sprintf("-disposition:%s:%d", t, i), "0")
		}
		args = append(args, fmt.Sprintf("-disposition:%s:%d", t, n), "default")
	}
	args = append(args, "-max_interleave_delta", "0", "-progress", "pipe:1", "-f", "matroska", tmp)
	what := map[string]string{"audio": "sound", "subtitle": "subtitles"}[kind]
	s.fileJob.logf("adding %s (%s%s) to %s…", what, codec, map[bool]string{true: fmt.Sprintf(", shifted %+.3f s", delay), false: ""}[delay != 0], filepath.Base(vabs))
	name, cargs := lowPriority(s.cfg.FFmpeg, args...)
	cmd := exec.Command(name, cargs...)
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	total := info.Duration
	sc := bufio.NewScanner(out)
	for sc.Scan() { // -progress: how far it got
		if v, ok := strings.CutPrefix(sc.Text(), "out_time_us="); ok && total > 0 {
			if us, err := strconv.ParseInt(v, 10, 64); err == nil {
				f := min(float64(us)/1e6/total, 1)
				s.fileJob.update(func(j *fileJob) { j.Done = int64(f * float64(j.Total)) })
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("ffmpeg: %v %s", err, clip(strings.TrimSpace(errb.String()), 300))
	}
	// the new one must have every track the old one had, and the one added
	if st, err := os.Stat(tmp); err == nil {
		if ni, err := s.media.Probe(context.Background(), tmp, st); err == nil {
			want := len(info.Audio) + len(info.Subs) + 1
			if got := len(ni.Audio) + len(ni.Subs); got < want || (info.Video != nil && ni.Video == nil) {
				os.Remove(tmp)
				return fmt.Errorf("the new video came out with %d sound and subtitle tracks, not %d — the old one is untouched", got, want)
			}
		}
	}
	if keep {
		bak := vabs + ".bak"
		if err := os.Rename(vabs, bak); err != nil {
			os.Remove(tmp)
			return err
		}
		s.fileJob.logf("the old video is kept as %s", filepath.Base(bak))
	} else if err := os.Remove(vabs); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	if final != vabs {
		newRel := filepath.ToSlash(mustRel(lib.Path, final))
		s.movePathKeys(joinKey(lib.ID, vrel), joinKey(lib.ID, newRel), false)
		s.fileJob.logf("it's %s now", filepath.Base(final))
	}
	if remove {
		os.Remove(fabs)
	}
	s.fileJob.logf("✓ %s: %s added", filepath.Base(final), what)
	s.index.Queue(lib.ID, false)
	return nil
}
