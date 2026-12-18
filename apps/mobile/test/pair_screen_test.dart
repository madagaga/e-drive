import 'dart:async';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/credentials.dart';
import 'package:edrive/core/session.dart';
import 'package:edrive/features/pairing/pair_controller.dart';
import 'package:edrive/features/pairing/pair_screen.dart';
import 'package:edrive/features/pairing/pairing_flow.dart';
import 'package:edrive/l10n/gen/app_localizations.dart';
import 'package:edrive/theme/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

class Harness {
  Harness({
    this.reason = UnpairedReason.none,
    this.locale = const Locale('en'),
  }) {
    controller = PairController(
      flow: PairingFlow(
        backend,
        pollInterval: Duration.zero,
        sleep: (_) async => await Future<void>.delayed(Duration.zero),
      ),
      deviceName: () async => 'Pixel 8',
      onApproved: (c) async => approved.add(c),
      invalidScanDuration: const Duration(seconds: 3),
    );
  }

  final UnpairedReason reason;
  final Locale locale;
  final backend = FakeBackend(version: '0.3.0');
  final scanner = FakeScanner();
  final approved = <Credentials>[];
  late final PairController controller;

  Widget get app => MaterialApp(
    theme: EDriveTheme.light,
    locale: locale,
    localizationsDelegates: const [
      AppLocalizations.delegate,
      GlobalMaterialLocalizations.delegate,
      GlobalWidgetsLocalizations.delegate,
      GlobalCupertinoLocalizations.delegate,
    ],
    supportedLocales: AppLocalizations.supportedLocales,
    home: PairScreen(controller: controller, scanner: scanner, reason: reason),
  );
}

void main() {
  const instruction =
      'On your computer open e-drive › Settings › Sessions & devices › Add a phone, then aim at the QR code';

  testWidgets('idle: title, instruction, torch and the manual entry link', (
    tester,
  ) async {
    final h = Harness();
    await tester.pumpWidget(h.app);

    expect(find.text('Pair this phone'), findsOneWidget);
    expect(find.text(instruction), findsOneWidget);
    expect(find.byKey(const Key('fake-camera')), findsOneWidget);
    expect(find.byKey(const Key('torch')), findsOneWidget);
    expect(find.text('Enter the address by hand'), findsOneWidget);
    expect(find.byKey(const Key('status-sheet')), findsNothing);

    await tester.tap(find.byKey(const Key('torch')));
    await tester.pump();
    expect(h.scanner.toggles, 1);
  });

  testWidgets('the torch is disabled when the phone has none', (tester) async {
    final h = Harness();
    h.scanner.available = false;
    await tester.pumpWidget(h.app);
    await tester.tap(find.byKey(const Key('torch')));
    expect(h.scanner.toggles, 0);
  });

  testWidgets(
    'a QR code that is not an e-drive code only shows a hint and keeps scanning',
    (tester) async {
      final h = Harness();
      await tester.pumpWidget(h.app);

      h.scanner.emit('https://example.org/');
      await tester.pump();
      expect(find.text('This is not an e-drive pairing code.'), findsOneWidget);
      expect(find.byKey(const Key('status-sheet')), findsNothing);
      expect(h.backend.calls, isEmpty);

      await tester.pump(const Duration(seconds: 4));
      expect(find.byKey(const Key('invalid-scan')), findsNothing);
    },
  );

  testWidgets(
    'a scanned code shows the recognition sheet, then waits for the owner',
    (tester) async {
      final h = Harness();
      final gate = Completer<PollResult>();
      h.backend.pollScript.add(gate.future);
      h.backend.infoGate = Completer<void>();
      await tester.pumpWidget(h.app);

      h.scanner.emit(validQr);
      await tester.pump(); // connecting
      expect(find.text('Contacting nas.local:8080…'), findsOneWidget);
      h.backend.infoGate!.complete();

      await tester.pump(const Duration(milliseconds: 300));
      await tester.pump(const Duration(milliseconds: 300));
      expect(
        find.text('Code recognised · nas.local:8080 · e-drive 0.3.0'),
        findsOneWidget,
      );
      expect(
        find.text('Waiting for confirmation on your computer…'),
        findsOneWidget,
      );
      expect(find.byKey(const Key('torch')), findsNothing);
      expect(h.backend.claimedName, 'Pixel 8');

      // More frames with the same code do not start a second pairing.
      h.scanner.emit(validQr);
      await tester.pump();
      expect(h.backend.calls.where((c) => c == 'claim'), hasLength(1));

      gate.complete(
        const PollResult(
          PollState.approved,
          token: 'edv_secret',
          deviceId: 'dev-1',
        ),
      );
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pump(const Duration(milliseconds: 300));
      expect(h.approved.single.token, 'edv_secret');
    },
  );

  testWidgets('cancel goes back to the scanner', (tester) async {
    final h = Harness();
    h.backend.pollScript.add(Completer<PollResult>().future);
    await tester.pumpWidget(h.app);
    h.scanner.emit(validQr);
    await tester.pump(const Duration(milliseconds: 600));

    await tester.tap(find.byKey(const Key('cancel')));
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.byKey(const Key('scan-actions')), findsOneWidget);
    expect(find.byKey(const Key('status-sheet')), findsNothing);
  });

  for (final c in <(String, PollResult?, ApiFailure?, String)>[
    (
      'denied',
      const PollResult(PollState.denied),
      null,
      'The request was refused on your computer.',
    ),
    (
      'expired',
      const PollResult(PollState.expired),
      null,
      'This code has expired. Show a new one on your computer.',
    ),
  ]) {
    testWidgets('${c.$1}: a clear message and "Scan again"', (tester) async {
      final h = Harness();
      h.backend.pollScript.add(c.$2!);
      await tester.pumpWidget(h.app);
      h.scanner.emit(validQr);
      await tester.pump(const Duration(milliseconds: 600));
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text(c.$4), findsOneWidget);
      await tester.tap(find.byKey(const Key('scan-again')));
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pump(const Duration(milliseconds: 300));
      expect(find.byKey(const Key('scan-actions')), findsOneWidget);
      expect(find.text(c.$4), findsNothing);
    });
  }

  testWidgets(
    'an invalid code and an unreachable instance have their own messages',
    (tester) async {
      final h = Harness();
      h.backend.claimError = const ApiFailure(
        ApiFailureKind.notFound,
        statusCode: 404,
      );
      await tester.pumpWidget(h.app);
      h.scanner.emit(validQr);
      await tester.pump(const Duration(milliseconds: 600));
      expect(
        find.text(
          'This code is not valid any more. Show a new one on your computer.',
        ),
        findsOneWidget,
      );

      await tester.tap(find.byKey(const Key('scan-again')));
      await tester.pump(const Duration(milliseconds: 600));
      h.backend.infoError = const ApiFailure(ApiFailureKind.network);
      h.scanner.emit(validQr);
      await tester.pump(const Duration(milliseconds: 600));
      expect(
        find.textContaining('Could not reach the instance'),
        findsOneWidget,
      );
    },
  );

  testWidgets('a revoked phone is told why it is back here', (tester) async {
    final h = Harness(reason: UnpairedReason.revoked);
    await tester.pumpWidget(h.app);
    expect(
      find.text(
        'This phone is no longer paired with the instance. Pair it again to continue.',
      ),
      findsOneWidget,
    );
  });

  testWidgets('manual entry: address and code start the same pairing', (
    tester,
  ) async {
    final h = Harness();
    h.backend.pollScript.add(Completer<PollResult>().future);
    await tester.pumpWidget(h.app);

    await tester.tap(find.byKey(const Key('enter-by-hand')));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const Key('manual-address')),
      'nas.local:8080',
    );
    await tester.enterText(
      find.byKey(const Key('manual-code')),
      validCode.toLowerCase(),
    );
    await tester.tap(find.byKey(const Key('manual-submit')));
    await tester.pump(); // pop starts
    await tester.pump(const Duration(milliseconds: 400));
    await tester.pump(const Duration(milliseconds: 400));

    expect(h.backend.claimedCode, validCode);
    expect(
      find.text('Waiting for confirmation on your computer…'),
      findsOneWidget,
    );
  });

  testWidgets('manual entry: a bad code is refused on the form', (
    tester,
  ) async {
    final h = Harness();
    await tester.pumpWidget(h.app);
    await tester.tap(find.byKey(const Key('enter-by-hand')));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const Key('manual-address')),
      'nas.local',
    );
    await tester.enterText(find.byKey(const Key('manual-code')), 'nope');
    await tester.tap(find.byKey(const Key('manual-submit')));
    await tester.pump();
    expect(find.text('Check the address and the code.'), findsOneWidget);
    expect(h.backend.calls, isEmpty);
  });

  testWidgets('French strings', (tester) async {
    final h = Harness(locale: const Locale('fr'));
    await tester.pumpWidget(h.app);
    expect(find.text('Associer ce téléphone'), findsOneWidget);
    expect(find.text("Saisir l'adresse à la main"), findsOneWidget);
  });
}
