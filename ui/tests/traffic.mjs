import {test} from "node:test";
import assert from "node:assert/strict";
import {measuredPoints,rate,speed,counter} from "../src/trafficMath.ts";
test("real v1.3.1 inbound is download, outbound upload for aggregate and clients",()=>{
 for(const [received,sent] of [[9000,3000],[5000,1000]]){
  const rows=[{At:100,Epoch:"a",Received:0,Sent:0},{At:120,Epoch:"a",Received:received,Sent:sent}];
  assert.deepEqual(measuredPoints(rows),[{at:100,down:null,up:null},{at:120,down:received*8/20,up:sent*8/20}]);
  assert.equal(counter(rows[1],"down"),received);
  assert.equal(counter(rows[1],"up"),sent);
 }
});
test("actual intervals, missing samples, epoch changes, decreases and zero",()=>{
 assert.equal(rate(0,2100,21),800);
 assert.equal(rate(10,10,20),0);
 for(const args of [[0,100,40],[0,100,0],[100,0,20],[null,100,20],[0,null,20],[0,100,-1],[0,Number.MAX_SAFE_INTEGER+1,20]])assert.equal(rate(...args),null);
 const rows=[{At:100,Epoch:"a",Received:100,Sent:100},{At:120,Epoch:"b",Received:200,Sent:200},{At:140,Epoch:"b",Received:null,Sent:200},{At:160,Epoch:"b",Received:500,Sent:100},{At:180,Epoch:"",Received:900,Sent:200},{At:220,Epoch:"",Received:1000,Sent:300}];
 assert.deepEqual(measuredPoints(rows).map(p=>[p.down,p.up]),[[null,null],[null,null],[null,0],[null,null],[null,null],[null,null]]);
 assert.equal(speed(1e9),"1.00 Gbps");
 assert.equal(speed(2e6),"2.00 Mbps");
 assert.equal(speed(0),"0.0 Kbps");
});
