import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../core/update/update_controller.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../update/update_panel.dart';
import 'category_screen.dart';
import 'collection_screens.dart';
import 'format.dart';
import 'open.dart';
import 'search_screen.dart';
import 'services.dart';
import 'thumbnail.dart';
import 'widgets.dart';

/// Spaces and, for those that answer, what each holds.
class _Spaces {
  const _Spaces(this.spaces, this.usage);

  final List<SpaceInfo> spaces;
  final Map<String, ({int files, int bytes})> usage;
}

/// Home: search, recent folders, categories, collections and spaces. Each section loads and fails on its own.
class HomePage extends StatefulWidget {
  const HomePage({super.key, required this.services, this.updates});

  final BrowseServices services;

  /// For the banner announcing a newer app.
  final UpdateController? updates;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  late final Loadable<List<RecentFolder>> _recent = Loadable(
    widget.services.api.recent,
  );
  late final Loadable<Map<Category, CategoryTotal>> _totals = Loadable(
    widget.services.api.categoryTotals,
  );
  late final Loadable<_Spaces> _spaces = Loadable(_fetchSpaces);
  late final Loadable<ReceivingState> _receiving = Loadable(
    widget.services.api.receiving,
  );

  Future<_Spaces> _fetchSpaces() async {
    final api = widget.services.api;
    final spaces = await api.spaces();
    final usage = <String, ({int files, int bytes})>{};
    await Future.wait([
      for (final s in spaces)
        if (s.state == SpaceState.active)
          () async {
            try {
              final totals = await api.categoryTotals(space: s.id);
              usage[s.id] = (
                files: totals.values.fold(0, (n, t) => n + t.count),
                bytes: totals.values.fold(0, (n, t) => n + t.bytes),
              );
            } catch (_) {
              // The space is shown without its figures.
            }
          }(),
    ]);
    return _Spaces(spaces, usage);
  }

  Future<void> _load() => Future.wait([
    _recent.load(),
    _totals.load(),
    _spaces.load(),
    _receiving.load(),
  ]);

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _recent.dispose();
    _totals.dispose();
    _spaces.dispose();
    _receiving.dispose();
    super.dispose();
  }

  void _push(Widget screen) => Navigator.of(
    context,
  ).push(MaterialPageRoute<void>(builder: (_) => screen));

  /// "To sort" can be emptied from there: the figures are read again on the way back.
  Future<void> _openInbox(String title) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => CategoryScreen(
          services: widget.services,
          title: title,
          inboxOnly: true,
        ),
      ),
    );
    if (mounted) await _load();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final services = widget.services;
    return Scaffold(
      body: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          key: const Key('home'),
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.only(bottom: EDriveTokens.space5),
          children: [
            Padding(
              padding: const EdgeInsets.all(EDriveTokens.space4),
              child: _SearchButton(
                label: l10n.searchHint,
                onTap: () => _push(SearchScreen(services: services)),
              ),
            ),
            if (widget.updates case final updates?)
              _UpdateBanner(updates: updates),
            _SectionTitle(
              l10n.homeRecent,
              action: TextButton(
                key: const Key('see-all'),
                onPressed: () => _push(
                  CategoryScreen(services: services, title: l10n.homeRecent),
                ),
                child: Text(l10n.seeAll),
              ),
            ),
            _Section(data: _recent, builder: _recents),
            _SectionTitle(l10n.homeCategories),
            _Section(data: _totals, builder: _categories),
            _SectionTitle(l10n.homeCollections),
            ListenableBuilder(
              listenable: _receiving,
              builder: (context, _) => _collections(l10n),
            ),
            _SectionTitle(l10n.homeSpaces),
            _Section(data: _spaces, builder: _spaceList),
          ],
        ),
      ),
    );
  }

  Widget _recents(BuildContext context, List<RecentFolder> folders) {
    final l10n = AppLocalizations.of(context);
    if (folders.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 20),
        child: Text(l10n.homeRecentEmpty),
      );
    }
    final scaler = MediaQuery.textScalerOf(context);
    return SizedBox(
      height: 128 + 16 + scaler.scale(40),
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 20),
        itemCount: folders.length,
        separatorBuilder: (_, _) => const SizedBox(width: EDriveTokens.space3),
        itemBuilder: (context, i) => _Mosaic(
          services: widget.services,
          folder: folders[i],
          onTap: () => openFolder(
            context,
            widget.services,
            spaceId: folders[i].spaceId,
            spaceName: folders[i].spaceName,
            path: folders[i].path,
          ),
        ),
      ),
    );
  }

  Widget _categories(
    BuildContext context,
    Map<Category, CategoryTotal> totals,
  ) {
    final l10n = AppLocalizations.of(context);
    return _TwoColumns([
      for (final c in Category.values)
        _Card(
          key: Key('category-${c.name}'),
          icon: categoryIcon(c),
          title: categoryName(l10n, c),
          subtitle: formatBytes(l10n, totals[c]?.bytes ?? 0),
          onTap: () => _push(
            CategoryScreen(
              services: widget.services,
              title: categoryName(l10n, c),
              category: c,
            ),
          ),
        ),
    ]);
  }

  Widget _collections(AppLocalizations l10n) {
    final services = widget.services;
    final inbox = _receiving.value;
    return _TwoColumns([
      _Card(
        key: const Key('favorites'),
        icon: Icons.star_outline,
        title: l10n.collFavorites,
        onTap: () => _push(FavoritesScreen(services: services)),
      ),
      if (inbox != null && inbox.enabled)
        _Card(
          key: const Key('inbox'),
          icon: Icons.inbox_outlined,
          title: l10n.collInbox,
          badge: inbox.pending > 0 ? inbox.pending : null,
          onTap: () => _openInbox(l10n.collInbox),
        ),
      _Card(
        key: const Key('albums'),
        icon: Icons.photo_album_outlined,
        title: l10n.collAlbums,
        onTap: () => _push(AlbumsScreen(services: services)),
      ),
      _Card(
        key: const Key('links'),
        icon: Icons.link,
        title: l10n.collLinks,
        onTap: () => _push(LinksScreen(services: services)),
      ),
    ]);
  }

  Widget _spaceList(BuildContext context, _Spaces data) {
    final l10n = AppLocalizations.of(context);
    if (data.spaces.isEmpty) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 20),
        child: Text(l10n.homeNoSpaces),
      );
    }
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: EDriveTokens.space4),
      child: Column(
        children: [
          for (final s in data.spaces)
            Padding(
              padding: const EdgeInsets.only(bottom: EDriveTokens.space2),
              child: _Card(
                key: Key('space-${s.id}'),
                icon: s.state == SpaceState.active
                    ? Icons.dns_outlined
                    : Icons.cloud_off_outlined,
                title: s.name,
                subtitle: switch (s.state) {
                  SpaceState.offline => l10n.spaceOffline,
                  SpaceState.suspended => l10n.spaceSuspended,
                  SpaceState.active => switch (data.usage[s.id]) {
                    final u? => l10n.spaceUsage(
                      u.files,
                      formatBytes(l10n, u.bytes),
                    ),
                    null => null,
                  },
                },
                footer: switch (s.capacity) {
                  final c? when s.state == SpaceState.active => _Capacity(c),
                  _ => null,
                },
                onTap: () => openFolder(
                  context,
                  widget.services,
                  spaceId: s.id,
                  spaceName: s.name,
                  path: '/',
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// A newer app is on the instance. Closing it is remembered for that version.
class _UpdateBanner extends StatelessWidget {
  const _UpdateBanner({required this.updates});

  final UpdateController updates;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: updates,
    builder: (context, _) {
      final version = updates.newVersion;
      if (version == null || !updates.bannerVisible) {
        return const SizedBox.shrink();
      }
      final l10n = AppLocalizations.of(context);
      final scheme = Theme.of(context).colorScheme;
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: EDriveTokens.space4),
        child: Material(
          key: const Key('update-banner'),
          color: scheme.primaryContainer,
          borderRadius: BorderRadius.circular(EDriveTokens.radiusLg),
          clipBehavior: Clip.antiAlias,
          child: ListTile(
            leading: Icon(
              Icons.system_update,
              color: scheme.onPrimaryContainer,
            ),
            title: Text(
              l10n.updateTo(version),
              style: TextStyle(color: scheme.onPrimaryContainer),
            ),
            onTap: () => UpdateScreen.open(context, updates),
            trailing: IconButton(
              key: const Key('update-dismiss'),
              tooltip: l10n.dismiss,
              color: scheme.onPrimaryContainer,
              icon: const Icon(Icons.close),
              onPressed: updates.dismissBanner,
            ),
          ),
        ),
      );
    },
  );
}

class _Capacity extends StatelessWidget {
  const _Capacity(this.capacity);

  final SpaceCapacity capacity;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: EDriveTokens.space1),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          LinearProgressIndicator(
            value: capacity.usedFraction,
            minHeight: 4,
            borderRadius: BorderRadius.circular(EDriveTokens.radiusPill),
            backgroundColor: theme.colorScheme.surfaceContainerHigh,
          ),
          const SizedBox(height: EDriveTokens.space1),
          Text(
            l10n.spaceFree(
              formatBytes(l10n, capacity.freeBytes),
              formatBytes(l10n, capacity.totalBytes),
            ),
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

/// Spinner until the first answer, then the content; a failure shows in place, above what was there before.
class _Section<T> extends StatelessWidget {
  const _Section({required this.data, required this.builder});

  final Loadable<T> data;
  final Widget Function(BuildContext, T) builder;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: data,
    builder: (context, _) {
      final value = data.value;
      final error = data.error;
      if (value == null && error == null) {
        return const Padding(
          padding: EdgeInsets.all(EDriveTokens.space4),
          child: Center(child: CircularProgressIndicator()),
        );
      }
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (error != null) ErrorNotice(failure: error, onRetry: data.load),
          if (value != null) builder(context, value),
        ],
      );
    },
  );
}

class _SearchButton extends StatelessWidget {
  const _SearchButton({required this.label, required this.onTap});

  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Material(
      color: scheme.surface,
      shape: const StadiumBorder(),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        key: const Key('search-button'),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 14),
          child: Row(
            children: [
              Expanded(
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: scheme.onSurfaceVariant),
                ),
              ),
              Icon(Icons.search, color: scheme.onSurfaceVariant),
            ],
          ),
        ),
      ),
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle(this.text, {this.action});

  final String text;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.fromLTRB(
      20,
      EDriveTokens.space4,
      action == null ? 20 : EDriveTokens.space2,
      EDriveTokens.space2,
    ),
    child: Row(
      children: [
        Expanded(
          child: Text(text, style: Theme.of(context).textTheme.titleMedium),
        ),
        ?action,
      ],
    ),
  );
}

class _TwoColumns extends StatelessWidget {
  const _TwoColumns(this.children);

  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: EDriveTokens.space4),
    child: Column(
      children: [
        for (var i = 0; i < children.length; i += 2)
          Padding(
            padding: const EdgeInsets.only(bottom: EDriveTokens.space2),
            child: Row(
              children: [
                Expanded(child: children[i]),
                const SizedBox(width: EDriveTokens.space2),
                Expanded(
                  child: i + 1 < children.length
                      ? children[i + 1]
                      : const SizedBox.shrink(),
                ),
              ],
            ),
          ),
      ],
    ),
  );
}

class _Card extends StatelessWidget {
  const _Card({
    super.key,
    required this.icon,
    required this.title,
    required this.onTap,
    this.subtitle,
    this.badge,
    this.footer,
  });

  final IconData icon;
  final String title;
  final String? subtitle;
  final int? badge;
  final Widget? footer;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Material(
      color: scheme.surface,
      borderRadius: BorderRadius.circular(EDriveTokens.radiusLg),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 60),
          child: Padding(
            padding: const EdgeInsets.all(EDriveTokens.space3),
            child: Row(
              children: [
                Icon(icon, size: 22, color: scheme.onPrimaryContainer),
                const SizedBox(width: EDriveTokens.space3),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.titleSmall,
                      ),
                      if (subtitle != null)
                        Text(
                          subtitle!,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ?footer,
                    ],
                  ),
                ),
                if (badge != null) Badge(label: Text('$badge')),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Up to four of the newest files of a folder.
class _Mosaic extends StatelessWidget {
  const _Mosaic({
    required this.services,
    required this.folder,
    required this.onTap,
  });

  final BrowseServices services;
  final RecentFolder folder;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final theme = Theme.of(context);
    final items = folder.items.take(4).toList();
    Widget cell(int i) => Expanded(
      child: i < items.length
          ? Thumbnail(source: services.thumbnails, item: items[i], iconSize: 22)
          : ColoredBox(color: theme.colorScheme.surfaceContainerHigh),
    );
    Widget row(int first) => Expanded(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          cell(first),
          const SizedBox(width: gridGap),
          cell(first + 1),
        ],
      ),
    );
    final name = folder.path == '/' ? folder.spaceName : folder.name;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: onTap,
      child: SizedBox(
        width: 128,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(EDriveTokens.radiusLg),
              child: SizedBox.square(
                dimension: 128,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    row(0),
                    const SizedBox(height: gridGap),
                    row(2),
                  ],
                ),
              ),
            ),
            const SizedBox(height: EDriveTokens.space2),
            Text(
              name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.titleSmall,
            ),
            Text(
              l10n.homeItems(folder.count),
              maxLines: 1,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
