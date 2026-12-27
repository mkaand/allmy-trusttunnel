package main

import (
 "context"
 "time"
 m "example.com/tunnelconsole/internal/model"
)
type trafficPoint struct {
 At int64
 Epoch string
 m.Counters
}
// observe is the shared snapshot path for the background collector and overview.
// Callers hold c.lock: a sample exposed by the overview must also be recorded,
// otherwise the bridge cache can hide that observation from the next collector.
func (c *catalog) observe(ctx context.Context) (m.Snapshot, error) {
 s,err:=c.inspect(ctx)
 if err!=nil || s.API!=m.API {return s,m.Invalid}
 // Telemetry storage is best effort; it must not block registry management.
 _=c.recordTraffic(s)
 return s,nil
}
func (c *catalog) collectTraffic(ctx context.Context) {
 c.lock.Lock()
 defer c.lock.Unlock()
 _,_=c.observe(ctx)
}
func (c *catalog) recordTraffic(s m.Snapshot) error {
 if s.Stats.Sampled<=0 || s.Stats.Epoch=="" {return nil}
 tx,err:=c.db.Begin()
 if err!=nil {return err}
 defer tx.Rollback()
 add:=func(slug string,v m.Counters)(int64,error){
  result,err:=tx.Exec("INSERT OR IGNORE INTO traffic(stamp,slug,epoch,sessions,received,sent) VALUES(?,?,?,?,?,?)",s.Stats.Sampled,slug,s.Stats.Epoch,v.Connections,v.Received,v.Sent)
  if err!=nil{return 0,err}
  return result.RowsAffected()
 }
 inserted,err:=add("",s.Stats.Counters)
 if err!=nil{return err}
 // A repeated cached snapshot is already present as one atomic transaction.
 if inserted==0{return nil}
 for _,v:=range s.Clients {
  if count,ok:=s.Stats.Users[v.Slug];ok {if _,err=add(v.Slug,count);err!=nil{return err}}
 }
 // Time and row limits bound storage even with a large client registry.
 if _,err=tx.Exec("DELETE FROM traffic WHERE stamp < unixepoch()-86400 OR rowid <= (SELECT max(rowid)-100000 FROM traffic)");err!=nil{return err}
 return tx.Commit()
}
func (c *catalog) traffic(slug string)([]trafficPoint,error) {
 if slug!="" {
  if !m.Valid(slug){return nil,m.Invalid}
  var present int
  if e:=c.db.QueryRow("SELECT count(*) FROM clients WHERE slug=?",slug).Scan(&present);e!=nil||present!=1{return nil,m.Invalid}
 }
 rows,err:=c.db.Query("SELECT stamp,epoch,sessions,received,sent FROM (SELECT stamp,epoch,sessions,received,sent FROM traffic WHERE slug=? AND stamp>=? ORDER BY stamp DESC LIMIT 720) ORDER BY stamp",slug,time.Now().Unix()-86400)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]trafficPoint{}
 for rows.Next(){
  var p trafficPoint
  if err=rows.Scan(&p.At,&p.Epoch,&p.Connections,&p.Received,&p.Sent);err!=nil{return nil,err}
  out=append(out,p)
 }
 return out,rows.Err()
}
