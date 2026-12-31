import 'dart:io';

import 'package:edrive/core/backup/backup_engine.dart';
import 'package:edrive/core/backup/backup_models.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/backup/file_folders.dart';
import 'package:edrive/core/backup/media_source.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:path/path.dart' as p;

import 'support/backup_fakes.dart';

void main() {
  late BackupRig rig;

  File write(String path, String text) =>
      File(p.joinAll([rig.media.storage.path, ...path.split('/')]))
        ..createSync(recursive: true)
        ..writeAsStringSync(text);

  String folder(String path) =>
      p.joinAll([rig.media.storage.path, ...path.split('/')]);

  BackupSettings settings(Map<String, BucketSetting> folders) => BackupSettings(
    enabled: true,
    defaultSpaceId: 'sp1',
    deviceName: 'Pixel 8',
    buckets: {
      for (final e in folders.entries) fileFolderId(folder(e.key)): e.value,
    },
  );
  const download = BucketSetting(name: 'Download', enabled: true);

  BackupEngine engine() =>
      BackupEngine(store: rig.store, media: rig.media, remote: rig.remote);

  Future<List<String>> listed(FileFolders f, {bool videos = true}) async => [
    await for (final a in f.files(
      rig.media.storage.path,
      includeVideos: videos,
    ))
      a.title,
  ];

  setUp(() {
    rig = BackupRig();
    rig.media.filesAllowed = true;
  });
  tearDown(() {
    if (rig.media.dir.existsSync()) rig.media.dir.deleteSync(recursive: true);
  });

  test('lists every file but the hidden, temporary and private ones', () async {
    write('Download/a.pdf', '1');
    write('Download/sub/b.zip', '1');
    write('Download/.hidden.pdf', '1');
    write('Download/.cache/c.pdf', '1');
    write('Download/big.iso.crdownload', '1');
    write('Download/film.mp4', '1');
    write('Android/data/app/secret.txt', '1');
    write('Android/media/app/doc.txt', '1');
    final f = rig.media.fileFolders;
    expect(
      await listed(f),
      unorderedEquals(['a.pdf', 'b.zip', 'film.mp4', 'doc.txt']),
    );
    expect(await listed(f, videos: false), isNot(contains('film.mp4')));
    expect((await f.folders(folder('Android'))).map(p.basename), ['media']);
  });

  test('leaves a file that may still be written to a later run', () async {
    final written = write('Download/a.pdf', '1').lastModifiedSync();
    FileFolders at(Duration later) => FileFolders(
      root: rig.media.storage.path,
      clock: () => written.add(later),
    );
    expect(await listed(at(const Duration(seconds: 5))), isEmpty);
    expect(await listed(at(const Duration(minutes: 1))), ['a.pdf']);
  });

  test('finds the folders that overlap', () {
    expect(overlappingFolder('/s/Download', ['/s/Documents']), isNull);
    expect(overlappingFolder('/s/Doc', ['/s/Doc2']), isNull);
    expect(overlappingFolder('/s/Doc', ['/s/Doc']), '/s/Doc');
    expect(overlappingFolder('/s/Doc/Work', ['/s/Doc']), '/s/Doc');
    expect(overlappingFolder('/s/Doc', ['/s/Doc/Work']), '/s/Doc/Work');
  });

  test('sends the files and keeps their subfolders', () async {
    write('Download/a.pdf', 'aa');
    write('Download/2026/Bills/b.pdf', 'bb');
    await rig.saveSettings(settings({'Download': download}));
    final s = await engine().run();
    expect(s.uploaded, 2);
    expect(s.problem, isNull);
    expect(rig.remote.uploadFolders.values, [
      'sp1:/Phone/Pixel 8/Download',
      'sp1:/Phone/Pixel 8/Download/2026/Bills',
    ]);
    // Nothing left the phone, and nothing is sent twice.
    expect(File(folder('Download/a.pdf')).existsSync(), isTrue);
    expect((await engine().run()).uploaded, 0);
  });

  test('the receiving folder takes them without subfolders', () async {
    write('Download/2026/b.pdf', 'bb');
    await rig.saveSettings(
      settings({
        'Download': const BucketSetting(
          name: 'Download',
          enabled: true,
          toSort: true,
        ),
      }),
    );
    expect((await engine().run()).uploaded, 1);
    expect(rig.remote.uploadFolders.values, ['null:null']);
    expect(rig.remote.createdFolders, isEmpty);
  });

  test('works without the access to the pictures', () async {
    write('Download/a.pdf', 'aa');
    rig.media.accessState = MediaAccess.none;
    await rig.saveSettings(settings({'Download': download}));
    final s = await engine().run();
    expect(s.uploaded, 1);
    expect(s.problem, isNull);
  });

  test(
    'without the access to the files, they wait and the pictures go',
    () async {
      write('Download/a.pdf', 'aa');
      rig.media.add('cam', 'p.jpg', [1]);
      final both = settings({'Download': download});
      await rig.saveSettings(
        both.copyWith(
          buckets: {
            ...both.buckets,
            'cam': const BucketSetting(name: 'cam', enabled: true),
          },
        ),
      );
      // Known and waiting when the access is taken away.
      final id = 'file:${folder('Download/a.pdf')}';
      await rig.store.put(
        BackupEntry(
          assetId: id,
          bucketId: fileFolderId(folder('Download')),
          bucketName: 'Download',
          title: 'a.pdf',
          isVideo: false,
          mtime: 1,
          localPath: folder('Download/a.pdf'),
        ),
      );
      rig.media.filesAllowed = false;
      final s = await engine().run();
      expect(s.uploaded, 1);
      expect(s.problem, RunProblem.noFilesAccess);
      expect((await rig.store.entry(id))!.status, FileStatus.discovered);
      rig.media.filesAllowed = true;
      expect((await engine().run()).uploaded, 1);
    },
  );

  test('a file that was gone and comes back is taken again', () async {
    final f = write('Download/a.pdf', 'aa');
    final mtime = f.lastModifiedSync();
    await rig.saveSettings(settings({'Download': download}));
    await rig.store.put(
      BackupEntry(
        assetId: 'file:${f.path}',
        bucketId: fileFolderId(folder('Download')),
        bucketName: 'Download',
        title: 'a.pdf',
        isVideo: false,
        mtime: mtime.millisecondsSinceEpoch ~/ 1000,
        localPath: f.path,
        status: FileStatus.skipped,
        error: 'missing',
      ),
    );
    expect((await engine().run()).uploaded, 1);
  });
}
