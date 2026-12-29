// ignore_for_file: prefer_initializing_formals
// (private named parameters cannot be initializing formals)

import 'package:flutter/foundation.dart';

import 'api_client.dart';
import 'credentials.dart';

enum SessionPhase { starting, unpaired, paired }

/// Why the phone is back at the pairing screen without the user asking for it.
enum UnpairedReason { none, revoked }

enum UnpairOutcome { done, failed }

/// Whether the phone is paired, and the authenticated client when it is.
class Session extends ChangeNotifier {
  Session({
    required CredentialsStore store,
    ApiClient Function(Credentials, VoidCallback onUnauthorized)? clientFactory,
  }) : _store = store,
       _clientFactory = clientFactory ?? _defaultFactory;

  final CredentialsStore _store;
  final ApiClient Function(Credentials, VoidCallback) _clientFactory;

  static ApiClient _defaultFactory(
    Credentials c,
    VoidCallback onUnauthorized,
  ) => ApiClient(
    baseUrl: c.baseUrl,
    token: c.token,
    onUnauthorized: onUnauthorized,
  );

  SessionPhase _phase = SessionPhase.starting;
  UnpairedReason _reason = UnpairedReason.none;
  Credentials? _credentials;
  ApiClient? _client;

  SessionPhase get phase => _phase;
  UnpairedReason get reason => _reason;
  Credentials? get credentials => _credentials;
  ApiClient? get client => _client;

  /// Whether the last [verify] reached the instance; null before the first answer.
  bool? get reachable => _reachable;
  bool? _reachable;

  void _setReachable(bool value, ApiClient client) {
    if (_reachable == value || !identical(client, _client)) return;
    _reachable = value;
    notifyListeners();
  }

  /// Reads the stored credentials, then checks in the background that the token is still accepted.
  Future<void> start() async {
    Credentials? c;
    try {
      c = await _store.read();
    } catch (_) {
      // Unreadable storage (Keystore key lost): same as not paired. Nothing is deleted; pairing again overwrites it.
      c = null;
    }
    if (c == null) {
      _phase = SessionPhase.unpaired;
      notifyListeners();
      return;
    }
    _enter(c);
    await verify();
  }

  /// `GET /api/auth/me`. Only a clear "no" ends the session: being offline keeps the phone paired.
  Future<void> verify() async {
    final client = _client;
    if (client == null) return;
    try {
      final state = (await client.defaultApi.getAuthState()).data;
      _setReachable(true, client);
      if (state != null && !state.authenticated && identical(client, _client)) {
        await _revoked();
      }
    } catch (e) {
      final failure = ApiFailure.from(e);
      _setReachable(failure.kind != ApiFailureKind.network, client);
      if (failure.kind == ApiFailureKind.unauthorized &&
          identical(client, _client)) {
        await _revoked();
      }
    }
  }

  /// Stores the credentials of a freshly approved pairing and enters the app.
  Future<void> completePairing(Credentials c) async {
    await _store.write(c);
    _reason = UnpairedReason.none;
    _enter(c);
  }

  /// "Unpair this phone": revokes the device on the instance, then forgets everything. Without [force], a network
  /// failure leaves the phone paired and returns [UnpairOutcome.failed] so the UI can offer to unpair anyway.
  Future<UnpairOutcome> unpair({bool force = false}) async {
    final client = _client;
    final c = _credentials;
    if (client == null || c == null) return UnpairOutcome.done;
    try {
      await client.defaultApi.revokeDevice(id: c.deviceId);
    } catch (e) {
      final kind = ApiFailure.from(e).kind;
      // 401 (already revoked) and 404 (already gone) leave nothing to revoke.
      final gone =
          kind == ApiFailureKind.unauthorized ||
          kind == ApiFailureKind.notFound;
      if (!gone && !force) return UnpairOutcome.failed;
    }
    await _leave(UnpairedReason.none);
    return UnpairOutcome.done;
  }

  void _enter(Credentials c) {
    _client?.close();
    _reachable = null;
    _credentials = c;
    _client = _clientFactory(c, () => _revoked());
    _phase = SessionPhase.paired;
    notifyListeners();
  }

  Future<void> _revoked() async {
    if (_phase != SessionPhase.paired) return;
    await _leave(UnpairedReason.revoked);
  }

  Future<void> _leave(UnpairedReason reason) async {
    await _store.clear();
    _client?.close();
    _client = null;
    _credentials = null;
    _reason = reason;
    _phase = SessionPhase.unpaired;
    notifyListeners();
  }

  @override
  void dispose() {
    _client?.close();
    super.dispose();
  }
}
