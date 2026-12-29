import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import 'core/backup/backup_remote.dart';
import 'core/backup/backup_services.dart';
import 'core/backup/backup_settings.dart';
import 'core/backup/backup_store.dart';
import 'core/backup/backup_worker.dart';
import 'core/credentials.dart';
import 'core/library/device_files.dart';
import 'core/library/thumbnails.dart';
import 'core/library/library_api.dart';
import 'core/platform.dart';
import 'core/session.dart';
import 'core/share/share_platform.dart';
import 'core/share/share_scheduler.dart';
import 'core/share/share_services.dart';
import 'core/share/share_store.dart';
import 'core/share/share_worker.dart';
import 'features/browse/services.dart';
import 'features/pairing/http_pairing_backend.dart';
import 'features/pairing/pair_controller.dart';
import 'features/pairing/pair_screen.dart';
import 'features/pairing/pairing_flow.dart';
import 'features/pairing/qr_scanner.dart';
import 'features/share/share_coordinator.dart';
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
    required this.backup,
    required this.browse,
    this.clearCache,
    this.shares,
  });

  factory EDriveApp.production(BackupStore backupStore, ShareStore shareStore) {
    final session = Session(store: SecureCredentialsStore());
    final files = ChannelDeviceFiles();
    return EDriveApp(
      session: session,
      scanner: CameraQrScanner(),
      pairingBackend: HttpPairingBackend(),
      deviceName: phoneModelName,
      deepLinks: AppLinksDeepLinks(),
      backup: BackupServices.production(backupStore, () {
        final client = session.client;
        return client == null ? null : HttpBackupRemote(client);
      }),
      browse: () => BrowseServices.production(session, files),
      shares: ShareServices(
        store: shareStore,
        platform: ChannelSharePlatform(),
        scheduler: WorkmanagerShareScheduler(),
        backupSettings: BackupSettingsStore(backupStore),
        remote: () {
          final client = session.client;
          return client == null ? null : HttpBackupRemote(client);
        },
        library: () {
          final client = session.client;
          return client == null ? null : HttpLibraryApi(client);
        },
      ),
      clearCache: () async {
        await DiskCache(files.cacheDirectory).clear();
        PaintingBinding.instance.imageCache.clear();
      },
    );
  }

  final Session session;
  final QrScanner scanner;
  final PairingBackend pairingBackend;
  final Future<String> Function() deviceName;
  final DeepLinks deepLinks;
  final BackupServices backup;

  /// Builds what the browsing screens need, once paired.
  final BrowseServices Function() browse;

  /// Receiving files from the share sheet; null leaves it out.
  final ShareServices? shares;

  /// Forgets the thumbnails kept on the phone.
  final Future<void> Function()? clearCache;

  @override
  State<EDriveApp> createState() => _EDriveAppState();
}

class _EDriveAppState extends State<EDriveApp> with WidgetsBindingObserver {
  late final PairController _pairing;
  StreamSubscription<Uri>? _linkSub;
  SessionPhase? _lastPhase;
  final GlobalKey<NavigatorState> _navigator = GlobalKey<NavigatorState>();
  ShareCoordinator? _sharing;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _pairing = PairController(
      flow: PairingFlow(widget.pairingBackend),
      deviceName: widget.deviceName,
      onApproved: widget.session.completePairing,
    );
    widget.session.addListener(_onSession);
    unawaited(widget.session.start());
    final shares = widget.shares;
    if (shares != null) {
      _sharing = ShareCoordinator(
        services: shares,
        session: widget.session,
        navigator: _navigator,
        texts: () => shareNotificationTexts(workerStrings()),
      );
      unawaited(_sharing!.start());
    }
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
      _lastLink = null;
      // Screens opened on top (viewer, settings) belong to the pairing that just ended.
      _navigator.currentState?.popUntil((r) => r.isFirst);
      _sharing?.sessionEnded();
      final shares = widget.shares;
      if (shares != null) unawaited(shares.reset().catchError((_) {}));
      final clear = widget.clearCache;
      if (clear != null) unawaited(clear().catchError((_) {}));
      // Unpaired or revoked: stop the backup and forget its queue.
      unawaited(widget.backup.reset(notificationTexts(workerStrings())));
    }
    _lastPhase = widget.session.phase;
    // A share that arrived while the session was being read.
    _sharing?.show();
  }

  void _onLink(Uri uri) {
    // A link while paired is ignored: pairing another instance means unpairing first.
    if (widget.session.phase == SessionPhase.paired) return;
    // app_links can deliver the same link twice (initial link and stream, or a repeated intent). A pairing
    // code is single-use: claiming it again gets a 404 that would abort the pairing already under way.
    if (uri == _lastLink) return;
    _lastLink = uri;
    _pairing.onDeepLink(uri);
  }

  Uri? _lastLink;

  // The backup worker may have found the token revoked while the app was away: check again on return.
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed &&
        widget.session.phase == SessionPhase.paired) {
      unawaited(widget.session.verify());
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _sharing?.dispose();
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
      navigatorKey: _navigator,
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
          SessionPhase.paired => HomeShell(
            session: widget.session,
            backup: widget.backup,
            deviceName: widget.deviceName,
            browse: widget.browse,
            shares: widget.shares,
          ),
        },
      ),
    );
  }
}
