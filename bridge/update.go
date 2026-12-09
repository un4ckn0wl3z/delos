package main

// Auto-update: a minute after starting, then once a day, the bridge asks GitHub for the newest
// Delos release. When it has a newer bridge for this system, the bridge downloads it, checks it
// against its SHA-256 (the digest GitHub lists for the file, else the release's SHA256SUMS) —
// a file that doesn't match is thrown away — puts it in place of this program and starts it;
// this one stops. Paired sites and settings live in the config folder and carry over.
//
// It can be turned off on the bridge's page (then "Check now" still works); a build without a
// version ("dev") never updates itself.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultUpdateRepo = "un4ckn0wl3z/delos"

type Updater struct {
	mu      sync.Mutex
	api     string // https://api.github.com (tests: a fake)
	repo    string
	exe     string // this program, to be replaced
	client  *http.Client
	restart func(exe string) // stop this one and start exe
	on      func() bool

	busy    bool
	checked time.Time
	latest  string
	status  string
}

func newUpdater(store *Store, restart func(string)) *Updater {
	repo := os.Getenv("DELOS_BRIDGE_REPO")
	if repo == "" {
		repo = defaultUpdateRepo
	}
	return &Updater{api: "https://api.github.com", repo: repo, exe: exePath(), client: &http.Client{Timeout: 5 * time.Minute},
		restart: restart, on: store.AutoUpdate}
}

// assetName: this system's download, as release.yml names it.
func assetName() string {
	name, ext := runtime.GOOS, ""
	switch runtime.GOOS {
	case "darwin":
		name = "macos"
	case "windows":
		ext = ".exe"
	}
	return "delos-bridge-" + name + "-" + runtime.GOARCH + ext
}

// newer: version a is above b ("2.8.91" > "2.8.9"); anything that isn't numbers is never newer.
func newer(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		var err error
		if i < len(pa) {
			if x, err = strconv.Atoi(pa[i]); err != nil {
				return false
			}
		}
		if i < len(pb) {
			if y, err = strconv.Atoi(pb[i]); err != nil {
				return false
			}
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Status: when it last looked, what it found, and whether it updates by itself.
func (u *Updater) Status() (checked time.Time, latest, status string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.checked, u.latest, u.status
}

func (u *Updater) set(latest, status string) {
	u.mu.Lock()
	u.checked, u.status = time.Now(), status
	if latest != "" {
		u.latest = latest
	}
	u.mu.Unlock()
	if status != "" {
		log.Printf("update: %s", status)
	}
}

func (u *Updater) run(stop <-chan struct{}) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
		}
		if u.on() {
			u.Check(context.Background(), true)
		}
		timer.Reset(24 * time.Hour)
	}
}

type ghRelease struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"` // "sha256:…"
		Size   int64  `json:"size"`
	} `json:"assets"`
}

// Check looks for a newer bridge; with install, it puts it in place and restarts into it.
func (u *Updater) Check(ctx context.Context, install bool) error {
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return errors.New("already checking")
	}
	u.busy = true
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.busy = false; u.mu.Unlock() }()

	err := u.check(ctx, install)
	if err != nil {
		u.set("", "couldn't update: "+err.Error())
	}
	return err
}

func (u *Updater) check(ctx context.Context, install bool) error {
	if version == "dev" || version == "" {
		u.set("", "a development build doesn't update itself")
		return nil
	}
	var rel ghRelease
	if err := u.getJSON(ctx, u.api+"/repos/"+u.repo+"/releases/latest", &rel); err != nil {
		return err
	}
	latest := strings.TrimPrefix(rel.Tag, "v")
	if !newer(latest, version) {
		u.set(latest, "up to date")
		return nil
	}
	want := assetName()
	var url, sum string
	var size int64
	for _, a := range rel.Assets {
		if a.Name == want {
			url, size = a.URL, a.Size
			sum = strings.TrimPrefix(a.Digest, "sha256:")
		}
	}
	if url == "" {
		u.set(latest, fmt.Sprintf("%s has no %s", rel.Tag, want))
		return nil
	}
	if len(sum) != 64 {
		for _, a := range rel.Assets {
			if a.Name == "SHA256SUMS" {
				s, err := u.sumFromList(ctx, a.URL, want)
				if err != nil {
					return err
				}
				sum = s
			}
		}
	}
	if len(sum) != 64 {
		return fmt.Errorf("%s has no checksum for %s", rel.Tag, want)
	}
	if !install {
		u.set(latest, "version "+latest+" is out")
		return nil
	}
	if size > 64<<20 {
		return fmt.Errorf("%s is too big (%d bytes)", want, size)
	}
	next := u.exe + ".new"
	if err := u.download(ctx, url, sum, next); err != nil {
		os.Remove(next)
		return err
	}
	if err := swapExe(u.exe, next); err != nil {
		os.Remove(next)
		return err
	}
	u.set(latest, "updated to "+latest+" — restarting")
	if u.restart != nil {
		u.restart(u.exe)
	}
	return nil
}

func (u *Updater) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "delos-bridge/"+version)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	return resp, nil
}

func (u *Updater) getJSON(ctx context.Context, url string, v any) error {
	resp, err := u.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

// sumFromList: the line for name in a "sha256sum" list.
func (u *Updater) sumFromList(ctx context.Context, url, name string) (string, error) {
	resp, err := u.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", nil
}

// download saves url to path and checks its SHA-256 against sum.
func (u *Updater) download(ctx context.Context, url, sum, path string) error {
	resp, err := u.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, 64<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, sum) {
		return fmt.Errorf("the download doesn't match its checksum (%s…, expected %s…) — not used", got[:12], sum[:12])
	}
	return nil
}

// swapExe puts next in place of exe. A running program can't be overwritten on Windows, but it
// can be renamed: the old one moves aside (removed at the next start).
func swapExe(exe, next string) error {
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return err
		}
		if err := os.Rename(next, exe); err != nil {
			os.Rename(old, exe)
			return err
		}
		return nil
	}
	return os.Rename(next, exe) // the running one keeps its (now unlinked) file
}

// exePath: this program's file.
func exePath() string {
	exe, _ := os.Executable()
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return filepath.Clean(exe)
}

// cleanOld: what an update left behind (on Windows the old file is free once it has exited).
func cleanOld(exe string) {
	for _, p := range []string{exe + ".old", exe + ".new"} {
		if _, err := os.Stat(p); err == nil {
			os.Remove(p)
		}
	}
}
