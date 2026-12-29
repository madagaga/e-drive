import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import 'details_screen.dart';
import 'folder_screen.dart';
import 'services.dart';
import 'viewer_screen.dart';

/// What a tap on an entry does. [source] is the list it is in: the viewer swipes through its pictures and videos.
void openItem(
  BuildContext context,
  BrowseServices services,
  ItemSource source,
  FileItem item,
) {
  if (item.isFolder) {
    openFolder(
      context,
      services,
      spaceId: item.spaceId,
      spaceName: item.spaceName ?? '',
      path: item.path,
    );
    return;
  }
  // Full screen: above the bottom bar.
  Navigator.of(context, rootNavigator: true).push(
    MaterialPageRoute<void>(
      builder: (_) => item.isMedia
          ? ViewerScreen(services: services, source: source, initial: item)
          : FileDetailsScreen(services: services, item: item),
    ),
  );
}

void openFolder(
  BuildContext context,
  BrowseServices services, {
  required String spaceId,
  required String spaceName,
  required String path,
}) {
  Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) => FolderScreen(
        services: services,
        spaceId: spaceId,
        spaceName: spaceName,
        path: path,
      ),
    ),
  );
}
