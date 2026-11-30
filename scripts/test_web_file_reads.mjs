import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {constants as fsConstants} from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import {spawn, spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';

const repository = fileURLToPath(new URL('../', import.meta.url));
const overlay = path.join(repository, 'overlay/lib/web_shim');
const sleep = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));

function executable(environmentName, candidates) {
  const configured = process.env[environmentName];
  if (configured && (path.isAbsolute(configured) || configured.includes(path.sep))) return configured;
  for (const candidate of configured ? [configured] : candidates) {
    const located = spawnSync('which', [candidate], {encoding: 'utf8'});
    if (located.status === 0) return located.stdout.trim();
  }
  throw new Error(`${environmentName} is required, or install ${candidates.join(' / ')} on PATH`);
}

function terminate(child, signal = 'SIGTERM') {
  if (!child?.pid || child.exitCode !== null || child.signalCode !== null) return;
  try {
    if (process.platform === 'win32') child.kill(signal);
    else process.kill(-child.pid, signal);
  } catch (error) {
    if (error.code !== 'ESRCH') throw error;
  }
}

async function command(binary, args, cwd, signal, timeout) {
  let output = '';
  const child = spawn(binary, args, {cwd, detached: process.platform !== 'win32',
    stdio: ['ignore', 'pipe', 'pipe']});
  for (const stream of [child.stdout, child.stderr]) {
    stream.on('data', chunk => { output = (output + chunk).slice(-200000); });
  }
  const abort = () => terminate(child, 'SIGKILL');
  signal.addEventListener('abort', abort, {once: true});
  const timer = setTimeout(() => terminate(child, 'SIGKILL'), timeout);
  try {
    await new Promise((resolve, reject) => {
      child.once('error', reject);
      child.once('close', (code, killed) => code === 0 ? resolve() :
        reject(new Error(`${path.basename(binary)} ${args.join(' ')} failed (${code ?? killed})\n${output}`)));
    });
  } finally {
    clearTimeout(timer);
    signal.removeEventListener('abort', abort);
    terminate(child);
  }
}

async function connectDevTools(profile, browser, output, startupError, signal) {
  const deadline = Date.now() + 60000;
  let lastError;
  const failure = reason => new Error(`${reason} (pid=${browser.pid ?? 'not spawned'}, ` +
    `exit=${browser.exitCode}, signal=${browser.signalCode})\n` +
    `Last DevTools error: ${lastError?.message || 'none'}\nBrowser output:\n${output() || '(empty)'}`);
  while (Date.now() < deadline) {
    if (signal.aborted) throw failure('Chromium startup aborted');
    if (startupError()) throw failure(`Chromium could not start: ${startupError()}`);
    if (browser.exitCode !== null || browser.signalCode !== null) {
      throw failure('Chromium exited during startup');
    }
    try {
      const file = await fs.readFile(path.join(profile, 'DevToolsActivePort'), 'utf8');
      const port = Number(file.split('\n')[0]);
      if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('DevTools port is not ready');
      const pages = await (await fetch(`http://127.0.0.1:${port}/json/list`,
        {signal: AbortSignal.timeout(1500)})).json();
      const page = pages.find(item => item.type === 'page');
      if (page) {
        const ws = new WebSocket(page.webSocketDebuggerUrl);
        await new Promise((resolve, reject) => {
          const timeout = setTimeout(() => { ws.close(); reject(new Error('DevTools WebSocket startup timed out')); }, 3000);
          ws.onopen = () => { clearTimeout(timeout); resolve(); };
          ws.onerror = () => { clearTimeout(timeout); ws.close(); reject(new Error('DevTools WebSocket startup failed')); };
        });
        let sequence = 0;
        const pending = new Map();
        const fail = error => {
          for (const entry of pending.values()) { clearTimeout(entry.timer); entry.reject(error); }
          pending.clear();
        };
        ws.onclose = () => fail(new Error('DevTools connection closed'));
        ws.onerror = () => fail(new Error('DevTools connection failed'));
        ws.onmessage = event => {
          const message = JSON.parse(event.data);
          if (!message.id) return;
          const entry = pending.get(message.id);
          if (!entry) return;
          pending.delete(message.id); clearTimeout(entry.timer);
          if (message.error) entry.reject(new Error(JSON.stringify(message.error)));
          else entry.resolve(message.result);
        };
        return {ws, call(method, params = {}) {
          return new Promise((resolve, reject) => {
            const id = ++sequence;
            const timer = setTimeout(() => {
              pending.delete(id); reject(new Error(`DevTools ${method} timed out`));
            }, 5000);
            pending.set(id, {resolve, reject, timer});
            ws.send(JSON.stringify({id, method, params}));
          });
        }};
      }
    } catch (error) {
      lastError = error;
    }
    await sleep(100);
  }
  throw failure('Chromium DevTools did not become ready within 60 seconds');
}

const fixture=`
window.syncReadCount=0;let reads=[];window.resetReads=()=>reads=[];window.readSizes=()=>JSON.stringify(reads);
const huge=Uint8Array.from({length:13*1024*1024},(_,i)=>i%251);
const files=new Map([['/data/profiles/providers/1/rules/large',{bytes:huge,mtime:1000}],['/data/large2',{bytes:huge,mtime:1000}],['/data/race',{bytes:new Uint8Array([1,2,3]),mtime:1000}],['/data/editor',{bytes:new TextEncoder().encode('line\\n'.repeat(10000)),mtime:1000}],['/data/lines',{bytes:new TextEncoder().encode('a\\nb\\n'),mtime:1000}]]);
const stat=(p)=>{const f=files.get(p);return f?{exists:true,isDir:false,size:f.bytes.length,mtimeMs:f.mtime}:{exists:false}};
window.changeRemote=p=>{const f=files.get(p);f.bytes=f.bytes.slice();f.bytes[0]=42;f.mtime++};
const realFetch=window.fetch;window.fetch=async function(input,options={}){
 const u=new URL(input,location.href);if(!u.pathname.startsWith('/api/'))return realFetch(input,options);
 const path=u.searchParams.get('path');const f=files.get(path);const capture=f?{bytes:f.bytes,mtime:f.mtime}:null;
 await new Promise(r=>setTimeout(r,20));
 if(u.pathname==='/api/fs/snapshot')return new Response(JSON.stringify({isListening:false,entries:[...files].map(([p,f])=>({path:p,isDir:false,size:f.bytes.length,mtimeMs:f.mtime}))}),{headers:{'content-type':'application/json'}});
 if(u.pathname==='/api/fs/stat')return new Response(JSON.stringify(stat(path)),{headers:{'content-type':'application/json'}});
 if(u.pathname==='/api/fs/read'){
  if(!capture)return new Response('missing',{status:404});
  let start=0,end=capture.bytes.length,status=200;const range=new Headers(options.headers).get('Range');
  if(range){const m=/^bytes=(\\d+)-(\\d*)$/.exec(range);start=Number(m[1]);end=m[2]?Math.min(Number(m[2])+1,end):end;status=206;}
  const headers={'X-File-Mtime':String(capture.mtime)};
  if(start>=capture.bytes.length&&range)return new Response('',{status:416,headers:{...headers,'Content-Range':'bytes */'+capture.bytes.length}});
  if(range)headers['Content-Range']='bytes '+start+'-'+(end-1)+'/'+capture.bytes.length;
  const bytes=capture.bytes.slice(start,end);reads.push(bytes.length);return new Response(bytes,{status,headers});
 }
 throw Error('Unexpected route '+u.pathname);
};
`;
const overrides=`
window.__flclashWeb.syncJsonRequest=()=>{window.syncReadCount++;throw Error('Unexpected sync read')};
window.__flclashWeb.syncReadBase64=()=>{window.syncReadCount++;throw Error('Unexpected sync full read')};
window.__flclashWeb.syncBinaryWrite=(url,b64)=>{const p=new URL(url,location.href).searchParams.get('path');const bytes=Uint8Array.from(atob(b64),c=>c.charCodeAt(0));files.set(p,{bytes,mtime:Date.now()});return JSON.stringify({status:200,text:JSON.stringify({ok:true})})};
`;

test('actual Dart Web adapters read ranges asynchronously without corrupting file caches',
  {timeout: 180000}, async context => {
    const temporary = await fs.mkdtemp(path.join(os.tmpdir(), 'flclash-file-reads-'));
    let server, browser, debuggerConnection, browserOutput = '';
    const abortBrowser = () => terminate(browser);
    context.signal.addEventListener('abort', abortBrowser, {once: true});
    try {
      const dart = executable('DART_BIN', ['dart']);
      // Ubuntu runners can expose a chromium snap launcher whose private /tmp
      // does not match Node's profile path. Prefer the installed Chrome binary.
      const chrome = executable('CHROME_BIN', ['google-chrome', 'google-chrome-stable', 'chromium', 'chromium-browser']);
      context.diagnostic(`Browser executable: ${chrome}`);
      await fs.access(dart, fsConstants.X_OK);
      await fs.access(chrome, fsConstants.X_OK);
      await fs.mkdir(path.join(temporary, 'lib'));
      for (const name of ['dart_io.dart', 'vfs.dart', 'js_bridge.dart', 'web_core_bridge.dart', 'rust_api_editor.dart']) {
        await fs.copyFile(path.join(overlay, name), path.join(temporary, 'lib', name));
      }
      await fs.copyFile(new URL('./test_web_file_reads.dart', import.meta.url), path.join(temporary, 'probe.dart'));
      await fs.writeFile(path.join(temporary, 'pubspec.yaml'), `name: web_file_read_regression
publish_to: none
environment:
  sdk: '>=3.10.0 <4.0.0'
dependencies:
  path: ^1.9.1
  archive: ^4.0.7
`);
      await command(dart, ['pub', 'get'], temporary, context.signal, 60000);
      await command(dart, ['compile', 'js', '-O1', 'probe.dart', '-o', 'probe.js'], temporary, context.signal, 90000);
      const compiled = await fs.readFile(path.join(temporary, 'probe.js'));
      const index = await fs.readFile(path.join(repository, 'overlay/web/index.html'), 'utf8');
      const bridge = [...index.matchAll(/<script>([\s\S]*?)<\/script>/g)]
        .map(match => match[1]).find(script => script.includes('window.__flclashWeb ='));
      assert.ok(bridge, 'actual Web bridge script is present');
      const html = `<!doctype html><html><body><script>${fixture}</script><script>${bridge}</script><script>${overrides}</script><script src="/probe.js" defer></script></body></html>`;
      server = http.createServer((request, response) => {
        if (request.url === '/probe.js') {
          response.setHeader('content-type', 'application/javascript'); response.end(compiled);
        } else if (request.url === '/') {
          response.setHeader('content-type', 'text/html'); response.end(html);
        } else { response.statusCode = 404; response.end(); }
      });
      await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, '127.0.0.1', resolve); });
      const port = server.address().port;
      const profile = path.join(temporary, 'browser-profile');
      browser = spawn(chrome, ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage',
        '--disable-gpu', '--disable-background-networking', '--no-first-run',
        '--no-default-browser-check', `--user-data-dir=${profile}`,
        '--remote-debugging-port=0', 'about:blank'], {
        detached: process.platform !== 'win32', stdio: ['ignore', 'pipe', 'pipe'],
      });
      let browserError;
      browser.once('error', error => { browserError = error; });
      for (const stream of [browser.stdout, browser.stderr]) {
        stream.on('data', chunk => { browserOutput = (browserOutput + chunk).slice(-20000); });
      }
      debuggerConnection = await connectDevTools(profile, browser, () => browserOutput,
        () => browserError, context.signal);
      await debuggerConnection.call('Runtime.enable');
      await debuggerConnection.call('Page.navigate', {url: `http://127.0.0.1:${port}/`});
      let result;
      for (let attempt = 0; attempt < 300; attempt++) {
        await sleep(100);
        const value = await debuggerConnection.call('Runtime.evaluate', {
          expression: 'window.probeDone', returnByValue: true,
        });
        if (value.result?.value) { result = JSON.parse(value.result.value); break; }
      }
      assert.ok(result, `Dart probe did not finish\n${browserOutput}`);
      assert.equal(result.ok, true, JSON.stringify(result));
      assert.equal(result.passed.length, 7);
      assert.equal(result.syncNetworkReads, 0);
      context.diagnostic(result.passed.join('; '));
      await debuggerConnection.call('Browser.close').catch(() => {});
    } finally {
      debuggerConnection?.ws.close();
      context.signal.removeEventListener('abort', abortBrowser);
      if (browser) {
        terminate(browser);
        for (let attempt = 0; attempt < 20 && browser.exitCode === null && browser.signalCode === null; attempt++) await sleep(100);
        terminate(browser, 'SIGKILL');
      }
      if (server) {
        const closed = new Promise(resolve => server.close(resolve));
        server.closeAllConnections(); await closed;
      }
      await fs.rm(temporary, {recursive: true, force: true});
    }
  });
