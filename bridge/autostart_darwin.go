package main

import (
	"html"
	"os"
	"path/filepath"
)

// macOS: a LaunchAgent (runs at login).

func agentPath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Library", "LaunchAgents", "dev.un4ckn0wl3z.delos-bridge.plist")
}

func autostartSupported() bool { return true }

func autostartEnabled() bool {
	_, err := os.Stat(agentPath())
	return err == nil
}

func setAutostart(on bool) error {
	if !on {
		if err := os.Remove(agentPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := installSelf()
	if err != nil {
		return err
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>dev.un4ckn0wl3z.delos-bridge</string>
  <key>ProgramArguments</key><array><string>` + html.EscapeString(exe) + `</string><string>-background</string></array>
  <key>RunAtLoad</key><true/>
  <key>ProcessType</key><string>Background</string>
</dict></plist>
`
	os.MkdirAll(filepath.Dir(agentPath()), 0o755)
	return os.WriteFile(agentPath(), []byte(plist), 0o644)
}
