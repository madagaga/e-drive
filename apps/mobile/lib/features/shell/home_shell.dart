import 'package:flutter/material.dart';

import '../../core/backup/backup_services.dart';
import '../../core/session.dart';
import '../../core/share/share_services.dart';
import '../../l10n/gen/app_localizations.dart';
import '../backup/uploads_page.dart';
import '../browse/download_bar.dart';
import '../browse/home_page.dart';
import '../browse/photos_page.dart';
import '../browse/services.dart';
import 'account_page.dart';

/// The app once paired: Home, Photos, Uploads and Account behind a bottom bar.
class HomeShell extends StatefulWidget {
  const HomeShell({
    super.key,
    required this.session,
    required this.backup,
    required this.deviceName,
    required this.browse,
    this.shares,
    this.features = const AppFeatures(),
  });

  final Session session;
  final BackupServices backup;
  final Future<String> Function() deviceName;
  final BrowseServices Function() browse;
  final ShareServices? shares;
  final AppFeatures features;

  @override
  State<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends State<HomeShell> {
  int _index = 0;
  late final BrowseServices _browse = widget.browse();

  /// The screens opened from Home stay above the bottom bar.
  final GlobalKey<NavigatorState> _home = GlobalKey<NavigatorState>();

  @override
  void dispose() {
    _browse.dispose();
    super.dispose();
  }

  void _select(int i) {
    if (i == 0 && _index == 0) {
      _home.currentState?.popUntil((r) => r.isFirst);
    }
    setState(() => _index = i);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final pages = <Widget>[
      NavigatorPopHandler(
        enabled: _index == 0,
        onPopWithResult: (_) => _home.currentState?.maybePop(),
        child: Navigator(
          key: _home,
          onGenerateRoute: (_) => MaterialPageRoute<void>(
            builder: (_) =>
                HomePage(services: _browse, updates: widget.features.updates),
          ),
        ),
      ),
      PhotosPage(services: _browse, active: _index == 1),
      UploadsPage(
        services: widget.backup,
        deviceName: widget.deviceName,
        active: _index == 2,
        shares: widget.shares,
      ),
      AccountPage(
        session: widget.session,
        backup: widget.backup,
        deviceName: widget.deviceName,
        shares: widget.shares,
        thumbnails: _browse.thumbnails,
        features: widget.features,
        active: _index == 3,
      ),
    ];
    return Scaffold(
      body: SafeArea(
        child: Column(
          children: [
            Expanded(
              child: IndexedStack(index: _index, children: pages),
            ),
            DownloadBar(downloads: _browse.downloads),
          ],
        ),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: _select,
        destinations: [
          NavigationDestination(
            icon: const Icon(Icons.home_outlined),
            selectedIcon: const Icon(Icons.home),
            label: l10n.navHome,
          ),
          NavigationDestination(
            icon: const Icon(Icons.photo_outlined),
            selectedIcon: const Icon(Icons.photo),
            label: l10n.navPhotos,
          ),
          NavigationDestination(
            icon: const Icon(Icons.cloud_upload_outlined),
            selectedIcon: const Icon(Icons.cloud_upload),
            label: l10n.navUploads,
          ),
          NavigationDestination(
            icon: const Icon(Icons.account_circle_outlined),
            selectedIcon: const Icon(Icons.account_circle),
            label: l10n.navAccount,
          ),
        ],
      ),
    );
  }
}
