import 'package:flutter/material.dart';

import '../../core/library/day_index.dart';
import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'format.dart';
import 'open.dart';
import 'services.dart';
import 'widgets.dart';

/// A paged list of files grouped by day, as a grid or a list. Only the rows on screen are built, and every row has a
/// known height, so tens of thousands of items scroll like a hundred.
class TimelineView extends StatefulWidget {
  const TimelineView({
    super.key,
    required this.services,
    required this.source,
    required this.grid,
    required this.emptyText,
    this.months = false,
    this.showSize = true,
  });

  final BrowseServices services;
  final PagedItems source;
  final bool grid;
  final String emptyText;

  /// Month titles above the first day of each month.
  final bool months;
  final bool showSize;

  @override
  State<TimelineView> createState() => _TimelineViewState();
}

class _TimelineViewState extends State<TimelineView> {
  final ScrollController _scroll = ScrollController();
  DayIndex? _index;
  int _revision = -1;
  bool _asked = false;

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  /// Rows are asked for while building: load after the frame.
  void _loadMore() {
    if (_asked) return;
    _asked = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _asked = false;
      if (mounted) widget.source.loadMore();
    });
  }

  DayIndex _indexFor(int columns) {
    var index = _index;
    final source = widget.source;
    if (index == null ||
        index.columns != columns ||
        _revision != source.revision) {
      index = _index = DayIndex(columns);
      _revision = source.revision;
    }
    return index..extend(source.items);
  }

  @override
  void didUpdateWidget(TimelineView old) {
    super.didUpdateWidget(old);
    if (old.source != widget.source) _index = null;
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.source,
      builder: (context, _) {
        final source = widget.source;
        final l10n = AppLocalizations.of(context);
        if (source.initial) {
          _loadMore();
          return const Center(child: CircularProgressIndicator());
        }
        return RefreshIndicator(
          onRefresh: source.refresh,
          child: source.items.isEmpty
              ? ScrollableMessage(
                  child: source.error != null
                      ? ErrorNotice(
                          failure: source.error!,
                          onRetry: source.retry,
                        )
                      : source.loading
                      ? const CircularProgressIndicator()
                      : Text(widget.emptyText, textAlign: TextAlign.center),
                )
              : LayoutBuilder(builder: (context, box) => _list(box, l10n)),
        );
      },
    );
  }

  Widget _list(BoxConstraints box, AppLocalizations l10n) {
    final source = widget.source;
    final columns = widget.grid ? gridColumns(box.maxWidth) : 1;
    final index = _indexFor(columns);
    final rows = index.rowCount;
    final scaler = MediaQuery.textScalerOf(context);
    final dayHeader = 16 + scaler.scale(24);
    final monthHeader = 16 + scaler.scale(30);
    final tile = widget.grid
        ? (box.maxWidth - gridGap * (columns - 1)) / columns + gridGap
        : listTileExtent(context);
    double extent(int i) {
      if (i >= rows) return 96;
      return switch (index.rowAt(i)) {
        HeaderRow(:final group) =>
          dayHeader + (widget.months && group.startsMonth ? monthHeader : 0),
        ItemsRow() => tile,
      };
    }

    final now = widget.services.clock();
    return Scrollbar(
      controller: _scroll,
      interactive: true,
      child: ListView.builder(
        key: PageStorageKey<Object>(source),
        controller: _scroll,
        physics: const AlwaysScrollableScrollPhysics(),
        itemCount: rows + 1,
        itemExtentBuilder: (i, _) => i > rows ? null : extent(i),
        itemBuilder: (context, i) {
          if (i >= rows - 6) _loadMore();
          if (i >= rows) return _footer();
          return switch (index.rowAt(i)) {
            HeaderRow(:final group) => _header(l10n, group, now),
            ItemsRow(:final start, :final end) =>
              widget.grid
                  ? _gridRow(start, end, columns)
                  : _tile(source.items[start]),
          };
        },
      ),
    );
  }

  Widget _footer() {
    final source = widget.source;
    if (source.error != null) {
      return Center(
        child: TextButton.icon(
          key: const Key('retry-page'),
          onPressed: source.retry,
          icon: const Icon(Icons.refresh),
          label: Text(
            errorText(AppLocalizations.of(context), source.error!),
            maxLines: 2,
          ),
        ),
      );
    }
    if (source.done) return const SizedBox.shrink();
    return const Center(child: CircularProgressIndicator());
  }

  Widget _header(AppLocalizations l10n, DayGroup group, DateTime now) {
    final theme = Theme.of(context);
    final subtitle = [
      l10n.homeItems(group.count),
      if (widget.showSize && group.bytes > 0) formatBytes(l10n, group.bytes),
    ].join(' · ');
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: EDriveTokens.space4),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.end,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (widget.months && group.startsMonth)
            Expanded(
              child: Align(
                alignment: Alignment.bottomLeft,
                child: Text(
                  formatMonth(l10n, group.day),
                  maxLines: 1,
                  style: theme.textTheme.titleLarge,
                ),
              ),
            ),
          Padding(
            padding: const EdgeInsets.only(top: 8, bottom: 6),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.baseline,
              textBaseline: TextBaseline.alphabetic,
              children: [
                Flexible(
                  child: Text(
                    formatDay(l10n, group.day, now),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.titleSmall,
                  ),
                ),
                const SizedBox(width: EDriveTokens.space2),
                Text(
                  subtitle,
                  maxLines: 1,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _gridRow(int start, int end, int columns) => Padding(
    padding: const EdgeInsets.only(bottom: gridGap),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (var c = 0; c < columns; c++) ...[
          if (c > 0) const SizedBox(width: gridGap),
          Expanded(
            child: start + c < end
                ? _cell(widget.source.items[start + c])
                : const SizedBox.shrink(),
          ),
        ],
      ],
    ),
  );

  Widget _cell(FileItem item) => GridItem(
    key: ValueKey(item.key),
    services: widget.services,
    item: item,
    showSize: widget.showSize,
    onTap: () => openItem(context, widget.services, widget.source, item),
  );

  Widget _tile(FileItem item) => FileTile(
    key: ValueKey(item.key),
    services: widget.services,
    item: item,
    onTap: () => openItem(context, widget.services, widget.source, item),
  );
}
