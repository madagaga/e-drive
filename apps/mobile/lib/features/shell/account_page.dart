import 'package:flutter/material.dart';

import '../../core/backup/backup_services.dart';
import '../../core/session.dart';
import '../../core/share/share_services.dart';
import '../../l10n/gen/app_localizations.dart';
import '../backup/backup_settings_screen.dart';
import '../share/destination_tile.dart';

class AccountPage extends StatefulWidget {
  const AccountPage({
    super.key,
    required this.session,
    required this.backup,
    required this.deviceName,
    this.shares,
  });

  final Session session;
  final BackupServices backup;
  final Future<String> Function() deviceName;
  final ShareServices? shares;

  @override
  State<AccountPage> createState() => _AccountPageState();
}

class _AccountPageState extends State<AccountPage> {
  bool _busy = false;

  Future<void> _unpair() async {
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
    if (confirmed != true || !mounted) return;
    setState(() => _busy = true);
    final outcome = await widget.session.unpair();
    if (outcome == UnpairOutcome.failed && mounted) {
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
      if (anyway == true) await widget.session.unpair(force: true);
    }
    // Once unpaired the shell is replaced by the pair screen and this page is gone.
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final c = widget.session.credentials;
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Card(
          child: ListTile(
            leading: const Icon(Icons.dns_outlined),
            title: Text(l10n.accountInstance),
            subtitle: Text(
              c?.baseUrl.toString() ?? '',
              key: const Key('instance-url'),
            ),
          ),
        ),
        const SizedBox(height: 8),
        Card(
          child: ListTile(
            key: const Key('account-backup'),
            leading: const Icon(Icons.cloud_upload_outlined),
            title: Text(l10n.accountBackup),
            trailing: const Icon(Icons.chevron_right),
            onTap: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => BackupSettingsScreen(
                  services: widget.backup,
                  deviceName: widget.deviceName,
                ),
              ),
            ),
          ),
        ),
        if (widget.shares case final shares?) ...[
          const SizedBox(height: 8),
          Card(child: ShareDestinationTile(services: shares)),
        ],
        const SizedBox(height: 16),
        OutlinedButton.icon(
          key: const Key('unpair'),
          onPressed: _busy ? null : _unpair,
          style: OutlinedButton.styleFrom(
            foregroundColor: Theme.of(context).colorScheme.error,
          ),
          icon: const Icon(Icons.link_off),
          label: Text(l10n.accountUnpair),
        ),
      ],
    );
  }
}
