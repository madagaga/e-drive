import 'package:edrive/core/backup/backup_models.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/features/backup/uploads_controller.dart';
import 'package:edrive/features/backup/uploads_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/backup_fakes.dart';
import 'support/library_fakes.dart';

void main() {
  late BackupRig rig;

  setUp(() {
    rig = BackupRig();
    rig.media.add('cam', 'a.jpg', [1]);
    rig.media.add('cam', 'b.jpg', [2]);
    rig.media.add('other', 'c.jpg', [3]);
  });

  tearDown(() => rig.media.dir.deleteSync(recursive: true));

  const on = BackupSettings(
    enabled: true,
    defaultSpaceId: 'sp1',
    buckets: {'cam': BucketSetting(name: 'cam', enabled: true)},
  );

  test('off: nothing is scanned and the state says so', () async {
    final c = UploadsController(rig.services);
    await c.refresh();
    expect(c.state, UploadsState.off);
    expect(rig.store.files, isEmpty);
  });

  test(
    'enabled: the queue shows the files before any run, state is ready',
    () async {
      await rig.saveSettings(on);
      final c = UploadsController(rig.services);
      await c.refresh();
      expect(c.pending, 2);
      expect(c.state, UploadsState.ready);
      expect(c.queue.map((e) => e.title), unorderedEquals(['a.jpg', 'b.jpg']));
      expect(c.queue.every((e) => e.status == FileStatus.discovered), isTrue);
    },
  );

  test('a run in progress shows as running', () async {
    await rig.saveSettings(on);
    await rig.store.setKv('lease', '${DateTime.now().millisecondsSinceEpoch}');
    final c = UploadsController(rig.services);
    await c.refresh();
    expect(c.state, UploadsState.running);
  });

  test('nothing left and a finished run: everything is backed up', () async {
    await rig.saveSettings(on);
    final c = UploadsController(rig.services);
    await c.refresh();
    for (final e in [...rig.store.files.values]) {
      await rig.store.put(e.copyWith(status: FileStatus.done));
    }
    await rig.store.setKv(
      'last_run',
      '{"at":${DateTime.now().millisecondsSinceEpoch},"uploaded":2,"duplicates":0,"failed":0,"problem":null}',
    );
    await c.refresh();
    expect(c.state, UploadsState.idle);
    expect(c.backedUp, 2);
  });

  test(
    'files found already on the instance are counted and listed apart',
    () async {
      await rig.saveSettings(on);
      final c = UploadsController(rig.services);
      await c.refresh();
      final a = rig.store.files['cam/a.jpg']!;
      await rig.store.put(a.copyWith(status: FileStatus.duplicate, hash: 'h'));
      await c.refresh();
      expect(c.alreadyPresent, 1);
      expect(c.recentDuplicates.map((e) => e.title), ['a.jpg']);
      expect(c.queue.map((e) => e.title), ['b.jpg']);
    },
  );

  test('files deleted on the instance are counted nowhere else', () async {
    await rig.saveSettings(on);
    final c = UploadsController(rig.services);
    await c.refresh();
    final a = rig.store.files['cam/a.jpg']!;
    await rig.store.put(a.copyWith(status: FileStatus.deleted, hash: 'h'));
    await c.refresh();
    expect(c.deletedOnInstance, 1);
    expect(c.recentDeleted.map((e) => e.title), ['a.jpg']);
    expect((c.backedUp, c.alreadyPresent, c.pending), (0, 0, 1));
  });

  testWidgets('the headline does not claim that deleted files are backed up', (
    tester,
  ) async {
    await rig.saveSettings(on);
    for (final (id, status) in [
      ('cam/a.jpg', FileStatus.done),
      ('cam/b.jpg', FileStatus.deleted),
    ]) {
      await rig.store.put(
        BackupEntry(
          assetId: id,
          bucketId: 'cam',
          bucketName: 'cam',
          title: id.substring(4),
          isVideo: false,
          mtime: 1000,
          size: 1,
          hash: id,
          status: status,
        ),
      );
    }
    await rig.store.setKv(
      'last_run',
      '{"at":0,"uploaded":1,"duplicates":0,"failed":0,"problem":null}',
    );
    await tester.pumpWidget(
      localised(
        Scaffold(
          body: UploadsPage(
            services: rig.services,
            deviceName: () async => 'Pixel 8',
            active: true,
          ),
        ),
      ),
    );
    await tester.runAsync(() => Future<void>.delayed(Duration.zero));
    await tester.pumpAndSettle();

    expect(
      find.text('Backed up, except what you deleted on the instance'),
      findsOneWidget,
    );
    await tester.pumpWidget(const SizedBox());
  });
}
