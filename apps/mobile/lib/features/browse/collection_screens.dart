import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import 'item_collection.dart';
import 'services.dart';
import 'thumbnail.dart';
import 'widgets.dart';

/// A screen around one fetched list: loading, error with retry, empty, pull to refresh.
class _ListScreen<T> extends StatefulWidget {
  const _ListScreen({
    super.key,
    required this.title,
    required this.fetch,
    required this.emptyText,
    required this.builder,
    this.actions = const [],
  });

  final String title;
  final Future<List<T>> Function() fetch;
  final String emptyText;
  final Widget Function(BuildContext, List<T>) builder;
  final List<Widget> actions;

  @override
  State<_ListScreen<T>> createState() => _ListScreenState<T>();
}

class _ListScreenState<T> extends State<_ListScreen<T>> {
  late final Loadable<List<T>> _data = Loadable(widget.fetch)..load();

  @override
  void dispose() {
    _data.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(widget.title), actions: widget.actions),
      body: ListenableBuilder(
        listenable: _data,
        builder: (context, _) {
          final items = _data.value;
          if (items == null && _data.error == null) {
            return const Center(child: CircularProgressIndicator());
          }
          return RefreshIndicator(
            onRefresh: _data.load,
            child: items == null
                ? ScrollableMessage(
                    child: ErrorNotice(
                      failure: _data.error!,
                      onRetry: _data.load,
                    ),
                  )
                : items.isEmpty
                ? ScrollableMessage(child: Text(widget.emptyText))
                : widget.builder(context, items),
          );
        },
      ),
    );
  }
}

class FavoritesScreen extends StatefulWidget {
  const FavoritesScreen({super.key, required this.services});

  final BrowseServices services;

  @override
  State<FavoritesScreen> createState() => _FavoritesScreenState();
}

class _FavoritesScreenState extends State<FavoritesScreen> {
  bool _grid = false;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return _ListScreen<FileItem>(
      title: l10n.collFavorites,
      fetch: widget.services.api.favorites,
      emptyText: l10n.emptyHere,
      actions: [
        LayoutToggle(grid: _grid, onChanged: (v) => setState(() => _grid = v)),
      ],
      builder: (context, items) => ItemCollection(
        services: widget.services,
        items: items,
        grid: _grid,
        showLocation: true,
      ),
    );
  }
}

class AlbumsScreen extends StatelessWidget {
  const AlbumsScreen({super.key, required this.services});

  final BrowseServices services;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return _ListScreen<AlbumInfo>(
      title: l10n.collAlbums,
      fetch: services.api.albums,
      emptyText: l10n.noAlbums,
      builder: (context, albums) => ListView.builder(
        physics: const AlwaysScrollableScrollPhysics(),
        itemCount: albums.length,
        itemBuilder: (context, i) {
          final a = albums[i];
          final cover = a.cover;
          return ListTile(
            key: ValueKey(a.id),
            leading: ClipRRect(
              borderRadius: BorderRadius.circular(10),
              child: SizedBox.square(
                dimension: 52,
                child: cover == null
                    ? const Icon(Icons.photo_album_outlined)
                    : Thumbnail(source: services.thumbnails, item: cover),
              ),
            ),
            title: Text(a.name),
            subtitle: Text(l10n.albumCount(a.count)),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => AlbumScreen(services: services, album: a),
              ),
            ),
          );
        },
      ),
    );
  }
}

class AlbumScreen extends StatelessWidget {
  const AlbumScreen({super.key, required this.services, required this.album});

  final BrowseServices services;
  final AlbumInfo album;

  @override
  Widget build(BuildContext context) => _ListScreen<FileItem>(
    title: album.name,
    fetch: () => services.api.album(album.id),
    emptyText: AppLocalizations.of(context).emptyHere,
    builder: (context, items) =>
        ItemCollection(services: services, items: items, grid: true),
  );
}

/// The public links of the owner, to look at: creating and revoking stay in the web interface.
class LinksScreen extends StatelessWidget {
  const LinksScreen({super.key, required this.services});

  final BrowseServices services;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return _ListScreen<LinkInfo>(
      title: l10n.collLinks,
      fetch: services.api.links,
      emptyText: l10n.noLinks,
      builder: (context, links) => ListView.builder(
        physics: const AlwaysScrollableScrollPhysics(),
        itemCount: links.length,
        itemBuilder: (context, i) {
          final link = links[i];
          final state = switch (link.state) {
            LinkState.active => l10n.linkActive,
            LinkState.expired => l10n.linkExpired,
            LinkState.revoked => l10n.linkRevoked,
            LinkState.exhausted => l10n.linkExhausted,
            LinkState.broken => l10n.linkBroken,
            LinkState.consumed => l10n.linkConsumed,
          };
          return ListTile(
            leading: Icon(
              link.isFolder
                  ? Icons.folder_outlined
                  : Icons.insert_drive_file_outlined,
            ),
            title: Text(
              link.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            subtitle: Text(
              '$state · ${l10n.linkExpires(DateFormat.yMMMd(l10n.localeName).format(link.expiresAt))}',
            ),
          );
        },
      ),
    );
  }
}
