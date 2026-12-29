import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'item_collection.dart';
import 'services.dart';
import 'widgets.dart';

/// The folders of a space. One screen: back goes up the tree until the folder it was opened on, then leaves.
class FolderScreen extends StatefulWidget {
  const FolderScreen({
    super.key,
    required this.services,
    required this.spaceId,
    required this.spaceName,
    required this.path,
  });

  final BrowseServices services;
  final String spaceId;
  final String spaceName;
  final String path;

  @override
  State<FolderScreen> createState() => _FolderScreenState();
}

class _FolderScreenState extends State<FolderScreen> {
  late String _path = widget.path;
  final Map<String, Loadable<List<FileItem>>> _listings = {};
  bool _grid = false;

  Loadable<List<FileItem>> _listing(String path) =>
      _listings.putIfAbsent(path, () {
        final l = Loadable(() async {
          final items = await widget.services.api.folder(widget.spaceId, path);
          // Folders first; the server's order (by name) inside each group.
          return [
            ...items.where((i) => i.isFolder),
            ...items.where((i) => !i.isFolder),
          ];
        });
        l.load();
        return l;
      });

  void _enter(String path) => setState(() => _path = path);

  bool get _canGoUp =>
      _path != widget.path &&
      (widget.path == '/' || _path.startsWith('${widget.path}/'));

  @override
  void dispose() {
    for (final l in _listings.values) {
      l.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final listing = _listing(_path);
    final title = _path == '/'
        ? widget.spaceName
        : _path.substring(_path.lastIndexOf('/') + 1);
    return PopScope(
      canPop: !_canGoUp,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) setState(() => _path = FileItem.parentOf(_path));
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(title, overflow: TextOverflow.ellipsis),
          actions: [
            LayoutToggle(
              grid: _grid,
              onChanged: (v) => setState(() => _grid = v),
            ),
          ],
        ),
        body: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _PathHeader(
              spaceName: widget.spaceName,
              path: _path,
              onTap: (p) => setState(() => _path = p),
            ),
            Expanded(
              child: ListenableBuilder(
                listenable: listing,
                builder: (context, _) {
                  final items = listing.value;
                  if (items == null && listing.error == null) {
                    return const Center(child: CircularProgressIndicator());
                  }
                  return RefreshIndicator(
                    onRefresh: listing.load,
                    child: items == null
                        ? ScrollableMessage(
                            child: ErrorNotice(
                              failure: listing.error!,
                              onRetry: listing.load,
                            ),
                          )
                        : items.isEmpty
                        ? ScrollableMessage(child: Text(l10n.emptyHere))
                        : _FolderItems(
                            key: ValueKey(_path),
                            screen: this,
                            items: items,
                          ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// A folder tapped here opens in place; files behave as everywhere.
class _FolderItems extends StatelessWidget {
  const _FolderItems({super.key, required this.screen, required this.items});

  final _FolderScreenState screen;
  final List<FileItem> items;

  @override
  Widget build(BuildContext context) => ItemCollection(
    services: screen.widget.services,
    items: items,
    grid: screen._grid,
    onFolder: (f) => screen._enter(f.path),
  );
}

/// Where we are: the space, then each folder, the last one first in view.
class _PathHeader extends StatelessWidget {
  const _PathHeader({
    required this.spaceName,
    required this.path,
    required this.onTap,
  });

  final String spaceName;
  final String path;
  final ValueChanged<String> onTap;

  @override
  Widget build(BuildContext context) {
    final segments = path.split('/').where((s) => s.isNotEmpty).toList();
    final crumbs = [
      (spaceName, '/'),
      for (var i = 0; i < segments.length; i++)
        (segments[i], '/${segments.take(i + 1).join('/')}'),
    ];
    // Short paths start on the left; long ones open scrolled to the current folder.
    return Align(
      alignment: AlignmentDirectional.centerStart,
      child: SingleChildScrollView(
        key: const Key('path-header'),
        scrollDirection: Axis.horizontal,
        reverse: true,
        padding: const EdgeInsets.symmetric(horizontal: EDriveTokens.space2),
        child: Row(
          children: [
            for (final (i, (label, target)) in crumbs.indexed) ...[
              if (i > 0) const Icon(Icons.chevron_right, size: 16),
              TextButton(
                onPressed: target == path ? null : () => onTap(target),
                child: Text(label),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
