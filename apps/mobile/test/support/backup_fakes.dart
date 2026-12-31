import 'dart:io';
import 'dart:typed_data';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/backup/backup_remote.dart';
import 'package:edrive/core/backup/backup_scheduler.dart';
import 'package:edrive/core/backup/backup_services.dart';
import 'package:edrive/core/backup/backup_settings.dart';
import 'package:edrive/core/backup/backup_store.dart';
import 'package:edrive/core/backup/file_folders.dart';
import 'package:edrive/core/backup/file_hasher.dart';
import 'package:edrive/core/backup/media_source.dart';

/// A phone with a few folders of real temporary files.
class FakeMedia implements MediaSource {
  FakeMedia({this.accessState = MediaAccess.full});

  MediaAccess accessState;
  MediaAccess accessAfterAsk = MediaAccess.full;
  final List<MediaBucket> bucketList = [];
  final Map<String, List<MediaAsset>> assetsByBucket = {};
  final Map<String, File> files = {};
  bool askCalled = false;
  bool settingsOpened = false;

  late final Directory dir = Directory.systemTemp.createTempSync(
    'edrive_media',
  );

  /// Adds a file to a folder (created on first use).
  MediaAsset add(
    String bucketId,
    String name,
    List<int> bytes, {
    int mtime = 1000,
    bool video = false,
    String? bucketName,
  }) {
    if (!bucketList.any((b) => b.id == bucketId)) {
      bucketList.add(
        MediaBucket(id: bucketId, name: bucketName ?? bucketId, count: 0),
      );
    }
    final f = File('${dir.path}/$bucketId-$name')..writeAsBytesSync(bytes);
    final a = MediaAsset(
      id: '$bucketId/$name',
      title: name,
      isVideo: video,
      mtime: mtime,
    );
    (assetsByBucket[bucketId] ??= []).insert(0, a);
    files[a.id] = f;
    return a;
  }

  void rewrite(MediaAsset a, List<int> bytes, {required int mtime}) {
    files[a.id]!.writeAsBytesSync(bytes);
    final list = assetsByBucket.values.firstWhere((l) => l.contains(a));
    final i = list.indexOf(a);
    list[i] = MediaAsset(
      id: a.id,
      title: a.title,
      isVideo: a.isVideo,
      mtime: mtime,
    );
  }

  @override
  Future<MediaAccess> access({bool ask = false}) async {
    if (ask) {
      askCalled = true;
      accessState = accessAfterAsk;
    }
    return accessState;
  }

  bool filesAllowed = false;
  bool filesAllowedAfterAsk = true;

  /// Its storage: real files in a temporary folder.
  late final Directory storage = Directory('${dir.path}/storage')..createSync();
  late final FileFolders fileFolders = FileFolders(
    root: storage.path,
    settleTime: Duration.zero,
  );

  @override
  Future<bool> filesAccess({bool ask = false}) async =>
      ask ? filesAllowed = filesAllowedAfterAsk : filesAllowed;

  @override
  String get storageRoot => fileFolders.root;

  /// Folders by parent, instead of the real ones: widget tests cannot wait for the disk.
  Map<String, List<String>>? tree;

  @override
  Future<List<String>> folders(String path) async =>
      tree == null ? await fileFolders.folders(path) : tree![path] ?? const [];

  @override
  Future<List<String>> suggestedFolders() async =>
      tree == null ? await fileFolders.suggestions() : const [];

  @override
  Future<void> openSystemSettings() async => settingsOpened = true;

  @override
  Future<List<MediaBucket>> buckets({required bool includeVideos}) async => [
    for (final b in bucketList)
      MediaBucket(
        id: b.id,
        name: b.name,
        count: (assetsByBucket[b.id] ?? [])
            .where((a) => includeVideos || !a.isVideo)
            .length,
      ),
  ];

  @override
  Stream<MediaAsset> assets(
    String bucketId, {
    required bool includeVideos,
  }) async* {
    if (isFileFolder(bucketId)) {
      yield* fileFolders.files(
        fileFolderPath(bucketId),
        includeVideos: includeVideos,
      );
      return;
    }
    for (final a in [...?assetsByBucket[bucketId]]) {
      if (includeVideos || !a.isVideo) yield a;
    }
  }

  @override
  Future<File?> file(String assetId, {String? localPath}) async {
    if (isFileAsset(assetId)) return fileFolders.file(assetId);
    final f = files[assetId];
    return f != null && f.existsSync() ? f : null;
  }
}

/// A server that speaks just enough tus.
class FakeRemote implements BackupRemote {
  final List<RemoteSpace> spaceList = [
    const RemoteSpace(id: 'sp1', name: 'Photos', writable: true),
  ];
  final Set<String> presentHashes = {};
  final Set<String> deletedHashes = {};
  final List<String> createdFolders = [];
  final List<String> creates = [];
  final Map<String, BytesBuilder> uploads = {};
  final Map<String, String> uploadNames = {};
  final Map<String, String> uploadFolders = {};
  final Map<String, int> uploadSizes = {};
  int patches = 0;
  int checks = 0;

  /// Throws once on this patch number (1-based, counted over the whole test).
  int? failPatchNumber;

  /// Applies this patch, then answers 409 as if the offsets had diverged.
  int? applyThenConflictOnPatch;
  ApiFailure failure = const ApiFailure(ApiFailureKind.network);

  /// Fails every createUpload with this.
  ApiFailure? createFailure;
  ApiFailure? checkFailure;

  @override
  Future<List<RemoteSpace>> spaces() async => spaceList;

  bool toSort = true;

  @override
  Future<bool> toSortReady() async => toSort;

  @override
  Future<void> ensureFolder(String spaceId, String path) async =>
      createdFolders.add('$spaceId:$path');

  @override
  Future<CheckResult> check(List<String> hashes) async {
    checks++;
    if (checkFailure != null) throw checkFailure!;
    return CheckResult(
      present: {
        for (final h in hashes)
          if (presentHashes.contains(h)) h,
      },
      deleted: {
        for (final h in hashes)
          if (deletedHashes.contains(h)) h,
      },
      complete: true,
    );
  }

  @override
  Future<String> createUpload({
    required String? spaceId,
    required String? parentPath,
    required String filename,
    required int size,
  }) async {
    if (createFailure != null) throw createFailure!;
    if (spaceId == null && !toSort) {
      throw const ApiFailure(ApiFailureKind.server, statusCode: 409);
    }
    final url = 'http://fake/api/uploads/${creates.length + 1}';
    creates.add(url);
    uploads[url] = BytesBuilder();
    uploadNames[url] = filename;
    uploadFolders[url] = '$spaceId:$parentPath';
    uploadSizes[url] = size;
    return url;
  }

  @override
  Future<int?> offset(String uploadUrl) async => uploads[uploadUrl]?.length;

  @override
  Future<PatchResult> patch(
    String uploadUrl,
    int offset,
    Uint8List chunk,
  ) async {
    patches++;
    if (patches == failPatchNumber) throw failure;
    final u = uploads[uploadUrl];
    if (u == null) {
      throw const ApiFailure(ApiFailureKind.notFound, statusCode: 404);
    }
    if (u.length != offset) {
      throw const ApiFailure(ApiFailureKind.server, statusCode: 409);
    }
    u.add(chunk);
    if (patches == applyThenConflictOnPatch) {
      throw const ApiFailure(ApiFailureKind.server, statusCode: 409);
    }
    final done = u.length == uploadSizes[uploadUrl];
    return PatchResult(
      u.length,
      finalPath: done
          ? '${uploadFolders[uploadUrl]!.split(':')[1]}/${uploadNames[uploadUrl]}'
          : null,
    );
  }
}

class FakePlatform implements BackupPlatform {
  bool notifications = true;
  bool battery = true;
  int batteryRequests = 0;
  DeviceConditions? now;

  @override
  Future<DeviceConditions?> conditions() async => now;

  @override
  Future<bool> notificationsAllowed() async => notifications;

  @override
  Future<bool> requestNotifications() async => notifications = true;

  @override
  Future<bool> batteryUnrestricted() async => battery;

  @override
  Future<void> requestBatteryUnrestricted() async {
    batteryRequests++;
    battery = true;
  }
}

class BackupRig {
  BackupRig({FakeMedia? media, FakeRemote? remote})
    : media = media ?? FakeMedia(),
      remote = remote ?? FakeRemote();

  final MemoryBackupStore store = MemoryBackupStore();
  final FakeMedia media;
  final FakeRemote remote;
  final NoopScheduler scheduler = NoopScheduler();
  final FakePlatform platform = FakePlatform();

  late final BackupServices services = BackupServices(
    store: store,
    media: media,
    scheduler: scheduler,
    platform: platform,
    remote: () => remote,
  );

  Future<void> saveSettings(BackupSettings s) =>
      BackupSettingsStore(store).save(s);
}

/// A hasher that counts its calls (real BLAKE3, on the calling isolate).
class CountingHasher {
  int calls = 0;

  Future<String> call(String path) {
    calls++;
    return blake3OfFileSync(path);
  }
}
