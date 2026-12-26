package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	m "example.com/tunnelconsole/internal/model"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) *panel {
	root := t.TempDir()
	db, e := connect(filepath.Join(root, "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	c := &catalog{db: db}
	c.inspect = func(context.Context) (m.Snapshot, error) {
		return m.Snapshot{API: m.API, Revision: "one", Clients: []m.Client{{Slug: "example-device", Enabled: true}}}, nil
	}
	p := &panel{token: rand.Text(), catalog: c, Config: Config{URL: "https://manager.example.com", Bind: "127.0.0.1:8080", Zone: "UTC", Data: root, Bridge: root + "/bridge", Auth: "closed", Preview: root + "/viewer", PreviewOrigin: "http://127.0.0.1:8081"}}
	if p.validate() != nil {
		t.Fatal("valid settings")
	}
	return p
}
func TestBoundary(t *testing.T) {
	p := fixture(t)
	for _, tc := range []struct {
		gate, verb, address string
		want                int
	}{{"public", "GET", p.URL + "/api/overview", 403}, {"preview", "GET", p.URL + "/api/overview", 403}, {"preview", "POST", p.PreviewOrigin + "/api/clients", 403}, {"preview", "GET", p.PreviewOrigin + "/api/overview", 200}} {
		r := httptest.NewRequest(tc.verb, tc.address, nil)
		r.Header.Set("Cf-Access-Authenticated-User-Email", "forged")
		r.Header.Set("X-Console-Nonce", p.token)
		w := httptest.NewRecorder()
		p.route(tc.gate).ServeHTTP(w, r)
		if w.Code != tc.want || strings.Contains(w.Body.String(), p.token) {
			t.Fatal(tc.gate, w.Code)
		}
	}
	p.Auth = "local"
	p.AdminOrigin = "http://127.0.0.1:8082"
	p.Admin = p.Data + "/local"
	for _, origin := range []string{"", "https://manager.example.com", p.AdminOrigin} {
		r := httptest.NewRequest("POST", p.AdminOrigin+"/api/clients", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		if origin != p.AdminOrigin {
			r.Header.Set("X-Console-Nonce", p.token)
		}
		w := httptest.NewRecorder()
		p.route("local").ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("csrf")
		}
	}
	p.PreviewOrigin = p.URL
	if p.validate() == nil {
		t.Fatal("public preview")
	}
}
func TestSignedGateway(t *testing.T) {
	p := fixture(t)
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
	}))
	defer srv.Close()
	p.Auth = "jwt"
	p.Issuer = "https://manager.example.com"
	p.Audience = "example"
	p.JWKS = srv.URL
	p.initVerifier()
	signer, e := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		iss, aud, sub string
		ttl           time.Duration
		status        int
	}{{p.Issuer, p.Audience, "operator", time.Hour, 200}, {"wrong", p.Audience, "operator", time.Hour, 403}, {p.Issuer, "wrong", "operator", time.Hour, 403}, {p.Issuer, p.Audience, "operator", -time.Hour, 403}, {p.Issuer, p.Audience, "", time.Hour, 403}} {
		str, err := jwt.Signed(signer).Claims(map[string]any{"iss": x.iss, "aud": x.aud, "exp": time.Now().Add(x.ttl).Unix(), "sub": x.sub, "type": "app"}).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		p.Auth = "access"
		r := httptest.NewRequest("GET", p.URL+"/api/overview", nil)
		r.Header.Set("Cf-Access-Jwt-Assertion", str)
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		p.route("public").ServeHTTP(w, r)
		if w.Code != x.status {
			t.Fatal(w.Code)
		}
		r.Header.Set("Cf-Access-Jwt-Assertion", str+"broken")
		w = httptest.NewRecorder()
		p.route("public").ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("signature")
		}
	}
}
func TestMetadataAndRecovery(t *testing.T) {
	p := fixture(t)
	ctx := context.Background()
	op := change{Action: "edit", Slug: "example-device", NewSlug: "example-device", Type: "Tablet", Notes: "sample", Label: "Example Tablet", Revision: "one"}
	if _, e := p.update(ctx, op, "operator"); e != nil {
		t.Fatal(e)
	}
	if _, e := p.db.Exec("UPDATE clients SET created=123"); e != nil {
		t.Fatal(e)
	}
	op.NewSlug = "tablet"
	if _, e := p.update(ctx, op, "operator"); e == nil {
		t.Fatal("without confirmation")
	}
	op.Confirm = true
	p.call = func(ctx context.Context, q m.Request) (m.Profile, error) {
		p.inspect = func(context.Context) (m.Snapshot, error) {
			return m.Snapshot{API: m.API, Revision: "two", Receipt: q.Nonce, Clients: []m.Client{{Slug: q.NewSlug, Enabled: true}}}, nil
		}
		return m.Profile{}, errors.New("connection lost")
	}
	if _, e := p.update(ctx, op, "operator"); e == nil {
		t.Fatal("lost response")
	}
	s, e := p.refresh(ctx)
	if e != nil {
		t.Fatal(e)
	}
	v := s.Clients[0]
	if v.Created != 123 || v.Label != op.Label || v.Type != op.Type || v.Notes != op.Notes || v.Slug != op.NewSlug {
		t.Fatal("reconciliation")
	}
	records, e := p.trail("", 0)
	if e != nil || len(records) != 3 || records[0].Result != "applied" || records[0].Action != "rename" {
		t.Fatal("audit")
	}
}
