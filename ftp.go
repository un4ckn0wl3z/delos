package main

// FTP / FTPS for moving files in and out by hand (FileZilla, WinSCP, …) with Delos accounts.
//
//   - Sign in with your Delos user name and password. Admins may use it; other users only
//     when an admin gave them FTP access: "read" (download) or "upload" (download, upload and
//     make folders; they may only overwrite, rename or delete what they uploaded themselves).
//   - The top folder lists the libraries the user can see; each library is its folder on disk.
//     Uploads start a rescan of that library.
//   - Explicit FTPS (AUTH TLS) with the server's certificate — the Let's Encrypt one when it
//     covers the name you connect with. Plain FTP (passwords in clear text) is refused unless
//     the admin allows it.
//   - Passive mode only (PASV / EPSV), on a port range the admin can pick.
//
// Settings (dashboard): port (0 = off), passive ports, public IP for PASV, allow plain FTP.

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type FTPServer struct {
	s *Server

	mu      sync.Mutex
	ln      net.Listener
	port    int
	err     string
	conns   map[*ftpConn]struct{}
	failed  map[string][]time.Time // ip → recent failed logins
	owned   map[string]string      // absolute path → user who uploaded / made it
	rescans map[string]*time.Timer // library → pending rescan
}

func NewFTPServer(s *Server) *FTPServer {
	return &FTPServer{s: s, conns: map[*ftpConn]struct{}{}, failed: map[string][]time.Time{},
		owned: map[string]string{}, rescans: map[string]*time.Timer{}}
}

// Apply starts, restarts or stops the listener to match the settings.
func (f *FTPServer) Apply() {
	st := f.s.settings.Get()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ln != nil && f.port == st.FTPPort {
		return
	}
	if f.ln != nil {
		f.ln.Close()
		f.ln = nil
		for c := range f.conns {
			c.c.Close()
		}
	}
	f.port, f.err = st.FTPPort, ""
	if st.FTPPort <= 0 {
		return
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", st.FTPPort))
	if err != nil {
		f.err = err.Error()
		log.Printf("ftp: %v", err)
		return
	}
	f.ln = ln
	log.Printf("ftp: listening on :%d", st.FTPPort)
	go f.serve(ln)
}

func (f *FTPServer) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go f.handle(c)
	}
}

func (f *FTPServer) Status() map[string]any {
	st := f.s.settings.Get()
	f.mu.Lock()
	defer f.mu.Unlock()
	users := map[string]bool{}
	for c := range f.conns {
		if c.user != "" {
			users[c.user] = true
		}
	}
	names := make([]string, 0, len(users))
	for u := range users {
		names = append(names, u)
	}
	sort.Strings(names)
	return map[string]any{"port": st.FTPPort, "running": f.ln != nil, "error": f.err, "passive": st.FTPPassive,
		"publicIP": st.FTPPublicIP, "plain": st.FTPPlain, "tls": f.s.tls != nil && f.s.tls.Enabled(),
		"connections": len(f.conns), "users": names}
}

func (f *FTPServer) tlsConfig() *tls.Config {
	if f.s.tls == nil || !f.s.tls.Enabled() {
		return nil
	}
	return &tls.Config{GetCertificate: f.s.tls.GetCertificate, MinVersion: tls.VersionTLS12}
}

// tooManyFailures: 8 wrong passwords from one address in 15 minutes locks it out for a while.
func (f *FTPServer) tooManyFailures(ip string, add bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keep []time.Time
	for _, t := range f.failed[ip] {
		if time.Since(t) < 15*time.Minute {
			keep = append(keep, t)
		}
	}
	if add {
		keep = append(keep, time.Now())
	}
	f.failed[ip] = keep
	return len(keep) >= 8
}

func (f *FTPServer) setOwner(abs, user string) {
	f.mu.Lock()
	f.owned[abs] = user
	f.mu.Unlock()
}

func (f *FTPServer) ownerOf(abs string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owned[abs]
}

func (f *FTPServer) moveOwner(from, to string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.owned[from]; ok {
		delete(f.owned, from)
		f.owned[to] = u
	}
}

// rescan the library a little after the last change (a folder upload is many files).
func (f *FTPServer) rescan(lib string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t := f.rescans[lib]; t != nil {
		t.Stop()
	}
	f.rescans[lib] = time.AfterFunc(20*time.Second, func() {
		f.mu.Lock()
		delete(f.rescans, lib)
		f.mu.Unlock()
		f.s.index.Queue(lib, false)
	})
}

// passiveListener: a free port in the admin's range (or any port).
func (f *FTPServer) passiveListener(ip string) (net.Listener, error) {
	lo, hi := parsePortRange(f.s.settings.Get().FTPPassive)
	if lo == 0 {
		return net.Listen("tcp", net.JoinHostPort(ip, "0"))
	}
	n := hi - lo + 1
	start := int(time.Now().UnixNano() % int64(n))
	for i := 0; i < n; i++ {
		p := lo + (start+i)%n
		if ln, err := net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(p))); err == nil {
			return ln, nil
		}
	}
	return nil, fmt.Errorf("all passive ports %d-%d are in use", lo, hi)
}

func parsePortRange(s string) (int, int) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
	lo, err1 := strconv.Atoi(strings.TrimSpace(a))
	hi := lo
	var err2 error
	if ok {
		hi, err2 = strconv.Atoi(strings.TrimSpace(b))
	}
	if err1 != nil || err2 != nil || lo < 1024 || hi > 65535 || hi < lo || hi-lo > 1000 {
		return 0, 0
	}
	return lo, hi
}

// ---------------------------------------------------------------- one connection

type ftpConn struct {
	f      *FTPServer
	c      net.Conn
	r      *bufio.Reader
	w      *bufio.Writer
	ip     string
	secure bool // control channel is TLS
	prot   bool // PROT P: data channel TLS
	user   string
	admin  bool
	level  string // read | upload | full
	who    string // USER before PASS
	cwd    string
	pasv   net.Listener
	rest   int64
	rnfr   string
	tries  int
}

func (f *FTPServer) handle(raw net.Conn) {
	ip, _, _ := net.SplitHostPort(raw.RemoteAddr().String())
	c := &ftpConn{f: f, c: raw, r: bufio.NewReader(raw), w: bufio.NewWriter(raw), ip: ip, cwd: "/"}
	f.mu.Lock()
	n := len(f.conns)
	perIP := 0
	for x := range f.conns {
		if x.ip == ip {
			perIP++
		}
	}
	if n < 64 && perIP < 12 {
		f.conns[c] = struct{}{}
	}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.conns, c)
		f.mu.Unlock()
		c.closePasv()
		c.c.Close()
	}()
	if n >= 64 || perIP >= 12 {
		c.reply(421, "Too many connections, try again later")
		return
	}
	if f.tooManyFailures(ip, false) {
		c.reply(421, "Too many failed sign-ins from your address, try again later")
		return
	}
	c.reply(220, "Delos FTP ready")
	for {
		c.c.SetReadDeadline(time.Now().Add(10 * time.Minute))
		line, err := c.r.ReadString('\n')
		if err != nil || len(line) > 8192 {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd, arg, _ := strings.Cut(line, " ")
		cmd = strings.ToUpper(cmd)
		if !c.command(cmd, arg) {
			return
		}
	}
}

func (c *ftpConn) reply(code int, msg string) {
	lines := strings.Split(msg, "\n")
	for i, l := range lines {
		if i < len(lines)-1 {
			fmt.Fprintf(c.w, "%d-%s\r\n", code, l)
		} else {
			fmt.Fprintf(c.w, "%d %s\r\n", code, l)
		}
	}
	c.w.Flush()
}

func (c *ftpConn) plainOK() bool { return c.f.s.settings.Get().FTPPlain }

// command handles one line; false = close the connection.
func (c *ftpConn) command(cmd, arg string) bool {
	switch cmd {
	case "QUIT":
		c.reply(221, "Bye")
		return false
	case "NOOP":
		c.reply(200, "OK")
		return true
	case "SYST":
		c.reply(215, "UNIX Type: L8")
		return true
	case "FEAT":
		feats := []string{"Features:", " UTF8", " SIZE", " MDTM", " REST STREAM", " EPSV", " PASV", " MLST type*;size*;modify*;"}
		if c.f.tlsConfig() != nil {
			feats = append(feats, " AUTH TLS", " PBSZ", " PROT")
		}
		fmt.Fprintf(c.w, "211-%s\r\n", strings.Join(feats, "\r\n"))
		c.reply(211, "End")
		return true
	case "OPTS":
		if strings.EqualFold(strings.TrimSpace(arg), "UTF8 ON") {
			c.reply(200, "UTF8 is always on")
		} else {
			c.reply(501, "Option not understood")
		}
		return true
	case "HELP":
		c.reply(214, "Use an FTP client such as FileZilla or WinSCP (explicit FTP over TLS, passive mode)")
		return true
	case "AUTH":
		return c.auth(arg)
	case "PBSZ":
		if !c.secure {
			c.reply(503, "AUTH TLS first")
		} else {
			c.reply(200, "PBSZ=0")
		}
		return true
	case "PROT":
		switch strings.ToUpper(strings.TrimSpace(arg)) {
		case "P":
			if !c.secure {
				c.reply(503, "AUTH TLS first")
			} else {
				c.prot = true
				c.reply(200, "Data channel will be encrypted")
			}
		case "C":
			if c.secure && !c.plainOK() {
				c.reply(534, "This server only sends data encrypted (PROT P)")
			} else {
				c.prot = false
				c.reply(200, "Data channel in clear text")
			}
		default:
			c.reply(504, "Only PROT P or C")
		}
		return true
	case "USER":
		if !c.secure && !c.plainOK() {
			c.reply(530, "Use FTPS: connect with \"explicit FTP over TLS\" — this server doesn't take passwords in clear text")
			return true
		}
		c.who, c.user = strings.TrimSpace(arg), ""
		c.reply(331, "Password please")
		return true
	case "PASS":
		return c.pass(arg)
	}
	if c.user == "" {
		c.reply(530, "Sign in first")
		return true
	}
	switch cmd {
	case "PWD", "XPWD":
		c.reply(257, `"`+strings.ReplaceAll(c.cwd, `"`, `""`)+`" is the current folder`)
	case "CWD", "XCWD":
		c.cd(arg)
	case "CDUP", "XCUP":
		c.cd("..")
	case "TYPE":
		c.reply(200, "OK") // everything is sent as it is (binary)
	case "MODE":
		if strings.EqualFold(strings.TrimSpace(arg), "S") {
			c.reply(200, "OK")
		} else {
			c.reply(504, "Only stream mode")
		}
	case "STRU":
		if strings.EqualFold(strings.TrimSpace(arg), "F") {
			c.reply(200, "OK")
		} else {
			c.reply(504, "Only file structure")
		}
	case "ALLO":
		c.reply(202, "No need")
	case "PASV":
		c.passive(false)
	case "EPSV":
		if strings.EqualFold(strings.TrimSpace(arg), "ALL") {
			c.reply(200, "OK")
		} else {
			c.passive(true)
		}
	case "PORT", "EPRT":
		c.reply(502, "Active mode isn't supported — use passive mode")
	case "REST":
		n, err := strconv.ParseInt(strings.TrimSpace(arg), 10, 64)
		if err != nil || n < 0 {
			c.reply(501, "Bad offset")
		} else {
			c.rest = n
			c.reply(350, fmt.Sprintf("Restarting at %d", n))
		}
	case "LIST", "NLST", "MLSD":
		c.list(cmd, arg)
	case "MLST":
		c.mlst(arg)
	case "SIZE", "MDTM":
		c.stat(cmd, arg)
	case "RETR":
		c.retr(arg)
	case "STOR", "APPE":
		c.stor(arg, cmd == "APPE")
	case "MKD", "XMKD":
		c.mkd(arg)
	case "RMD", "XRMD", "DELE":
		c.remove(arg, cmd == "DELE")
	case "RNFR":
		c.rnfr = ""
		p, err := c.resolve(arg)
		if err != nil || p.lib == nil || p.rel == "" {
			c.reply(550, "Can't rename that")
		} else if _, err := os.Lstat(p.abs); err != nil {
			c.reply(550, "No such file or folder")
		} else if !c.mayChange(p) {
			c.reply(550, "You can only rename what you uploaded")
		} else {
			c.rnfr = p.abs
			c.reply(350, "Ready for RNTO")
		}
	case "RNTO":
		c.rnto(arg)
	case "ABOR":
		c.closePasv()
		c.reply(226, "Nothing to abort")
	case "STAT":
		if strings.TrimSpace(arg) == "" {
			c.reply(211, fmt.Sprintf("Delos FTP\nSigned in as %s (%s)\nTLS: %v", c.user, c.level, c.secure))
		} else {
			c.reply(502, "Use LIST")
		}
	default:
		c.reply(502, "Command not implemented")
	}
	return true
}

func (c *ftpConn) auth(arg string) bool {
	m := strings.ToUpper(strings.TrimSpace(arg))
	cfg := c.f.tlsConfig()
	if (m != "TLS" && m != "SSL" && m != "TLS-C") || cfg == nil {
		c.reply(504, "TLS is not available")
		return true
	}
	if c.secure {
		c.reply(503, "Already using TLS")
		return true
	}
	c.reply(234, "Starting TLS")
	tc := tls.Server(c.c, cfg)
	tc.SetDeadline(time.Now().Add(30 * time.Second))
	if err := tc.Handshake(); err != nil {
		return false
	}
	tc.SetDeadline(time.Time{})
	c.c, c.r, c.w, c.secure = tc, bufio.NewReader(tc), bufio.NewWriter(tc), true
	return true
}

func (c *ftpConn) pass(arg string) bool {
	if c.who == "" {
		c.reply(503, "USER first")
		return true
	}
	name := c.who
	c.who = ""
	if _, ok := c.f.s.users.Authenticate(name, arg); !ok {
		c.tries++
		locked := c.f.tooManyFailures(c.ip, true)
		time.Sleep(time.Second)
		log.Printf("ftp: failed sign-in %q from %s", name, c.ip)
		c.reply(530, "Wrong user name or password")
		return !locked && c.tries < 3
	}
	level := c.f.s.ftpLevel(name)
	if level == "" {
		c.reply(530, "This account has no FTP access — ask an admin")
		return true
	}
	c.user, c.level, c.admin = name, level, c.f.s.users.IsAdmin(name)
	log.Printf("ftp: %q signed in from %s (%s%s)", name, c.ip, level, map[bool]string{true: ", TLS", false: ""}[c.secure])
	c.reply(230, "Signed in — your libraries are the folders here")
	return true
}

// ---------------------------------------------------------------- paths

type ftpPath struct {
	vpath string   // "/Movies/Some Film"
	lib   *Library // nil = the top folder
	rel   string   // inside the library ("" = its root)
	abs   string
}

// libraries the user can see, by unique folder name
func (c *ftpConn) libraries() map[string]Library {
	out := map[string]Library{}
	for _, l := range c.f.s.libs.List() {
		if !c.f.s.userCanAccess(c.user, c.admin, l.ID) {
			continue
		}
		name := strings.NewReplacer("/", "_", "\\", "_").Replace(strings.TrimSpace(l.Name))
		if name == "" || name == "." || name == ".." {
			name = l.ID
		}
		if _, dup := out[name]; dup {
			name += " (" + l.ID + ")"
		}
		out[name] = l
	}
	return out
}

func (c *ftpConn) resolve(arg string) (ftpPath, error) {
	arg = strings.TrimSpace(arg)
	vp := arg
	if !strings.HasPrefix(vp, "/") {
		vp = path.Join(c.cwd, vp)
	}
	vp = path.Clean("/" + vp)
	p := ftpPath{vpath: vp}
	if vp == "/" {
		return p, nil
	}
	first, rest, _ := strings.Cut(strings.TrimPrefix(vp, "/"), "/")
	lib, ok := c.libraries()[first]
	if !ok {
		return p, errors.New("no such folder")
	}
	p.lib, p.rel = &lib, rest
	p.abs = filepath.Join(lib.Path, filepath.FromSlash(rest))
	rel, err := filepath.Rel(lib.Path, p.abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p, errors.New("invalid path")
	}
	return p, nil
}

// insideLib: the real (symlink-resolved) folder of abs is in the library — for writes.
func insideLib(lib *Library, abs string) bool {
	root, err := filepath.EvalSymlinks(lib.Path)
	if err != nil {
		return false
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (c *ftpConn) mayWrite(p ftpPath) error {
	if c.level == "read" {
		return errors.New("your FTP access is read-only")
	}
	if p.lib == nil || p.rel == "" {
		return errors.New("put files inside a library folder")
	}
	if !c.admin && p.lib.Owner != "" && p.lib.Owner != c.user {
		return errors.New("that is someone else's library")
	}
	if !insideLib(p.lib, p.abs) {
		return errors.New("invalid path")
	}
	return nil
}

// mayChange: overwrite / rename / delete — admins anything, others what they uploaded.
func (c *ftpConn) mayChange(p ftpPath) bool {
	if c.mayWrite(p) != nil {
		return false
	}
	return c.level == "full" || c.f.ownerOf(p.abs) == c.user
}

func (c *ftpConn) cd(arg string) {
	p, err := c.resolve(arg)
	if err == nil && p.lib != nil {
		st, e := os.Stat(p.abs)
		if e != nil || !st.IsDir() {
			err = errors.New("not a folder")
		}
	}
	if err != nil {
		c.reply(550, "No such folder")
		return
	}
	c.cwd = p.vpath
	c.reply(250, "Now in "+p.vpath)
}

// ---------------------------------------------------------------- data connections

func (c *ftpConn) closePasv() {
	if c.pasv != nil {
		c.pasv.Close()
		c.pasv = nil
	}
}

func (c *ftpConn) passive(extended bool) {
	c.closePasv()
	local, _, _ := net.SplitHostPort(c.c.LocalAddr().String())
	ln, err := c.f.passiveListener(local)
	if err != nil {
		c.reply(425, "Can't open a data port: "+err.Error())
		return
	}
	c.pasv = ln
	port := ln.Addr().(*net.TCPAddr).Port
	if extended {
		c.reply(229, fmt.Sprintf("Entering Extended Passive Mode (|||%d|)", port))
		return
	}
	ip := net.ParseIP(strings.TrimSpace(c.f.s.settings.Get().FTPPublicIP)).To4()
	if ip == nil {
		ip = net.ParseIP(local).To4()
	}
	if ip == nil {
		c.closePasv()
		c.reply(522, "Use EPSV (IPv6)")
		return
	}
	c.reply(227, fmt.Sprintf("Entering Passive Mode (%d,%d,%d,%d,%d,%d)", ip[0], ip[1], ip[2], ip[3], port>>8, port&255))
}

// dataConn waits for the client on the passive port (only from the same address).
func (c *ftpConn) dataConn() (net.Conn, error) {
	ln := c.pasv
	c.pasv = nil
	if ln == nil {
		return nil, errors.New("use PASV or EPSV first")
	}
	defer ln.Close()
	if t, ok := ln.(*net.TCPListener); ok {
		t.SetDeadline(time.Now().Add(30 * time.Second))
	}
	for {
		d, err := ln.Accept()
		if err != nil {
			return nil, errors.New("no data connection")
		}
		dip, _, _ := net.SplitHostPort(d.RemoteAddr().String())
		if dip != c.ip {
			d.Close() // someone else knocking on our data port
			continue
		}
		if c.prot {
			tc := tls.Server(d, c.f.tlsConfig())
			tc.SetDeadline(time.Now().Add(30 * time.Second))
			if err := tc.Handshake(); err != nil {
				d.Close()
				return nil, errors.New("TLS on the data connection failed")
			}
			tc.SetDeadline(time.Time{})
			return tc, nil
		}
		if c.secure && !c.plainOK() {
			d.Close()
			return nil, errors.New("send PROT P first (encrypted data channel)")
		}
		return d, nil
	}
}

// transfer runs fn on a fresh data connection with the usual 150 / 226 replies.
func (c *ftpConn) transfer(what string, fn func(d net.Conn) error) {
	c.reply(150, what)
	d, err := c.dataConn()
	if err != nil {
		c.reply(425, err.Error())
		return
	}
	err = fn(d)
	cerr := d.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		c.reply(426, "Transfer failed: "+err.Error())
		return
	}
	c.reply(226, "Done")
}

// ---------------------------------------------------------------- listings

type ftpEntry struct {
	name string
	dir  bool
	size int64
	mod  time.Time
}

func (c *ftpConn) entries(p ftpPath) ([]ftpEntry, error) {
	if p.lib == nil {
		var out []ftpEntry
		for name, l := range c.libraries() {
			mod := time.Unix(l.Created, 0)
			if st, err := os.Stat(l.Path); err == nil {
				mod = st.ModTime()
			}
			out = append(out, ftpEntry{name: name, dir: true, mod: mod})
		}
		sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
		return out, nil
	}
	st, err := os.Stat(p.abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return []ftpEntry{{name: st.Name(), size: st.Size(), mod: st.ModTime()}}, nil
	}
	des, err := os.ReadDir(p.abs)
	if err != nil {
		return nil, err
	}
	out := make([]ftpEntry, 0, len(des))
	for _, de := range des {
		info, err := os.Stat(filepath.Join(p.abs, de.Name())) // follow links
		if err != nil {
			continue
		}
		out = append(out, ftpEntry{name: de.Name(), dir: info.IsDir(), size: info.Size(), mod: info.ModTime()})
	}
	return out, nil
}

func (e ftpEntry) unix() string {
	mode, size := "-rw-r--r--", e.size
	if e.dir {
		mode, size = "drwxr-xr-x", 4096
	}
	when := e.mod.Format("Jan _2 15:04")
	if time.Since(e.mod) > 180*24*time.Hour || e.mod.After(time.Now().Add(24*time.Hour)) {
		when = e.mod.Format("Jan _2  2006")
	}
	return fmt.Sprintf("%s 1 delos delos %12d %s %s", mode, size, when, e.name)
}

func (e ftpEntry) mlsx() string {
	t := "file"
	if e.dir {
		t = "dir"
	}
	return fmt.Sprintf("type=%s;size=%d;modify=%s; %s", t, e.size, e.mod.UTC().Format("20060102150405"), e.name)
}

func (c *ftpConn) list(cmd, arg string) {
	// LIST -la / LIST -a dir: drop the ls options clients add
	fields := strings.Fields(arg)
	for len(fields) > 0 && strings.HasPrefix(fields[0], "-") {
		fields = fields[1:]
	}
	p, err := c.resolve(strings.Join(fields, " "))
	var es []ftpEntry
	if err == nil {
		es, err = c.entries(p)
	}
	if err != nil {
		c.reply(550, "No such file or folder")
		return
	}
	c.transfer("Listing", func(d net.Conn) error {
		bw := bufio.NewWriter(d)
		for _, e := range es {
			switch cmd {
			case "NLST":
				fmt.Fprintf(bw, "%s\r\n", e.name)
			case "MLSD":
				fmt.Fprintf(bw, "%s\r\n", e.mlsx())
			default:
				fmt.Fprintf(bw, "%s\r\n", e.unix())
			}
		}
		return bw.Flush()
	})
}

func (c *ftpConn) mlst(arg string) {
	p, err := c.resolve(arg)
	if err != nil {
		c.reply(550, "No such file or folder")
		return
	}
	e := ftpEntry{name: p.vpath, dir: true, mod: time.Now()}
	if p.lib != nil {
		st, err := os.Stat(p.abs)
		if err != nil {
			c.reply(550, "No such file or folder")
			return
		}
		e = ftpEntry{name: p.vpath, dir: st.IsDir(), size: st.Size(), mod: st.ModTime()}
	}
	fmt.Fprintf(c.w, "250-Listing %s\r\n %s\r\n", p.vpath, e.mlsx())
	c.reply(250, "End")
}

func (c *ftpConn) stat(cmd, arg string) {
	p, err := c.resolve(arg)
	if err != nil || p.lib == nil {
		c.reply(550, "No such file")
		return
	}
	st, err := os.Stat(p.abs)
	if err != nil || st.IsDir() {
		c.reply(550, "No such file")
		return
	}
	if cmd == "SIZE" {
		c.reply(213, strconv.FormatInt(st.Size(), 10))
	} else {
		c.reply(213, st.ModTime().UTC().Format("20060102150405"))
	}
}

// ---------------------------------------------------------------- files

func (c *ftpConn) retr(arg string) {
	off := c.rest
	c.rest = 0
	p, err := c.resolve(arg)
	if err != nil || p.lib == nil {
		c.reply(550, "No such file")
		return
	}
	fh, err := os.Open(p.abs)
	if err != nil {
		c.reply(550, "No such file")
		return
	}
	defer fh.Close()
	if st, err := fh.Stat(); err != nil || st.IsDir() {
		c.reply(550, "That is a folder")
		return
	}
	if off > 0 {
		if _, err := fh.Seek(off, io.SeekStart); err != nil {
			c.reply(550, "Can't resume there")
			return
		}
	}
	c.transfer("Sending "+path.Base(p.vpath), func(d net.Conn) error {
		_, err := io.CopyBuffer(d, fh, make([]byte, 256<<10))
		return err
	})
}

func (c *ftpConn) stor(arg string, appendMode bool) {
	off := c.rest
	c.rest = 0
	p, err := c.resolve(arg)
	if err == nil {
		err = c.mayWrite(p)
	}
	if err != nil {
		c.reply(550, err.Error())
		return
	}
	if st, err := os.Stat(p.abs); err == nil {
		if st.IsDir() {
			c.reply(550, "That is a folder")
			return
		}
		if !c.mayChange(p) {
			c.reply(550, "That file exists — you can only overwrite or resume your own uploads")
			return
		}
	} else if appendMode || off > 0 {
		off, appendMode = 0, false // nothing to resume: start fresh
	}
	if !c.admin {
		if err := c.f.s.checkQuota(c.user, *p.lib, 0); err != nil {
			c.reply(552, err.Error())
			return
		}
	}
	flags := os.O_WRONLY | os.O_CREATE
	switch {
	case appendMode:
		flags |= os.O_APPEND
	case off == 0:
		flags |= os.O_TRUNC
	}
	fh, err := os.OpenFile(p.abs, flags, 0o644)
	if err != nil {
		c.reply(550, "Can't write there: "+err.Error())
		return
	}
	if off > 0 && !appendMode {
		if _, err := fh.Seek(off, io.SeekStart); err != nil {
			fh.Close()
			c.reply(550, "Can't resume there")
			return
		}
	}
	defer fh.Close() // when the data connection never came (closing twice is harmless)
	c.f.setOwner(p.abs, c.user)
	start := time.Now()
	var n int64
	c.transfer("Receiving "+path.Base(p.vpath), func(d net.Conn) error {
		var err error
		n, err = io.CopyBuffer(fh, d, make([]byte, 256<<10))
		if cerr := fh.Close(); err == nil {
			err = cerr
		}
		return err
	})
	log.Printf("ftp: %s uploaded %s (%s in %s)", c.user, p.vpath, fmtBytes(n), time.Since(start).Round(time.Second))
	c.f.rescan(p.lib.ID)
}

func (c *ftpConn) mkd(arg string) {
	p, err := c.resolve(arg)
	if err == nil {
		err = c.mayWrite(p)
	}
	if err == nil {
		err = os.Mkdir(p.abs, 0o755)
	}
	if err != nil {
		c.reply(550, "Can't make that folder: "+err.Error())
		return
	}
	c.f.setOwner(p.abs, c.user)
	c.reply(257, `"`+strings.ReplaceAll(p.vpath, `"`, `""`)+`" created`)
}

func (c *ftpConn) remove(arg string, file bool) {
	p, err := c.resolve(arg)
	if err != nil || p.lib == nil || p.rel == "" {
		c.reply(550, "Can't delete that")
		return
	}
	st, err := os.Lstat(p.abs)
	if err != nil || st.IsDir() == file {
		c.reply(550, "No such "+map[bool]string{true: "file", false: "folder"}[file])
		return
	}
	if !c.mayChange(p) {
		c.reply(550, "You can only delete what you uploaded")
		return
	}
	if err = os.Remove(p.abs); err != nil { // folders only when empty, like every FTP server
		c.reply(550, "Can't delete: "+err.Error())
		return
	}
	log.Printf("ftp: %s deleted %s", c.user, p.vpath)
	c.f.rescan(p.lib.ID)
	c.reply(250, "Deleted")
}

func (c *ftpConn) rnto(arg string) {
	from := c.rnfr
	c.rnfr = ""
	if from == "" {
		c.reply(503, "RNFR first")
		return
	}
	p, err := c.resolve(arg)
	if err == nil {
		err = c.mayWrite(p)
	}
	if err != nil {
		c.reply(550, err.Error())
		return
	}
	if _, err := os.Lstat(p.abs); err == nil {
		c.reply(550, "Something with that name is already there")
		return
	}
	if err := os.Rename(from, p.abs); err != nil {
		c.reply(550, "Can't rename: "+err.Error())
		return
	}
	c.f.moveOwner(from, p.abs)
	for _, l := range c.f.s.libs.List() { // rescan both ends
		if strings.HasPrefix(from, l.Path) || strings.HasPrefix(p.abs, l.Path) {
			c.f.rescan(l.ID)
		}
	}
	c.reply(250, "Renamed")
}

// ---------------------------------------------------------------- permissions

// ftpLevel: "full" for admins, the user's "read" / "upload", or "" (no FTP).
func (s *Server) ftpLevel(user string) string {
	if s.users.IsAdmin(user) {
		return "full"
	}
	return s.users.FTP(user)
}
