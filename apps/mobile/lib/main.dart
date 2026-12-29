import 'package:flutter/material.dart';
import 'package:workmanager/workmanager.dart';

import 'app.dart';
import 'core/app_settings.dart';
import 'core/backup/backup_store.dart';
import 'core/backup/backup_worker.dart';
import 'core/share/share_store.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // The backup runs in WorkManager's isolate: register its entry point before anything is scheduled.
  await Workmanager().initialize(backupCallbackDispatcher);
  final store = await SqliteBackupStore.open();
  // Sober phones: less than Flutter's 100 MB of decoded pictures.
  PaintingBinding.instance.imageCache.maximumSizeBytes = 60 << 20;
  // Read before the first frame: the theme and the lock apply at once.
  final settings = await AppSettings.load(store);
  runApp(EDriveApp.production(store, await SqliteShareStore.open(), settings));
}
