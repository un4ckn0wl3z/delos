package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

// POST /api/admin/restart — the server starts itself again: the same binary, arguments and
// environment, in place (the process keeps its PID, so systemd, Docker or a supervisor see no
// exit). What's waiting in memory is written first, as before an update. Streams stop for a moment;
// players pick up again on their own.
func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	if !restartSupported() {
		httpErr(w, 400, "restarting from here isn't supported on this platform — restart the service instead")
		return
	}
	exe, err := os.Executable()
	if err != nil {
		httpErr(w, 500, err.Error())
		return
	}
	log.Printf("restart requested by %s", userOf(r))
	writeJSON(w, 202, map[string]any{"ok": true, "started": s.started.Unix()})
	go func() {
		time.Sleep(300 * time.Millisecond) // let the response go out
		s.flushAll()
		if err := restartSelf(exe); err != nil {
			log.Printf("restart failed: %v", err)
		}
	}()
}
