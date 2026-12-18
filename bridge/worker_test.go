package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The bridge asks the server for work, runs it on Ollama here, and brings the answer back.
func TestWorker(t *testing.T) {
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Write([]byte(`{"models":[{"name":"qwen3:8b"}]}`))
		case "/api/chat":
			var b struct {
				Model    string
				Think    *bool
				Messages []struct{ Content string }
				Options  map[string]any
			}
			json.NewDecoder(r.Body).Decode(&b)
			if b.Think == nil || *b.Think {
				w.WriteHeader(400)
				return
			}
			w.Write([]byte(`{"message":{"content":"[\"` + b.Model + ` ` + b.Messages[0].Content + fmt.Sprintf(" ctx=%v", b.Options["num_ctx"]) + `\"]"}}`))
		}
	}))
	defer ollama.Close()
	t.Setenv("OLLAMA_HOST", ollama.URL)
	ollamaAt = time.Time{}

	var mu sync.Mutex
	var got []string
	gave := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("wt") != "tok" {
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		got = append(got, string(b))
		if !gave {
			gave = true
			w.Write([]byte(`{"task":{"id":"t1","model":"qwen3:8b","messages":[{"role":"user","content":"hi"}],"ctx":16384}}`))
			return
		}
		time.Sleep(50 * time.Millisecond)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	st := &Store{path: t.TempDir() + "/s.json", origins: map[string]bool{srv.URL: true}, follows: map[string]Follow{}, workers: map[string]string{}}
	ctx, cancel := context.WithCancel(context.Background())
	go work(ctx, st, srv.URL, srv.URL+"/api/subtr/work?wt=tok")
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		var last string
		if n > 1 {
			last = got[1]
		}
		mu.Unlock()
		if n > 1 {
			if !strings.Contains(last, `"id":"t1"`) || !strings.Contains(last, `qwen3:8b hi ctx=16384`) || !strings.Contains(got[0], `"models":["qwen3:8b"]`) {
				t.Fatal(got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no answer", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()

	// signed out: it stops and forgets the site's work
	st.SetWorker(srv.URL, srv.URL+"/api/subtr/work?wt=old")
	work(context.Background(), st, srv.URL, srv.URL+"/api/subtr/work?wt=old")
	if len(st.Workers()) != 0 {
		t.Fatal("still working")
	}
}

func TestWorkerPairing(t *testing.T) {
	s, _ := testServer(t)
	site := "https://media.example.com"
	if w := do(s, "POST", "/v1/worker", site, `{"url":"`+site+`/api/subtr/work?wt=x"}`, nil); w.Code != 403 {
		t.Fatal("unpaired", w.Code)
	}
	s.store.Set(site, true)
	if w := do(s, "POST", "/v1/worker", site, `{"url":"https://evil.example/api/subtr/work?wt=x"}`, nil); w.Code != 400 {
		t.Fatal("other site", w.Code)
	}
	if w := do(s, "POST", "/v1/worker", site, `{"url":"`+site+`/api/subtr/work?wt=x"}`, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"worker":true`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := do(s, "POST", "/v1/worker", site, `{"url":""}`, nil); w.Code != 200 || len(s.store.Workers()) != 0 {
		t.Fatal("stop")
	}
}

func TestSplitArgs(t *testing.T) {
	got := splitArgs(`python "C:\My Tools\delos-voices.py" --hf-token 'a b' -x`)
	want := []string{"python", `C:\My Tools\delos-voices.py`, "--hf-token", "a b", "-x"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatal(got)
		}
	}
}

// A voices task: the bridge fetches the sound next to the work address and runs the program set on its page.
func TestRunVoices(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/subtr/audio" || r.URL.Query().Get("wt") != "tok" || r.URL.Query().Get("id") != "a1" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte("OggS-sound"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	prog := filepath.Join(dir, "voices.sh")
	os.WriteFile(prog, []byte("#!/bin/sh\n[ \"$1\" = \"--x\" ] && grep -q OggS \"$2\" && echo '{\"segments\":[{\"start\":1,\"end\":2,\"speaker\":\"A\"}]}'\n"), 0o755)
	out, err := runVoices(context.Background(), "sh "+prog+" --x", srv.URL+"/api/subtr/work?wt=tok", "a1")
	if err != nil || !strings.Contains(out, `"speaker":"A"`) {
		t.Fatal(out, err)
	}
	if _, err := runVoices(context.Background(), "", srv.URL+"/api/subtr/work?wt=tok", "a1"); err == nil {
		t.Fatal("no program: an error")
	}
}

// Only Delos's own options reach the transcribe program, with plain values.
func TestSafeArgs(t *testing.T) {
	got := strings.Join(safeArgs([]string{"--model", "large-v3-turbo", "--language", "ja", "--diarize", "--no-vad",
		"--model", "-x", "--exec", "rm", "--language", "en;rm -rf", "--hf-token", "x", "--prompt=Goku, Vegeta; it's \"Broly\".", "--prompt=a\nb"}), " ")
	if got != `--model large-v3-turbo --language ja --diarize --no-vad --prompt=Goku, Vegeta; it's "Broly".` {
		t.Fatal(got)
	}
}

// The transcribe program gets Delos's options, then the sound file last.
func TestRunTranscribe(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("OggS-sound")) }))
	defer srv.Close()
	prog := filepath.Join(t.TempDir(), "tr.sh")
	os.WriteFile(prog, []byte("#!/bin/sh\n[ \"$1 $2 $3 $4\" = \"--engine x --model small\" ] && [ \"$5\" = --diarize ] && grep -q OggS \"$6\" && echo '{\"language\":\"en\",\"segments\":[]}'\n"), 0o755)
	out, err := runSound(context.Background(), "transcribe", "sh "+prog+" --engine x", srv.URL+"/api/subtr/work?wt=tok", "a1", safeArgs([]string{"--model", "small", "--diarize"}))
	if err != nil || !strings.Contains(out, `"language":"en"`) {
		t.Fatal(out, err)
	}
}
