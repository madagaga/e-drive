import 'dart:async';

import '../../core/api_client.dart';
import '../../core/credentials.dart';
import 'pairing_link.dart';

/// What the phone learns from `GET /api/version` before it claims the code.
class InstanceInfo {
  const InstanceInfo({required this.version, this.secureBaseUrl});
  final String version;

  /// Set when the instance redirected `http` to `https`: the address to use from then on. Redirects are only followed
  /// for GET, so the POST requests that come next would fail on the first address.
  final Uri? secureBaseUrl;
}

/// Answer of `POST /api/devices/pair/poll`.
enum PollState { claimed, approved, denied, expired, collected }

class PollResult {
  const PollResult(this.state, {this.token, this.deviceId});
  final PollState state;
  final String? token;
  final String? deviceId;
}

/// The three calls of the pairing, without Dio or generated types so the state machine is easy to test.
abstract interface class PairingBackend {
  Future<InstanceInfo> info(Uri baseUrl);

  /// Returns the poll token. Throws [ApiFailure] (404 = unknown, expired or used code).
  Future<String> claim(
    Uri baseUrl, {
    required String code,
    required String deviceName,
    required String platform,
  });

  Future<PollResult> poll(Uri baseUrl, String pollToken);
}

enum PairingProblem {
  /// The code is unknown, expired or already used (404 on claim).
  invalidCode,

  /// Too many wrong codes from this address (429).
  rateLimited,

  /// The instance cannot be reached.
  network,

  /// The pairing was finished elsewhere and the token was already handed out.
  collected,

  /// An unexpected answer from the server.
  unexpected,
}

sealed class PairingState {
  const PairingState();
}

/// Nothing is happening (the scanner is on).
class PairingIdle extends PairingState {
  const PairingIdle();
}

/// The code was read; the instance is being contacted.
class PairingConnecting extends PairingState {
  const PairingConnecting(this.link);
  final PairingLink link;
}

/// The code is claimed; the owner has to allow the phone in the web UI.
class PairingWaiting extends PairingState {
  const PairingWaiting(this.link, this.info);
  final PairingLink link;
  final InstanceInfo info;
}

/// The owner allowed the phone. Emitted once, with the only copy of the token.
class PairingApproved extends PairingState {
  const PairingApproved(this.credentials);
  final Credentials credentials;
}

class PairingDenied extends PairingState {
  const PairingDenied();
}

class PairingExpired extends PairingState {
  const PairingExpired();
}

class PairingFailed extends PairingState {
  const PairingFailed(this.problem);
  final PairingProblem problem;
}

/// The pairing state machine: claim the code, then poll until the owner decides.
///
/// [run] emits [PairingConnecting], [PairingWaiting] and finally exactly one terminal state ([PairingApproved],
/// [PairingDenied], [PairingExpired] or [PairingFailed]), then completes: polling stops at the first terminal state,
/// so an approved pairing is never polled again (the server hands the token out once). Cancelling the subscription
/// stops it.
class PairingFlow {
  PairingFlow(
    this._backend, {
    this.platform = 'android',
    this.pollInterval = const Duration(seconds: 2),
    this.timeout = const Duration(minutes: 6),
    this.maxConsecutiveNetworkErrors = 5,
    Future<void> Function(Duration)? sleep,
    DateTime Function()? now,
  }) : _sleep = sleep ?? ((d) => Future<void>.delayed(d)),
       _now = now ?? DateTime.now;

  final PairingBackend _backend;
  final String platform;
  final Duration pollInterval;

  /// The server expires a pairing after 5 minutes; the phone gives up a little later in case the clocks differ.
  final Duration timeout;
  final int maxConsecutiveNetworkErrors;
  final Future<void> Function(Duration) _sleep;
  final DateTime Function() _now;

  Stream<PairingState> run(PairingLink link, {required String deviceName}) {
    var cancelled = false;
    late final StreamController<PairingState> out;
    out = StreamController<PairingState>(
      onListen: () async {
        try {
          await _drive(link, deviceName, out.add, () => cancelled);
        } catch (e, st) {
          out.addError(e, st);
        }
        await out.close();
      },
      onCancel: () => cancelled = true,
    );
    return out.stream;
  }

  Future<void> _drive(
    PairingLink scanned,
    String deviceName,
    void Function(PairingState) emit,
    bool Function() cancelled,
  ) async {
    emit(PairingConnecting(scanned));

    final InstanceInfo info;
    final String pollToken;
    try {
      info = await _backend.info(scanned.baseUrl);
    } on ApiFailure catch (e) {
      // Not reachable, or not an e-drive instance (no /api/version): the code is not even tried.
      emit(
        PairingFailed(
          e.kind == ApiFailureKind.network
              ? PairingProblem.network
              : PairingProblem.unexpected,
        ),
      );
      return;
    }
    if (cancelled()) return;
    final link = PairingLink(
      baseUrl: info.secureBaseUrl ?? scanned.baseUrl,
      code: scanned.code,
    );
    try {
      pollToken = await _backend.claim(
        link.baseUrl,
        code: link.code,
        deviceName: deviceName,
        platform: platform,
      );
    } on ApiFailure catch (e) {
      emit(PairingFailed(_problemOf(e)));
      return;
    }
    if (cancelled()) return;
    emit(PairingWaiting(link, info));

    final deadline = _now().add(timeout);
    var interval = pollInterval;
    var networkErrors = 0;
    while (true) {
      await _sleep(interval);
      if (cancelled()) return;
      if (!_now().isBefore(deadline)) {
        emit(const PairingExpired());
        return;
      }
      final PollResult result;
      try {
        result = await _backend.poll(link.baseUrl, pollToken);
        networkErrors = 0;
        interval = pollInterval;
      } on ApiFailure catch (e) {
        if (cancelled()) return;
        switch (e.kind) {
          case ApiFailureKind.notFound:
            // The poll token is gone: the pairing expired and was purged.
            emit(const PairingExpired());
            return;
          case ApiFailureKind.rateLimited:
            interval = interval * 2;
            continue;
          case ApiFailureKind.network:
            if (++networkErrors >= maxConsecutiveNetworkErrors) {
              emit(const PairingFailed(PairingProblem.network));
              return;
            }
            continue;
          default:
            emit(const PairingFailed(PairingProblem.unexpected));
            return;
        }
      }
      if (cancelled()) return;
      switch (result.state) {
        case PollState.claimed:
          continue;
        case PollState.denied:
          emit(const PairingDenied());
          return;
        case PollState.expired:
          emit(const PairingExpired());
          return;
        case PollState.collected:
          emit(const PairingFailed(PairingProblem.collected));
          return;
        case PollState.approved:
          final token = result.token;
          final id = result.deviceId;
          if (token == null || token.isEmpty || id == null || id.isEmpty) {
            emit(const PairingFailed(PairingProblem.unexpected));
          } else {
            emit(
              PairingApproved(
                Credentials(baseUrl: link.baseUrl, token: token, deviceId: id),
              ),
            );
          }
          return;
      }
    }
  }

  static PairingProblem _problemOf(ApiFailure e) => switch (e.kind) {
    ApiFailureKind.notFound => PairingProblem.invalidCode,
    ApiFailureKind.rateLimited => PairingProblem.rateLimited,
    ApiFailureKind.network => PairingProblem.network,
    _ => PairingProblem.unexpected,
  };
}
