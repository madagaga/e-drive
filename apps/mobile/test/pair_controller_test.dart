import 'package:edrive/core/credentials.dart';
import 'package:edrive/features/pairing/pair_controller.dart';
import 'package:edrive/features/pairing/pairing_flow.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

void main() {
  late FakeBackend backend;
  late List<Credentials> approved;
  late PairController controller;

  setUp(() {
    backend = FakeBackend();
    approved = [];
    controller = PairController(
      flow: fastFlow(backend),
      deviceName: () async => 'Pixel 8',
      onApproved: (c) async => approved.add(c),
    );
  });

  tearDown(() => controller.dispose());

  test('garbage from the camera is flagged and ignored', () async {
    controller.onQrDetected('hello');
    expect(controller.invalidScan, isTrue);
    expect(controller.state, isA<PairingIdle>());
    expect(backend.calls, isEmpty);
  });

  test(
    'a good code runs the whole pairing and hands the credentials over once',
    () async {
      backend.pollScript.addAll([
        claimedPoll,
        const PollResult(PollState.approved, token: 'edv_x', deviceId: 'd1'),
      ]);
      controller.onQrDetected(validQr);
      expect(controller.state, isA<PairingConnecting>());
      await pumpEventQueue();
      expect(controller.state, isA<PairingApproved>());
      expect(approved, hasLength(1));
      expect(approved.single.token, 'edv_x');
    },
  );

  test(
    'frames after the first are ignored while a pairing is in progress',
    () async {
      backend.pollScript.add(const PollResult(PollState.denied));
      controller.onQrDetected(validQr);
      controller.onQrDetected(validQr);
      controller.onQrDetected(validQr);
      await pumpEventQueue();
      expect(backend.calls.where((c) => c == 'claim'), hasLength(1));
      expect(controller.state, isA<PairingDenied>());
    },
  );

  test(
    'reset after a refusal scans again, and a new code starts a new pairing',
    () async {
      backend.pollScript.addAll([
        const PollResult(PollState.denied),
        const PollResult(PollState.denied),
      ]);
      controller.onQrDetected(validQr);
      await pumpEventQueue();
      controller.reset();
      expect(controller.scanning, isTrue);
      controller.onQrDetected(validQr);
      await pumpEventQueue();
      expect(backend.calls.where((c) => c == 'claim'), hasLength(2));
    },
  );

  test('a deep link goes straight to the claim step', () async {
    backend.pollScript.add(const PollResult(PollState.expired));
    expect(controller.onDeepLink(Uri.parse(validQr)), isTrue);
    await pumpEventQueue();
    expect(backend.claimedCode, validCode);
    expect(controller.state, isA<PairingExpired>());
  });

  test('a deep link that is not a pairing link is ignored', () {
    expect(controller.onDeepLink(Uri.parse('edrive://other')), isFalse);
    expect(controller.onDeepLink(Uri.parse('https://example.org/')), isFalse);
    expect(controller.state, isA<PairingIdle>());
  });

  test('credentials that cannot be stored fail the pairing', () async {
    controller.dispose();
    controller = PairController(
      flow: fastFlow(backend),
      deviceName: () async => 'Pixel 8',
      onApproved: (_) async => throw StateError('keystore unavailable'),
    );
    backend.pollScript.add(
      const PollResult(PollState.approved, token: 't', deviceId: 'd'),
    );
    controller.onQrDetected(validQr);
    await pumpEventQueue();
    expect(
      (controller.state as PairingFailed).problem,
      PairingProblem.unexpected,
    );
  });
}
