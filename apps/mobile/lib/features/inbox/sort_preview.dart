import 'package:flutter/material.dart';

import '../../core/library/models.dart';
import '../../core/library/thumbnails.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../browse/format.dart';
import '../browse/services.dart';

/// The current entry, large: its picture, its video, or an icon. Give it a key per entry.
class SortPreview extends StatelessWidget {
  const SortPreview({super.key, required this.services, required this.item});

  final BrowseServices services;
  final FileItem item;

  @override
  Widget build(BuildContext context) => ClipRRect(
    borderRadius: BorderRadius.circular(EDriveTokens.radiusXl),
    child: ColoredBox(
      color: Theme.of(context).colorScheme.surfaceContainerHigh,
      child: SizedBox.expand(
        child: item.isVideo
            ? _Video(services: services, item: item)
            : _Picture(services: services, item: item),
      ),
    ),
  );
}

/// The large thumbnail, over the small one while it loads or when there is none; else the icon of the file.
class _Picture extends StatefulWidget {
  const _Picture({required this.services, required this.item});

  final BrowseServices services;
  final FileItem item;

  @override
  State<_Picture> createState() => _PictureState();
}

class _PictureState extends State<_Picture> {
  final List<ThumbHandle> _handles = [];
  ImageProvider? _small;
  ImageProvider? _large;

  @override
  void initState() {
    super.initState();
    if (!widget.item.hasThumbnail) return;
    _load(false, (image) => _small = image);
    _load(true, (image) => _large = image);
  }

  void _load(bool large, void Function(ImageProvider) set) {
    final source = widget.services.thumbnails;
    final known = source.peek(widget.item, large: large);
    if (known != null) return set(known);
    final handle = source.request(widget.item, large: large);
    _handles.add(handle);
    handle.future.then((image) {
      if (mounted && image != null) setState(() => set(image));
    });
  }

  @override
  void dispose() {
    for (final h in _handles) {
      h.cancel();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final icon = Center(
      child: FittedBox(
        fit: BoxFit.scaleDown,
        child: Icon(
          itemIcon(widget.item),
          size: 96,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
        ),
      ),
    );
    final image = _large ?? _small;
    if (image == null) return icon;
    return Image(
      image: image,
      fit: BoxFit.contain,
      gaplessPlayback: true,
      semanticLabel: widget.item.name,
      errorBuilder: (_, _, _) => icon,
    );
  }
}

/// The poster of a video; the player starts on demand, so passing through does not stream it.
class _Video extends StatefulWidget {
  const _Video({required this.services, required this.item});

  final BrowseServices services;
  final FileItem item;

  @override
  State<_Video> createState() => _VideoState();
}

class _VideoState extends State<_Video> {
  bool _playing = false;

  @override
  Widget build(BuildContext context) {
    final services = widget.services;
    if (_playing) {
      return ColoredBox(
        color: Colors.black,
        child: services.video(
          context,
          services.api.contentUri(widget.item),
          services.api.headers,
          active: true,
          onError: () => services.verifySession?.call(),
        ),
      );
    }
    return Stack(
      fit: StackFit.expand,
      children: [
        _Picture(services: services, item: widget.item),
        Center(
          child: IconButton.filled(
            key: const Key('sort-play'),
            tooltip: AppLocalizations.of(context).play,
            iconSize: 40,
            icon: const Icon(Icons.play_arrow),
            onPressed: () => setState(() => _playing = true),
          ),
        ),
      ],
    );
  }
}
