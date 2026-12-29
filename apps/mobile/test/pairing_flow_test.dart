import 'dart:async';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/features/pairing/pairing_flow.dart';
import 'package:edrive/features/pairing/pairing_link.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

final link = PairingLink.tryParseQr(validQr)!;

Future<List<PairingState>> run(FakeBackend backend, {PairingFlow? flow}) =>
    (flow ?? fastFlow(backend)).run(link, deviceName: 'Pixel 8').toList();

void main() {
  group('claim then poll', () {
    test(
      'goes connecting, waiting, approved and hands the token out once',
      () async {
        final backend = FakeBackend(version: '0.3.0')
          ..pollScript.addAll([
            claimedPoll,
            claimedPoll,
            const PollResult(
              PollState.approved,
              token: 'edv_secret',
              deviceId: 'dev-1',
            ),
          ]);

        final states = await run(backend);

        expect(states[0], isA<PairingConnecting>());
        final waiting = states[1] as PairingWaiting;
        expect(waiting.info.version, '0.3.0');
        expect(waiting.link.host, 'nas.local:8080');
        final approved = states.last as PairingApproved;
        expect(approved.credentials.token, 'edv_secret');
        expect(approved.credentials.deviceId, 'dev-1');
        expect(
          approved.credentials.baseUrl,
          Uri.parse('http://nas.local:8080'),
        );
        expect(states.whereType<PairingApproved>(), hasLength(1));

        expect(backend.claimedCode, validCode);
        expect(backend.claimedName, 'Pixel 8');
        expect(backend.claimedPlatform, 'android');
        expect(backend.calls, ['info', 'claim', 'poll', 'poll', 'poll']);
        // Polling stops at the first terminal state: nothing is asked after the token was handed out.
        expect(backend.pollScript, isEmpty);
        expect(backend.sleeps, everyElement(const Duration(seconds: 2)));
      },
    );

    test('an instance that redirects to https is used in https', () async {
      final https = Uri.parse('https://nas.local');
      final backend = FakeBackend()
        ..secureBaseUrl = https
        ..pollScript.addAll([
          claimedPoll,
          const PollResult(PollState.approved, token: 't', deviceId: 'd'),
        ]);

      final states = await run(backend);

      expect(backend.urls, [https, https, https]);
      expect((states[1] as PairingWaiting).link.baseUrl, https);
      expect((states.last as PairingApproved).credentials.baseUrl, https);
    });

    test(
      'a pairing whose token was already collected is a failure, never a second approval',
      () async {
        final backend = FakeBackend()
          ..pollScript.addAll([
            claimedPoll,
            const PollResult(PollState.collected),
          ]);

        final states = await run(backend);

        expect(
          (states.last as PairingFailed).problem,
          PairingProblem.collected,
        );
        expect(states.whereType<PairingApproved>(), isEmpty);
      },
    );

    test('approved without a token or device id is unexpected', () async {
      for (final bad in const [
        PollResult(PollState.approved),
        PollResult(PollState.approved, token: 'edv_x'),
        PollResult(PollState.approved, token: '', deviceId: 'd'),
      ]) {
        final states = await run(FakeBackend()..pollScript.add(bad));
        expect(
          (states.last as PairingFailed).problem,
          PairingProblem.unexpected,
        );
      }
    });

    test('denied by the owner', () async {
      final backend = FakeBackend()
        ..pollScript.addAll([claimedPoll, const PollResult(PollState.denied)]);
      expect((await run(backend)).last, isA<PairingDenied>());
      expect(backend.pollCount, 2);
    });

    test('expired according to the server', () async {
      final backend = FakeBackend()
        ..pollScript.add(const PollResult(PollState.expired));
      expect((await run(backend)).last, isA<PairingExpired>());
    });

    test(
      'expired because the server forgot the pairing (404 on poll)',
      () async {
        final backend = FakeBackend()
          ..pollScript.add(
            const ApiFailure(ApiFailureKind.notFound, statusCode: 404),
          );
        expect((await run(backend)).last, isA<PairingExpired>());
      },
    );

    test('expired on the phone when the owner never answers', () async {
      final backend = FakeBackend();
      for (var i = 0; i < 1000; i++) {
        backend.pollScript.add(claimedPoll);
      }
      final states = await run(
        backend,
        flow: fastFlow(backend, timeout: const Duration(seconds: 20)),
      );
      expect(states.last, isA<PairingExpired>());
      expect(
        backend.pollCount,
        9,
      ); // 2 s apart, the deadline falls on the tenth tick
    });
  });

  group('failures', () {
    test('an unknown, expired or used code (404 on claim)', () async {
      final backend = FakeBackend()
        ..claimError = const ApiFailure(
          ApiFailureKind.notFound,
          statusCode: 404,
        );
      final states = await run(backend);
      expect(
        (states.last as PairingFailed).problem,
        PairingProblem.invalidCode,
      );
      expect(backend.pollCount, 0);
    });

    test('too many attempts (429 on claim)', () async {
      final backend = FakeBackend()
        ..claimError = const ApiFailure(
          ApiFailureKind.rateLimited,
          statusCode: 429,
        );
      expect(
        ((await run(backend)).last as PairingFailed).problem,
        PairingProblem.rateLimited,
      );
    });

    test('an unreachable instance fails before the code is sent', () async {
      final backend = FakeBackend()
        ..infoError = const ApiFailure(ApiFailureKind.network);
      final states = await run(backend);
      expect((states.last as PairingFailed).problem, PairingProblem.network);
      expect(backend.calls, ['info']);
    });

    test(
      'an address that is not an e-drive instance (404 on /api/version) does not try the code',
      () async {
        final backend = FakeBackend()
          ..infoError = const ApiFailure(
            ApiFailureKind.notFound,
            statusCode: 404,
          );
        final states = await run(backend);
        expect(
          (states.last as PairingFailed).problem,
          PairingProblem.unexpected,
        );
        expect(backend.calls, ['info']);
      },
    );

    test('a server error on claim is unexpected', () async {
      final backend = FakeBackend()
        ..claimError = const ApiFailure(ApiFailureKind.server, statusCode: 500);
      expect(
        ((await run(backend)).last as PairingFailed).problem,
        PairingProblem.unexpected,
      );
    });

    test('a hiccup while polling is retried', () async {
      final backend = FakeBackend()
        ..pollScript.addAll([
          const ApiFailure(ApiFailureKind.network),
          const ApiFailure(ApiFailureKind.network),
          const PollResult(PollState.approved, token: 't', deviceId: 'd'),
        ]);
      expect((await run(backend)).last, isA<PairingApproved>());
    });

    test('the network never comes back', () async {
      final backend = FakeBackend();
      for (var i = 0; i < 20; i++) {
        backend.pollScript.add(const ApiFailure(ApiFailureKind.network));
      }
      final states = await run(
        backend,
        flow: fastFlow(backend, maxNetworkErrors: 3),
      );
      expect((states.last as PairingFailed).problem, PairingProblem.network);
      expect(backend.pollCount, 3);
    });

    test('a successful poll resets the count of network errors', () async {
      final backend = FakeBackend()
        ..pollScript.addAll([
          const ApiFailure(ApiFailureKind.network),
          const ApiFailure(ApiFailureKind.network),
          claimedPoll,
          const ApiFailure(ApiFailureKind.network),
          const ApiFailure(ApiFailureKind.network),
          const PollResult(PollState.denied),
        ]);
      final states = await run(
        backend,
        flow: fastFlow(backend, maxNetworkErrors: 3),
      );
      expect(states.last, isA<PairingDenied>());
    });

    test('rate limited while polling backs off', () async {
      final backend = FakeBackend()
        ..pollScript.addAll([
          const ApiFailure(ApiFailureKind.rateLimited, statusCode: 429),
          const ApiFailure(ApiFailureKind.rateLimited, statusCode: 429),
          const PollResult(PollState.denied),
        ]);
      await run(backend);
      expect(backend.sleeps, [
        const Duration(seconds: 2),
        const Duration(seconds: 4),
        const Duration(seconds: 8),
      ]);
    });

    test('a revoked or odd answer while polling is unexpected', () async {
      final backend = FakeBackend()
        ..pollScript.add(
          const ApiFailure(ApiFailureKind.server, statusCode: 500),
        );
      expect(
        ((await run(backend)).last as PairingFailed).problem,
        PairingProblem.unexpected,
      );
    });
  });

  test('cancelling the subscription stops the polling', () async {
    final backend = FakeBackend();
    final gate = Completer<PollResult>();
    backend.pollScript.add(gate.future);
    final seen = <PairingState>[];
    final sub = fastFlow(
      backend,
    ).run(link, deviceName: 'Pixel 8').listen(seen.add);
    await pumpEventQueue();
    expect(seen.last, isA<PairingWaiting>());
    await sub.cancel();
    gate.complete(claimedPoll);
    await pumpEventQueue();
    expect(backend.pollCount, 1);
  });
}
