//go:build windows

package main

import (
	"os"
	"os/exec"
)

// selfUpdateSupported: Windows can rename a running .exe, so the updater swaps it in place.
func selfUpdateSupported() bool { return true }

func restartSupported() bool { return true }

// restartSelf: Windows has no exec — start the (new) binary with the same arguments, console and
// environment, then leave. The new process waits for the port to be free (listenRetry).
func restartSelf(exe string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
