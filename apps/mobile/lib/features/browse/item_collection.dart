import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import 'open.dart';
import 'services.dart';
import 'widgets.dart';

/// A complete (not paged) list of files, as a grid or a list: folders, favourites, albums, search results.
class ItemCollection extends StatelessWidget {
  const ItemCollection({
    super.key,
    required this.services,
    required this.items,
    required this.grid,
    this.showLocation = false,
    this.onFolder,
  });

  final BrowseServices services;
  final List<FileItem> items;
  final bool grid;
  final bool showLocation;

  /// Replaces what a tap on a folder does.
  final ValueChanged<FileItem>? onFolder;

  void _open(BuildContext context, FileItem item) {
    if (item.isFolder && onFolder != null) return onFolder!(item);
    openItem(context, services, FixedItems(items), item);
  }

  @override
  Widget build(BuildContext context) {
    if (!grid) {
      return ListView.builder(
        physics: const AlwaysScrollableScrollPhysics(),
        itemExtent: listTileExtent(context),
        itemCount: items.length,
        itemBuilder: (context, i) => FileTile(
          key: ValueKey(items[i].key),
          services: services,
          item: items[i],
          showLocation: showLocation,
          onTap: () => _open(context, items[i]),
        ),
      );
    }
    return LayoutBuilder(
      builder: (context, box) => GridView.builder(
        physics: const AlwaysScrollableScrollPhysics(),
        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: gridColumns(box.maxWidth),
          mainAxisSpacing: gridGap,
          crossAxisSpacing: gridGap,
        ),
        itemCount: items.length,
        itemBuilder: (context, i) => GridItem(
          key: ValueKey(items[i].key),
          services: services,
          item: items[i],
          onTap: () => _open(context, items[i]),
        ),
      ),
    );
  }
}
