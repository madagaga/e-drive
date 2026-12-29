import 'models.dart';

/// Consecutive items of one day.
class DayGroup {
  DayGroup(this.day, this.start, {required this.startsMonth});

  /// Midnight, local time.
  final DateTime day;

  /// Index of its first item in the list.
  final int start;
  final bool startsMonth;
  int count = 0;

  /// Sum of the known sizes.
  int bytes = 0;

  int get end => start + count;
}

/// One line of the timeline: the header of a day, or some of its items side by side.
sealed class TimelineRow {
  const TimelineRow(this.group);
  final DayGroup group;
}

class HeaderRow extends TimelineRow {
  const HeaderRow(super.group);
}

class ItemsRow extends TimelineRow {
  const ItemsRow(super.group, this.start, this.end);
  final int start;
  final int end;
}

/// Groups a list sorted newest first by day and addresses it by row, so the list view builds only what is on screen
/// whatever the number of items. Pages appended to the list only cost their own size ([extend]).
class DayIndex {
  DayIndex(this.columns);

  final int columns;
  final List<DayGroup> groups = [];

  /// Row index of each group's header.
  final List<int> _firstRow = [];
  int _indexed = 0;

  int get rowCount {
    if (groups.isEmpty) return 0;
    return _firstRow.last + 1 + _rowsOf(groups.last);
  }

  int _rowsOf(DayGroup g) => (g.count + columns - 1) ~/ columns;

  /// Takes in the items of [items] not seen yet. The list may only have grown since the previous call.
  void extend(List<FileItem> items) {
    for (; _indexed < items.length; _indexed++) {
      final item = items[_indexed];
      final d = item.date;
      final day = DateTime(d.year, d.month, d.day);
      var group = groups.isEmpty ? null : groups.last;
      if (group == null || group.day != day) {
        final row = rowCount;
        group = DayGroup(
          day,
          _indexed,
          startsMonth:
              group == null ||
              group.day.year != day.year ||
              group.day.month != day.month,
        );
        groups.add(group);
        _firstRow.add(row);
      }
      group.count++;
      group.bytes += item.size ?? 0;
    }
  }

  TimelineRow rowAt(int row) {
    var lo = 0, hi = groups.length - 1;
    while (lo < hi) {
      final mid = (lo + hi + 1) >> 1;
      if (_firstRow[mid] <= row) {
        lo = mid;
      } else {
        hi = mid - 1;
      }
    }
    final g = groups[lo];
    final offset = row - _firstRow[lo];
    if (offset == 0) return HeaderRow(g);
    final start = g.start + (offset - 1) * columns;
    final end = start + columns;
    return ItemsRow(g, start, end < g.end ? end : g.end);
  }
}
