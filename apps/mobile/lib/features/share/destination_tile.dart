import 'package:flutter/material.dart';

import '../../core/share/share_models.dart';
import '../../core/share/share_services.dart';
import '../../l10n/gen/app_localizations.dart';
import 'destination_picker.dart';

/// Account tab: where shared files go. The same remembered choice as on the confirmation screen.
class ShareDestinationTile extends StatefulWidget {
  const ShareDestinationTile({super.key, required this.services});

  final ShareServices services;

  @override
  State<ShareDestinationTile> createState() => _ShareDestinationTileState();
}

class _ShareDestinationTileState extends State<ShareDestinationTile> {
  ShareDestination? _chosen;

  @override
  void initState() {
    super.initState();
    _load();
  }

  /// The tab stays alive while a share changes the choice: read it again when it is tapped.
  Future<void> _load() async {
    final d = await widget.services.rememberedDestination();
    if (mounted) setState(() => _chosen = d);
  }

  Future<void> _pick() async {
    await _load();
    if (!mounted) return;
    final choice = await Navigator.of(context).push<DestinationChoice>(
      MaterialPageRoute(
        builder: (_) =>
            DestinationPicker(services: widget.services, offerAutomatic: true),
      ),
    );
    if (choice == null) return;
    await widget.services.remember(choice.destination);
    await _load();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final d = _chosen;
    return ListTile(
      key: const Key('account-share-destination'),
      leading: const Icon(Icons.ios_share),
      title: Text(l10n.shareDefaultDestination),
      subtitle: Text(
        d == null ? l10n.shareAutomatic : destinationLabel(l10n, d),
      ),
      trailing: const Icon(Icons.chevron_right),
      onTap: _pick,
    );
  }
}
