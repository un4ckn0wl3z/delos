package main

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Defaults that differ between Linux (seedboxes, Docker — kept as they always were) and
// Windows / macOS, where the server runs on someone's own computer.

// defaultCacheDir: subtitles, previews and other caches.
func defaultCacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	if runtime.GOOS == "linux" {
		return filepath.Join(d, "streammkv")
	}
	return filepath.Join(d, "Delos")
}

// defaultDataDir: users, settings, progress… On Linux the cache dir (as before); on Windows and
// macOS the config dir (%AppData%\Delos, ~/Library/Application Support/Delos), which the system
// never clears.
func defaultDataDir(cacheDir string) string {
	if runtime.GOOS == "linux" {
		return cacheDir
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "Delos")
	}
	return cacheDir
}

// defaultMediaRoot: the first library's folder when -root isn't given. Linux: the current folder
// (as before). Windows: the Videos folder; macOS: Movies — or home when those don't exist.
func defaultMediaRoot() string {
	if runtime.GOOS == "linux" {
		return "."
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	sub := "Videos"
	if runtime.GOOS == "darwin" {
		sub = "Movies"
	}
	if st, err := os.Stat(filepath.Join(home, sub)); err == nil && st.IsDir() {
		return filepath.Join(home, sub)
	}
	return home
}

// serverAsset: this platform's server file in a release (see release.yml).
func serverAsset() string {
	switch runtime.GOOS {
	case "windows":
		return "delos-server-windows-" + runtime.GOARCH + ".exe"
	case "darwin":
		return "delos-server-macos-" + runtime.GOARCH
	}
	return "streammkv-" + runtime.GOOS + "-" + runtime.GOARCH
}

// listenRetry: after a restart on Windows the old process may still hold the port for a moment.
func listenRetry(addr string) (net.Listener, error) {
	var err error
	for i := 0; i < 40; i++ {
		var ln net.Listener
		if ln, err = net.Listen("tcp", addr); err == nil {
			return ln, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil, err
}

func portOf(listen string) string {
	if _, p, err := net.SplitHostPort(listen); err == nil {
		return ":" + p
	}
	return ""
}
