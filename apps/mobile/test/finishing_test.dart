import 'package:edrive/core/backup/backup_models.dart';
import 'package:edrive/core/backup/backup_scheduler.dart';
import 'package:edrive/core/backup/backup_services.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/library/library_api.dart';
import 'package:edrive/core/library/models.dart';
import 'package:edrive/features/backup/uploads_controller.dart';
import 'package:edrive/features/backup/uploads_page.dart';
import 'package:edrive/features/browse/home_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/backup_fakes.dart';
import 'support/fakes.dart';
import 'support/library_fakes.dart';

DeviceConditions conditions({
  bool connected = true,
  bool unmetered = true,
  bool charging = false,
}) => DeviceConditions(
  connected: connected,
  unmetered: unmetered,
  charging: charging,
);

void main() {
  group('what a waiting backup waits for', () {
    const wifi = BackupSettings(wifiOnly: true);
    const both = BackupSettings(wifiOnly: true, chargingOnly: true);
    const any = BackupSettings(wifiOnly: false);

    WaitReason reason(BackupSettings s, DeviceConditions? now) =>
        waitReason(s, now, firstRun: false);

    test('only what is really unmet', () {
      expect(reason(wifi, conditions(unmetered: false)), WaitReason.wifi);
      expect(reason(wifi, conditions()), WaitReason.retry);
      expect(reason(both, conditions()), WaitReason.charger);
      expect(reason(both, conditions(charging: true)), WaitReason.retry);
      expect(
        reason(both, conditions(unmetered: false)),
        WaitReason.wifiAndCharger,
      );
      expect(reason(any, conditions(connected: false)), WaitReason.network);
      expect(reason(any, conditions(unmetered: false)), WaitReason.retry);
    });

    test('unknown conditions: the settings, as before', () {
      expect(reason(wifi, null), WaitReason.wifi);
      expect(reason(any, null), WaitReason.network);
      expect(waitReason(any, null, firstRun: true), WaitReason.firstRun);
    });

    testWidgets('the Uploads tab on Wi-Fi says it will retry', (tester) async {
      final rig = BackupRig();
      // Scheduled by WorkManager, with something left to send.
      final scheduler = _WaitingScheduler();
      final services = BackupServices(
        store: rig.store,
        media: rig.media,
        scheduler: scheduler,
        platform: rig.platform..now = conditions(),
        remote: () => rig.remote,
      );
      rig.media.add('cam', 'a.jpg', [1]);
      await rig.saveSettings(
        const BackupSettings(
          enabled: true,
          defaultSpaceId: 'sp1',
          buckets: {'cam': BucketSetting(name: 'cam', enabled: true)},
        ),
      );
      await rig.store.setKv(
        'last_run',
        '{"at":0,"uploaded":0,"duplicates":0,"failed":0,"problem":null}',
      );
      await tester.pumpWidget(
        localised(
          Scaffold(
            body: UploadsPage(
              services: services,
              deviceName: () async => 'Pixel',
              active: true,
            ),
          ),
        ),
      );
      // The folder scan reads real files: let it finish outside the fake clock.
      Future<void> settle() async {
        for (var i = 0; i < 20; i++) {
          await tester.runAsync(
            () => Future<void>.delayed(const Duration(milliseconds: 5)),
          );
          await tester.pump();
        }
      }

      await settle();
      expect(find.text('Will try again shortly'), findsOneWidget);
      expect(find.text('Waiting for Wi-Fi'), findsNothing);

      rig.platform.now = conditions(unmetered: false);
      await tester.pump(const Duration(seconds: 4));
      await settle();
      expect(find.text('Waiting for Wi-Fi'), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    });
  });

  testWidgets('the Uploads tab labels what was deleted on the instance', (
    tester,
  ) async {
    final rig = BackupRig();
    await rig.store.put(
      const BackupEntry(
        assetId: 'cam/a.jpg',
        bucketId: 'cam',
        bucketName: 'cam',
        title: 'a.jpg',
        isVideo: false,
        mtime: 1,
        status: FileStatus.deleted,
      ),
    );
    await tester.pumpWidget(
      localised(
        Scaffold(
          body: UploadsPage(
            services: rig.services,
            deviceName: () async => 'Pixel',
            active: true,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('1 deleted on the instance'), findsOneWidget);
    expect(
      find.text('Deleted on your instance, not sent again'),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.delete_outline), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  group('capacity', () {
    Future<List<SpaceInfo>> spaces(Object? capacity) => HttpLibraryApi(
      clientOn(
        FakeAdapter({
          'GET /api/spaces': (
            200,
            {
              'items': [
                {
                  'id': 's1',
                  'name': 'NAS',
                  'status': 'active',
                  if (capacity != 'absent') 'capacity': capacity,
                },
              ],
            },
          ),
        }),
      ),
    ).spaces();

    test('read when there, ignored when not', () async {
      final s = (await spaces({'total_bytes': 1000, 'free_bytes': 250})).single;
      expect(s.capacity!.usedFraction, 0.75);
      for (final none in [
        null,
        'absent',
        {'total_bytes': 0, 'free_bytes': 0},
      ]) {
        expect((await spaces(none)).single.capacity, isNull);
      }
    });

    testWidgets('Home shows a bar only for spaces that give it', (
      tester,
    ) async {
      final library = FakeLibrary()
        ..spaceList = const [
          SpaceInfo(
            id: 's1',
            name: 'With',
            state: SpaceState.active,
            capacity: SpaceCapacity(
              totalBytes: 4 * 1024 * 1024,
              freeBytes: 1024 * 1024,
            ),
          ),
          SpaceInfo(id: 's2', name: 'Without', state: SpaceState.active),
        ];
      await tester.pumpWidget(
        localised(HomePage(services: fakeServices(library))),
      );
      await tester.pumpAndSettle();
      await tester.drag(find.byKey(const Key('home')), const Offset(0, -900));
      await tester.pumpAndSettle();
      expect(find.textContaining('free of'), findsOneWidget);
      expect(
        find.descendant(
          of: find.byKey(const Key('space-s2')),
          matching: find.byType(LinearProgressIndicator),
        ),
        findsNothing,
      );
    });
  });
}

class _WaitingScheduler extends NoopScheduler {
  @override
  Future<bool> isWaiting() async => true;
}
