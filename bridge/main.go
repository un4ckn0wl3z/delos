// Delos Bridge: lets the Delos web app (in a browser tab or installed as an app) show
// "Watching …" / "Listening to …" on the user's Discord profile.
//
// A web page can't reach Discord's local IPC socket, so this small program does it: it listens
// on http://127.0.0.1:26481, the web app posts what it is playing, and the bridge passes it on
// to the Discord client on the same computer — the same way the Delos desktop app does.
//
// It also finds the TVs on this computer's network for the web app and passes its commands on
// to them (tv.go): Play on… a TV straight from the browser, the TV fetching the file itself.
//
// Only sites the user has paired (on the bridge's own page) can set the presence or use the TVs.
//
//	delos-bridge              run (Windows: the first run installs it and starts it with Windows)
//	delos-bridge -install     start with the computer (and, on Windows, install a copy)
//	delos-bridge -uninstall   stop starting with the computer, stop the running one
//	delos-bridge -quit        stop the running one
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var version = "dev"

const defaultPort = 26481

func main() {
	port := flag.Int("port", envInt("DELOS_BRIDGE_PORT", defaultPort), "port on 127.0.0.1")
	background := flag.Bool("background", false, "started at login: stay quiet")
	install := flag.Bool("install", false, "start with the computer")
	uninstall := flag.Bool("uninstall", false, "stop starting with the computer, and stop the running bridge")
	quit := flag.Bool("quit", false, "stop the running bridge")
	showVersion := flag.Bool("version", false, "print the version")
	afterUpdate := flag.Bool("after-update", false, "started by an update: wait for the old one to let go of the port")
	flag.Parse()

	if *showVersion {
		fmt.Println("delos-bridge", version)
		return
	}
	dir := configDir()
	os.MkdirAll(dir, 0o700)
	setupLog(dir, *background)

	switch {
	case *quit:
		if stopRunning(*port) {
			notify("Delos Bridge", "Delos Bridge stopped.")
		} else {
			notify("Delos Bridge", "Delos Bridge isn't running.")
		}
		return
	case *uninstall:
		stopRunning(*port)
		err := setAutostart(false)
		removeInstalled()
		if err != nil {
			notify("Delos Bridge", "Couldn't remove it from startup: "+err.Error())
		} else {
			notify("Delos Bridge", "Delos Bridge stopped and won't start with the computer any more.")
		}
		return
	case *install || selfInstallNeeded(*background):
		if err := installAndStart(*port); err != nil {
			notify("Delos Bridge", "Couldn't install Delos Bridge: "+err.Error())
			os.Exit(1)
		}
		return
	}

	st, err := openStore(filepath.Join(dir, "config.json"))
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*port))
	for i := 0; err != nil && *afterUpdate && i < 50; i++ { // the old one is stopping
		time.Sleep(200 * time.Millisecond)
		ln, err = net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*port))
	}
	if err != nil {
		if bridgeRunning(*port) {
			if !*background {
				notify("Delos Bridge", fmt.Sprintf("Delos Bridge is already running.\n\nIts page: http://127.0.0.1:%d", *port))
			}
			return
		}
		notify("Delos Bridge", fmt.Sprintf("Port %d is in use by another program.", *port))
		os.Exit(1)
	}

	pres := NewPresence()
	srv := newServer(*port, st, pres)
	if err := os.WriteFile(filepath.Join(dir, "control-token"), []byte(srv.ctlToken), 0o600); err != nil {
		log.Printf("control token: %v", err)
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { pres.run(stop); close(done) }()
	go follow(st, pres, stop)
	go workers(st, stop)

	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second}
	go hs.Serve(ln)
	log.Printf("delos-bridge %s on http://127.0.0.1:%d (%d paired)", version, *port, len(st.List()))
	// updates: start the new one (it waits for the port), then this one lets go and stops
	srv.upd = newUpdater(st, func(exe string) {
		cmd := exec.Command(exe, "-background", "-after-update", "-port", strconv.Itoa(*port))
		detach(cmd)
		if err := cmd.Start(); err != nil {
			log.Printf("update: couldn't start the new version: %v", err)
			return
		}
		cmd.Process.Release()
		hs.Close()
		srv.stop()
	})
	go srv.upd.run(stop)
	go func() { time.Sleep(15 * time.Second); cleanOld(srv.upd.exe) }()
	if !*background && !isWindowsGUI {
		fmt.Printf("Delos Bridge %s is running — open http://127.0.0.1:%d to see paired sites. Ctrl+C to stop.\n", version, *port)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case <-srv.quit:
	}
	log.Printf("stopping")
	hs.Close()
	close(stop)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	os.Remove(filepath.Join(dir, "control-token"))
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 && v < 65536 {
		return v
	}
	return d
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "delos-bridge")
}

// setupLog: bridge.log in the config folder (started over when it gets big), and the terminal.
func setupLog(dir string, quiet bool) {
	p := filepath.Join(dir, "bridge.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		os.Remove(p)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	if quiet || isWindowsGUI {
		log.SetOutput(f)
	} else {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	}
}

// bridgeRunning: is a Delos Bridge (not something else) listening on the port?
func bridgeRunning(port int) bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/v1/status", port))
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var v struct{ App string }
	json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&v)
	return v.App == "delos-bridge"
}

// stopRunning asks the running bridge to quit (with the token only this user's files have)
// and waits for it to let go of the port.
func stopRunning(port int) bool {
	tok, err := os.ReadFile(filepath.Join(configDir(), "control-token"))
	if err != nil || !bridgeRunning(port) {
		return false
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/control/quit", port), nil)
	req.Header.Set("X-Bridge-Token", strings.TrimSpace(string(tok)))
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Do(req)
	if err != nil {
		return false
	}
	r.Body.Close()
	for i := 0; i < 50; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			ln.Close()
			time.Sleep(300 * time.Millisecond) // let the old process exit and release its exe
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return r.StatusCode == 204
}

// installAndStart: (Windows) copy this program to its own folder; start with the computer; start now.
func installAndStart(port int) error {
	stopRunning(port) // an upgrade: the old one holds the port (and, on Windows, its exe)
	exe, err := installSelf()
	if err != nil {
		return err
	}
	if err := setAutostart(true); err != nil {
		return err
	}
	cmd := exec.Command(exe, "-background", "-port", strconv.Itoa(port))
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	cmd.Process.Release()
	for i := 0; i < 30 && !bridgeRunning(port); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	notify("Delos Bridge", fmt.Sprintf("Delos Bridge %s is running and starts with the computer.\n\n"+
		"Next: in Delos (web), open Chats → 🎮 Discord status and connect this computer.\n\n"+
		"Paired sites and settings: http://127.0.0.1:%d", version, port))
	return nil
}

// ---------------------------------------------------------------- paired sites

type Store struct {
	mu         sync.Mutex
	path       string
	origins    map[string]bool
	noUpdate   bool // auto-update turned off on the bridge's page
	follows    map[string]Follow
	workers    map[string]string // origin → where to ask for subtitle work (worker.go)
	voices     string            // the program that works out who speaks when (worker.go), as typed on the page
	transcribe string            // the program that makes subtitles from a film's sound (worker.go)
}

// Follow: what the user plays on their other devices, read from their Delos server (follow.go).
type Follow struct {
	URL      string `json:"url"` // …/api/presence/mine?discord=1&pt=… on the paired site
	ClientID string `json:"clientId"`
}

func openStore(path string) (*Store, error) {
	s := &Store{path: path, origins: map[string]bool{}, follows: map[string]Follow{}, workers: map[string]string{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var c struct {
		Origins    []string          `json:"origins"`
		AutoUpdate *bool             `json:"autoUpdate"`
		Follows    map[string]Follow `json:"follows"`
		Workers    map[string]string `json:"workers"`
		Voices     string            `json:"voices"`
		Transcribe string            `json:"transcribe"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	s.noUpdate = c.AutoUpdate != nil && !*c.AutoUpdate
	s.voices = c.Voices
	s.transcribe = c.Transcribe
	for _, o := range c.Origins {
		if n, ok := normOrigin(o); ok {
			s.origins[n] = true
		}
	}
	for o, f := range c.Follows {
		if s.origins[o] && sameSite(f.URL, o) {
			s.follows[o] = f
		}
	}
	for o, u := range c.Workers {
		if s.origins[o] && sameSite(u, o) {
			s.workers[o] = u
		}
	}
	return s, nil
}

func (s *Store) Has(o string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.origins[o]
}

func (s *Store) List() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sortedOrigins(s.origins)
}

func (s *Store) Set(o string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on {
		s.origins[o] = true
	} else {
		delete(s.origins, o)
		delete(s.follows, o)
		delete(s.workers, o)
	}
	return s.saveLocked()
}

// SetFollow: read what the user plays elsewhere from f.URL (empty URL: stop).
func (s *Store) SetFollow(o string, f Follow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.follows[o]; ok == (f.URL != "") && old == f {
		return nil
	}
	if f.URL == "" {
		delete(s.follows, o)
	} else {
		s.follows[o] = f
	}
	return s.saveLocked()
}

// Follows: a copy, origin → follow.
func (s *Store) Follows() map[string]Follow {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Follow, len(s.follows))
	for o, f := range s.follows {
		out[o] = f
	}
	return out
}

// SetWorker: take subtitle work from u (empty: stop).
func (s *Store) SetWorker(o, u string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workers[o] == u {
		return nil
	}
	if u == "" {
		delete(s.workers, o)
	} else {
		s.workers[o] = u
	}
	return s.saveLocked()
}

// SetVoices: the voices program ("" = none).
func (s *Store) SetVoices(cmd string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.voices = cmd
	return s.saveLocked()
}

func (s *Store) Voices() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.voices
}

// SetTranscribe: the program that makes subtitles from a film's sound ("" = none).
func (s *Store) SetTranscribe(cmd string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transcribe = cmd
	return s.saveLocked()
}

func (s *Store) Transcribe() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transcribe
}

// Workers: a copy, origin → work address.
func (s *Store) Workers() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.workers))
	for o, u := range s.workers {
		out[o] = u
	}
	return out
}

// AutoUpdate: does the bridge update itself (on unless turned off).
func (s *Store) AutoUpdate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.noUpdate
}

func (s *Store) SetAutoUpdate(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noUpdate = !on
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	b, _ := json.MarshalIndent(map[string]any{"origins": sortedOrigins(s.origins), "autoUpdate": !s.noUpdate, "follows": s.follows, "workers": s.workers, "voices": s.voices, "transcribe": s.transcribe}, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
