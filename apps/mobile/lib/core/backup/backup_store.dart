import 'package:path/path.dart' as p;
import 'package:sqflite/sqflite.dart';

import 'backup_models.dart';

/// Local persistence of the backup: settings, engine state and one row per known media file. Shared by the UI isolate
/// and the background worker (two isolates, two connections to the same SQLite file).
abstract interface class BackupStore {
  Future<String?> getKv(String key);
  Future<void> setKv(String key, String? value);

  Future<BackupEntry?> entry(String assetId);

  /// Insert or replace.
  Future<void> put(BackupEntry e);

  /// Entries in one of [statuses], least recently updated first.
  Future<List<BackupEntry>> byStatus(Set<FileStatus> statuses, {int? limit});

  /// Entries with a content hash in one of [statuses], by asset id, from the one after [after]: pages through all of
  /// them even when their status changes on the way.
  Future<List<BackupEntry>> hashedPage(
    Set<FileStatus> statuses, {
    String after = '',
    required int limit,
  });

  /// The latest entries in one of [statuses], most recently updated first.
  Future<List<BackupEntry>> recent(Set<FileStatus> statuses, int limit);

  Future<Map<FileStatus, int>> counts();

  /// Whether a row with this content hash is already uploaded or known as a duplicate.
  Future<bool> hasHashStored(String hash, {required String exceptAssetId});

  /// Failed rows go back to the queue with a fresh attempt count (the "Retry" button).
  Future<void> retryFailed();

  /// Forget the files of a folder that were not sent (the folder was taken off the list).
  Future<void> forgetUnsent(String bucketId);

  /// Forget every file (the phone was unpaired): settings are kept.
  Future<void> clearEntries();
}

const _kStoreVersion = 1;

class SqliteBackupStore implements BackupStore {
  SqliteBackupStore._(this._db);

  final Database _db;

  /// Opens (creating it if needed) the database in the app's databases directory.
  static Future<SqliteBackupStore> open({String? path}) async {
    final file = path ?? p.join(await getDatabasesPath(), 'edrive_backup.db');
    final db = await openDatabase(
      file,
      version: _kStoreVersion,
      // One native connection per caller. By default sqflite shares a single connection per path in the process, so
      // the WorkManager worker closing its store would close the one the UI is using.
      singleInstance: false,
      onConfigure: (db) async {
        // The UI isolate and the worker share the file: wait for each other instead of failing.
        await db.rawQuery('PRAGMA busy_timeout = 10000');
        await db.rawQuery('PRAGMA journal_mode = WAL');
      },
      onCreate: (db, _) async {
        await db.execute('CREATE TABLE kv (key TEXT PRIMARY KEY, value TEXT)');
        await db.execute('''
CREATE TABLE files (
  asset_id TEXT PRIMARY KEY,
  bucket_id TEXT NOT NULL,
  bucket_name TEXT NOT NULL,
  title TEXT NOT NULL,
  is_video INTEGER NOT NULL,
  mtime INTEGER NOT NULL,
  local_path TEXT,
  size INTEGER NOT NULL,
  hash TEXT,
  status TEXT NOT NULL,
  upload_url TEXT,
  "offset" INTEGER NOT NULL,
  error TEXT,
  attempts INTEGER NOT NULL,
  remote_path TEXT,
  updated_at INTEGER NOT NULL
)''');
        await db.execute('CREATE INDEX files_status ON files (status)');
        await db.execute('CREATE INDEX files_hash ON files (hash)');
      },
    );
    return SqliteBackupStore._(db);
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
  Future<BackupEntry?> entry(String assetId) async {
    final rows = await _db.query(
      'files',
      where: 'asset_id = ?',
      whereArgs: [assetId],
    );
    return rows.isEmpty ? null : BackupEntry.fromRow(rows.first);
  }

  @override
  Future<void> put(BackupEntry e) => _db.insert(
    'files',
    e.toRow(),
    conflictAlgorithm: ConflictAlgorithm.replace,
  );

  @override
  Future<List<BackupEntry>> byStatus(
    Set<FileStatus> statuses, {
    int? limit,
  }) async {
    final marks = List.filled(statuses.length, '?').join(',');
    final rows = await _db.query(
      'files',
      where: 'status IN ($marks)',
      whereArgs: [for (final s in statuses) s.name],
      orderBy: 'updated_at ASC, asset_id ASC',
      limit: limit,
    );
    return [for (final r in rows) BackupEntry.fromRow(r)];
  }

  @override
  Future<List<BackupEntry>> recent(Set<FileStatus> statuses, int limit) async {
    final marks = List.filled(statuses.length, '?').join(',');
    final rows = await _db.query(
      'files',
      where: 'status IN ($marks)',
      whereArgs: [for (final s in statuses) s.name],
      orderBy: 'updated_at DESC, asset_id DESC',
      limit: limit,
    );
    return [for (final r in rows) BackupEntry.fromRow(r)];
  }

  @override
  Future<List<BackupEntry>> hashedPage(
    Set<FileStatus> statuses, {
    String after = '',
    required int limit,
  }) async {
    final marks = List.filled(statuses.length, '?').join(',');
    final rows = await _db.query(
      'files',
      where: 'asset_id > ? AND status IN ($marks) AND hash IS NOT NULL',
      whereArgs: [after, for (final s in statuses) s.name],
      orderBy: 'asset_id ASC',
      limit: limit,
    );
    return [for (final r in rows) BackupEntry.fromRow(r)];
  }

  @override
  Future<Map<FileStatus, int>> counts() async {
    final rows = await _db.rawQuery(
      'SELECT status, COUNT(*) AS n FROM files GROUP BY status',
    );
    return {
      for (final r in rows)
        FileStatus.values.byName(r['status']! as String): r['n']! as int,
    };
  }

  @override
  Future<bool> hasHashStored(
    String hash, {
    required String exceptAssetId,
  }) async {
    final rows = await _db.query(
      'files',
      columns: ['asset_id'],
      where: "hash = ? AND asset_id <> ? AND status IN ('done','duplicate')",
      whereArgs: [hash, exceptAssetId],
      limit: 1,
    );
    return rows.isNotEmpty;
  }

  @override
  Future<void> retryFailed() => _db
      .update('files', {
        'status': FileStatus.queued.name,
        'attempts': 0,
        'error': null,
      }, where: "status = 'failed' AND hash IS NOT NULL")
      .then(
        (_) => _db.update('files', {
          'status': FileStatus.discovered.name,
          'attempts': 0,
          'error': null,
        }, where: "status = 'failed' AND hash IS NULL"),
      );

  @override
  Future<void> forgetUnsent(String bucketId) => _db.delete(
    'files',
    where: "bucket_id = ? AND status NOT IN ('done','duplicate','deleted')",
    whereArgs: [bucketId],
  );

  @override
  Future<void> clearEntries() => _db.delete('files');
}

/// In memory, for tests.
class MemoryBackupStore implements BackupStore {
  final Map<String, String> kv = {};
  final Map<String, BackupEntry> files = {};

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
  Future<BackupEntry?> entry(String assetId) async => files[assetId];

  @override
  Future<void> put(BackupEntry e) async => files[e.assetId] = e;

  @override
  Future<List<BackupEntry>> byStatus(
    Set<FileStatus> statuses, {
    int? limit,
  }) async {
    final list = files.values.where((e) => statuses.contains(e.status)).toList()
      ..sort((a, b) {
        final c = a.updatedAt.compareTo(b.updatedAt);
        return c != 0 ? c : a.assetId.compareTo(b.assetId);
      });
    return limit == null ? list : list.take(limit).toList();
  }

  @override
  Future<List<BackupEntry>> recent(Set<FileStatus> statuses, int limit) async {
    final list = files.values.where((e) => statuses.contains(e.status)).toList()
      ..sort((a, b) {
        final c = b.updatedAt.compareTo(a.updatedAt);
        return c != 0 ? c : b.assetId.compareTo(a.assetId);
      });
    return list.take(limit).toList();
  }

  @override
  Future<List<BackupEntry>> hashedPage(
    Set<FileStatus> statuses, {
    String after = '',
    required int limit,
  }) async {
    final list =
        files.values
            .where(
              (e) =>
                  e.assetId.compareTo(after) > 0 &&
                  statuses.contains(e.status) &&
                  e.hash != null,
            )
            .toList()
          ..sort((a, b) => a.assetId.compareTo(b.assetId));
    return list.take(limit).toList();
  }

  @override
  Future<Map<FileStatus, int>> counts() async {
    final m = <FileStatus, int>{};
    for (final e in files.values) {
      m[e.status] = (m[e.status] ?? 0) + 1;
    }
    return m;
  }

  @override
  Future<bool> hasHashStored(
    String hash, {
    required String exceptAssetId,
  }) async => files.values.any(
    (e) =>
        e.assetId != exceptAssetId &&
        e.hash == hash &&
        (e.status == FileStatus.done || e.status == FileStatus.duplicate),
  );

  @override
  Future<void> retryFailed() async {
    for (final e in files.values.toList()) {
      if (e.status != FileStatus.failed) continue;
      files[e.assetId] = e.copyWith(
        status: e.hash == null ? FileStatus.discovered : FileStatus.queued,
        attempts: 0,
        clearError: true,
      );
    }
  }

  @override
  Future<void> forgetUnsent(String bucketId) async => files.removeWhere(
    (_, e) =>
        e.bucketId == bucketId &&
        e.status != FileStatus.done &&
        e.status != FileStatus.duplicate &&
        e.status != FileStatus.deleted,
  );

  @override
  Future<void> clearEntries() async => files.clear();
}
