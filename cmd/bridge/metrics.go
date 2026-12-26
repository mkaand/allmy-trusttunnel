package main

import (
 "encoding/json"
 "io"
 "net"
 "net/http"
 "strconv"
 "strings"
 "time"
 m "example.com/tunnelconsole/internal/model"
 "github.com/pelletier/go-toml"
)

const maxMetrics = 2 << 20

func getMetrics(client *http.Client, address, path string) ([]byte, error) {
 res, err := client.Get("http://"+address+path)
 if err != nil { return nil, err }
 defer res.Body.Close()
 if res.StatusCode != http.StatusOK { return nil, m.Invalid }
 b, err := io.ReadAll(io.LimitReader(res.Body,maxMetrics+1))
 if err != nil || len(b)>maxMetrics { return nil,m.Invalid }
 return b,nil
}
func parseMetrics(data []byte) (m.Counters,error) {
 var c m.Counters
 seen:=map[string]bool{}
 for _, line := range strings.Split(string(data),"\n") {
  f:=strings.Fields(line)
  if len(f)==0 || strings.HasPrefix(f[0],"#") {continue}
  name:=strings.SplitN(f[0],"{",2)[0]
  var dst **int64
  switch name {
  case "client_sessions": dst=&c.Connections
  case "inbound_traffic_bytes": dst=&c.Received
  case "outbound_traffic_bytes": dst=&c.Sent
  default: continue
  }
  if len(f)!=2 || seen[f[0]] {return m.Counters{},m.Invalid}
  seen[f[0]]=true
  n,e:=strconv.ParseInt(f[1],10,64)
  if e!=nil || n<0 {return m.Counters{},m.Invalid}
  if *dst==nil { *dst=new(int64) }
  if n>int64(^uint64(0)>>1)-**dst {return m.Counters{},m.Invalid}
  **dst+=n
 }
 return c,nil
}
func parseUsers(data []byte) (map[string]m.Counters,error) {
 var rows []struct { Username string; Sessions, Inbound, Outbound *int64 }
 if json.Unmarshal(data,&rows)!=nil || rows==nil || len(rows)>4000 {return nil,m.Invalid}
 out:=make(map[string]m.Counters)
 for _,v:=range rows {
  if !m.Valid(v.Username) {continue}
  if _,exists:=out[v.Username];exists || v.Sessions==nil || v.Inbound==nil || v.Outbound==nil || *v.Sessions<0 || *v.Inbound<0 || *v.Outbound<0 {return nil,m.Invalid}
  out[v.Username]=m.Counters{Connections:v.Sessions,Received:v.Inbound,Sent:v.Outbound}
 }
 return out,nil
}
// Protocols describe configuration only; profile export and the verified TLS probe remain HTTP/2.
func configuredProtocols(cfg *toml.Tree) []string {
 var protocols []string
 if cfg == nil {return protocols}
 for _, p := range []struct{key, name string}{{"http1","http1"},{"http2","http2"},{"quic","http3"}} {
  if _, ok := cfg.Get("listen_protocols."+p.key).(*toml.Tree); ok {protocols=append(protocols,p.name)}
 }
 return protocols
}

func metricsAddress(cfg *toml.Tree, version string) (string,string) {
 if cfg==nil {return "", "unavailable"}
 if strings.TrimPrefix(version,"v")!="1.3.1" {return "", "unsupported"}
 if !cfg.Has("metrics") {return "", "unconfigured"}
 addr,_:=cfg.Get("metrics.address").(string)
 host,port,e:=net.SplitHostPort(addr)
 n,pe:=strconv.Atoi(port)
 if e!=nil || pe!=nil || n<1 || n>65535 || !net.ParseIP(host).IsLoopback() {return "", "unsafe_address"}
 // v1.3.1 metrics.rs constructs Http1Codec; its constructor unwraps HTTP/1 settings.
 // Never query this known-broken combination or change the native configuration.
 if _,ok:=cfg.Get("listen_protocols.http1").(*toml.Tree);!ok {return "", "http1_required"}
 return addr,"available"
}

func readMetrics(cfg *toml.Tree, version string) m.Stats {
 var s m.Stats
 addr,status:=metricsAddress(cfg,version)
 s.Status=status
 if status!="available" {return s}
 s.Status="unavailable"
 s.ClientStatus="disabled"
 client:=http.Client{Timeout:2*time.Second,Transport:&http.Transport{DisableKeepAlives:true},CheckRedirect:func(*http.Request,[]*http.Request)error{return m.Invalid}}
 if data,e:=getMetrics(&client,addr,"/metrics");e==nil {
  if c,e:=parseMetrics(data);e==nil {s.Counters=c; s.Status="available"}
 }
 if enabled,_:=cfg.Get("metrics.per_client_metrics").(bool);enabled {
  s.ClientStatus="unavailable"
  if data,e:=getMetrics(&client,addr,"/clients");e==nil {if u,e:=parseUsers(data);e==nil {s.Users=u;s.ClientStatus="available"}}
 }
 if s.Status=="available" || s.ClientStatus=="available" {s.Sampled=time.Now().Unix()}
 return s
}
