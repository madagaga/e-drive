import 'package:flutter/material.dart';

import '../../core/library/loaders.dart';
import '../../core/library/models.dart';
import '../../core/library/thumbnails.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/theme.dart';
import '../../theme/tokens.dart';
import 'details_screen.dart';
import 'download_bar.dart';
import 'format.dart';
import 'services.dart';
import 'thumbnail.dart';

/// Full screen pictures and videos of a list: swipe between them, pinch to zoom.
class ViewerScreen extends StatefulWidget {
  const ViewerScreen({
    super.key,
    required this.services,
    required this.source,
    required this.initial,
  });

  final BrowseServices services;
  final ItemSource source;
  final FileItem initial;

  @override
  State<ViewerScreen> createState() => _ViewerScreenState();
}

class _ViewerScreenState extends State<ViewerScreen> {
  late List<FileItem> _media = _mediaOf(widget.source);
  late int _index;
  late final PageController _pages;
  bool _zoomed = false;
  int _pointers = 0;

  static List<FileItem> _mediaOf(ItemSource s) => [
    for (final i in s.items)
      if (i.isMedia) i,
  ];

  @override
  void initState() {
    super.initState();
    var i = _media.indexWhere((m) => m.key == widget.initial.key);
    if (i < 0) {
      _media = [widget.initial];
      i = 0;
    }
    _index = i;
    _pages = PageController(initialPage: i);
    widget.source.addListener(_onSource);
    _maybeLoadMore();
  }

  void _onSource() {
    final media = _mediaOf(widget.source);
    // A refresh underneath must not move the pictures around: only take what extends the list.
    if (media.length <= _media.length) return;
    for (var i = 0; i < _media.length; i++) {
      if (media[i].key != _media[i].key) return;
    }
    setState(() => _media = media);
  }

  void _maybeLoadMore() {
    if (_index >= _media.length - 5) widget.source.loadMore();
  }

  @override
  void dispose() {
    widget.source.removeListener(_onSource);
    _pages.dispose();
    super.dispose();
  }

  void _showInfo(FileItem item) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (_) => _InfoSheet(services: widget.services, item: item),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final item = _media[_index];
    return Theme(
      data: EDriveTheme.dark,
      child: Scaffold(
        backgroundColor: Colors.black,
        appBar: AppBar(
          backgroundColor: Colors.black,
          foregroundColor: Colors.white,
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                formatDateTime(l10n, item.date),
                maxLines: 1,
                style: const TextStyle(fontSize: 14),
              ),
              Text(
                '${item.name} · ${l10n.viewerPosition(_index + 1, _media.length)}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 12, color: Colors.white70),
              ),
            ],
          ),
          actions: [
            IconButton(
              key: const Key('download'),
              tooltip: l10n.download,
              icon: const Icon(Icons.download),
              onPressed: () => widget.services.downloads.start(item),
            ),
            IconButton(
              key: const Key('info'),
              tooltip: l10n.info,
              icon: const Icon(Icons.info_outline),
              onPressed: () => _showInfo(item),
            ),
          ],
        ),
        bottomNavigationBar: SafeArea(
          child: DownloadBar(downloads: widget.services.downloads),
        ),
        body: SafeArea(
          child: Listener(
            // Two fingers mean zoom: keep the pager out of the way.
            onPointerDown: (_) => _fingers(1),
            onPointerUp: (_) => _fingers(-1),
            onPointerCancel: (_) => _fingers(-1),
            child: PageView.builder(
              controller: _pages,
              physics: _zoomed || _pointers > 1
                  ? const NeverScrollableScrollPhysics()
                  : const PageScrollPhysics(),
              itemCount: _media.length,
              onPageChanged: (i) {
                setState(() {
                  _index = i;
                  _zoomed = false;
                });
                _maybeLoadMore();
              },
              itemBuilder: (context, i) {
                final m = _media[i];
                if (m.isVideo) {
                  return widget.services.video(
                    context,
                    widget.services.api.contentUri(m),
                    widget.services.api.headers,
                    active: i == _index,
                    onError: () => widget.services.verifySession?.call(),
                  );
                }
                return _ZoomablePicture(
                  key: ValueKey(m.key),
                  services: widget.services,
                  item: m,
                  onZoom: (z) {
                    if (z != _zoomed) setState(() => _zoomed = z);
                  },
                );
              },
            ),
          ),
        ),
      ),
    );
  }

  void _fingers(int delta) {
    final before = _pointers > 1;
    _pointers = (_pointers + delta).clamp(0, 10);
    if (before != _pointers > 1) setState(() {});
  }
}

/// The large version of a picture over its thumbnail.
class _ZoomablePicture extends StatefulWidget {
  const _ZoomablePicture({
    super.key,
    required this.services,
    required this.item,
    required this.onZoom,
  });

  final BrowseServices services;
  final FileItem item;
  final ValueChanged<bool> onZoom;

  @override
  State<_ZoomablePicture> createState() => _ZoomablePictureState();
}

class _ZoomablePictureState extends State<_ZoomablePicture> {
  final TransformationController _transform = TransformationController();
  ThumbHandle? _handle;
  ImageProvider? _large;
  bool _failed = false;
  bool _zoomed = false;
  Offset _tap = Offset.zero;

  @override
  void initState() {
    super.initState();
    _load();
  }

  void _load() {
    final source = widget.services.thumbnails;
    _large = source.peek(widget.item, large: true);
    if (_large != null) return;
    final handle = _handle = source.request(widget.item, large: true);
    handle.future.then((image) {
      if (!mounted) return;
      setState(() {
        _large = image;
        _failed = image == null;
      });
    });
  }

  @override
  void dispose() {
    _handle?.cancel();
    _transform.dispose();
    super.dispose();
  }

  void _setZoomed() {
    final z = _transform.value.getMaxScaleOnAxis() > 1.01;
    if (z == _zoomed) return;
    setState(() => _zoomed = z);
    widget.onZoom(z);
  }

  void _doubleTap() {
    if (_zoomed) {
      _transform.value = Matrix4.identity();
    } else {
      const s = 2.5;
      _transform.value = Matrix4.identity()
        ..translateByDouble(-_tap.dx * (s - 1), -_tap.dy * (s - 1), 0, 1)
        ..scaleByDouble(s, s, s, 1);
    }
    _setZoomed();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final large = _large;
    return GestureDetector(
      onDoubleTapDown: (d) => _tap = d.localPosition,
      onDoubleTap: _doubleTap,
      child: InteractiveViewer(
        transformationController: _transform,
        panEnabled: _zoomed,
        minScale: 1,
        maxScale: 6,
        onInteractionUpdate: (_) => _setZoomed(),
        onInteractionEnd: (_) => _setZoomed(),
        child: SizedBox.expand(
          child: large != null
              ? Image(
                  image: large,
                  fit: BoxFit.contain,
                  gaplessPlayback: true,
                  semanticLabel: widget.item.name,
                )
              : Stack(
                  alignment: Alignment.center,
                  children: [
                    if (widget.item.hasThumbnail)
                      SizedBox.square(
                        dimension: MediaQuery.sizeOf(context).shortestSide,
                        child: Thumbnail(
                          source: widget.services.thumbnails,
                          item: widget.item,
                        ),
                      ),
                    if (_failed)
                      Container(
                        color: Colors.black87,
                        padding: const EdgeInsets.all(EDriveTokens.space4),
                        child: Text(
                          l10n.viewerNoPreview,
                          style: const TextStyle(color: Colors.white),
                        ),
                      )
                    else
                      const CircularProgressIndicator(),
                  ],
                ),
        ),
      ),
    );
  }
}

class _InfoSheet extends StatefulWidget {
  const _InfoSheet({required this.services, required this.item});

  final BrowseServices services;
  final FileItem item;

  @override
  State<_InfoSheet> createState() => _InfoSheetState();
}

class _InfoSheetState extends State<_InfoSheet> {
  late final Loadable<MediaInfo> _info = Loadable(
    () => widget.services.api.mediaInfo(widget.item),
  )..load();

  @override
  void dispose() {
    _info.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => SingleChildScrollView(
    padding: const EdgeInsets.all(EDriveTokens.space5),
    child: ListenableBuilder(
      listenable: _info,
      builder: (context, _) => Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (_info.loading) const LinearProgressIndicator(),
          FileProperties(item: widget.item, media: _info.value),
        ],
      ),
    ),
  );
}
