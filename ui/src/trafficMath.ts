// TrustTunnel v1.3.1: pipe.rs defines Incoming as peer -> client (download).
// tunnel.rs records Incoming as inbound and Outgoing as outbound. Keep the raw
// Received/Sent fields stable so pre-v0.1.4 history gets the corrected labels too.
export type Counters = {Connections?: number | null; Received?: number | null; Sent?: number | null};
export type TrafficPoint = Counters & {At:number; Epoch:string};
export type RatePoint = {at:number; down:number|null; up:number|null};
export type Direction = "down"|"up";
export const counter = (c:Counters|undefined, direction:Direction) => direction==="down"?c?.Received:c?.Sent;
export const MAX_INTERVAL = 35; // 20s nominal, tolerate jitter but never bridge a missing 40s sample.
export function rate(a:number|null|undefined,b:number|null|undefined,dt:number) {
  return a==null||b==null||!Number.isSafeInteger(a)||!Number.isSafeInteger(b)||a<0||b<a||!Number.isFinite(dt)||dt<=0||dt>MAX_INTERVAL ? null : (b-a)*8/dt;
}
export function measuredPoints(rows:TrafficPoint[]):RatePoint[] {
  return rows.map((b,i)=>{
    const a=rows[i-1];
    const dt=a?.Epoch && a.Epoch===b.Epoch ? b.At-a.At : 0;
    return {at:b.At,down:rate(counter(a,"down"),counter(b,"down"),dt),up:rate(counter(a,"up"),counter(b,"up"),dt)};
  });
}
// The history request can finish after a newer collector sample, or before the
// snapshot has been recorded. Merge by timestamp and use the newest real row
// for the chart and totals together; never replace missing live telemetry with
// historical measurements when the current scope is unavailable.
export function reconcileTraffic(history:TrafficPoint[],current:Counters|undefined,sampled?:number,epoch?:string) {
  const rows=history.filter(p=>p.At!==sampled||!sampled);
  if(sampled&&epoch)rows.push({...current,At:sampled,Epoch:epoch});
  rows.sort((a,b)=>a.At-b.At);
  const series=rows.slice(-720);
  const valid=!!sampled&&!!epoch&&(current?.Received!=null||current?.Sent!=null||current?.Connections!=null);
  return {series,live:valid?series.at(-1):undefined};
}
export function speed(n?:number|null) {
  if(n==null) return "N/A";
  if(n>=1e9) return (n/1e9).toFixed(2)+" Gbps";
  if(n>=1e6) return (n/1e6).toFixed(2)+" Mbps";
  return (n/1000).toFixed(1)+" Kbps";
}
export function bytes(n?:number|null) {
  if(n==null) return "N/A";
  const i=Math.min(4,Math.floor(Math.log(Math.max(n,1))/Math.log(1000)));
  return (n/1000**i).toFixed(i?1:0)+" "+["B","KB","MB","GB","TB"][i];
}
export function niceMax(n:number) {
  if(n<=1000) return 1000;
  const p=10**Math.floor(Math.log10(n));
  return ([1,2,5,10].find(v=>v*p>=n)??10)*p;
}
