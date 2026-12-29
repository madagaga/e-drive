import 'dart:async';

import 'package:flutter/material.dart';
import 'package:video_player/video_player.dart';

import '../../l10n/gen/app_localizations.dart';
import 'format.dart';

Widget buildVideoView(
  BuildContext context,
  Uri url,
  Map<String, String> headers, {
  required bool active,
  required VoidCallback onError,
}) => VideoView(url: url, headers: headers, active: active, onError: onError);

/// Streams a video from the instance (ExoPlayer asks for ranges itself).
class VideoView extends StatefulWidget {
  const VideoView({
    super.key,
    required this.url,
    required this.headers,
    required this.active,
    required this.onError,
  });

  final Uri url;
  final Map<String, String> headers;
  final bool active;
  final VoidCallback onError;

  @override
  State<VideoView> createState() => _VideoViewState();
}

class _VideoViewState extends State<VideoView> with WidgetsBindingObserver {
  VideoPlayerController? _controller;
  bool _failed = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    if (widget.active) unawaited(_open());
  }

  @override
  void didUpdateWidget(VideoView old) {
    super.didUpdateWidget(old);
    if (old.active == widget.active) return;
    if (widget.active) {
      unawaited(_open());
    } else {
      _close();
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed) unawaited(_controller?.pause());
  }

  Future<void> _open() async {
    final c = VideoPlayerController.networkUrl(
      widget.url,
      httpHeaders: widget.headers,
    );
    _controller = c;
    _failed = false;
    try {
      await c.initialize();
      if (!mounted || _controller != c) return;
      c.addListener(_onValue);
      await c.play();
    } catch (_) {
      if (!mounted || _controller != c) return;
      _failed = true;
      widget.onError();
    }
    if (mounted) setState(() {});
  }

  void _onValue() {
    final c = _controller;
    if (c == null || !c.value.hasError || _failed) return;
    setState(() => _failed = true);
    widget.onError();
  }

  void _close() {
    final c = _controller;
    _controller = null;
    c?.removeListener(_onValue);
    unawaited(c?.dispose());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _close();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final c = _controller;
    if (_failed) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            l10n.viewerVideoFailed,
            textAlign: TextAlign.center,
            style: const TextStyle(color: Colors.white),
          ),
        ),
      );
    }
    if (c == null || !c.value.isInitialized) {
      return const Center(child: CircularProgressIndicator());
    }
    return Column(
      children: [
        Expanded(
          child: GestureDetector(
            onTap: () => c.value.isPlaying ? c.pause() : c.play(),
            child: Center(
              child: AspectRatio(
                aspectRatio: c.value.aspectRatio,
                child: VideoPlayer(c),
              ),
            ),
          ),
        ),
        ValueListenableBuilder(
          valueListenable: c,
          builder: (context, value, _) => Row(
            children: [
              IconButton(
                color: Colors.white,
                tooltip: value.isPlaying ? l10n.pause : l10n.play,
                icon: Icon(value.isPlaying ? Icons.pause : Icons.play_arrow),
                onPressed: value.isPlaying ? c.pause : c.play,
              ),
              Text(
                formatDuration(value.position),
                style: const TextStyle(color: Colors.white),
              ),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: VideoProgressIndicator(
                    c,
                    allowScrubbing: true,
                    padding: const EdgeInsets.symmetric(vertical: 16),
                  ),
                ),
              ),
              Text(
                formatDuration(value.duration),
                style: const TextStyle(color: Colors.white),
              ),
              const SizedBox(width: 12),
            ],
          ),
        ),
      ],
    );
  }
}
