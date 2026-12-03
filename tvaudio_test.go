package main

import (
	"strings"
	"testing"
)

func TestTVAudioArgs(t *testing.T) {
	tracks := []AudioInfo{
		{Codec: "dts", Channels: 6, Language: "tha", Title: "THA DTS ZAKKY", Default: true},
		{Codec: "ac3", Channels: 6, Language: "eng", Title: "ENG AC3 ZAKKY"},
	}
	got := strings.Join(tvAudioArgs(tracks, 0, []string{"dts", "truehd"}), " ")
	want := "-map 0:a:0 -map 0:a:1" +
		" -c:a:0 ac3 -ac:a:0 6 -b:a:0 640k -metadata:s:a:0 language=tha -metadata:s:a:0 title=THA DTS ZAKKY -disposition:a:0 default" +
		" -c:a:1 copy -metadata:s:a:1 language=eng -metadata:s:a:1 title=ENG AC3 ZAKKY -disposition:a:1 0"
	if got != want {
		t.Fatalf("\\n got %s\\nwant %s", got, want)
	}
	// the picked track goes first; dca / mlp are DTS / TrueHD
	got = strings.Join(tvAudioArgs([]AudioInfo{{Codec: "dca", Channels: 8}, {Codec: "aac", Channels: 2}}, 1, nil), " ")
	if !strings.HasPrefix(got, "-map 0:a:1 -map 0:a:0 -c:a:0 copy -disposition:a:0 default -c:a:1 ac3 -ac:a:1 6 ") {
		t.Fatalf("picked first / dca: %s", got)
	}
}
