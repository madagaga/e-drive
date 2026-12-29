import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/library/day_index.dart';
import 'package:edrive/core/library/downloads.dart';
import 'package:edrive/core/library/library_api.dart';
import 'package:edrive/core/library/loaders.dart';
import 'package:edrive/core/library/models.dart';
import 'package:edrive/core/library/thumbnails.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';
import 'support/library_fakes.dart';

Uint8List bytes(int n) => Uint8List(n);

Future<void> pump() => Future<void>.delayed(const Duration(milliseconds: 20));

void main() {
  group('pagination', () {
    test('follows the cursor, stops at the end and never overlaps', () async {
      final cursors = <String?>[];
      final gate = Completer<void>();
      final p = PagedItems((cursor) async {
        cursors.add(cursor);
        if (cursor == null) await gate.future;
        return cursor == null
            ? ItemPage([file('a.jpg')], 'c1')
            : ItemPage([file('b.jpg')]);
      });
      final first = p.loadMore();
      await p.loadMore(); // already loading
      gate.complete();
      await first;
      await p.loadMore();
      await p.loadMore(); // done
      expect(cursors, [null, 'c1']);
      expect(p.items.map((i) => i.name), ['a.jpg', 'b.jpg']);
      expect(p.done, isTrue);
    });

    test('a failed page is only retried when asked', () async {
      var fail = true;
      var calls = 0;
      final p = PagedItems((_) async {
        calls++;
        if (fail) throw const ApiFailure(ApiFailureKind.network);
        return ItemPage([file('a.jpg')]);
      });
      await p.loadMore();
      await p.loadMore();
      expect(calls, 1);
      expect(p.error?.kind, ApiFailureKind.network);
      fail = false;
      await p.retry();
      expect(p.items, hasLength(1));
      expect(p.error, isNull);
    });

    test('refresh drops the answer of the request it replaces', () async {
      final slow = Completer<ItemPage>();
      var calls = 0;
      final p = PagedItems(
        (_) => ++calls == 1
            ? slow.future
            : Future.value(ItemPage([file('new.jpg')])),
      );
      final first = p.loadMore();
      await p.refresh();
      slow.complete(ItemPage([file('old.jpg')], 'x'));
      await first;
      expect(p.items.map((i) => i.name), ['new.jpg']);
      expect(p.done, isTrue);
      expect(p.loading, isFalse);
    });
  });

  test('retrying a failed refresh replaces the list, not extends it', () async {
    var fail = false;
    final p = PagedItems((_) async {
      if (fail) throw const ApiFailure(ApiFailureKind.network);
      return ItemPage([file('a.jpg')]);
    });
    await p.loadMore();
    fail = true;
    await p.refresh();
    expect(p.items, hasLength(1));
    final before = p.revision;
    fail = false;
    await p.retry();
    expect(p.items, hasLength(1));
    expect(p.revision, greaterThan(before));
  });

  group('day index', () {
    FileItem at(int month, int day, [int hour = 12]) => file(
      '$month-$day-$hour.jpg',
      date: DateTime(2026, month, day, hour),
      size: 10,
    );

    List<String> describe(DayIndex index) => [
      for (var r = 0; r < index.rowCount; r++)
        switch (index.rowAt(r)) {
          HeaderRow(:final group) =>
            'day ${group.day.month}/${group.day.day} x${group.count}'
                '${group.startsMonth ? ' month' : ''}',
          ItemsRow(:final start, :final end) => '$start-$end',
        },
    ];

    test('groups by local day and cuts rows to the columns', () {
      final index = DayIndex(3)
        ..extend([at(6, 2, 23), at(6, 2, 22), at(6, 2), at(6, 2, 1), at(6, 1)]);
      expect(describe(index), [
        'day 6/2 x4 month',
        '0-3',
        '3-4',
        'day 6/1 x1',
        '4-5',
      ]);
      expect(index.groups.first.bytes, 40);
    });

    test('a page appended continues the last day', () {
      final items = [at(6, 1), at(5, 31)];
      final index = DayIndex(3)..extend(items);
      items.addAll([at(5, 31, 1), at(5, 31, 0), at(5, 31, 0), at(4, 1)]);
      index.extend(items);
      expect(describe(index), [
        'day 6/1 x1 month',
        '0-1',
        'day 5/31 x4 month',
        '1-4',
        '4-5',
        'day 4/1 x1 month',
        '5-6',
      ]);
    });
  });

  group('disk cache', () {
    late Directory dir;
    setUp(() async => dir = await Directory.systemTemp.createTemp('thumbs'));
    tearDown(() => dir.delete(recursive: true));

    test('evicts the least recently used past the limit', () async {
      final cache = DiskCache(() async => dir, maxBytes: 250);
      await cache.put('a', bytes(100));
      await cache.put('b', bytes(100));
      expect(await cache.get('a'), isNotNull); // a is now the newest
      await cache.put('c', bytes(100));
      expect(await cache.get('b'), isNull);
      expect(await cache.get('a'), isNotNull);
      expect(await cache.get('c'), isNotNull);
      expect(cache.totalBytes, 200);
      expect(dir.listSync(), hasLength(2));
    });

    test('is found again after a restart, and can be cleared', () async {
      await DiskCache(() async => dir).put('a', bytes(10));
      final again = DiskCache(() async => dir);
      expect(await again.get('a'), isNotNull);
      expect(again.totalBytes, 10);
      await again.clear();
      expect(await again.get('a'), isNull);
    });
  });

  group('thumbnail loader', () {
    late Directory dir;
    setUp(() async => dir = await Directory.systemTemp.createTemp('loader'));
    tearDown(() async {
      try {
        await dir.delete(recursive: true);
      } catch (_) {}
    });

    test('retries while being generated, then serves from disk', () async {
      var calls = 0;
      final library = FakeLibrary()
        ..onThumbnail = (_, _, _) async => ++calls < 3
            ? ThumbPending(const Duration(seconds: 1))
            : ThumbBytes(bytes(4));
      final loader = ThumbnailLoader(
        library,
        DiskCache(() async => dir),
        retryScale: 0.001,
      );
      expect(await loader.request(file('a.jpg')).future, isNotNull);
      expect(calls, 3);
      expect(loader.peek(file('a.jpg')), isNotNull);
      expect(await loader.request(file('a.jpg')).future, isNotNull);
      expect(calls, 3);
    });

    test('a cancelled tile is dropped from the queue or aborted', () async {
      final asked = <String>[];
      final tokens = <CancelToken>[];
      final gate = Completer<ThumbAnswer>();
      final library = FakeLibrary()
        ..onThumbnail = (item, _, cancel) {
          asked.add(item.name);
          tokens.add(cancel!);
          return gate.future;
        };
      final loader = ThumbnailLoader(
        library,
        DiskCache(() async => dir),
        concurrency: 1,
      );
      final running = loader.request(file('a.jpg'));
      await pump();
      final queued = loader.request(file('b.jpg'));
      await pump();
      queued.cancel();
      running.cancel();
      expect(await queued.future, isNull);
      expect(await running.future, isNull);
      expect(tokens.single.isCancelled, isTrue);
      gate.complete(ThumbNone());
      await pump();
      expect(asked, ['a.jpg']);
    });

    test('the latest asked goes first', () async {
      final asked = <String>[];
      final gate = Completer<void>();
      final library = FakeLibrary()
        ..onThumbnail = (item, _, _) async {
          asked.add(item.name);
          await gate.future;
          return ThumbNone();
        };
      final loader = ThumbnailLoader(
        library,
        DiskCache(() async => dir),
        concurrency: 1,
      );
      final handles = <ThumbHandle>[];
      for (final n in ['a', 'b', 'c']) {
        handles.add(loader.request(file('$n.jpg')));
        await pump();
      }
      gate.complete();
      await Future.wait(handles.map((h) => h.future));
      expect(asked, ['a.jpg', 'c.jpg', 'b.jpg']);
    });
  });

  group('downloads', () {
    Future<void> settle(DownloadManager m) async {
      for (var i = 0; i < 50; i++) {
        if (m.downloads.every(
          (d) =>
              d.state == DownloadState.done || d.state == DownloadState.failed,
        )) {
          return;
        }
        await pump();
      }
    }

    test('streams to the phone in bounded pieces', () async {
      final files = FakeDeviceFiles();
      final library = FakeLibrary()
        ..onDownload = (_, _) async => DownloadStream(
          Stream.fromIterable(List.generate(5, (_) => bytes(3))),
          15,
        );
      final m = DownloadManager(library, files, chunkSize: 6);
      m.start(file('a.pdf'));
      m.start(file('a.pdf')); // once is enough
      await settle(m);
      expect(m.downloads.single.state, DownloadState.done);
      expect(m.downloads.single.received, 15);
      expect(files.chunkSizes, [6, 6, 3]);
      expect(files.calls, ['create a.pdf application/pdf', 'finish']);
      await m.open(m.downloads.single);
      expect(files.calls.last, 'open content://downloads/1');
    });

    test('a truncated answer leaves no file behind', () async {
      final files = FakeDeviceFiles();
      final library = FakeLibrary()
        ..onDownload = (_, _) async =>
            DownloadStream(Stream.value(bytes(3)), 10);
      final m = DownloadManager(library, files);
      m.start(file('a.pdf'));
      await settle(m);
      expect(m.downloads.single.state, DownloadState.failed);
      expect(files.calls.last, 'abort');
    });

    test('a full disk fails the download', () async {
      final files = FakeDeviceFiles()..writeFails = true;
      final m = DownloadManager(FakeLibrary(), files);
      m.start(file('a.pdf'));
      await settle(m);
      expect(m.downloads.single.state, DownloadState.failed);
      expect(files.calls.last, 'abort');
    });

    test('cancel stops the transfer and deletes the partial file', () async {
      final files = FakeDeviceFiles();
      final stream = StreamController<Uint8List>();
      late CancelToken token;
      final library = FakeLibrary()
        ..onDownload = (_, cancel) async {
          token = cancel;
          return DownloadStream(stream.stream, 100);
        };
      final m = DownloadManager(library, files);
      m.start(file('a.pdf'));
      await pump();
      stream.add(bytes(10));
      await pump();
      m.remove(m.downloads.single);
      stream.add(bytes(10));
      await pump();
      expect(token.isCancelled, isTrue);
      expect(m.downloads, isEmpty);
      expect(files.calls.last, 'abort');
      await stream.close();
    });

    test('backing out of the file picker is not a failure', () async {
      final m = DownloadManager(
        FakeLibrary(),
        FakeDeviceFiles()..refuse = true,
      );
      m.start(file('a.pdf'));
      await pump();
      expect(m.downloads, isEmpty);
    });
  });

  // The generated models against answers shaped like the server's.
  group('HttpLibraryApi', () {
    const media = {
      'kind': 'video',
      'mime': 'video/mp4',
      'taken_at': '2026-03-01T10:00:00Z',
      'taken_source': 'exif',
      'width': 1920,
      'height': 1080,
      'duration_ms': 42000,
      'has_thumb': true,
      'thumb_status': 'done',
      'thumb_key': 'k1',
      'rotation': 0,
      'live_video': null,
      'codec': 'avc1',
    };
    Map<String, Object?> node(String name, Object? m, {String kind = 'file'}) =>
        {
          'id': 'n-$name',
          'name': name,
          'path': '/a/$name',
          'kind': kind,
          'size': 12,
          'mtime': '2026-04-01T10:00:00Z',
          'favorite': false,
          'media': ?m,
        };

    HttpLibraryApi apiOn(FakeAdapter adapter) =>
        HttpLibraryApi(clientOn(adapter, token: 'edv_x'));

    test('reads a browse page and sends the filters', () async {
      final adapter = FakeAdapter({
        'GET /api/browse': (
          200,
          {
            'items': [
              {
                'space_id': 's1',
                'space_name': 'NAS',
                'parent_path': '/a',
                'file_kind': 'videos',
                'node': node('v.mp4', media),
              },
              {
                'space_id': 's1',
                'space_name': 'NAS',
                'parent_path': '/a',
                'file_kind': 'documents',
                'node': node('d.pdf', null),
              },
            ],
            'next_cursor': null,
            'skipped_spaces': <Object>[],
          },
        ),
      });
      final page = await apiOn(
        adapter,
      ).browse(category: Category.videos, inbox: true);
      final video = page.items.first;
      expect(video.isVideo, isTrue);
      expect(video.durationMs, 42000);
      expect(video.thumbKey, 'k1');
      expect(video.hasThumbnail, isTrue);
      expect(video.date, DateTime.utc(2026, 3, 1, 10).toLocal());
      expect(page.items.last.hasThumbnail, isFalse);
      expect(page.nextCursor, isNull);
      expect(adapter.requests.single.queryParameters, {
        'kind': 'videos',
        'source': 'inbox',
        'limit': 120,
      });
    });

    test('reads a folder, the photos and the spaces', () async {
      final api = apiOn(
        FakeAdapter({
          'GET /api/spaces/s1/nodes': (
            200,
            {
              'path': '/',
              'items': [node('sub', null, kind: 'folder')],
              'space_status': 'active',
              'refreshed': true,
            },
          ),
          'GET /api/photos': (
            200,
            {
              'items': [
                {
                  ...media,
                  'space_id': 's1',
                  'id': 'p1',
                  'name': 'p.mp4',
                  'path': '/p.mp4',
                  'favorite': true,
                  'taken_source': null,
                },
              ],
              'next_cursor': 'n2',
              'skipped_spaces': <Object>[],
            },
          ),
          'GET /api/spaces': (
            200,
            {
              'items': [
                {
                  'id': 's1',
                  'name': 'NAS',
                  'driver': 'local',
                  'root': '/data/nas',
                  'layout': 'native',
                  'read_only': false,
                  'read_only_reason': null,
                  'status': 'offline',
                  'last_scan_at': null,
                  'created_at': '2026-01-01T00:00:00Z',
                  'scan_interval': '24h0m0s',
                },
              ],
            },
          ),
        }),
      );
      expect((await api.folder('s1', '/')).single.isFolder, isTrue);
      final photos = await api.photos();
      expect(photos.items.single.favorite, isTrue);
      expect(photos.nextCursor, 'n2');
      expect((await api.spaces()).single.state, SpaceState.offline);
    });

    test('tells a pending thumbnail from a missing one', () async {
      final api = apiOn(
        FakeAdapter({
          'GET /api/spaces/s1/nodes/id-a.jpg/thumb': (
            202,
            {'status': 'pending'},
          ),
        }),
      );
      expect(
        await api.thumbnail(file('a.jpg'), large: false),
        isA<ThumbPending>(),
      );
      expect(
        await api.thumbnail(file('b.jpg'), large: false),
        isA<ThumbNone>(),
      );
      expect(api.headers, {'Authorization': 'Bearer edv_x'});
      expect(
        api.contentUri(file('a b.mp4', path: '/a b.mp4')).toString(),
        'http://nas.local:8080/api/spaces/s1/files?path=%2Fa+b.mp4&inline=1',
      );
    });
  });
}
