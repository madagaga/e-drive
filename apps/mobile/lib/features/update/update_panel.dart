import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../core/update/update_controller.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../browse/format.dart';
import '../shell/unpair.dart';

/// The update, from the explanation to the installer: used by [UpdateScreen] and [TooOldScreen].
class UpdatePanel extends StatelessWidget {
  const UpdatePanel({super.key, required this.updates});

  final UpdateController updates;

  static String problemText(AppLocalizations l10n, UpdateProblem p) =>
      switch (p) {
        UpdateProblem.noSpace => l10n.updateNoSpace,
        UpdateProblem.network => l10n.updateNetwork,
        UpdateProblem.corrupted => l10n.updateCorrupted,
        UpdateProblem.wrongPackage => l10n.updateWrongPackage,
        UpdateProblem.wrongSignature => l10n.updateWrongSignature,
        UpdateProblem.notNewer => l10n.updateNotNewer,
        UpdateProblem.unreadable => l10n.updateUnreadable,
      };

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: updates,
    builder: (context, _) {
      final l10n = AppLocalizations.of(context);
      final scheme = Theme.of(context).colorScheme;
      final version = updates.newVersion;
      const gap = SizedBox(height: EDriveTokens.space3);
      final List<Widget> children;
      if (version == null) {
        children = [Text(l10n.updateNone, textAlign: TextAlign.center)];
      } else {
        final size = formatBytes(l10n, updates.info!.size!);
        children = switch (updates.phase) {
          UpdatePhase.downloading => [
            LinearProgressIndicator(value: updates.progress),
            gap,
            Text(
              l10n.downloadProgress(formatBytes(l10n, updates.received), size),
              textAlign: TextAlign.center,
            ),
            gap,
            OutlinedButton(
              key: const Key('update-cancel'),
              onPressed: updates.cancel,
              child: Text(l10n.cancel),
            ),
          ],
          UpdatePhase.needsPermission => [
            Text(l10n.updateAllow, textAlign: TextAlign.center),
            gap,
            FilledButton(
              key: const Key('update-settings'),
              onPressed: updates.openInstallSettings,
              child: Text(l10n.backupOpenSettings),
            ),
            TextButton(onPressed: updates.cancel, child: Text(l10n.cancel)),
          ],
          UpdatePhase.idle => [
            Text(
              l10n.updateExplain(version, size),
              textAlign: TextAlign.center,
            ),
            if (updates.problem case final p?) ...[
              gap,
              Text(
                problemText(l10n, p),
                key: const Key('update-problem'),
                textAlign: TextAlign.center,
                style: TextStyle(color: scheme.error),
              ),
            ],
            gap,
            FilledButton(
              key: const Key('update-start'),
              onPressed: updates.start,
              child: Text(
                updates.problem == null ? l10n.updateStart : l10n.retry,
              ),
            ),
          ],
        };
      }
      return Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: children,
      );
    },
  );
}

class UpdateScreen extends StatelessWidget {
  const UpdateScreen({super.key, required this.updates});

  final UpdateController updates;

  static void open(BuildContext context, UpdateController updates) =>
      Navigator.of(context, rootNavigator: true).push(
        MaterialPageRoute<void>(builder: (_) => UpdateScreen(updates: updates)),
      );

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(AppLocalizations.of(context).updateTitle)),
    body: SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(EDriveTokens.space5),
        child: UpdatePanel(updates: updates),
      ),
    ),
  );
}

/// Replaces the app while the instance says it is too old. The backup keeps its queue and carries on.
class TooOldScreen extends StatelessWidget {
  const TooOldScreen({super.key, required this.updates, required this.session});

  final UpdateController updates;
  final Session session;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final theme = Theme.of(context);
    return Scaffold(
      key: const Key('too-old'),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(EDriveTokens.space5),
            child: ListenableBuilder(
              listenable: updates,
              builder: (context, _) => Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Icon(
                    Icons.system_update,
                    size: 48,
                    color: theme.colorScheme.onPrimaryContainer,
                  ),
                  const SizedBox(height: EDriveTokens.space4),
                  Text(
                    l10n.tooOldTitle,
                    textAlign: TextAlign.center,
                    style: theme.textTheme.titleLarge,
                  ),
                  const SizedBox(height: EDriveTokens.space2),
                  Text(
                    l10n.tooOldBody(
                      updates.installed ?? '',
                      updates.info?.minApp ?? '',
                    ),
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: EDriveTokens.space5),
                  UpdatePanel(updates: updates),
                  const SizedBox(height: EDriveTokens.space4),
                  TextButton(
                    key: const Key('too-old-check'),
                    onPressed: updates.check,
                    child: Text(l10n.tooOldCheckAgain),
                  ),
                  TextButton(
                    key: const Key('unpair'),
                    onPressed: () => confirmUnpair(context, session),
                    style: TextButton.styleFrom(
                      foregroundColor: theme.colorScheme.error,
                    ),
                    child: Text(l10n.accountUnpair),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
