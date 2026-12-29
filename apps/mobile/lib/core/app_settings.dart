import 'package:flutter/material.dart';

import 'backup/backup_store.dart';

/// Choices about the app itself, kept in the key-value table of the local database. They survive unpairing.
///
/// Read before the first frame, so that the theme and the lock apply at once.
class AppSettings extends ChangeNotifier {
  AppSettings._(this._store);

  static Future<AppSettings> load(BackupStore store) async {
    final s = AppSettings._(store);
    final theme = await store.getKv(_theme);
    s._themeMode = ThemeMode.values.asNameMap()[theme] ?? ThemeMode.system;
    s._lockEnabled = await store.getKv(_lock) == '1';
    s._dismissedUpdate = await store.getKv(_dismissed);
    return s;
  }

  static const _theme = 'ui.theme';
  static const _lock = 'ui.lock';
  static const _dismissed = 'update.dismissed';

  final BackupStore _store;
  ThemeMode _themeMode = ThemeMode.system;
  bool _lockEnabled = false;
  String? _dismissedUpdate;

  ThemeMode get themeMode => _themeMode;
  bool get lockEnabled => _lockEnabled;

  /// The version whose banner the user closed.
  String? get dismissedUpdate => _dismissedUpdate;

  Future<void> setThemeMode(ThemeMode mode) async {
    _themeMode = mode;
    notifyListeners();
    await _store.setKv(_theme, mode.name);
  }

  Future<void> setLockEnabled(bool on) async {
    _lockEnabled = on;
    notifyListeners();
    await _store.setKv(_lock, on ? '1' : null);
  }

  Future<void> dismissUpdate(String version) async {
    _dismissedUpdate = version;
    notifyListeners();
    await _store.setKv(_dismissed, version);
  }
}
