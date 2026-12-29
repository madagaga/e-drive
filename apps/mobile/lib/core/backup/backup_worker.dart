import 'dart:async';
import 'dart:ui';

import 'package:flutter/widgets.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:workmanager/workmanager.dart';

import '../../l10n/gen/app_localizations.dart';
import '../api_client.dart';
import '../credentials.dart';
import '../share/share_scheduler.dart';
import '../share/share_store.dart';
import '../share/share_worker.dart';
import 'backup_engine.dart';
import 'backup_remote.dart';
import 'backup_scheduler.dart';
import 'backup_settings.dart';
import 'backup_store.dart';
import 'media_source.dart';

/// Entry point of the WorkManager isolate (periodic and "back up now" runs).
@pragma('vm:entry-point')
void backupCallbackDispatcher() {
  Workmanager().executeTask((task, input) async {
    WidgetsFlutterBinding.ensureInitialized();
    DartPluginRegistrant.ensureInitialized();
    return task == kShareTask ? runShareOnce() : runBackupOnce();
  });
}

/// Texts for the ongoing notification, in the phone's language (there is no BuildContext in the worker).
AppLocalizations workerStrings() {
  try {
    return lookupAppLocalizations(
      Locale(PlatformDispatcher.instance.locale.languageCode),
    );
  } catch (_) {
    return lookupAppLocalizations(const Locale('en'));
  }
}

BackupNotificationTexts notificationTexts(AppLocalizations l10n) =>
    BackupNotificationTexts(
      channelName: l10n.backupChannelName,
      title: l10n.backupNotificationTitle,
      text: l10n.backupNotificationStarting,
    );

/// The phone was revoked on the server: forget the token and stop for good, shared files included. The app notices the
/// missing credentials (or the 401) when it is opened and goes back to pairing.
Future<void> forgetRevokedPhone(BackupStore store) async {
  await SecureCredentialsStore().clear();
  await store.clearEntries();
  final s = await BackupSettingsStore(store).load();
  await BackupSettingsStore(store).save(s.copyWith(enabled: false));
  final shares = await SqliteShareStore.open();
  try {
    await shares.clear();
  } finally {
    await shares.close();
  }
  await Workmanager().cancelAll();
}

/// One run in the worker. Returns whether WorkManager should consider it done (false: retry later with backoff).
Future<bool> runBackupOnce() async {
  try {
    return await _runBackupOnce();
  } catch (e, st) {
    // Reaches logcat in release builds too. Retry later: nothing is deleted on an error.
    // ignore: avoid_print
    print('e-drive backup worker failed: $e\n$st');
    return false;
  }
}

/// A run the system has just killed (network lost, app replaced) still holds its lease for a moment. Waiting for it to
/// expire resumes much sooner than WorkManager's backoff, which reaches several minutes.
Future<RunSummary> runWhenFree(
  Future<RunSummary> Function() run, {
  Duration pause = const Duration(seconds: 5),
}) async {
  final tries =
      BackupEngine.leaseTtl.inSeconds ~/ const Duration(seconds: 5).inSeconds +
      1;
  var summary = await run();
  for (var i = 0; i < tries && !summary.ran && summary.incomplete; i++) {
    await Future<void>.delayed(pause);
    summary = await run();
  }
  return summary;
}

Future<bool> _runBackupOnce() async {
  final creds = await SecureCredentialsStore().read();
  if (creds == null) return true;

  final l10n = workerStrings();
  final store = await SqliteBackupStore.open();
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
    print('e-drive backup: notifications unavailable: $e');
  }

  var lastShown = DateTime.fromMillisecondsSinceEpoch(0);
  void show(EngineProgress p) {
    if (!notificationsReady) return;
    final now = DateTime.now();
    if (now.difference(lastShown) < const Duration(seconds: 2)) return;
    lastShown = now;
    notifications
        .show(
          kNotificationId,
          l10n.backupNotificationTitle,
          l10n.backupNotificationProgress(p.done, p.total),
          NotificationDetails(
            android: AndroidNotificationDetails(
              kNotificationChannel,
              l10n.backupChannelName,
              importance: Importance.low,
              priority: Priority.low,
              ongoing: true,
              onlyAlertOnce: true,
              showProgress: true,
              maxProgress: p.total,
              progress: p.done.clamp(0, p.total),
              icon: '@mipmap/ic_launcher',
            ),
          ),
        )
        .catchError((Object e) {
          // ignore: avoid_print
          print('e-drive backup: notification failed: $e');
        });
  }

  final client = ApiClient(baseUrl: creds.baseUrl, token: creds.token);
  try {
    final engine = BackupEngine(
      store: store,
      media: PhotoManagerMediaSource(),
      remote: HttpBackupRemote(client),
      onProgress: show,
    );
    final summary = await runWhenFree(engine.run);
    if (summary.problem == RunProblem.revoked) {
      await forgetRevokedPhone(store);
      return true;
    }
    return !summary.incomplete;
  } finally {
    client.close();
    if (notificationsReady) {
      try {
        await notifications.cancel(kNotificationId);
      } catch (_) {}
    }
    await store.close();
  }
}
