import 'package:flutter/material.dart';

import '../../core/backup/backup_scheduler.dart';
import '../../core/library/models.dart';
import '../../core/share/share_worker.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../browse/format.dart';
import 'destination_picker.dart';
import 'share_controller.dart';

/// Confirms a share: the files, where they go, Send or Cancel.
class ShareScreen extends StatefulWidget {
  const ShareScreen({
    super.key,
    required this.controller,
    required this.onClose,
  });

  final ShareController controller;

  /// The share is over (queued or given up): leave the screen.
  final VoidCallback onClose;

  @override
  State<ShareScreen> createState() => _ShareScreenState();
}

class _ShareScreenState extends State<ShareScreen> {
  ShareController get _c => widget.controller;

  @override
  void initState() {
    super.initState();
    _c.load();
  }

  Future<void> _send(BackupNotificationTexts texts) async {
    if (await _c.send(texts)) widget.onClose();
  }

  Future<void> _cancel() async {
    final wasSending = _c.sending;
    await _c.cancel();
    // While copying, the first press stops the copy and stays here.
    if (!wasSending) widget.onClose();
  }

  Future<void> _pick() async {
    final choice = await Navigator.of(context).push<DestinationChoice>(
      MaterialPageRoute(
        builder: (_) => DestinationPicker(services: _c.services),
      ),
    );
    final d = choice?.destination;
    if (d != null && mounted) await _c.pick(d);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _cancel();
      },
      child: Scaffold(
        appBar: AppBar(
          automaticallyImplyLeading: false,
          title: Text(l10n.shareTitle),
        ),
        body: ListenableBuilder(
          listenable: _c,
          builder: (context, _) {
            final files = _c.files;
            final total = _c.totalSize;
            final dest = _c.destination;
            final error = switch (_c.error) {
              null => null,
              ShareError.noSpace => l10n.shareNoSpace,
              ShareError.unreadable => l10n.shareUnreadable,
              ShareError.unexpected => l10n.shareUnexpected,
            };
            return Column(
              children: [
                Expanded(
                  child: files.isEmpty
                      ? Center(child: Text(l10n.shareNothing))
                      : ListView.builder(
                          itemCount: files.length,
                          itemBuilder: (context, i) {
                            final f = files[i];
                            return ListTile(
                              leading: Icon(
                                categoryIcon(categoryOfName(f.name)),
                              ),
                              title: Text(
                                f.name,
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                              ),
                              subtitle: f.size == null
                                  ? null
                                  : Text(formatBytes(l10n, f.size!)),
                            );
                          },
                        ),
                ),
                const Divider(height: 1),
                if (_c.share.refused > 0)
                  Padding(
                    padding: const EdgeInsets.all(EDriveTokens.space3),
                    child: Text(
                      l10n.shareRefused(_c.share.refused),
                      style: TextStyle(color: scheme.error),
                    ),
                  ),
                ListTile(
                  key: const Key('share-destination'),
                  leading: const Icon(Icons.drive_file_move_outline),
                  title: Text(l10n.shareDestination),
                  subtitle: Text(
                    _c.resolving
                        ? l10n.shareLooking
                        : dest == null
                        ? l10n.shareChooseDestination
                        : destinationLabel(l10n, dest),
                  ),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: _c.sending ? null : _pick,
                ),
                if (error != null)
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: EDriveTokens.space4,
                    ),
                    child: Text(
                      error,
                      key: const Key('share-error'),
                      style: TextStyle(color: scheme.error),
                    ),
                  ),
                if (_c.sending)
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: EDriveTokens.space4,
                    ),
                    child: Column(
                      children: [
                        Text(l10n.shareCopying(_c.copying, files.length)),
                        const SizedBox(height: EDriveTokens.space2),
                        const LinearProgressIndicator(),
                      ],
                    ),
                  ),
                Padding(
                  padding: const EdgeInsets.all(EDriveTokens.space4),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          total == null
                              ? l10n.homeItems(files.length)
                              : '${l10n.homeItems(files.length)} · ${formatBytes(l10n, total)}',
                          style: TextStyle(color: scheme.onSurfaceVariant),
                        ),
                      ),
                      TextButton(
                        key: const Key('share-cancel'),
                        onPressed: _cancel,
                        child: Text(l10n.cancel),
                      ),
                      const SizedBox(width: EDriveTokens.space2),
                      FilledButton(
                        key: const Key('share-send'),
                        onPressed: _c.canSend
                            ? () => _send(shareNotificationTexts(l10n))
                            : null,
                        child: Text(l10n.shareSend),
                      ),
                    ],
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

/// A share received while the phone is not paired: say so and lead to pairing.
class ShareNotPairedScreen extends StatelessWidget {
  const ShareNotPairedScreen({super.key, required this.onClose});

  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.shareTitle)),
      body: Center(
        child: Padding(
          padding: const EdgeInsets.all(EDriveTokens.space4),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(l10n.shareNotPaired, textAlign: TextAlign.center),
              const SizedBox(height: EDriveTokens.space4),
              FilledButton(
                key: const Key('share-pair'),
                onPressed: onClose,
                child: Text(l10n.pairTitle),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
