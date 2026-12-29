import 'dart:math';

import 'package:flutter/foundation.dart';

import '../../core/backup/backup_remote.dart';
import '../../core/backup/backup_scheduler.dart';
import '../../core/share/share_destination.dart';
import '../../core/share/share_engine.dart';
import '../../core/share/share_models.dart';
import '../../core/share/share_platform.dart';
import '../../core/share/share_services.dart';

enum ShareError { noSpace, unreadable, unexpected }

/// Kept free on top of the files themselves.
const spaceMargin = 50 * 1024 * 1024;

/// The confirmation screen: chooses the destination, then copies the files into the app and queues them.
class ShareController extends ChangeNotifier {
  ShareController(this.services, this.share);

  final ShareServices services;
  final IncomingShare share;

  ShareDestination? destination;

  /// Writable spaces, when the instance answered.
  List<RemoteSpace>? spaces;
  bool? inbox;

  /// Still looking for the destination.
  bool resolving = true;
  bool sending = false;

  /// Number of the file being copied, from 1.
  int copying = 0;
  ShareError? error;
  bool _cancelled = false;
  bool _picked = false;
  bool _disposed = false;

  List<IncomingFile> get files => share.files;

  /// Null when one of the sizes is unknown.
  int? get totalSize => files.any((f) => f.size == null)
      ? null
      : files.fold<int>(0, (a, f) => a + f.size!);

  bool get canSend =>
      files.isNotEmpty && destination != null && !resolving && !sending;

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  Future<void> load() async {
    try {
      final remembered = await services.rememberedDestination();
      try {
        final list = await services.remote()?.spaces();
        spaces = list?.where((s) => s.writable).toList();
      } catch (_) {
        // Offline: the upload runs when the network is back.
      }
      inbox = await services.inboxAvailable();
      final settings = await services.backupSettings.load();
      if (!_picked) {
        destination = chooseDestination(
          remembered: remembered,
          inbox: inbox,
          spaces: spaces,
          defaultSpaceId: settings.defaultSpaceId,
          defaultSpaceName: settings.defaultSpaceName,
        );
      }
    } catch (_) {
      error = ShareError.unexpected;
    }
    resolving = false;
    _notify();
  }

  Future<void> pick(ShareDestination choice) async {
    _picked = true;
    destination = choice;
    _notify();
    await services.remember(choice);
  }

  /// Copies the files (the access to them ends with the share) and queues them. False when it did not happen.
  Future<bool> send(BackupNotificationTexts texts) async {
    final dest = destination;
    if (!canSend || dest == null) return false;
    sending = true;
    _cancelled = false;
    error = null;
    copying = 0;
    _notify();

    final items = <ShareItem>[];
    var queued = false;
    try {
      final needed = files.fold<int>(0, (a, f) => a + (f.size ?? 0));
      if (await services.platform.freeSpace() < needed + spaceMargin) {
        throw const CopyException(CopyFailure.noSpace);
      }
      final dir = await services.platform.directory();
      final now = services.clock().millisecondsSinceEpoch;
      final random = Random().nextInt(1 << 32).toRadixString(16);
      for (final (i, f) in files.indexed) {
        if (_cancelled) throw const CopyException(CopyFailure.cancelled);
        copying = i + 1;
        _notify();
        final id = '$now-$random-${i.toString().padLeft(5, '0')}';
        final size = await services.platform.copy(f.uri, id);
        items.add(
          ShareItem(
            id: id,
            name: f.name,
            size: size,
            path: '${dir.path}/$id',
            destination: dest,
            createdAt: now,
            mime: f.mime,
            updatedAt: now,
          ),
        );
      }
      if (_cancelled) throw const CopyException(CopyFailure.cancelled);
      await services.enqueue(items, texts);
      queued = true;
    } on CopyException catch (e) {
      error = switch (e.failure) {
        CopyFailure.noSpace => ShareError.noSpace,
        CopyFailure.unreadable => ShareError.unreadable,
        CopyFailure.cancelled => null,
      };
    } catch (_) {
      error = ShareError.unexpected;
      // Already in the queue (only the scheduling failed): the next start runs it.
      queued =
          items.isNotEmpty && await services.store.item(items.first.id) != null;
    }
    if (!queued) {
      for (final i in items) {
        await deleteCopy(i.path);
      }
    }
    sending = false;
    _notify();
    return queued;
  }

  Future<void> cancel() async {
    _cancelled = true;
    if (sending) await services.platform.cancelCopy();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
