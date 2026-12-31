import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';

import '../../core/backup/backup_engine.dart';
import '../../core/backup/backup_models.dart';
import '../../core/backup/backup_scanner.dart';
import '../../core/backup/backup_scheduler.dart';
import '../../core/backup/backup_services.dart';
import '../../core/backup/backup_settings.dart';
import '../../core/share/share_models.dart';
import '../../core/share/share_services.dart';

enum UploadsState { off, running, waiting, ready, idle, problem }

/// What a waiting backup waits for. [retry]: its conditions are met, WorkManager is waiting out a backoff.
enum WaitReason { firstRun, network, wifi, charger, wifiAndCharger, retry }

WaitReason waitReason(
  BackupSettings s,
  DeviceConditions? now, {
  required bool firstRun,
}) {
  // Unknown conditions: go by the settings.
  final wifi = s.wifiOnly && !(now?.unmetered ?? false);
  final charger = s.chargingOnly && !(now?.charging ?? false);
  if (wifi && charger) return WaitReason.wifiAndCharger;
  if (wifi) return WaitReason.wifi;
  if (charger) return WaitReason.charger;
  if (now != null && !now.connected) return WaitReason.network;
  if (firstRun) return WaitReason.firstRun;
  return now == null ? WaitReason.network : WaitReason.retry;
}

class LastRun {
  const LastRun({
    required this.at,
    required this.uploaded,
    required this.duplicates,
    required this.failed,
    this.problem,
  });

  final DateTime at;
  final int uploaded;
  final int duplicates;
  final int failed;
  final RunProblem? problem;
}

/// What the Uploads tab shows, read from the backup database (the engine runs in another isolate and only talks to it
/// through the database), refreshed while the tab is visible.
class UploadsController extends ChangeNotifier {
  UploadsController(
    this._services, {
    this.shareServices,
    DateTime Function()? clock,
    this.pollEvery = const Duration(seconds: 3),
  }) : _clock = clock ?? DateTime.now;

  final BackupServices _services;
  final ShareServices? shareServices;

  /// Files shared with the app, newest first.
  List<ShareItem> shares = const [];
  final DateTime Function() _clock;
  final Duration pollEvery;

  /// Set by the page (it needs a BuildContext for the strings).
  BackupNotificationTexts? texts;

  BackupSettings settings = const BackupSettings();
  UploadsState state = UploadsState.off;
  Map<FileStatus, int> counts = const {};
  List<BackupEntry> queue = const [];

  /// The latest files uploaded, and the latest ones found already on the instance (kept visible, not dropped).
  List<BackupEntry> recent = const [];
  List<BackupEntry> recentDuplicates = const [];

  /// The latest files not sent because the user deleted their content on the instance.
  List<BackupEntry> recentDeleted = const [];

  /// The file being read and hashed right now.
  String? currentId;
  LastRun? lastRun;
  DeviceConditions? conditions;
  Timer? _timer;
  bool _disposed = false;
  String? _scannedFor;
  DateTime _scannedAt = DateTime.fromMillisecondsSinceEpoch(0);
  bool _scanning = false;

  static const _queueLimit = 100;
  static const _recentLimit = 20;

  int get pending =>
      _n(FileStatus.discovered) +
      _n(FileStatus.hashed) +
      _n(FileStatus.queued) +
      _n(FileStatus.uploading);
  int get failed => _n(FileStatus.failed);
  int get uploaded => _n(FileStatus.done);
  int get alreadyPresent => _n(FileStatus.duplicate);
  int get backedUp => uploaded + alreadyPresent;

  /// Deleted on the instance: neither backed up nor waiting.
  int get deletedOnInstance => _n(FileStatus.deleted);
  int _n(FileStatus s) => counts[s] ?? 0;

  /// Polls while [active]; one refresh right away.
  void setActive(bool active) {
    _timer?.cancel();
    _timer = null;
    if (!active) return;
    refresh();
    _timer = Timer.periodic(pollEvery, (_) => refresh());
  }

  Future<void> refresh() async {
    try {
      await _refresh();
    } catch (_) {
      // The database could not be read this time: keep what is shown, the next poll tries again.
    }
  }

  Future<void> _refresh() async {
    final s = await _services.settings.load();
    final running = await BackupEngine.isRunning(_services.store, _clock());
    await _scanIfNeeded(s, running);
    final c = await _services.store.counts();
    final q = [
      ...await _services.store.byStatus({
        FileStatus.uploading,
        FileStatus.failed,
      }, limit: _queueLimit),
    ];
    if (q.length < _queueLimit) {
      q.addAll(
        await _services.store.byStatus({
          FileStatus.queued,
          FileStatus.hashed,
          FileStatus.discovered,
        }, limit: _queueLimit - q.length),
      );
    }
    final rec = await _services.store.recent({FileStatus.done}, _recentLimit);
    final dups = await _services.store.recent({
      FileStatus.duplicate,
    }, _recentLimit);
    final del = await _services.store.recent({
      FileStatus.deleted,
    }, _recentLimit);
    final cur = await _services.store.getKv(BackupEngine.currentKey);
    final scheduled = await _services.scheduler.isWaiting();
    final last = _parseLastRun(
      await _services.store.getKv(BackupEngine.lastRunKey),
    );
    final now = await _services.platform.conditions();
    final shared = await shareServices?.store.all() ?? const <ShareItem>[];
    if (_disposed) return;
    shares = shared.reversed.toList();
    settings = s;
    counts = c;
    queue = q;
    recent = rec;
    recentDuplicates = dups;
    recentDeleted = del;
    currentId = cur;
    lastRun = last;
    conditions = now;
    final pend = pending;
    state = !s.enabled
        ? UploadsState.off
        : running
        ? UploadsState.running
        : (last?.problem == RunProblem.noAccess ||
              last?.problem == RunProblem.noFilesAccess ||
              last?.problem == RunProblem.noDestination ||
              last?.problem == RunProblem.toSortClosed)
        ? UploadsState.problem
        : pend > 0
        ? (scheduled ? UploadsState.waiting : UploadsState.ready)
        : last == null
        ? UploadsState.waiting
        : UploadsState.idle;
    notifyListeners();
  }

  /// Registers what the selected folders hold, so the queue and the counts are known before the first run. Not while a
  /// run is going (it does the same), and not more than every 30 seconds unless the settings changed.
  Future<void> _scanIfNeeded(BackupSettings s, bool running) async {
    if (!s.enabled || running || _scanning) return;
    final key = jsonEncode(s.toJson());
    final now = _clock();
    if (key == _scannedFor &&
        now.difference(_scannedAt) < const Duration(seconds: 30)) {
      return;
    }
    _scanning = true;
    try {
      await BackupScanner(
        store: _services.store,
        media: _services.media,
        clock: _clock,
      ).scan(s);
      _scannedFor = key;
      _scannedAt = now;
    } finally {
      _scanning = false;
    }
  }

  static LastRun? _parseLastRun(String? raw) {
    if (raw == null) return null;
    try {
      final j = jsonDecode(raw) as Map<String, dynamic>;
      final p = j['problem'] as String?;
      return LastRun(
        at: DateTime.fromMillisecondsSinceEpoch(j['at'] as int),
        uploaded: j['uploaded'] as int,
        duplicates: j['duplicates'] as int,
        failed: j['failed'] as int,
        problem: p == null ? null : RunProblem.values.byName(p),
      );
    } catch (_) {
      return null;
    }
  }

  static const _fallbackTexts = BackupNotificationTexts(
    channelName: 'Backup',
    title: 'Backing up',
    text: '',
  );

  Future<void> backUpNow() async {
    await _services.scheduler.runNow(settings, texts ?? _fallbackTexts);
    await refresh();
  }

  Future<void> retryFailed() async {
    await _services.store.retryFailed();
    await backUpNow();
  }

  Future<void> retryShare(String id, BackupNotificationTexts texts) async {
    await shareServices?.retry(id, texts);
    await refresh();
  }

  Future<void> removeShare(String id) async {
    await shareServices?.remove(id);
    await refresh();
  }

  @override
  void dispose() {
    _disposed = true;
    _timer?.cancel();
    super.dispose();
  }
}
