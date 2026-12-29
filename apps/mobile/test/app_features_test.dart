import 'package:edrive/app.dart';
import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/app_settings.dart';
import 'package:edrive/core/backup/backup_store.dart';
import 'package:edrive/core/credentials.dart';
import 'package:edrive/core/session.dart';
import 'package:edrive/features/lock/lock_controller.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'app_test.dart' show FakeDeepLinks, creds;
import 'support/backup_fakes.dart';
import 'support/device_fakes.dart';
import 'support/fakes.dart';
import 'support/library_fakes.dart';
import 'support/share_fakes.dart';

/// The app with its optional features on fakes.
class Rig {
  Rig({this.paired = true});

  final bool paired;
  final device = FakeDevice();
  final auth = FakeAuthenticator();
  final updates = FakeUpdateSource();
  final share = ShareRig();
  final backup = BackupRig();
  final store = MemoryBackupStore();
  final backend = FakeBackend();
  final links = FakeDeepLinks();
  late final adapter = FakeAdapter({
    'GET /api/auth/me': (200, {'authenticated': true, 'setup_required': false}),
    'DELETE /api/devices/dev-1': (204, null),
  });
  late AppSettings settings;
  DateTime time = DateTime(2026, 6, 15, 12);

  Future<void> load({bool lock = false}) async {
    if (lock) await store.setKv('ui.lock', '1');
    settings = await AppSettings.load(store);
  }

  Widget app() => EDriveApp(
    session: Session(
      store: MemoryCredentialsStore(paired ? creds : null),
      clientFactory: (c, onUnauthorized) => ApiClient(
        baseUrl: c.baseUrl,
        token: c.token,
        onUnauthorized: onUnauthorized,
        adapter: adapter,
      ),
    ),
    scanner: FakeScanner(),
    pairingBackend: backend,
    deviceName: () async => 'Pixel 8',
    deepLinks: links,
    backup: backup.services,
    browse: () => fakeServices(share.library),
    shares: share.services,
    settings: settings,
    device: device,
    authenticator: auth,
    updateSource: () => updates,
    clock: () => time,
  );
}

Future<void> background(WidgetTester tester, Rig rig, Duration away) async {
  for (final s in [
    AppLifecycleState.inactive,
    AppLifecycleState.hidden,
    AppLifecycleState.paused,
  ]) {
    tester.binding.handleAppLifecycleStateChanged(s);
  }
  rig.time = rig.time.add(away);
  for (final s in [
    AppLifecycleState.hidden,
    AppLifecycleState.inactive,
    AppLifecycleState.resumed,
  ]) {
    tester.binding.handleAppLifecycleStateChanged(s);
  }
  await tester.pumpAndSettle();
}

Finder tab(String label) =>
    find.descendant(of: find.byType(NavigationBar), matching: find.text(label));

Future<void> openAccount(WidgetTester tester) async {
  await tester.tap(tab('Account'));
  await tester.pumpAndSettle();
}

Future<void> reveal(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
}

const home = Key('home');
const lockScreen = Key('lock-screen');

void main() {
  late Rig rig;

  setUp(() => rig = Rig());

  group('lock', () {
    testWidgets('asked at a cold start; nothing shows before', (tester) async {
      await rig.load(lock: true);
      rig.auth.succeed = false;
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      expect(find.byKey(lockScreen), findsOneWidget);
      expect(find.byKey(home), findsNothing);
      expect(rig.device.secure, isTrue);
      expect(rig.auth.reasons, ['Unlock e-drive']);

      rig.auth.succeed = true;
      await tester.tap(find.byKey(const Key('unlock')));
      await tester.pumpAndSettle();
      expect(find.byKey(home), findsOneWidget);
      expect(find.byKey(lockScreen), findsNothing);
    });

    testWidgets('again after more than a minute in the background', (
      tester,
    ) async {
      await rig.load(lock: true);
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();

      await background(tester, rig, const Duration(seconds: 50));
      expect(find.byKey(home), findsOneWidget);
      expect(rig.auth.reasons, hasLength(1));
      expect(rig.device.reveals, greaterThan(0));

      rig.auth.succeed = false;
      await background(tester, rig, const Duration(seconds: 61));
      expect(find.byKey(lockScreen), findsOneWidget);
      expect(find.byKey(home), findsNothing);
      expect(rig.auth.reasons, hasLength(2));

      // Back again while still locked: asked once more.
      await background(tester, rig, const Duration(seconds: 5));
      expect(rig.auth.reasons, hasLength(3));
    });

    testWidgets('a share survives the unlock', (tester) async {
      await rig.load(lock: true);
      rig.auth.succeed = false;
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      rig.share.platform.deliver(
        rig.share.share({
          'report.pdf': [1, 2, 3],
        }),
      );
      await tester.pumpAndSettle();
      expect(find.text('report.pdf'), findsNothing);
      // Back does not reach the screens behind the lock.
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();

      rig.auth.succeed = true;
      await tester.tap(find.byKey(const Key('unlock')));
      await tester.pumpAndSettle();
      expect(find.text('report.pdf'), findsOneWidget);
      expect(rig.share.platform.finished, isEmpty);
    });

    testWidgets('a pairing link waits for the unlock', (tester) async {
      rig = Rig(paired: false);
      await rig.load(lock: true);
      rig.auth.succeed = false;
      rig.backend.claimError = const ApiFailure(ApiFailureKind.notFound);
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      rig.links.controller.add(Uri.parse(validQr));
      await tester.pumpAndSettle();
      expect(rig.backend.calls, isEmpty);
      expect(find.text('Pair this phone'), findsNothing);

      rig.auth.succeed = true;
      await tester.tap(find.byKey(const Key('unlock')));
      await tester.pumpAndSettle();
      expect(rig.backend.calls, contains('claim'));
    });

    testWidgets('no screen lock any more: explained, then turned off', (
      tester,
    ) async {
      await rig.load(lock: true);
      rig.device.screenLock = false;
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      expect(find.textContaining('no screen lock'), findsOneWidget);
      expect(rig.auth.reasons, isEmpty);

      await tester.tap(find.byKey(const Key('lock-give-up')));
      await tester.pumpAndSettle();
      expect(find.byKey(home), findsOneWidget);
      expect(rig.settings.lockEnabled, isFalse);
      expect(rig.device.secure, isFalse);
    });

    test('turning it on or off requires authenticating', () async {
      await rig.load();
      final lock = LockController(
        settings: rig.settings,
        device: rig.device,
        authenticator: rig.auth,
      );
      expect(lock.locked, isFalse);
      rig.auth.succeed = false;
      expect(await lock.setEnabled(true, 'on'), LockChange.cancelled);
      expect(lock.enabled, isFalse);
      rig.auth.succeed = true;
      expect(await lock.setEnabled(true, 'on'), LockChange.done);
      expect((await AppSettings.load(rig.store)).lockEnabled, isTrue);
      expect(rig.device.secure, isTrue);

      rig.auth.succeed = false;
      expect(await lock.setEnabled(false, 'off'), LockChange.cancelled);
      expect(lock.enabled, isTrue);

      rig.device.screenLock = false;
      expect(await lock.setEnabled(true, 'on'), LockChange.noScreenLock);
    });
  });

  group('update', () {
    testWidgets('banner on Home, closed for that version; row in Account', (
      tester,
    ) async {
      await rig.load();
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      expect(find.text('Update to 0.4.0'), findsOneWidget);

      await tester.tap(find.byKey(const Key('update-dismiss')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('update-banner')), findsNothing);
      expect((await AppSettings.load(rig.store)).dismissedUpdate, '0.4.0');

      await openAccount(tester);
      expect(find.text('e-drive 0.1.0'), findsOneWidget);
      final row = find.byKey(const Key('account-update'));
      await reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('update-start')), findsOneWidget);
    });

    testWidgets('no update, and an older instance: nothing is shown', (
      tester,
    ) async {
      await rig.load();
      rig.updates.old = true;
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('update-banner')), findsNothing);
      expect(find.byKey(const Key('too-old')), findsNothing);
      await openAccount(tester);
      expect(find.byKey(const Key('account-update')), findsNothing);
      expect(find.text('e-drive 0.1.0'), findsOneWidget);
    });

    testWidgets('below min_app: blocked, update and unpair reachable', (
      tester,
    ) async {
      await rig.load();
      rig.updates.minApp = '0.3.0';
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('too-old')), findsOneWidget);
      expect(find.byKey(home), findsNothing);
      expect(find.byKey(const Key('update-start')), findsOneWidget);

      final unpair = find.byKey(const Key('unpair'));
      await reveal(tester, unpair);
      await tester.tap(unpair);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('unpair-confirm')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));
      expect(find.text('Pair this phone'), findsOneWidget);
      expect(find.byKey(const Key('too-old')), findsNothing);
    });
  });

  group('account', () {
    testWidgets('appearance is applied and remembered', (tester) async {
      await rig.load();
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      await openAccount(tester);
      final row = find.byKey(const Key('account-appearance'));
      await reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('theme-dark')));
      await tester.pumpAndSettle();

      ThemeMode? mode() =>
          tester.widget<MaterialApp>(find.byType(MaterialApp)).themeMode;
      expect(mode(), ThemeMode.dark);
      expect(rig.device.nightModes.last, 'dark');

      final reloaded = await AppSettings.load(rig.store);
      expect(reloaded.themeMode, ThemeMode.dark);
    });

    testWidgets('notifications, licences and the lock switch', (tester) async {
      await rig.load();
      await tester.pumpWidget(rig.app());
      await tester.pumpAndSettle();
      await openAccount(tester);
      expect(find.text('Connected'), findsOneWidget);

      final notifications = find.byKey(const Key('account-notifications'));
      await reveal(tester, notifications);
      await tester.tap(notifications);
      expect(rig.device.notificationSettingsOpened, 1);

      final lock = find.byKey(const Key('app-lock'));
      await reveal(tester, lock);
      await tester.tap(lock);
      await tester.pumpAndSettle();
      expect(rig.settings.lockEnabled, isTrue);
      expect(rig.auth.reasons, ['Turn on the app lock']);

      final licences = find.byKey(const Key('account-licences'));
      await reveal(tester, licences);
      await tester.tap(licences);
      await tester.pumpAndSettle();
      expect(find.byType(LicensePage), findsOneWidget);
    });
  });

  testWidgets('narrow phone, large text, French and dark: nothing overflows', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 1.3;
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearAllTestValues);
    await rig.load();
    await rig.settings.setThemeMode(ThemeMode.dark);
    await tester.pumpWidget(rig.app());
    await tester.pumpAndSettle();
    expect(find.text('Mettre à jour vers 0.4.0'), findsOneWidget);
    await tester.drag(find.byKey(home), const Offset(0, -2000));
    await tester.pumpAndSettle();

    await tester.tap(tab('Envois'));
    await tester.pumpAndSettle();
    await tester.tap(tab('Compte'));
    await tester.pumpAndSettle();
    final row = find.byKey(const Key('account-update'));
    await reveal(tester, row);
    await tester.tap(row);
    await tester.pumpAndSettle();
    await tester.tap(find.byType(BackButton));
    await tester.pumpAndSettle();
    final backup = find.byKey(const Key('account-backup'));
    await reveal(tester, backup);
    await tester.tap(backup);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('large text: the lock and the too old screens', (tester) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 1.3;
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearAllTestValues);
    await rig.load(lock: true);
    rig.auth.succeed = false;
    rig.updates.minApp = '9.0.0';
    await tester.pumpWidget(rig.app());
    await tester.pumpAndSettle();
    expect(find.byKey(lockScreen), findsOneWidget);
    rig.auth.succeed = true;
    await tester.tap(find.byKey(const Key('unlock')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('too-old')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
