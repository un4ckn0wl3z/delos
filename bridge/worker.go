package main

// Subtitle translation on this computer: a Delos admin connects their PC (Settings → Subtitle
// translation → Connect this PC) and the server hands work to the bridge, which runs it on
// Ollama here. The bridge asks (POST <server>/api/subtr/work?wt=<worker token>, a token that can
// do only that) and brings each answer with its next ask, so the server never has to reach this
// computer. The model is the admin's choice on the server; Ollama's address is this computer's
// (OLLAMA_HOST, else 127.0.0.1:11434) — never one the server names.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ollamaURL: this computer's Ollama.
func ollamaURL() string {
	h := strings.TrimSpace(os.Getenv("OLLAMA_HOST"))
	if h == "" {
		return "http://127.0.0.1:11434"
	}
	if !strings.Contains(h, "://") {
		h = "http://" + h
	}
	h = strings.Replace(strings.Replace(h, "://0.0.0.0", "://127.0.0.1", 1), "://[::]", "://127.0.0.1", 1)
	return strings.TrimRight(h, "/")
}

var (
	ollamaMu     sync.Mutex
	ollamaModels []string
	ollamaAt     time.Time
	ollamaErr    string
)

// ollamaTags: the models Ollama here has (asked at most once a minute).
func ollamaTags() ([]string, error) {
	ollamaMu.Lock()
	defer ollamaMu.Unlock()
	if time.Since(ollamaAt) < time.Minute {
		if ollamaErr != "" {
			return nil, errors.New(ollamaErr)
		}
		return ollamaModels, nil
	}
	ollamaAt = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ollamaURL()+"/api/tags", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		ollamaErr, ollamaModels = "Ollama isn't running on this computer", nil
		return nil, errors.New(ollamaErr)
	}
	defer resp.Body.Close()
	var b struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&b); err != nil {
		ollamaErr, ollamaModels = "Ollama answered oddly: "+err.Error(), nil
		return nil, errors.New(ollamaErr)
	}
	ollamaErr = ""
	ollamaModels = ollamaModels[:0:0]
	for _, m := range b.Models {
		ollamaModels = append(ollamaModels, m.Name)
	}
	return ollamaModels, nil
}

// ollamaStatus: for the paired page — {ok, models | error}.
func ollamaStatus() map[string]any {
	m, err := ollamaTags()
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	return map[string]any{"ok": true, "models": m}
}

type workTask struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"` // "" = chat, "voices" = who speaks when in a film's sound
	Model    string            `json:"model"`
	Messages []json.RawMessage `json:"messages"`
	Audio    string            `json:"audio"` // voices / transcribe: the sound's id on the server
	Args     []string          `json:"args"`  // transcribe: what Delos asks of the program (--model …)
	Ctx      int               `json:"ctx"`   // chat: the context length Delos asks for (num_ctx); 0 = Ollama's own
}

// ollamaChat runs one task: Ollama's own chat API, thinking off (subtitles don't need it).
func ollamaChat(ctx context.Context, t workTask) (string, error) {
	try := func(think bool) (string, int, error) {
		opt := map[string]any{"temperature": 0.2}
		if t.Ctx > 0 {
			opt["num_ctx"] = t.Ctx
		}
		o := map[string]any{"model": t.Model, "messages": t.Messages, "stream": false, "options": opt}
		if !think {
			o["think"] = false
		}
		body, _ := json.Marshal(o)
		req, _ := http.NewRequestWithContext(ctx, "POST", ollamaURL()+"/api/chat", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", 0, errors.New("Ollama isn't running on this computer")
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		var r struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Error string `json:"error"`
		}
		json.Unmarshal(b, &r)
		if resp.StatusCode != 200 {
			return "", resp.StatusCode, errors.New("Ollama: " + cmpOr(r.Error, resp.Status))
		}
		return r.Message.Content, 200, nil
	}
	out, code, err := try(false)
	if err != nil && code == 400 && strings.Contains(strings.ToLower(err.Error()), "think") {
		out, _, err = try(true) // an older Ollama, or a model that can't turn it off
	}
	return out, err
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// workers keeps one worker per site that asked for one.
func workers(st *Store, stop <-chan struct{}) {
	running := map[string]context.CancelFunc{} // origin|url
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		want := map[string]bool{}
		for o, u := range st.Workers() {
			k := o + "|" + u
			want[k] = true
			if running[k] == nil {
				ctx, cancel := context.WithCancel(context.Background())
				running[k] = cancel
				go work(ctx, st, o, u)
			}
		}
		for k, cancel := range running {
			if !want[k] {
				cancel()
				delete(running, k)
			}
		}
		select {
		case <-stop:
			for _, c := range running {
				c()
			}
			return
		case <-tick.C:
		}
	}
}

var workClient = &http.Client{Timeout: 60 * time.Second}

// work: ask the server for work, do it, bring the answer with the next ask.
func work(ctx context.Context, st *Store, origin, u string) {
	var result map[string]string
	quiet := false
	for ctx.Err() == nil {
		o := map[string]any{"voices": st.Voices() != "", "transcribe": st.Transcribe() != ""}
		if m, err := ollamaTags(); err == nil {
			o["models"] = m
		} else {
			o["models"] = []string{}
		}
		if result != nil {
			o["result"] = result
		}
		body, _ := json.Marshal(o)
		req, _ := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "delos-bridge/"+version)
		resp, err := workClient.Do(req)
		if err != nil {
			if !quiet && ctx.Err() == nil {
				log.Printf("%s: subtitle work: %v", origin, err)
				quiet = true
			}
			sleepCtx(ctx, 30*time.Second)
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			log.Printf("%s: subtitle work: signed out (connect this PC again from Delos)", origin)
			st.SetWorker(origin, "")
			return
		}
		if resp.StatusCode != 200 {
			if !quiet {
				log.Printf("%s: subtitle work: the server answered %s", origin, resp.Status)
				quiet = true
			}
			sleepCtx(ctx, 30*time.Second)
			continue
		}
		result, quiet = nil, false
		var r struct {
			Task *workTask `json:"task"`
		}
		json.Unmarshal(b, &r)
		if r.Task == nil || r.Task.ID == "" {
			continue // nothing now: ask again (the server waits a while before answering)
		}
		var out string
		if r.Task.Kind == "voices" {
			tctx, cancel := context.WithTimeout(ctx, 3*time.Hour)
			out, err = runVoices(tctx, st.Voices(), u, r.Task.Audio)
			cancel()
		} else if r.Task.Kind == "transcribe" {
			tctx, cancel := context.WithTimeout(ctx, 4*time.Hour)
			out, err = runSound(tctx, "transcribe", st.Transcribe(), u, r.Task.Audio, safeArgs(r.Task.Args))
			cancel()
		} else {
			tctx, cancel := context.WithTimeout(ctx, 9*time.Minute)
			out, err = ollamaChat(tctx, *r.Task)
			cancel()
		}
		result = map[string]string{"id": r.Task.ID, "content": out}
		if err != nil {
			result["error"] = err.Error()
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// runVoices fetches the film's sound from the server (next to the work address, with the same
// worker token) into a temporary file and runs the voices program on it (its last argument);
// what it prints is the answer. The program is only ever the one set on the bridge's own page.
func runVoices(ctx context.Context, cmdline, workURL, id string) (string, error) {
	return runSound(ctx, "voices", cmdline, workURL, id, nil)
}

// safeArgs: only the options Delos may add to the transcribe program, with plain values — the
// program itself is the one set on this page, never one the server names.
func safeArgs(in []string) []string {
	flags := map[string]bool{"--model": true, "--language": true}
	sw := map[string]bool{"--diarize": true, "--no-vad": true}
	var out []string
	for i := 0; i < len(in); i++ {
		switch a := in[i]; {
		case strings.HasPrefix(a, "--prompt=") && plainText(a[len("--prompt="):]): // words to expect: one argument, no shell
			out = append(out, a)
		case sw[a]:
			out = append(out, a)
		case flags[a] && i+1 < len(in) && plainArg(in[i+1]):
			out = append(out, a, in[i+1])
			i++
		}
	}
	return out
}

// plainText: a hint for the listener — one line of text, not too long.
func plainText(v string) bool {
	if v == "" || len(v) > 2000 {
		return false
	}
	for _, r := range v {
		if r < ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

func plainArg(v string) bool {
	if v == "" || len(v) > 64 || strings.HasPrefix(v, "-") {
		return false
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/:", r)) {
			return false
		}
	}
	return true
}

// runSound: the film's sound to a program set on this page (voices, transcribe), with extra
// options before the sound file; what it prints is the answer.
func runSound(ctx context.Context, what, cmdline, workURL, id string, extra []string) (string, error) {
	args := splitArgs(cmdline)
	if len(args) == 0 {
		return "", fmt.Errorf("no %s program set on Delos Bridge's page", what)
	}
	x, err := url.Parse(workURL)
	if err != nil {
		return "", err
	}
	q := x.Query()
	x.Path = strings.TrimSuffix(x.Path, "/work") + "/audio"
	x.RawQuery = url.Values{"wt": {q.Get("wt")}, "id": {id}}.Encode()
	req, _ := http.NewRequestWithContext(ctx, "GET", x.String(), nil)
	req.Header.Set("User-Agent", "delos-bridge/"+version)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("the server answered %s for the sound", resp.Status)
	}
	f, err := os.CreateTemp("", "delos-"+what+"-*.ogg")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	log.Printf("%s: %s on %s", what, args[0], filepath.Base(f.Name()))
	cmd := exec.CommandContext(ctx, args[0], append(append(args[1:], extra...), f.Name())...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		return "", fmt.Errorf("the %s program failed: %v %s", what, err, msg)
	}
	return string(out), nil
}

// splitArgs: a command line into its words — spaces between them, "quotes" around ones with spaces.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	in, any := byte(0), false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case in != 0 && c == in:
			in = 0
		case in == 0 && (c == '"' || c == '\''):
			in, any = c, true
		case in == 0 && (c == ' ' || c == '\t'):
			if cur.Len() > 0 || any {
				out = append(out, cur.String())
				cur.Reset()
				any = false
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 || any {
		out = append(out, cur.String())
	}
	return out
}
