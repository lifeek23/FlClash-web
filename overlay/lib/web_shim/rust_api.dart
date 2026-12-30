import 'dart:async';
import 'dart:convert';
import 'dart:js_interop';
import 'dart:math';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';

import 'js_bridge.dart';
import 'vfs.dart';
import 'web_core_bridge.dart';

export 'rust_api_editor.dart';

@JS('window.__flclashWeb.CoreSocket')
extension type _JSWebSocket._(JSObject _) implements JSObject {
  external factory _JSWebSocket(JSString url);
  external int get readyState;
  external set onopen(JSFunction? handler);
  external set onmessage(JSFunction? handler);
  external set onclose(JSFunction? handler);
  external set onerror(JSFunction? handler);
  external void send(JSAny data);
  external void close();
}

@JS()
extension type _JSMessageEvent._(JSObject _) implements JSObject {
  external JSAny? get data;
}

class RustLib {
  RustLib._();
  static final RustLib instance = RustLib._();

  bool _initialized = true;
  bool get initialized => _initialized;

  static Future<void> init() async {
    await WebFileSystem.instance.initialize();
    instance._initialized = true;
  }
}

bool get isRustLibInitialized => RustLib.instance.initialized;

class HotKeyFailure {
  final int id;
  final String reason;

  const HotKeyFailure({required this.id, required this.reason});

  @override
  int get hashCode => id.hashCode ^ reason.hashCode;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is HotKeyFailure &&
          runtimeType == other.runtimeType &&
          id == other.id &&
          reason == other.reason;
}

enum HotKeyModifier { alt, capsLock, control, fn, meta, shift }

class HotKeySpec {
  final int id;
  final int key;
  final List<HotKeyModifier> modifiers;

  const HotKeySpec({
    required this.id,
    required this.key,
    required this.modifiers,
  });

  @override
  int get hashCode => id.hashCode ^ key.hashCode ^ modifiers.hashCode;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is HotKeySpec &&
          runtimeType == other.runtimeType &&
          id == other.id &&
          key == other.key &&
          modifiers == other.modifiers;
}

Stream<int> hotKeyEvents() => const Stream<int>.empty();

List<HotKeyFailure> setHotKeys({required List<HotKeySpec> specs}) => const [];

Future<String> evaluateScript({
  required String script,
  required String config,
}) async {
  return JsBridge.evalClashScript(script, config);
}

enum IpcEventKind { connected, message, disconnected, failed }

class IpcEvent {
  final IpcEventKind kind;
  final int? pid;
  final BigInt? connection;
  final Uint8List payload;
  final String? error;

  const IpcEvent({
    required this.kind,
    this.pid,
    this.connection,
    required this.payload,
    this.error,
  });

  @override
  int get hashCode =>
      kind.hashCode ^
      pid.hashCode ^
      connection.hashCode ^
      payload.hashCode ^
      error.hashCode;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is IpcEvent &&
          runtimeType == other.runtimeType &&
          kind == other.kind &&
          pid == other.pid &&
          connection == other.connection &&
          payload == other.payload &&
          error == other.error;
}

class IpcServer {
  static const _ipcLabel = 'concord-ipc/1';
  static const _initiatorRole = 1;
  static const _nonceLength = 16;

  final String address;
  final StreamController<IpcEvent> _controller =
      StreamController<IpcEvent>.broadcast();
  final List<String> _pendingMessages = [];
  final List<Uint8List> _pendingIncoming = [];
  final Random _random = Random.secure();
  _JSWebSocket? _ws;
  BigInt _connectionCounter = BigInt.zero;
  BigInt? _activeConnection;
  String _sessionToken = '';
  Uint8List? _initiatorNonce;
  bool _handshaking = false;
  bool _closed = false;

  IpcServer._(this.address) {
    WebCoreBridge.instance.registerServer(
      address,
      onConnect: _connectWebSocket,
      onDisconnect: _disconnectWebSocket,
    );
  }

  static Future<IpcServer> bind({required String address}) async {
    return IpcServer._(address);
  }

  void _connectWebSocket(int pid, String sessionId) {
    if (_closed) return;
    _ws?.close();
    _pendingIncoming.clear();
    _pendingMessages.clear();
    _connectionCounter += BigInt.one;
    final connId = _connectionCounter;
    _activeConnection = connId;
    _sessionToken = sessionId;
    _handshaking = sessionId.isNotEmpty;
    _initiatorNonce = null;

    final url = JsBridge.wsUrl('/ws/core');
    final ws = _JSWebSocket(url.toJS);
    _ws = ws;

    ws.onopen = ((JSAny? _) {
      if (_closed || _ws != ws) return;
      _controller.add(
        IpcEvent(
          kind: IpcEventKind.connected,
          pid: pid,
          connection: connId,
          payload: Uint8List(0),
        ),
      );
      if (_handshaking) {
        final nonce = Uint8List.fromList(
          List<int>.generate(_nonceLength, (_) => _random.nextInt(256)),
        );
        _initiatorNonce = nonce;
        // Start the concord-ipc/1 handshake initiator step asynchronously
        // so IpcCoreTransport processes IpcEventKind.connected first.
        scheduleMicrotask(() {
          if (_closed || _ws != ws || !_handshaking) return;
          _controller.add(
            IpcEvent(
              kind: IpcEventKind.message,
              connection: connId,
              payload: nonce,
            ),
          );
        });
      } else {
        for (final msg in _pendingMessages) {
          ws.send(msg.toJS);
        }
        _pendingMessages.clear();
      }
    }).toJS;

    ws.onmessage = ((_JSMessageEvent evt) {
      if (_closed || _ws != ws) return;
      final data = evt.data;
      if (data != null && data.isA<JSString>()) {
        final str = (data as JSString).toDart;
        final bytes = Uint8List.fromList(utf8.encode(str));
        if (_handshaking) {
          _pendingIncoming.add(bytes);
        } else {
          _controller.add(
            IpcEvent(
              kind: IpcEventKind.message,
              connection: connId,
              payload: bytes,
            ),
          );
        }
      }
    }).toJS;

    ws.onclose = ((JSAny? _) {
      if (_closed || _ws != ws) return;
      _handshaking = false;
      _controller.add(
        IpcEvent(
          kind: IpcEventKind.disconnected,
          connection: connId,
          payload: Uint8List(0),
        ),
      );
    }).toJS;

    ws.onerror = ((JSAny? err) {
      if (_closed || _ws != ws) return;
      _handshaking = false;
      _controller.add(
        IpcEvent(
          kind: IpcEventKind.failed,
          connection: connId,
          payload: Uint8List(0),
          error: 'WebSocket connection error',
        ),
      );
    }).toJS;
  }

  void _disconnectWebSocket() {
    if (_closed) return;
    final connId = _activeConnection;
    _ws?.close();
    _ws = null;
    _handshaking = false;
    _pendingIncoming.clear();
    if (!_controller.isClosed) {
      _controller.add(
        IpcEvent(
          kind: IpcEventKind.disconnected,
          connection: connId,
          payload: Uint8List(0),
        ),
      );
    }
  }

  Stream<IpcEvent> events() => _controller.stream;

  void _handleHandshakeReply(List<int> message, BigInt connId) {
    final initiator = _initiatorNonce;
    if (initiator == null || message.length < _nonceLength) {
      _handshaking = false;
      return;
    }
    final responderNonce = message.sublist(0, _nonceLength);
    final data = BytesBuilder(copy: false)
      ..add(utf8.encode(_ipcLabel))
      ..addByte(_initiatorRole)
      ..add(initiator)
      ..add(responderNonce);
    final proof = Hmac(sha256, utf8.encode(_sessionToken))
        .convert(data.takeBytes())
        .bytes;
    _handshaking = false;
    scheduleMicrotask(() {
      if (_closed || _activeConnection != connId) return;
      _controller.add(
        IpcEvent(
          kind: IpcEventKind.message,
          connection: connId,
          payload: Uint8List.fromList(proof),
        ),
      );
      if (_pendingIncoming.isNotEmpty) {
        final queued = List<Uint8List>.of(_pendingIncoming);
        _pendingIncoming.clear();
        for (final bytes in queued) {
          _controller.add(
            IpcEvent(
              kind: IpcEventKind.message,
              connection: connId,
              payload: bytes,
            ),
          );
        }
      }
      final ws = _ws;
      if (ws != null && ws.readyState == 1 && _pendingMessages.isNotEmpty) {
        for (final msg in _pendingMessages) {
          ws.send(msg.toJS);
        }
        _pendingMessages.clear();
      }
    });
  }

  bool sendTo({required List<int> message, required BigInt connection}) {
    if (_closed || _activeConnection != connection) return false;
    if (_handshaking) {
      _handleHandshakeReply(message, connection);
      return true;
    }
    send(message: message);
    return true;
  }

  void send({required List<int> message}) {
    if (_closed) return;
    if (_handshaking && _activeConnection != null) {
      _handleHandshakeReply(message, _activeConnection!);
      return;
    }
    final text = utf8.decode(message);
    final ws = _ws;
    if (ws != null && ws.readyState == 1) {
      ws.send(text.toJS);
    } else {
      _pendingMessages.add(text);
    }
    if (text.contains('"config.apply"') ||
        text.contains('"config.patch"') ||
        text.contains('"engine.start"') ||
        text.contains('"engine.stop"') ||
        text.contains('"tun.start"') ||
        text.contains('"tun.stop"') ||
        text.contains('"config.setup"') ||
        text.contains('"config.update"') ||
        text.contains('"listener.start"') ||
        text.contains('"listener.stop"')) {
      Future.delayed(const Duration(milliseconds: 500), () {
        WebCoreBridge.instance.notifyNetworkChanged();
      });
      Future.delayed(const Duration(milliseconds: 1500), () {
        WebCoreBridge.instance.notifyNetworkChanged();
      });
    }
  }

  Future<void> close() async {
    if (_closed) return;
    _closed = true;
    _handshaking = false;
    WebCoreBridge.instance.unregisterServer(address);
    _ws?.close();
    _ws = null;
    await _controller.close();
  }
}

Future<Uint8List?> transcodeCharset({
  required List<int> bytes,
  required String label,
  required bool lossy,
}) async {
  try {
    return Uint8List.fromList(bytes);
  } catch (_) {
    return null;
  }
}

Future<String?> appIconFile({
  required String processPath,
  required int size,
  required String cacheDir,
}) async => null;

// Device
Future<int> osMajorVersion() async => 0;

String? programFilesDir() => null;

// Fonts
Future<List<String>> systemFontFamilies() async => const [];

// Launch
Future<bool> isAutostartEnabled({
  required String id,
  required String executable,
}) async => false;

Future<bool> setAutostart({
  required String id,
  required String displayName,
  required String executable,
  required bool enabled,
}) async => false;

Future<bool> registerUrlScheme({
  required String scheme,
  required String executable,
}) async => false;

int? readLocalMachineDword({required String key, required String value}) => null;

String? readLocalMachineString({required String key, required String value}) =>
    null;

// Proxy
class ProxyCommand {
  final String program;
  final List<String> args;
  final bool optional;

  const ProxyCommand({
    required this.program,
    required this.args,
    required this.optional,
  });

  @override
  int get hashCode => program.hashCode ^ args.hashCode ^ optional.hashCode;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ProxyCommand &&
          runtimeType == other.runtimeType &&
          program == other.program &&
          args == other.args &&
          optional == other.optional;
}

Future<List<ProxyCommand>?> planStartSystemProxy({
  required int port,
  required List<String> bypassDomain,
  String? pacScript,
}) async => const [
  ProxyCommand(program: 'true', args: [], optional: false),
];

Future<List<ProxyCommand>?> planStopSystemProxy() async => const [
  ProxyCommand(program: 'true', args: [], optional: false),
];

Future<bool> startSystemProxy({
  required int port,
  required List<String> bypassDomain,
  String? pacScript,
}) async => true;

Future<bool> stopSystemProxy() async => true;

// Network
bool _networkBridgeHooked = false;
String? _lastNetworkSignature;

Future<void> _emitCurrentNetworkState({bool force = false}) async {
  if (_networkStateController.isClosed) return;
  try {
    await WebFileSystem.instance.refreshNetworkInterfacesAsync();
  } catch (_) {}
  if (_networkStateController.isClosed) return;
  final signature = WebFileSystem.instance.primaryInterfaceSignature;
  if (!force && signature == _lastNetworkSignature) {
    return;
  }
  _lastNetworkSignature = signature;
  final hasTun = WebFileSystem.instance.hasActiveTunInterface;
  _networkStateController.add(NetworkState(wifi: false, vpn: hasTun));
}

void _ensureNetworkBridgeHooked() {
  if (_networkBridgeHooked) return;
  _networkBridgeHooked = true;
  WebCoreBridge.instance.addNetworkChangeListener(() {
    unawaited(_emitCurrentNetworkState());
  });
}

final StreamController<NetworkState> _networkStateController =
    StreamController<NetworkState>.broadcast(
  onListen: () {
    _ensureNetworkBridgeHooked();
    Future.microtask(() {
      unawaited(_emitCurrentNetworkState(force: true));
    });
  },
);

Stream<NetworkState> networkChanges() {
  _ensureNetworkBridgeHooked();
  if (_networkStateController.hasListener) {
    Future.microtask(() {
      unawaited(_emitCurrentNetworkState(force: true));
    });
  }
  return _networkStateController.stream;
}

class NetworkState {
  final bool wifi;
  final bool vpn;
  final String? uplink;

  const NetworkState({required this.wifi, required this.vpn, this.uplink});

  @override
  int get hashCode => wifi.hashCode ^ vpn.hashCode ^ uplink.hashCode;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is NetworkState &&
          runtimeType == other.runtimeType &&
          wifi == other.wifi &&
          vpn == other.vpn &&
          uplink == other.uplink;
}

// Wi-Fi
enum WifiSsidPermission { granted, denied, permanentlyDenied }

Future<String?> currentWifiSsid() async => null;

Future<WifiSsidPermission> checkWifiSsidPermission() async =>
    WifiSsidPermission.granted;

Future<WifiSsidPermission> requestWifiSsidPermission() async =>
    WifiSsidPermission.granted;
