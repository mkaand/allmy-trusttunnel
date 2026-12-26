package main
import ("testing";"encoding/json";m "example.com/tunnelconsole/internal/model")
func TestMetrics(t *testing.T) {
 c,e:=parseMetrics([]byte("client_sessions{protocol_type=\"http2\"} 2\nclient_sessions{protocol_type=\"http1\"} 1\ninbound_traffic_bytes{protocol_type=\"http2\"} 100\noutbound_traffic_bytes{protocol_type=\"http2\"} 200\n"))
 if e!=nil||*c.Connections!=3||*c.Received!=100||*c.Sent!=200 {t.Fatal("aggregate")}
 c,e=parseMetrics([]byte("client_sessions 2\nclient_sessions 3\n"))
 if e==nil||c.Connections!=nil {t.Fatal("duplicate must fail")}
 u,e:=parseUsers([]byte(`[{"username":"sample","ip":"192.0.2.10","sessions":0,"inbound":0,"outbound":42}]`))
 if e!=nil||*u["sample"].Sent!=42||*u["sample"].Connections!=0 {t.Fatal("user counters")}
 b,_:=json.Marshal(m.Stats{Users:u})
 if string(b)=="" || json.Valid(b)==false {t.Fatal("json")}
 if _,e=parseUsers([]byte(`[{"username":"sample","sessions":0,"inbound":0}]`));e==nil {t.Fatal("missing is not zero")}
}
