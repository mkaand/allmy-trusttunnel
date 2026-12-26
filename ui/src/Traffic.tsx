import {useEffect,useRef,useState} from "react";
import type {PointerEvent,KeyboardEvent} from "react";
import {bytes,counter,measuredPoints,niceMax,speed} from "./trafficMath";
import type {Counters,TrafficPoint,RatePoint,Direction} from "./trafficMath";

type Stats = Counters & {Users?:Record<string,Counters>; Sampled?:number; Epoch?:string; Status?:string; ClientStatus?:string};
type Snapshot = {Stats:Stats; Clients:{Slug:string;Label:string}[]; Zone:string; Refreshed:number};
const directions:Direction[]=["down","up"];
const labels={down:"Download",up:"Upload"};
const statusMessage=(s:Stats,scope:string)=>{
  switch(s.Status){
    case "http1_required": return "Telemetry unavailable: TrustTunnel 1.3.1 requires HTTP/1.1 listener settings for its metrics API, even with HTTP/2 enabled. Enabling HTTP/1.1 also changes the public VPN listener. Review upstream compatibility and approve native changes separately.";
    case "unsafe_address": return "Telemetry unavailable: configure metrics on a literal loopback address only.";
    case "unsupported": return "Telemetry unavailable: this endpoint version has not been verified for metrics.";
    case "unconfigured": return "Telemetry unavailable: configure loopback metrics. TrustTunnel 1.3.1 requires HTTP/1.1 listener settings; per-user metrics are opt-in.";
  }
  if(scope && s.ClientStatus==="disabled")return "Per-client telemetry is disabled in the native endpoint; it is opt-in.";
  if(scope && s.ClientStatus==="unavailable")return "Per-client telemetry could not be read.";
  return "Telemetry unavailable for this scope. Check loopback metrics and the HTTP/1.1 compatibility requirement; per-user metrics are opt-in.";
};

function Trend({points,zone}:{points:RatePoint[];zone:string}) {
  const [visible,toggle]=useState({down:true,up:true});
  const [selected,select]=useState<number|null>(null);
  const [width,setWidth]=useState(680);
  const plot=useRef<HTMLDivElement>(null);
  useEffect(()=>{
    const el=plot.current;
    if(!el)return;
    const measure=()=>setWidth(Math.max(220,Math.round(el.clientWidth)));
    measure();
    const observer=new ResizeObserver(measure);
    observer.observe(el);
    return ()=>observer.disconnect();
  },[]);
  const active=selected==null?undefined:points.find(p=>p.at===selected);
  const height=220,left=76,right=width-12,top=18,bottom=185;
  const start=points[0]?.at??0,end=points.at(-1)?.at??start;
  const x=(at:number)=>left+(at-start)/Math.max(1,end-start)*(right-left);
  const max=niceMax(Math.max(0,...points.flatMap(p=>directions.filter(k=>visible[k]).map(k=>p[k]??0))));
  const y=(n:number)=>bottom-n/max*(bottom-top);
  const formatter=new Intl.DateTimeFormat(undefined,{timeZone:zone||"UTC",hour:"2-digit",minute:"2-digit",second:"2-digit",hourCycle:"h23"});
  const stamp=new Intl.DateTimeFormat(undefined,{timeZone:zone||"UTC",dateStyle:"medium",timeStyle:"medium"});
  const path=(k:Direction)=>{
    let d="",pen=false;
    for(const p of points){
      const value=p[k];
      if(value==null){pen=false;continue;}
      d+=(pen?"L":"M")+x(p.at)+","+y(value)+" ";pen=true;
    }
    return d;
  };
  const onPointer=(e:PointerEvent<SVGSVGElement>)=>{
    const rect=e.currentTarget.getBoundingClientRect();
    const position=(e.clientX-rect.left)*width/rect.width;
    const t=start+Math.max(0,Math.min(1,(position-left)/(right-left)))*(end-start);
    const nearest=points.reduce((a,b)=>Math.abs(b.at-t)<Math.abs(a.at-t)?b:a);
    select(nearest.at);
  };
  const onKey=(e:KeyboardEvent<SVGSVGElement>)=>{
    const i=active?points.indexOf(active):points.length-1;
    let next=i;
    if(e.key==="ArrowLeft")next=Math.max(0,i-1);
    else if(e.key==="ArrowRight")next=Math.min(points.length-1,i+1);
    else if(e.key==="Home")next=0;
    else if(e.key==="End")next=points.length-1;
    else if(e.key==="Escape"){select(null);return;}
    else return;
    e.preventDefault();select(points[next].at);
  };
  const tickCount=width<360?2:width<600?3:5;
  return <>
    <div className="traffic-legend" aria-label="Traffic series">
      {directions.map(k=><button type="button" key={k} className={k} aria-pressed={visible[k]} onClick={()=>toggle(v=>({...v,[k]:!v[k]}))}><span aria-hidden="true">●</span> {labels[k]}</button>)}
    </div>
    <div className="traffic-plot" ref={plot}>
      <svg className="traffic-chart" viewBox={`0 0 ${width} ${height}`} role="img" aria-label="Recent measured download and upload bitrate" tabIndex={0}
        onPointerMove={e=>{if(e.pointerType==="mouse"||e.buttons!==0)onPointer(e);}}
        onPointerDown={onPointer} onPointerLeave={e=>{if(e.pointerType==="mouse")select(null);}}
        onKeyDown={onKey} onFocus={()=>select(s=>s??points.at(-1)!.at)} onBlur={()=>select(null)}>
        {[0,.25,.5,.75,1].map(r=><g key={r}><line x1={left} y1={y(max*r)} x2={right} y2={y(max*r)} stroke="currentColor" opacity=".18"/><text x={left-7} y={y(max*r)+4} textAnchor="end">{speed(max*r)}</text></g>)}
        {Array.from({length:tickCount},(_,i)=>{
          const t=start+(end-start)*i/(tickCount-1);
          return <text key={i} x={x(t)} y={bottom+22} textAnchor={i===0?"start":i===tickCount-1?"end":"middle"}>{formatter.format(t*1000)}</text>;
        })}
        {directions.filter(k=>visible[k]).map(k=><g key={k}>
          <path d={path(k)} className={k} fill="none" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round"/>
          {points.map((p,i)=>p[k]!=null&&(points[i-1]?.[k]==null||points[i+1]?.[k]==null)?<circle key={p.at} className={k+" traffic-dot"} cx={x(p.at)} cy={y(p[k]!)} r="2.5"/>:null)}
        </g>)}
        {active&&<g data-testid="traffic-crosshair" pointerEvents="none">
          <line x1={x(active.at)} y1={top} x2={x(active.at)} y2={bottom} stroke="currentColor" strokeDasharray="4 4" opacity=".7"/>
          {directions.filter(k=>visible[k]&&active[k]!=null).map(k=><circle key={k} className={k+" traffic-dot"} cx={x(active.at)} cy={y(active[k]!)} r="4.5"/>)}
        </g>}
      </svg>
      {active&&<div role="tooltip" className="traffic-tooltip" style={{left:Math.max(0,Math.min(width-Math.min(220,width),x(active.at)-110))}}>
        <strong>{stamp.format(active.at*1000)} · {zone||"UTC"}</strong>
        {directions.filter(k=>visible[k]).map(k=><div key={k} className={k}><span>{labels[k]}</span><b>{speed(active[k])}</b></div>)}
        {(!visible.down&&!visible.up)&&<span>Both series hidden</span>}
      </div>}
    </div>
  </>;
}

export function Traffic({snapshot}:{snapshot:Snapshot}) {
  const [client,select]=useState("");
  const selected=snapshot.Clients.some(c=>c.Slug===client)?client:"";
  const current=selected?snapshot.Stats.Users?.[selected]:snapshot.Stats;
  const [history,setHistory]=useState<{scope:string;rows:TrafficPoint[]}>({scope:"",rows:[]});
  useEffect(()=>{
    const controller=new AbortController();
    fetch("/api/traffic?client="+encodeURIComponent(selected),{signal:controller.signal})
      .then(r=>{if(!r.ok)throw Error("history");return r.json();})
      .then(rows=>{if(!controller.signal.aborted)setHistory({scope:selected,rows});})
      .catch(()=>{if(!controller.signal.aborted)setHistory({scope:selected,rows:[]});});
    return ()=>controller.abort();
  },[selected,snapshot.Stats.Sampled,snapshot.Stats.Epoch,snapshot.Refreshed]);
  const series=history.scope===selected?[...history.rows]:[];
  const sampled=snapshot.Stats.Sampled;
  if(sampled&&(!series.length||series.at(-1)!.At<sampled))series.push({...current,At:sampled,Epoch:snapshot.Stats.Epoch??""});
  const points=measuredPoints(series);
  const last=points.at(-1);
  const available=current?.Received!=null||current?.Sent!=null||current?.Connections!=null;
  const fresh=available&&last&&last.at===sampled&&!!snapshot.Stats.Epoch;
  return <section className="card traffic-card"><h3>Live traffic &amp; sessions</h3>
    <label className="traffic-picker">Traffic scope<select value={selected} onChange={e=>select(e.target.value)}><option value="">All clients</option>{snapshot.Clients.map(c=><option key={c.Slug} value={c.Slug}>{c.Label} ({c.Slug})</option>)}</select></label>
    <div className="traffic-totals">
      <div className="line"><span>Active sessions</span><strong>{current?.Connections??"N/A"}</strong></div>
      {directions.map(k=><div className="line" key={k}><span>{labels[k]}</span><strong>{speed(fresh&&counter(current,k)!=null?last?.[k]:null)} · {bytes(counter(current,k))}</strong></div>)}
    </div>
    {!available&&<p className="traffic-warning" role="status">{statusMessage(snapshot.Stats,selected)}</p>}
    {points.some(p=>p.down!=null||p.up!=null)?<Trend key={selected} points={points} zone={snapshot.Zone}/>:available&&<p>Waiting for two valid samples.</p>}
    <small>Refreshes every 20 seconds. Rates are measured averages between samples; totals are endpoint process lifetime counters. History: up to 720 samples, 24 hours and 100,000 rows across all clients. Missing samples and counter resets are not estimated.</small>
  </section>;
}
