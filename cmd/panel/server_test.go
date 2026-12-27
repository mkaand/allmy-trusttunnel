package main

import (
	"context"
 "encoding/json"
 "net/http"
 "net"
 "os"
	"crypto/rand"
	"errors"
	m "example.com/tunnelconsole/internal/model"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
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
func TestExternalGateway(t *testing.T) {
	p := fixture(t)
	p.Auth = "proxy"
	if p.validate() != nil {
		t.Fatal("valid proxy settings")
	}
	for _, tc := range []struct {
		address, proto, origin, site string
		want int
	}{
		{p.URL, "https", "", "", 200},
		{p.URL, "http", "", "", 403},
		{p.URL, "", "", "", 403},
		{"https://other.example.com", "https", "", "", 403},
		{p.URL, "https", "https://other.example.com", "", 403},
		{p.URL, "https", "", "cross-site", 403},
	} {
		r := httptest.NewRequest("GET", tc.address+"/api/overview", nil)
		r.Header.Set("X-Forwarded-Proto", tc.proto)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Sec-Fetch-Site", tc.site)
		w := httptest.NewRecorder()
		p.route("public").ServeHTTP(w, r)
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(tc, w.Code)
		}
	}
	for _, mode := range []string{"access", "jwt", ""} {
		p.Auth = mode
		if p.validate() == nil {
			t.Fatal("unsupported mode", mode)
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

func TestPasswordIntentRedaction(t *testing.T) {
 p:=fixture(t)
 secret:="synthetic secret example"
 p.call=func(_ context.Context,q m.Request)(m.Profile,error){
  if q.Password!=secret{t.Fatal("password not forwarded")}
  var data string
  if e:=p.db.QueryRow("SELECT CAST(packet AS TEXT) FROM intent").Scan(&data); e!=nil||strings.Contains(data,secret){t.Fatal("secret persisted")}
  return m.Profile{},nil
 }
 op:=change{Action:"rotate",Slug:"example-device",Password:secret,Revision:"one",Confirm:true}
 if _,e:=p.update(context.Background(),op,"operator");e!=nil{t.Fatal(e)}
}

func TestClientValidationAndSafeFailures(t *testing.T) {
 p:=fixture(t)
 p.Auth="proxy"
 calls:=0
 p.call=func(context.Context,m.Request)(m.Profile,error){calls++;return m.Profile{},m.ExportRejected}
 base:=change{Action:"create",Slug:"new-device",Label:"New Device",Type:"Tablet",Revision:"one",Confirm:true}
 send:=func(op change)(int,m.Failure,string){
  t.Helper()
  data,_:=json.Marshal(op)
  r:=httptest.NewRequest("POST",p.URL+"/api/clients",strings.NewReader(string(data)))
  r.Header.Set("Origin",p.URL);r.Header.Set("X-Forwarded-Proto","https")
  r.Header.Set("Content-Type","application/json");r.Header.Set("X-Console-Nonce",p.token)
  w:=httptest.NewRecorder();p.route("public").ServeHTTP(w,r)
  var result m.FailureResponse
  _=json.Unmarshal(w.Body.Bytes(),&result)
  return w.Code,result.Code,w.Body.String()
 }
 for _,tc:=range []struct{mutate func(*change);want m.Failure}{
  {func(q *change){q.Slug="bad..name"},m.InvalidUsername},
  {func(q *change){q.Slug="example-device"},m.DuplicateUsername},
  {func(q *change){q.Revision="old"},m.StaleRegistry},
  {func(q *change){q.Confirm=false},m.ConfirmationRequired},
  {func(q *change){q.Action="edit";q.Slug="missing";q.NewSlug="fresh"},m.MissingClient},
  {func(q *change){q.Action="edit";q.Slug="example-device";q.NewSlug="bad..name"},m.InvalidUsername},
  {func(q *change){q.Action="enable";q.Slug="example-device"},m.InvalidClientState},
 }{
  op:=base;tc.mutate(&op)
  code,reason,_:=send(op)
  if code!=409||reason!=tc.want{t.Fatal("validation",code,reason,tc.want)}
 }
 if calls!=0{t.Fatal("invalid request reached bridge")}
 code,reason,_:=send(base)
 if code!=409||reason!=m.ExportRejected||calls!=1{t.Fatal("bridge reason lost")}
 p.call=func(context.Context,m.Request)(m.Profile,error){return m.Profile{},errors.New("private backend failure")}
 code,reason,body:=send(base)
 if code!=409||reason!=m.ChangeUnconfirmed||strings.Contains(body,"private backend"){t.Fatal("unsafe error response")}
 // Metadata-only edit does not contact the native bridge mutation API.
 p.call=func(context.Context,m.Request)(m.Profile,error){t.Fatal("metadata edit reached bridge");return m.Profile{},nil}
 edit:=change{Action:"edit",Slug:"example-device",NewSlug:"example-device",Label:"Renamed display",Type:"Phone",Notes:"example",Revision:"one"}
 if code,_,_:=send(edit);code!=200{t.Fatal("metadata edit failed")}
}

func TestBridgeFailureAllowlist(t *testing.T){
 dir:=t.TempDir()
 socket:=filepath.Join(dir,"bridge")
 listener,err:=net.Listen("unix",socket)
 if err!=nil{t.Fatal(err)}
 defer listener.Close()
 srv:=http.Server{Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.WriteHeader(409)
  var q m.Request
  _=json.NewDecoder(r.Body).Decode(&q)
  if q.Slug=="known"{w.Write([]byte(`{"code":"export_rejected"}`));return}
  w.Write([]byte(`{"code":"private details"}`))
 })}
 defer srv.Close()
 go srv.Serve(listener)
 c,err:=newCatalog(filepath.Join(dir,"test.db"),socket)
 if err!=nil{t.Fatal(err)}
 defer c.db.Close()
 for _,tc:=range []struct{slug string;want m.Failure}{{"known",m.ExportRejected},{"unknown",m.ChangeUnconfirmed}}{
  _,err:=c.call(context.Background(),m.Request{Slug:tc.slug})
  if err!=tc.want{t.Fatal("unexpected code",err)}
 }
 _=os.Remove(socket)
}
