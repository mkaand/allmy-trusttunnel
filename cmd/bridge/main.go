package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	m "example.com/tunnelconsole/internal/model"
	"fmt"
	"github.com/pelletier/go-toml"
	"golang.org/x/sys/unix"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Settings struct {
	Install, Executable, Main, Registry, Hosts, Unit, State, Socket, Address, Hostname, Protocol, Profile, Probe string
	Port                                                                                                         int
	Resolvers                                                                                                    []string
	Peer                                                                                                         int
	// Observe is accepted only for backward compatibility with existing installations.
	// The bridge is writable on supported endpoints regardless of this legacy value.
	LegacyObserve bool `json:"Observe,omitempty"`
}

func (c Settings) absolute(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(c.Install, path)
}
func (c *Settings) discover() error {
	if !filepath.IsAbs(c.Install) || !filepath.IsAbs(c.Socket) || !filepath.IsAbs(c.State) || c.Peer < 1 || c.Executable == "" || c.Main == "" || c.Hosts == "" {
		return m.Invalid
	}
	c.Executable = c.absolute(c.Executable)
	c.Main = c.absolute(c.Main)
	c.Hosts = c.absolute(c.Hosts)
	if !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.@-]+[.]service$").MatchString(c.Unit) {
		return m.Invalid
	}
	main, e := toml.LoadFile(c.Main)
	if e != nil {
		return e
	}
	raw, _ := main.Get("credentials_file").(string)
	if raw == "" {
		return m.Invalid
	}
	if c.Registry != "" && c.absolute(c.Registry) != c.absolute(raw) {
		return m.Invalid
	}
	c.Registry = c.absolute(raw)
	for _, p := range []string{c.Executable, c.Main, c.Hosts, c.Registry} {
		st, e := os.Lstat(p)
		if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0022 != 0 || int(st.Sys().(*syscall.Stat_t).Uid) != os.Getuid() {
			return m.Invalid
		}
	}
	hosts, e := toml.LoadFile(c.Hosts)
	if e != nil {
		return e
	}
	entries, ok := hosts.Get("main_hosts").([]*toml.Tree)
	if !ok || len(entries) == 0 {
		return m.Invalid
	}
	if c.Hostname == "" {
		c.Hostname, _ = entries[0].Get("hostname").(string)
	}
	known := false
	for _, h := range entries {
		if h.Get("hostname") == c.Hostname {
			known = true
		}
	}
	if !known || c.Hostname == "" || !main.Has("listen_protocols.http2") {
		return m.Invalid
	}
	if c.Protocol == "" {
		c.Protocol = "http2"
	}
	if c.Protocol != "http2" {
		return m.Invalid
	}
	listen, _ := main.Get("listen_address").(string)
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return err
	}
	if c.Address == "" {
		ip := net.ParseIP(host)
		if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() {
			return m.Invalid
		}
		c.Address = host
	}
	if c.Port == 0 {
		c.Port, _ = strconv.Atoi(port)
	}
	if c.Port < 1 || c.Port > 65535 || strings.ContainsAny(c.Address, " /?#@") {
		return m.Invalid
	}
	if c.Probe == "" {
		if net.ParseIP(host).IsUnspecified() {
			c.Probe = c.endpoint()
		} else {
			c.Probe = listen
		}
	}
	// Retain the legacy JSON field for existing installations; exports use a fixed name.
	c.Profile = profileName
	return nil
}
func (c Settings) endpoint() string { return net.JoinHostPort(c.Address, strconv.Itoa(c.Port)) }
func (c Settings) execute(bin string, args ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), 18*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = c.Install
	cmd.WaitDelay = time.Second
	data, e := cmd.Output()
	if e != nil {
		return "", m.Invalid
	}
	return strings.TrimSpace(string(data)), nil
}
func (c Settings) cert() ([]byte, string, error) {
	conn, e := tls.DialWithDialer(&net.Dialer{Timeout: 4 * time.Second}, "tcp", c.Probe, &tls.Config{ServerName: c.Hostname, NextProtos: []string{"h2"}, MinVersion: tls.VersionTLS12})
	if e != nil {
		return nil, "", e
	}
	defer conn.Close()
	state := conn.ConnectionState()
	if state.NegotiatedProtocol != "h2" {
		return nil, "", m.Invalid
	}
	var chain []byte
	for _, crt := range state.PeerCertificates {
		chain = append(chain, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: crt.Raw})...)
	}
	return chain, state.PeerCertificates[0].NotAfter.UTC().Format(time.RFC3339), nil
}
func (c Settings) restart() error {
	if _, e := c.execute("/usr/bin/systemctl", "restart", c.Unit); e != nil {
		return e
	}
	for i := 0; i < 8; i++ {
		time.Sleep(350 * time.Millisecond)
		if _, _, e := c.cert(); e == nil {
			state, _ := c.execute("/usr/bin/systemctl", "is-active", c.Unit)
			if state == "active" {
				return nil
			}
		}
	}
	return m.Invalid
}
func (c Settings) snapshot() (m.Snapshot, error) {
	s := m.Snapshot{API: m.API, Address: c.endpoint(), Hostname: c.Hostname, Transport: c.Protocol, Refreshed: time.Now().Unix()}
	ver, e := c.execute(c.Executable, "--version")
	if e != nil || !regexp.MustCompile("^v?[0-9]+[.][0-9]+[.][0-9]+$").MatchString(ver) {
		return s, m.Invalid
	}
	s.Server = ver
	if strings.TrimPrefix(ver, "v") != "1.3.1" {
		s.ReadOnly = true
	}
	s.State, _ = c.execute("/usr/bin/systemctl", "is-active", c.Unit)
	if s.State == "" {
		s.State = "unavailable"
	}
	_, s.Expires, _ = c.cert()
	cfg, _ := toml.LoadFile(c.Main)
 s.Protocols = configuredProtocols(cfg)
 epoch := func() string {
  value, _ := c.execute("/usr/bin/systemctl", "show", "--property=ExecMainStartTimestampMonotonic", "--value", c.Unit)
  if n, err := strconv.ParseUint(value, 10, 64); err != nil || n == 0 {return ""}
  return value
 }
 before := epoch()
 s.Stats = readMetrics(cfg, ver)
 if s.Stats.Sampled != 0 {
  after := epoch()
  if before == "" || before != after {
   // A restart during either scrape makes the combined snapshot ambiguous.
   s.Stats = m.Stats{Status:"unavailable", ClientStatus:"unavailable"}
  } else {s.Stats.Epoch = after}
 }
	return s, nil
}

type broker struct {
	mu     sync.Mutex
	config Settings
	db     store
	cached m.Snapshot
}

func (b *broker) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	b.mu.Lock()
	defer b.mu.Unlock()
	fail := func(code m.Failure) {
  w.WriteHeader(http.StatusConflict)
  json.NewEncoder(w).Encode(m.FailureResponse{Code:code})
 }
	if r.Method == "GET" && r.URL.Path == "/v1/snapshot" {
		// Keep the cache shorter than the panel's 20-second sampling period.
		// All successful panel reads are recorded, including cached observations.
		if b.cached.Refreshed+10 <= time.Now().Unix() {
			snap, e := b.config.snapshot()
			if e != nil {
				fail(m.RegistryUnavailable)
				return
			}
			b.cached = snap
		}
		if _, err := os.Lstat(b.db.file("pending")); !os.IsNotExist(err) {
			fail(m.RecoveryRequired)
			return
		}
		snap := b.cached
		p, e := b.db.load()
		if e != nil {
			fail(m.RegistryUnavailable)
			return
		}
		snap.Clients, e = p.inspect()
		if e != nil {
			fail(m.RegistryUnavailable)
			return
		}
		// Only current registry usernames are exposed; never return runtime IPs.
  if snap.Stats.Users != nil {
   users := make(map[string]m.Counters)
   for _, client := range snap.Clients { if stat, ok := snap.Stats.Users[client.Slug]; ok { users[client.Slug] = stat } }
   snap.Stats.Users = users
  }
  snap.Revision = p.fingerprint()
		snap.Receipt = b.db.receipt()
		json.NewEncoder(w).Encode(snap)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/v1/clients" {
		http.NotFound(w, r)
		return
	}
	ver, err := b.config.execute(b.config.Executable, "--version")
	if err != nil {fail(m.RegistryUnavailable);return}
 if strings.TrimPrefix(ver, "v") != "1.3.1" {
		fail(m.UnsupportedEndpoint)
		return
	}
	var q m.Request
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&q) != nil || decoder.Decode(&struct{}{}) != io.EOF || !q.Valid() {
		fail(m.InvalidInput)
		return
	}
	if q.Action == "profile" {
		p, e := b.db.load()
		if e != nil {fail(m.RegistryUnavailable);return}
  if p.fingerprint()!=q.Revision {fail(m.StaleRegistry);return}
		out, e := b.config.generate(p, q.Slug)
		if e != nil {
			fail(m.ProfileUnavailable)
			return
		}
		json.NewEncoder(w).Encode(out)
		return
	}
	b.cached = m.Snapshot{}
	if err:=b.db.commit(q);err!=nil {
		fail(m.PublicFailure(err))
		return
	}
	fmt.Fprint(w, "{}")
}

type privateListener struct {
	*net.UnixListener
	peer uint32
}

func (l privateListener) Accept() (net.Conn, error) {
	for {
		conn, e := l.AcceptUnix()
		if e != nil {
			return nil, e
		}
		raw, e := conn.SyscallConn()
		var u *unix.Ucred
		if e == nil {
			e = raw.Control(func(fd uintptr) { u, _ = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) })
		}
		if e == nil && u != nil && (u.Uid == l.peer || u.Uid == 0) {
			return conn, nil
		}
		conn.Close()
	}
}
func start() error {
	syscall.Umask(0077)
	if len(os.Args) != 2 {
		return m.Invalid
	}
	raw, e := readFile(os.Args[1], false)
	if e != nil {
		return e
	}
	var c Settings
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || c.discover() != nil {
		return errors.New("check installation paths, unit, credentials_file, HTTP/2 support, advertised endpoint and main TLS hostname")
	}
	s := store{c.Registry, c.State, c.check, c.restart}
	if e = s.recover(); e != nil {
		return e
	}
	if p, e := s.load(); e != nil {
		return e
	} else if _, e = p.inspect(); e != nil {
		return e
	}
	if st, e := os.Lstat(c.Socket); e == nil && st.Mode()&os.ModeSocket != 0 {
		os.Remove(c.Socket)
	}
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: c.Socket, Net: "unix"})
	if e != nil {
		return e
	}
	defer l.Close()
	if e = os.Chown(c.Socket, -1, c.Peer); e != nil {
		return e
	}
	if e = os.Chmod(c.Socket, 0660); e != nil {
		return e
	}
	b := broker{config: c, db: s}
	srv := &http.Server{Handler: http.HandlerFunc(b.serve), ReadTimeout: 4 * time.Second, WriteTimeout: 95 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	go func() { <-ctx.Done(); l.Close() }()
	e = srv.Serve(privateListener{l, uint32(c.Peer)})
	if ctx.Err() != nil {
		b.mu.Lock()
		return nil
	}
	return e
}
func main() {
	if len(os.Args) == 3 && os.Args[1] == "--registry-access" {
		if err := renderRegistryAccess(os.Args[2]); err != nil {
			log.Print("Cannot render registry access policy; check trusted installation/configuration paths.")
			os.Exit(1)
		}
		return
	}
	if e := start(); e != nil {
		log.Print("Bridge startup or recovery failed. Check root-owned paths, endpoint settings, registry format and pending transaction.")
		os.Exit(1)
	}
}
