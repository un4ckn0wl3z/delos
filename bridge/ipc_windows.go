package main

import (
	"strconv"
	"syscall"
	"unsafe"
)

// Windows: Discord's named pipe \\.\pipe\discord-ipc-N. The handle is synchronous, so reads
// are polled with PeekNamedPipe and only ever ask for bytes that are already there — a
// blocking ReadFile would also hold up every WriteFile on the same handle.

var procPeekNamedPipe = syscall.NewLazyDLL("kernel32.dll").NewProc("PeekNamedPipe")

type pipeIPC struct{ h syscall.Handle }

func (p *pipeIPC) Write(b []byte) error {
	for len(b) > 0 {
		var n uint32
		if err := syscall.WriteFile(p.h, b, &n, nil); err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}

func (p *pipeIPC) Poll(buf []byte) (int, error) {
	var avail uint32
	r, _, err := procPeekNamedPipe.Call(uintptr(p.h), 0, 0, 0, uintptr(unsafe.Pointer(&avail)), 0)
	if r == 0 {
		return 0, err // Discord quit
	}
	if avail == 0 {
		return 0, nil
	}
	if int(avail) < len(buf) {
		buf = buf[:avail]
	}
	var n uint32
	if err := syscall.ReadFile(p.h, buf, &n, nil); err != nil {
		return 0, err
	}
	return int(n), nil
}

func (p *pipeIPC) Close() error { return syscall.CloseHandle(p.h) }

func init() {
	dialDiscord = func() (ipcConn, error) {
		for i := 0; i < 10; i++ {
			name, _ := syscall.UTF16PtrFromString(`\\.\pipe\discord-ipc-` + strconv.Itoa(i))
			h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
			if err == nil {
				return &pipeIPC{h}, nil
			}
		}
		return nil, errNoDiscord
	}
}
