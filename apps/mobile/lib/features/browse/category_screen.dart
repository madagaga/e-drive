import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../inbox/sort_screen.dart';
import 'search_screen.dart';
import 'services.dart';
import 'timeline_view.dart';
import 'widgets.dart';

/// A tab of the category browser.
class _Source {
  const _Source(this.id, this.label, {this.space, this.inbox = false});

  final String id;
  final String label;
  final String? space;
  final bool inbox;
}

/// The files of a category (or all of them), newest first, by day, with a tab per source.
class CategoryScreen extends StatefulWidget {
  const CategoryScreen({
    super.key,
    required this.services,
    required this.title,
    this.category,
    this.inboxOnly = false,
  });

  final BrowseServices services;
  final String title;
  final Category? category;

  /// Opened as "To sort": no tabs.
  final bool inboxOnly;

  @override
  State<CategoryScreen> createState() => _CategoryScreenState();
}

class _CategoryScreenState extends State<CategoryScreen> {
  final Map<String, PagedItems> _pages = {};
  List<SpaceInfo> _spaces = const [];
  bool _inbox = false;

  /// Entries waiting in "To sort".
  int _pending = 0;
  String _selected = 'all';
  late bool _grid =
      widget.category == null ||
      widget.category == Category.images ||
      widget.category == Category.videos;

  @override
  void initState() {
    super.initState();
    widget.inboxOnly ? _loadPending() : _loadSources();
  }

  Future<void> _loadPending() async {
    try {
      final receiving = await widget.services.api.receiving();
      if (mounted) {
        setState(() => _pending = receiving.enabled ? receiving.pending : 0);
      }
    } catch (_) {
      // Unreachable: the list says so.
    }
  }

  Future<void> _sortOneByOne(PagedItems page) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => SortScreen(services: widget.services),
      ),
    );
    if (!mounted) return;
    await Future.wait([page.refresh(), _loadPending()]);
  }

  /// The tabs are a convenience: without them (offline, error) the whole listing still works.
  Future<void> _loadSources() async {
    final api = widget.services.api;
    try {
      final spaces = await api.spaces();
      if (mounted) setState(() => _spaces = spaces);
    } catch (_) {}
    try {
      final receiving = await api.receiving();
      if (mounted) setState(() => _inbox = receiving.enabled);
    } catch (_) {}
  }

  PagedItems _paged(_Source s) => _pages.putIfAbsent(
    s.id,
    () => PagedItems(
      (cursor) => widget.services.api.browse(
        category: widget.category,
        space: s.space,
        inbox: s.inbox,
        cursor: cursor,
      ),
    ),
  );

  @override
  void dispose() {
    for (final p in _pages.values) {
      p.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final sources = widget.inboxOnly
        ? [const _Source('inbox', '', inbox: true)]
        : [
            _Source('all', l10n.tabAll),
            if (_inbox) _Source('inbox', l10n.collInbox, inbox: true),
            for (final s in _spaces) _Source(s.id, s.name, space: s.id),
          ];
    final selected = sources.indexWhere((s) => s.id == _selected);
    final current = sources[selected < 0 ? 0 : selected];
    final page = _paged(current);

    final appBar = AppBar(
      title: Text(widget.title),
      actions: [
        if (!widget.inboxOnly)
          IconButton(
            key: const Key('search-category'),
            tooltip: l10n.search,
            icon: const Icon(Icons.search),
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => SearchScreen(
                  services: widget.services,
                  category: widget.category,
                ),
              ),
            ),
          ),
        LayoutToggle(grid: _grid, onChanged: (v) => setState(() => _grid = v)),
      ],
      bottom: sources.length > 1
          ? PreferredSize(
              preferredSize: const Size.fromHeight(48),
              child: _SourceTabs(
                key: ValueKey(sources.length),
                sources: sources,
                initial: selected < 0 ? 0 : selected,
                onSelected: (id) => setState(() => _selected = id),
              ),
            )
          : null,
    );
    return Scaffold(
      appBar: appBar,
      body: TimelineView(
        key: ValueKey(current.id),
        services: widget.services,
        source: page,
        grid: _grid,
        emptyText: l10n.emptyHere,
      ),
      bottomNavigationBar:
          widget.inboxOnly && _pending > 0 && widget.services.inbox != null
          ? SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(EDriveTokens.space3),
                child: FilledButton.icon(
                  key: const Key('sort-one-by-one'),
                  onPressed: () => _sortOneByOne(page),
                  icon: const Icon(Icons.style_outlined),
                  label: Text(l10n.sortOneByOne, textAlign: TextAlign.center),
                ),
              ),
            )
          : null,
    );
  }
}

class _SourceTabs extends StatelessWidget {
  const _SourceTabs({
    super.key,
    required this.sources,
    required this.initial,
    required this.onSelected,
  });

  final List<_Source> sources;
  final int initial;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) => DefaultTabController(
    length: sources.length,
    initialIndex: initial,
    child: Align(
      alignment: Alignment.centerLeft,
      child: TabBar(
        isScrollable: true,
        tabAlignment: TabAlignment.start,
        onTap: (i) => onSelected(sources[i].id),
        tabs: [for (final s in sources) Tab(text: s.label)],
      ),
    ),
  );
}
