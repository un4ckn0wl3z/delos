package main

import (
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Traffic: bytes in and out of the web server, counted on its TCP connections (under TLS, so
// it's what actually crosses the network). It costs one atomic add per read or write; every
// 2 s a sampler works out the speeds. Plain-HTTP sendfile keeps working (ReadFrom passes through).

const trafficEvery = 2 * time.Second
const trafficHistory = 150 // 5 minutes of samples
const trafficAvg = 3       // speeds are the average of the last 3 samples (6 s): files go out in chunks

type Traffic struct {
	out, in atomic.Uint64
	started time.Time

	mu       sync.Mutex
	conns    map[string]*countConn // by remote address, as r.RemoteAddr has it
	outs     []uint64              // totals at the last samples, for the speeds
	ins      []uint64
	rateOut  uint64 // bytes/s, over the last trafficAvg samples
	rateIn   uint64
	peakOut  uint64
	peakAt   int64
	history  []uint64 // out bytes/s, oldest first
	lastTick time.Time
}

func NewTraffic() *Traffic {
	t := &Traffic{started: time.Now(), conns: map[string]*countConn{}, lastTick: time.Now()}
	go func() {
		for range time.Tick(trafficEvery) {
			t.sample()
		}
	}()
	return t
}

func (t *Traffic) sample() {
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.lastTick) <= 0 {
		return
	}
	t.lastTick = now
	t.outs, t.ins = keep(t.outs, t.out.Load()), keep(t.ins, t.in.Load())
	t.rateOut, t.rateIn = speed(t.outs), speed(t.ins)
	if t.rateOut > t.peakOut {
		t.peakOut, t.peakAt = t.rateOut, now.Unix()
	}
	t.history = append(t.history, t.rateOut)
	if len(t.history) > trafficHistory {
		t.history = t.history[len(t.history)-trafficHistory:]
	}
	for _, c := range t.conns {
		c.outs = keep(c.outs, c.out.Load())
		c.rate.Store(speed(c.outs))
	}
}

// keep the last trafficAvg+1 totals
func keep(xs []uint64, v uint64) []uint64 {
	xs = append(xs, v)
	if len(xs) > trafficAvg+1 {
		xs = xs[len(xs)-trafficAvg-1:]
	}
	return xs
}

// speed in bytes/s from totals taken every trafficEvery
func speed(xs []uint64) uint64 {
	if len(xs) < 2 {
		return 0
	}
	return uint64(float64(xs[len(xs)-1]-xs[0]) / (float64(len(xs)-1) * trafficEvery.Seconds()))
}

// Listen counts what goes through the connections ln accepts.
func (t *Traffic) Listen(ln net.Listener) net.Listener { return &countListener{ln, t} }

type countListener struct {
	net.Listener
	t *Traffic
}

func (l *countListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return c, err
	}
	cc := &countConn{Conn: c, t: l.t, addr: c.RemoteAddr().String()}
	l.t.mu.Lock()
	l.t.conns[cc.addr] = cc
	l.t.mu.Unlock()
	return cc, nil
}

type countConn struct {
	net.Conn
	t         *Traffic
	addr      string
	out       atomic.Uint64
	rate      atomic.Uint64
	outs      []uint64 // totals at the last samples (sampler only)
	closeOnce sync.Once
}

func (c *countConn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	c.out.Add(uint64(n))
	c.t.out.Add(uint64(n))
	return n, err
}

func (c *countConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.t.in.Add(uint64(n))
	return n, err
}

// ReadFrom keeps sendfile for plain HTTP (the TCP connection's own ReadFrom), 256 KiB at a
// time so a long file shows up in the speeds while it is being sent, not when it is done.
func (c *countConn) ReadFrom(r io.Reader) (int64, error) {
	rf, ok := c.Conn.(io.ReaderFrom)
	if !ok {
		return io.Copy(struct{ io.Writer }{c}, r) // through Write, which counts
	}
	src, lr := r, (*io.LimitedReader)(nil)
	if l, ok := r.(*io.LimitedReader); ok { // a range: sendfile sees through one LimitedReader
		src, lr = l.R, l
	}
	var total int64
	for {
		want := int64(256 << 10)
		if lr != nil && lr.N < want {
			want = lr.N
		}
		if want <= 0 {
			return total, nil
		}
		n, err := rf.ReadFrom(&io.LimitedReader{R: src, N: want})
		total += n
		c.out.Add(uint64(n))
		c.t.out.Add(uint64(n))
		if lr != nil {
			lr.N -= n
		}
		if err != nil || n < want { // error, or the end of the file
			return total, err
		}
	}
}

func (c *countConn) Close() error {
	c.closeOnce.Do(func() {
		c.t.mu.Lock()
		if c.t.conns[c.addr] == c {
			delete(c.t.conns, c.addr)
		}
		c.t.mu.Unlock()
	})
	return c.Conn.Close()
}

// Of: the speed (bytes/s, last sample) and bytes sent so far of the connection at addr.
// With HTTP/2 one connection carries everything one browser or app asks for.
func (t *Traffic) Of(addr string) (rate, sent uint64, ok bool) {
	if t == nil {
		return 0, 0, false
	}
	t.mu.Lock()
	c := t.conns[addr]
	t.mu.Unlock()
	if c == nil {
		return 0, 0, false
	}
	return c.rate.Load(), c.out.Load(), true
}

func (t *Traffic) Snapshot() map[string]any {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return map[string]any{
		"out": t.out.Load(), "in": t.in.Load(), "since": t.started.Unix(), "every": int(trafficEvery / time.Second),
		"rateOut": t.rateOut, "rateIn": t.rateIn, "peakOut": t.peakOut, "peakAt": t.peakAt,
		"connections": len(t.conns), "history": append([]uint64(nil), t.history...),
	}
}
