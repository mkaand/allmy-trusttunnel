package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	m "example.com/tunnelconsole/internal/model"
	"fmt"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/skip2/go-qrcode"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

//go:embed assets
var bundle embed.FS

type Config struct {
	URL, Bind, Zone, Data, Bridge, Preview, PreviewOrigin, Admin, AdminOrigin, Auth, Issuer, Audience, JWKS string
}
type panel struct {
	Config
	*catalog
	token    string
	verifier *oidc.IDTokenVerifier
}

func origin(raw string, local bool) bool {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host == "" || raw != u.Scheme+"://"+u.Host {
		return false
	}
	if local {
		return u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()
	}
	return u.Scheme == "https"
}
func (c Config) validate() error {
	if _, e := time.LoadLocation(c.Zone); e != nil || c.Zone == "" || !filepath.IsAbs(c.Data) || !filepath.IsAbs(c.Bridge) || !filepath.IsAbs(c.Preview) || !origin(c.PreviewOrigin, true) {
		return m.Invalid
	}
	if c.Bind != "" && !origin(c.URL, false) {
		return m.Invalid
	}
	switch c.Auth {
	case "closed":
		return nil
	case "local":
		if filepath.IsAbs(c.Admin) && c.Admin != c.Preview && origin(c.AdminOrigin, true) && c.AdminOrigin != c.PreviewOrigin {
			return nil
		}
	case "access", "jwt":
		if c.Bind == "" || c.Audience == "" || !origin(c.Issuer, false) {
			return m.Invalid
		}
		if c.Auth == "access" && strings.HasSuffix(c.Issuer, ".cloudflareaccess.com") {
			return nil
		}
		if c.Auth == "jwt" {
			u, e := url.Parse(c.JWKS)
			if e == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" {
				return nil
			}
		}
	}
	return m.Invalid
}
func (p *panel) initVerifier() {
	if p.Auth != "access" && p.Auth != "jwt" {
		return
	}
	endpoint := p.JWKS
	if p.Auth == "access" {
		endpoint = p.Issuer + "/cdn-cgi/access/certs"
	}
	hc := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return m.Invalid }}
	ctx := oidc.ClientContext(context.Background(), hc)
	keys := oidc.NewRemoteKeySet(ctx, endpoint)
	p.verifier = oidc.NewVerifier(p.Issuer, keys, &oidc.Config{ClientID: p.Audience, SupportedSigningAlgs: []string{"RS256"}})
}
func (p *panel) identity(r *http.Request, gate string) (string, string) {
	if gate == "preview" {
		return "viewer", p.PreviewOrigin
	}
	if gate == "local" && p.Auth == "local" {
		return "socket owner", p.AdminOrigin
	}
	if p.verifier == nil || r.Header.Get("X-Forwarded-Proto") != "https" {
		return "", ""
	}
	assertion := r.Header.Get("Cf-Access-Jwt-Assertion")
	if p.Auth == "jwt" {
		var found bool
		assertion, found = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !found {
			return "", ""
		}
	}
	if len(assertion) > 16384 || assertion == "" {
		return "", ""
	}
	t, e := p.verifier.Verify(r.Context(), assertion)
	if e != nil || t.Subject == "" || t.Expiry.IsZero() || time.Now().After(t.Expiry) {
		return "", ""
	}
	var info struct{ Type, Email string }
	if t.Claims(&info) != nil || p.Auth == "access" && info.Type != "app" {
		return "", ""
	}
	who := t.Subject
	if info.Email != "" {
		who = info.Email
	}
	if len(who) > 255 {
		return "", ""
	}
	return who, p.URL
}
func newCatalog(dbPath, sock string) (*catalog, error) {
	db, err := connect(dbPath)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", sock)
	}}}
	rpc := func(ctx context.Context, action string, b []byte, response any) error {
		method := "GET"
		if len(b) != 0 {
			method = "POST"
		}
		req, _ := http.NewRequestWithContext(ctx, method, "http://bridge/v1/"+action, bytes.NewReader(b))
		resp, e := client.Do(req)
		if e != nil {
			return e
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return m.Invalid
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(response)
	}
	return &catalog{db: db, inspect: func(ctx context.Context) (m.Snapshot, error) {
		var s m.Snapshot
		e := rpc(ctx, "snapshot", nil, &s)
		return s, e
	}, call: func(ctx context.Context, q m.Request) (m.Profile, error) {
		var out m.Profile
		b, _ := json.Marshal(q)
		e := rpc(ctx, "clients", b, &out)
		return out, e
	}}, nil
}

type dashboard struct {
	m.Snapshot
	CSRF      string
	Retention int
}

func (p *panel) route(gate string) http.Handler {
	dir, _ := fs.Sub(bundle, "assets")
	files := http.FileServer(http.FS(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range map[string]string{"Cache-Control": "no-store", "X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Content-Security-Policy": "default-src 'self'; img-src 'self' data:; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; object-src 'none'; form-action 'self'"} {
			w.Header().Set(k, v)
		}
		actor, home := p.identity(r, gate)
		deny := func() { http.Error(w, "Access denied", 403) }
		if actor == "" || !strings.HasSuffix(home, "://"+r.Host) || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != home || r.Header.Get("Sec-Fetch-Site") == "cross-site" && strings.HasPrefix(r.URL.Path, "/api/") {
			deny()
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Method == "GET" || r.Method == "HEAD" {
				files.ServeHTTP(w, r)
			} else {
				deny()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		send := func(data any) { json.NewEncoder(w).Encode(data) }
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/overview":
			p.lock.Lock()
			defer p.lock.Unlock()
			s, e := p.refresh(r.Context())
			if e != nil {
				http.Error(w, "Host integration unavailable. Check the bridge, credentials registry and supported version.", 503)
				return
			}
			s.ReadOnly = s.ReadOnly || gate == "preview"
			s.Zone = p.Zone
			s.Access = p.Auth
			s.Manager = m.Release
			if gate == "preview" {
				s.Revision = ""
				for i := range s.Clients {
					s.Clients[i].Notes = ""
				}
			}
			ds := dashboard{Snapshot: s}
			if !s.ReadOnly {
				ds.CSRF = p.token
			}
			if p.db.QueryRow("SELECT retention FROM prefs").Scan(&ds.Retention) != nil {
				http.Error(w, "Database unavailable", 503)
				return
			}
			send(ds)
		case r.Method == "GET" && r.URL.Path == "/api/trail":
			n, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if n < 0 || n > 1000 {
				n = 0
			}
			events, e := p.trail(r.URL.Query().Get("filter"), n*30)
			if e != nil {
				http.Error(w, "Activity unavailable", 503)
				return
			}
			if gate == "preview" {
				for i := range events {
					events[i].Actor = "Local preview"
				}
			}
			send(events)
		case r.Method == "POST" && r.URL.Path == "/api/clients":
			if gate == "preview" || r.URL.RawQuery != "" || r.Header.Get("Origin") != home || r.Header.Get("Content-Type") != "application/json" || subtle.ConstantTimeCompare([]byte(p.token), []byte(r.Header.Get("X-Console-Nonce"))) != 1 {
				deny()
				return
			}
			var op change
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
			d.DisallowUnknownFields()
			if d.Decode(&op) != nil || d.Decode(&struct{}{}) != io.EOF {
				http.Error(w, "Invalid input", 400)
				return
			}
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 90*time.Second)
			defer cancel()
			result, e := p.update(ctx, op, actor)
			if e != nil {
				http.Error(w, "Change rejected. Refresh the list and check for duplicate names or an unavailable endpoint.", 409)
				return
			}
			if op.Action == "profile" {
				png, e := qrcode.Encode(result.URI, qrcode.High, 480)
				if e != nil {
					http.Error(w, "QR unavailable", 422)
					return
				}
				result.PNG = base64.StdEncoding.EncodeToString(png)
			}
			send(result)
		default:
			http.NotFound(w, r)
		}
	})
}
func serve(c Config) error {
	if c.validate() != nil {
		return errors.New("invalid runtime settings")
	}
	db, err := newCatalog(filepath.Join(c.Data, "console.sqlite"), c.Bridge)
	if err != nil {
		return err
	}
	defer db.db.Close()
	p := &panel{Config: c, catalog: db, token: rand.Text()}
	p.initVerifier()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var servers []*http.Server
	for gate, path := range map[string]string{"preview": c.Preview, "public": c.Bind, "local": c.Admin} {
		if path == "" || gate == "local" && c.Auth != "local" {
			continue
		}
		proto := "unix"
		if gate == "public" {
			proto = "tcp"
		} else if st, e := os.Lstat(path); e == nil && st.Mode()&os.ModeSocket != 0 {
			os.Remove(path)
		}
		l, e := net.Listen(proto, path)
		if e != nil {
			return e
		}
		srv := &http.Server{Handler: p.route(gate), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 100 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32768, ErrorLog: log.New(io.Discard, "", 0)}
		servers = append(servers, srv)
		go func() {
			if srv.Serve(l) != http.ErrServerClosed {
				cancel()
			}
		}()
	}
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	p.prune()
	for {
		select {
		case <-tick.C:
			p.prune()
		case <-ctx.Done():
			stop, done := context.WithTimeout(context.Background(), 95*time.Second)
			defer done()
			for _, s := range servers {
				s.Shutdown(stop)
			}
			return nil
		}
	}
}
func main() {
	syscall.Umask(0077)
	if len(os.Args) < 2 {
		log.Fatal("Provide the console settings file")
	}
	data, e := os.ReadFile(os.Args[1])
	var cfg Config
	if e != nil || json.Unmarshal(data, &cfg) != nil || cfg.validate() != nil {
		log.Fatal("Invalid settings. Check the public origin, loopback preview, time zone, data directory and external identity configuration.")
	}
	if len(os.Args) > 2 && os.Args[2] == "health" {
		cl := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", cfg.Preview)
		}}}
		res, err := cl.Get(cfg.PreviewOrigin + "/api/overview")
		if err != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		fmt.Println("healthy")
		return
	}
	if serve(cfg) != nil {
		log.Fatal("Console could not start. Check socket permissions and the data directory.")
	}
}
