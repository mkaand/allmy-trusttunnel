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
func (c *catalog) collectTraffic(ctx context.Context) {
 c.lock.Lock()
 defer c.lock.Unlock()
 s,err:=c.inspect(ctx)
 if err!=nil || s.API!=m.API || s.Stats.Sampled<=0 {return}
 tx,err:=c.db.Begin()
 if err!=nil {return}
 defer tx.Rollback()
 add:=func(slug string,v m.Counters)error{
  _,err:=tx.Exec("INSERT OR IGNORE INTO traffic(stamp,slug,epoch,sessions,received,sent) VALUES(?,?,?,?,?,?)",s.Stats.Sampled,slug,s.Stats.Epoch,v.Connections,v.Received,v.Sent)
  return err
 }
 if add("",s.Stats.Counters)!=nil {return}
 for _,v:=range s.Clients {
  if count,ok:=s.Stats.Users[v.Slug];ok {if add(v.Slug,count)!=nil{return}}
 }
 // Time and row limits bound storage even with a large client registry.
 if _,err=tx.Exec("DELETE FROM traffic WHERE stamp < unixepoch()-86400 OR rowid <= (SELECT max(rowid)-100000 FROM traffic)");err!=nil{return}
 _=tx.Commit()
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
