package main

import (
	"strings"
	"testing"
)

func TestYouTubeAudioFormat(t *testing.T) {
	has := func(args []string, seq ...string) bool {
		return strings.Contains("\x00"+strings.Join(args, "\x00")+"\x00", "\x00"+strings.Join(seq, "\x00")+"\x00")
	}
	j := &DownloadJob{Source: "https://www.youtube.com/playlist?list=PL1", Playlist: true}
	m4a := ytArgs(j, "/music", true, "", "", "")
	if !has(m4a, "--audio-format", "m4a") || !has(m4a, "-f", "bestaudio[ext=m4a]/bestaudio/best") {
		t.Fatalf("default should be m4a: %v", m4a)
	}
	j.Audio = "mp3"
	mp3 := ytArgs(j, "/music", true, "", "", "")
	if !has(mp3, "--audio-format", "mp3") || !has(mp3, "--audio-quality", "0") || !has(mp3, "--embed-thumbnail") || !has(mp3, "--yes-playlist") {
		t.Fatalf("mp3 args: %v", mp3)
	}
	if mp3[len(mp3)-1] != j.Source || mp3[len(mp3)-2] != "--" {
		t.Fatal("the link must come last, after --")
	}
	// a video library ignores the audio format
	v := ytArgs(j, "/videos", false, "", "", "")
	if has(v, "--audio-format", "mp3") || !has(v, "--merge-output-format", "mkv") {
		t.Fatalf("video args: %v", v)
	}
}
