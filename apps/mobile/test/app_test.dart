import 'dart:async';

import 'package:dio/dio.dart';
import 'package:edrive/app.dart';
import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/credentials.dart';
import 'package:edrive/core/platform.dart';
import 'package:edrive/core/session.dart';
import 'package:edrive/core/share/share_services.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:edrive/features/pairing/pairing_flow.dart';
import 'support/backup_fakes.dart';
import 'support/fakes.dart';
import 'support/library_fakes.dart';

class FakeDeepLinks implements DeepLinks {
  FakeDeepLinks([this.first]);

  final Uri? first;
  final controller = StreamController<Uri>.broadcast();

  @override
  Future<Uri?> initial() async => first;

  @override
  Stream<Uri> get stream => controller.stream;
}

const _me = (200, {'authenticated': true, 'setup_required': false});

EDriveApp appWith({
  required MemoryCredentialsStore store,
  required FakeAdapter adapter,
  FakeBackend? backend,
  FakeDeepLinks? links,
  ShareServices? shares,
}) => EDriveApp(
  shares: shares,
  session: Session(
    store: store,
    clientFactory: (c, onUnauthorized) => ApiClient(
      baseUrl: c.baseUrl,
      token: c.token,
      onUnauthorized: onUnauthorized,
      adapter: adapter,
    ),
  ),
  scanner: FakeScanner(),
  pairingBackend: backend ?? FakeBackend(),
  deviceName: () async => 'Pixel 8',
  deepLinks: links ?? FakeDeepLinks(),
  backup: BackupRig().services,
  browse: () => fakeServices(FakeLibrary()),
);

final creds = Credentials(
  baseUrl: Uri.parse('http://nas.local:8080'),
  token: 'edv_secret',
  deviceId: 'dev-1',
);

void main() {
  testWidgets('paired: Home, and the bottom bar has four tabs', (tester) async {
    await tester.pumpWidget(
      appWith(
        store: MemoryCredentialsStore(creds),
        adapter: FakeAdapter({'GET /api/auth/me': _me}),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('home')), findsOneWidget);
    for (final label in ['Home', 'Photos', 'Uploads', 'Account']) {
      expect(
        find.descendant(
          of: find.byType(NavigationBar),
          matching: find.text(label),
        ),
        findsOneWidget,
      );
    }
  });

  testWidgets('unpaired start shows the pair screen', (tester) async {
    await tester.pumpWidget(
      appWith(store: MemoryCredentialsStore(), adapter: FakeAdapter({})),
    );
    await tester.pumpAndSettle();
    expect(find.text('Pair this phone'), findsOneWidget);
  });

  testWidgets(
    'a revoked token on start goes back to pairing with an explanation',
    (tester) async {
      final store = MemoryCredentialsStore(creds);
      await tester.pumpWidget(
        appWith(
          store: store,
          adapter: FakeAdapter({'GET /api/auth/me': (401, null)}),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Pair this phone'), findsOneWidget);
      expect(find.textContaining('no longer paired'), findsOneWidget);
      expect(store.value, isNull);
    },
  );

  testWidgets(
    'Account: unpair calls DELETE, clears the storage and returns to the pair screen',
    (tester) async {
      final store = MemoryCredentialsStore(creds);
      final adapter = FakeAdapter({
        'GET /api/auth/me': _me,
        'DELETE /api/devices/dev-1': (204, null),
      });
      await tester.pumpWidget(appWith(store: store, adapter: adapter));
      await tester.pumpAndSettle();

      await tester.tap(
        find.descendant(
          of: find.byType(NavigationBar),
          matching: find.text('Account'),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('http://nas.local:8080'), findsOneWidget);

      await tester.tap(find.byKey(const Key('unpair')));
      await tester.pumpAndSettle();
      expect(find.text('Unpair this phone?'), findsOneWidget);
      await tester.tap(find.byKey(const Key('unpair-confirm')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));

      expect(adapter.requests.last.method, 'DELETE');
      expect(store.value, isNull);
      expect(find.text('Pair this phone'), findsOneWidget);
      expect(find.textContaining('no longer paired'), findsNothing);
    },
  );

  testWidgets('Account: offline unpair offers to unpair anyway', (
    tester,
  ) async {
    final store = MemoryCredentialsStore(creds);
    final adapter = FakeAdapter({
      'GET /api/auth/me': _me,
      'DELETE /api/devices/dev-1': DioException.connectionError(
        requestOptions: RequestOptions(),
        reason: 'down',
      ),
    });
    await tester.pumpWidget(appWith(store: store, adapter: adapter));
    await tester.pumpAndSettle();
    await tester.tap(
      find.descendant(
        of: find.byType(NavigationBar),
        matching: find.text('Account'),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('unpair')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('unpair-confirm')));
    await tester.pumpAndSettle();

    expect(find.text('Instance unreachable'), findsOneWidget);
    expect(store.value, creds);
    await tester.tap(find.byKey(const Key('unpair-anyway')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));
    expect(store.value, isNull);
    expect(find.text('Pair this phone'), findsOneWidget);
  });

  testWidgets(
    'a deep link while unpaired goes straight to the claim step and ends on Home once approved',
    (tester) async {
      final store = MemoryCredentialsStore();
      final backend = FakeBackend()
        ..pollScript.add(
          const PollResult(
            PollState.approved,
            token: 'edv_new',
            deviceId: 'dev-9',
          ),
        );
      final links = FakeDeepLinks(Uri.parse(validQr));
      await tester.pumpWidget(
        appWith(
          store: store,
          adapter: FakeAdapter({'GET /api/auth/me': _me}),
          backend: backend,
          links: links,
        ),
      );
      await tester.pump(const Duration(seconds: 3));
      await tester.pump(const Duration(seconds: 3));

      expect(backend.claimedCode, validCode);
      expect(store.value?.token, 'edv_new');
      expect(find.byKey(const Key('home')), findsOneWidget);
    },
  );

  testWidgets('the same link delivered twice is claimed once', (tester) async {
    final store = MemoryCredentialsStore();
    final backend = FakeBackend()
      ..pollScript.add(
        const PollResult(
          PollState.approved,
          token: 'edv_new',
          deviceId: 'dev-9',
        ),
      );
    final uri = Uri.parse(validQr);
    final links = FakeDeepLinks(uri);
    await tester.pumpWidget(
      appWith(
        store: store,
        adapter: FakeAdapter({'GET /api/auth/me': _me}),
        backend: backend,
        links: links,
      ),
    );
    // The stream repeats what the initial link already said.
    await tester.pump();
    links.controller.add(uri);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump(const Duration(seconds: 3));

    expect(backend.calls.where((c) => c == 'claim'), hasLength(1));
    expect(store.value?.token, 'edv_new');
  });

  testWidgets('a revocation closes the screens opened on top', (tester) async {
    final store = MemoryCredentialsStore(creds);
    final adapter = FakeAdapter({'GET /api/auth/me': _me});
    await tester.pumpWidget(appWith(store: store, adapter: adapter));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('search-button')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('search-field')), findsOneWidget);

    adapter.routes['GET /api/auth/me'] = (401, null);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(find.text('Pair this phone'), findsOneWidget);
    expect(find.byKey(const Key('search-field')), findsNothing);
  });
}
