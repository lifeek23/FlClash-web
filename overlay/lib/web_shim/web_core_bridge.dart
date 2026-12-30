import 'dart:async';

import 'js_bridge.dart';
import 'vfs.dart';

class WebCoreBridge {
  WebCoreBridge._();

  static final WebCoreBridge instance = WebCoreBridge._();

  final Map<String, void Function(int pid, String sessionId)> _connectHandlers =
      {};
  final Map<String, void Function()> _disconnectHandlers = {};
  final List<void Function()> _networkChangeListeners = [];

  bool Function()? _isDisconnected;
  Future<void> Function()? _reconnectHandler;
  bool _triggersRegistered = false;
  bool _reconnecting = false;
  int _passiveAttempts = 0;
  DateTime? _lastReconnectAttempt;
  Timer? _passiveTimer;

  static const _reconnectCooldown = Duration(milliseconds: 2500);
  static const _passiveRetryDelay = Duration(milliseconds: 1500);
  static const _maxPassiveAttempts = 2;

  void addNetworkChangeListener(void Function() listener) {
    _networkChangeListeners.add(listener);
  }

  void notifyNetworkChanged() {
    for (final listener in List<void Function()>.of(_networkChangeListeners)) {
      listener();
    }
  }

  void registerServer(
    String address, {
    required void Function(int pid, String sessionId) onConnect,
    required void Function() onDisconnect,
  }) {
    _connectHandlers[address] = onConnect;
    _disconnectHandlers[address] = onDisconnect;
  }

  void unregisterServer(String address) {
    _connectHandlers.remove(address);
    _disconnectHandlers.remove(address);
  }

  void notifyProcessStarted(String address, int pid, [String sessionId = '']) {
    final handler = _connectHandlers[address];
    if (handler != null) {
      handler(pid, sessionId);
    } else {
      for (final h in _connectHandlers.values) {
        h(pid, sessionId);
      }
    }
  }

  void notifyProcessKilled(String address) {
    final handler = _disconnectHandlers[address];
    if (handler != null) {
      handler();
    }
  }

  void setReconnectHandler({
    required bool Function() isDisconnected,
    required Future<void> Function() reconnect,
  }) {
    _isDisconnected = isDisconnected;
    _reconnectHandler = reconnect;
    if (!_triggersRegistered) {
      _triggersRegistered = true;
      JsBridge.registerReconnectTriggers(() {
        unawaited(triggerReconnect(fromUserFocus: true));
      });
    }
  }

  void clearReconnectHandler() {
    _passiveTimer?.cancel();
    _passiveTimer = null;
    _isDisconnected = null;
    _reconnectHandler = null;
    _reconnecting = false;
  }

  void onCoreConnected() {
    _passiveAttempts = 0;
    _passiveTimer?.cancel();
    _passiveTimer = null;
  }

  void onCoreDisconnected({required bool isVisible}) {
    if (!isVisible || _passiveAttempts >= _maxPassiveAttempts) {
      return;
    }
    _passiveTimer?.cancel();
    _passiveAttempts++;
    _passiveTimer = Timer(_passiveRetryDelay, () {
      _passiveTimer = null;
      unawaited(triggerReconnect(fromUserFocus: false));
    });
  }

  Future<void> triggerReconnect({bool fromUserFocus = true}) async {
    final isDisconnected = _isDisconnected;
    final reconnectHandler = _reconnectHandler;
    if (isDisconnected == null || reconnectHandler == null) {
      return;
    }
    if (_reconnecting || !isDisconnected()) {
      return;
    }
    final now = DateTime.now();
    final last = _lastReconnectAttempt;
    if (last != null && now.difference(last) < _reconnectCooldown) {
      return;
    }
    _reconnecting = true;
    _lastReconnectAttempt = now;
    try {
      final reachable = await WebFileSystem.instance.refreshCoreStateAsync();
      if (!reachable || _isDisconnected == null || !_isDisconnected!()) {
        return;
      }
      await reconnectHandler();
    } catch (_) {
      // Keep UI quiet on transient reconnect failures; next focus event retries.
    } finally {
      _reconnecting = false;
    }
  }
}
