import 'package:path/path.dart' as p;
import 'package:sqflite/sqflite.dart';

import 'share_models.dart';

/// The queue of shared files, in a database of its own so that sharing and the photo backup cannot disturb each other.
/// Used by the UI isolate and the background worker.
abstract interface class ShareStore {
  Future<String?> getKv(String key);
  Future<void> setKv(String key, String? value);

  Future<void> addAll(List<ShareItem> items);
  Future<ShareItem?> item(String id);

  /// Every item, oldest first.
  Future<List<ShareItem>> all();

  /// Writes an item that still exists. False when it was removed meanwhile: it must not come back.
  Future<bool> update(ShareItem item);
  Future<void> remove(String id);

  /// Forget every file (the phone was unpaired or revoked), and the remembered choices.
  Future<void> clear();
}

class SqliteShareStore implements ShareStore {
  SqliteShareStore._(this._db);

  final Database _db;

  static Future<SqliteShareStore> open({String? path}) async {
    final file = path ?? p.join(await getDatabasesPath(), 'edrive_share.db');
    final db = await openDatabase(
      file,
      version: 1,
      // See SqliteBackupStore: the worker must not close the connection of the UI.
      singleInstance: false,
      onConfigure: (db) async {
        await db.rawQuery('PRAGMA busy_timeout = 10000');
        await db.rawQuery('PRAGMA journal_mode = WAL');
      },
      onCreate: (db, _) async {
        await db.execute('CREATE TABLE kv (key TEXT PRIMARY KEY, value TEXT)');
        await db.execute('''
CREATE TABLE shares (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  size INTEGER NOT NULL,
  path TEXT NOT NULL,
  space_id TEXT,
  space_name TEXT,
  folder TEXT,
  created_at INTEGER NOT NULL,
  mime TEXT,
  status TEXT NOT NULL,
  hash TEXT,
  upload_url TEXT,
  "offset" INTEGER NOT NULL,
  failure TEXT,
  updated_at INTEGER NOT NULL
)''');
      },
    );
    return SqliteShareStore._(db);
  }

  Future<void> close() => _db.close();

  @override
  Future<String?> getKv(String key) async {
    final rows = await _db.query('kv', where: 'key = ?', whereArgs: [key]);
    return rows.isEmpty ? null : rows.first['value'] as String?;
  }

  @override
  Future<void> setKv(String key, String? value) async {
    if (value == null) {
      await _db.delete('kv', where: 'key = ?', whereArgs: [key]);
    } else {
      await _db.insert('kv', {
        'key': key,
        'value': value,
      }, conflictAlgorithm: ConflictAlgorithm.replace);
    }
  }

  @override
  Future<void> addAll(List<ShareItem> items) => _db.transaction((txn) async {
    for (final i in items) {
      await txn.insert('shares', i.toRow());
    }
  });

  @override
  Future<ShareItem?> item(String id) async {
    final rows = await _db.query('shares', where: 'id = ?', whereArgs: [id]);
    return rows.isEmpty ? null : ShareItem.fromRow(rows.first);
  }

  @override
  Future<List<ShareItem>> all() async {
    final rows = await _db.query('shares', orderBy: 'created_at ASC, id ASC');
    return [for (final r in rows) ShareItem.fromRow(r)];
  }

  @override
  Future<bool> update(ShareItem item) async =>
      await _db.update(
        'shares',
        item.toRow(),
        where: 'id = ?',
        whereArgs: [item.id],
      ) >
      0;

  @override
  Future<void> remove(String id) =>
      _db.delete('shares', where: 'id = ?', whereArgs: [id]);

  @override
  Future<void> clear() async {
    await _db.delete('shares');
    await _db.delete('kv');
  }
}

/// In memory, for tests.
class MemoryShareStore implements ShareStore {
  final Map<String, String> kv = {};
  final Map<String, ShareItem> items = {};

  @override
  Future<String?> getKv(String key) async => kv[key];

  @override
  Future<void> setKv(String key, String? value) async {
    if (value == null) {
      kv.remove(key);
    } else {
      kv[key] = value;
    }
  }

  @override
  Future<void> addAll(List<ShareItem> list) async {
    for (final i in list) {
      items[i.id] = i;
    }
  }

  @override
  Future<ShareItem?> item(String id) async => items[id];

  @override
  Future<List<ShareItem>> all() async => items.values.toList()
    ..sort((a, b) {
      final c = a.createdAt.compareTo(b.createdAt);
      return c != 0 ? c : a.id.compareTo(b.id);
    });

  @override
  Future<bool> update(ShareItem item) async {
    if (!items.containsKey(item.id)) return false;
    items[item.id] = item;
    return true;
  }

  @override
  Future<void> remove(String id) async => items.remove(id);

  @override
  Future<void> clear() async {
    items.clear();
    kv.clear();
  }
}
