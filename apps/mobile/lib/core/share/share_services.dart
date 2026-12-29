import 'dart:convert';
import 'dart:io';

import '../backup/backup_remote.dart';
import '../backup/backup_scheduler.dart';
import '../backup/backup_settings.dart';
import '../library/library_api.dart';
import 'share_engine.dart';
import 'share_models.dart';
import 'share_platform.dart';
import 'share_scheduler.dart';
import 'share_store.dart';

/// Everything sharing to the app needs, injected so tests can replace the phone and the server.
class ShareServices {
  ShareServices({
    required this.store,
    required this.platform,
    required this.scheduler,
    required this.backupSettings,
    required this.remote,
    required this.library,
    this.clock = DateTime.now,
  });

  final ShareStore store;
  final SharePlatform platform;
  final ShareScheduler scheduler;

  /// Read only, for the default space.
  final BackupSettingsStore backupSettings;

  /// The authenticated server calls, or null when the phone is not paired.
  final BackupRemote? Function() remote;
  final LibraryApi? Function() library;
  final DateTime Function() clock;

  static const _destinationKey = 'destination';
  static const inboxKey = 'inbox_enabled';

  /// The destination the user last chose, or null to let the app choose.
  Future<ShareDestination?> rememberedDestination() async {
    final raw = await store.getKv(_destinationKey);
    if (raw == null) return null;
    try {
      return ShareDestination.fromJson(
        (jsonDecode(raw) as Map).cast<String, dynamic>(),
      );
    } catch (_) {
      return null;
    }
  }

  Future<void> remember(ShareDestination? destination) => store.setKv(
    _destinationKey,
    destination == null ? null : jsonEncode(destination.toJson()),
  );

  /// Whether the receiving folder takes uploads: asked to the instance, else what it said last time, else unknown.
  Future<bool?> inboxAvailable() async {
    try {
      final state = await library()?.receiving();
      if (state != null) {
        final ok = state.enabled && !state.blocked;
        await store.setKv(inboxKey, '$ok');
        return ok;
      }
    } catch (_) {
      // Offline: fall back to the last answer.
    }
    final last = await store.getKv(inboxKey);
    return last == null ? null : last == 'true';
  }

  /// Puts copied files in the queue and asks for a run.
  Future<void> enqueue(
    List<ShareItem> items,
    BackupNotificationTexts texts,
  ) async {
    await store.addAll(items);
    await schedule(texts);
  }

  Future<void> schedule(BackupNotificationTexts texts) async => scheduler
      .enqueue(texts, running: await ShareEngine.isRunning(store, clock()));

  Future<void> retry(String id, BackupNotificationTexts texts) async {
    final item = await store.item(id);
    if (item == null || item.status != ShareStatus.failed) return;
    await store.update(
      item.copyWith(
        status: ShareStatus.waiting,
        clearUpload: true,
        updatedAt: clock().millisecondsSinceEpoch,
      ),
    );
    await schedule(texts);
  }

  /// Cancels or dismisses one file. A run working on it stops at its next chunk.
  Future<void> remove(String id) async {
    final item = await store.item(id);
    if (item == null) return;
    await store.remove(id);
    await deleteCopy(item.path);
  }

  /// At app start, before any new copy: deletes the copies no item needs (a crash in the middle of a share).
  Future<void> purgeOrphans() async {
    final dir = await platform.directory();
    if (!dir.existsSync()) return;
    final needed = {
      for (final i in await store.all())
        if (i.isOpen) _name(i.path),
    };
    // Synchronous: a handful of files, listed once at start.
    for (final f in dir.listSync()) {
      if (f is File && !needed.contains(_name(f.path))) {
        await deleteCopy(f.path);
      }
    }
  }

  static String _name(String path) => path.split(RegExp(r'[\\/]')).last;

  /// At app start: files still waiting get a run (the schedule may have been lost).
  Future<void> resume(BackupNotificationTexts texts) async {
    if ((await store.all()).any((i) => i.isPending)) await schedule(texts);
  }

  /// The phone was unpaired or revoked: stop and forget everything.
  Future<void> reset() async {
    await scheduler.cancel();
    await store.clear();
    await purgeOrphans();
  }
}
