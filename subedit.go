package main

// Fixing a translation by hand (web player ✎, admins): the lines of one of Delos's
// translations, saved back one or many at a time. Fixed lines are remembered (trTrack.Edits)
// so translating again with the same translator and model keeps them; a note can go into the
// film's / series' characters sheet, for the next translations.

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func cueKey(start float64) string { return fmt.Sprint(int64(math.Round(start * 1000))) }

// keepEdits puts the lines fixed by hand back into a new translation (matched by start time) and
// returns the edits that still match a line.
func keepEdits(cues []subCue, edits map[string]string) ([]subCue, map[string]string) {
	kept := map[string]string{}
	out := cues[:0:0]
	for _, c := range cues {
		k := cueKey(c.Start)
		if t, ok := edits[k]; ok {
			kept[k] = t
			if t == "" {
				continue // taken out
			}
			c.Text = t
		}
		out = append(out, c)
	}
	if len(kept) == 0 {
		kept = nil
	}
	return out, kept
}

// edit saves a translation's lines and the edits that made them.
func (st *trStore) edit(key, id string, vtt []byte, lines int, edits map[string]string) (trTrack, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i, t := range st.m[key] {
		if t.ID != id || (t.Kind != "" && t.Kind != "stt") {
			continue
		}
		if os.WriteFile(st.fileOf(t), vtt, 0o644) != nil {
			return t, false
		}
		if len(edits) == 0 {
			edits = nil
		}
		st.m[key][i].Edits, st.m[key][i].Lines = edits, lines
		st.saveLocked()
		return st.m[key][i], true
	}
	return trTrack{}, false
}

func (st *trStore) get(key, id string) (trTrack, bool) {
	for _, t := range st.list(key) {
		if t.ID == id && (t.Kind == "" || t.Kind == "stt") { // translations, and subtitles from the sound
			return t, true
		}
	}
	return trTrack{}, false
}

type editLine struct {
	S  float64 `json:"s"` // start, end (seconds)
	E  float64 `json:"e"`
	T  string  `json:"t"`
	Ed bool    `json:"ed,omitempty"` // fixed by hand
}

// GET /api/admin/subtr/lines?path=&id= → a translation's lines, to fix
func (s *Server) handleSubtrLines(w http.ResponseWriter, r *http.Request) {
	key := strings.Trim(r.URL.Query().Get("path"), "/")
	t, ok := s.subtr.store.get(key, r.URL.Query().Get("id"))
	if !ok {
		httpErr(w, 404, "no such translation")
		return
	}
	b, err := os.ReadFile(s.subtr.store.file(t.ID))
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	lines := []editLine{}
	for _, c := range parseSubs(string(b)) {
		_, ed := t.Edits[cueKey(c.Start)]
		lines = append(lines, editLine{S: c.Start, E: c.End, T: c.Text, Ed: ed})
	}
	tracks := s.subtr.store.list(key)
	m := mainOf(tracks, t.Lang)
	writeJSON(w, 200, map[string]any{"lang": t.Lang, "by": t.translator(), "main": m >= 0 && tracks[m].ID == t.ID,
		"lines": lines, "sheet": s.sheetKey(key) != ""})
}

// POST /api/admin/subtr/lines {path, id, set: [{s, t}], note} — lines by their start time; "" takes
// a line out. note goes at the end of the film's / series' characters sheet.
func (s *Server) handleSubtrLinesSave(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Path, ID, Note string
		Set            []struct {
			S float64 `json:"s"`
			T string  `json:"t"`
		}
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	key := strings.Trim(b.Path, "/")
	t, ok := s.subtr.store.get(key, b.ID)
	if !ok {
		httpErr(w, 404, "no such translation")
		return
	}
	raw, err := os.ReadFile(s.subtr.store.file(t.ID))
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	cues := parseSubs(string(raw))
	edits := map[string]string{}
	for k, v := range t.Edits {
		edits[k] = v
	}
	at := map[string]int{}
	for i, c := range cues {
		at[cueKey(c.Start)] = i
	}
	changed := 0
	for _, x := range b.Set {
		k := cueKey(x.S)
		i, ok := at[k]
		if !ok {
			continue
		}
		txt := strings.TrimSpace(strings.ReplaceAll(x.T, "\r", ""))
		if txt != cues[i].Text {
			cues[i].Text = txt
			edits[k] = txt
			changed++
		}
	}
	out := cues[:0:0]
	for _, c := range cues {
		if c.Text != "" {
			out = append(out, c)
		}
	}
	if changed > 0 {
		if _, ok := s.subtr.store.edit(key, t.ID, writeVTT(out), len(out), edits); !ok {
			httpErr(w, 500, "couldn't save")
			return
		}
		if _, abs, _, err := s.libDir(key); err == nil {
			if t.Kind == "stt" && t.Srt != "" { // its own .srt
				os.WriteFile(filepath.Join(filepath.Dir(abs), t.Srt), writeSRT(out), 0o644)
			} else {
				s.syncSrt(key, abs, t.Lang, false) // the .srt next to the video, when it's this one
			}
		}
		log.Printf("subtitles: %s fixed %d line(s) of %s's %s translation of %s", userOf(r), changed, t.translator(), t.Lang, key)
	}
	noted := false
	if note := strings.TrimSpace(b.Note); note != "" {
		if k := s.sheetKey(key); k != "" {
			s.subtr.sheets.load(s.cfg.DataDir) // read on first use
			sh, _ := s.subtr.sheets.get(k)
			text := strings.TrimRight(sh.Text, "\n")
			if text != "" {
				text += "\n"
			}
			s.subtr.sheets.put(k, charSheet{Text: text + note, At: time.Now().Unix(), By: userOf(r), Lang: cmpOr(sh.Lang, t.Lang)})
			noted = true
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "changed": changed, "noted": noted})
}
