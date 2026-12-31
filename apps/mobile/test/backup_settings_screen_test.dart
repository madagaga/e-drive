import 'package:edrive/core/backup/backup_models.dart';
import 'package:edrive/core/backup/backup_remote.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/backup/file_folders.dart';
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

  testWidgets('"To sort" as the default destination, and back to a space', (
    tester,
  ) async {
    final rig = rigWithFolders();
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('default-space')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('default-to-sort')));
    await tester.pumpAndSettle();
    expect((await rig.services.settings.load()).defaultToSort, isTrue);
    expect(find.textContaining('to To sort'), findsNWidgets(2));
    expect(find.textContaining('Phone/Pixel 8'), findsNothing);

    await tester.tap(find.byKey(const Key('default-space')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Photos').last);
    await tester.pumpAndSettle();
    expect((await rig.services.settings.load()).defaultToSort, isFalse);
    expect(find.textContaining('Photos/Phone/Pixel 8'), findsNWidgets(2));
  });

  testWidgets('"To sort" for one folder only', (tester) async {
    final rig = rigWithFolders();
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('bucket-dest-shots')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('destination-space')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('To sort').last);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('destination-path')), findsNothing);
    await tester.tap(find.byKey(const Key('destination-save')));
    await tester.pumpAndSettle();
    final s = await rig.services.settings.load();
    expect(s.buckets['shots']!.toSort, isTrue);
    expect(find.textContaining('to To sort'), findsOneWidget);
    expect(find.textContaining('Phone/Pixel 8/Camera'), findsOneWidget);

    // It is remembered in the dialog, and can be undone.
    await tester.tap(find.byKey(const Key('bucket-dest-shots')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('destination-path')), findsNothing);
    await tester.tap(find.byKey(const Key('destination-default')));
    await tester.pumpAndSettle();
    expect(find.textContaining('to To sort'), findsNothing);
  });

  testWidgets('"To sort" turned off on the instance', (tester) async {
    final rig = rigWithFolders();
    rig.remote.toSort = false;
    await rig.saveSettings(
      const BackupSettings(
        enabled: true,
        defaultToSort: true,
        buckets: {'cam': BucketSetting(name: 'Camera', enabled: true)},
      ),
    );
    tall(tester);
    await tester.pumpWidget(host(rig));
    await tester.pumpAndSettle();
    expect(find.textContaining('The files wait'), findsOneWidget);

    await tester.tap(find.byKey(const Key('default-space')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Turn it on first'), findsOneWidget);
    expect(
      tester.widget<ListTile>(find.byKey(const Key('default-to-sort'))).enabled,
      isFalse,
    );
  });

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

  group('other folders', () {
    late BackupRig rig;
    late String root;

    Future<void> open(WidgetTester tester) async {
      tall(tester);
      await tester.pumpWidget(host(rig));
      await tester.pumpAndSettle();
    }

    Future<void> tap(WidgetTester tester, Finder f) async {
      await tester.tap(f);
      await tester.pumpAndSettle();
    }

    Finder key(String k) => find.byKey(Key(k));

    setUp(() async {
      rig = rigWithFolders();
      root = rig.media.storageRoot;
      rig.media.tree = {
        root: ['$root/Documents', '$root/Download'],
        '$root/Download': ['$root/Download/Bills'],
      };
      await rig.saveSettings(
        const BackupSettings(enabled: true, defaultSpaceId: 'sp1'),
      );
    });

    testWidgets('one is added after the access is explained and given', (
      tester,
    ) async {
      await open(tester);
      expect(rig.media.filesAllowed, isFalse);
      await tap(tester, key('add-file-folder'));
      expect(find.text('Access to your files'), findsOneWidget);
      await tap(tester, key('files-access-continue'));
      expect(rig.media.filesAllowed, isTrue);

      // The storage as a whole cannot be chosen.
      expect(
        tester.widget<FilledButton>(key('choose-folder')).onPressed,
        isNull,
      );
      await tap(tester, key('folder-Download'));
      expect(find.text('Bills'), findsOneWidget);
      await tap(tester, key('choose-folder'));

      final s = await rig.services.settings.load();
      final added = s.fileFolders.single;
      expect(added.key, fileFolderId('$root/Download'));
      expect(added.value.enabled, isTrue);
      expect(find.textContaining('/Phone/Pixel 8/Download'), findsOneWidget);
      expect(rig.scheduler.runNowCalls, 1);
    });

    testWidgets('a refused access adds nothing', (tester) async {
      rig.media.filesAllowedAfterAsk = false;
      await open(tester);
      await tap(tester, key('add-file-folder'));
      await tap(tester, key('files-access-continue'));
      expect(key('choose-folder'), findsNothing);
      expect((await rig.services.settings.load()).fileFolders, isEmpty);
    });

    testWidgets('one inside another is refused, and one can be removed', (
      tester,
    ) async {
      rig.media.filesAllowed = true;
      final id = fileFolderId('$root/Download');
      await rig.saveSettings(
        BackupSettings(
          enabled: true,
          defaultSpaceId: 'sp1',
          buckets: {id: const BucketSetting(name: 'Download', enabled: true)},
        ),
      );
      BackupEntry entry(String name, FileStatus status) => BackupEntry(
        assetId: 'file:$root/Download/$name',
        bucketId: id,
        bucketName: 'Download',
        title: name,
        isVideo: false,
        mtime: 1,
        status: status,
      );
      await rig.store.put(entry('sent.pdf', FileStatus.done));
      await rig.store.put(entry('waiting.pdf', FileStatus.queued));
      await open(tester);

      await tap(tester, key('add-file-folder'));
      await tap(tester, key('folder-Download'));
      await tap(tester, key('folder-Bills'));
      await tap(tester, key('choose-folder'));
      expect(find.textContaining('Bills was not added'), findsOneWidget);
      expect((await rig.services.settings.load()).fileFolders, hasLength(1));

      await tap(tester, key('folder-menu-$id'));
      await tap(tester, find.text('Remove from the list'));
      expect((await rig.services.settings.load()).fileFolders, isEmpty);
      expect(rig.store.files.values.map((e) => e.title), ['sent.pdf']);
    });

    testWidgets('a lost access is said', (tester) async {
      await rig.saveSettings(
        BackupSettings(
          enabled: true,
          defaultSpaceId: 'sp1',
          buckets: {
            fileFolderId('$root/Download'): const BucketSetting(
              name: 'Download',
              enabled: true,
            ),
          },
        ),
      );
      await open(tester);
      expect(find.textContaining('may not read your other'), findsOneWidget);
      await tap(tester, key('files-access'));
      expect(find.textContaining('may not read your other'), findsNothing);
    });
  });
}
