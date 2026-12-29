import 'package:flutter/foundation.dart';

import '../../core/app_settings.dart';
import '../../core/device_platform.dart';
import 'authenticator.dart';

enum LockChange { done, cancelled, noScreenLock }

/// The optional lock of the app. It protects what the app shows, nothing else: the backup runs regardless.
class LockController extends ChangeNotifier {
  LockController({
    required this.settings,
    required this.device,
    required this.authenticator,
    DateTime Function()? clock,
  }) : _clock = clock ?? DateTime.now,
       _locked = settings.lockEnabled;

  final AppSettings settings;
  final DevicePlatform device;
  final Authenticator authenticator;
  final DateTime Function() _clock;

  /// How long the app may stay in the background before it locks again.
  static const grace = Duration(minutes: 1);

  bool _locked;
  bool _noScreenLock = false;
  bool _authenticating = false;
  DateTime? _hiddenAt;
  int _promptRequests = 0;

  bool get enabled => settings.lockEnabled;
  bool get locked => _locked;

  /// Locked, and the phone has lost its screen lock: explain instead of asking.
  bool get noScreenLock => _noScreenLock;

  /// Increases when a locked app comes back and should ask again.
  int get promptRequests => _promptRequests;

  /// Whether what arrives now (a link) must wait for the unlock.
  bool get wouldLock => _locked || _expired;

  bool get _expired {
    final at = _hiddenAt;
    if (!enabled || at == null) return false;
    final away = _clock().difference(at);
    // A negative duration: the clock was moved back.
    return away > grace || away.isNegative;
  }

  Future<void> start() => device.setSecure(enabled);

  void onHidden() => _hiddenAt ??= _clock();

  void onResumed() {
    final wasAway = _hiddenAt != null;
    final expired = _expired;
    // The prompt itself can send the app to the background (screen lock entry): do not ask twice.
    if (_authenticating) return;
    _hiddenAt = null;
    if (!wasAway) return;
    if (!_locked && expired) {
      _locked = true;
      notifyListeners();
    } else if (_locked) {
      _promptRequests++;
      notifyListeners();
    }
  }

  Future<bool> _ask(String reason) async {
    _authenticating = true;
    var ok = false;
    try {
      ok = await authenticator.authenticate(reason);
      return ok;
    } finally {
      _authenticating = false;
      // A success, or a cancel in front of the app, starts afresh.
      _hiddenAt = null;
    }
  }

  Future<void> unlock(String reason) async {
    if (!_locked || _authenticating) return;
    if (!await device.screenLockSet()) {
      _noScreenLock = true;
      notifyListeners();
      return;
    }
    _noScreenLock = false;
    if (await _ask(reason)) {
      _locked = false;
      notifyListeners();
    }
  }

  /// The phone has no screen lock any more: turns the app lock off so that the user is not locked out.
  Future<void> giveUp() async {
    if (!_noScreenLock || await device.screenLockSet()) return;
    await _apply(false);
    _noScreenLock = false;
    _locked = false;
    notifyListeners();
  }

  /// Turning the lock on or off requires authenticating.
  Future<LockChange> setEnabled(bool on, String reason) async {
    if (_authenticating) return LockChange.cancelled;
    final secure = await device.screenLockSet();
    if (on && !secure) return LockChange.noScreenLock;
    if (secure && !await _ask(reason)) return LockChange.cancelled;
    await _apply(on);
    notifyListeners();
    return LockChange.done;
  }

  Future<void> _apply(bool on) async {
    await settings.setLockEnabled(on);
    await device.setSecure(on);
  }
}
