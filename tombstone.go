package main

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// Android's native crash record (a tombstone, protobuf since Android 12:
// system/core/debuggerd/proto/tombstone.proto), read without a protobuf library —
// only the parts a person needs: the signal, the crashing thread's backtrace,
// the other threads' tops and the last log lines.

type pbField struct {
	num int
	typ int
	v   uint64
	b   []byte
}

var errPB = errors.New("not a tombstone")

func pbVarint(b []byte) (uint64, int) {
	var x uint64
	for i := 0; i < len(b) && i < 10; i++ {
		x |= uint64(b[i]&0x7f) << (7 * i)
		if b[i] < 0x80 {
			return x, i + 1
		}
	}
	return 0, 0
}

func pbParse(b []byte) ([]pbField, error) {
	var out []pbField
	for len(b) > 0 {
		k, n := pbVarint(b)
		if n == 0 {
			return nil, errPB
		}
		b = b[n:]
		f := pbField{num: int(k >> 3), typ: int(k & 7)}
		switch f.typ {
		case 0:
			f.v, n = pbVarint(b)
			if n == 0 {
				return nil, errPB
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return nil, errPB
			}
			for i := 7; i >= 0; i-- {
				f.v = f.v<<8 | uint64(b[i])
			}
			b = b[8:]
		case 2:
			l, n := pbVarint(b)
			if n == 0 || uint64(len(b)-n) < l {
				return nil, errPB
			}
			f.b = b[n : n+int(l)]
			b = b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return nil, errPB
			}
			f.v = uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24
			b = b[4:]
		default:
			return nil, errPB
		}
		if f.num == 0 {
			return nil, errPB
		}
		out = append(out, f)
	}
	return out, nil
}

type tsFrame struct {
	relPC, fnOff  uint64
	fn, file, bid string
}

type tsThread struct {
	id     int
	name   string
	frames []tsFrame
	notes  []string
}

type tombstone struct {
	arch                   int
	fingerprint, abort, ts string
	pid, tid               int
	cmd                    []string
	sigNum, sigCode        int
	sigName, codeName      string
	hasFault               bool
	fault                  uint64
	causes                 []string
	threads                map[int]*tsThread
	logs                   []string
}

func pbStr(f pbField) string { return string(f.b) }

func parseFrame(b []byte) tsFrame {
	var fr tsFrame
	fs, _ := pbParse(b)
	for _, f := range fs {
		switch f.num {
		case 1:
			fr.relPC = f.v
		case 4:
			fr.fn = pbStr(f)
		case 5:
			fr.fnOff = f.v
		case 6:
			fr.file = pbStr(f)
		case 8:
			fr.bid = pbStr(f)
		}
	}
	return fr
}

func parseThread(b []byte) *tsThread {
	t := &tsThread{}
	fs, _ := pbParse(b)
	for _, f := range fs {
		switch f.num {
		case 1:
			t.id = int(int32(f.v))
		case 2:
			t.name = pbStr(f)
		case 4:
			t.frames = append(t.frames, parseFrame(f.b))
		case 7:
			t.notes = append(t.notes, pbStr(f))
		}
	}
	return t
}

func decodeTombstone(b []byte) (*tombstone, error) {
	fs, err := pbParse(b)
	if err != nil {
		return nil, err
	}
	t := &tombstone{threads: map[int]*tsThread{}}
	seen := false
	for _, f := range fs {
		switch f.num {
		case 1:
			t.arch = int(f.v)
		case 2:
			t.fingerprint = pbStr(f)
		case 4:
			t.ts = pbStr(f)
		case 5:
			t.pid = int(f.v)
		case 6:
			t.tid = int(f.v)
			seen = true
		case 9:
			t.cmd = append(t.cmd, pbStr(f))
		case 10:
			seen = true
			sf, _ := pbParse(f.b)
			for _, x := range sf {
				switch x.num {
				case 1:
					t.sigNum = int(int32(x.v))
				case 2:
					t.sigName = pbStr(x)
				case 3:
					t.sigCode = int(int32(x.v))
				case 4:
					t.codeName = pbStr(x)
				case 8:
					t.hasFault = x.v != 0
				case 9:
					t.fault = x.v
				}
			}
		case 14:
			t.abort = pbStr(f)
		case 15:
			cf, _ := pbParse(f.b)
			for _, x := range cf {
				if x.num == 1 {
					t.causes = append(t.causes, pbStr(x))
				}
			}
		case 16: // map<uint32, Thread>
			ef, _ := pbParse(f.b)
			var key int
			var th *tsThread
			for _, x := range ef {
				if x.num == 1 {
					key = int(x.v)
				} else if x.num == 2 {
					th = parseThread(x.b)
				}
			}
			if th != nil {
				if th.id == 0 {
					th.id = key
				}
				t.threads[key] = th
			}
		case 18: // log buffers
			lf, _ := pbParse(f.b)
			name := ""
			for _, x := range lf {
				if x.num == 1 {
					name = pbStr(x)
				}
			}
			for _, x := range lf {
				if x.num != 2 {
					continue
				}
				mf, _ := pbParse(x.b)
				var ts, tag, msg string
				var pr uint64
				for _, y := range mf {
					switch y.num {
					case 1:
						ts = pbStr(y)
					case 4:
						pr = y.v
					case 5:
						tag = pbStr(y)
					case 6:
						msg = pbStr(y)
					}
				}
				p := "?"
				if pr < 8 {
					p = string("??VDIWEF"[pr])
				}
				t.logs = append(t.logs, fmt.Sprintf("%s %s %s %s: %s", name, ts, p, tag, strings.TrimRight(msg, "\n")))
			}
		}
	}
	if !seen || len(t.threads) == 0 {
		return nil, errPB
	}
	return t, nil
}

func (t *tombstone) crashing() *tsThread {
	if th := t.threads[t.tid]; th != nil {
		return th
	}
	for _, th := range t.threads {
		return th
	}
	return &tsThread{}
}

func (fr tsFrame) lib() string {
	if fr.file == "" {
		return "?"
	}
	return path.Base(fr.file)
}

func (fr tsFrame) String() string {
	s := fmt.Sprintf("pc %016x  %s", fr.relPC, fr.file)
	if fr.fn != "" {
		s += fmt.Sprintf(" (%s+%d)", fr.fn, fr.fnOff)
	}
	if fr.bid != "" {
		s += " (BuildId: " + fr.bid + ")"
	}
	return s
}

// the first frame outside the C library's abort/signal plumbing
func (t *tombstone) topFrame() (tsFrame, bool) {
	fr := t.crashing().frames
	for _, f := range fr {
		if l := f.lib(); l != "libc.so" || !strings.Contains(f.fn, "abort") && !strings.HasPrefix(f.fn, "__") && f.fn != "raise" {
			return f, true
		}
	}
	if len(fr) > 0 {
		return fr[0], true
	}
	return tsFrame{}, false
}

func (t *tombstone) title() string {
	s := t.sigName
	if s == "" {
		s = fmt.Sprintf("signal %d", t.sigNum)
	}
	if f, ok := t.topFrame(); ok {
		s += " in " + f.lib()
		if f.fn != "" {
			s += " (" + f.fn + ")"
		}
	}
	if t.abort != "" {
		s += ": " + crashLine(t.abort, 140)
	}
	if th := t.crashing(); th.name != "" {
		s += " — thread " + th.name
	}
	return s
}

func (t *tombstone) where() string {
	if f, ok := t.topFrame(); ok {
		return f.lib() + " " + f.fn
	}
	return ""
}

// signal + the crashing thread's first library/function pairs (no addresses)
func (t *tombstone) signature() string {
	var b strings.Builder
	b.WriteString("native:" + t.sigName)
	for i, f := range t.crashing().frames {
		if i >= 6 {
			break
		}
		b.WriteString("\n" + f.lib() + " " + f.fn)
	}
	return b.String()
}

var tsArch = []string{"arm", "arm64", "x86", "x86_64", "riscv64"}

func (t *tombstone) text() string {
	var b strings.Builder
	arch := "?"
	if t.arch >= 0 && t.arch < len(tsArch) {
		arch = tsArch[t.arch]
	}
	fmt.Fprintf(&b, "*** Native crash (%s) ***\n", arch)
	if t.fingerprint != "" {
		fmt.Fprintf(&b, "Build: %s\n", t.fingerprint)
	}
	if t.ts != "" {
		fmt.Fprintf(&b, "Time: %s\n", t.ts)
	}
	th := t.crashing()
	fmt.Fprintf(&b, "pid %d, tid %d, name: %s  >>> %s <<<\n", t.pid, t.tid, th.name, strings.Join(t.cmd, " "))
	fmt.Fprintf(&b, "signal %d (%s), code %d (%s)", t.sigNum, t.sigName, t.sigCode, t.codeName)
	if t.hasFault {
		fmt.Fprintf(&b, ", fault addr 0x%x", t.fault)
	}
	b.WriteString("\n")
	if t.abort != "" {
		fmt.Fprintf(&b, "Abort message: '%s'\n", t.abort)
	}
	for _, c := range t.causes {
		fmt.Fprintf(&b, "Cause: %s\n", c)
	}
	for _, n := range th.notes {
		fmt.Fprintf(&b, "%s\n", n)
	}
	fmt.Fprintf(&b, "\nbacktrace (%d frames):\n", len(th.frames))
	for i, f := range th.frames {
		fmt.Fprintf(&b, "  #%02d %s\n", i, f)
	}
	ids := make([]int, 0, len(t.threads))
	for id := range t.threads {
		if id != t.tid {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	if len(ids) > 0 {
		fmt.Fprintf(&b, "\nother threads (%d), top frames:\n", len(ids))
		for _, id := range ids {
			o := t.threads[id]
			fmt.Fprintf(&b, "  tid %d %q\n", id, o.name)
			for i, f := range o.frames {
				if i >= 6 {
					fmt.Fprintf(&b, "      … %d more\n", len(o.frames)-i)
					break
				}
				fmt.Fprintf(&b, "      #%02d %s\n", i, f)
			}
		}
	}
	if n := len(t.logs); n > 0 {
		l := t.logs
		if n > 200 {
			l = l[n-200:]
		}
		fmt.Fprintf(&b, "\nlast log lines (%d of %d):\n", len(l), n)
		for _, s := range l {
			b.WriteString("  " + s + "\n")
		}
	}
	return b.String()
}
