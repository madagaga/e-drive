// ignore_for_file: prefer_initializing_formals
// (private named parameters cannot be initializing formals)

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../../core/credentials.dart';
import 'pairing_flow.dart';
import 'pairing_link.dart';

/// Drives the pair screen: turns scanned or typed codes into a [PairingFlow] run and exposes its latest state.
class PairController extends ChangeNotifier {
  PairController({
    required PairingFlow flow,
    required Future<String> Function() deviceName,
    required Future<void> Function(Credentials) onApproved,
    this.invalidScanDuration = const Duration(seconds: 3),
  }) : _flow = flow,
       _deviceName = deviceName,
       _onApproved = onApproved;

  final PairingFlow _flow;
  final Future<String> Function() _deviceName;
  final Future<void> Function(Credentials) _onApproved;
  final Duration invalidScanDuration;

  PairingState _state = const PairingIdle();
  bool _invalidScan = false;
  StreamSubscription<PairingState>? _sub;
  Timer? _invalidTimer;
  bool _disposed = false;

  PairingState get state => _state;

  /// True for a few seconds after the camera read something that is not an e-drive pairing code.
  bool get invalidScan => _invalidScan;

  /// The scanner is only looked at while nothing is in progress.
  bool get scanning => _state is PairingIdle;

  /// Called for every frame that contains a QR code; ignored while a pairing is in progress.
  void onQrDetected(String raw) {
    if (!scanning) return;
    final link = PairingLink.tryParseQr(raw);
    if (link == null) {
      _flagInvalidScan();
      return;
    }
    start(link);
  }

  /// Manual entry. Returns false (and starts nothing) when the address or the code is not plausible.
  bool submitManual(String address, String code) {
    final link = PairingLink.tryParseManual(address, code);
    if (link == null) return false;
    start(link);
    return true;
  }

  /// Deep link `edrive://pair?...`. Returns false for anything else.
  bool onDeepLink(Uri uri) {
    final link = PairingLink.tryParseQr(uri.toString());
    if (link == null) return false;
    start(link);
    return true;
  }

  void start(PairingLink link) {
    _sub?.cancel();
    _set(PairingConnecting(link));
    _sub = _run(link).listen(
      _onState,
      onError: (Object _) =>
          _set(const PairingFailed(PairingProblem.unexpected)),
    );
  }

  Stream<PairingState> _run(PairingLink link) async* {
    final name = await _deviceName();
    yield* _flow.run(link, deviceName: name);
  }

  Future<void> _onState(PairingState s) async {
    if (_disposed) return;
    if (s is PairingApproved) {
      try {
        await _onApproved(s.credentials);
      } catch (_) {
        // The token could not be stored: the pairing is useless, the device must be removed on the computer.
        _set(const PairingFailed(PairingProblem.unexpected));
        return;
      }
    }
    _set(s);
  }

  /// "Scan again" and "Cancel": back to the scanner.
  void reset() {
    _sub?.cancel();
    _sub = null;
    _set(const PairingIdle());
  }

  void _flagInvalidScan() {
    _invalidScan = true;
    _invalidTimer?.cancel();
    _invalidTimer = Timer(invalidScanDuration, () {
      _invalidScan = false;
      if (!_disposed) notifyListeners();
    });
    notifyListeners();
  }

  void _set(PairingState s) {
    _state = s;
    _invalidScan = false;
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _sub?.cancel();
    _invalidTimer?.cancel();
    super.dispose();
  }
}
