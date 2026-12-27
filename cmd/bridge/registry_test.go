package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	m "example.com/tunnelconsole/internal/model"
	"fmt"
	"github.com/skip2/go-qrcode"
	"os"
	"net/http"
	"net/http/httptest"
	"strings"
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
	s := store{filepath.Join(dir, "registry"), dir, func(pair,string) error { return nil }, func() error {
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
	c.Profile = "Legacy custom name must not be exported"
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
 s:=store{filepath.Join(dir,"registry"),dir,func(pair,string)error{checks++;return nil},func()error{restarts++;return nil}}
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


// Old installations may still carry Observe:true. It must not disable normal
// client management; only the supported endpoint check and request validation apply.
func TestLegacyObserveDoesNotBlockManagement(t *testing.T) {
 for _, raw := range []string{`{}`, `{"Observe":true}`, `{"Observe":false}`} {
  t.Run(raw,func(t *testing.T){
   dir:=t.TempDir()
   var c Settings
   dec:=json.NewDecoder(strings.NewReader(raw))
   dec.DisallowUnknownFields()
   if err:=dec.Decode(&c);err!=nil{t.Fatal(err)}
   c.Install=dir
   c.Executable=filepath.Join(dir,"endpoint")
   if err:=os.WriteFile(c.Executable,[]byte("#!/bin/sh\nprintf '1.3.1\\n'\n"),0700);err!=nil{t.Fatal(err)}
   activated:=0
   db:=store{filepath.Join(dir,"registry"),dir,func(pair,string)error{return nil},func()error{activated++;return nil}}
   p:=sample(t)
   if err:=write(db.path,p.Live);err!=nil{t.Fatal(err)}
   b:=broker{config:c,db:db}
   send:=func(q m.Request)int{
    payload,err:=json.Marshal(q);if err!=nil{t.Fatal(err)}
    w:=httptest.NewRecorder()
    b.serve(w,httptest.NewRequest(http.MethodPost,"/v1/clients",bytes.NewReader(payload)))
    return w.Code
   }
   if got:=send(req(p,"disable","other",""));got!=http.StatusOK{t.Fatalf("management rejected: %d",got)}
   next,err:=db.load();if err!=nil{t.Fatal(err)}
   clients,err:=next.inspect();if err!=nil{t.Fatal(err)}
   if activated!=1||len(clients)!=2||clients[1].Slug!="other"||clients[1].Enabled{t.Fatal("management did not apply")}
   if err:=os.WriteFile(c.Executable,[]byte("#!/bin/sh\nprintf '1.4.0\\n'\n"),0700);err!=nil{t.Fatal(err)}
   if got:=send(req(next,"enable","other",""));got!=http.StatusConflict||activated!=1{t.Fatal("unsupported endpoint accepted")}
  })
 }
}

func TestCreateAndEditValidationTarget(t *testing.T) {
 dir:=t.TempDir()
 p:=sample(t)
 var targets []string
 activated:=0
 s:=store{filepath.Join(dir,"registry"),dir,func(candidate pair,target string)error{
  targets=append(targets,target)
  rows,err:=candidate.inspect()
  if err!=nil{return err}
  if target!="" {
   for _,row:=range rows{if row.Slug==target&&row.Enabled{return nil}}
   return m.Invalid
  }
  return nil
 },func()error{activated++;return nil}}
 if err:=write(s.path,p.Live);err!=nil{t.Fatal(err)}
 apply:=func(action,slug,newSlug string){
  t.Helper()
  if err:=s.commit(req(p,action,slug,newSlug));err!=nil{t.Fatal(action,err)}
  p,_=s.load()
 }
 apply("create","new-device","")
 apply("rename","new-device","renamed")
 apply("rotate","renamed","")
 apply("disable","renamed","")
 apply("rename","renamed","paused-device")
 apply("rotate","paused-device","")
 apply("enable","paused-device","")
 if strings.Join(targets,",")!="new-device,renamed,renamed,,paused-device"||activated!=5{t.Fatal("wrong validation target or unnecessary activation",targets,activated)}
 orig,_:=parse(p.Live)
 if len(orig.rows)!=3 {t.Fatal("existing clients not preserved")}
 if got:=s.commit(req(p,"create","other",""));got!=m.DuplicateUsername{t.Fatal("duplicate code",got)}
 stale:=req(p,"create","fresh","");stale.Revision="stale"
 if got:=s.commit(stale);got!=m.StaleRegistry{t.Fatal("stale code",got)}
 if activated!=5{t.Fatal("rejected change activated endpoint")}
}

func TestCreateFailureCodes(t *testing.T) {
 for _,mode:=range []string{"export","activation","recovery"}{
  t.Run(mode,func(t *testing.T){
   dir:=t.TempDir()
   p:=sample(t)
   activations:=0
   s:=store{filepath.Join(dir,"registry"),dir,func(pair,string)error{
    if mode=="export"{return fmt.Errorf("private exporter details")}
    return nil
   },func()error{
    activations++
    if mode=="recovery"||activations==1{return m.Invalid}
    return nil
   }}
   if err:=write(s.path,p.Live);err!=nil{t.Fatal(err)}
   got:=s.commit(req(p,"create","new-device",""))
   want:=map[string]m.Failure{"export":m.ExportRejected,"activation":m.ActivationRolledBack,"recovery":m.RecoveryRequired}[mode]
   if got!=want{t.Fatal("safe failure code",got)}
   now,err:=s.load()
   if err!=nil||now.fingerprint()!=p.fingerprint(){t.Fatal("registry not restored")}
   if mode=="export"&&activations!=0{t.Fatal("preflight activated endpoint")}
   _,err=os.Stat(s.file("pending"))
   if mode=="recovery" {
    if err!=nil{t.Fatal("failed recovery must keep journal")}
   }else if !os.IsNotExist(err){t.Fatal("unexpected pending journal")}
  })
 }
}
