import 'package:flutter/material.dart';

import '../../core/api_client.dart';
import '../../core/library/models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'format.dart';
import 'services.dart';
import 'thumbnail.dart';

/// Columns of a thumbnail grid of this width.
int gridColumns(double width) => (width / 125).floor().clamp(3, 7);

const double gridGap = 2;

/// Height of a list row, following the text size of the phone.
double listTileExtent(BuildContext context) =>
    24 + MediaQuery.textScalerOf(context).scale(40).clamp(40, 96);

String errorText(AppLocalizations l10n, ApiFailure f) => switch (f.kind) {
  ApiFailureKind.network => l10n.errorOffline,
  ApiFailureKind.notFound => l10n.errorNotFound,
  _ => l10n.errorServer,
};

/// Why something is not there, with a way to try again.
class ErrorNotice extends StatelessWidget {
  const ErrorNotice({super.key, required this.failure, required this.onRetry});

  final ApiFailure failure;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.all(EDriveTokens.space4),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.cloud_off_outlined, color: scheme.onSurfaceVariant),
          const SizedBox(height: EDriveTokens.space2),
          Text(errorText(l10n, failure), textAlign: TextAlign.center),
          TextButton(onPressed: onRetry, child: Text(l10n.retry)),
        ],
      ),
    );
  }
}

/// A scrollable message, so pull-to-refresh still works on an empty screen.
class ScrollableMessage extends StatelessWidget {
  const ScrollableMessage({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) => SingleChildScrollView(
      physics: const AlwaysScrollableScrollPhysics(),
      child: SizedBox(
        height: box.maxHeight,
        child: Center(
          child: Padding(
            padding: const EdgeInsets.all(EDriveTokens.space5),
            child: child,
          ),
        ),
      ),
    ),
  );
}

class _Badge extends StatelessWidget {
  const _Badge(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => DecoratedBox(
    decoration: BoxDecoration(
      color: const Color(0x8C141414),
      borderRadius: BorderRadius.circular(5),
    ),
    child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      child: Text(
        text,
        maxLines: 1,
        textScaler: TextScaler.noScaling,
        style: const TextStyle(
          color: Colors.white,
          fontSize: 11,
          fontWeight: FontWeight.w600,
        ),
      ),
    ),
  );
}

/// A square of the grid: the picture, its size or duration, and the favourite star. Files without a picture show
/// their name.
class GridItem extends StatelessWidget {
  const GridItem({
    super.key,
    required this.services,
    required this.item,
    required this.onTap,
    this.showSize = true,
  });

  final BrowseServices services;
  final FileItem item;
  final VoidCallback onTap;
  final bool showSize;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final ms = item.durationMs;
    final size = item.size;
    final badge = item.isVideo
        ? (ms == null ? null : formatDuration(Duration(milliseconds: ms)))
        : (showSize && size != null ? formatBytes(l10n, size) : null);
    return Semantics(
      button: true,
      label: item.name,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: Stack(
          fit: StackFit.expand,
          children: [
            Thumbnail(source: services.thumbnails, item: item),
            if (!item.hasThumbnail)
              Positioned(
                left: 4,
                right: 4,
                bottom: 4,
                child: Text(
                  item.name,
                  maxLines: 2,
                  textAlign: TextAlign.center,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.labelSmall,
                ),
              ),
            if (item.isVideo)
              const Center(
                child: Icon(
                  Icons.play_circle_fill,
                  color: Color(0xCCFFFFFF),
                  size: 32,
                ),
              ),
            if (badge != null)
              Positioned(right: 4, top: 4, child: _Badge(badge)),
            if (item.favorite)
              Positioned(
                left: 4,
                top: 4,
                child: Icon(
                  Icons.star,
                  size: 18,
                  color: Colors.white,
                  semanticLabel: l10n.favorite,
                  shadows: const [Shadow(blurRadius: 3)],
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// A row of the list layout.
class FileTile extends StatelessWidget {
  const FileTile({
    super.key,
    required this.services,
    required this.item,
    required this.onTap,
    this.showLocation = false,
  });

  final BrowseServices services;
  final FileItem item;
  final VoidCallback onTap;

  /// Where the file is, instead of its date (search, favourites).
  final bool showLocation;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final size = item.size;
    final where = [
      ?item.spaceName,
      if (item.parentPath != '/') item.parentPath.substring(1),
    ].join(' / ');
    final line = [
      if (showLocation && where.isNotEmpty) where,
      if (!showLocation) formatDateTime(l10n, item.date),
      if (size != null && !item.isFolder) formatBytes(l10n, size),
    ].join(' · ');
    return InkWell(
      onTap: onTap,
      child: SizedBox(
        height: listTileExtent(context),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: EDriveTokens.space4),
          child: Row(
            children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(EDriveTokens.radius),
                child: SizedBox.square(
                  dimension: 44,
                  child: Thumbnail(
                    source: services.thumbnails,
                    item: item,
                    iconSize: 22,
                  ),
                ),
              ),
              const SizedBox(width: EDriveTokens.space3),
              Expanded(
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    Text(
                      item.snippet ?? line,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 12,
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              if (item.favorite)
                Icon(Icons.star, size: 18, semanticLabel: l10n.favorite),
            ],
          ),
        ),
      ),
    );
  }
}

/// Toggles between grid and list.
class LayoutToggle extends StatelessWidget {
  const LayoutToggle({super.key, required this.grid, required this.onChanged});

  final bool grid;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return IconButton(
      key: const Key('layout-toggle'),
      tooltip: grid ? l10n.viewList : l10n.viewGrid,
      icon: Icon(grid ? Icons.view_list_outlined : Icons.grid_view_outlined),
      onPressed: () => onChanged(!grid),
    );
  }
}
