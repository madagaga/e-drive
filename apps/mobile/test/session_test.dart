import 'package:dio/dio.dart';
import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/credentials.dart';
import 'package:edrive/core/platform.dart';
import 'package:edrive/core/session.dart';
import 'package:edrive/features/pairing/http_pairing_backend.dart';
import 'package:edrive/features/pairing/pairing_flow.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

final baseUrl = Uri.parse('http://nas.local:8080');
final creds = Credentials(
  baseUrl: baseUrl,
  token: 'edv_secret',
  deviceId: 'dev-1',
);

Session sessionOn(FakeAdapter adapter, MemoryCredentialsStore store) => Session(
  store: store,
  clientFactory: (c, onUnauthorized) => ApiClient(
    baseUrl: c.baseUrl,
    token: c.token,
    onUnauthorized: onUnauthorized,
    adapter: adapter,
  ),
);

void main() {
  group('ApiClient', () {
    test('sends the bearer and no cookie or CSRF header', () async {
      final adapter = FakeAdapter({
        'GET /api/version': (200, {'version': '0.3.0', 'instance_id': 'a'}),
      });
      await clientOn(adapter, token: 'edv_secret').defaultApi.getVersion();
      final headers = adapter.requests.single.headers;
      expect(headers['Authorization'], 'Bearer edv_secret');
      expect(
        headers.keys.map((k) => k.toLowerCase()),
        isNot(contains('cookie')),
      );
      expect(
        headers.keys.map((k) => k.toLowerCase()),
        isNot(contains('x-csrf-token')),
      );
    });

    test('sends no Authorization header while unpaired', () async {
      final adapter = FakeAdapter({
        'GET /api/version': (200, {'version': '0.3.0', 'instance_id': 'a'}),
      });
      await clientOn(adapter).defaultApi.getVersion();
      expect(
        adapter.requests.single.headers.containsKey('Authorization'),
        isFalse,
      );
    });

    test('a trailing slash on the base URL does not double up', () async {
      final adapter = FakeAdapter({
        'GET /api/version': (200, {'version': '0.3.0', 'instance_id': 'a'}),
      });
      final c = ApiClient(
        baseUrl: Uri.parse('http://nas.local:8080/drive/'),
        adapter: adapter,
      );
      expect(c.dio.options.baseUrl, 'http://nas.local:8080/drive');
    });

    test('has timeouts', () {
      final c = clientOn(FakeAdapter({}));
      expect(c.dio.options.connectTimeout, isNotNull);
      expect(c.dio.options.receiveTimeout, isNotNull);
    });

    test(
      'maps a 401 to the unauthorized callback and to ApiFailureKind.unauthorized',
      () async {
        final adapter = FakeAdapter({
          'GET /api/auth/me': (401, {'error': 'unauthenticated'}),
        });
        var calls = 0;
        final client = clientOn(
          adapter,
          token: 'edv_secret',
          onUnauthorized: () => calls++,
        );
        await expectLater(
          client.defaultApi.getAuthState(),
          throwsA(
            isA<DioException>().having(
              (e) => ApiFailure.from(e).kind,
              'kind',
              ApiFailureKind.unauthorized,
            ),
          ),
        );
        expect(calls, 1);
      },
    );

    test('a 401 without a token (pairing calls) is not a revocation', () async {
      final adapter = FakeAdapter({'GET /api/version': (401, null)});
      var calls = 0;
      final client = clientOn(adapter, onUnauthorized: () => calls++);
      await expectLater(
        client.defaultApi.getVersion(),
        throwsA(isA<DioException>()),
      );
      expect(calls, 0);
    });

    test('classifies failures', () {
      DioException http(int code) => DioException(
        requestOptions: RequestOptions(),
        response: Response(requestOptions: RequestOptions(), statusCode: code),
        type: DioExceptionType.badResponse,
      );
      expect(ApiFailure.from(http(404)).kind, ApiFailureKind.notFound);
      expect(ApiFailure.from(http(429)).kind, ApiFailureKind.rateLimited);
      expect(ApiFailure.from(http(500)).kind, ApiFailureKind.server);
      expect(
        ApiFailure.from(
          DioException(
            requestOptions: RequestOptions(),
            type: DioExceptionType.connectionTimeout,
          ),
        ).kind,
        ApiFailureKind.network,
      );
      expect(
        ApiFailure.from(
          DioException(
            requestOptions: RequestOptions(),
            type: DioExceptionType.connectionError,
          ),
        ).kind,
        ApiFailureKind.network,
      );
    });
  });

  group('HttpPairingBackend (generated client against a fake server)', () {
    test('claim then poll through the real wire format', () async {
      Object? claimBody;
      final adapter = FakeAdapter({
        'GET /api/version': (
          200,
          {
            'version': '0.3.0',
            'instance_id': '5e8d3c52-1a0e-4a49-b6c4-0f4e2b2d9e11',
          },
        ),
        'POST /api/devices/pair/claim': (RequestOptions o) {
          claimBody = o.data;
          return (200, {'pairing_id': 'p1', 'poll_token': 'poll-1'});
        },
        'POST /api/devices/pair/poll': (
          200,
          {'state': 'approved', 'token': 'edv_secret', 'device_id': 'dev-1'},
        ),
      });
      final backend = HttpPairingBackend(
        clientFor: (u) => ApiClient(baseUrl: u, adapter: adapter),
      );

      expect((await backend.info(baseUrl)).version, '0.3.0');
      final pollToken = await backend.claim(
        baseUrl,
        code: validCode,
        deviceName: 'Pixel 8',
        platform: 'android',
      );
      expect(pollToken, 'poll-1');
      expect(claimBody, {
        'code': validCode,
        'name': 'Pixel 8',
        'platform': 'android',
      });
      final r = await backend.poll(baseUrl, pollToken);
      expect(r.state, PollState.approved);
      expect(r.token, 'edv_secret');
      expect(r.deviceId, 'dev-1');
      // No bearer on the public pairing calls.
      expect(
        adapter.requests.every((r) => !r.headers.containsKey('Authorization')),
        isTrue,
      );
    });

    test('an http address redirected to https is upgraded, same host only', () {
      Uri? upgrade(String asked, String answered) =>
          HttpPairingBackend.secureBaseUrl(
            Uri.parse(asked),
            Uri.parse(answered),
          );
      expect(
        upgrade(
          'http://drive.example.com',
          'https://drive.example.com/api/version',
        ),
        Uri.parse('https://drive.example.com'),
      );
      expect(
        upgrade('http://nas:8080/drive', 'https://nas:8443/drive/api/version'),
        Uri.parse('https://nas:8443/drive'),
      );
      expect(upgrade('http://nas', 'http://nas/api/version'), isNull);
      expect(upgrade('https://nas', 'https://nas/api/version'), isNull);
      expect(upgrade('http://nas', 'https://other/api/version'), isNull);
      expect(upgrade('http://nas', 'https://nas/login'), isNull);
    });

    test('maps every poll state', () async {
      for (final s in PollState.values) {
        final adapter = FakeAdapter({
          'POST /api/devices/pair/poll': (200, {'state': s.name}),
        });
        final backend = HttpPairingBackend(
          clientFor: (u) => ApiClient(baseUrl: u, adapter: adapter),
        );
        expect((await backend.poll(baseUrl, 't')).state, s);
      }
    });

    test('404 and 429 on claim become typed failures', () async {
      for (final (status, kind) in [
        (404, ApiFailureKind.notFound),
        (429, ApiFailureKind.rateLimited),
      ]) {
        final adapter = FakeAdapter({
          'POST /api/devices/pair/claim': (status, {'error': 'x'}),
        });
        final backend = HttpPairingBackend(
          clientFor: (u) => ApiClient(baseUrl: u, adapter: adapter),
        );
        await expectLater(
          backend.claim(
            baseUrl,
            code: validCode,
            deviceName: 'x',
            platform: 'android',
          ),
          throwsA(isA<ApiFailure>().having((f) => f.kind, 'kind', kind)),
        );
      }
    });

    test('an unreachable instance is a network failure', () async {
      final adapter = FakeAdapter({
        'GET /api/version': DioException.connectionError(
          requestOptions: RequestOptions(),
          reason: 'down',
        ),
      });
      final backend = HttpPairingBackend(
        clientFor: (u) => ApiClient(baseUrl: u, adapter: adapter),
      );
      await expectLater(
        backend.info(baseUrl),
        throwsA(
          isA<ApiFailure>().having(
            (f) => f.kind,
            'kind',
            ApiFailureKind.network,
          ),
        ),
      );
    });

    test(
      'an answer that is not an e-drive version is a server failure',
      () async {
        final adapter = FakeAdapter({
          'GET /api/version': (200, {'hello': 'world'}),
        });
        final backend = HttpPairingBackend(
          clientFor: (u) => ApiClient(baseUrl: u, adapter: adapter),
        );
        await expectLater(
          backend.info(baseUrl),
          throwsA(
            isA<ApiFailure>().having(
              (f) => f.kind,
              'kind',
              ApiFailureKind.server,
            ),
          ),
        );
      },
    );
  });

  group('Session', () {
    test('starts unpaired without stored credentials', () async {
      final s = sessionOn(FakeAdapter({}), MemoryCredentialsStore());
      await s.start();
      expect(s.phase, SessionPhase.unpaired);
      expect(s.reason, UnpairedReason.none);
    });

    test('starts paired when the token is still accepted', () async {
      final adapter = FakeAdapter({
        'GET /api/auth/me': (
          200,
          {'authenticated': true, 'setup_required': false},
        ),
      });
      final s = sessionOn(adapter, MemoryCredentialsStore(creds));
      await s.start();
      expect(s.phase, SessionPhase.paired);
      expect(s.credentials, creds);
      expect(
        adapter.requests.single.headers['Authorization'],
        'Bearer edv_secret',
      );
    });

    test(
      'a 401 sends the phone back to pairing and wipes the storage',
      () async {
        final store = MemoryCredentialsStore(creds);
        final s = sessionOn(
          FakeAdapter({'GET /api/auth/me': (401, null)}),
          store,
        );
        await s.start();
        expect(s.phase, SessionPhase.unpaired);
        expect(s.reason, UnpairedReason.revoked);
        expect(s.client, isNull);
        expect(store.value, isNull);
      },
    );

    test('"not authenticated" from /api/auth/me is a revocation too', () async {
      final store = MemoryCredentialsStore(creds);
      final adapter = FakeAdapter({
        'GET /api/auth/me': (
          200,
          {'authenticated': false, 'setup_required': false},
        ),
      });
      final s = sessionOn(adapter, store);
      await s.start();
      expect(s.phase, SessionPhase.unpaired);
      expect(s.reason, UnpairedReason.revoked);
      expect(store.value, isNull);
    });

    test('being offline at start keeps the phone paired', () async {
      final adapter = FakeAdapter({
        'GET /api/auth/me': DioException.connectionError(
          requestOptions: RequestOptions(),
          reason: 'down',
        ),
      });
      final store = MemoryCredentialsStore(creds);
      final s = sessionOn(adapter, store);
      await s.start();
      expect(s.phase, SessionPhase.paired);
      expect(store.value, creds);
    });

    test('a 401 on any later call also unpairs', () async {
      final store = MemoryCredentialsStore(creds);
      final adapter = FakeAdapter({
        'GET /api/auth/me': (
          200,
          {'authenticated': true, 'setup_required': false},
        ),
        'GET /api/version': (401, null),
      });
      final s = sessionOn(adapter, store);
      await s.start();
      await expectLater(
        s.client!.defaultApi.getVersion(),
        throwsA(isA<DioException>()),
      );
      await pumpEventQueue();
      expect(s.phase, SessionPhase.unpaired);
      expect(s.reason, UnpairedReason.revoked);
      expect(store.value, isNull);
    });

    test('completePairing stores the credentials and enters the app', () async {
      final store = MemoryCredentialsStore();
      final s = sessionOn(FakeAdapter({}), store);
      await s.start();
      await s.completePairing(creds);
      expect(s.phase, SessionPhase.paired);
      expect(store.value, creds);
    });

    test('unpair revokes the device, then clears the storage', () async {
      final store = MemoryCredentialsStore(creds);
      final adapter = FakeAdapter({
        'GET /api/auth/me': (
          200,
          {'authenticated': true, 'setup_required': false},
        ),
        'DELETE /api/devices/dev-1': (204, null),
      });
      final s = sessionOn(adapter, store);
      await s.start();
      expect(await s.unpair(), UnpairOutcome.done);
      expect(adapter.requests.last.method, 'DELETE');
      expect(
        adapter.requests.last.headers['Authorization'],
        'Bearer edv_secret',
      );
      expect(s.phase, SessionPhase.unpaired);
      expect(s.reason, UnpairedReason.none);
      expect(store.value, isNull);
    });

    test('unpair offline keeps the phone paired, until forced', () async {
      final store = MemoryCredentialsStore(creds);
      final adapter = FakeAdapter({
        'GET /api/auth/me': (
          200,
          {'authenticated': true, 'setup_required': false},
        ),
        'DELETE /api/devices/dev-1': DioException.connectionError(
          requestOptions: RequestOptions(),
          reason: 'down',
        ),
      });
      final s = sessionOn(adapter, store);
      await s.start();
      expect(await s.unpair(), UnpairOutcome.failed);
      expect(s.phase, SessionPhase.paired);
      expect(store.value, creds);
      expect(await s.unpair(force: true), UnpairOutcome.done);
      expect(s.phase, SessionPhase.unpaired);
      expect(store.value, isNull);
    });

    test(
      'unpair when the device was already revoked (401) just forgets',
      () async {
        final store = MemoryCredentialsStore(creds);
        final adapter = FakeAdapter({
          'GET /api/auth/me': (
            200,
            {'authenticated': true, 'setup_required': false},
          ),
          'DELETE /api/devices/dev-1': (401, null),
        });
        final s = sessionOn(adapter, store);
        await s.start();
        expect(await s.unpair(), UnpairOutcome.done);
        expect(store.value, isNull);
      },
    );
  });

  group('device name', () {
    test('prefixes the brand unless the model already says it', () {
      expect(
        composeDeviceName(brand: 'samsung', model: 'SM-S918B'),
        'Samsung SM-S918B',
      );
      expect(
        composeDeviceName(brand: 'google', model: 'Pixel 8'),
        'Google Pixel 8',
      );
      expect(
        composeDeviceName(brand: 'Xiaomi', model: 'Xiaomi 14'),
        'Xiaomi 14',
      );
      expect(composeDeviceName(brand: '', model: ''), 'Android phone');
      expect(composeDeviceName(brand: 'x', model: 'y' * 100).length, 64);
    });
  });
}
