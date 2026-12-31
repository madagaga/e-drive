import 'package:flutter/foundation.dart';
import 'package:path/path.dart' as p;

import '../../core/backup/backup_remote.dart';
import '../../core/backup/backup_scheduler.dart';
import '../../core/backup/backup_services.dart';
import '../../core/backup/backup_settings.dart';
import '../../core/backup/file_folders.dart';
import '../../core/backup/media_source.dart';

/// State and actions of the backup settings screen. Every change is saved at once and re-applied to the schedule.
class BackupSettingsController extends ChangeNotifier {
  BackupSettingsController(this._services, {required this.deviceName});

  final BackupServices _services;

  /// The phone's name, for the default destination.
  final Future<String> Function() deviceName;

  /// Set by the screen (it needs a BuildContext for the strings).
  BackupNotificationTexts? texts;

  BackupSettings settings = const BackupSettings();
  List<MediaBucket> buckets = const [];
  List<RemoteSpace> spaces = const [];
  MediaAccess access = MediaAccess.none;

  /// Whether the folders of files may be read.
  bool filesAccess = false;
  bool loading = true;
  bool spacesFailed = false;

  /// Whether the instance has a receiving folder ("To sort") that takes files; null when it could not be asked.
  bool? toSortReady;
  bool permissionDenied = false;
  bool notificationsAllowed = true;
  bool batteryUnrestricted = true;

  static const _fallbackTexts = BackupNotificationTexts(
    channelName: 'Backup',
    title: 'Backing up',
    text: '',
  );

  Future<void> load() async {
    loading = true;
    notifyListeners();
    var s = await _services.settings.load();
    if (s.deviceName == const BackupSettings().deviceName) {
      s = s.copyWith(deviceName: await deviceName());
    }
    settings = s;
    notificationsAllowed = await _services.platform.notificationsAllowed();
    batteryUnrestricted = await _services.platform.batteryUnrestricted();
    access = await _services.media.access();
    filesAccess = await _services.media.filesAccess();
    await _loadBuckets();
    await _loadSpaces();
    loading = false;
    notifyListeners();
  }

  Future<void> _loadBuckets() async {
    if (access == MediaAccess.none) {
      buckets = const [];
      return;
    }
    buckets = await _services.media.buckets(
      includeVideos: settings.includeVideos,
    );
    // Remember the names (the default destination is named after the folder).
    final known = {...settings.buckets};
    for (final b in buckets) {
      final cur = known[b.id];
      known[b.id] = cur == null
          ? BucketSetting(name: b.name)
          : cur.copyWith(name: b.name);
    }
    settings = settings.copyWith(buckets: known);
  }

  Future<void> _loadSpaces() async {
    final remote = _services.remote();
    if (remote == null) return;
    try {
      spaces = (await remote.spaces()).where((s) => s.writable).toList();
      spacesFailed = false;
    } catch (_) {
      spacesFailed = true;
      return;
    }
    try {
      toSortReady = await remote.toSortReady();
    } catch (_) {
      toSortReady = null;
    }
    // One writable space: no reason to make the user pick it.
    if (settings.defaultSpaceId == null &&
        !settings.defaultToSort &&
        spaces.length == 1) {
      settings = settings.copyWith(
        defaultSpaceId: spaces.first.id,
        defaultSpaceName: spaces.first.name,
      );
      await _services.settings.save(settings);
    }
  }

  Future<void> _commit(BackupSettings s, {bool runNow = false}) async {
    settings = s;
    notifyListeners();
    await _services.settings.save(s);
    final t = texts ?? _fallbackTexts;
    await _services.scheduler.apply(s, t);
    if (runNow && s.enabled) await _services.scheduler.runNow(s, t);
  }

  Future<void> setEnabled(bool on) async {
    if (!on) {
      permissionDenied = false;
      await _commit(settings.copyWith(enabled: false));
      return;
    }
    access = await _services.media.access(ask: true);
    // Without the pictures, the folders of files can still be backed up.
    final filesOnly =
        filesAccess && settings.fileFolders.any((e) => e.value.enabled);
    if (access == MediaAccess.none && !filesOnly) {
      permissionDenied = true;
      notifyListeners();
      return;
    }
    permissionDenied = false;
    notificationsAllowed =
        await _services.platform.notificationsAllowed() ||
        await _services.platform.requestNotifications();
    await _loadBuckets();
    var s = settings.copyWith(enabled: true);
    // First time: start with the camera folder only.
    if (s.enabledBuckets.isEmpty) {
      final camera = buckets.where((b) => b.name.toLowerCase() == 'camera');
      if (camera.isNotEmpty) {
        s = _withBucket(s, camera.first.id, (b) => b.copyWith(enabled: true));
      }
    }
    await _commit(s, runNow: true);
  }

  BackupSettings _withBucket(
    BackupSettings s,
    String id,
    BucketSetting Function(BucketSetting) change,
  ) {
    final cur = s.buckets[id] ?? BucketSetting(name: id);
    return s.copyWith(buckets: {...s.buckets, id: change(cur)});
  }

  Future<void> setBucketEnabled(String id, bool on) => _commit(
    _withBucket(settings, id, (b) => b.copyWith(enabled: on)),
    runNow: on,
  );

  Future<bool> askFilesAccess() async {
    filesAccess = await _services.media.filesAccess(ask: true);
    notifyListeners();
    return filesAccess;
  }

  /// Adds a folder of files, selected. Returns the folder of the list it overlaps, in which case nothing is added.
  Future<String?> addFileFolder(String path) async {
    final other = overlappingFolder(path, [
      for (final e in settings.fileFolders) fileFolderPath(e.key),
    ]);
    if (other != null) return p.basename(other);
    await _commit(
      _withBucket(
        settings,
        fileFolderId(path),
        (_) => BucketSetting(name: p.basename(path), enabled: true),
      ),
      runNow: true,
    );
    return null;
  }

  /// Takes a folder of files off the list. What was sent stays on the instance.
  Future<void> removeFileFolder(String id) async {
    await _commit(
      settings.copyWith(buckets: {...settings.buckets}..remove(id)),
    );
    await _services.store.forgetUnsent(id);
  }

  /// A destination of its own for a folder; [spaceId] null puts it back to the default one.
  Future<void> setBucketDestination(
    String id, {
    String? spaceId,
    String? path,
  }) => _commit(
    _withBucket(
      settings,
      id,
      (b) => spaceId == null || path == null
          ? b.copyWith(clearDestination: true)
          : b.copyWith(
              toSort: false,
              spaceId: spaceId,
              path: normalizeFolderPath(path),
            ),
    ),
    runNow: true,
  );

  Future<void> setBucketToSort(String id) => _commit(
    _withBucket(
      settings,
      id,
      (b) => b.copyWith(clearDestination: true).copyWith(toSort: true),
    ),
    runNow: true,
  );

  Future<void> setDefaultSpace(RemoteSpace space) => _commit(
    settings.copyWith(
      defaultToSort: false,
      defaultSpaceId: space.id,
      defaultSpaceName: space.name,
    ),
    runNow: true,
  );

  Future<void> setDefaultToSort() =>
      _commit(settings.copyWith(defaultToSort: true), runNow: true);

  Future<void> setWifiOnly(bool v) => _commit(settings.copyWith(wifiOnly: v));

  Future<void> setChargingOnly(bool v) =>
      _commit(settings.copyWith(chargingOnly: v));

  Future<void> setIncludeVideos(bool v) async {
    await _commit(settings.copyWith(includeVideos: v));
    await _loadBuckets();
    notifyListeners();
  }

  Future<void> requestBatteryExemption() async {
    await _services.platform.requestBatteryUnrestricted();
    batteryUnrestricted = await _services.platform.batteryUnrestricted();
    notifyListeners();
  }

  Future<void> openMediaSettings() => _services.media.openSystemSettings();

  /// The name of the space for [id], for display.
  String? spaceName(String? id) {
    if (id == null) return null;
    for (final s in spaces) {
      if (s.id == id) return s.name;
    }
    return id == settings.defaultSpaceId ? settings.defaultSpaceName : null;
  }
}
