import 'dart:convert';
import 'dart:io';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/backup/backup_engine.dart';
import 'package:edrive/core/backup/backup_remote.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/backup/file_hasher.dart';
import 'package:edrive/core/share/share_destination.dart';
import 'package:edrive/core/share/share_engine.dart';
import 'package:edrive/core/share/share_models.dart';
import 'package:edrive/core/share/share_name.dart';
import 'package:edrive/core/share/share_platform.dart';
import 'package:edrive/core/share/share_scheduler.dart';
import 'package:edrive/features/share/share_controller.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:workmanager/workmanager.dart';

import 'support/share_fakes.dart';

void main() {
  group('file names', () {
    test('separators, "..", control and direction characters are removed', () {
      expect(sanitizeFileName('../../etc/passwd'), '_._etc_passwd');
      expect(sanitizeFileName(r'a\b/c.txt'), 'a_b_c.txt');
      expect(sanitizeFileName('a\u0000b\n\u202egnp.exe'), 'abgnp.exe');
      expect(sanitizeFileName('.vault'), 'vault');
      expect(sanitizeFileName('report. '), 'report');
      expect(sanitizeFileName('CON.txt'), '_CON.txt');
      for (final bad in ['../x', r'..\..', 'a/../b', '....']) {
        final name = sanitizeFileName(bad);
        expect(name, isNot(contains('/')));
        expect(name, isNot(contains(r'\')));
        expect(name, isNot(contains('..')));
      }
    });

    test('a missing name gets a fallback with the extension of the type', () {
      expect(sanitizeFileName(null), 'shared');
      expect(
        sanitizeFileName('  ', mime: 'image/jpeg', fallback: 'photo'),
        'photo.jpg',
      );
      expect(sanitizeFileName('///'), 'shared');
    });

    test('long names are cut in bytes, keeping the extension', () {
      final name = sanitizeFileName('${'é' * 400}.pdf');
      expect(utf8.encode(name).length, lessThanOrEqualTo(maxNameBytes));
      expect(name, endsWith('é.pdf'));
      final emoji = sanitizeFileName('\u{1F600}' * 100);
      expect(utf8.encode(emoji).length, lessThanOrEqualTo(maxNameBytes));
      expect(utf8.decode(utf8.encode(emoji)), emoji);
    });

    test('the names of a share are made safe and told apart', () {
      final share = parseShare({
        'files': [
          {'uri': 'content://a/1', 'name': null, 'size': -1, 'mime': null},
          {'uri': 'content://a/2', 'name': null, 'size': 3},
        ],
        'refused': 1,
      }, DateTime(2026, 1, 2, 3, 4, 5));
      expect(share.files[0].name, 'shared-20260102-030405');
      expect(share.files[0].size, isNull);
      expect(share.files[1].name, 'shared-20260102-030405-2');
      expect(share.refused, 1);
    });
  });

  group('destination', () {
    const spaces = [
      RemoteSpace(id: 'sp1', name: 'Photos', writable: true),
      RemoteSpace(id: 'ro', name: 'Archive', writable: false),
    ];
    const remembered = ShareDestination.folder('sp1', 'Photos', '/Docs');

    test('inbox first, then the default space, else ask', () {
      expect(
        chooseDestination(inbox: true, spaces: spaces, defaultSpaceId: 'sp1'),
        const ShareDestination.inbox(),
      );
      expect(
        chooseDestination(inbox: false, spaces: spaces, defaultSpaceId: 'sp1'),
        const ShareDestination.folder('sp1', null),
      );
      expect(chooseDestination(inbox: false, spaces: spaces), isNull);
      expect(
        chooseDestination(inbox: false, spaces: spaces, defaultSpaceId: 'ro'),
        isNull,
      );
    });

    test('the last choice wins while it works', () {
      expect(
        chooseDestination(remembered: remembered, inbox: true, spaces: spaces),
        remembered,
      );
      expect(
        chooseDestination(
          remembered: const ShareDestination.folder('ro', 'Archive'),
          inbox: true,
          spaces: spaces,
        ),
        const ShareDestination.inbox(),
      );
      expect(
        chooseDestination(
          remembered: const ShareDestination.inbox(),
          inbox: false,
          spaces: spaces,
        ),
        isNull,
      );
    });

    test('offline, what was chosen or configured is trusted', () {
      expect(chooseDestination(remembered: remembered), remembered);
      expect(
        chooseDestination(defaultSpaceId: 'sp1'),
        const ShareDestination.folder('sp1', null),
      );
    });

    test('the inbox answer of the instance is kept for offline use', () async {
      final rig = ShareRig();
      expect(await rig.services.inboxAvailable(), isTrue);
      rig.library.failures['receiving'] = const ApiFailure(
        ApiFailureKind.network,
      );
      expect(await rig.services.inboxAvailable(), isTrue);
    });
  });

  group('engine', () {
    late ShareRig rig;
    ShareEngine engine({int chunk = 4}) => ShareEngine(
      store: rig.store,
      remote: rig.remote,
      hasher: blake3OfFileSync,
      chunkSize: chunk,
      clock: () => rig.time,
    );

    setUp(() => rig = ShareRig());

    test(
      'uploads to the inbox without naming a space, then deletes the copy',
      () async {
        await rig.queue('a.bin', List.filled(10, 1));
        final s = await engine().run();
        expect(s.uploaded, 1);
        expect(s.incomplete, isFalse);
        expect(rig.remote.uploadFolders.values.single, 'null:null');
        expect(rig.remote.uploads.values.single.length, 10);
        expect(rig.store.items['a.bin']!.status, ShareStatus.done);
        expect(rig.platform.copies, isEmpty);
        expect(rig.store.kv, isNot(contains(ShareEngine.leaseKey)));
      },
    );

    test('a file the instance holds is not sent', () async {
      final item = await rig.queue('a.bin', [1, 2, 3]);
      rig.remote.presentHashes.add(await blake3OfFileSync(item.path));
      final s = await engine().run();
      expect(s.duplicates, 1);
      expect(rig.remote.creates, isEmpty);
      expect(rig.store.items['a.bin']!.status, ShareStatus.duplicate);
      expect(rig.platform.copies, isEmpty);
    });

    test('resumes after a network loss without a second upload', () async {
      await rig.queue('a.bin', List.filled(10, 1));
      rig.remote.failPatchNumber = 2;
      final first = await engine().run();
      expect(first.problem, RunProblem.offline);
      expect(first.incomplete, isTrue);
      var item = rig.store.items['a.bin']!;
      expect(item.status, ShareStatus.waiting);
      expect(item.offset, 4);
      expect(rig.platform.copies, ['a.bin']);

      await engine().run();
      item = rig.store.items['a.bin']!;
      expect(item.status, ShareStatus.done);
      expect(rig.remote.creates, hasLength(1));
    });

    test(
      'killed after the last chunk: the hash is asked, no second copy',
      () async {
        final item = await rig.queue('a.bin', List.filled(4, 1));
        final hash = await blake3OfFileSync(item.path);
        // The server has the file and forgot the upload.
        rig.remote.presentHashes.add(hash);
        await rig.store.update(
          item.copyWith(
            status: ShareStatus.uploading,
            hash: hash,
            uploadUrl: 'http://fake/api/uploads/9',
            offset: 4,
          ),
        );
        await engine().run();
        expect(rig.remote.creates, isEmpty);
        expect(rig.store.items['a.bin']!.status, ShareStatus.done);
      },
    );

    test(
      'a refused destination fails the file, keeps the copy, and retry works',
      () async {
        await rig.queue('a.bin', [1]);
        rig.remote.createFailure = const ApiFailure(
          ApiFailureKind.server,
          statusCode: 409,
        );
        final s = await engine().run();
        expect(s.failed, 1);
        expect(s.incomplete, isFalse);
        expect(rig.store.items['a.bin']!.failure, ShareFailure.destination);
        expect(rig.platform.copies, ['a.bin']);

        rig.remote.createFailure = null;
        await rig.services.retry('a.bin', texts);
        expect(rig.scheduler.requests, [false]);
        await engine().run();
        expect(rig.store.items['a.bin']!.status, ShareStatus.done);
      },
    );

    test('a server error on one file does not hold the others back', () async {
      await rig.queue('a.bin', [1]);
      await rig.queue('b.bin', [2]);
      rig.remote.failure = const ApiFailure(
        ApiFailureKind.server,
        statusCode: 500,
      );
      rig.remote.failPatchNumber = 1;
      final s = await engine().run();
      expect(s.uploaded, 1);
      expect(s.incomplete, isTrue);
      expect(rig.store.items['a.bin']!.status, ShareStatus.waiting);
    });

    test(
      'a file removed during its upload stops and does not come back',
      () async {
        await rig.queue('a.bin', List.filled(12, 1));
        final remote = _RemoveOnPatch(rig);
        await ShareEngine(
          store: rig.store,
          remote: remote,
          hasher: blake3OfFileSync,
          chunkSize: 4,
        ).run();
        expect(remote.inner.patches, 1);
        expect(rig.store.items, isEmpty);
        expect(rig.platform.copies, isEmpty);
      },
    );

    test('does not start while another run holds the queue', () async {
      await rig.queue('a.bin', [1]);
      rig.store.kv[ShareEngine.leaseKey] = '${rig.time.millisecondsSinceEpoch}';
      final s = await engine().run();
      expect(s.ran, isFalse);
      expect(s.incomplete, isTrue);
      expect(rig.remote.creates, isEmpty);
    });

    test(
      'runs with the backup off, and leaves the backup state alone',
      () async {
        await rig.backup.saveSettings(const BackupSettings());
        await rig.queue('a.bin', [1]);
        await engine().run();
        expect(rig.store.items['a.bin']!.status, ShareStatus.done);
        expect(rig.backup.store.files, isEmpty);
        expect(rig.backup.store.kv.keys, ['settings']);
      },
    );
  });

  group('queue', () {
    test('never replaces a run that may be working', () {
      expect(sharePolicy(running: true), ExistingWorkPolicy.append);
      expect(
        sharePolicy(running: false, current: WorkState.running),
        ExistingWorkPolicy.append,
      );
      expect(
        sharePolicy(running: false, current: WorkState.scheduled),
        ExistingWorkPolicy.replace,
      );
    });

    test('purge keeps only the copies still needed', () async {
      final rig = ShareRig();
      final keep = await rig.queue('keep', [1]);
      final done = await rig.queue('done', [1]);
      await rig.store.update(done.copyWith(status: ShareStatus.done));
      File('${rig.platform.dir.path}/orphan.part').writeAsBytesSync([1]);
      await rig.services.purgeOrphans();
      expect(rig.platform.copies, [keep.name]);
    });

    test('remove and reset delete the copies', () async {
      final rig = ShareRig();
      await rig.queue('a', [1]);
      await rig.queue('b', [1]);
      await rig.services.remove('a');
      expect(rig.platform.copies, ['b']);
      await rig.services.reset();
      expect(rig.platform.copies, isEmpty);
      expect(rig.store.items, isEmpty);
      expect(rig.scheduler.cancels, 1);
    });

    test('resume asks for a run only when files wait', () async {
      final rig = ShareRig();
      await rig.services.resume(texts);
      expect(rig.scheduler.requests, isEmpty);
      await rig.queue('a', [1]);
      await rig.services.resume(texts);
      expect(rig.scheduler.requests, [false]);
    });
  });

  group('sending', () {
    test('copies, queues and asks for a run', () async {
      final rig = ShareRig();
      final c = ShareController(
        rig.services,
        rig.share({
          'a.txt': [1, 2],
          'b.txt': [3],
        }),
      );
      await c.load();
      expect(c.destination, const ShareDestination.inbox());
      expect(await c.send(texts), isTrue);
      final items = await rig.store.all();
      expect([for (final i in items) i.name], ['a.txt', 'b.txt']);
      expect(rig.platform.copies, hasLength(2));
      expect(File(items.first.path).readAsBytesSync(), [1, 2]);
      expect(rig.scheduler.requests, [false]);
    });

    test('refuses when the phone lacks space', () async {
      final rig = ShareRig();
      rig.platform.free = spaceMargin;
      final c = ShareController(
        rig.services,
        rig.share({
          'a': [1],
        }),
      );
      await c.load();
      expect(await c.send(texts), isFalse);
      expect(c.error, ShareError.noSpace);
      expect(rig.platform.copies, isEmpty);
    });

    test('a failed or cancelled copy leaves nothing behind', () async {
      for (final failure in [CopyFailure.unreadable, CopyFailure.cancelled]) {
        final rig = ShareRig();
        final share = rig.share({
          'a': [1],
          'b': [2],
        });
        rig.platform.failures['content://other/b'] = failure;
        final c = ShareController(rig.services, share);
        await c.load();
        expect(await c.send(texts), isFalse);
        expect(rig.platform.copies, isEmpty);
        expect(rig.store.items, isEmpty);
        expect(rig.scheduler.requests, isEmpty);
      }
    });

    test('cancel while copying stops the share', () async {
      final rig = ShareRig();
      final c = ShareController(
        rig.services,
        rig.share({
          'a': [1],
          'b': [2],
        }),
      );
      rig.platform.beforeCopy = (_) => c.cancel();
      await c.load();
      expect(await c.send(texts), isFalse);
      expect(c.error, isNull);
      expect(rig.platform.cancels, greaterThan(0));
      expect(rig.platform.copies, isEmpty);
    });

    test('the picked destination is remembered', () async {
      final rig = ShareRig();
      const picked = ShareDestination.folder('sp1', 'Photos', '/Docs');
      final c = ShareController(
        rig.services,
        rig.share({
          'a': [1],
        }),
      );
      await c.load();
      await c.pick(picked);
      final next = ShareController(
        rig.services,
        rig.share({
          'b': [1],
        }),
      );
      await next.load();
      expect(next.destination, picked);
      expect(next.destination!.path, '/Docs');
    });
  });
}

/// Removes the queued file while its first chunk is on the way.
class _RemoveOnPatch extends _Delegate {
  _RemoveOnPatch(this.rig) : super(rig.remote);

  final ShareRig rig;

  @override
  Future<PatchResult> patch(String uploadUrl, int offset, chunk) async {
    final r = await super.patch(uploadUrl, offset, chunk);
    await rig.services.remove('a.bin');
    return r;
  }
}

class _Delegate implements BackupRemote {
  _Delegate(this.inner);

  final dynamic inner;

  @override
  Future<bool> toSortReady() => inner.toSortReady();

  @override
  Future<List<RemoteSpace>> spaces() => inner.spaces();
  @override
  Future<void> ensureFolder(String spaceId, String path) =>
      inner.ensureFolder(spaceId, path);
  @override
  Future<CheckResult> check(List<String> hashes) => inner.check(hashes);
  @override
  Future<String> createUpload({
    required String? spaceId,
    required String? parentPath,
    required String filename,
    required int size,
  }) => inner.createUpload(
    spaceId: spaceId,
    parentPath: parentPath,
    filename: filename,
    size: size,
  );
  @override
  Future<int?> offset(String uploadUrl) => inner.offset(uploadUrl);
  @override
  Future<PatchResult> patch(String uploadUrl, int offset, chunk) =>
      inner.patch(uploadUrl, offset, chunk);
}
