import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'format.dart';
import 'services.dart';
import 'timeline_view.dart';
import 'widgets.dart';

/// The Photos tab: every picture and video by day, newest first, with a jump to any month.
class PhotosPage extends StatefulWidget {
  const PhotosPage({super.key, required this.services, required this.active});

  final BrowseServices services;

  /// Nothing is fetched before the tab is opened.
  final bool active;

  @override
  State<PhotosPage> createState() => _PhotosPageState();
}

class _PhotosPageState extends State<PhotosPage> {
  DateTime? _before;
  DateTime? _month;
  late final PagedItems _items = PagedItems(
    (cursor) => widget.services.api.photos(cursor: cursor, before: _before),
  );
  bool _opened = false;

  @override
  void dispose() {
    _items.dispose();
    super.dispose();
  }

  void _jump(MonthCount? month) {
    setState(() {
      _month = month == null ? null : DateTime(month.year, month.month);
      // Everything captured before the month after.
      _before = month == null ? null : DateTime(month.year, month.month + 1);
    });
    _items.refresh();
  }

  Future<void> _pickMonth() async {
    final month = await showModalBottomSheet<MonthCount>(
      context: context,
      useRootNavigator: true,
      builder: (_) => _MonthSheet(services: widget.services),
    );
    if (month != null && mounted) _jump(month);
  }

  @override
  Widget build(BuildContext context) {
    _opened = _opened || widget.active;
    if (!_opened) return const SizedBox.shrink();
    final l10n = AppLocalizations.of(context);
    final month = _month;
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.navPhotos),
        actions: [
          IconButton(
            key: const Key('jump-to-month'),
            tooltip: l10n.jumpToDate,
            icon: const Icon(Icons.calendar_month_outlined),
            onPressed: _pickMonth,
          ),
        ],
      ),
      body: Column(
        children: [
          if (month != null)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: EDriveTokens.space4,
              ),
              child: Align(
                alignment: Alignment.centerLeft,
                child: InputChip(
                  label: Text(l10n.jumpedTo(formatMonth(l10n, month))),
                  onDeleted: () => _jump(null),
                  deleteButtonTooltipMessage: l10n.backToLatest,
                ),
              ),
            ),
          Expanded(
            child: TimelineView(
              services: widget.services,
              source: _items,
              grid: true,
              months: true,
              showSize: false,
              emptyText: l10n.emptyPhotos,
            ),
          ),
        ],
      ),
    );
  }
}

class _MonthSheet extends StatefulWidget {
  const _MonthSheet({required this.services});

  final BrowseServices services;

  @override
  State<_MonthSheet> createState() => _MonthSheetState();
}

class _MonthSheetState extends State<_MonthSheet> {
  late final Loadable<List<MonthCount>> _months = Loadable(
    () => widget.services.api.photoMonths(
      widget.services.clock().timeZoneOffset.inMinutes,
    ),
  )..load();

  @override
  void dispose() {
    _months.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return ListenableBuilder(
      listenable: _months,
      builder: (context, _) {
        final months = _months.value;
        if (months == null) {
          return SizedBox(
            height: 240,
            child: Center(
              child: _months.error == null
                  ? const CircularProgressIndicator()
                  : ErrorNotice(failure: _months.error!, onRetry: _months.load),
            ),
          );
        }
        final sorted = [...months]
          ..sort(
            (a, b) => (b.year * 12 + b.month).compareTo(a.year * 12 + a.month),
          );
        return ListView.builder(
          itemCount: sorted.length,
          itemBuilder: (context, i) {
            final m = sorted[i];
            return ListTile(
              title: Text(formatMonth(l10n, DateTime(m.year, m.month))),
              trailing: Text('${m.count}'),
              onTap: () => Navigator.of(context).pop(m),
            );
          },
        );
      },
    );
  }
}
