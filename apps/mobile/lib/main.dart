import 'package:flutter/material.dart';
import 'package:workmanager/workmanager.dart';

import 'app.dart';
import 'core/backup/backup_store.dart';
import 'core/backup/backup_worker.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // The backup runs in WorkManager's isolate: register its entry point before anything is scheduled.
  await Workmanager().initialize(backupCallbackDispatcher);
  final store = await SqliteBackupStore.open();
  runApp(EDriveApp.production(store));
}
