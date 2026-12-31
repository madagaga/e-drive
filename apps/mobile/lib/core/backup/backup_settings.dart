import 'dart:convert';

import 'backup_models.dart';
import 'backup_store.dart';
import 'file_folders.dart';

/// What the user chose for one phone folder (an Android media bucket, or a folder of files).
class BucketSetting {
  const BucketSetting({
    required this.name,
    this.enabled = false,
    this.toSort = false,
    this.spaceId,
    this.path,
  });

  /// Folder name when it was last seen, used to name the default destination.
  final String name;
  final bool enabled;

  /// Goes to the receiving folder of the instance, whatever the default destination.
  final bool toSort;

  /// Optional destination: both set, or the default destination applies.
  final String? spaceId;
  final String? path;

  bool get hasCustomDestination => toSort || (spaceId != null && path != null);

  BucketSetting copyWith({
    String? name,
    bool? enabled,
    String? spaceId,
    String? path,
    bool? toSort,
    bool clearDestination = false,
  }) => BucketSetting(
    name: name ?? this.name,
    enabled: enabled ?? this.enabled,
    toSort: !clearDestination && (toSort ?? this.toSort),
    spaceId: clearDestination ? null : (spaceId ?? this.spaceId),
    path: clearDestination ? null : (path ?? this.path),
  );

  Map<String, Object?> toJson() => {
    'name': name,
    'enabled': enabled,
    'to_sort': toSort,
    'space_id': spaceId,
    'path': path,
  };

  static BucketSetting fromJson(Map<String, dynamic> j) => BucketSetting(
    name: (j['name'] as String?) ?? '',
    enabled: (j['enabled'] as bool?) ?? false,
    toSort: (j['to_sort'] as bool?) ?? false,
    spaceId: j['space_id'] as String?,
    path: j['path'] as String?,
  );
}

class BackupSettings {
  const BackupSettings({
    this.enabled = false,
    this.wifiOnly = true,
    this.chargingOnly = false,
    this.includeVideos = true,
    this.defaultToSort = false,
    this.defaultSpaceId,
    this.defaultSpaceName,
    this.deviceName = 'Android phone',
    this.buckets = const {},
  });

  /// Master switch.
  final bool enabled;
  final bool wifiOnly;
  final bool chargingOnly;
  final bool includeVideos;

  /// The folders without a destination of their own go to the receiving folder ("To sort"); [defaultSpaceId] is kept
  /// but does not apply.
  final bool defaultToSort;

  /// Space that receives the folders without a destination of their own.
  final String? defaultSpaceId;
  final String? defaultSpaceName;

  /// Used in the default path, `Phone/<deviceName>/<folder>`.
  final String deviceName;

  /// By Android bucket id, or fileFolderId for a folder of files.
  final Map<String, BucketSetting> buckets;

  /// The folders of files the user added, selected or not.
  Iterable<MapEntry<String, BucketSetting>> get fileFolders =>
      buckets.entries.where((e) => isFileFolder(e.key));

  Iterable<MapEntry<String, BucketSetting>> get enabledBuckets =>
      buckets.entries.where((e) => e.value.enabled);

  BackupSettings copyWith({
    bool? enabled,
    bool? wifiOnly,
    bool? chargingOnly,
    bool? includeVideos,
    bool? defaultToSort,
    String? defaultSpaceId,
    String? defaultSpaceName,
    String? deviceName,
    Map<String, BucketSetting>? buckets,
  }) => BackupSettings(
    enabled: enabled ?? this.enabled,
    wifiOnly: wifiOnly ?? this.wifiOnly,
    chargingOnly: chargingOnly ?? this.chargingOnly,
    includeVideos: includeVideos ?? this.includeVideos,
    defaultToSort: defaultToSort ?? this.defaultToSort,
    defaultSpaceId: defaultSpaceId ?? this.defaultSpaceId,
    defaultSpaceName: defaultSpaceName ?? this.defaultSpaceName,
    deviceName: deviceName ?? this.deviceName,
    buckets: buckets ?? this.buckets,
  );

  /// Where the files of [bucketId] go, or null when no space is chosen yet.
  Destination? destinationFor(String bucketId) {
    final b = buckets[bucketId];
    if (b == null) return null;
    if (b.toSort) return const Destination.toSort();
    if (b.hasCustomDestination) {
      return Destination(b.spaceId!, normalizeFolderPath(b.path!));
    }
    if (defaultToSort) return const Destination.toSort();
    final space = defaultSpaceId;
    if (space == null) return null;
    return Destination(space, defaultPathFor(b.name));
  }

  /// Where one file goes: the subfolders of a folder of files are kept (the receiving folder takes them all together).
  Destination? destinationOf(BackupEntry e) {
    final dest = destinationFor(e.bucketId);
    if (dest == null || dest.isToSort || !isFileFolder(e.bucketId)) return dest;
    final sub = subfolderOf(e.bucketId, e.localPath);
    if (sub.isEmpty) return dest;
    return Destination(dest.spaceId!, normalizeFolderPath('${dest.path}/$sub'));
  }

  /// Whether a selected folder goes to the receiving folder.
  bool get usesToSort =>
      enabledBuckets.any((e) => destinationFor(e.key)?.isToSort ?? false);

  String defaultPathFor(String bucketName) =>
      '/Phone/${sanitizeSegment(deviceName)}/${sanitizeSegment(bucketName)}';

  Map<String, Object?> toJson() => {
    'enabled': enabled,
    'wifi_only': wifiOnly,
    'charging_only': chargingOnly,
    'include_videos': includeVideos,
    'default_to_sort': defaultToSort,
    'default_space_id': defaultSpaceId,
    'default_space_name': defaultSpaceName,
    'device_name': deviceName,
    'buckets': {for (final e in buckets.entries) e.key: e.value.toJson()},
  };

  static BackupSettings fromJson(Map<String, dynamic> j) => BackupSettings(
    enabled: (j['enabled'] as bool?) ?? false,
    wifiOnly: (j['wifi_only'] as bool?) ?? true,
    chargingOnly: (j['charging_only'] as bool?) ?? false,
    includeVideos: (j['include_videos'] as bool?) ?? true,
    defaultToSort: (j['default_to_sort'] as bool?) ?? false,
    defaultSpaceId: j['default_space_id'] as String?,
    defaultSpaceName: j['default_space_name'] as String?,
    deviceName: (j['device_name'] as String?) ?? 'Android phone',
    buckets: {
      for (final e in ((j['buckets'] as Map?) ?? const {}).entries)
        e.key as String: BucketSetting.fromJson(
          (e.value as Map).cast<String, dynamic>(),
        ),
    },
  );
}

/// A folder name that is safe as one path segment on the server: no separators, no control characters, no trailing
/// dots or spaces, never empty or `.`/`..`.
String sanitizeSegment(String name) {
  var s = name.replaceAll(RegExp(r'[\\/\u0000-\u001f<>:"|?*]'), '_').trim();
  s = s.replaceAll(RegExp(r'[. ]+$'), '');
  if (s.isEmpty || s == '.' || s == '..') return '_';
  return s.length > 120 ? s.substring(0, 120) : s;
}

/// `Photos//2024/` -> `/Photos/2024`; the root is `/`.
String normalizeFolderPath(String path) {
  final parts = path
      .split(RegExp(r'[\\/]'))
      .map((s) => s.trim())
      .where((s) => s.isNotEmpty && s != '.' && s != '..')
      .map(sanitizeSegment);
  return '/${parts.join('/')}';
}

class BackupSettingsStore {
  BackupSettingsStore(this._store);

  final BackupStore _store;

  static const _key = 'settings';

  Future<BackupSettings> load() async {
    final raw = await _store.getKv(_key);
    if (raw == null) return const BackupSettings();
    try {
      return BackupSettings.fromJson(
        (jsonDecode(raw) as Map).cast<String, dynamic>(),
      );
    } catch (_) {
      return const BackupSettings();
    }
  }

  Future<void> save(BackupSettings s) =>
      _store.setKv(_key, jsonEncode(s.toJson()));
}
