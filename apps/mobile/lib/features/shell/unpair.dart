import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../l10n/gen/app_localizations.dart';

/// Asks, unpairs, and offers to forget the pairing anyway when the instance cannot be reached.
Future<void> confirmUnpair(
  BuildContext context,
  Session session, {
  VoidCallback? onStart,
}) async {
  final l10n = AppLocalizations.of(context);
  final confirmed = await showDialog<bool>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(l10n.unpairConfirmTitle),
      content: Text(l10n.unpairConfirmBody),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context, false),
          child: Text(l10n.pairCancel),
        ),
        TextButton(
          key: const Key('unpair-confirm'),
          onPressed: () => Navigator.pop(context, true),
          child: Text(l10n.unpairConfirm),
        ),
      ],
    ),
  );
  if (confirmed != true || !context.mounted) return;
  onStart?.call();
  final outcome = await session.unpair();
  if (outcome != UnpairOutcome.failed || !context.mounted) return;
  final anyway = await showDialog<bool>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(l10n.unpairFailedTitle),
      content: Text(l10n.unpairFailedBody),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context, false),
          child: Text(l10n.pairCancel),
        ),
        TextButton(
          key: const Key('unpair-anyway'),
          onPressed: () => Navigator.pop(context, true),
          child: Text(l10n.unpairAnyway),
        ),
      ],
    ),
  );
  if (anyway == true) await session.unpair(force: true);
}
