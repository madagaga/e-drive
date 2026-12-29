import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';

/// "2.3 MB", "186 KB", "1,2 To": binary multiples, at most one decimal.
String formatBytes(AppLocalizations l10n, int bytes) {
  var v = bytes.toDouble();
  var unit = 0;
  while (v >= 1024 && unit < 4) {
    v /= 1024;
    unit++;
  }
  final n = NumberFormat(
    unit == 0 || v >= 100 ? '#,##0' : '#,##0.#',
    l10n.localeName,
  ).format(v);
  return switch (unit) {
    0 => l10n.sizeB(n),
    1 => l10n.sizeKB(n),
    2 => l10n.sizeMB(n),
    3 => l10n.sizeGB(n),
    _ => l10n.sizeTB(n),
  };
}

String formatDuration(Duration d) {
  final s = (d.inSeconds % 60).toString().padLeft(2, '0');
  if (d.inHours == 0) return '${d.inMinutes}:$s';
  final m = (d.inMinutes % 60).toString().padLeft(2, '0');
  return '${d.inHours}:$m:$s';
}

String formatDay(AppLocalizations l10n, DateTime day, DateTime now) {
  // Calendar days, not 24 hour spans (daylight saving).
  if (day.year == now.year && day.month == now.month && day.day == now.day) {
    return l10n.today;
  }
  final y = DateTime(now.year, now.month, now.day - 1);
  if (day.year == y.year && day.month == y.month && day.day == y.day) {
    return l10n.yesterday;
  }
  return day.year == now.year
      ? DateFormat.MMMMEEEEd(l10n.localeName).format(day)
      : DateFormat.yMMMMd(l10n.localeName).format(day);
}

String formatMonth(AppLocalizations l10n, DateTime month) {
  final s = DateFormat.yMMMM(l10n.localeName).format(month);
  return s.isEmpty ? s : s[0].toUpperCase() + s.substring(1);
}

String formatDateTime(AppLocalizations l10n, DateTime d) =>
    DateFormat.yMMMd(l10n.localeName).add_Hm().format(d);

String categoryName(AppLocalizations l10n, Category c) => switch (c) {
  Category.images => l10n.catImages,
  Category.videos => l10n.catVideos,
  Category.documents => l10n.catDocuments,
  Category.audio => l10n.catAudio,
  Category.archives => l10n.catArchives,
  Category.other => l10n.catOther,
};

IconData categoryIcon(Category c) => switch (c) {
  Category.images => Icons.image_outlined,
  Category.videos => Icons.videocam_outlined,
  Category.documents => Icons.description_outlined,
  Category.audio => Icons.music_note_outlined,
  Category.archives => Icons.archive_outlined,
  Category.other => Icons.more_horiz,
};

IconData itemIcon(FileItem item) =>
    item.isFolder ? Icons.folder_outlined : categoryIcon(item.category);
