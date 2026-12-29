import 'package:flutter/foundation.dart';

import '../api_client.dart';
import 'models.dart';

/// A list of files a screen (and the viewer on top of it) can watch and ask more of.
abstract class ItemSource extends ChangeNotifier {
  List<FileItem> get items;
  Future<void> loadMore() async {}
}

/// A fixed list.
class FixedItems extends ItemSource {
  FixedItems(this.items);

  @override
  final List<FileItem> items;
}

/// Cursor pagination: one request at a time, stale answers (after a [refresh]) are dropped.
class PagedItems extends ItemSource {
  PagedItems(this._fetch);

  final Future<ItemPage> Function(String? cursor) _fetch;

  final List<FileItem> _items = [];
  String? _cursor;
  int _generation = 0;
  int _revision = 0;
  bool _disposed = false;

  /// The next page to arrive replaces the list (asked by [refresh]).
  bool _stale = false;

  bool loading = false;
  bool done = false;
  ApiFailure? error;

  /// Changes each time the list is replaced rather than extended.
  int get revision => _revision;

  @override
  List<FileItem> get items => _items;

  /// First page not there yet.
  bool get initial => _items.isEmpty && !done && error == null;

  /// Loads the next page. A failed page stays failed until [retry], so scrolling does not hammer a dead server.
  @override
  Future<void> loadMore() async {
    if (loading || done || error != null) return;
    await _load();
  }

  Future<void> retry() async {
    if (loading) return;
    error = null;
    await _load();
  }

  /// Starts again from the first page, keeping what is shown until it arrives.
  Future<void> refresh() async {
    _generation++;
    loading = false;
    done = false;
    error = null;
    _cursor = null;
    _stale = true;
    await _load();
  }

  Future<void> _load() async {
    final generation = _generation;
    loading = true;
    _notify();
    try {
      final page = await _fetch(_cursor);
      if (generation != _generation) return;
      if (_stale) {
        _items.clear();
        _stale = false;
        _revision++;
      }
      _items.addAll(page.items);
      _cursor = page.nextCursor;
      done = page.nextCursor == null;
    } catch (e) {
      if (generation != _generation) return;
      error = ApiFailure.from(e);
    }
    loading = false;
    _notify();
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _generation++;
    super.dispose();
  }
}

/// One value fetched from the server. A failed reload keeps the previous value.
class Loadable<T> extends ChangeNotifier {
  Loadable(this._fetch);

  final Future<T> Function() _fetch;

  T? value;
  ApiFailure? error;
  bool loading = false;
  bool _disposed = false;
  int _generation = 0;

  Future<void> load() async {
    final generation = ++_generation;
    loading = true;
    _notify();
    try {
      final v = await _fetch();
      if (generation != _generation) return;
      value = v;
      error = null;
    } catch (e) {
      if (generation != _generation) return;
      error = ApiFailure.from(e);
    }
    loading = false;
    _notify();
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
