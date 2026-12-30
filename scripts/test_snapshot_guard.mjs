import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';

const index = readFileSync(new URL('../overlay/web/index.html', import.meta.url), 'utf8');
const script = index.split('<script>')[1].split('</script>')[0];

test('snapshot revision travels with sync, async and core writes but not unrelated requests', async () => {
  const requests = [];
  const location = new URL('http://localhost/');
  const window = {
    WebSocket: class {
      constructor(url) { this.url = url; }
      addEventListener() {}
    },
    addEventListener() {}
  };
  const fetch = async (url, init) => {
    requests.push({url, headers: init.headers});
    return new Response('{}', {headers: {'X-FlClash-Snapshot': 'ticket'}});
  };
  class XMLHttpRequest {
    headers = {};
    open(method, url) { this.url = url; }
    setRequestHeader(key, value) { this.headers[key] = value; }
    send() { requests.push(this); this.status = 200; }
  }
  runInNewContext(script, {window, document: window, location, URL, fetch,
    XMLHttpRequest, AbortController, setTimeout, clearTimeout, performance, Uint8Array});
  const api = window.__flclashWeb;
  await api.takeInitialSnapshot();
  assert.equal(requests.shift().headers['X-FlClash-Editor'], '1');
  const path = '/api/fs/write?path=/data/database.sqlite';
  api.syncBinaryWrite(path, new Uint8Array());
  await api.asyncBinaryWrite(path, new Uint8Array());
  api.syncJsonRequest('POST', '/api/fs/rename', '{}');
  await api.asyncJsonRequest('POST', '/api/fs/delete?path=/data/profiles/1.yaml');
  assert.equal(requests.length, 4);
  for (const r of requests) assert.equal(r.headers['X-FlClash-Snapshot'], 'ticket');
  await api.asyncJsonRequest('POST', '/api/http-proxy', '{"savePath":"/data/profiles/1.yaml"}');
  assert.equal(requests.at(-1).headers['X-FlClash-Snapshot'], 'ticket');
  await api.asyncJsonRequest('GET', '/api/fs/interfaces', '{}');
  assert.equal(requests.at(-1).headers['X-FlClash-Snapshot'], undefined);
  assert.equal(new api.CoreSocket('ws://localhost/ws/core').url, 'ws://localhost/ws/core?snapshot=ticket');
  assert.equal(new window.WebSocket('ws://localhost/other').url, 'ws://localhost/other');
});
