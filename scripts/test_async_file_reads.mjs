import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {test} from 'node:test';
import {runInNewContext} from 'node:vm';
const index = readFileSync(new URL('../overlay/web/index.html', import.meta.url), 'utf8');
const begin = index.indexOf('      asyncReadFile: async function(');
const end = index.indexOf('      syncReadBase64: function(', begin);
assert.ok(begin > 0 && end > begin);
const source = `({${index.slice(begin, end)}}).asyncReadFile`;
const fixture = Uint8Array.from({length:4096}, (_,i)=>i%251);
function bridge(respond){const requests=[];let bytesSent=0;return {requests,get bytesSent(){return bytesSent;},read:runInNewContext(source,{Uint8Array,fetch:async(url,init)=>{requests.push({url,init});const response=await respond(url,init);if(response.body){const body=await response.clone().arrayBuffer();bytesSent+=body.byteLength;}return response;},XMLHttpRequest:class{constructor(){throw Error('Synchronous XHR must not be used')}}})};}
function serve(url,init){
 if(url.startsWith('/api/fs/stat'))return Response.json({exists:true,isDir:false,size:fixture.length,mtimeMs:1234});
 const range=init.headers.Range;
 if(!range)return new Response(fixture,{headers:{'X-File-Mtime':'1234'}});
 const match=/^bytes=(\d+)-(\d*)$/.exec(range);assert.ok(match);
 const start=Number(match[1]),last=match[2]?Math.min(Number(match[2]),fixture.length-1):fixture.length-1;
 if(start>=fixture.length)return new Response(null,{status:416,headers:{'Content-Range':`bytes */${fixture.length}`,'X-File-Mtime':'1234'}});
 return new Response(fixture.slice(start,last+1),{status:206,headers:{'Content-Range':`bytes ${start}-${last}/${fixture.length}`,'X-File-Mtime':'1234'}});
}
test('header probe sends one async Range request and transfers only requested bytes',async()=>{
 const b=bridge(serve);const r=await b.read('/data/rules/big.mrs',0,512);
 assert.equal(b.requests.length,1);assert.equal(b.requests[0].init.headers.Range,'bytes=0-511');assert.equal(b.requests[0].init.cache,'no-store');assert.equal(b.bytesSent,512);assert.deepEqual(r.bytes,fixture.slice(0,512));assert.equal(r.size,4096);assert.equal(r.complete,false);assert.equal(r.mtimeMs,1234);
});
test('offsets are exclusive at the end and open-ended ranges reach EOF',async()=>{
 const b=bridge(serve);assert.deepEqual((await b.read('/data/a',700,800)).bytes,fixture.slice(700,800));assert.equal(b.requests[0].init.headers.Range,'bytes=700-799');assert.deepEqual((await b.read('/data/a',4000,null)).bytes,fixture.slice(4000));
});
test('unranged full file is complete, unlike a legacy server partial slice',async()=>{
 const b=bridge(serve);const full=await b.read('/data/a',0,null);assert.equal(full.complete,true);assert.equal(full.bytes.length,4096);
 const old=bridge(()=>new Response(fixture));const partial=await old.read('/data/a',64,128);assert.equal(partial.complete,false);assert.equal(partial.size,4096);assert.deepEqual(partial.bytes,fixture.slice(64,128));
});
test('short file requested as a header is safe to cache as complete',async()=>{
 const b=bridge(serve);const r=await b.read('/data/a',0,9000);assert.equal(r.complete,true);assert.equal(r.bytes.length,4096);
});
test('valid 416 at or beyond EOF is an empty slice',async()=>{
 const b=bridge(serve);for(const start of [4096,5000]){const r=await b.read('/data/a',start,start+512);assert.equal(r.bytes.length,0);assert.equal(r.size,4096);assert.equal(r.complete,false);}
});
test('empty range checks existence without downloading a body',async()=>{
 const b=bridge(serve);const r=await b.read('/data/a',10,10);assert.equal(r.bytes.length,0);assert.ok(b.requests[0].url.startsWith('/api/fs/stat'));assert.equal(r.complete,false);
});
test('network fetch yields before the body is available',async()=>{
 let respond;const b=bridge(()=>new Promise(r=>respond=r));let done=false;const pending=b.read('/data/a',0,512).then(r=>{done=true;return r;});await Promise.resolve();assert.equal(done,false);respond(await serve('/api/fs/read',{headers:{Range:'bytes=0-511'}}));await pending;assert.equal(done,true);
});
test('missing files and invalid ranges fail explicitly',async()=>{
 const missing=bridge(()=>new Response(null,{status:404}));await assert.rejects(missing.read('/data/missing',0,512),/404/);
 const b=bridge(serve);for(const [start,end] of [[-1,2],[2,1],[.5,2],[0,NaN]])await assert.rejects(b.read('/data/a',start,end),/Invalid file byte range/);assert.equal(b.requests.length,0);
 const dir=bridge(()=>Response.json({exists:true,isDir:true,size:1}));await assert.rejects(dir.read('/data/a',0,0),/File not found/);
});
test('malformed partial responses cannot masquerade as a full file',async()=>{
 for(const header of ['bytes 1-512/4096','bytes 0-999/4096','bytes 0-511/500','bytes 0-255/4096','']){const b=bridge(()=>new Response(fixture.slice(0,512),{status:206,headers:{'Content-Range':header}}));await assert.rejects(b.read('/data/a',0,512),/Invalid partial file response/);}
 const b=bridge(()=>new Response(fixture.slice(0,512),{status:206,headers:{'Content-Range':'bytes 0-511/4096'}}));await assert.rejects(b.read('/data/a',0,null),/Invalid partial file response/);
});

test('empty files keep valid zero-length full-file semantics', async()=>{
 const full=bridge(()=>new Response(new Uint8Array(0),{headers:{'X-File-Mtime':'0'}}));
 const a=await full.read('/data/empty',0,null);assert.equal(a.bytes.length,0);assert.equal(a.size,0);assert.equal(a.complete,true);assert.equal(a.mtimeMs,0);
 const range=bridge(()=>new Response(null,{status:416,headers:{'Content-Range':'bytes */0'}}));
 const b=await range.read('/data/empty',0,512);assert.equal(b.bytes.length,0);assert.equal(b.complete,true);assert.equal(b.size,0);
});

test('416 is not silently accepted for a range below EOF or missing metadata', async()=>{
 const wrong=bridge(()=>new Response(null,{status:416,headers:{'Content-Range':'bytes */4096'}}));
 await assert.rejects(wrong.read('/data/a',0,512),/416/);
 const unknown=bridge(()=>new Response(null,{status:416}));
 await assert.rejects(unknown.read('/data/a',5000,5512),/416/);
});
