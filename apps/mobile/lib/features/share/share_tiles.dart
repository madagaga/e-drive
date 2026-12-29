import 'package:flutter/material.dart';

import '../../core/library/models.dart';
import '../../core/share/share_models.dart';
import '../../l10n/gen/app_localizations.dart';
import '../browse/format.dart';

/// One shared file on the Uploads tab.
class ShareTile extends StatelessWidget {
  const ShareTile({
    super.key,
    required this.item,
    required this.onRetry,
    required this.onRemove,
  });

  final ShareItem item;
  final VoidCallback onRetry;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    final failed = item.status == ShareStatus.failed;
    final uploading = item.status == ShareStatus.uploading && item.size > 0;
    final fraction = uploading
        ? (item.offset / item.size).clamp(0.0, 1.0)
        : 0.0;
    final subtitle = switch (item.status) {
      ShareStatus.waiting => l10n.uploadsFileWaiting,
      ShareStatus.uploading => l10n.uploadsFilePercent(
        (fraction * 100).floor(),
      ),
      ShareStatus.done => l10n.uploadsShareDone,
      ShareStatus.duplicate => l10n.uploadsFileDuplicate,
      ShareStatus.failed => switch (item.failure) {
        ShareFailure.destination => l10n.uploadsShareFailedDestination,
        ShareFailure.tooLarge => l10n.uploadsShareFailedTooLarge,
        ShareFailure.missing => l10n.uploadsShareFailedMissing,
        ShareFailure.rejected || null => l10n.uploadsShareFailedRejected,
      },
    };
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: Icon(
        item.status == ShareStatus.duplicate || item.status == ShareStatus.done
            ? Icons.cloud_done_outlined
            : categoryIcon(categoryOfName(item.name)),
        color: failed ? scheme.error : scheme.onSurfaceVariant,
      ),
      title: Text(item.name, maxLines: 1, overflow: TextOverflow.ellipsis),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            subtitle,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: failed ? scheme.error : null),
          ),
          if (uploading) LinearProgressIndicator(value: fraction),
        ],
      ),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (failed)
            TextButton(
              key: Key('share-retry-${item.id}'),
              onPressed: onRetry,
              child: Text(l10n.uploadsRetry),
            ),
          IconButton(
            key: Key('share-remove-${item.id}'),
            tooltip: item.isPending ? l10n.cancel : l10n.uploadsShareRemove,
            icon: const Icon(Icons.close),
            onPressed: onRemove,
          ),
        ],
      ),
    );
  }
}
