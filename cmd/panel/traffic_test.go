package main
import("context";"testing";"time";m "example.com/tunnelconsole/internal/model")
func TestTrafficHistory(t *testing.T){
 p:=fixture(t)
 n:=int64(42)
 s:=m.Snapshot{API:m.API,Clients:[]m.Client{{Slug:"example-device"}},Stats:m.Stats{Sampled:time.Now().Unix(),Epoch:"epoch",Counters:m.Counters{Received:&n},Users:map[string]m.Counters{"example-device":{Sent:&n}}}}
 p.inspect=func(context.Context)(m.Snapshot,error){return s,nil}
 if _,e:=p.refresh(context.Background());e!=nil{t.Fatal(e)}
 p.collectTraffic(context.Background());p.collectTraffic(context.Background())
 a,e:=p.traffic("");if e!=nil||len(a)!=1||a[0].Received==nil||*a[0].Received!=42||a[0].Sent!=nil{t.Fatal("aggregate history")}
 b,e:=p.traffic("example-device");if e!=nil||len(b)!=1||b[0].Sent==nil||*b[0].Sent!=42{t.Fatal("client history")}
 if _,e=p.traffic("unknown");e==nil{t.Fatal("unknown user")}
}
