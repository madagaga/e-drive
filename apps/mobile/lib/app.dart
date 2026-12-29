import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import 'core/app_settings.dart';
import 'core/backup/backup_remote.dart';
import 'core/backup/backup_services.dart';
import 'core/backup/backup_settings.dart';
import 'core/backup/backup_store.dart';
import 'core/backup/backup_worker.dart';
import 'core/credentials.dart';
import 'core/device_platform.dart';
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
import 'core/update/update_controller.dart';
import 'core/update/update_source.dart';
import 'features/browse/services.dart';
import 'features/lock/authenticator.dart';
import 'features/lock/lock_controller.dart';
import 'features/lock/lock_screen.dart';
import 'features/pairing/http_pairing_backend.dart';
import 'features/pairing/pair_controller.dart';
import 'features/pairing/pair_screen.dart';
import 'features/pairing/pairing_flow.dart';
import 'features/pairing/qr_scanner.dart';
import 'features/share/share_coordinator.dart';
import 'features/shell/account_page.dart';
import 'features/shell/home_shell.dart';
import 'features/update/update_panel.dart';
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
    this.settings,
    this.device,
    this.authenticator,
    this.updateSource,
    this.clock,
  });

  factory EDriveApp.production(
    BackupStore backupStore,
    ShareStore shareStore,
    AppSettings settings,
  ) {
    final session = Session(store: SecureCredentialsStore());
    final files = ChannelDeviceFiles();
    return EDriveApp(
      settings: settings,
      device: ChannelDevicePlatform(),
      authenticator: LocalAuthenticator(),
      updateSource: () {
        final client = session.client;
        return client == null ? null : HttpUpdateSource(client);
      },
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

  /// Appearance, lock and dismissed update. With [device], what makes the lock ([authenticator]) and the update
  /// ([updateSource]) work; each is left out when null.
  final AppSettings? settings;
  final DevicePlatform? device;
  final Authenticator? authenticator;
  final UpdateSource? Function()? updateSource;
  final DateTime Function()? clock;

  @override
  State<EDriveApp> createState() => _EDriveAppState();
}

class _EDriveAppState extends State<EDriveApp> with WidgetsBindingObserver {
  late final PairController _pairing;
  StreamSubscription<Uri>? _linkSub;
  SessionPhase? _lastPhase;
  final GlobalKey<NavigatorState> _navigator = GlobalKey<NavigatorState>();
  ShareCoordinator? _sharing;
  LockController? _lock;
  UpdateController? _updates;

  /// A pairing link that arrived while the app was locked.
  Uri? _heldLink;

  /// Navigator of the screen shown while the app is too old.
  final GlobalKey<NavigatorState> _tooOld = GlobalKey<NavigatorState>();

  @override
  void initState() {
    super.initState();
    // Before the MaterialApp is built, so that this observer hears the back button first.
    WidgetsBinding.instance.addObserver(this);
    _startFeatures();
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

  void _startFeatures() {
    final settings = widget.settings;
    final device = widget.device;
    if (settings == null || device == null) return;
    final authenticator = widget.authenticator;
    if (authenticator != null) {
      final lock = _lock = LockController(
        settings: settings,
        device: device,
        authenticator: authenticator,
        clock: widget.clock,
      );
      lock.addListener(_onLock);
      unawaited(lock.start().catchError((_) {}));
    }
    final source = widget.updateSource;
    if (source != null) {
      final updates = _updates = UpdateController(
        device: device,
        source: source,
        settings: settings,
        clock: widget.clock,
      );
      unawaited(updates.clearLeftovers());
    }
    unawaited(device.setNightMode(settings.themeMode.name).catchError((_) {}));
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
      unawaited(_updates?.reset());
    }
    if (_lastPhase != SessionPhase.paired &&
        widget.session.phase == SessionPhase.paired) {
      unawaited(_updates?.check());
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
    if (_lock?.wouldLock ?? false) {
      _heldLink = uri;
      return;
    }
    _lastLink = uri;
    _pairing.onDeepLink(uri);
  }

  Uri? _lastLink;

  void _onLock() {
    if (_lock!.locked) {
      FocusManager.instance.primaryFocus?.unfocus();
      return;
    }
    final link = _heldLink;
    _heldLink = null;
    if (link != null) _onLink(link);
  }

  // The backup worker may have found the token revoked while the app was away: check again on return.
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.hidden ||
        state == AppLifecycleState.paused) {
      _lock?.onHidden();
    }
    if (state != AppLifecycleState.resumed) return;
    _lock?.onResumed();
    _reveal();
    if (widget.session.phase == SessionPhase.paired) {
      unawaited(widget.session.verify());
      unawaited(_updates?.resumed());
      unawaited(_updates?.checkIfDue());
    }
  }

  /// Removes the native cover once the frame that may be shown (the app or the lock screen) is drawn.
  void _reveal() {
    final device = widget.device;
    if (device == null || !(_lock?.enabled ?? false)) return;
    final binding = WidgetsBinding.instance;
    binding.addPostFrameCallback((_) {
      binding.addPostFrameCallback((_) {
        unawaited(device.reveal().catchError((_) {}));
      });
      binding.scheduleFrame();
    });
    binding.scheduleFrame();
  }

  bool get _isTooOld =>
      widget.session.phase == SessionPhase.paired &&
      (_updates?.tooOld ?? false);

  /// Back must not reach the screens hidden behind the lock or the "too old" screen.
  @override
  Future<bool> didPopRoute() async {
    if (_lock?.locked ?? false) return true;
    if (!_isTooOld) return false;
    final handled = await _tooOld.currentState?.maybePop() ?? false;
    if (!handled) await SystemNavigator.pop();
    return true;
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
    _lock?.dispose();
    _updates?.dispose();
    super.dispose();
  }

  /// The app, or what covers it: the lock screen, or the "too old" screen. The app stays built underneath, so that
  /// what arrived meanwhile (a share) is still there.
  Widget _gate(BuildContext context, Widget child) => ListenableBuilder(
    listenable: Listenable.merge([widget.session, ?_lock, ?_updates]),
    builder: (context, _) {
      final lock = _lock;
      final locked = lock?.locked ?? false;
      final tooOld = !locked && _isTooOld;
      final hidden = locked || tooOld;
      final dark = Theme.of(context).brightness == Brightness.dark;
      return AnnotatedRegion<SystemUiOverlayStyle>(
        // The status bar follows the theme of the app, which may differ from the phone's.
        value: (dark ? SystemUiOverlayStyle.light : SystemUiOverlayStyle.dark)
            .copyWith(statusBarColor: Colors.transparent),
        child: Stack(
          fit: StackFit.expand,
          children: [
            Offstage(
              offstage: hidden,
              child: ExcludeFocus(
                excluding: hidden,
                child: TickerMode(enabled: !hidden, child: child),
              ),
            ),
            if (locked) LockScreen(lock: lock!),
            // A navigator of its own, for its dialogs.
            if (tooOld)
              HeroControllerScope.none(
                child: Navigator(
                  key: _tooOld,
                  onGenerateRoute: (_) => MaterialPageRoute<void>(
                    builder: (_) => TooOldScreen(
                      updates: _updates!,
                      session: widget.session,
                    ),
                  ),
                ),
              ),
          ],
        ),
      );
    },
  );

  @override
  Widget build(BuildContext context) {
    final settings = widget.settings;
    return ListenableBuilder(
      listenable: Listenable.merge([?settings]),
      builder: (context, _) => _app(settings?.themeMode ?? ThemeMode.system),
    );
  }

  Widget _app(ThemeMode themeMode) {
    return MaterialApp(
      navigatorKey: _navigator,
      onGenerateTitle: (context) => AppLocalizations.of(context).appTitle,
      theme: EDriveTheme.light,
      darkTheme: EDriveTheme.dark,
      themeMode: themeMode,
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      builder: (context, child) => _gate(context, child!),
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
            features: AppFeatures(
              settings: widget.settings,
              device: widget.device,
              lock: _lock,
              updates: _updates,
            ),
          ),
        },
      ),
    );
  }
}
