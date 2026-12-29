import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import 'manual_entry_screen.dart';
import 'pair_controller.dart';
import 'pairing_flow.dart';
import 'qr_scanner.dart';
import 'viewfinder.dart';

/// First screen of an unpaired phone: a dark camera viewfinder, the instructions, and a bottom panel that follows the
/// pairing (recognised, waiting for the owner, refused, expired, failed).
class PairScreen extends StatelessWidget {
  const PairScreen({
    super.key,
    required this.controller,
    required this.scanner,
    this.reason = UnpairedReason.none,
  });

  final PairController controller;
  final QrScanner scanner;
  final UnpairedReason reason;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final dark = EDriveColors.dark;
    return Theme(
      data: Theme.of(context).copyWith(brightness: Brightness.dark),
      child: Scaffold(
        backgroundColor: Colors.black,
        body: Stack(
          fit: StackFit.expand,
          children: [
            scanner.build(context, controller.onQrDetected),
            // Keeps the text readable on any camera picture.
            const DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [
                    Color(0xCC000000),
                    Color(0x33000000),
                    Color(0xCC000000),
                  ],
                  stops: [0, 0.5, 1],
                ),
              ),
            ),
            SafeArea(
              child: ListenableBuilder(
                listenable: controller,
                // Scrolls only when large text leaves no room.
                builder: (context, _) => CustomScrollView(
                  slivers: [
                    SliverFillRemaining(
                      hasScrollBody: false,
                      child: Column(
                        children: [
                          Padding(
                            padding: const EdgeInsets.fromLTRB(24, 24, 24, 0),
                            child: Column(
                              children: [
                                Text(
                                  l10n.pairTitle,
                                  textAlign: TextAlign.center,
                                  style: Theme.of(context)
                                      .textTheme
                                      .headlineSmall
                                      ?.copyWith(
                                        color: Colors.white,
                                        fontWeight: FontWeight.w600,
                                      ),
                                ),
                                const SizedBox(height: 8),
                                Text(
                                  l10n.pairInstruction,
                                  textAlign: TextAlign.center,
                                  style: const TextStyle(
                                    color: Colors.white70,
                                    height: 1.4,
                                  ),
                                ),
                                if (reason == UnpairedReason.revoked) ...[
                                  const SizedBox(height: 12),
                                  _Banner(
                                    text: l10n.pairRevoked,
                                    background: dark.warnSoft,
                                    foreground: dark.warnText,
                                  ),
                                ],
                                if (controller.invalidScan) ...[
                                  const SizedBox(height: 12),
                                  _Banner(
                                    key: const Key('invalid-scan'),
                                    text: l10n.pairInvalidQr,
                                    background: dark.dangerSoft,
                                    foreground: dark.dangerText,
                                  ),
                                ],
                              ],
                            ),
                          ),
                          const Spacer(),
                          const Viewfinder(),
                          const Spacer(),
                          AnimatedSwitcher(
                            duration: const Duration(milliseconds: 200),
                            child: controller.scanning
                                ? _ScanActions(
                                    key: const Key('scan-actions'),
                                    controller: controller,
                                    scanner: scanner,
                                  )
                                : _StatusSheet(
                                    key: const Key('status-sheet'),
                                    controller: controller,
                                  ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Banner extends StatelessWidget {
  const _Banner({
    super.key,
    required this.text,
    required this.background,
    required this.foreground,
  });

  final String text;
  final Color background;
  final Color foreground;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: background,
        borderRadius: BorderRadius.circular(EDriveTokens.radius),
      ),
      child: Text(
        text,
        style: TextStyle(color: foreground),
        textAlign: TextAlign.center,
      ),
    );
  }
}

/// Torch button and the manual entry link, under the viewfinder.
class _ScanActions extends StatelessWidget {
  const _ScanActions({
    super.key,
    required this.controller,
    required this.scanner,
  });

  final PairController controller;
  final QrScanner scanner;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ListenableBuilder(
            listenable: scanner,
            builder: (context, _) => IconButton.filledTonal(
              key: const Key('torch'),
              tooltip: l10n.pairTorch,
              onPressed: scanner.torchAvailable ? scanner.toggleTorch : null,
              isSelected: scanner.torchOn,
              style: IconButton.styleFrom(
                backgroundColor: scanner.torchOn
                    ? EDriveColors.dark.accentSoft
                    : Colors.white24,
                foregroundColor: scanner.torchOn
                    ? EDriveColors.dark.accentText
                    : Colors.white,
                disabledForegroundColor: Colors.white38,
                minimumSize: const Size(56, 56),
              ),
              icon: Icon(
                scanner.torchOn
                    ? Icons.flashlight_on
                    : Icons.flashlight_off_outlined,
              ),
            ),
          ),
          const SizedBox(height: 8),
          TextButton(
            key: const Key('enter-by-hand'),
            style: TextButton.styleFrom(
              foregroundColor: EDriveColors.dark.accentText,
            ),
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => ManualEntryScreen(controller: controller),
              ),
            ),
            child: Text(l10n.pairEnterByHand),
          ),
        ],
      ),
    );
  }
}

/// Bottom panel while a pairing is in progress or over.
class _StatusSheet extends StatelessWidget {
  const _StatusSheet({super.key, required this.controller});

  final PairController controller;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final c = EDriveColors.dark;
    final state = controller.state;

    final Widget content;
    switch (state) {
      case PairingConnecting(:final link):
        content = _Progress(
          text: l10n.pairConnecting(link.host),
          onCancel: controller.reset,
        );
      case PairingWaiting(:final link, :final info):
        content = _Progress(
          title: l10n.pairRecognised(link.host, info.version),
          text: l10n.pairWaiting,
          onCancel: controller.reset,
        );
      case PairingApproved():
        content = const Center(child: CircularProgressIndicator());
      case PairingDenied():
        content = _Message(
          text: l10n.pairDenied,
          onScanAgain: controller.reset,
        );
      case PairingExpired():
        content = _Message(
          text: l10n.pairExpired,
          onScanAgain: controller.reset,
        );
      case PairingFailed(:final problem):
        content = _Message(
          text: _problemText(l10n, problem),
          onScanAgain: controller.reset,
        );
      case PairingIdle():
        content = const SizedBox.shrink();
    }

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(24, 20, 24, 24),
      decoration: BoxDecoration(
        color: c.surface,
        borderRadius: const BorderRadius.vertical(
          top: Radius.circular(EDriveTokens.radiusXl),
        ),
      ),
      child: DefaultTextStyle.merge(
        style: TextStyle(color: c.text),
        child: content,
      ),
    );
  }

  static String _problemText(AppLocalizations l10n, PairingProblem p) =>
      switch (p) {
        PairingProblem.invalidCode => l10n.pairProblemInvalidCode,
        PairingProblem.rateLimited => l10n.pairProblemRateLimited,
        PairingProblem.network => l10n.pairProblemNetwork,
        PairingProblem.collected => l10n.pairProblemCollected,
        PairingProblem.unexpected => l10n.pairProblemUnexpected,
      };
}

class _Progress extends StatelessWidget {
  const _Progress({this.title, required this.text, required this.onCancel});

  final String? title;
  final String text;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final c = EDriveColors.dark;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (title != null) ...[
          Row(
            children: [
              Icon(Icons.check_circle, color: c.ok, size: 20),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  title!,
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
        ],
        Row(
          children: [
            const SizedBox(
              width: 20,
              height: 20,
              child: CircularProgressIndicator(strokeWidth: 2.5),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(text, style: TextStyle(color: c.text2)),
            ),
          ],
        ),
        const SizedBox(height: 12),
        Align(
          alignment: Alignment.centerRight,
          child: TextButton(
            key: const Key('cancel'),
            style: TextButton.styleFrom(foregroundColor: c.accentText),
            onPressed: onCancel,
            child: Text(l10n.pairCancel),
          ),
        ),
      ],
    );
  }
}

class _Message extends StatelessWidget {
  const _Message({required this.text, required this.onScanAgain});

  final String text;
  final VoidCallback onScanAgain;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          text,
          style: TextStyle(color: EDriveColors.dark.text2, height: 1.4),
        ),
        const SizedBox(height: 16),
        FilledButton(
          key: const Key('scan-again'),
          onPressed: onScanAgain,
          child: Text(l10n.pairScanAgain),
        ),
      ],
    );
  }
}
