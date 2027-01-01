import 'package:flutter/material.dart';

import '../../core/backup/backup_remote.dart';
import '../../core/backup/backup_settings.dart';
import '../../core/library/models.dart';
import '../../core/share/share_models.dart';
import '../../core/share/share_services.dart';
import '../../l10n/gen/app_localizations.dart';

String destinationLabel(AppLocalizations l10n, ShareDestination d) {
  if (d.isInbox) return l10n.collInbox;
  final path = d.path == '/' ? '' : d.path!;
  return '${d.spaceName ?? l10n.backupDestinationSpace}$path';
}

/// What the picker answers: a destination, or "let the app choose" ([destination] null).
class DestinationChoice {
  const DestinationChoice(this.destination);

  final ShareDestination? destination;
}

/// A folder of a writable space; for shared files, "To sort" too.
class DestinationPicker extends StatefulWidget {
  /// Where shared files go.
  DestinationPicker({
    super.key,
    required ShareServices services,
    this.offerAutomatic = false,
  }) : spaces = (() async =>
           await services.remote()?.spaces() ?? const <RemoteSpace>[]),
       folders = ((space, path) => services.library()!.folder(space, path)),
       inbox = services.inboxAvailable,
       excludes = null;

  /// A folder, without the ones [excludes] refuses.
  const DestinationPicker.folders({
    super.key,
    required this.spaces,
    required this.folders,
    this.excludes,
  }) : inbox = null,
       offerAutomatic = false;

  final Future<List<RemoteSpace>> Function() spaces;
  final Future<List<FileItem>> Function(String spaceId, String path) folders;

  /// Whether "To sort" is offered.
  final Future<bool?> Function()? inbox;
  final bool Function(String spaceId, String path)? excludes;

  /// Offers to forget the choice (the Account tab).
  final bool offerAutomatic;

  @override
  State<DestinationPicker> createState() => _DestinationPickerState();
}

class _DestinationPickerState extends State<DestinationPicker> {
  List<RemoteSpace>? _spaces;
  bool _inbox = false;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _failed = false);
    try {
      final inbox = await widget.inbox?.call() ?? false;
      final list = await widget.spaces();
      if (!mounted) return;
      setState(() {
        _inbox = inbox;
        _spaces = [
          for (final s in list)
            if (s.writable && !(widget.excludes?.call(s.id, '/') ?? false)) s,
        ];
      });
    } catch (_) {
      if (mounted) setState(() => _failed = true);
    }
  }

  Future<void> _openSpace(RemoteSpace space) async {
    final chosen = await Navigator.of(context).push<ShareDestination>(
      MaterialPageRoute(
        builder: (_) => _FolderPicker(
          space: space,
          folders: widget.folders,
          excludes: widget.excludes,
        ),
      ),
    );
    if (chosen != null && mounted) {
      Navigator.of(context).pop(DestinationChoice(chosen));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final spaces = _spaces;
    return Scaffold(
      appBar: AppBar(title: Text(l10n.shareDestination)),
      body: _failed
          ? _Failed(onRetry: _load)
          : spaces == null
          ? const Center(child: CircularProgressIndicator())
          : ListView(
              children: [
                if (widget.offerAutomatic)
                  ListTile(
                    key: const Key('destination-automatic'),
                    leading: const Icon(Icons.auto_awesome_outlined),
                    title: Text(l10n.shareAutomatic),
                    subtitle: Text(l10n.shareAutomaticHint),
                    onTap: () => Navigator.of(
                      context,
                    ).pop(const DestinationChoice(null)),
                  ),
                if (_inbox)
                  ListTile(
                    key: const Key('destination-inbox'),
                    leading: const Icon(Icons.inbox_outlined),
                    title: Text(l10n.collInbox),
                    onTap: () => Navigator.of(
                      context,
                    ).pop(const DestinationChoice(ShareDestination.inbox())),
                  ),
                for (final s in spaces)
                  ListTile(
                    key: Key('destination-space-${s.id}'),
                    leading: const Icon(Icons.dns_outlined),
                    title: Text(s.name),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => _openSpace(s),
                  ),
                if (spaces.isEmpty && !_inbox)
                  Padding(
                    padding: const EdgeInsets.all(16),
                    child: Text(l10n.homeNoSpaces),
                  ),
              ],
            ),
    );
  }
}

class _Failed extends StatelessWidget {
  const _Failed({required this.onRetry});

  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(l10n.errorOffline, textAlign: TextAlign.center),
          TextButton(onPressed: onRetry, child: Text(l10n.retry)),
        ],
      ),
    );
  }
}

/// The folders of one space; "Choose this folder" answers the one on screen.
class _FolderPicker extends StatefulWidget {
  const _FolderPicker({
    required this.space,
    required this.folders,
    this.excludes,
  });

  final RemoteSpace space;
  final Future<List<FileItem>> Function(String spaceId, String path) folders;
  final bool Function(String spaceId, String path)? excludes;

  @override
  State<_FolderPicker> createState() => _FolderPickerState();
}

class _FolderPickerState extends State<_FolderPicker> {
  String _path = '/';
  List<FileItem>? _folders;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    _open('/');
  }

  Future<void> _open(String path) async {
    setState(() {
      _path = path;
      _folders = null;
      _failed = false;
    });
    try {
      final items = await widget.folders(widget.space.id, path);
      if (!mounted || _path != path) return;
      setState(
        () => _folders = [
          for (final i in items)
            if (i.isFolder &&
                !(widget.excludes?.call(widget.space.id, i.path) ?? false))
              i,
        ],
      );
    } catch (_) {
      if (mounted && _path == path) setState(() => _failed = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final folders = _folders;
    return PopScope(
      canPop: _path == '/',
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _open(FileItem.parentOf(_path));
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(
            _path == '/' ? widget.space.name : normalizeFolderPath(_path),
            overflow: TextOverflow.ellipsis,
          ),
        ),
        body: _failed
            ? _Failed(onRetry: () => _open(_path))
            : folders == null
            ? const Center(child: CircularProgressIndicator())
            : ListView.builder(
                itemCount: folders.length,
                itemBuilder: (context, i) => ListTile(
                  leading: const Icon(Icons.folder_outlined),
                  title: Text(folders[i].name),
                  onTap: () => _open(folders[i].path),
                ),
              ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: FilledButton(
              key: const Key('choose-folder'),
              onPressed: () => Navigator.of(context).pop(
                ShareDestination.folder(
                  widget.space.id,
                  widget.space.name,
                  _path,
                ),
              ),
              child: Text(l10n.shareChooseFolder),
            ),
          ),
        ),
      ),
    );
  }
}
