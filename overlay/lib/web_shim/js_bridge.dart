import 'dart:async';
import 'dart:convert';
import 'dart:js_interop';
import 'dart:typed_data';

@JS('window.__flclashWeb.takeInitialSnapshot')
external JSPromise<JSString> _jsTakeInitialSnapshot();

@JS('window.__flclashPublicAssets.takeSqliteRuntime')
external JSPromise<JSUint8Array?> _jsTakeSqliteRuntime();

@JS('window.__flclashWeb.asyncJsonRequest')
external JSPromise<JSString> _jsAsyncJsonRequest(
  JSString method,
  JSString url,
  JSString? jsonBody,
);

@JS('window.__flclashWeb.asyncBinaryWrite')
external JSPromise<JSString> _jsAsyncBinaryWrite(
  JSString url,
  JSUint8Array bytes,
);

@JS('window.__flclashWeb.asyncReadBytes')
external JSPromise<JSUint8Array?> _jsAsyncReadBytes(JSString vpath);

@JS('window.__flclashWeb.syncJsonRequest')
external JSString _jsSyncJsonRequest(
  JSString method,
  JSString url,
  JSString? jsonBody,
);

@JS('window.__flclashWeb.syncBinaryWrite')
external JSString _jsSyncBinaryWrite(
  JSString url,
  JSUint8Array bytes,
);

@JS('window.__flclashWeb.registerBeforeUnload')
external void _jsRegisterBeforeUnload(JSFunction callback);

@JS('window.__flclashWeb.registerReconnectTriggers')
external void _jsRegisterReconnectTriggers(JSFunction callback);

@JS('window.__flclashWeb.asyncReadFile')
external JSPromise<_JsFileReadResult> _jsAsyncReadFile(
  JSString vpath,
  JSNumber start,
  JSNumber? end,
);

extension type _JsFileReadResult._(JSObject _) implements JSObject {
  external JSUint8Array get bytes;
  external JSNumber get size;
  external JSNumber? get mtimeMs;
  external JSBoolean get complete;
}

class WebFileReadResult {
  final Uint8List bytes;
  final int size;
  final int? mtimeMs;
  final bool complete;

  const WebFileReadResult({
    required this.bytes,
    required this.size,
    required this.mtimeMs,
    required this.complete,
  });
}

@JS('window.__flclashWeb.syncReadBase64')
external JSString _jsSyncReadBase64(JSString vpath);

@JS('window.__flclashWeb.triggerDownload')
external JSBoolean _jsTriggerDownload(JSString filename, JSString base64Data);

@JS('window.__flclashWeb.pickFile')
external JSPromise<JSString> _jsPickFile();

@JS('window.__flclashWeb.evalClashScript')
external JSString _jsEvalClashScript(
  JSString scriptSource,
  JSString configJsonStr,
  JSString profileName,
);

@JS('window.location.protocol')
external JSString get _jsLocationProtocol;

@JS('window.location.host')
external JSString get _jsLocationHost;

@JS('window.open')
external JSAny? _jsWindowOpen(JSString url, JSString target);

class JsBridge {
  static Future<Map<String, dynamic>?> takeInitialSnapshot() async {
    try {
      final response = (await _jsTakeInitialSnapshot().toDart).toDart;
      return response.isEmpty
          ? null
          : jsonDecode(response) as Map<String, dynamic>;
    } catch (_) {
      return null;
    }
  }

  static Future<Uint8List?> takeSqliteRuntime() async {
    try {
      return (await _jsTakeSqliteRuntime().toDart)?.toDart;
    } catch (_) {
      return null;
    }
  }

  static String get wsProtocol =>
      _jsLocationProtocol.toDart == 'https:' ? 'wss:' : 'ws:';

  static String get host => _jsLocationHost.toDart;

  static String wsUrl(String path) {
    final normalized = path.startsWith('/') ? path : '/$path';
    return '$wsProtocol//$host$normalized';
  }

  static void openUrl(String url) {
    _jsWindowOpen(url.toJS, '_blank'.toJS);
  }

  static void registerBeforeUnload(void Function() callback) {
    try {
      _jsRegisterBeforeUnload(callback.toJS);
    } catch (_) {}
  }

  static void registerReconnectTriggers(void Function() callback) {
    try {
      _jsRegisterReconnectTriggers(callback.toJS);
    } catch (_) {}
  }

  static Future<Map<String, dynamic>> asyncJsonRequest(
    String method,
    String url, [
    Map<String, dynamic>? body,
  ]) async {
    try {
      final jsPromise = _jsAsyncJsonRequest(
        method.toJS,
        url.toJS,
        body != null ? jsonEncode(body).toJS : null,
      );
      final jsString = await jsPromise.toDart;
      final raw = jsString.toDart;
      final outer = jsonDecode(raw) as Map<String, dynamic>;
      final status = outer['status'] as int? ?? 500;
      final text = outer['text'] as String? ?? '';
      if (status >= 200 && status < 300 && text.isNotEmpty) {
        try {
          return jsonDecode(text) as Map<String, dynamic>;
        } catch (_) {
          return {'ok': true, 'text': text};
        }
      }
      return {'ok': false, 'status': status, 'error': outer['error'] ?? text};
    } catch (e) {
      return {'ok': false, 'status': 500, 'error': e.toString()};
    }
  }

  static Future<Map<String, dynamic>> asyncBinaryWrite(
    String url,
    Uint8List bytes,
  ) async {
    try {
      final jsString = await _jsAsyncBinaryWrite(url.toJS, bytes.toJS).toDart;
      final raw = jsString.toDart;
      final outer = jsonDecode(raw) as Map<String, dynamic>;
      final status = outer['status'] as int? ?? 500;
      final text = outer['text'] as String? ?? '';
      if (status >= 200 && status < 300 && text.isNotEmpty) {
        try {
          return jsonDecode(text) as Map<String, dynamic>;
        } catch (_) {
          return {'ok': true};
        }
      }
      return {'ok': false, 'status': status, 'error': outer['error'] ?? text};
    } catch (e) {
      return {'ok': false, 'status': 500, 'error': e.toString()};
    }
  }

  static Future<Uint8List?> asyncReadBytes(String vpath) async {
    try {
      final jsBytes = await _jsAsyncReadBytes(vpath.toJS).toDart;
      if (jsBytes == null) return null;
      return Uint8List.fromList(jsBytes.toDart);
    } catch (_) {
      return null;
    }
  }

  static Map<String, dynamic> syncJsonRequest(
    String method,
    String url, [
    Map<String, dynamic>? body,
  ]) {
    final raw = _jsSyncJsonRequest(
      method.toJS,
      url.toJS,
      body != null ? jsonEncode(body).toJS : null,
    ).toDart;
    final outer = jsonDecode(raw) as Map<String, dynamic>;
    final status = outer['status'] as int? ?? 500;
    final text = outer['text'] as String? ?? '';
    if (status >= 200 && status < 300 && text.isNotEmpty) {
      try {
        return jsonDecode(text) as Map<String, dynamic>;
      } catch (_) {
        return {'ok': true, 'text': text};
      }
    }
    return {'ok': false, 'status': status, 'error': outer['error'] ?? text};
  }

  static Map<String, dynamic> syncBinaryWrite(String url, Uint8List bytes) {
    final raw = _jsSyncBinaryWrite(url.toJS, bytes.toJS).toDart;
    final outer = jsonDecode(raw) as Map<String, dynamic>;
    final status = outer['status'] as int? ?? 500;
    final text = outer['text'] as String? ?? '';
    if (status >= 200 && status < 300 && text.isNotEmpty) {
      try {
        return jsonDecode(text) as Map<String, dynamic>;
      } catch (_) {
        return {'ok': true};
      }
    }
    return {'ok': false, 'status': status};
  }

  static Future<WebFileReadResult> readFile(
    String vpath, {
    int start = 0,
    int? end,
  }) async {
    final result = await _jsAsyncReadFile(
      vpath.toJS,
      start.toJS,
      end?.toJS,
    ).toDart;
    return WebFileReadResult(
      bytes: result.bytes.toDart,
      size: result.size.toDartInt,
      mtimeMs: result.mtimeMs?.toDartInt,
      complete: result.complete.toDart,
    );
  }

  static Map<String, dynamic> syncReadBase64(String vpath) {
    final raw = _jsSyncReadBase64(vpath.toJS).toDart;
    return jsonDecode(raw) as Map<String, dynamic>;
  }

  static bool triggerDownload(String filename, Uint8List bytes) {
    return _jsTriggerDownload(filename.toJS, base64Encode(bytes).toJS).toDart;
  }

  static Future<Map<String, dynamic>?> pickFile() async {
    final raw = (await _jsPickFile().toDart).toDart;
    final map = jsonDecode(raw) as Map<String, dynamic>;
    if (map['cancelled'] == true) {
      return null;
    }
    return map;
  }

  static String evalClashScript(
    String scriptSource,
    String configJsonStr, [
    String profileName = '',
  ]) {
    final raw = _jsEvalClashScript(
      scriptSource.toJS,
      configJsonStr.toJS,
      profileName.toJS,
    ).toDart;
    final res = jsonDecode(raw) as Map<String, dynamic>;
    if (res['ok'] == true && res['data'] is String) {
      return res['data'] as String;
    }
    throw Exception(res['error'] ?? 'Script evaluation failed');
  }
}
