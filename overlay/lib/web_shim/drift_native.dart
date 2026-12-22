import 'dart:async';
import 'dart:typed_data';

import 'package:drift/drift.dart';
import 'package:drift/wasm.dart';
import 'package:path/path.dart' as p;
import 'package:sqlite3/wasm.dart';

import 'dart_io.dart';
import 'js_bridge.dart';
import 'vfs.dart';

Future<WasmSqlite3>? _sqliteRuntime;
final InMemoryFileSystem _sharedSqliteVfs = InMemoryFileSystem();
final Set<String> _seededSqlitePaths = {};
final Set<_VfsSyncInterceptor> _activeInterceptors = {};
bool _unloadHookRegistered = false;

void _ensureUnloadHook() {
  if (_unloadHookRegistered) return;
  _unloadHookRegistered = true;
  JsBridge.registerBeforeUnload(() {
    for (final interceptor in List<_VfsSyncInterceptor>.of(_activeInterceptors)) {
      interceptor.flushSyncIfDirty();
    }
  });
}

Future<WasmSqlite3> _getSqlite3() => _sqliteRuntime ??= _loadSqlite3();

Future<WasmSqlite3> _loadSqlite3() async {
  try {
    final bytes = await JsBridge.takeSqliteRuntime();
    if (bytes != null) {
      try {
        return _registerSqlite3(await WasmSqlite3.load(bytes));
      } catch (_) {
        // A failed prewarm can be retried through the local streaming loader.
      }
    }
    return _registerSqlite3(
      await WasmSqlite3.loadFromUrl(Uri.parse('sqlite3.wasm')),
    );
  } catch (_) {
    _sqliteRuntime = null;
    rethrow;
  }
}

WasmSqlite3 _registerSqlite3(WasmSqlite3 sqlite3) {
  sqlite3.registerVirtualFileSystem(_sharedSqliteVfs, makeDefault: true);
  return sqlite3;
}

void _writeFileToSqliteVfs(String normPath, Uint8List bytes) {
  final opened = _sharedSqliteVfs.xOpen(
    Sqlite3Filename(normPath),
    SqlFlag.SQLITE_OPEN_READWRITE | SqlFlag.SQLITE_OPEN_CREATE,
  );
  try {
    opened.file.xTruncate(bytes.length);
    if (bytes.isNotEmpty) {
      opened.file.xWrite(bytes, 0);
    }
  } finally {
    opened.file.xClose();
  }
}

Uint8List? _readFileFromSqliteVfs(String normPath) {
  try {
    final opened = _sharedSqliteVfs.xOpen(
      Sqlite3Filename(normPath),
      SqlFlag.SQLITE_OPEN_READONLY,
    );
    try {
      final size = opened.file.xFileSize();
      final buf = Uint8List(size);
      if (size > 0) {
        opened.file.xRead(buf, 0);
      }
      return buf;
    } finally {
      opened.file.xClose();
    }
  } catch (_) {
    return null;
  }
}

void _flushSqliteFileSync(String rawPath) {
  final normPath = WebFileSystem.instance.normalize(rawPath);
  final bytes = _readFileFromSqliteVfs(normPath);
  if (bytes != null && bytes.isNotEmpty) {
    WebFileSystem.instance.writeBytes(normPath, bytes);
  }
}

Future<void> _flushSqliteFileAsync(String rawPath) async {
  final normPath = WebFileSystem.instance.normalize(rawPath);
  final bytes = _readFileFromSqliteVfs(normPath);
  if (bytes != null && bytes.isNotEmpty) {
    await WebFileSystem.instance.writeBytesAsync(normPath, bytes);
  }
}

class _VfsSyncInterceptor extends QueryInterceptor {
  static const _debounceDelay = Duration(milliseconds: 250);
  static const _maxWaitDelay = Duration(milliseconds: 1000);

  final String dbPath;
  Timer? _debounceTimer;
  Timer? _maxWaitTimer;
  bool _dirty = false;
  bool _flushing = false;

  _VfsSyncInterceptor(this.dbPath) {
    _activeInterceptors.add(this);
    _ensureUnloadHook();
  }

  void _scheduleFlush() {
    _dirty = true;
    _debounceTimer?.cancel();
    _debounceTimer = Timer(_debounceDelay, _triggerFlush);
    _maxWaitTimer ??= Timer(_maxWaitDelay, _triggerFlush);
  }

  void _triggerFlush() {
    _debounceTimer?.cancel();
    _debounceTimer = null;
    _maxWaitTimer?.cancel();
    _maxWaitTimer = null;
    if (!_dirty || _flushing) return;
    unawaited(_pumpFlush());
  }

  Future<void> _pumpFlush() async {
    if (_flushing) return;
    _flushing = true;
    try {
      while (_dirty) {
        _dirty = false;
        await _flushSqliteFileAsync(dbPath);
      }
    } catch (_) {
      // Keep running even if a background persist fails transiently.
    } finally {
      _flushing = false;
    }
  }

  void flushSyncIfDirty() {
    if (!_dirty && _debounceTimer == null) return;
    _debounceTimer?.cancel();
    _debounceTimer = null;
    _maxWaitTimer?.cancel();
    _maxWaitTimer = null;
    _dirty = false;
    try {
      _flushSqliteFileSync(dbPath);
    } catch (_) {}
  }

  bool _isReadOnlyCustomStatement(String statement) {
    final upper = statement.trim().toUpperCase();
    if (upper.startsWith('SELECT ') ||
        upper.startsWith('EXPLAIN ') ||
        upper.startsWith('BEGIN') ||
        upper.startsWith('ROLLBACK') ||
        upper.startsWith('SAVEPOINT') ||
        upper.startsWith('RELEASE')) {
      return true;
    }
    if (upper.startsWith('PRAGMA ') && !upper.contains('=')) {
      return true;
    }
    return false;
  }

  @override
  Future<void> commitTransaction(TransactionExecutor inner) async {
    await super.commitTransaction(inner);
    _scheduleFlush();
  }

  @override
  Future<void> close(QueryExecutor inner) async {
    await super.close(inner);
    _debounceTimer?.cancel();
    _debounceTimer = null;
    _maxWaitTimer?.cancel();
    _maxWaitTimer = null;
    if (_dirty) {
      await _pumpFlush();
    }
    _activeInterceptors.remove(this);
  }

  @override
  Future<void> runBatched(
    QueryExecutor executor,
    BatchedStatements statements,
  ) async {
    await super.runBatched(executor, statements);
    if (executor is! TransactionExecutor) {
      _scheduleFlush();
    }
  }

  @override
  Future<int> runInsert(
    QueryExecutor executor,
    String statement,
    List<Object?> args,
  ) async {
    final res = await super.runInsert(executor, statement, args);
    if (executor is! TransactionExecutor) {
      _scheduleFlush();
    }
    return res;
  }

  @override
  Future<int> runUpdate(
    QueryExecutor executor,
    String statement,
    List<Object?> args,
  ) async {
    final res = await super.runUpdate(executor, statement, args);
    if (executor is! TransactionExecutor) {
      _scheduleFlush();
    }
    return res;
  }

  @override
  Future<int> runDelete(
    QueryExecutor executor,
    String statement,
    List<Object?> args,
  ) async {
    final res = await super.runDelete(executor, statement, args);
    if (executor is! TransactionExecutor) {
      _scheduleFlush();
    }
    return res;
  }

  @override
  Future<void> runCustom(
    QueryExecutor executor,
    String statement,
    List<Object?> args,
  ) async {
    final upper = statement.trim().toUpperCase();
    if (upper.startsWith('VACUUM INTO') && args.isNotEmpty) {
      final targetRaw = args.first?.toString() ?? '';
      final targetNorm = WebFileSystem.instance.normalize(targetRaw);
      await super.runCustom(executor, 'VACUUM INTO ?', [targetNorm]);
      await _flushSqliteFileAsync(targetNorm);
      return;
    }
    await super.runCustom(executor, statement, args);
    if (executor is! TransactionExecutor &&
        !_isReadOnlyCustomStatement(statement)) {
      _scheduleFlush();
    }
  }
}

class NativeDatabase extends LazyDatabase {
  NativeDatabase(
    File file, {
    bool logStatements = false,
    void Function(CommonDatabase)? setup,
    bool cachePreparedStatements = false,
  }) : super(() => _openWasmDatabase(
          file,
          logStatements: logStatements,
          setup: setup,
        ));

  static QueryExecutor createInBackground(
    File file, {
    bool logStatements = false,
    void Function(CommonDatabase)? setup,
    bool cachePreparedStatements = false,
  }) {
    return NativeDatabase(
      file,
      logStatements: logStatements,
      setup: setup,
      cachePreparedStatements: cachePreparedStatements,
    );
  }

  static Future<QueryExecutor> _openWasmDatabase(
    File file, {
    bool logStatements = false,
    void Function(CommonDatabase)? setup,
  }) async {
    final normPath = WebFileSystem.instance.normalize(file.path);
    final sqlite3 = await _getSqlite3();
    if (!_seededSqlitePaths.contains(normPath)) {
      _seededSqlitePaths.add(normPath);
      if (await WebFileSystem.instance.isFileAsync(normPath)) {
        try {
          final existingBytes = await WebFileSystem.instance.readBytesAsync(
            normPath,
          );
          if (existingBytes.isNotEmpty) {
            _writeFileToSqliteVfs(normPath, existingBytes);
          }
        } catch (_) {}
      }
    }
    final wasmDb = WasmDatabase(
      sqlite3: sqlite3,
      path: normPath,
      logStatements: logStatements,
      setup: (db) {
        try {
          setup?.call(db);
        } catch (_) {}
        try {
          db.execute('PRAGMA journal_mode = MEMORY;');
        } catch (_) {}
      },
    );
    return wasmDb.interceptWith(_VfsSyncInterceptor(normPath));
  }
}

class DriftNativeOptions {
  final Future<Directory> Function()? databaseDirectory;
  final Future<String> Function()? tempDirectoryPath;

  const DriftNativeOptions({
    this.databaseDirectory,
    this.tempDirectoryPath,
  });
}

QueryExecutor driftDatabase({
  required String name,
  DriftNativeOptions? native,
}) {
  return LazyDatabase(() async {
    String dirPath = '/data';
    if (native?.databaseDirectory != null) {
      final dir = await native!.databaseDirectory!();
      dirPath = dir.path;
    }
    final dbFile = File(p.posix.join(dirPath, '$name.sqlite'));
    return NativeDatabase.createInBackground(dbFile);
  });
}
