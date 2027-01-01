import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../core/backup/backup_engine.dart';
import '../../core/backup/backup_models.dart';
import '../../core/backup/backup_services.dart';
import '../../core/backup/backup_worker.dart';
import '../../core/backup/file_folders.dart';
import '../../core/share/share_services.dart';
import '../../core/share/share_worker.dart';
import '../share/share_tiles.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'backup_settings_screen.dart';
import 'uploads_controller.dart';

/// The Uploads tab: what the backup is doing, the queue, and the way to its settings.
class UploadsPage extends StatefulWidget {
  const UploadsPage({
    super.key,
    required this.services,
    required this.deviceName,
    required this.active,
    this.shares,
  });

  final BackupServices services;
  final Future<String> Function() deviceName;
  final ShareServices? shares;

  /// Whether the tab is the one on screen: the page only polls then.
  final bool active;

  @override
  State<UploadsPage> createState() => _UploadsPageState();
}

class _UploadsPageState extends State<UploadsPage> with WidgetsBindingObserver {
  late final UploadsController _c = UploadsController(
    widget.services,
    shareServices: widget.shares,
  );

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _c.setActive(widget.active);
  }

  @override
  void didUpdateWidget(UploadsPage old) {
    super.didUpdateWidget(old);
    if (old.active != widget.active) _c.setActive(widget.active);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed && widget.active) _c.refresh();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _c.dispose();
    super.dispose();
  }

  Future<void> _openSettings() async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => BackupSettingsScreen(
          services: widget.services,
          deviceName: widget.deviceName,
        ),
      ),
    );
    _c.refresh();
  }

  String _stateText(AppLocalizations l10n) {
    final s = _c.settings;
    switch (_c.state) {
      case UploadsState.off:
        return l10n.uploadsStateOff;
      case UploadsState.running:
        return l10n.uploadsStateRunning;
      case UploadsState.idle:
        return _c.deletedOnInstance > 0
            ? l10n.uploadsStateIdleDeleted
            : l10n.uploadsStateIdle;
      case UploadsState.ready:
        return l10n.uploadsStateReady(_c.pending);
      case UploadsState.problem:
        return switch (_c.lastRun?.problem) {
          RunProblem.noAccess => l10n.uploadsProblemNoAccess,
          RunProblem.noFilesAccess => l10n.uploadsProblemNoFilesAccess,
          RunProblem.toSortClosed => l10n.uploadsProblemToSortClosed,
          _ => l10n.uploadsProblemNoDestination,
        };
      case UploadsState.waiting:
        if (_c.lastRun?.problem == RunProblem.offline) {
          return l10n.uploadsProblemOffline;
        }
        return switch (waitReason(
          s,
          _c.conditions,
          firstRun: _c.lastRun == null,
        )) {
          WaitReason.firstRun => l10n.uploadsStateFirstRun,
          WaitReason.network => l10n.uploadsStateWaiting,
          WaitReason.wifi => l10n.uploadsStateWaitingWifi,
          WaitReason.charger => l10n.uploadsStateWaitingCharging,
          WaitReason.wifiAndCharger => l10n.uploadsStateWaitingWifiCharging,
          WaitReason.retry => l10n.uploadsStateRetrying,
        };
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    _c.texts = notificationTexts(l10n);
    final scheme = Theme.of(context).colorScheme;
    return ListenableBuilder(
      listenable: _c,
      builder: (context, _) {
        final last = _c.lastRun;
        final problem =
            _c.state == UploadsState.problem ||
            _c.lastRun?.problem == RunProblem.offline;
        return ListView(
          padding: const EdgeInsets.all(EDriveTokens.space4),
          children: [
            Card(
              child: Padding(
                padding: const EdgeInsets.all(EDriveTokens.space4),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        if (_c.state == UploadsState.running)
                          const SizedBox(
                            width: 18,
                            height: 18,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        else
                          Icon(
                            _c.state == UploadsState.idle
                                ? Icons.cloud_done_outlined
                                : problem
                                ? Icons.error_outline
                                : Icons.cloud_upload_outlined,
                            size: 20,
                            color: problem ? scheme.error : scheme.primary,
                          ),
                        const SizedBox(width: EDriveTokens.space3),
                        Expanded(
                          child: Text(
                            _stateText(l10n),
                            key: const Key('uploads-state'),
                            style: Theme.of(context).textTheme.titleMedium,
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: EDriveTokens.space2),
                    Text(
                      l10n.uploadsSummary(
                        _c.uploaded,
                        _c.alreadyPresent,
                        _c.pending,
                        _c.failed,
                      ),
                      key: const Key('uploads-summary'),
                      style: TextStyle(color: scheme.onSurfaceVariant),
                    ),
                    if (_c.deletedOnInstance > 0)
                      Text(
                        l10n.uploadsDeletedCount(_c.deletedOnInstance),
                        key: const Key('uploads-deleted'),
                        style: TextStyle(color: scheme.onSurfaceVariant),
                      ),
                    Text(
                      last == null
                          ? l10n.uploadsNeverRun
                          : l10n.uploadsLastRun(
                              DateFormat.yMMMd(
                                Localizations.localeOf(context).toString(),
                              ).add_Hm().format(last.at),
                            ),
                      style: TextStyle(color: scheme.onSurfaceVariant),
                    ),
                    const SizedBox(height: EDriveTokens.space3),
                    Wrap(
                      spacing: EDriveTokens.space2,
                      runSpacing: EDriveTokens.space2,
                      children: [
                        FilledButton.icon(
                          key: const Key('back-up-now'),
                          onPressed: _c.settings.enabled ? _c.backUpNow : null,
                          icon: const Icon(Icons.backup_outlined),
                          label: Text(l10n.uploadsBackUpNow),
                        ),
                        OutlinedButton.icon(
                          key: const Key('open-backup-settings'),
                          onPressed: _openSettings,
                          icon: const Icon(Icons.tune),
                          label: Text(l10n.uploadsSettings),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
            if (_c.shares.isNotEmpty) ...[
              const SizedBox(height: EDriveTokens.space4),
              Text(
                l10n.uploadsShared,
                style: Theme.of(context).textTheme.titleSmall,
              ),
              for (final s in _c.shares)
                ShareTile(
                  key: Key('share-${s.id}'),
                  item: s,
                  onRetry: () =>
                      _c.retryShare(s.id, shareNotificationTexts(l10n)),
                  onRemove: () => _c.removeShare(s.id),
                ),
            ],
            const SizedBox(height: EDriveTokens.space4),
            Row(
              children: [
                Expanded(
                  child: Text(
                    l10n.uploadsQueue,
                    style: Theme.of(context).textTheme.titleSmall,
                  ),
                ),
                if (_c.failed > 0)
                  TextButton(
                    key: const Key('retry-failed'),
                    onPressed: _c.retryFailed,
                    child: Text(l10n.uploadsRetryFailed),
                  ),
              ],
            ),
            if (_c.queue.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 24),
                child: Center(
                  child: Text(
                    l10n.uploadsQueueEmpty,
                    style: TextStyle(color: scheme.onSurfaceVariant),
                  ),
                ),
              )
            else
              for (final e in _c.queue)
                _QueueTile(entry: e, preparing: e.assetId == _c.currentId),
            if (_c.recentDuplicates.isNotEmpty) ...[
              const SizedBox(height: EDriveTokens.space4),
              Text(
                l10n.uploadsAlreadyPresent,
                style: Theme.of(context).textTheme.titleSmall,
              ),
              for (final e in _c.recentDuplicates) _QueueTile(entry: e),
            ],
            if (_c.recentDeleted.isNotEmpty) ...[
              const SizedBox(height: EDriveTokens.space4),
              Text(
                l10n.uploadsDeletedSection,
                style: Theme.of(context).textTheme.titleSmall,
              ),
              for (final e in _c.recentDeleted) _QueueTile(entry: e),
            ],
            if (_c.recent.isNotEmpty) ...[
              const SizedBox(height: EDriveTokens.space4),
              Text(
                l10n.uploadsRecent,
                style: Theme.of(context).textTheme.titleSmall,
              ),
              for (final e in _c.recent) _QueueTile(entry: e),
            ],
          ],
        );
      },
    );
  }
}

class _QueueTile extends StatelessWidget {
  const _QueueTile({required this.entry, this.preparing = false});

  final BackupEntry entry;

  /// The engine is reading and hashing this file right now.
  final bool preparing;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    final failed = entry.status == FileStatus.failed;
    final uploading = entry.status == FileStatus.uploading && entry.size > 0;
    final fraction = uploading
        ? (entry.offset / entry.size).clamp(0.0, 1.0)
        : 0.0;
    final duplicate = entry.status == FileStatus.duplicate;
    final subtitle = switch (entry.status) {
      FileStatus.failed => l10n.uploadsFileFailed(entry.error ?? ''),
      FileStatus.uploading => l10n.uploadsFilePercent((fraction * 100).floor()),
      FileStatus.done => l10n.uploadsFileDone,
      FileStatus.duplicate => l10n.uploadsFileDuplicate,
      FileStatus.deleted => l10n.uploadsFileDeleted,
      FileStatus.hashed => l10n.uploadsFileHashing,
      FileStatus.queued => l10n.uploadsFileQueued,
      _ => preparing ? l10n.uploadsFilePreparing : l10n.uploadsFileWaiting,
    };
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: Icon(
        duplicate
            ? Icons.cloud_done_outlined
            : entry.status == FileStatus.deleted
            ? Icons.delete_outline
            : entry.isVideo
            ? Icons.videocam_outlined
            : isFileAsset(entry.assetId)
            ? Icons.insert_drive_file_outlined
            : Icons.image_outlined,
        color: failed ? scheme.error : scheme.onSurfaceVariant,
      ),
      title: Text(entry.title, maxLines: 1, overflow: TextOverflow.ellipsis),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            subtitle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: failed ? scheme.error : null),
          ),
          if (uploading || preparing)
            LinearProgressIndicator(
              value: uploading && fraction > 0 ? fraction : null,
            ),
        ],
      ),
    );
  }
}
