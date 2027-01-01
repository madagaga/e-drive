import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../../core/api_client.dart';
import '../../core/inbox/inbox_api.dart';
import '../../core/library/thumbnails.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../theme/tokens.dart';
import '../browse/format.dart';
import '../browse/services.dart';
import '../browse/widgets.dart';
import '../share/destination_picker.dart';
import 'sort_controller.dart';
import 'sort_preview.dart';

/// What to say about a refused call: an older instance does not let a phone sort.
String sortErrorText(AppLocalizations l10n, ApiFailure f) =>
    f.statusCode == 403 ? l10n.sortUpdateInstance : errorText(l10n, f);

/// The reason of a suggestion in the language of the app, else in the English of the server.
String suggestionReason(AppLocalizations l10n, InboxSuggestion s) {
  final p = s.reasonParams;
  return switch ((s.reasonCode, p['count'], p['path'])) {
    ('journal', final num count, final String path) => l10n.sortReasonJournal(
      count.toInt(),
      path,
    ),
    ('rule', _, _) when p['rule'] is String => l10n.sortReasonRule(
      p['rule']! as String,
    ),
    ('folderName', _, _) when p['folder'] is String =>
      l10n.sortReasonFolderName(p['folder']! as String),
    _ => s.reason,
  };
}

/// "Sort one by one": the entries of To sort, each one large, with what to do with it.
class SortScreen extends StatefulWidget {
  const SortScreen({super.key, required this.services, this.clock});

  /// [BrowseServices.inbox] must be set.
  final BrowseServices services;

  /// For the double tap guard.
  final DateTime Function()? clock;

  @override
  State<SortScreen> createState() => _SortScreenState();
}

class _SortScreenState extends State<SortScreen> {
  late final SortController _c = SortController(
    widget.services.inbox!,
    clock: widget.clock,
  );
  ThumbHandle? _ahead;
  String? _aheadKey;

  @override
  void initState() {
    super.initState();
    // Before the widgets listen: the picture of the current entry is then asked last, and served first.
    _c.addListener(_prefetch);
    _c.load();
  }

  void _prefetch() {
    final next = _c.next;
    if (next?.key == _aheadKey) return;
    final old = _ahead;
    _aheadKey = next?.key;
    _ahead = next != null && next.item.isImage && next.item.hasThumbnail
        ? widget.services.thumbnails.request(next.item, large: true)
        : null;
    // The new preview may want the old one: let it ask before giving it up.
    if (old != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => old.cancel());
    }
  }

  @override
  void dispose() {
    _ahead?.cancel();
    _c.dispose();
    super.dispose();
  }

  Future<void> _close() async {
    if (await _c.close() && mounted) Navigator.of(context).pop();
  }

  Future<void> _choose(InboxEntry entry) async {
    final listing = _c.listing!;
    final choice = await Navigator.of(context).push<DestinationChoice>(
      MaterialPageRoute(
        builder: (_) => DestinationPicker.folders(
          spaces: _c.api.spaces,
          folders: widget.services.api.folder,
          excludes: listing.isInside,
        ),
      ),
    );
    final d = choice?.destination;
    if (d == null || !mounted) return;
    _c.moveTo(entry, SortFolder(d.spaceId!, d.spaceName!, d.path!));
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return ListenableBuilder(
      listenable: _c,
      builder: (context, _) => PopScope(
        canPop: false,
        onPopInvokedWithResult: (didPop, _) {
          if (!didPop) _close();
        },
        child: Scaffold(
          appBar: AppBar(
            leading: IconButton(
              key: const Key('sort-close'),
              tooltip: l10n.sortLeave,
              icon: const Icon(Icons.close),
              onPressed: _c.leaving ? null : _close,
            ),
            title: Text(
              _c.current == null
                  ? l10n.sortOneByOne
                  : l10n.sortPosition(_c.index + 1, _c.queue.length),
            ),
            actions: [
              IconButton(
                key: const Key('sort-undo-last'),
                tooltip: l10n.sortUndoLast,
                icon: const Icon(Icons.undo),
                onPressed: _c.canUndo ? _c.undoLast : null,
              ),
            ],
          ),
          body: SafeArea(child: _body(context, l10n)),
        ),
      ),
    );
  }

  Widget _body(BuildContext context, AppLocalizations l10n) {
    if (_c.loading) return const Center(child: CircularProgressIndicator());
    final loadError = _c.loadError;
    if (loadError != null) {
      return ScrollableMessage(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(sortErrorText(l10n, loadError), textAlign: TextAlign.center),
            TextButton(onPressed: _c.load, child: Text(l10n.retry)),
          ],
        ),
      );
    }
    if (_c.queue.isEmpty) {
      return ScrollableMessage(child: Text(l10n.sortNothing));
    }
    final error = _c.error;
    final entry = _c.current;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        LinearProgressIndicator(
          value: _c.leaving ? null : _c.outcomes.length / _c.queue.length,
          minHeight: 3,
        ),
        if (error != null)
          Semantics(
            liveRegion: true,
            child: ColoredBox(
              color: Theme.of(context).colorScheme.errorContainer,
              // On a low screen it scrolls rather than push the buttons out.
              child: ConstrainedBox(
                constraints: BoxConstraints(
                  maxHeight: MediaQuery.sizeOf(context).height * 0.2,
                ),
                child: SingleChildScrollView(
                  padding: const EdgeInsets.all(EDriveTokens.space3),
                  child: Text(
                    l10n.sortFailed(
                      error.name,
                      sortErrorText(l10n, error.failure),
                    ),
                    key: const Key('sort-error'),
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.onErrorContainer,
                    ),
                  ),
                ),
              ),
            ),
          ),
        Expanded(
          child: entry == null ? _summary(context, l10n) : _entry(entry, l10n),
        ),
      ],
    );
  }

  /// The picture shrinks first; the text scrolls when it does not fit, and the buttons stay at hand.
  Widget _entry(InboxEntry entry, AppLocalizations l10n) {
    final preview = SortPreview(
      key: ValueKey(entry.key),
      services: widget.services,
      item: entry.item,
    );
    final about = SingleChildScrollView(child: _About(entry, _c.outcome));
    return LayoutBuilder(
      builder: (context, box) {
        final landscape = box.maxWidth > box.maxHeight;
        final height = math.max(0.0, box.maxHeight - 2 * EDriveTokens.space3);
        final controls = ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: height * (landscape ? 0.75 : 0.6),
          ),
          child: SingleChildScrollView(child: _controls(entry, l10n)),
        );
        return Padding(
          padding: const EdgeInsets.all(EDriveTokens.space3),
          child: landscape
              ? Row(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(child: preview),
                    const SizedBox(width: EDriveTokens.space3),
                    SizedBox(
                      width: math.min(360, box.maxWidth * 0.55),
                      // Too low for both: the buttons first, the text under them.
                      child: height < 240
                          ? SingleChildScrollView(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.stretch,
                                children: [_controls(entry, l10n), about],
                              ),
                            )
                          : Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                Expanded(child: about),
                                controls,
                              ],
                            ),
                    ),
                  ],
                )
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(
                      child: LayoutBuilder(
                        builder: (context, area) => Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            Expanded(child: preview),
                            ConstrainedBox(
                              constraints: BoxConstraints(
                                maxHeight:
                                    area.maxHeight -
                                    math.min(120, area.maxHeight * 0.5),
                              ),
                              child: about,
                            ),
                          ],
                        ),
                      ),
                    ),
                    controls,
                  ],
                ),
        );
      },
    );
  }

  Widget _controls(InboxEntry entry, AppLocalizations l10n) {
    final scheme = Theme.of(context).colorScheme;
    final outcome = _c.outcome;
    final suggestion = entry.suggestion;
    // With large text the words need the room of the icons.
    final icons = MediaQuery.textScalerOf(context).scale(14) <= 18;
    const style = ButtonStyle(
      minimumSize: WidgetStatePropertyAll(Size(48, 52)),
      padding: WidgetStatePropertyAll(
        EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      ),
    );
    Widget button(
      String key,
      String label,
      VoidCallback? onPressed, {
      IconData? icon,
      bool primary = false,
      Color? color,
    }) {
      final text = Text(label, textAlign: TextAlign.center);
      final leading = icons && icon != null ? Icon(icon, size: 20) : null;
      return primary
          ? FilledButton.icon(
              key: Key(key),
              style: style,
              onPressed: onPressed,
              icon: leading,
              label: text,
            )
          : OutlinedButton.icon(
              key: Key(key),
              style: color == null
                  ? style
                  : style.copyWith(
                      foregroundColor: WidgetStatePropertyAll(color),
                    ),
              onPressed: onPressed,
              icon: leading,
              label: text,
            );
    }

    Widget line(List<Widget> buttons) => Padding(
      padding: const EdgeInsets.only(top: EDriveTokens.space2),
      child: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (final (i, b) in buttons.indexed) ...[
              if (i > 0) const SizedBox(width: EDriveTokens.space2),
              Expanded(child: b),
            ],
          ],
        ),
      ),
    );

    final recent = outcome == null && !entry.readOnly
        ? _c.recent
        : const <SortFolder>[];
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (recent.isNotEmpty)
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(
              spacing: EDriveTokens.space2,
              children: [
                Text(l10n.sortRecent),
                for (final f in recent)
                  ActionChip(
                    label: Text(l10n.sortDestinationIn(f.path, f.spaceName)),
                    onPressed: () => _c.moveTo(entry, f),
                  ),
              ],
            ),
          ),
        if (outcome != null)
          line([
            if (outcome.undoable)
              button(
                'sort-undo',
                l10n.sortUndo,
                _c.undoing ? null : () => _c.undo(entry.key),
                icon: Icons.undo,
              ),
          ])
        else ...[
          line([
            if (!entry.readOnly)
              button(
                'sort-delete',
                l10n.sortDelete,
                _c.delete,
                icon: Icons.delete_outline,
                color: scheme.error,
              ),
            button('sort-keep', l10n.sortKeep, _c.leave),
          ]),
          if (!entry.readOnly)
            line([
              button(
                'sort-choose',
                suggestion == null ? l10n.sortChooseFolder : l10n.sortElsewhere,
                () => _choose(entry),
                primary: suggestion == null,
              ),
              if (suggestion != null)
                button(
                  'sort-accept',
                  l10n.sortAccept,
                  _c.accept,
                  icon: Icons.check,
                  primary: true,
                ),
            ]),
        ],
        Padding(
          padding: const EdgeInsets.only(top: EDriveTokens.space1),
          child: Row(
            children: [
              Expanded(
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton(
                    key: const Key('sort-previous'),
                    onPressed: _c.index == 0 ? null : _c.previous,
                    child: Text(l10n.sortPrevious),
                  ),
                ),
              ),
              Expanded(
                child: Align(
                  alignment: Alignment.centerRight,
                  child: TextButton(
                    key: const Key('sort-skip'),
                    onPressed: _c.skip,
                    child: Text(
                      outcome == null ? l10n.sortSkip : l10n.sortNext,
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _summary(BuildContext context, AppLocalizations l10n) {
    final skipped = _c.skipped.length;
    return ScrollableMessage(
      child: SingleChildScrollView(
        child: Column(
          key: const Key('sort-summary'),
          mainAxisSize: MainAxisSize.min,
          spacing: EDriveTokens.space3,
          children: [
            Icon(
              Icons.check_circle_outline,
              size: 48,
              color: Theme.of(context).colorScheme.primary,
            ),
            Text(
              l10n.sortDoneTitle,
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.titleMedium,
            ),
            for (final (count, text) in [
              (_c.count(SortKind.sorted), l10n.sortCountSorted),
              (_c.count(SortKind.deleted), l10n.sortCountDeleted),
              (_c.count(SortKind.left), l10n.sortCountLeft),
              (skipped, l10n.sortCountSkipped),
            ])
              if (count > 0) Text(text(count)),
            if (skipped > 0)
              OutlinedButton(
                key: const Key('sort-again'),
                onPressed: _c.again,
                child: Text(l10n.sortAgain, textAlign: TextAlign.center),
              ),
            FilledButton(
              key: const Key('sort-finish'),
              onPressed: _c.leaving ? null : _close,
              child: Text(l10n.sortFinish, textAlign: TextAlign.center),
            ),
          ],
        ),
      ),
    );
  }
}

/// Name, size, space, and what is suggested or was decided.
class _About extends StatelessWidget {
  const _About(this.entry, this.outcome);

  final InboxEntry entry;
  final SortOutcome? outcome;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final theme = Theme.of(context);
    final muted = theme.textTheme.bodySmall?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );
    final item = entry.item;
    final s = entry.suggestion;
    final detail = item.isFolder
        ? l10n.sortUnit(entry.children)
        : formatBytes(l10n, item.size ?? 0);

    Widget destination(IconData icon, String text) => Text.rich(
      TextSpan(
        children: [
          WidgetSpan(
            alignment: PlaceholderAlignment.middle,
            child: Padding(
              padding: const EdgeInsets.only(right: EDriveTokens.space1),
              child: Icon(icon, size: 18, color: theme.colorScheme.primary),
            ),
          ),
          TextSpan(text: text),
        ],
      ),
      textAlign: TextAlign.center,
      style: theme.textTheme.titleSmall,
    );

    final o = outcome;
    return Padding(
      padding: const EdgeInsets.only(top: EDriveTokens.space2),
      child: Column(
        spacing: EDriveTokens.space1,
        children: [
          Text(
            item.name,
            textAlign: TextAlign.center,
            style: theme.textTheme.titleMedium,
          ),
          Text(
            '$detail · ${entry.spaceName}',
            textAlign: TextAlign.center,
            style: muted,
          ),
          if (o != null)
            destination(Icons.check, switch (o.kind) {
              SortKind.sorted =>
                o.moving
                    ? l10n.sortMovingTo(o.destination!.spaceName)
                    : l10n.sortSortedTo(o.destination!.path),
              SortKind.deleted => l10n.sortInTrash,
              SortKind.left => l10n.sortStays,
            })
          else if (s != null) ...[
            destination(
              Icons.folder_outlined,
              l10n.sortDestinationIn(s.path, s.spaceName),
            ),
            Text(
              [
                suggestionReason(l10n, s),
                if (s.newFolder) l10n.sortNewFolder,
              ].join(' · '),
              textAlign: TextAlign.center,
              style: muted,
            ),
          ] else
            Text(l10n.sortNoSuggestion, style: muted),
          if (entry.readOnly)
            Text(l10n.sortReadOnly, textAlign: TextAlign.center, style: muted),
        ],
      ),
    );
  }
}
