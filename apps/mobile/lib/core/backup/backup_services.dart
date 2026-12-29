import 'package:flutter/services.dart';
import 'package:permission_handler/permission_handler.dart';

import '../device_platform.dart';
import 'backup_remote.dart';
import 'backup_scheduler.dart';
import 'backup_settings.dart';
import 'backup_store.dart';
import 'media_source.dart';

/// What the network and the charger are doing now.
class DeviceConditions {
  const DeviceConditions({
    required this.connected,
    required this.unmetered,
    required this.charging,
  });

  final bool connected;
  final bool unmetered;
  final bool charging;
}

/// Permissions and system settings the backup depends on, apart from the media library.
abstract interface class BackupPlatform {
  /// Android 13+: the notification of a running backup needs the permission (the backup runs without it).
  Future<bool> notificationsAllowed();
  Future<bool> requestNotifications();

  /// Whether the system battery optimisation leaves the app alone (it would pause the periodic runs in Doze).
  Future<bool> batteryUnrestricted();

  /// Opens the system dialog that exempts the app from battery optimisation.
  Future<void> requestBatteryUnrestricted();

  /// Null when the phone cannot tell.
  Future<DeviceConditions?> conditions();
}

class PermissionHandlerPlatform implements BackupPlatform {
  @override
  Future<bool> notificationsAllowed() => Permission.notification.isGranted;

  @override
  Future<bool> requestNotifications() async =>
      (await Permission.notification.request()).isGranted;

  @override
  Future<bool> batteryUnrestricted() =>
      Permission.ignoreBatteryOptimizations.isGranted;

  @override
  Future<void> requestBatteryUnrestricted() async {
    final status = await Permission.ignoreBatteryOptimizations.request();
    if (!status.isGranted) await openAppSettings();
  }

  @override
  Future<DeviceConditions?> conditions() async {
    try {
      final m = await kAppChannel.invokeMapMethod<String, bool>('conditions');
      if (m == null) return null;
      return DeviceConditions(
        connected: m['connected'] ?? false,
        unmetered: m['unmetered'] ?? false,
        charging: m['charging'] ?? false,
      );
    } on MissingPluginException {
      return null;
    }
  }
}

/// Everything the backup screens need, injected so tests can replace the phone.
class BackupServices {
  BackupServices({
    required this.store,
    required this.media,
    required this.scheduler,
    required this.platform,
    required this.remote,
  }) : settings = BackupSettingsStore(store);

  final BackupStore store;
  final MediaSource media;
  final BackupScheduler scheduler;
  final BackupPlatform platform;

  /// The authenticated server calls, or null when the phone is not paired.
  final BackupRemote? Function() remote;
  final BackupSettingsStore settings;

  factory BackupServices.production(
    BackupStore store,
    BackupRemote? Function() remote,
  ) => BackupServices(
    store: store,
    media: PhotoManagerMediaSource(),
    scheduler: WorkmanagerScheduler(),
    platform: PermissionHandlerPlatform(),
    remote: remote,
  );

  /// The phone was unpaired or revoked: stop the schedule and forget what was queued.
  Future<void> reset(BackupNotificationTexts texts) async {
    final s = await settings.load();
    await settings.save(s.copyWith(enabled: false));
    await scheduler.apply(s.copyWith(enabled: false), texts);
    await store.clearEntries();
    await store.setKv('last_run', null);
  }
}
