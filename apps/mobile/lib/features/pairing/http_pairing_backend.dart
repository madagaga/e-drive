import 'package:e_drive_api/e_drive_api.dart';

import '../../core/api_client.dart';
import 'pairing_flow.dart';

/// [PairingBackend] over the generated client. The three calls are public: no token is sent.
class HttpPairingBackend implements PairingBackend {
  HttpPairingBackend({ApiClient Function(Uri baseUrl)? clientFor})
    : _clientFor = clientFor ?? _defaultClient;

  final ApiClient Function(Uri baseUrl) _clientFor;

  static ApiClient _defaultClient(Uri baseUrl) => ApiClient(baseUrl: baseUrl);

  /// One short-lived client per call: the instance is not known to be reachable yet, and nothing is kept.
  Future<T> _with<T>(
    Uri baseUrl,
    Future<T> Function(DefaultApi api) call,
  ) async {
    final client = _clientFor(baseUrl);
    try {
      return await call(client.defaultApi);
    } catch (e) {
      throw ApiFailure.from(e);
    } finally {
      client.close();
    }
  }

  @override
  Future<InstanceInfo> info(Uri baseUrl) => _with(baseUrl, (api) async {
    final response = await api.getVersion();
    final data = response.data;
    if (data == null) throw const ApiFailure(ApiFailureKind.server);
    return InstanceInfo(
      version: data.version,
      secureBaseUrl: secureBaseUrl(baseUrl, response.realUri),
    );
  });

  /// The https address behind [asked] when `GET /api/version` ended at [answered] after a redirect; null when nothing
  /// changes. Only an upgrade on the same host counts: a redirect must not send the code to another machine.
  static Uri? secureBaseUrl(Uri asked, Uri answered) {
    const path = '/api/version';
    if (asked.scheme != 'http' ||
        answered.scheme != 'https' ||
        answered.host != asked.host ||
        !answered.path.endsWith(path)) {
      return null;
    }
    return Uri(
      scheme: 'https',
      host: answered.host,
      port: answered.hasPort ? answered.port : null,
      path: answered.path.substring(0, answered.path.length - path.length),
    );
  }

  @override
  Future<String> claim(
    Uri baseUrl, {
    required String code,
    required String deviceName,
    required String platform,
  }) => _with(baseUrl, (api) async {
    final response = await api.claimDevicePairing(
      claimDevicePairingRequest: ClaimDevicePairingRequest(
        (b) => b
          ..code = code
          ..name = deviceName
          ..platform = platform,
      ),
    );
    final data = response.data;
    if (data == null) throw const ApiFailure(ApiFailureKind.server);
    return data.pollToken;
  });

  @override
  Future<PollResult> poll(Uri baseUrl, String pollToken) => _with(baseUrl, (
    api,
  ) async {
    final response = await api.pollDevicePairing(
      pollDevicePairingRequest: PollDevicePairingRequest(
        (b) => b..pollToken = pollToken,
      ),
    );
    final data = response.data;
    if (data == null) throw const ApiFailure(ApiFailureKind.server);
    final state = switch (data.state) {
      PollDevicePairing200ResponseStateEnum.claimed => PollState.claimed,
      PollDevicePairing200ResponseStateEnum.approved => PollState.approved,
      PollDevicePairing200ResponseStateEnum.denied => PollState.denied,
      PollDevicePairing200ResponseStateEnum.expired => PollState.expired,
      PollDevicePairing200ResponseStateEnum.collected => PollState.collected,
      _ => throw const ApiFailure(ApiFailureKind.server),
    };
    return PollResult(state, token: data.token, deviceId: data.deviceId);
  });
}
