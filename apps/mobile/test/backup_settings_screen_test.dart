import 'package:edrive/core/backup/backup_remote.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/backup/media_source.dart';
import 'package:edrive/features/backup/backup_settings_screen.dart';
import 'package:edrive/l10n/gen/app_localizations.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/backup_fakes.dart';

Widget host(BackupRig rig) => MaterialApp(
  localizationsDelegates: const [
    AppLocalizations.delegate,
    GlobalMaterialLocalizations.delegate,
    GlobalWidgetsLocalizations.delegate,
    GlobalCupertinoLocalizations.delegate,
  ],
  supportedLocales: AppLocalizations.supportedLocales,
  home: BackupSettingsScreen(
    services: rig.services,
    deviceName: () async => 'Pixel 8',
  ),
);

BackupRig rigWithFolders() {
  final rig = BackupRig();
  rig.media.add('cam', 'a.jpg', [1], bucketName: 'Camera');
  rig.media.add('cam', 'b.jpg', [2], bucketName: 'Camera');
  rig.media.add('shots', 's.png', [3], bucketName: 'Screenshots');
  return rig;
}

void main() {
  // A tall screen: ListView builds lazily, and the page is longer than the default test surface.
  void tall(WidgetTester tester) {
    tester.view.physicalSize = const Size(800, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
  }

  testWidgets(
    'lists the phone folders, off by default, with the default destination',
    (tester) async {
      final rig = rigWithFolders();
      tall(tester);
      await tester.pumpWidget(host(rig));
      await tester.pumpAndSettle();

      expect(find.text('Camera'), findsOneWidget);
      expect(find.text('Screenshots'), findsOneWidget);
      expect(
        tester
            .widget<SwitchListTile>(find.byKey(const Key('backup-enabled')))
            .value,
        isFalse,
      );
      // The only writable space is chosen for the user.
      expect(find.text('Photos'), findsWidgets);
      expect(
        find.textContaining('Photos/Phone/Pixel 8/Camera'),
        findsOneWidget,
      );
    },
  );

  testWidgets(
    'the master switch asks for the permission, saves, schedules and starts Camera',
    (tester) async {
      final rig = rigWithFolders();
      rig.media.accessState = MediaAccess.none;
      tall(tester);
      await tester.pumpWidget(host(rig));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('backup-enabled')));
      await tester.pumpAndSettle();

      expect(rig.media.askCalled, isTrue);
      final saved = await rig.services.settings.load();
      expect(saved.enabled, isTrue);
      expect(saved.buckets.values.where((b) => b.enabled).map((b) => b.name), [
        'Camera',
      ]);
      expect(rig.scheduler.lastApplied?.enabled, isTrue);
      expect(rig.scheduler.runNowCalls, 1);
    },
  );

  testWidgets('a refused permission keeps the backup off and explains', (
    tester,
  ) async {
    final rig = rigWithFolders();
    rig.media.accessState = MediaAccess.none;
    rig.media.accessAfterAsk = MediaAccess.none;
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();
    // Not that the phone has no pictures: that is unknown without the access.
    expect(find.textContaining('once the backup is on'), findsOneWidget);
    expect(find.text('No pictures or videos found.'), findsNothing);

    await tester.tap(find.byKey(const Key('backup-enabled')));
    await tester.pumpAndSettle();

    expect((await rig.services.settings.load()).enabled, isFalse);
    expect(find.textContaining('needs access to your photos'), findsOneWidget);
    expect(rig.scheduler.runNowCalls, 0);
  });

  testWidgets('folder, Wi-Fi, charging and video switches are saved', (
    tester,
  ) async {
    final rig = rigWithFolders();
    await rig.saveSettings(
      const BackupSettings(enabled: true, defaultSpaceId: 'sp1'),
    );
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();

    final folder = find.byWidgetPredicate(
      (w) =>
          w is SwitchListTile &&
          w.title is Text &&
          (w.title! as Text).data == 'Screenshots',
    );
    await tester.tap(folder);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('wifi-only')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('charging-only')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('include-videos')));
    await tester.pumpAndSettle();

    final s = await rig.services.settings.load();
    expect(s.buckets.values.where((b) => b.enabled).map((b) => b.name), [
      'Screenshots',
    ]);
    expect(s.wifiOnly, isFalse);
    expect(s.chargingOnly, isTrue);
    expect(s.includeVideos, isFalse);
    expect(rig.scheduler.lastApplied?.chargingOnly, isTrue);
  });

  testWidgets(
    'a folder can get a destination of its own, and go back to the default',
    (tester) async {
      final rig = rigWithFolders();
      rig.remote.spaceList.add(
        const RemoteSpace(id: 'sp2', name: 'Archive', writable: true),
      );
      await rig.saveSettings(
        const BackupSettings(enabled: true, defaultSpaceId: 'sp1'),
      );
      tall(tester);
      await tester.pumpWidget(host(rig));
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const Key('bucket-dest-shots')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('destination-space')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Archive').last);
      await tester.pumpAndSettle();
      await tester.enterText(
        find.byKey(const Key('destination-path')),
        '/Screens/2026',
      );
      await tester.tap(find.byKey(const Key('destination-save')));
      await tester.pumpAndSettle();

      var s = await rig.services.settings.load();
      expect(s.buckets['shots']!.spaceId, 'sp2');
      expect(s.buckets['shots']!.path, '/Screens/2026');
      expect(find.textContaining('Archive/Screens/2026'), findsOneWidget);

      await tester.tap(find.byKey(const Key('bucket-dest-shots')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('destination-default')));
      await tester.pumpAndSettle();
      s = await rig.services.settings.load();
      expect(s.buckets['shots']!.hasCustomDestination, isFalse);
    },
  );

  testWidgets('warns about battery optimisation and opens the system dialog', (
    tester,
  ) async {
    final rig = rigWithFolders();
    rig.platform.battery = false;
    await rig.saveSettings(
      const BackupSettings(enabled: true, defaultSpaceId: 'sp1'),
    );
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();

    expect(find.textContaining('Battery optimisation'), findsOneWidget);
    await tester.tap(find.byKey(const Key('battery-allow')));
    await tester.pumpAndSettle();
    expect(rig.platform.batteryRequests, 1);
    expect(find.textContaining('Battery optimisation'), findsNothing);
  });

  testWidgets('partial photo access is explained', (tester) async {
    final rig = rigWithFolders();
    rig.media.accessState = MediaAccess.limited;
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('only sees the photos you selected'),
      findsOneWidget,
    );
  });
}
