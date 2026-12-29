import 'package:workmanager/workmanager.dart';

import '../backup/backup_scheduler.dart';

const kShareTask = 'edrive.share';

/// Its own unique work name: it neither replaces nor waits for a backup run.
const kShareName = 'edrive.share.send';

/// Beside the backup's notification, since both can run at once.
const kShareNotificationId = 4243;
const kShareNotificationChannel = 'edrive_share';

/// Schedules the work that uploads the shared files.
abstract interface class ShareScheduler {
  /// Asks for a run as soon as there is a network. [running]: one holds the queue right now.
  Future<void> enqueue(BackupNotificationTexts texts, {required bool running});

  Future<void> cancel();
}

/// Never replaces a run that may be working (it would kill the upload): the new one is queued behind it. A pending one,
/// possibly waiting out a backoff, is replaced so that it starts now.
ExistingWorkPolicy sharePolicy({required bool running, WorkState? current}) =>
    running || current == WorkState.running
    ? ExistingWorkPolicy.append
    : ExistingWorkPolicy.replace;

class WorkmanagerShareScheduler implements ShareScheduler {
  WorkmanagerShareScheduler([Workmanager? wm]) : _wm = wm ?? Workmanager();

  final Workmanager _wm;

  @override
  Future<void> enqueue(
    BackupNotificationTexts texts, {
    required bool running,
  }) async {
    final info = await _wm.getWorkInfo(kShareName);
    await _wm.registerOneOffTask(
      kShareName,
      kShareTask,
      // Any network: the user asked for this file to be sent, the backup's conditions do not apply.
      constraints: Constraints(networkType: NetworkType.connected),
      existingWorkPolicy: sharePolicy(running: running, current: info?.state),
      backoffPolicy: BackoffPolicy.exponential,
      backoffPolicyDelay: const Duration(seconds: 30),
      foregroundServiceConfig: ForegroundServiceConfig(
        notificationTitle: texts.title,
        notificationText: texts.text,
        notificationChannelId: kShareNotificationChannel,
        notificationChannelName: texts.channelName,
        notificationId: kShareNotificationId,
        foregroundServiceType: ForegroundServiceType.dataSync,
      ),
    );
  }

  @override
  Future<void> cancel() => _wm.cancelByUniqueName(kShareName);
}
