import 'package:flutter/material.dart';

import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'lock_controller.dart';

/// Covers the app until the user authenticates.
class LockScreen extends StatefulWidget {
  const LockScreen({super.key, required this.lock});

  final LockController lock;

  @override
  State<LockScreen> createState() => _LockScreenState();
}

class _LockScreenState extends State<LockScreen> {
  late int _asked;

  @override
  void initState() {
    super.initState();
    _asked = widget.lock.promptRequests;
    widget.lock.addListener(_onLock);
    WidgetsBinding.instance.addPostFrameCallback((_) => _unlock());
  }

  void _onLock() {
    if (widget.lock.promptRequests == _asked) return;
    _asked = widget.lock.promptRequests;
    _unlock();
  }

  void _unlock() {
    if (!mounted) return;
    widget.lock.unlock(AppLocalizations.of(context).lockReason);
  }

  @override
  void dispose() {
    widget.lock.removeListener(_onLock);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final theme = Theme.of(context);
    return Scaffold(
      key: const Key('lock-screen'),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(EDriveTokens.space5),
            child: ListenableBuilder(
              listenable: widget.lock,
              builder: (context, _) {
                final gone = widget.lock.noScreenLock;
                return Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      Icons.lock_outline,
                      size: 48,
                      color: theme.colorScheme.onPrimaryContainer,
                    ),
                    const SizedBox(height: EDriveTokens.space4),
                    Text(
                      gone ? l10n.lockGoneTitle : l10n.lockTitle,
                      textAlign: TextAlign.center,
                      style: theme.textTheme.titleLarge,
                    ),
                    if (gone) ...[
                      const SizedBox(height: EDriveTokens.space2),
                      Text(l10n.lockGoneBody, textAlign: TextAlign.center),
                    ],
                    const SizedBox(height: EDriveTokens.space5),
                    FilledButton(
                      key: Key(gone ? 'lock-give-up' : 'unlock'),
                      onPressed: gone ? widget.lock.giveUp : _unlock,
                      child: Text(gone ? l10n.lockContinue : l10n.lockUnlock),
                    ),
                  ],
                );
              },
            ),
          ),
        ),
      ),
    );
  }
}
