import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {test} from 'node:test';
import {runInNewContext} from 'node:vm';

const script = readFileSync(new URL('../overlay/web/flclash-public-assets.js', import.meta.url), 'utf8');
const origin = 'http://flclash.test';
const bytes = new Uint8Array([0, 97, 115, 109]);
const sha256 = createHash('sha256').update(bytes).digest('hex');
const integrity = `sha256-${Buffer.from(sha256, 'hex').toString('base64')}`;
const renderer = 'canvaskit/chromium/canvaskit.wasm';
const font = 'assets/assets/fonts/Twemoji.Mozilla.12345678.ttf';
const entry = {sha256, integrity, immutable: false};
const manifest = {
  version: 1,
  engineRevision: '1'.repeat(40),
  sourceCommit: '2'.repeat(40),
  assets: {[renderer]: entry, 'sqlite3.wasm': entry, [font]: {...entry, immutable: true}},
};

function start(assetMode, respondToMirror, {respondToLocal, schedule = setTimeout} = {}) {
  const calls = [];
  const window = {
    fetch: async (input, init) => {
      const request = new Request(input instanceof Request ? input : new URL(input, origin), init);
      const url = new URL(request.url);
      calls.push({request, url});
      if (url.pathname === '/flclash-runtime.json') return Response.json({assetMode});
      if (url.pathname === '/flclash-assets.json') return Response.json(manifest);
      if (url.origin !== origin && respondToMirror) return respondToMirror(request, url);
      if (url.origin === origin && respondToLocal) return respondToLocal(request, url);
      return new Response(bytes);
    },
  };
  runInNewContext(script, {
    window, document: {baseURI: `${origin}/`}, URL, Request, AbortController, Promise,
    setTimeout: (callback, ms) => schedule(callback, ms === 900 ? 5 : ms), clearTimeout,
  });
  return {window, calls};
}

test('local mode versions bundled assets and preserves normal API requests', async () => {
  const {window, calls} = start('local');
  assert.deepEqual(Array.from(await window.__flclashPublicAssets.takeSqliteRuntime()), Array.from(bytes));
  assert.equal(await window.__flclashPublicAssets.takeSqliteRuntime(), null);
  await window.fetch(`${origin}/${renderer}`);
  await window.fetch(`${origin}/api/fs/snapshot`, {cache: 'no-store'});
  assert.equal(calls.find(call => call.url.pathname === '/sqlite3.wasm').url.searchParams.get('v'), sha256);
  assert.equal(calls.find(call => call.url.pathname === `/${renderer}`).url.searchParams.get('v'), sha256);
  const api = calls.find(call => call.url.pathname === '/api/fs/snapshot');
  assert.equal(api.url.search, '');
  assert.equal(api.request.cache, 'no-store');
  assert.ok(calls.every(call => call.url.origin === origin));
});

test('China mirrors receive integrity checks and no cookies for public assets', async () => {
  const {window, calls} = start('china');
  await window.__flclashPublicAssets.takeSqliteRuntime();
  await window.fetch(`${origin}/${renderer}`);
  await window.fetch(`${origin}/${font}`);
  const mirrors = calls.filter(call => call.url.origin !== origin);
  assert.equal(mirrors.length, 3);
  assert.ok(mirrors.every(call => call.request.integrity === integrity && call.request.credentials === 'omit'));
  assert.ok(mirrors.some(call => call.url.hostname === 'www.gstatic.cn'));
  assert.ok(mirrors.some(call => call.url.pathname.endsWith('/assets/fonts/Twemoji.Mozilla.ttf')));
  assert.ok(!calls.some(call => call.url.origin === origin && call.url.pathname === `/${renderer}`));
});

test('integrity or fetch failures use the content-addressed local asset', async () => {
  const {window, calls} = start('china', request => {
    assert.equal(request.integrity, integrity);
    throw new TypeError('fetch rejected incorrect integrity');
  });
  await window.__flclashPublicAssets.takeSqliteRuntime();
  assert.deepEqual(Array.from(new Uint8Array(await (await window.fetch(`${origin}/${renderer}`)).arrayBuffer())), Array.from(bytes));
  const local = calls.find(call => call.url.origin === origin && call.url.pathname === `/${renderer}`);
  assert.equal(local.url.searchParams.get('v'), sha256);
});

test('a slow mirror is aborted after the local hedge succeeds', async () => {
  let aborted = 0;
  const {window, calls} = start('china', request => new Promise((_, reject) => {
    request.signal.addEventListener('abort', () => {
      aborted++;
      reject(request.signal.reason);
    }, {once: true});
  }));
  await window.__flclashPublicAssets.takeSqliteRuntime();
  await window.fetch(`${origin}/${renderer}`);
  assert.equal(aborted, 2);
  assert.equal(calls.filter(call => call.url.origin === origin && call.url.pathname === `/${renderer}`).length, 1);
});

test('bundled assets can finish a slow download after the mirror fails', async () => {
  const {window} = start('china', () => {
    throw new TypeError('mirror unavailable');
  }, {
    schedule: (callback, ms) => setTimeout(callback, ms === 15000 ? 5 : ms),
    respondToLocal: (request, url) => {
      if (url.pathname !== `/${renderer}`) return new Response(bytes);
      return new Response(new ReadableStream({
        start(controller) {
          const timer = setTimeout(() => {
            controller.enqueue(bytes);
            controller.close();
          }, 25);
          request.signal.addEventListener('abort', () => {
            clearTimeout(timer);
            controller.error(request.signal.reason);
          }, {once: true});
        },
      }));
    },
  });
  await window.__flclashPublicAssets.takeSqliteRuntime();
  const response = await window.fetch(`${origin}/${renderer}`);
  assert.deepEqual(new Uint8Array(await response.arrayBuffer()), bytes);
});
