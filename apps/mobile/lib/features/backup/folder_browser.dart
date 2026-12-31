import 'package:flutter/material.dart';
import 'package:path/path.dart' as p;

import '../../core/backup/media_source.dart';
import '../../l10n/gen/app_localizations.dart';

/// Lets the user pick a folder of the phone's storage. Pops with its path.
class FolderBrowser extends StatefulWidget {
  const FolderBrowser({super.key, required this.media});

  final MediaSource media;

  @override
  State<FolderBrowser> createState() => _FolderBrowserState();
}

class _FolderBrowserState extends State<FolderBrowser> {
  late String _path = widget.media.storageRoot;
  List<String>? _folders;
  List<String> _suggestions = const [];

  bool get _atRoot => p.equals(_path, widget.media.storageRoot);

  @override
  void initState() {
    super.initState();
    _open(_path);
    widget.media.suggestedFolders().then((s) {
      if (mounted) setState(() => _suggestions = s);
    });
  }

  Future<void> _open(String path) async {
    setState(() {
      _path = path;
      _folders = null;
    });
    final list = await widget.media.folders(path);
    if (mounted && _path == path) setState(() => _folders = list);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final folders = _folders;
    Widget tile(String path, {String? subtitle, IconData? icon}) => ListTile(
      key: Key('folder-${p.basename(path)}'),
      leading: Icon(icon ?? Icons.folder_outlined),
      title: Text(p.basename(path)),
      subtitle: subtitle == null ? null : Text(subtitle),
      trailing: const Icon(Icons.chevron_right),
      onTap: () => _open(path),
    );
    return PopScope(
      canPop: _atRoot,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _open(p.dirname(_path));
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(_atRoot ? l10n.backupPhoneStorage : p.basename(_path)),
        ),
        body: folders == null
            ? const Center(child: CircularProgressIndicator())
            : ListView(
                children: [
                  if (_atRoot)
                    for (final s in _suggestions)
                      tile(
                        s,
                        subtitle: p.relative(s, from: widget.media.storageRoot),
                        icon: Icons.star_outline,
                      ),
                  for (final f in folders) tile(f),
                  if (folders.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(16),
                      child: Text(l10n.backupNoSubfolders),
                    ),
                ],
              ),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: FilledButton(
              key: const Key('choose-folder'),
              // The whole storage is not a choice: it holds the pictures too, and far more than anyone means.
              onPressed: _atRoot ? null : () => Navigator.pop(context, _path),
              child: Text(l10n.shareChooseFolder),
            ),
          ),
        ),
      ),
    );
  }
}
