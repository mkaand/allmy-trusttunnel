package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	m "example.com/tunnelconsole/internal/model"
	"fmt"
	"github.com/skip2/go-qrcode"
	"os"
	"path/filepath"
	"testing"
)

func sample(t *testing.T) pair {
	a, _ := parse(nil)
	row := entry("example-device")
	row.Set("extra", "keep")
	a.rows = append(a.rows, row, entry("other"))
	a.root.Set("option", true)
	data, e := a.encode()
	if e != nil {
		t.Fatal(e)
	}
	return pair{Live: data}
}
func req(p pair, action, slug, next string) m.Request {
	var b [16]byte
	rand.Read(b[:])
	return m.Request{Nonce: fmt.Sprintf("%x", b), Action: action, Slug: slug, NewSlug: next, Confirm: true, Revision: p.fingerprint()}
}
func TestLifecycle(t *testing.T) {
	p := sample(t)
	original, _ := parse(p.Live)
	secret := original.rows[0].Get("password")
	for _, bad := range []string{"other", "../oops", "A", ""} {
		if _, e := p.edit(req(p, "rename", "example-device", bad)); e == nil {
			t.Fatal("invalid rename")
		}
	}
	apply := func(op, name, to string) {
		t.Helper()
		var err error
		p, err = p.edit(req(p, op, name, to))
		if err != nil {
			t.Fatal(op, err)
		}
	}
	apply("create", "new", "")
	apply("rename", "example-device", "tablet")
	apply("disable", "tablet", "")
	prior := p.Live
	apply("rename", "tablet", "pad")
	if !bytes.Equal(prior, p.Live) {
		t.Fatal("live touched")
	}
	apply("enable", "pad", "")
	reg, _ := parse(p.Live)
	if len(reg.rows) != 3 || reg.root.Get("option") != true || reg.rows[0].Get("password") != original.rows[1].Get("password") || reg.rows[2].Get("extra") != "keep" || reg.rows[2].Get("password") != secret {
		t.Fatal("preservation")
	}
	apply("rotate", "pad", "")
	reg, _ = parse(p.Live)
	if reg.rows[2].Get("password") == secret {
		t.Fatal("rotation")
	}
	for _, slug := range []string{"pad", "new", "other"} {
		apply("delete", slug, "")
	}
	clients, e := p.inspect()
	if e != nil || len(clients) != 0 {
		t.Fatal("closed registry")
	}
	apply("create", "new", "")
}
func TestRecovery(t *testing.T) {
	dir := t.TempDir()
	n := 0
	s := store{filepath.Join(dir, "registry"), dir, func(pair) error { return nil }, func() error {
		n++
		if n == 1 {
			return m.Invalid
		}
		return nil
	}}
	p := sample(t)
	if write(s.path, p.Live) != nil {
		t.Fatal("write")
	}
	q := req(p, "disable", "other", "")
	if s.commit(q) == nil || n != 2 {
		t.Fatal("rollback")
	}
	now, _ := s.load()
	if now.fingerprint() != p.fingerprint() {
		t.Fatal("changed")
	}
	next, _ := p.edit(q)
	j, _ := json.Marshal(journal{p, next, q.Nonce})
	if write(s.file("pending"), j) != nil || s.place(p, next) != nil || s.recover() != nil {
		t.Fatal("crash recovery")
	}
	if s.commit(q) != nil || s.receipt() != q.Nonce || s.commit(q) == nil {
		t.Fatal("receipt")
	}
	if _, err := os.Stat(s.file("pending")); !os.IsNotExist(err) {
		t.Fatal("pending")
	}
}
func TestExportIntegration(t *testing.T) {
	path := os.Getenv("EP_TEST_SETTINGS")
	if path == "" {
		t.Skip("requires a local endpoint")
	}
	raw, e := os.ReadFile(path)
	var c Settings
	if e != nil || json.Unmarshal(raw, &c) != nil || c.discover() != nil {
		t.Fatal("discovery")
	}
	c.State = t.TempDir()
	c.Observe = false
	p := sample(t)
	out, e := c.generate(p, "example-device")
	if e != nil {
		t.Fatal("official export", e)
	}
	if png, e := qrcode.Encode(out.URI, qrcode.High, 480); e != nil || len(png) < 100 {
		t.Fatal("local QR")
	}
}

func TestCustomPasswordAndDisabledEdit(t *testing.T) {
 dir:=t.TempDir()
 restarts,checks:=0,0
 s:=store{filepath.Join(dir,"registry"),dir,func(pair)error{checks++;return nil},func()error{restarts++;return nil}}
 p:=sample(t)
 if write(s.path,p.Live)!=nil{t.Fatal("write")}
 if s.commit(req(p,"disable","other",""))!=nil{t.Fatal("disable")}
 p,_=s.load()
 q:=req(p,"rotate","other","")
 q.Password="synthetic passphrase example"
 if s.commit(q)!=nil{t.Fatal("rotate")}
 next,_:=s.load()
 r,_:=parse(next.Disabled)
 if restarts!=1||checks!=1||!bytes.Equal(p.Live,next.Live)||r.rows[0].Get("password")!=q.Password{t.Fatal("disabled edit touched live or lost password")}
 q=req(next,"rotate","other","")
 q.Password="short"
 if s.commit(q)==nil{t.Fatal("weak supplied password accepted")}
}
