package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Windows: built as a GUI program (no console window). The first run copies it to
// %LOCALAPPDATA%\Programs\Delos Bridge, starts it with Windows (HKCU\…\Run) and starts it;
// running a newer download the same way upgrades it. Messages are message boxes.

const isWindowsGUI = true

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	procRegSetValue = advapi32.NewProc("RegSetValueExW")
	procRegDelValue = advapi32.NewProc("RegDeleteValueW")
)

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "Delos Bridge"
)

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return filepath.Join(base, "Programs", "Delos Bridge")
}

func installedExe() string { return filepath.Join(installDir(), "delos-bridge.exe") }

func currentExe() string {
	exe, _ := os.Executable()
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return filepath.Clean(exe)
}

// A double-click on a downloaded copy installs it (or upgrades the installed one).
func selfInstallNeeded(background bool) bool {
	return !background && !strings.EqualFold(currentExe(), installedExe())
}

func installSelf() (string, error) {
	dst := installedExe()
	src := currentExe()
	if strings.EqualFold(src, dst) {
		return dst, nil
	}
	if err := os.MkdirAll(installDir(), 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return "", err
	}
	out.Close()
	os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		return "", errors.New("the installed Delos Bridge is still running — stop it from its page (http://127.0.0.1:26481) and try again")
	}
	return dst, nil
}

func removeInstalled() {
	if strings.EqualFold(currentExe(), installedExe()) {
		return // can't delete the running program
	}
	os.Remove(installedExe())
	os.Remove(installDir())
}

func openRunKey(access uint32) (syscall.Handle, error) {
	var k syscall.Handle
	p, _ := syscall.UTF16PtrFromString(runKey)
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, p, 0, access, &k)
	return k, err
}

func autostartSupported() bool { return true }

func autostartEnabled() bool {
	k, err := openRunKey(syscall.KEY_QUERY_VALUE)
	if err != nil {
		return false
	}
	defer syscall.RegCloseKey(k)
	name, _ := syscall.UTF16PtrFromString(runValue)
	var typ, n uint32
	return syscall.RegQueryValueEx(k, name, nil, &typ, nil, &n) == nil
}

func setAutostart(on bool) error {
	k, err := openRunKey(syscall.KEY_SET_VALUE)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(k)
	name, _ := syscall.UTF16PtrFromString(runValue)
	if !on {
		r, _, _ := procRegDelValue.Call(uintptr(k), uintptr(unsafe.Pointer(name)))
		if r != 0 && r != uintptr(syscall.ERROR_FILE_NOT_FOUND) {
			return syscall.Errno(r)
		}
		return nil
	}
	exe := installedExe()
	if _, err := os.Stat(exe); err != nil {
		exe = currentExe()
	}
	val, _ := syscall.UTF16FromString(`"` + exe + `" -background`)
	r, _, _ := procRegSetValue.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ,
		uintptr(unsafe.Pointer(&val[0])), uintptr(len(val)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP, HideWindow: true}
}

func notify(title, msg string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	const mbOK, mbIconInfo, mbSetForeground = 0x0, 0x40, 0x10000
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbOK|mbIconInfo|mbSetForeground)
}
