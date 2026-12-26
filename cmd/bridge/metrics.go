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
func readMetrics(main string) m.Stats {
 var s m.Stats
 cfg,e:=toml.LoadFile(main)
 if e!=nil {return s}
 addr,_:=cfg.Get("metrics.address").(string)
 host,_,e:=net.SplitHostPort(addr)
 if e!=nil || !net.ParseIP(host).IsLoopback() {return s}
 s.Sampled=time.Now().Unix()
 client:=http.Client{Timeout:2*time.Second,Transport:&http.Transport{DisableKeepAlives:true},CheckRedirect:func(*http.Request,[]*http.Request)error{return m.Invalid}}
 if data,e:=getMetrics(&client,addr,"/metrics");e==nil {s.Counters,_=parseMetrics(data)}
 if enabled,_:=cfg.Get("metrics.per_client_metrics").(bool);enabled {
  if data,e:=getMetrics(&client,addr,"/clients");e==nil {s.Users,_=parseUsers(data)}
 }
 return s
}
