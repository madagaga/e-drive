import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import 'core/credentials.dart';
import 'core/platform.dart';
import 'core/session.dart';
import 'features/pairing/http_pairing_backend.dart';
import 'features/pairing/pair_controller.dart';
import 'features/pairing/pair_screen.dart';
import 'features/pairing/pairing_flow.dart';
import 'features/pairing/qr_scanner.dart';
import 'features/shell/home_shell.dart';
import 'l10n/gen/app_localizations.dart';
import 'theme/theme.dart';

/// Root widget: pair screen while the phone is not paired, the app once it is.
///
/// Everything with a side effect (storage, camera, deep links, HTTP) is injectable for the tests; [main] passes the
/// real ones.
class EDriveApp extends StatefulWidget {
  const EDriveApp({
    super.key,
    required this.session,
    required this.scanner,
    required this.pairingBackend,
    required this.deviceName,
    required this.deepLinks,
  });

  factory EDriveApp.production() => EDriveApp(
    session: Session(store: SecureCredentialsStore()),
    scanner: CameraQrScanner(),
    pairingBackend: HttpPairingBackend(),
    deviceName: phoneModelName,
    deepLinks: AppLinksDeepLinks(),
  );

  final Session session;
  final QrScanner scanner;
  final PairingBackend pairingBackend;
  final Future<String> Function() deviceName;
  final DeepLinks deepLinks;

  @override
  State<EDriveApp> createState() => _EDriveAppState();
}

class _EDriveAppState extends State<EDriveApp> {
  late final PairController _pairing;
  StreamSubscription<Uri>? _linkSub;
  SessionPhase? _lastPhase;

  @override
  void initState() {
    super.initState();
    _pairing = PairController(
      flow: PairingFlow(widget.pairingBackend),
      deviceName: widget.deviceName,
      onApproved: widget.session.completePairing,
    );
    widget.session.addListener(_onSession);
    unawaited(widget.session.start());
    _linkSub = widget.deepLinks.stream.listen(_onLink);
    unawaited(
      widget.deepLinks.initial().then((uri) {
        if (uri != null) _onLink(uri);
      }),
    );
  }

  void _onSession() {
    // Back at the pair screen (unpaired or revoked): start from the scanner again.
    if (_lastPhase == SessionPhase.paired &&
        widget.session.phase == SessionPhase.unpaired) {
      _pairing.reset();
    }
    _lastPhase = widget.session.phase;
  }

  void _onLink(Uri uri) {
    // A link while paired is ignored: pairing another instance means unpairing first.
    if (widget.session.phase == SessionPhase.paired) return;
    _pairing.onDeepLink(uri);
  }

  @override
  void dispose() {
    _linkSub?.cancel();
    widget.session.removeListener(_onSession);
    _pairing.dispose();
    widget.scanner.dispose();
    widget.session.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      onGenerateTitle: (context) => AppLocalizations.of(context).appTitle,
      theme: EDriveTheme.light,
      darkTheme: EDriveTheme.dark,
      themeMode: ThemeMode.system,
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      home: ListenableBuilder(
        listenable: widget.session,
        builder: (context, _) => switch (widget.session.phase) {
          SessionPhase.starting => const Scaffold(
            body: Center(child: CircularProgressIndicator()),
          ),
          SessionPhase.unpaired => PairScreen(
            controller: _pairing,
            scanner: widget.scanner,
            reason: widget.session.reason,
          ),
          SessionPhase.paired => HomeShell(session: widget.session),
        },
      ),
    );
  }
}
