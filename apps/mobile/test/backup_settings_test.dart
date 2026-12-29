import 'dart:convert';

import 'package:edrive/core/backup/backup_models.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/backup/backup_store.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('defaults: off, Wi-Fi only, videos included', () {
    const s = BackupSettings();
    expect(s.enabled, isFalse);
    expect(s.wifiOnly, isTrue);
    expect(s.chargingOnly, isFalse);
    expect(s.includeVideos, isTrue);
  });

  test('settings survive a save and a load', () async {
    final store = MemoryBackupStore();
    final settings = BackupSettingsStore(store);
    expect((await settings.load()).enabled, isFalse);

    await settings.save(
      const BackupSettings(
        enabled: true,
        wifiOnly: false,
        chargingOnly: true,
        includeVideos: false,
        defaultSpaceId: 'sp1',
        defaultSpaceName: 'Photos',
        deviceName: 'Pixel 8',
        buckets: {
          'b1': BucketSetting(name: 'Camera', enabled: true),
          'b2': BucketSetting(
            name: 'WhatsApp Images',
            enabled: true,
            spaceId: 'sp2',
            path: '/Chats',
          ),
        },
      ),
    );
    final back = await settings.load();
    expect(back.enabled, isTrue);
    expect(back.wifiOnly, isFalse);
    expect(back.chargingOnly, isTrue);
    expect(back.includeVideos, isFalse);
    expect(back.defaultSpaceName, 'Photos');
    expect(back.buckets['b1']!.enabled, isTrue);
    expect(back.buckets['b2']!.hasCustomDestination, isTrue);
    expect(back.enabledBuckets.map((e) => e.key), ['b1', 'b2']);
  });

  test('garbage in storage gives the defaults', () async {
    final store = MemoryBackupStore()..kv['settings'] = '{not json';
    expect((await BackupSettingsStore(store).load()).enabled, isFalse);
  });

  group('destination', () {
    const base = BackupSettings(
      defaultSpaceId: 'sp1',
      deviceName: 'Pixel 8',
      buckets: {
        'cam': BucketSetting(name: 'Camera', enabled: true),
        'wa': BucketSetting(
          name: 'WhatsApp Images',
          enabled: true,
          spaceId: 'sp2',
          path: 'Chats//WhatsApp/',
        ),
      },
    );

    test('default: the chosen space, Phone/<device>/<folder>', () {
      expect(
        base.destinationFor('cam'),
        const Destination('sp1', '/Phone/Pixel 8/Camera'),
      );
    });

    test('a folder with its own destination uses it, normalised', () {
      expect(
        base.destinationFor('wa'),
        const Destination('sp2', '/Chats/WhatsApp'),
      );
    });

    test('no default space and no own destination: none', () {
      expect(
        const BackupSettings(
          buckets: {'cam': BucketSetting(name: 'Camera')},
        ).destinationFor('cam'),
        isNull,
      );
      expect(base.destinationFor('unknown'), isNull);
    });
  });

  test('names are made safe as path segments', () {
    expect(sanitizeSegment('a/b\\c'), 'a_b_c');
    expect(sanitizeSegment('  Holidays.. '), 'Holidays');
    expect(sanitizeSegment('..'), '_');
    expect(sanitizeSegment(''), '_');
    expect(sanitizeSegment('Samsung SM-S918B'), 'Samsung SM-S918B');
    expect(normalizeFolderPath('/a//b/../c/'), '/a/b/c');
    expect(normalizeFolderPath(''), '/');
  });

  test('retryFailed puts failed files back with a fresh count', () async {
    final store = MemoryBackupStore();
    BackupEntry e(String id, {String? hash}) => BackupEntry(
      assetId: id,
      bucketId: 'b',
      bucketName: 'b',
      title: id,
      isVideo: false,
      mtime: 1,
      hash: hash,
      status: FileStatus.failed,
      attempts: 5,
      error: 'x',
    );
    await store.put(e('hashed', hash: 'h'));
    await store.put(e('unhashed'));
    await store.retryFailed();
    expect((await store.entry('hashed'))!.status, FileStatus.queued);
    expect((await store.entry('unhashed'))!.status, FileStatus.discovered);
    expect((await store.entry('hashed'))!.attempts, 0);
    expect((await store.entry('hashed'))!.error, isNull);
  });

  test('"To sort" survives a save, and older settings do not have it', () {
    const s = BackupSettings(
      defaultToSort: true,
      buckets: {'cam': BucketSetting(name: 'Camera', toSort: true)},
    );
    final back = BackupSettings.fromJson(
      (jsonDecode(jsonEncode(s.toJson())) as Map).cast<String, dynamic>(),
    );
    expect(back.defaultToSort, isTrue);
    expect(back.destinationFor('cam'), const Destination.toSort());

    final old = BackupSettings.fromJson({
      'default_space_id': 'sp1',
      'buckets': {
        'cam': {'name': 'Camera', 'enabled': true},
      },
    });
    expect(old.defaultToSort, isFalse);
    expect(old.destinationFor('cam')!.spaceId, 'sp1');
  });
}
