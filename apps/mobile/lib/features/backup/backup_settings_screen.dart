import 'package:flutter/material.dart';
import 'package:path/path.dart' as p;

import '../../core/backup/backup_remote.dart';
import '../../core/backup/backup_services.dart';
import '../../core/backup/backup_settings.dart';
import '../../core/backup/backup_worker.dart';
import '../../core/backup/file_folders.dart';
import '../../core/backup/media_source.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'backup_settings_controller.dart';
import 'folder_browser.dart';

/// Backup settings: master switch, folders (each with an optional destination of its own), conditions and the
/// battery warning.
class BackupSettingsScreen extends StatefulWidget {
  const BackupSettingsScreen({
    super.key,
    required this.services,
    required this.deviceName,
  });

  final BackupServices services;
  final Future<String> Function() deviceName;

  @override
  State<BackupSettingsScreen> createState() => _BackupSettingsScreenState();
}

class _BackupSettingsScreenState extends State<BackupSettingsScreen> {
  late final BackupSettingsController _c = BackupSettingsController(
    widget.services,
    deviceName: widget.deviceName,
  );

  @override
  void initState() {
    super.initState();
    _c.load();
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  Future<void> _pickDefaultSpace() async {
    final l10n = AppLocalizations.of(context);
    final choice = await showDialog<(RemoteSpace?,)>(
      context: context,
      builder: (context) => SimpleDialog(
        title: Text(l10n.backupDefaultSpace),
        children: [
          ListTile(
            key: const Key('default-to-sort'),
            contentPadding: const EdgeInsets.symmetric(horizontal: 24),
            enabled: _c.toSortReady ?? false,
            title: Text(l10n.collInbox),
            subtitle: Text(
              _c.toSortReady ?? false
                  ? l10n.backupToSortHint
                  : l10n.backupToSortOff,
            ),
            onTap: () => Navigator.pop(context, (null,)),
          ),
          for (final s in _c.spaces)
            ListTile(
              contentPadding: const EdgeInsets.symmetric(horizontal: 24),
              title: Text(s.name),
              onTap: () => Navigator.pop(context, (s,)),
            ),
        ],
      ),
    );
    if (choice == null) return;
    final (space,) = choice;
    await (space == null ? _c.setDefaultToSort() : _c.setDefaultSpace(space));
  }

  Future<void> _editDestination(String id, String name) async {
    final cur = _c.settings.buckets[id];
    final result = await showDialog<_DestinationResult>(
      context: context,
      builder: (context) => _DestinationDialog(
        folder: name,
        spaces: _c.spaces,
        offerToSort: (_c.toSortReady ?? false) || (cur?.toSort ?? false),
        toSort:
            _c.settings.destinationFor(id)?.isToSort ??
            _c.settings.defaultToSort,
        spaceId: cur?.spaceId ?? _c.settings.defaultSpaceId,
        path: cur?.path ?? _c.settings.defaultPathFor(name),
      ),
    );
    if (result == null) return;
    if (result.useDefault) {
      await _c.setBucketDestination(id);
    } else if (result.toSort) {
      await _c.setBucketToSort(id);
    } else {
      await _c.setBucketDestination(
        id,
        spaceId: result.spaceId,
        path: result.path,
      );
    }
  }

  Future<void> _addFileFolder() async {
    final l10n = AppLocalizations.of(context);
    if (!_c.filesAccess) {
      final go = await showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
          title: Text(l10n.backupFilesAccessTitle),
          content: Text(l10n.backupFilesAccessBody),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: Text(l10n.pairCancel),
            ),
            TextButton(
              key: const Key('files-access-continue'),
              onPressed: () => Navigator.pop(context, true),
              child: Text(l10n.backupOpenSettings),
            ),
          ],
        ),
      );
      if (go != true || !await _c.askFilesAccess()) return;
    }
    if (!mounted) return;
    final path = await Navigator.of(context).push<String>(
      MaterialPageRoute(
        builder: (_) => FolderBrowser(media: widget.services.media),
      ),
    );
    if (path == null) return;
    final other = await _c.addFileFolder(path);
    if (other == null || !mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(l10n.backupFolderOverlap(p.basename(path), other)),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    _c.texts = notificationTexts(l10n);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.backupTitle)),
      body: ListenableBuilder(
        listenable: _c,
        builder: (context, _) {
          if (_c.loading) {
            return const Center(child: CircularProgressIndicator());
          }
          return ListView(children: _children(context, l10n));
        },
      ),
    );
  }

  List<Widget> _children(BuildContext context, AppLocalizations l10n) {
    final scheme = Theme.of(context).colorScheme;
    final s = _c.settings;
    final header = Theme.of(
      context,
    ).textTheme.titleSmall?.copyWith(color: scheme.secondary);
    Widget section(String text) => Padding(
      padding: const EdgeInsets.fromLTRB(16, 20, 16, 4),
      child: Text(text, style: header),
    );
    Widget banner(
      String text, {
      Widget? action,
      IconData? icon,
      String? title,
    }) => Card(
      margin: const EdgeInsets.fromLTRB(16, 8, 16, 0),
      color: scheme.errorContainer,
      child: Padding(
        padding: const EdgeInsets.all(EDriveTokens.space4),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(
              icon ?? Icons.warning_amber_rounded,
              color: scheme.onErrorContainer,
            ),
            const SizedBox(width: EDriveTokens.space3),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (title case final title?)
                    Text(
                      title,
                      style: TextStyle(
                        fontWeight: FontWeight.w600,
                        color: scheme.onErrorContainer,
                      ),
                    ),
                  Text(text, style: TextStyle(color: scheme.onErrorContainer)),
                  ?action,
                ],
              ),
            ),
          ],
        ),
      ),
    );

    return [
      SwitchListTile(
        key: const Key('backup-enabled'),
        title: Text(l10n.backupSwitch),
        subtitle: Text(l10n.backupSwitchSubtitle),
        value: s.enabled,
        onChanged: _c.setEnabled,
      ),
      if (_c.permissionDenied ||
          (s.enabled &&
              _c.access == MediaAccess.none &&
              s.enabledBuckets.any((e) => !isFileFolder(e.key))))
        banner(
          l10n.backupPermissionDenied,
          icon: Icons.lock_outline,
          action: TextButton(
            onPressed: _c.openMediaSettings,
            child: Text(l10n.backupOpenSettings),
          ),
        ),
      if (_c.access == MediaAccess.limited)
        banner(
          l10n.backupLimitedAccess,
          icon: Icons.photo_library_outlined,
          action: TextButton(
            onPressed: _c.openMediaSettings,
            child: Text(l10n.backupOpenSettings),
          ),
        ),
      if (s.enabled && !_c.batteryUnrestricted)
        banner(
          l10n.backupBatteryWarningBody,
          title: l10n.backupBatteryWarningTitle,
          icon: Icons.battery_alert_outlined,
          action: TextButton(
            key: const Key('battery-allow'),
            onPressed: _c.requestBatteryExemption,
            child: Text(l10n.backupBatteryAllow),
          ),
        ),
      if (s.enabled && s.usesToSort && _c.toSortReady == false)
        banner(l10n.uploadsProblemToSortClosed, icon: Icons.inbox_outlined),
      section(l10n.backupDestinationSection),
      ListTile(
        key: const Key('default-space'),
        title: Text(l10n.backupDefaultSpace),
        subtitle: Text(
          _c.spacesFailed
              ? l10n.backupSpacesFailed
              : s.defaultToSort
              ? l10n.collInbox
              : _c.spaceName(s.defaultSpaceId) ?? l10n.backupChooseSpace,
        ),
        trailing: const Icon(Icons.chevron_right),
        onTap: _hasDestinations ? _pickDefaultSpace : null,
      ),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16),
        child: Text(
          s.defaultToSort
              ? l10n.backupToSortHint
              : l10n.backupDefaultPathHint(s.deviceName),
          style: TextStyle(color: scheme.onSurfaceVariant),
        ),
      ),
      section(l10n.backupFoldersSection),
      if (_c.buckets.isEmpty)
        Padding(
          padding: const EdgeInsets.all(16),
          child: Text(
            _c.access == MediaAccess.none
                ? l10n.backupFoldersNeedAccess
                : l10n.backupNoFolders,
            style: TextStyle(color: scheme.onSurfaceVariant),
          ),
        ),
      for (final b in _c.buckets) _bucketTile(l10n, b),
      section(l10n.backupFileFoldersSection),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16),
        child: Text(
          l10n.backupFileFoldersHint,
          style: TextStyle(color: scheme.onSurfaceVariant),
        ),
      ),
      if (!_c.filesAccess && s.fileFolders.any((e) => e.value.enabled))
        banner(
          l10n.uploadsProblemNoFilesAccess,
          icon: Icons.lock_outline,
          action: TextButton(
            key: const Key('files-access'),
            onPressed: _c.askFilesAccess,
            child: Text(l10n.backupOpenSettings),
          ),
        ),
      for (final e in s.fileFolders) _fileFolderTile(l10n, e.key, e.value),
      ListTile(
        key: const Key('add-file-folder'),
        leading: const Icon(Icons.create_new_folder_outlined),
        title: Text(l10n.backupAddFolder),
        onTap: _addFileFolder,
      ),
      section(l10n.backupConditionsSection),
      SwitchListTile(
        key: const Key('wifi-only'),
        title: Text(l10n.backupWifiOnly),
        subtitle: Text(l10n.backupWifiOnlySubtitle),
        value: s.wifiOnly,
        onChanged: _c.setWifiOnly,
      ),
      SwitchListTile(
        key: const Key('charging-only'),
        title: Text(l10n.backupChargingOnly),
        value: s.chargingOnly,
        onChanged: _c.setChargingOnly,
      ),
      SwitchListTile(
        key: const Key('include-videos'),
        title: Text(l10n.backupIncludeVideos),
        value: s.includeVideos,
        onChanged: _c.setIncludeVideos,
      ),
      const SizedBox(height: 24),
    ];
  }

  bool get _hasDestinations =>
      _c.spaces.isNotEmpty || (_c.toSortReady ?? false);

  Widget _fileFolderTile(AppLocalizations l10n, String id, BucketSetting cfg) {
    final dest = _c.settings.destinationFor(id);
    final target = dest == null
        ? l10n.backupChooseSpace
        : l10n.backupFileFolderTo(
            dest.isToSort
                ? l10n.collInbox
                : '${_c.spaceName(dest.spaceId) ?? ''}${dest.path}',
          );
    final where = p.relative(
      fileFolderPath(id),
      from: widget.services.media.storageRoot,
    );
    return SwitchListTile(
      key: Key('bucket-$id'),
      title: Text(cfg.name),
      subtitle: Text(where == cfg.name ? target : '$where\n$target'),
      secondary: PopupMenuButton<bool>(
        key: Key('folder-menu-$id'),
        onSelected: (edit) =>
            edit ? _editDestination(id, cfg.name) : _c.removeFileFolder(id),
        itemBuilder: (_) => [
          PopupMenuItem(
            value: true,
            enabled: _hasDestinations,
            child: Text(l10n.backupEditDestination),
          ),
          PopupMenuItem(value: false, child: Text(l10n.backupRemoveFolder)),
        ],
      ),
      value: cfg.enabled,
      onChanged: (v) => _c.setBucketEnabled(id, v),
    );
  }

  Widget _bucketTile(AppLocalizations l10n, MediaBucket b) {
    final s = _c.settings;
    final cfg = s.buckets[b.id];
    final dest = s.destinationFor(b.id);
    final String subtitle;
    if (dest == null) {
      subtitle = l10n.backupFolderNeedsSpace(b.count);
    } else if (dest.isToSort) {
      subtitle = l10n.backupFolderTo(b.count, l10n.collInbox);
    } else {
      final space = _c.spaceName(dest.spaceId) ?? '';
      subtitle = l10n.backupFolderTo(b.count, '$space${dest.path}');
    }
    return SwitchListTile(
      key: Key('bucket-${b.id}'),
      title: Text(b.name),
      subtitle: Text(subtitle),
      secondary: IconButton(
        key: Key('bucket-dest-${b.id}'),
        tooltip: l10n.backupEditDestination,
        icon: Icon(
          Icons.drive_file_move_outline,
          color: (cfg?.hasCustomDestination ?? false)
              ? Theme.of(context).colorScheme.primary
              : null,
        ),
        onPressed: _hasDestinations
            ? () => _editDestination(b.id, b.name)
            : null,
      ),
      value: cfg?.enabled ?? false,
      onChanged: (v) => _c.setBucketEnabled(b.id, v),
    );
  }
}

class _DestinationResult {
  const _DestinationResult.use(this.spaceId, this.path)
    : useDefault = false,
      toSort = false;
  const _DestinationResult.toSort()
    : spaceId = null,
      path = null,
      useDefault = false,
      toSort = true;
  const _DestinationResult.defaults()
    : spaceId = null,
      path = null,
      useDefault = true,
      toSort = false;

  final String? spaceId;
  final String? path;
  final bool useDefault;
  final bool toSort;
}

/// Space and folder of one phone folder's destination. Owns its text controller so it outlives the closing animation.
class _DestinationDialog extends StatefulWidget {
  const _DestinationDialog({
    required this.folder,
    required this.spaces,
    required this.offerToSort,
    required this.toSort,
    required this.spaceId,
    required this.path,
  });

  final String folder;
  final List<RemoteSpace> spaces;

  /// Whether "To sort" is in the list, and whether it is the current destination.
  final bool offerToSort;
  final bool toSort;
  final String? spaceId;
  final String path;

  @override
  State<_DestinationDialog> createState() => _DestinationDialogState();
}

class _DestinationDialogState extends State<_DestinationDialog> {
  /// "To sort" in the list of spaces (their ids are never empty).
  static const _toSortValue = '';

  late final TextEditingController _path = TextEditingController(
    text: widget.path,
  );
  late String? _spaceId = widget.toSort && widget.offerToSort
      ? _toSortValue
      : widget.spaces.any((s) => s.id == widget.spaceId)
      ? widget.spaceId
      : null;

  @override
  void dispose() {
    _path.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(l10n.backupDestinationDialogTitle(widget.folder)),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          DropdownButtonFormField<String>(
            key: const Key('destination-space'),
            initialValue: _spaceId,
            decoration: InputDecoration(
              labelText: l10n.backupDestinationSection,
            ),
            items: [
              if (widget.offerToSort)
                DropdownMenuItem(
                  value: _toSortValue,
                  child: Text(l10n.collInbox),
                ),
              for (final s in widget.spaces)
                DropdownMenuItem(value: s.id, child: Text(s.name)),
            ],
            onChanged: (v) => setState(() => _spaceId = v),
          ),
          const SizedBox(height: EDriveTokens.space3),
          if (_spaceId == _toSortValue)
            Text(l10n.backupToSortHint)
          else
            TextField(
              key: const Key('destination-path'),
              controller: _path,
              decoration: InputDecoration(
                labelText: l10n.backupDestinationPath,
              ),
            ),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context),
          child: Text(l10n.pairCancel),
        ),
        TextButton(
          key: const Key('destination-default'),
          onPressed: () =>
              Navigator.pop(context, const _DestinationResult.defaults()),
          child: Text(l10n.backupDestinationUseDefault),
        ),
        TextButton(
          key: const Key('destination-save'),
          onPressed: _spaceId == null
              ? null
              : () => Navigator.pop(
                  context,
                  _spaceId == _toSortValue
                      ? const _DestinationResult.toSort()
                      : _DestinationResult.use(_spaceId, _path.text),
                ),
          child: Text(l10n.backupSave),
        ),
      ],
    );
  }
}
