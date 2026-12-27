package main

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 m "example.com/tunnelconsole/internal/model"
 "github.com/pelletier/go-toml"
)

func TestMetrics(t *testing.T) {
 // v1.3.1 tunnel.rs sends peer->client to Incoming/inbound (download),
 // and client->peer to Outgoing/outbound (upload). Raw fields stay stable.
 c,e:=parseMetrics([]byte("client_sessions{protocol_type=\"HTTP2\"} 2\nclient_sessions{protocol_type=\"HTTP1\"} 1\ninbound_traffic_bytes{protocol_type=\"HTTP2\"} 100\ninbound_traffic_bytes{protocol_type=\"HTTP1\"} 50\noutbound_traffic_bytes{protocol_type=\"HTTP2\"} 200\ninbound_traffic_bytes_per_user{username=\"sample\"} 999\noutbound_traffic_bytes_per_user{username=\"sample\"} 999\n"))
 if e!=nil||*c.Connections!=3||*c.Received!=150||*c.Sent!=200 {t.Fatal("aggregate protocol sum, not user sum")}
 c,e=parseMetrics([]byte("client_sessions 2\nclient_sessions 3\n"))
 if e==nil||c.Connections!=nil {t.Fatal("duplicate must fail")}
 c,e=parseMetrics([]byte("client_sessions 0\n"))
 if e!=nil||c.Received!=nil||c.Sent!=nil||*c.Connections!=0 {t.Fatal("missing is not zero")}
 u,e:=parseUsers([]byte(`[{"username":"sample","ip":"192.0.2.10","sessions":0,"inbound":150,"outbound":42}]`))
 if e!=nil||*u["sample"].Received!=150||*u["sample"].Sent!=42||*u["sample"].Connections!=0 {t.Fatal("user counters")}
 b,_:=json.Marshal(m.Stats{Users:u})
 if !json.Valid(b)||strings.Contains(string(b),"192.0.2.10"){t.Fatal("IP must not be exposed")}
 if _,e=parseUsers([]byte(`[{"username":"sample","sessions":0,"inbound":0}]`));e==nil {t.Fatal("missing is not zero")}
}
func TestMetricsCompatibility(t *testing.T) {
 parse:=func(s string)*toml.Tree{t.Helper();c,e:=toml.Load(s);if e!=nil{t.Fatal(e)};return c}
 h2:="[listen_protocols.http2]\n"
 h1:="[listen_protocols.http1]\n"
 metrics:="[metrics]\naddress=\"127.0.0.1:1987\"\n"
 for _,tc:=range []struct{cfg,version,status string}{
  {h2,"1.3.1","unconfigured"},
  {h2+metrics,"1.3.1","http1_required"},
  {h2+h1+strings.Replace(metrics,"127.0.0.1","192.0.2.10",1),"1.3.1","unsafe_address"},
  {h2+h1+metrics,"1.4.0","unsupported"},
 } {
  s:=readMetrics(parse(tc.cfg),tc.version)
  if s.Status!=tc.status||s.Sampled!=0||s.Received!=nil {t.Fatalf("compatibility: %s",s.Status)}
 }
 protocols:=configuredProtocols(parse(h2+h1+"[listen_protocols.quic]\n"))
 if strings.Join(protocols,",")!="http1,http2,http3" {t.Fatal("listener codecs")}
 requests:=0
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  requests++
  if r.URL.Path=="/metrics" {w.Write([]byte("inbound_traffic_bytes{protocol_type=\"HTTP2\"} 123\noutbound_traffic_bytes{protocol_type=\"HTTP2\"} 456\n"));return}
  if r.URL.Path=="/clients" {w.Write([]byte(`[{"username":"sample","sessions":1,"inbound":100,"outbound":300}]`));return}
  http.NotFound(w,r)
 }))
 defer srv.Close()
 cfg:=parse(h2+h1+"[metrics]\naddress=\""+strings.TrimPrefix(srv.URL,"http://")+"\"\nper_client_metrics=true\n")
 s:=readMetrics(cfg,"v1.3.1")
 if s.Status!="available"||s.ClientStatus!="available"||s.Sampled<=0||*s.Received!=123||*s.Sent!=456||*s.Users["sample"].Received!=100||*s.Users["sample"].Sent!=300||requests!=2 {t.Fatal("verified metric schema")}
}
