import 'package:flutter/material.dart';

import '../../core/library/models.dart';
import '../../core/library/thumbnails.dart';
import 'format.dart';

/// The picture of a file, or its icon. Asks for it when built, gives up when disposed, and decodes it at the size it is
/// shown, not at the size it was stored.
class Thumbnail extends StatefulWidget {
  const Thumbnail({
    super.key,
    required this.source,
    required this.item,
    this.iconSize = 28,
  });

  final ThumbnailSource source;
  final FileItem item;
  final double iconSize;

  @override
  State<Thumbnail> createState() => _ThumbnailState();
}

class _ThumbnailState extends State<Thumbnail> {
  ImageProvider? _image;
  ThumbHandle? _handle;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(Thumbnail old) {
    super.didUpdateWidget(old);
    if (old.item.key != widget.item.key ||
        old.item.thumbKey != widget.item.thumbKey) {
      _handle?.cancel();
      _handle = null;
      _image = null;
      _load();
    }
  }

  void _load() {
    final item = widget.item;
    if (!item.hasThumbnail) return;
    final known = widget.source.peek(item);
    if (known != null) {
      _image = known;
      return;
    }
    final handle = _handle = widget.source.request(item);
    handle.future.then((image) {
      if (mounted && _handle == handle && image != null) {
        setState(() => _image = image);
      }
    });
  }

  @override
  void dispose() {
    _handle?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final placeholder = ColoredBox(
      color: scheme.surfaceContainerHigh,
      child: Center(
        child: Icon(
          itemIcon(widget.item),
          size: widget.iconSize,
          color: scheme.onSurfaceVariant,
        ),
      ),
    );
    final image = _image;
    if (image == null) return placeholder;
    return LayoutBuilder(
      builder: (context, box) {
        final dpr = MediaQuery.devicePixelRatioOf(context);
        final side = box.biggest.longestSide;
        return Image(
          image: side.isFinite && side > 0
              ? ResizeImage(image, height: (side * dpr).round())
              : image,
          fit: BoxFit.cover,
          width: double.infinity,
          height: double.infinity,
          gaplessPlayback: true,
          excludeFromSemantics: true,
          errorBuilder: (_, _, _) => placeholder,
        );
      },
    );
  }
}
