import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:path/path.dart' as p;

import 'js_bridge.dart';

class VfsNode {
  String path;
  bool isDir;
  int size;
  int mtimeMs;
  Uint8List? bytes;

  VfsNode({
    required this.path,
    required this.isDir,
    this.size = 0,
    int? mtimeMs,
    this.bytes,
  }) : mtimeMs = mtimeMs ?? DateTime.now().millisecondsSinceEpoch;
}

class WebNetInterface {
  final String name;
  final List<String> addresses;
  final bool isTun;

  WebNetInterface({
    required this.name,
    required this.addresses,
    this.isTun = false,
  });
}

class WebFileSystem {
  WebFileSystem._();

  static final WebFileSystem instance = WebFileSystem._();

  final Map<String, VfsNode> _nodes = {};
  final Map<String, Future<void>> _pathQueues = {};
  final List<WebNetInterface> _networkInterfaces = [];
  bool _initialized = false;
  int _mutationGeneration = 0;
  bool isCoreListening = false;
  int coreStartTimeMs = 0;

  static bool isTunInterfaceName(String name) {
    final lower = name.toLowerCase();
    return lower.startsWith('flclash') ||
        lower.startsWith('concord') ||
        lower.startsWith('meta') ||
        lower.startsWith('mihomo') ||
        lower.startsWith('utun');
  }

  List<WebNetInterface> get networkInterfaces {
    ensureInitialized();
    return List.unmodifiable(_networkInterfaces);
  }

  bool get hasActiveTunInterface {
    ensureInitialized();
    return _networkInterfaces.any(
      (iface) => iface.isTun || isTunInterfaceName(iface.name),
    );
  }

  String get primaryInterfaceSignature {
    ensureInitialized();
    if (_networkInterfaces.isEmpty) {
      return 'none';
    }
    final first = _networkInterfaces.first;
    final isTun = first.isTun || isTunInterfaceName(first.name);
    final firstAddr = first.addresses.isEmpty ? '' : first.addresses.first;
    return '${isTun ? 'tun' : 'lan'}:${first.name}:$firstAddr';
  }

  bool _isLikelyLanIpv4(String host) {
    final parts = host.split('.');
    if (parts.length != 4) return false;
    final nums = <int>[];
    for (final part in parts) {
      final n = int.tryParse(part);
      if (n == null || n < 0 || n > 255) return false;
      nums.add(n);
    }
    if (nums[0] == 127 || nums[0] == 0) return false;
    return true;
  }

  void _applyNetworkInterfacesResponse(Map<String, dynamic> res) {
    if (res['networkInterfaces'] is List) {
      _networkInterfaces.clear();
      for (final item in (res['networkInterfaces'] as List)) {
        if (item is Map) {
          final name = item['name']?.toString() ?? 'eth0';
          final addrs =
              (item['addresses'] as List?)?.map((e) => e.toString()).toList() ??
              const [];
          final isTun = item['isTun'] == true || isTunInterfaceName(name);
          _networkInterfaces.add(
            WebNetInterface(name: name, addresses: addrs, isTun: isTun),
          );
        }
      }
    }

    try {
      final host = JsBridge.host.split(':').first.trim();
      if (_isLikelyLanIpv4(host)) {
        var tunCount = 0;
        while (tunCount < _networkInterfaces.length &&
            (_networkInterfaces[tunCount].isTun ||
                isTunInterfaceName(_networkInterfaces[tunCount].name))) {
          tunCount++;
        }
        final existingIdx = _networkInterfaces.indexWhere(
          (iface) => iface.addresses.contains(host),
        );
        if (existingIdx > tunCount) {
          final item = _networkInterfaces.removeAt(existingIdx);
          _networkInterfaces.insert(tunCount, item);
        } else if (existingIdx < 0) {
          _networkInterfaces.insert(
            tunCount,
            WebNetInterface(name: 'eth0', addresses: [host]),
          );
        }
      }
    } catch (_) {}
  }

  Future<bool> refreshCoreStateAsync() async {
    ensureInitialized();
    try {
      final res = await JsBridge.asyncJsonRequest('GET', '/api/fs/interfaces');
      if (res['networkInterfaces'] is! List) {
        return false;
      }
      if (res.containsKey('isListening')) {
        isCoreListening = res['isListening'] == true;
      }
      if (res.containsKey('startTimeMs')) {
        coreStartTimeMs = (res['startTimeMs'] as num?)?.toInt() ?? 0;
      }
      _applyNetworkInterfacesResponse(res);
      return true;
    } catch (_) {
      return false;
    }
  }

  Future<void> refreshNetworkInterfacesAsync() async {
    await initialize();
    try {
      final res = await JsBridge.asyncJsonRequest('GET', '/api/fs/interfaces');
      _applyNetworkInterfacesResponse(res);
    } catch (_) {}
  }

  void refreshNetworkInterfaces() {
    ensureInitialized();
    try {
      final res = JsBridge.syncJsonRequest('GET', '/api/fs/interfaces');
      _applyNetworkInterfacesResponse(res);
    } catch (_) {}
  }

  String normalize(String rawPath) {
    final trimmed = rawPath.trim();
    if (trimmed.isEmpty) return '/data';
    var cleaned = p.posix.normalize(
      trimmed.startsWith('/') ? trimmed : '/data/$trimmed',
    );
    if (cleaned.length > 1 && cleaned.endsWith('/')) {
      cleaned = cleaned.substring(0, cleaned.length - 1);
    }
    return cleaned;
  }

  bool _isLocalOnlyPath(String normPath) {
    return normPath == '/downloads' || normPath.startsWith('/downloads/');
  }

  Future<void> initialize() async {
    if (_initialized) return;
    final snapshot = await JsBridge.takeInitialSnapshot();
    if (_initialized) return;
    _initialize(snapshot);
  }

  Future<void> _waitPath(String normPath) {
    return _pathQueues[normPath] ?? Future<void>.value();
  }

  Future<void> _enqueuePath(
    String normPath,
    Future<void> Function() action,
  ) {
    final prev = _pathQueues[normPath] ?? Future<void>.value();
    final next = prev.then((_) => action(), onError: (_) => action());
    _pathQueues[normPath] = next;
    next.whenComplete(() {
      if (identical(_pathQueues[normPath], next)) {
        _pathQueues.remove(normPath);
      }
    });
    return next;
  }

  Future<void> _enqueuePaths(
    List<String> normPaths,
    Future<void> Function() action,
  ) {
    final unique = normPaths.toSet().toList();
    final prev = Future.wait([for (final path in unique) _waitPath(path)]);
    final next = prev.then((_) => action(), onError: (_) => action());
    for (final path in unique) {
      _pathQueues[path] = next;
      next.whenComplete(() {
        if (identical(_pathQueues[path], next)) {
          _pathQueues.remove(path);
        }
      });
    }
    return next;
  }

  void ensureInitialized() {
    if (_initialized) return;
    _initialize(null);
  }

  void _initialize(Map<String, dynamic>? snapshot) {
    _initialized = true;
    _ensureLocalDirs();
    try {
      final snap = snapshot?['entries'] is List
          ? snapshot!
          : JsBridge.syncJsonRequest('GET', '/api/fs/snapshot');
      if (snap['entries'] is List) {
        for (final item in (snap['entries'] as List)) {
          if (item is! Map) continue;
          final path = normalize(item['path']?.toString() ?? '');
          final isDir = item['isDir'] == true;
          final size = (item['size'] as num?)?.toInt() ?? 0;
          final mtimeMs =
              (item['mtimeMs'] as num?)?.toInt() ??
              DateTime.now().millisecondsSinceEpoch;
          Uint8List? content;
          final b64 = item['contentBase64'] as String?;
          if (b64 != null && b64.isNotEmpty) {
            content = base64Decode(b64);
          }
          _nodes[path] = VfsNode(
            path: path,
            isDir: isDir,
            size: content?.length ?? size,
            mtimeMs: mtimeMs,
            bytes: content,
          );
          _ensureParentDirsInMemory(path);
        }
      }
      isCoreListening = snap['isListening'] == true;
      coreStartTimeMs = (snap['startTimeMs'] as num?)?.toInt() ?? 0;
      if (snap['networkInterfaces'] is List) {
        _applyNetworkInterfacesResponse(snap);
      }
    } catch (_) {
      // Ignore snapshot errors in offline test environments
    }
  }

  void _ensureLocalDirs() {
    for (final dir in [
      '/',
      '/data',
      '/data/profiles',
      '/data/providers',
      '/tmp',
      '/downloads',
    ]) {
      _nodes[dir] = VfsNode(path: dir, isDir: true);
    }
  }

  void _ensureParentDirsInMemory(String normPath) {
    var current = p.posix.dirname(normPath);
    while (current.isNotEmpty && current != '/' && current != '.') {
      _nodes.putIfAbsent(current, () => VfsNode(path: current, isDir: true));
      final next = p.posix.dirname(current);
      if (next == current) break;
      current = next;
    }
  }

  VfsNode? stat(String rawPath) {
    ensureInitialized();
    final norm = normalize(rawPath);
    final cached = _nodes[norm];
    if (cached != null) return cached;
    if (_isLocalOnlyPath(norm)) return null;

    final remote = JsBridge.syncJsonRequest(
      'GET',
      '/api/fs/stat?path=${Uri.encodeQueryComponent(norm)}',
    );
    if (remote['exists'] == true) {
      final node = VfsNode(
        path: norm,
        isDir: remote['isDir'] == true,
        size: (remote['size'] as num?)?.toInt() ?? 0,
        mtimeMs:
            (remote['mtimeMs'] as num?)?.toInt() ??
            DateTime.now().millisecondsSinceEpoch,
      );
      _nodes[norm] = node;
      _ensureParentDirsInMemory(norm);
      return node;
    }
    return null;
  }

  Future<VfsNode?> statAsync(String rawPath, {bool refresh = false}) async {
    await initialize();
    final norm = normalize(rawPath);
    final cached = _nodes[norm];
    if (!refresh && cached != null) return cached;
    if (_isLocalOnlyPath(norm)) return cached;
    final generation = _mutationGeneration;
    final remote = await JsBridge.asyncJsonRequest(
      'GET',
      '/api/fs/stat?path=${Uri.encodeQueryComponent(norm)}',
    );
    final unchanged =
        _mutationGeneration == generation && identical(_nodes[norm], cached);
    // A local mutation wins over a remote stat that started earlier.
    if (!unchanged && _nodes[norm] != null) return _nodes[norm];
    if (remote['exists'] != true) {
      if (unchanged && remote['ok'] != false) _nodes.remove(norm);
      if (remote['ok'] == false) {
        throw Exception('File stat failed: $norm');
      }
      return null;
    }
    final size = (remote['size'] as num?)?.toInt() ?? 0;
    final modified = (remote['mtimeMs'] as num?)?.toInt();
    final sameVersion =
        cached != null &&
        cached.size == size &&
        modified != null &&
        cached.mtimeMs == modified;
    final node = VfsNode(
      path: norm,
      isDir: remote['isDir'] == true,
      size: size,
      mtimeMs: modified ?? DateTime.now().millisecondsSinceEpoch,
      bytes: sameVersion ? cached.bytes : null,
    );
    if (unchanged) {
      _nodes[norm] = node;
      _ensureParentDirsInMemory(norm);
    }
    return node;
  }

  Future<Uint8List> readBytesAsync(
    String rawPath, {
    int start = 0,
    int? end,
  }) async {
    if (start < 0) throw RangeError.range(start, 0, null, 'start');
    if (end != null && end < start) {
      throw RangeError.range(end, start, null, 'end');
    }
    await initialize();
    final norm = normalize(rawPath);
    await _waitPath(norm);
    var previous = _nodes[norm];
    // The core may update a rule provider without going through this browser.
    // Validate complete cached files by metadata before reusing their bytes.
    if (previous?.bytes != null && !_isLocalOnlyPath(norm)) {
      previous = await statAsync(norm, refresh: true);
      if (previous == null) throw Exception('File not found: $norm');
    }
    final cached = previous?.bytes;
    if (previous != null && !previous.isDir && cached != null) {
      final from = start < cached.length ? start : cached.length;
      final to = end == null || end > cached.length ? cached.length : end;
      return Uint8List.fromList(cached.sublist(from, to));
    }
    if (_isLocalOnlyPath(norm) || previous?.isDir == true) {
      throw Exception('File not found: $norm');
    }
    final generation = _mutationGeneration;
    final previousMtime = previous?.mtimeMs;
    final previousSize = previous?.size;
    final result = await JsBridge.readFile(norm, start: start, end: end);
    // Partial reads must not become full file cache entries. In particular a
    // 512-byte format probe must never truncate a later editor or preview read.
    // Likewise, an in-flight read must not overwrite a newer local write.
    if (_mutationGeneration == generation &&
        identical(_nodes[norm], previous) &&
        previous?.mtimeMs == previousMtime &&
        previous?.size == previousSize) {
      _nodes[norm] = VfsNode(
        path: norm,
        isDir: false,
        size: result.size,
        mtimeMs: result.mtimeMs ?? previous?.mtimeMs,
        bytes: result.complete ? Uint8List.fromList(result.bytes) : null,
      );
      _ensureParentDirsInMemory(norm);
    }
    return Uint8List.fromList(result.bytes);
  }

  bool exists(String rawPath) => stat(rawPath) != null;

  Future<bool> existsAsync(String rawPath) async =>
      (await statAsync(rawPath)) != null;

  bool isDirectory(String rawPath) => stat(rawPath)?.isDir == true;

  Future<bool> isDirectoryAsync(String rawPath) async =>
      (await statAsync(rawPath))?.isDir == true;

  bool isFile(String rawPath) {
    final node = stat(rawPath);
    return node != null && !node.isDir;
  }

  Future<bool> isFileAsync(String rawPath) async {
    final node = await statAsync(rawPath);
    return node != null && !node.isDir;
  }

  Uint8List readBytes(String rawPath) {
    ensureInitialized();
    final norm = normalize(rawPath);
    final cached = _nodes[norm];
    if (cached != null && !cached.isDir && cached.bytes != null) {
      return Uint8List.fromList(cached.bytes!);
    }
    if (_isLocalOnlyPath(norm)) {
      throw Exception('File not found: $norm');
    }
    final remote = JsBridge.syncReadBase64(norm);
    if (remote['exists'] == true && remote['isDir'] != true) {
      final b64 = remote['contentBase64'] as String? ?? '';
      final bytes = b64.isEmpty ? Uint8List(0) : base64Decode(b64);
      final mtime =
          (remote['mtimeMs'] as num?)?.toInt() ??
          DateTime.now().millisecondsSinceEpoch;
      _nodes[norm] = VfsNode(
        path: norm,
        isDir: false,
        size: bytes.length,
        mtimeMs: mtime,
        bytes: bytes,
      );
      _ensureParentDirsInMemory(norm);
      return Uint8List.fromList(bytes);
    }
    throw Exception('File not found: $norm');
  }

  void updateCacheFromServerWrite({
    required String rawPath,
    required int size,
    required int mtimeMs,
    Uint8List? bytes,
  }) {
    ensureInitialized();
    final norm = normalize(rawPath);
    _mutationGeneration++;
    _ensureParentDirsInMemory(norm);
    _nodes[norm] = VfsNode(
      path: norm,
      isDir: false,
      size: bytes?.length ?? size,
      mtimeMs: mtimeMs,
      bytes: bytes,
    );
  }

  void writeBytes(String rawPath, List<int> data, {bool append = false}) {
    ensureInitialized();
    final norm = normalize(rawPath);
    _mutationGeneration++;
    _ensureParentDirsInMemory(norm);
    final incoming = data is Uint8List ? data : Uint8List.fromList(data);
    Uint8List finalBytes;
    if (append && exists(norm) && isFile(norm)) {
      final existing = readBytes(norm);
      final builder = BytesBuilder(copy: false)
        ..add(existing)
        ..add(incoming);
      finalBytes = builder.toBytes();
    } else {
      finalBytes = Uint8List.fromList(incoming);
    }

    final now = DateTime.now().millisecondsSinceEpoch;
    _nodes[norm] = VfsNode(
      path: norm,
      isDir: false,
      size: finalBytes.length,
      mtimeMs: now,
      bytes: finalBytes,
    );

    if (norm.startsWith('/downloads/')) {
      final filename = p.posix.basename(norm);
      JsBridge.triggerDownload(filename, finalBytes);
      return;
    }

    final mode = append ? 'append' : 'write';
    JsBridge.syncBinaryWrite(
      '/api/fs/write?path=${Uri.encodeQueryComponent(norm)}&mode=$mode',
      append ? incoming : finalBytes,
    );
  }

  Future<void> writeBytesAsync(
    String rawPath,
    List<int> data, {
    bool append = false,
  }) async {
    ensureInitialized();
    final norm = normalize(rawPath);
    _ensureParentDirsInMemory(norm);
    final incoming = data is Uint8List ? data : Uint8List.fromList(data);
    Uint8List finalBytes;
    if (append && await isFileAsync(norm)) {
      final existing = await readBytesAsync(norm);
      final builder = BytesBuilder(copy: false)
        ..add(existing)
        ..add(incoming);
      finalBytes = builder.toBytes();
    } else {
      finalBytes = Uint8List.fromList(incoming);
    }

    final now = DateTime.now().millisecondsSinceEpoch;
    _nodes[norm] = VfsNode(
      path: norm,
      isDir: false,
      size: finalBytes.length,
      mtimeMs: now,
      bytes: finalBytes,
    );

    if (norm.startsWith('/downloads/')) {
      final filename = p.posix.basename(norm);
      JsBridge.triggerDownload(filename, finalBytes);
      return;
    }

    final mode = append ? 'append' : 'write';
    final payload = append ? incoming : finalBytes;
    final url = '/api/fs/write?path=${Uri.encodeQueryComponent(norm)}&mode=$mode';
    await _enqueuePath(norm, () async {
      await JsBridge.asyncBinaryWrite(url, payload);
    });
  }

  void mkdir(String rawPath, {bool recursive = false}) {
    ensureInitialized();
    final norm = normalize(rawPath);
    _mutationGeneration++;
    final alreadyDir = _nodes[norm]?.isDir == true;
    if (recursive) {
      _ensureParentDirsInMemory('$norm/child');
    } else {
      _nodes[norm] = VfsNode(path: norm, isDir: true);
    }
    if (!alreadyDir && !_isLocalOnlyPath(norm)) {
      JsBridge.syncJsonRequest(
        'POST',
        '/api/fs/mkdir?path=${Uri.encodeQueryComponent(norm)}&recursive=$recursive',
      );
    }
  }

  Future<void> mkdirAsync(String rawPath, {bool recursive = false}) async {
    await initialize();
    final norm = normalize(rawPath);
    _mutationGeneration++;
    final alreadyDir = _nodes[norm]?.isDir == true;
    if (recursive) {
      _ensureParentDirsInMemory('$norm/child');
    } else {
      _nodes[norm] = VfsNode(path: norm, isDir: true);
    }
    if (!alreadyDir && !_isLocalOnlyPath(norm)) {
      await _enqueuePath(norm, () async {
        await JsBridge.asyncJsonRequest(
          'POST',
          '/api/fs/mkdir?path=${Uri.encodeQueryComponent(norm)}&recursive=$recursive',
        );
      });
    }
  }

  void delete(String rawPath, {bool recursive = false}) {
    ensureInitialized();
    final norm = normalize(rawPath);
    _mutationGeneration++;
    _nodes.remove(norm);
    if (recursive) {
      final prefix = '$norm/';
      _nodes.removeWhere((key, _) => key.startsWith(prefix));
    }
    if (!_isLocalOnlyPath(norm)) {
      JsBridge.syncJsonRequest(
        'POST',
        '/api/fs/delete?path=${Uri.encodeQueryComponent(norm)}&recursive=$recursive',
      );
    }
  }

  Future<void> deleteAsync(String rawPath, {bool recursive = false}) async {
    await initialize();
    final norm = normalize(rawPath);
    _mutationGeneration++;
    _nodes.remove(norm);
    if (recursive) {
      final prefix = '$norm/';
      _nodes.removeWhere((key, _) => key.startsWith(prefix));
    }
    if (!_isLocalOnlyPath(norm)) {
      await _enqueuePath(norm, () async {
        await JsBridge.asyncJsonRequest(
          'POST',
          '/api/fs/delete?path=${Uri.encodeQueryComponent(norm)}&recursive=$recursive',
        );
      });
    }
  }

  void _applyRenameInMemory(String from, String to, VfsNode existing) {
    _ensureParentDirsInMemory(to);
    if (existing.isDir) {
      final prefix = '$from/';
      final updates = <String, VfsNode>{};
      final removals = <String>[from];
      for (final entry in _nodes.entries) {
        if (entry.key.startsWith(prefix)) {
          final suffix = entry.key.substring(from.length);
          final newPath = '$to$suffix';
          removals.add(entry.key);
          updates[newPath] = VfsNode(
            path: newPath,
            isDir: entry.value.isDir,
            size: entry.value.size,
            mtimeMs: entry.value.mtimeMs,
            bytes: entry.value.bytes,
          );
        }
      }
      for (final k in removals) {
        _nodes.remove(k);
      }
      _nodes[to] = VfsNode(path: to, isDir: true, mtimeMs: existing.mtimeMs);
      _nodes.addAll(updates);
    } else {
      final bytes = existing.bytes;
      _nodes.remove(from);
      _nodes[to] = VfsNode(
        path: to,
        isDir: false,
        size: existing.size,
        mtimeMs: DateTime.now().millisecondsSinceEpoch,
        bytes: bytes,
      );
    }
  }

  void rename(String fromRaw, String toRaw) {
    ensureInitialized();
    final from = normalize(fromRaw);
    final to = normalize(toRaw);
    if (from == to) return;
    _mutationGeneration++;

    final existing = stat(from);
    if (existing != null) {
      _applyRenameInMemory(from, to, existing);
    }

    if (to.startsWith('/downloads/')) {
      final bytes = _nodes[to]?.bytes ?? readBytes(from);
      JsBridge.triggerDownload(p.posix.basename(to), bytes);
      return;
    }

    JsBridge.syncJsonRequest('POST', '/api/fs/rename', {
      'from': from,
      'to': to,
    });
  }

  Future<void> renameAsync(String fromRaw, String toRaw) async {
    await initialize();
    final from = normalize(fromRaw);
    final to = normalize(toRaw);
    if (from == to) return;
    _mutationGeneration++;

    final existing = await statAsync(from);
    if (existing != null) {
      _applyRenameInMemory(from, to, existing);
    }

    if (to.startsWith('/downloads/')) {
      final bytes = _nodes[to]?.bytes ?? await readBytesAsync(from);
      JsBridge.triggerDownload(p.posix.basename(to), bytes);
      return;
    }

    await _enqueuePaths([from, to], () async {
      await JsBridge.asyncJsonRequest('POST', '/api/fs/rename', {
        'from': from,
        'to': to,
      });
    });
  }

  void copy(String fromRaw, String toRaw) {
    ensureInitialized();
    final from = normalize(fromRaw);
    final to = normalize(toRaw);
    if (from == to) return;
    _mutationGeneration++;

    if (to.startsWith('/downloads/')) {
      final bytes = readBytes(from);
      _nodes[to] = VfsNode(
        path: to,
        isDir: false,
        size: bytes.length,
        bytes: bytes,
      );
      JsBridge.triggerDownload(p.posix.basename(to), bytes);
      return;
    }

    final srcNode = stat(from);
    final res = JsBridge.syncJsonRequest('POST', '/api/fs/copy', {
      'from': from,
      'to': to,
    });
    _ensureParentDirsInMemory(to);
    _nodes[to] = VfsNode(
      path: to,
      isDir: false,
      size: (res['size'] as num?)?.toInt() ?? (srcNode?.size ?? 0),
      mtimeMs:
          (res['mtimeMs'] as num?)?.toInt() ??
          DateTime.now().millisecondsSinceEpoch,
      bytes: srcNode?.bytes != null ? Uint8List.fromList(srcNode!.bytes!) : null,
    );
  }

  Future<void> copyAsync(String fromRaw, String toRaw) async {
    await initialize();
    final from = normalize(fromRaw);
    final to = normalize(toRaw);
    if (from == to) return;
    _mutationGeneration++;

    if (to.startsWith('/downloads/')) {
      final bytes = await readBytesAsync(from);
      _nodes[to] = VfsNode(
        path: to,
        isDir: false,
        size: bytes.length,
        bytes: bytes,
      );
      JsBridge.triggerDownload(p.posix.basename(to), bytes);
      return;
    }

    final srcNode = await statAsync(from);
    _ensureParentDirsInMemory(to);
    _nodes[to] = VfsNode(
      path: to,
      isDir: false,
      size: srcNode?.size ?? 0,
      mtimeMs: DateTime.now().millisecondsSinceEpoch,
      bytes: srcNode?.bytes != null ? Uint8List.fromList(srcNode!.bytes!) : null,
    );

    await _enqueuePaths([from, to], () async {
      final res = await JsBridge.asyncJsonRequest('POST', '/api/fs/copy', {
        'from': from,
        'to': to,
      });
      if (res['ok'] == true) {
        final node = _nodes[to];
        if (node != null) {
          node.size = (res['size'] as num?)?.toInt() ?? node.size;
          node.mtimeMs = (res['mtimeMs'] as num?)?.toInt() ?? node.mtimeMs;
        }
      } else if (srcNode?.bytes != null) {
        await JsBridge.asyncBinaryWrite(
          '/api/fs/write?path=${Uri.encodeQueryComponent(to)}&mode=write',
          srcNode!.bytes!,
        );
      }
    });
  }

  List<VfsNode> list(String rawDir, {bool recursive = false}) {
    ensureInitialized();
    final norm = normalize(rawDir);
    final prefix = norm == '/' ? '/' : '$norm/';
    final results = <VfsNode>[];
    for (final entry in _nodes.entries) {
      final path = entry.key;
      if (path == norm || !path.startsWith(prefix)) continue;
      final rel = path.substring(prefix.length);
      if (!recursive && rel.contains('/')) continue;
      results.add(entry.value);
    }
    return results;
  }
}
