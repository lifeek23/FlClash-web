# Loading and deployment

The source build and prebuilt-image workflow include the same Web optimizations:

- Brotli and gzip assets are generated at build time and served directly by the embedded Go server. The runtime does not need nginx or a compression process.
- Versioned assets are cached independently of the HTML and bootstrap configuration. API responses and filesystem snapshots are never stored in public caches.
- The initial filesystem snapshot is fetched asynchronously while Flutter loads. Rule-provider cache files retain their metadata and are fetched on demand instead of being copied into the initial snapshot.
- SQLite initialization is shared by the startup prewarm and database opening, avoiding duplicate WebAssembly initialization.

## Detail panels and file reads

Web file reads use asynchronous binary requests. Byte-range reads, including provider format probes, transfer only the requested bytes instead of downloading an entire rule file. Partial data is kept separate from the complete-file cache. Editor, export and runtime-preview reads also yield while waiting for the network; large text parsing or archive compression can still take CPU time in the browser.

## Resource routing

`FLCLASH_RESOURCE_MODE=local` is the default. Public assets are served by the container.

Set `FLCLASH_RESOURCE_MODE=china` to let browsers fetch supported public CanvasKit, SQLite and bundled font resources from mainland-accessible mirrors. Application code, profiles, subscriptions, settings, SQLite database contents and core RPC remain on the original server. Public mirror assets are matched against the build's SHA-256 integrity manifest where their exact bytes are known. If a mirror fails, is too slow or returns different bytes, the browser falls back to the bundled resource. The image remains usable without the mirrors.

Mirror performance varies by network. Cached resources still require Flutter and CanvasKit to initialize each time a new document is opened; these changes do not guarantee a one-second first frame on every device. Test through the actual HTTPS/FN Connect entry as browser renderer capabilities can differ from a plain LAN HTTP address.

## Core startup

By default the server follows the saved Auto Run setting. Set `FLCLASH_AUTO_START=true` or `false` to override it. Startup requires valid saved preferences and disclaimer acceptance. Concord restores `accepted.json` first and falls back to the legacy `config.yaml` when needed. It does not require opening the dashboard first. A missing or invalid saved configuration leaves the dashboard available for setup. Stopping the core in the dashboard keeps it stopped until it is started manually or the container restarts.

Keep the data volume mounted at the same path when upgrading and save a backup before switching images. Pin a version or image digest so a rollback can restore the matching executable as well as the data.

## Versions

Fork versions retain the official FlClash version and add a Web revision: `0.9.5-web.1`, `0.9.5-web.2`, and so on. The `WEB_REVISION` file controls this revision. The upstream tag is resolved separately, so `v0.9.5-web.1` builds the official `v0.9.5` source. Version tags identify a release; commit tags and OCI revision metadata identify its exact source. Do not overwrite a published version with different source.
