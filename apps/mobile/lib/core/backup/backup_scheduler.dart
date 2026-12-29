import 'package:workmanager/workmanager.dart';

import 'backup_settings.dart';

/// Texts of the ongoing notification that WorkManager shows while a run is in progress (they are fixed when the work
/// is scheduled; the engine then updates the body as it goes).
class BackupNotificationTexts {
  const BackupNotificationTexts({
    required this.channelName,
    required this.title,
    required this.text,
  });

  final String channelName;
  final String title;
  final String text;
}

/// Schedules the work that runs the engine.
abstract interface class BackupScheduler {
  /// Makes the schedule match the settings: the periodic run when the backup is on, nothing when it is off.
  Future<void> apply(BackupSettings settings, BackupNotificationTexts texts);

  /// "Back up now": one run as soon as the constraints are met.
  Future<void> runNow(BackupSettings settings, BackupNotificationTexts texts);

  /// Whether a run is waiting for its constraints (Wi-Fi, charging) to be met.
  Future<bool> isWaiting();
}

const kBackupTask = 'edrive.backup';
const kPeriodicName = 'edrive.backup.periodic';
const kNowName = 'edrive.backup.now';

/// Id and channel of the ongoing notification (WorkManager creates it, the engine updates it).
const kNotificationId = 4242;
const kNotificationChannel = 'edrive_backup';

/// Replacing a run in progress would kill it in the middle of a file: another one is queued behind it instead (it
/// picks up a folder enabled meanwhile). A pending one, possibly waiting out the backoff of a failed run, is replaced
/// so that it starts now.
ExistingWorkPolicy runNowPolicy(WorkState? current) =>
    current == WorkState.running
    ? ExistingWorkPolicy
          .update // appendOrReplace
    : ExistingWorkPolicy.replace;

class WorkmanagerScheduler implements BackupScheduler {
  WorkmanagerScheduler([Workmanager? wm]) : _wm = wm ?? Workmanager();

  final Workmanager _wm;

  Constraints _constraints(BackupSettings s) => Constraints(
    networkType: s.wifiOnly ? NetworkType.unmetered : NetworkType.connected,
    requiresCharging: s.chargingOnly,
  );

  ForegroundServiceConfig _foreground(BackupNotificationTexts t) =>
      ForegroundServiceConfig(
        notificationTitle: t.title,
        notificationText: t.text,
        notificationChannelId: kNotificationChannel,
        notificationChannelName: t.channelName,
        notificationId: kNotificationId,
        foregroundServiceType: ForegroundServiceType.dataSync,
      );

  @override
  Future<void> apply(
    BackupSettings settings,
    BackupNotificationTexts texts,
  ) async {
    if (!settings.enabled) {
      await _wm.cancelByUniqueName(kPeriodicName);
      await _wm.cancelByUniqueName(kNowName);
      return;
    }
    await _wm.registerPeriodicTask(
      kPeriodicName,
      kBackupTask,
      frequency: const Duration(minutes: 15),
      constraints: _constraints(settings),
      existingWorkPolicy: ExistingPeriodicWorkPolicy.update,
      backoffPolicy: BackoffPolicy.exponential,
      backoffPolicyDelay: const Duration(minutes: 1),
      foregroundServiceConfig: _foreground(texts),
    );
  }

  @override
  Future<void> runNow(
    BackupSettings settings,
    BackupNotificationTexts texts,
  ) async {
    final info = await _wm.getWorkInfo(kNowName);
    await _wm.registerOneOffTask(
      kNowName,
      kBackupTask,
      constraints: _constraints(settings),
      existingWorkPolicy: runNowPolicy(info?.state),
      backoffPolicy: BackoffPolicy.exponential,
      backoffPolicyDelay: const Duration(minutes: 1),
      foregroundServiceConfig: _foreground(texts),
    );
  }

  @override
  Future<bool> isWaiting() async {
    final info = await _wm.getWorkInfo(kNowName);
    return info != null && info.state == WorkState.scheduled;
  }
}

/// Does nothing, for tests.
class NoopScheduler implements BackupScheduler {
  BackupSettings? lastApplied;
  int runNowCalls = 0;

  @override
  Future<void> apply(
    BackupSettings settings,
    BackupNotificationTexts texts,
  ) async => lastApplied = settings;

  @override
  Future<void> runNow(
    BackupSettings settings,
    BackupNotificationTexts texts,
  ) async => runNowCalls++;

  @override
  Future<bool> isWaiting() async => false;
}
