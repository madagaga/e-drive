import 'package:flutter/foundation.dart';

import '../../core/api_client.dart';
import '../../core/inbox/inbox_api.dart';

enum SortKind { sorted, deleted, left }

/// A folder an entry can be filed in.
@immutable
class SortFolder {
  const SortFolder(this.spaceId, this.spaceName, this.path);

  final String spaceId;
  final String spaceName;
  final String path;

  bool isAt(String space, String folder) => spaceId == space && path == folder;
}

typedef _Undo = Future<void> Function();

/// What was decided about an entry.
class SortOutcome {
  SortOutcome(this.kind, {this.destination, this.undoable = true});

  final SortKind kind;

  /// Where it was filed.
  final SortFolder? destination;

  /// It goes to another space than its own.
  bool moving = false;
  bool undoable;

  /// Settles once the server has answered: how to undo the decision, or null when there is nothing to undo.
  late final Future<_Undo?> _sent;
}

/// The last call the server refused.
class SortFailure {
  const SortFailure(this.name, this.failure);

  final String name;
  final ApiFailure failure;
}

/// The entries of "To sort" one after the other. A decision is sent in the background and the next entry comes at once;
/// when the server refuses it, the entry is to sort again and [error] says why. Calls are sent one at a time: the server
/// refuses a change of a space while another one is running.
class SortController extends ChangeNotifier {
  SortController(this.api, {DateTime Function()? clock})
    : _clock = clock ?? DateTime.now;

  final InboxApi api;
  final DateTime Function() _clock;

  /// Decision taps are ignored this long after the entry changed: a double tap must not decide for the next file.
  static const tapGuard = Duration(milliseconds: 300);

  /// Folders offered again after they were chosen.
  static const recentLimit = 3;

  bool loading = true;
  ApiFailure? loadError;
  InboxListing? listing;
  List<InboxEntry> queue = const [];
  int index = 0;

  /// The end of the queue: what was done is shown.
  bool finished = false;
  final Map<String, SortOutcome> outcomes = {};

  /// Keys of the decisions, the latest last.
  final List<String> _history = [];
  List<SortFolder> _recent = const [];
  SortFailure? error;
  bool undoing = false;
  bool leaving = false;

  Future<void> _chain = Future.value();
  int _failures = 0;
  DateTime? _changedAt;
  bool _disposed = false;

  InboxEntry? get current =>
      finished || index >= queue.length ? null : queue[index];

  /// The entry after the current one, to load its picture ahead.
  InboxEntry? get next =>
      finished || index + 1 >= queue.length ? null : queue[index + 1];

  SortOutcome? get outcome => outcomes[current?.key];

  /// Recent folders, without the one suggested for the current entry.
  List<SortFolder> get recent {
    final s = current?.suggestion;
    return [
      for (final f in _recent)
        if (s == null || !f.isAt(s.spaceId, s.path)) f,
    ];
  }

  int count(SortKind kind) =>
      outcomes.values.where((o) => o.kind == kind).length;

  List<InboxEntry> get skipped => [
    for (final e in queue)
      if (!outcomes.containsKey(e.key)) e,
  ];

  bool get canUndo =>
      !undoing && !leaving && outcomes[_history.lastOrNull]?.undoable == true;

  Future<void> load() async {
    loading = true;
    loadError = null;
    _notify();
    try {
      final result = await api.list();
      listing = result;
      queue = result.entries;
    } catch (e) {
      loadError = ApiFailure.from(e);
    }
    loading = false;
    _notify();
  }

  void _go(int to) {
    if (to < 0) return;
    finished = to >= queue.length;
    if (!finished) index = to;
    _changedAt = _clock();
    _notify();
  }

  void previous() => _go(finished ? queue.length - 1 : index - 1);

  void skip() {
    if (!finished) _go(index + 1);
  }

  /// The next entry without a decision, else the end.
  void _advance() {
    final next = queue.indexWhere(
      (e) => !outcomes.containsKey(e.key),
      index + 1,
    );
    _go(next < 0 ? queue.length : next);
  }

  /// The entry a tap decides for, or null when the tap does not count.
  InboxEntry? get _decidable {
    final entry = current;
    final changed = _changedAt;
    if (entry == null ||
        undoing ||
        leaving ||
        outcomes.containsKey(entry.key)) {
      return null;
    }
    if (changed != null && _clock().difference(changed) < tapGuard) return null;
    return entry;
  }

  /// Runs [job] after the calls already asked for.
  Future<T> _enqueue<T>(Future<T> Function() job) {
    final result = _chain.then((_) => job());
    _chain = result.then<void>((_) {}, onError: (_) {});
    return result;
  }

  void _refused(String name, Object e) {
    _failures++;
    error = SortFailure(name, ApiFailure.from(e));
  }

  void _decide(
    InboxEntry entry,
    SortOutcome outcome,
    Future<_Undo?> Function() send,
  ) {
    final key = entry.key;
    error = null;
    outcome._sent = _enqueue(() async {
      try {
        return await send();
      } catch (e) {
        outcomes.remove(key);
        _history.remove(key);
        _refused(entry.item.name, e);
        _notify();
        return null;
      }
    });
    outcomes[key] = outcome;
    _history.add(key);
    _advance();
  }

  /// Files the current entry where the server suggests.
  void accept() {
    final entry = _decidable;
    final s = entry?.suggestion;
    if (entry == null || s == null) return;
    _sort(entry, SortFolder(s.spaceId, s.spaceName, s.path), chosen: false);
  }

  /// Files [entry], which must still be the current one, in a folder the user chose.
  void moveTo(InboxEntry entry, SortFolder folder) {
    if (_decidable?.key != entry.key) return;
    _sort(entry, folder, chosen: true);
  }

  void _sort(InboxEntry entry, SortFolder folder, {required bool chosen}) {
    if (entry.readOnly) return;
    final space = entry.item.spaceId, node = entry.item.id;
    if (chosen) {
      _recent = [
        folder,
        for (final f in _recent)
          if (!f.isAt(folder.spaceId, folder.path)) f,
      ].take(recentLimit).toList();
    }
    // A move to another space is a background job that cannot be undone.
    final elsewhere = folder.spaceId != space;
    final outcome = SortOutcome(
      SortKind.sorted,
      destination: folder,
      undoable: !elsewhere,
    )..moving = elsewhere;
    _decide(entry, outcome, () async {
      final moving = await api.accept(
        space,
        node,
        destinationSpaceId: chosen ? folder.spaceId : null,
        destinationPath: chosen ? folder.path : null,
      );
      if (!moving) return () => api.undo(space, node);
      outcome
        ..moving = true
        ..undoable = false;
      _notify();
      return null;
    });
  }

  /// Leaves the current entry where it is.
  void leave() {
    final entry = _decidable;
    if (entry == null) return;
    final space = entry.item.spaceId, node = entry.item.id;
    _decide(entry, SortOutcome(SortKind.left), () async {
      await api.dismiss(space, node);
      return () => api.undo(space, node);
    });
  }

  /// Moves the current entry to the trash.
  void delete() {
    final entry = _decidable;
    if (entry == null || entry.readOnly) return;
    final space = entry.item.spaceId, node = entry.item.id;
    _decide(entry, SortOutcome(SortKind.deleted), () async {
      final trashId = await api.trash(space, node);
      return () => api.restore(space, trashId);
    });
  }

  Future<void> undoLast() async {
    final key = _history.lastOrNull;
    if (key != null) await undo(key);
  }

  /// Takes a decision back, once it has been sent, and returns to its entry.
  Future<void> undo(String key) async {
    final outcome = outcomes[key];
    if (outcome == null || !outcome.undoable || undoing || leaving) return;
    final at = queue.indexWhere((e) => e.key == key);
    undoing = true;
    error = null;
    _notify();
    try {
      final done = await _enqueue(() async {
        final undo = await outcome._sent;
        await undo?.call();
        return undo != null;
      });
      // Refused (already forgotten), or moved to another space after all (stays decided).
      if (done) {
        outcomes.remove(key);
        _history.remove(key);
      }
      if (!outcomes.containsKey(key)) _go(at);
    } catch (e) {
      _refused(queue[at].item.name, e);
    } finally {
      undoing = false;
      _notify();
    }
  }

  /// Goes through the skipped entries.
  void again() {
    queue = skipped;
    outcomes.clear();
    _history.clear();
    _go(0);
  }

  /// Waits for what was asked to be sent. False when something was refused meanwhile: say why before leaving.
  Future<bool> close() async {
    if (leaving) return false;
    leaving = true;
    _notify();
    final failed = _failures;
    await _chain;
    leaving = false;
    _notify();
    return _failures == failed;
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
