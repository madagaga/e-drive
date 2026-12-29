import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/app_settings.dart';
import '../../core/backup/backup_services.dart';
import '../../core/device_platform.dart';
import '../../core/library/thumbnails.dart';
import '../../core/session.dart';
import '../../core/share/share_services.dart';
import '../../core/update/update_controller.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../backup/backup_settings_screen.dart';
import '../browse/format.dart';
import '../lock/lock_controller.dart';
import '../share/destination_tile.dart';
import '../update/update_panel.dart';
import 'unpair.dart';

/// What the app itself offers beyond the pairing. Each is null where it is not available (tests, mostly).
class AppFeatures {
  const AppFeatures({this.settings, this.device, this.lock, this.updates});

  final AppSettings? settings;
  final DevicePlatform? device;
  final LockController? lock;
  final UpdateController? updates;
}

class AccountPage extends StatefulWidget {
  const AccountPage({
    super.key,
    required this.session,
    required this.backup,
    required this.deviceName,
    required this.thumbnails,
    this.shares,
    this.features = const AppFeatures(),
    this.active = true,
  });

  final Session session;
  final BackupServices backup;
  final Future<String> Function() deviceName;
  final ThumbnailSource thumbnails;
  final ShareServices? shares;
  final AppFeatures features;

  /// Whether the tab is the one on screen: the figures are read then.
  final bool active;

  @override
  State<AccountPage> createState() => _AccountPageState();
}

class _AccountPageState extends State<AccountPage> {
  bool _busy = false;
  int? _cacheBytes;

  @override
  void initState() {
    super.initState();
    if (widget.active) _refresh();
  }

  @override
  void didUpdateWidget(AccountPage old) {
    super.didUpdateWidget(old);
    if (widget.active && !old.active) _refresh();
  }

  void _refresh() {
    unawaited(widget.session.verify());
    unawaited(_readCache());
    unawaited(widget.features.updates?.readInstalled());
  }

  Future<void> _readCache() async {
    try {
      final bytes = await widget.thumbnails.cacheSize();
      if (mounted) setState(() => _cacheBytes = bytes);
    } catch (_) {
      // Unreadable cache directory: no figure.
    }
  }

  Future<void> _clearCache() async {
    try {
      await widget.thumbnails.clearCache();
      PaintingBinding.instance.imageCache.clear();
    } catch (_) {
      // The figure read below says what is left.
    }
    await _readCache();
  }

  Future<void> _unpair() async {
    await confirmUnpair(
      context,
      widget.session,
      onStart: () => setState(() => _busy = true),
    );
    // Once unpaired the shell is replaced by the pair screen and this page is gone.
    if (mounted) setState(() => _busy = false);
  }

  String _themeName(AppLocalizations l10n, ThemeMode mode) => switch (mode) {
    ThemeMode.system => l10n.themeSystem,
    ThemeMode.light => l10n.themeLight,
    ThemeMode.dark => l10n.themeDark,
  };

  Future<void> _pickTheme(AppSettings settings) async {
    final l10n = AppLocalizations.of(context);
    final mode = await showDialog<ThemeMode>(
      context: context,
      builder: (context) => SimpleDialog(
        title: Text(l10n.accountAppearance),
        children: [
          for (final m in ThemeMode.values)
            ListTile(
              key: Key('theme-${m.name}'),
              title: Text(_themeName(l10n, m)),
              trailing: m == settings.themeMode
                  ? const Icon(Icons.check)
                  : null,
              onTap: () => Navigator.pop(context, m),
            ),
        ],
      ),
    );
    if (mode == null) return;
    await settings.setThemeMode(mode);
    await widget.features.device?.setNightMode(mode.name);
  }

  Future<void> _setLock(LockController lock, bool on) async {
    final l10n = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final outcome = await lock.setEnabled(
      on,
      on ? l10n.lockEnableReason : l10n.lockDisableReason,
    );
    if (outcome == LockChange.noScreenLock) {
      messenger.showSnackBar(SnackBar(content: Text(l10n.lockNeedsScreenLock)));
    }
  }

  Widget _group(String title, List<Widget> rows) => Padding(
    padding: const EdgeInsets.only(bottom: EDriveTokens.space4),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(4, 0, 4, EDriveTokens.space2),
          child: Text(
            title,
            style: Theme.of(context).textTheme.titleSmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        Card(
          clipBehavior: Clip.antiAlias,
          child: Column(children: rows),
        ),
      ],
    ),
  );

  @override
  Widget build(BuildContext context) {
    final f = widget.features;
    return ListenableBuilder(
      listenable: Listenable.merge([
        widget.session,
        ?f.settings,
        ?f.lock,
        ?f.updates,
      ]),
      builder: (context, _) => _content(context),
    );
  }

  Widget _content(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final scheme = Theme.of(context).colorScheme;
    final f = widget.features;
    final c = widget.session.credentials;
    final reachable = widget.session.reachable;
    final updates = f.updates;
    final newVersion = updates?.newVersion;
    // A column in a scroll view rather than a lazy list: it is short, and every row exists for screen readers.
    return SingleChildScrollView(
      padding: const EdgeInsets.all(EDriveTokens.space4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _group(l10n.accountInstance, [
            ListTile(
              leading: const Icon(Icons.dns_outlined),
              title: Text(
                c?.baseUrl.toString() ?? '',
                key: const Key('instance-url'),
              ),
              subtitle: Text(
                switch (reachable) {
                  null => l10n.accountChecking,
                  true => l10n.accountConnected,
                  false => l10n.accountUnreachable,
                },
                key: const Key('connection-state'),
                style: TextStyle(
                  color: reachable == false ? scheme.error : null,
                ),
              ),
            ),
          ]),
          _group(l10n.accountBackup, [
            ListTile(
              key: const Key('account-backup'),
              leading: const Icon(Icons.cloud_upload_outlined),
              title: Text(l10n.uploadsSettings),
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
          ]),
          if (widget.shares case final shares?)
            _group(l10n.shareChannelName, [
              ShareDestinationTile(services: shares),
            ]),
          _group(l10n.accountApp, [
            if (f.settings case final settings?)
              ListTile(
                key: const Key('account-appearance'),
                leading: const Icon(Icons.dark_mode_outlined),
                title: Text(l10n.accountAppearance),
                subtitle: Text(_themeName(l10n, settings.themeMode)),
                onTap: () => _pickTheme(settings),
              ),
            ListTile(
              leading: const Icon(Icons.sd_storage_outlined),
              title: Text(l10n.accountCache),
              subtitle: Text(
                _cacheBytes == null
                    ? l10n.accountChecking
                    : formatBytes(l10n, _cacheBytes!),
                key: const Key('cache-size'),
              ),
              trailing: TextButton(
                key: const Key('cache-clear'),
                onPressed: (_cacheBytes ?? 0) > 0 ? _clearCache : null,
                child: Text(l10n.accountClear),
              ),
            ),
            if (f.device case final device?)
              ListTile(
                key: const Key('account-notifications'),
                leading: const Icon(Icons.notifications_outlined),
                title: Text(l10n.accountNotifications),
                subtitle: Text(l10n.accountNotificationsHint),
                onTap: device.openNotificationSettings,
              ),
          ]),
          if (f.lock case final lock?)
            _group(l10n.accountSecurity, [
              SwitchListTile(
                key: const Key('app-lock'),
                secondary: const Icon(Icons.lock_outline),
                title: Text(l10n.accountLock),
                subtitle: Text(l10n.accountLockHint),
                value: lock.enabled,
                onChanged: (on) => _setLock(lock, on),
              ),
            ]),
          _group(l10n.accountAbout, [
            if (updates != null)
              ListTile(
                leading: const Icon(Icons.info_outline),
                title: Text(l10n.accountVersion(updates.installed ?? '…')),
              ),
            if (updates != null && newVersion != null)
              ListTile(
                key: const Key('account-update'),
                leading: Icon(
                  Icons.system_update,
                  color: scheme.onPrimaryContainer,
                ),
                title: Text(l10n.updateTo(newVersion)),
                trailing: const Icon(Icons.chevron_right),
                onTap: () => UpdateScreen.open(context, updates),
              ),
            ListTile(
              key: const Key('account-licences'),
              leading: const Icon(Icons.description_outlined),
              title: Text(l10n.accountLicences),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => showLicensePage(
                context: context,
                useRootNavigator: true,
                applicationName: l10n.appTitle,
                applicationVersion: updates?.installed,
              ),
            ),
          ]),
          OutlinedButton.icon(
            key: const Key('unpair'),
            onPressed: _busy ? null : _unpair,
            style: OutlinedButton.styleFrom(foregroundColor: scheme.error),
            icon: const Icon(Icons.link_off),
            label: Text(l10n.accountUnpair),
          ),
        ],
      ),
    );
  }
}
