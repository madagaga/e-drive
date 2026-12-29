import 'package:flutter/material.dart';

import '../../core/library/downloads.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'format.dart';

/// The downloads in progress or just finished, one line at the bottom of the screen; nothing when there is none.
class DownloadBar extends StatelessWidget {
  const DownloadBar({super.key, required this.downloads});

  final DownloadManager downloads;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: downloads,
    builder: (context, _) {
      final list = downloads.downloads;
      if (list.isEmpty) return const SizedBox.shrink();
      // The one running, else the latest.
      final current = list.firstWhere(
        (d) => d.state == DownloadState.running,
        orElse: () => list.last,
      );
      return _line(context, current, list.length - 1);
    },
  );

  Widget _line(BuildContext context, Download d, int more) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    final total = d.total;
    final status = switch (d.state) {
      DownloadState.waiting => l10n.downloadWaiting,
      DownloadState.running =>
        total == null
            ? formatBytes(l10n, d.received)
            : l10n.downloadProgress(
                formatBytes(l10n, d.received),
                formatBytes(l10n, total),
              ),
      DownloadState.done => l10n.downloadDone,
      DownloadState.failed => l10n.downloadFailed,
    };
    Future<void> act(Future<bool> Function(Download) action) async {
      final messenger = ScaffoldMessenger.of(context);
      if (!await action(d)) {
        messenger.showSnackBar(SnackBar(content: Text(l10n.downloadNoApp)));
      }
    }

    return Material(
      key: const Key('download-bar'),
      color: scheme.surfaceContainerHigh,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (d.state == DownloadState.running)
            LinearProgressIndicator(value: d.fraction, minHeight: 3),
          Padding(
            padding: const EdgeInsets.only(left: EDriveTokens.space4),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        d.item.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      Text(
                        more > 0
                            ? '$status · ${l10n.downloadMore(more)}'
                            : status,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          color: d.state == DownloadState.failed
                              ? scheme.error
                              : scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                if (d.state == DownloadState.done) ...[
                  TextButton(
                    onPressed: () => act(downloads.open),
                    child: Text(l10n.downloadOpen),
                  ),
                  IconButton(
                    tooltip: l10n.downloadShare,
                    icon: const Icon(Icons.share_outlined),
                    onPressed: () => act(downloads.share),
                  ),
                ],
                if (d.state == DownloadState.failed)
                  TextButton(
                    onPressed: () => downloads.retry(d),
                    child: Text(l10n.retry),
                  ),
                IconButton(
                  key: const Key('download-close'),
                  tooltip:
                      d.state == DownloadState.running ||
                          d.state == DownloadState.waiting
                      ? l10n.cancel
                      : l10n.dismiss,
                  icon: const Icon(Icons.close),
                  onPressed: () => downloads.remove(d),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
