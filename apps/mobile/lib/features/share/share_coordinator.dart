import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/backup/backup_scheduler.dart';
import '../../core/session.dart';
import '../../core/share/share_platform.dart';
import '../../core/share/share_services.dart';
import 'share_controller.dart';
import 'share_screen.dart';

/// Puts the confirmation screen on top of whatever is shown when another app shares files.
class ShareCoordinator {
  ShareCoordinator({
    required this.services,
    required this.session,
    required this.navigator,
    required this.texts,
  });

  final ShareServices services;
  final Session session;
  final GlobalKey<NavigatorState> navigator;
  final BackupNotificationTexts Function() texts;

  IncomingShare? _waiting;
  Route<void>? _route;
  ShareController? _controller;
  bool _disposed = false;

  Future<void> start() async {
    // Before any copy is made: what a crash left behind goes.
    try {
      await services.purgeOrphans();
      await services.resume(texts());
    } catch (_) {
      // Sharing still works; the next start tries again.
    }
    if (_disposed) return;
    services.platform.onShare = () => unawaited(_take());
    await _take();
  }

  Future<void> _take() async {
    final share = await services.platform.take();
    if (share == null || _disposed) return;
    _waiting = share;
    show();
  }

  /// Shows a share that is waiting, once the session is known and no copy is in progress.
  void show() {
    final share = _waiting;
    if (share == null || session.phase == SessionPhase.starting) return;
    if (_controller?.sending ?? false) return;
    final nav = navigator.currentState;
    if (nav == null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => show());
      WidgetsBinding.instance.ensureVisualUpdate();
      return;
    }
    _waiting = null;
    _remove();

    late final Route<void> route;
    if (session.phase == SessionPhase.paired) {
      final controller = ShareController(services, share);
      _controller = controller;
      route = MaterialPageRoute<void>(
        builder: (_) => ShareScreen(
          controller: controller,
          // Sent or cancelled: back to the app the user shared from.
          onClose: () => _close(route, leave: true),
        ),
      );
    } else {
      route = MaterialPageRoute<void>(
        builder: (_) =>
            ShareNotPairedScreen(onClose: () => _close(route, leave: false)),
      );
    }
    _route = route;
    unawaited(nav.push(route));
  }

  void _close(Route<void> route, {required bool leave}) {
    if (!identical(route, _route)) return;
    _remove();
    unawaited(services.platform.finish(leave: leave).catchError((_) {}));
    show();
  }

  void _remove() {
    final route = _route;
    final controller = _controller;
    _route = null;
    _controller = null;
    if (route != null && route.isActive) {
      // Screens opened from it (the destination picker) go with it.
      navigator.currentState?.popUntil((r) => identical(r, route));
      navigator.currentState?.removeRoute(route);
    }
    // After the frame that takes the screen away.
    if (controller != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => controller.dispose());
    }
  }

  /// The pairing ended: the screens on top are already gone.
  void sessionEnded() {
    final controller = _controller;
    _route = null;
    _controller = null;
    if (controller == null) return;
    // A copy in progress must not end up in the queue of the next pairing.
    unawaited(controller.cancel().catchError((_) {}));
    WidgetsBinding.instance.addPostFrameCallback((_) => controller.dispose());
  }

  void dispose() {
    _disposed = true;
    services.platform.onShare = null;
  }
}
