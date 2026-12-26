import {useEffect,useState} from "react";
type Counters = {Connections?: number | null; Received?: number | null; Sent?: number | null};
type Stats = Counters & {Users?: Record<string,Counters>; Sampled?: number; Epoch?:string};
type TrafficPoint = Counters & {At:number; Epoch:string};
type Snapshot = {Stats:Stats; Clients:{Slug:string;Label:string}[]};
const bytes = (n?:number|null) => {
  if(n == null) return "N/A";
  const i = Math.min(4, Math.floor(Math.log(Math.max(n,1))/Math.log(1000)));
  return (n/1000**i).toFixed(i?1:0)+" "+["B","KB","MB","GB","TB"][i];
};
const speed = (n?:number|null) => n == null ? "N/A" : n>=1e6 ? (n/1e6).toFixed(2)+" Mbps" : (n/1000).toFixed(1)+" Kbps";
export function rate(a:number|null|undefined,b:number|null|undefined,dt:number) {
  return a==null||b==null||b<a||dt<=0||dt>90 ? null : (b-a)*8/dt;
}
export function Traffic({snapshot}:{snapshot:Snapshot}) {
  const [client,select]=useState("");
  const selected = snapshot.Clients.some(c=>c.Slug===client)?client:"";
  const pick=(s:Stats):Counters|undefined=>selected?s.Users?.[selected]:s;
  const current=pick(snapshot.Stats);
  const [history,setHistory]=useState<{scope:string; rows:TrafficPoint[]}>({scope:"",rows:[]});
  useEffect(()=>{
    const controller=new AbortController();
    fetch("/api/traffic?client="+encodeURIComponent(selected),{signal:controller.signal})
      .then(r=>{if(!r.ok)throw Error("history");return r.json();})
      .then(rows=>{if(!controller.signal.aborted)setHistory({scope:selected,rows});})
      .catch(()=>{if(!controller.signal.aborted)setHistory({scope:selected,rows:[]});});
    return ()=>controller.abort();
  },[selected,snapshot.Stats.Sampled,snapshot.Stats.Epoch]);
  const series=history.scope===selected?[...history.rows]:[];
  if(current&&snapshot.Stats.Sampled&&(!series.length||series.at(-1)!.At<snapshot.Stats.Sampled))
    series.push({...current,At:snapshot.Stats.Sampled,Epoch:snapshot.Stats.Epoch??""});
  const points=series.slice(1).map((b,i)=>{
    const a=series[i], dt=a.Epoch && a.Epoch===b.Epoch ? b.At-a.At : 0;
    return {at:b.At, down:rate(a.Sent,b.Sent,dt), up:rate(a.Received,b.Received,dt)};
  });
  const last=points.at(-1);
  const max=Math.max(1000,...points.flatMap(p=>[p.down??0,p.up??0]));
  const start=points[0]?.at??0,end=last?.at??start;
  const path=(k:"up"|"down")=>{
    let d="",pen=false;
    for(const p of points){const v=p[k];if(v==null){pen=false;continue;}
      const x=48+((p.at-start)/Math.max(1,end-start))*306, y=106-v/max*88;
      d+=(pen?"L":"M")+x+","+y+" ";pen=true;
    }return d;
  };
  const available=current?.Received!=null||current?.Sent!=null||current?.Connections!=null;
  return <section className="card"><h3>Live traffic &amp; sessions</h3>
    <label className="traffic-picker">Traffic scope<select value={selected} onChange={e=>select(e.target.value)}><option value="">All clients</option>{snapshot.Clients.map(c=><option key={c.Slug} value={c.Slug}>{c.Label} ({c.Slug})</option>)}</select></label>
    <div className="line"><span>Active sessions</span><strong>{current?.Connections??"N/A"}</strong></div>
    <div className="line"><span>Download</span><strong>{speed(available&&last && last.at===snapshot.Stats.Sampled?last.down:null)} · {bytes(current?.Sent)}</strong></div>
    <div className="line"><span>Upload</span><strong>{speed(available&&last && last.at===snapshot.Stats.Sampled?last.up:null)} · {bytes(current?.Received)}</strong></div>
    {available && points.some(p=>p.down!=null||p.up!=null)? <><svg className="traffic-chart" viewBox="0 0 360 126" role="img" aria-label="Recent measured download and upload bitrate">
      {[18,62,106].map((y,i)=><g key={y}><line x1="48" y1={y} x2="354" y2={y} stroke="currentColor" opacity=".18"/><text x="2" y={y+3}>{speed(max*(2-i)/2)}</text></g>)}
      <path d={path("down")} className="down" fill="none" strokeWidth="2"/><path d={path("up")} className="up" fill="none" strokeWidth="2"/><text x="48" y="122">Earlier</text><text x="330" y="122">Now</text></svg><div className="traffic-legend"><span className="down">● Download</span><span className="up">● Upload</span></div></>:<p>{available?"Waiting for two valid samples.":"Telemetry unavailable. Enable loopback metrics in the endpoint configuration; per-user metrics are opt-in."}</p>}
    <small>Refreshes every 20 seconds. History shows up to 720 stored samples and is capped at 24 hours and 100,000 rows across all clients. Counters are endpoint process lifetime totals; reset after restart. Missing samples are not estimated.</small>
  </section>;
}
