import 'package:flutter/material.dart';

import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'download_bar.dart';
import 'format.dart';
import 'services.dart';

/// Label and value lines about a file. [media] adds what only the server knows about a picture or a video.
class FileProperties extends StatelessWidget {
  const FileProperties({super.key, required this.item, this.media});

  final FileItem item;
  final MediaInfo? media;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final m = media;
    final size = m?.size ?? item.size;
    final width = m?.width, height = m?.height;
    final rows = <(String, String)>[
      (l10n.infoName, m?.name ?? item.name),
      if (size != null) (l10n.infoSize, formatBytes(l10n, size)),
      (l10n.infoDate, formatDateTime(l10n, m?.date ?? item.date)),
      (l10n.infoFolder, m?.folderPath ?? item.parentPath),
      if ((m?.spaceName ?? item.spaceName) != null)
        (l10n.infoSpace, m?.spaceName ?? item.spaceName!),
      if (m?.camera != null) (l10n.infoCamera, m!.camera!),
      if (width != null && height != null)
        (l10n.infoDimensions, '$width × $height'),
    ];
    final muted = Theme.of(context).colorScheme.onSurfaceVariant;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final (label, value) in rows)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label, style: TextStyle(fontSize: 12, color: muted)),
                Text(value),
              ],
            ),
          ),
      ],
    );
  }
}

/// A file the app does not display: what it is, and how to get it.
class FileDetailsScreen extends StatelessWidget {
  const FileDetailsScreen({
    super.key,
    required this.services,
    required this.item,
  });

  final BrowseServices services;
  final FileItem item;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(item.name, overflow: TextOverflow.ellipsis)),
      bottomNavigationBar: SafeArea(
        child: DownloadBar(downloads: services.downloads),
      ),
      body: ListView(
        padding: const EdgeInsets.all(EDriveTokens.space4),
        children: [
          Icon(itemIcon(item), size: 72),
          const SizedBox(height: EDriveTokens.space3),
          Text(l10n.viewerNoPreview, textAlign: TextAlign.center),
          const SizedBox(height: EDriveTokens.space4),
          FilledButton.icon(
            key: const Key('download'),
            onPressed: () => services.downloads.start(item),
            icon: const Icon(Icons.download),
            label: Text(l10n.download),
          ),
          const SizedBox(height: EDriveTokens.space4),
          FileProperties(item: item),
        ],
      ),
    );
  }
}
