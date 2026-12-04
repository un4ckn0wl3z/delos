package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Linux: an XDG autostart entry (GNOME, KDE, Xfce, Cinnamon…).

func desktopPath() string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if d == "" {
		h, _ := os.UserHomeDir()
		d = filepath.Join(h, ".config")
	}
	return filepath.Join(d, "autostart", "delos-bridge.desktop")
}

func autostartSupported() bool { return true }

func autostartEnabled() bool {
	_, err := os.Stat(desktopPath())
	return err == nil
}

func setAutostart(on bool) error {
	if !on {
		if err := os.Remove(desktopPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	exe, err := installSelf()
	if err != nil {
		return err
	}
	q := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`).Replace(exe)
	entry := "[Desktop Entry]\nType=Application\nName=Delos Bridge\nComment=Shows what you play in Delos on your Discord profile\n" +
		"Exec=\"" + q + "\" -background\nTerminal=false\nNoDisplay=true\nX-GNOME-Autostart-enabled=true\n"
	os.MkdirAll(filepath.Dir(desktopPath()), 0o755)
	return os.WriteFile(desktopPath(), []byte(entry), 0o644)
}
