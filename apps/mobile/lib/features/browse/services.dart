import 'package:flutter/material.dart';

import '../../core/inbox/inbox_api.dart';
import '../../core/library/device_files.dart';
import '../../core/library/downloads.dart';
import '../../core/library/library_api.dart';
import '../../core/library/thumbnails.dart';
import '../../core/session.dart';
import 'video_view.dart';

/// Builds the player of a video; [active] is false for the pages beside the one on screen.
typedef VideoBuilder =
    Widget Function(
      BuildContext context,
      Uri url,
      Map<String, String> headers, {
      required bool active,
      required VoidCallback onError,
    });

/// Everything the browsing screens need, injected so tests can replace the server and the phone.
class BrowseServices {
  BrowseServices({
    required this.api,
    required this.thumbnails,
    required this.downloads,
    this.inbox,
    this.video = buildVideoView,
    this.clock = DateTime.now,
    this.verifySession,
  });

  factory BrowseServices.production(Session session, DeviceFiles files) {
    final api = HttpLibraryApi(session.client!);
    return BrowseServices(
      api: api,
      thumbnails: ThumbnailLoader(api, DiskCache(files.cacheDirectory)),
      downloads: DownloadManager(api, files),
      inbox: HttpInboxApi(session.client!),
      verifySession: session.verify,
    );
  }

  final LibraryApi api;
  final ThumbnailSource thumbnails;
  final DownloadManager downloads;

  /// Sorting of "To sort", the only thing the app changes on the instance while browsing.
  final InboxApi? inbox;
  final VideoBuilder video;
  final DateTime Function() clock;

  /// Checks the token after a failure that does not go through the API client (the player).
  final VoidCallback? verifySession;

  void dispose() {
    thumbnails.dispose();
    downloads.dispose();
  }
}
