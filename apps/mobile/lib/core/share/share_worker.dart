import 'package:flutter_local_notifications/flutter_local_notifications.dart';

import '../../l10n/gen/app_localizations.dart';
import '../api_client.dart';
import '../backup/backup_engine.dart';
import '../backup/backup_remote.dart';
import '../backup/backup_scheduler.dart';
import '../backup/backup_store.dart';
import '../backup/backup_worker.dart';
import '../credentials.dart';
import 'share_engine.dart';
import 'share_scheduler.dart';
import 'share_store.dart';

BackupNotificationTexts shareNotificationTexts(AppLocalizations l10n) =>
    BackupNotificationTexts(
      channelName: l10n.shareChannelName,
      title: l10n.shareNotificationTitle,
      text: l10n.backupNotificationStarting,
    );

/// One run of the shared files in the worker. Returns whether WorkManager should consider it done (false: retry later
/// with backoff).
Future<bool> runShareOnce() async {
  try {
    return await _run();
  } catch (e, st) {
    // ignore: avoid_print
    print('e-drive share worker failed: $e\n$st');
    return false;
  }
}

Future<bool> _run() async {
  final creds = await SecureCredentialsStore().read();
  if (creds == null) return true;

  final l10n = workerStrings();
  final store = await SqliteShareStore.open();
  final notifications = FlutterLocalNotificationsPlugin();
  var notificationsReady = false;
  try {
    await notifications.initialize(
      const InitializationSettings(
        android: AndroidInitializationSettings('@mipmap/ic_launcher'),
      ),
    );
    notificationsReady = true;
  } catch (e) {
    // No progress text; the transfer does not depend on it.
    // ignore: avoid_print
    print('e-drive share: notifications unavailable: $e');
  }

  void show(ShareProgress p) {
    if (!notificationsReady) return;
    notifications
        .show(
          kShareNotificationId,
          l10n.shareNotificationTitle,
          l10n.shareNotificationProgress(p.done + 1, p.total),
          NotificationDetails(
            android: AndroidNotificationDetails(
              kShareNotificationChannel,
              l10n.shareChannelName,
              importance: Importance.low,
              priority: Priority.low,
              ongoing: true,
              onlyAlertOnce: true,
              showProgress: true,
              maxProgress: p.total,
              progress: p.done,
              icon: '@mipmap/ic_launcher',
            ),
          ),
        )
        .catchError((Object e) {
          // ignore: avoid_print
          print('e-drive share: notification failed: $e');
        });
  }

  final client = ApiClient(baseUrl: creds.baseUrl, token: creds.token);
  try {
    final engine = ShareEngine(
      store: store,
      remote: HttpBackupRemote(client),
      onProgress: show,
    );
    final summary = await runWhenFree(engine.run);
    if (summary.problem == RunProblem.revoked) {
      final backup = await SqliteBackupStore.open();
      try {
        await forgetRevokedPhone(backup);
      } finally {
        await backup.close();
      }
      return true;
    }
    return !summary.incomplete;
  } finally {
    client.close();
    if (notificationsReady) {
      try {
        await notifications.cancel(kShareNotificationId);
      } catch (_) {}
    }
    await store.close();
  }
}
