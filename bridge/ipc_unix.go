//go:build !windows

package main

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// macOS / Linux: a Unix socket in the runtime / temp folder (also Flatpak and Snap Discord, Vesktop).

type unixIPC struct{ c net.Conn }

func (u *unixIPC) Write(b []byte) error {
	u.c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err := u.c.Write(b)
	return err
}

func (u *unixIPC) Poll(buf []byte) (int, error) {
	u.c.SetReadDeadline(time.Now().Add(5 * time.Millisecond))
	n, err := u.c.Read(buf)
	var ne net.Error
	if err != nil && errors.As(err, &ne) && ne.Timeout() {
		return n, nil
	}
	return n, err
}

func (u *unixIPC) Close() error { return u.c.Close() }

// ipcDirs: where Discord may have put its socket.
func ipcDirs() []string {
	seen := map[string]bool{}
	var bases []string
	for _, k := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if v := strings.TrimRight(os.Getenv(k), "/"); v != "" && !seen[v] {
			seen[v] = true
			bases = append(bases, v)
		}
	}
	if !seen["/tmp"] {
		bases = append(bases, "/tmp")
	}
	var out []string
	for _, b := range bases {
		for _, sub := range []string{"", "/app/com.discordapp.Discord", "/app/dev.vencord.Vesktop", "/snap.discord", "/.flatpak/dev.vencord.Vesktop/xdg-run"} {
			out = append(out, b+sub)
		}
	}
	return out
}

func init() {
	dialDiscord = func() (ipcConn, error) {
		for i := 0; i < 10; i++ {
			for _, d := range ipcDirs() {
				p := d + "/discord-ipc-" + strconv.Itoa(i)
				if _, err := os.Stat(p); err != nil {
					continue
				}
				c, err := net.DialTimeout("unix", p, 2*time.Second)
				if err == nil {
					return &unixIPC{c}, nil
				}
			}
		}
		return nil, errNoDiscord
	}
}
