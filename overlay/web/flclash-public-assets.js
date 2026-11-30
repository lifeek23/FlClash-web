(() => {
  'use strict';

  const fetchLocal = window.fetch.bind(window);
  const baseURL = new URL(document.baseURI);
  const assetURL = path => new URL(path, baseURL);
  const sqliteURL = assetURL('sqlite3.wasm');
  const upstreamSQLite = 'https://cdn.jsdmirror.com/gh/libzonda/FlClash-web@316ac867ce4aa88866ca40c0e220660ac6af2d9c/overlay/web/sqlite3.wasm';
  const canvasWasm = /^canvaskit\/(?:(?:chromium|webparagraph)\/)?canvaskit\.wasm$/;
  const bundledFont = /^assets\/assets\/fonts\/(Twemoji\.Mozilla|JetBrainsMono-Regular)(?:\.[a-f0-9]+)?\.ttf$/;
  const isDigest = value => /^sha256-[a-zA-Z0-9+/]{43}=$/.test(value || '');
  const isRevision = value => /^[a-f0-9]{40}$/.test(value || '');

  async function readSettings(path) {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 1500);
    try {
      const response = await fetchLocal(assetURL(path), {
        cache: 'no-cache',
        signal: controller.signal,
      });
      return response.ok ? await response.json() : {};
    } catch (_) {
      return {};
    } finally {
      clearTimeout(timeout);
    }
  }

  const mode = readSettings('flclash-runtime.json')
    .then(settings => settings?.assetMode === 'china');
  const assetManifest = readSettings('flclash-assets.json');

  function mirrorFor(path, manifest) {
    if (manifest?.version !== 1) return null;
    const integrity = manifest.assets?.[path]?.integrity;
    if (!isDigest(integrity)) return null;
    if (path === 'sqlite3.wasm') return {url: upstreamSQLite, integrity};
    if (canvasWasm.test(path) && isRevision(manifest.engineRevision)) {
      const file = path.slice('canvaskit/'.length);
      return {url: `https://www.gstatic.cn/flutter-canvaskit/${manifest.engineRevision}/${file}`, integrity};
    }
    const font = bundledFont.exec(path);
    if (font && isRevision(manifest.sourceCommit)) {
      return {
        url: `https://cdn.jsdmirror.com/gh/chen08209/FlClash@${manifest.sourceCommit}/assets/fonts/${font[1]}.ttf`,
        integrity,
      };
    }
    return null;
  }

  function cacheVersion(request, path, manifest) {
    const entry = manifest?.version === 1 ? manifest.assets?.[path] : null;
    if (!entry || entry.immutable || !/^[a-f0-9]{64}$/.test(entry.sha256)) return request;
    const url = new URL(request.url);
    if (url.search) return request;
    url.searchParams.set('v', entry.sha256);
    return new Request(url, request);
  }

  async function fetchWithFallback(request, mirror) {
    const remote = new AbortController();
    const local = new AbortController();
    const abort = () => {
      remote.abort();
      local.abort();
    };
    request.signal.addEventListener('abort', abort, {once: true});
    if (request.signal.aborted) abort();

    let startFallback;
    let localTimeout;
    let localPromise;
    const remoteTimeout = setTimeout(() => remote.abort(), 5000);
    const tryLocal = () => localPromise ??= (async () => {
      // A reachable NAS can still take longer to send a bundled asset.
      // Keep the existing timeout for the external Google Fonts fallback.
      if (new URL(request.url).origin !== baseURL.origin) {
        localTimeout = setTimeout(() => local.abort(), 15000);
      }
      const response = await fetchLocal(new Request(request, {signal: local.signal}));
      if (!response.ok) throw new Error(`Local asset returned ${response.status}`);
      await response.clone().arrayBuffer();
      return {response, fromMirror: false};
    })();
    const tryMirror = async () => {
      const response = await fetchLocal(mirror.url, {
        mode: 'cors',
        credentials: 'omit',
        referrerPolicy: 'no-referrer',
        cache: request.cache === 'default' ? 'force-cache' : request.cache,
        integrity: mirror.integrity || request.integrity,
        signal: remote.signal,
      });
      if (!response.ok) throw new Error(`Mirror asset returned ${response.status}`);
      // Integrity-protected fetches resolve after the browser has verified the body.
      if (!mirror.integrity && !request.integrity) await response.clone().arrayBuffer();
      return {response, fromMirror: true};
    };
    try {
      const fallback = new Promise((resolve, reject) => {
        startFallback = setTimeout(() => tryLocal().then(resolve, reject), 900);
      });
      const winner = await Promise.any([
        tryMirror().catch(() => tryLocal()),
        fallback,
      ]);
      (winner.fromMirror ? local : remote).abort();
      return winner.response;
    } finally {
      clearTimeout(startFallback);
      clearTimeout(localTimeout);
      clearTimeout(remoteTimeout);
      request.signal.removeEventListener('abort', abort);
    }
  }

  // The renderer owns these requests. Limit routing to its known public assets.
  window.fetch = async function(input, init) {
    let url;
    try {
      url = new URL(input instanceof Request ? input.url : input, baseURL);
    } catch (_) {
      return fetchLocal(input, init);
    }
    const method = init?.method ?? (input instanceof Request ? input.method : 'GET');
    if (method.toUpperCase() !== 'GET') return fetchLocal(input, init);
    const relative = url.origin === baseURL.origin && url.pathname.startsWith(baseURL.pathname)
      ? url.pathname.slice(baseURL.pathname.length)
      : '';
    const googleFont = url.origin === 'https://fonts.gstatic.com' && url.pathname.startsWith('/s/');
    if (!googleFont && !canvasWasm.test(relative) && !bundledFont.test(relative)) {
      return fetchLocal(input, init);
    }
    const request = new Request(input, init);
    if (googleFont) {
      return await mode
        ? fetchWithFallback(request, {url: `https://fonts.gstatic.cn${url.pathname}${url.search}`})
        : fetchLocal(request);
    }
    if (url.search) return fetchLocal(request);
    const manifest = await assetManifest;
    const local = cacheVersion(request, relative, manifest);
    const mirror = await mode ? mirrorFor(relative, manifest) : null;
    return mirror ? fetchWithFallback(local, mirror) : fetchLocal(local);
  };

  let sqliteRuntime = (async () => {
    const manifest = await assetManifest;
    const request = cacheVersion(new Request(sqliteURL), 'sqlite3.wasm', manifest);
    const mirror = await mode ? mirrorFor('sqlite3.wasm', manifest) : null;
    const response = mirror ? await fetchWithFallback(request, mirror) : await fetchLocal(request);
    return response.ok ? new Uint8Array(await response.arrayBuffer()) : null;
  })().catch(() => null);

  window.__flclashPublicAssets = {
    takeSqliteRuntime() {
      const result = sqliteRuntime;
      sqliteRuntime = null;
      return result || Promise.resolve(null);
    },
  };
})();
