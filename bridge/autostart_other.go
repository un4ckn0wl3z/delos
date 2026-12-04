//go:build !windows && !linux && !darwin

package main

import "errors"

func autostartSupported() bool { return false }
func autostartEnabled() bool   { return false }
func setAutostart(on bool) error {
	if !on {
		return nil
	}
	return errors.New("not supported here — start delos-bridge -background from your session's startup")
}
