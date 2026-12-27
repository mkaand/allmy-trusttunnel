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

func TestOverviewAndCollectorShareTrafficHistory(t *testing.T) {
 p:=fixture(t)
 ctx:=context.Background()
 now:=time.Now().Unix()
 received,sent:=int64(100),int64(50)
 snapshot:=m.Snapshot{API:m.API,Clients:[]m.Client{{Slug:"example-device"}},Stats:m.Stats{Sampled:now-40,Epoch:"epoch",Counters:m.Counters{Received:&received,Sent:&sent},Users:map[string]m.Counters{"example-device":{Received:&received,Sent:&sent}}}}
 p.inspect=func(context.Context)(m.Snapshot,error){return snapshot,nil}
 p.collectTraffic(ctx)
 // The overview sees the middle sample before the collector. A subsequent
 // collection may observe only the newer sample.
 snapshot.Stats.Sampled=now-20
 received,sent=200,75
 if _,err:=p.refresh(ctx);err!=nil{t.Fatal(err)}
 snapshot.Stats.Sampled=now
 received,sent=300,75
 p.collectTraffic(ctx)
 p.collectTraffic(ctx)
 if _,err:=p.refresh(ctx);err!=nil{t.Fatal(err)}
 for _,scope:=range []string{"","example-device"}{
  rows,err:=p.traffic(scope)
  if err!=nil||len(rows)!=3{t.Fatalf("%q: expected three distinct samples, got %v %v",scope,rows,err)}
  for i,row:=range rows{
   if row.At!=now-40+int64(i)*20||row.Epoch!="epoch"||row.Received==nil||*row.Received!=int64(100+i*100){t.Fatalf("%q: sample %d: %+v",scope,i,row)}
  }
 }
 // An unavailable scrape must not create a fabricated measurement.
 snapshot.Stats.Sampled=now+20
 snapshot.Stats.Epoch=""
 p.collectTraffic(ctx)
 rows,err:=p.traffic("")
 if err!=nil||len(rows)!=3{t.Fatal("invalid sample inserted",rows,err)}
}
