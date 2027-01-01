import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/inbox/inbox_api.dart';
import 'package:edrive/core/library/models.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

void main() {
  test('reads the entries of the inbox', () async {
    final listing = await HttpInboxApi(
      clientOn(
        FakeAdapter({
          'GET /api/inbox': (
            200,
            {
              'space_id': 's1',
              'path': '/To sort',
              'items': [
                {
                  'space_id': 's1',
                  'space_name': 'Docs',
                  'read_only': false,
                  'children': 0,
                  'node': {
                    'id': 'n1',
                    'name': 'a.jpg',
                    'path': '/To sort/a.jpg',
                    'kind': 'file',
                    'size': 10,
                    'mtime': '2026-06-10T11:00:00Z',
                    'media': {
                      'kind': 'image',
                      'thumb_status': 'ready',
                      'thumb_key': 'k',
                    },
                  },
                  'suggestion': {
                    'space_id': 's2',
                    'space_name': 'Photos',
                    'path': '/2026',
                    'new_folder': true,
                    'reason': '2 similar files were moved to 2026',
                    'reason_code': 'journal',
                    'reason_params': {'count': 2, 'path': '2026'},
                  },
                },
                {
                  'space_id': 's1',
                  'space_name': 'Docs',
                  'read_only': true,
                  'children': 3,
                  'node': {
                    'id': 'n2',
                    'name': 'dir',
                    'path': '/To sort/dir',
                    'kind': 'folder',
                    'size': 99,
                    'mtime': '2026-06-10T11:00:00Z',
                  },
                  'suggestion': null,
                },
              ],
            },
          ),
        }),
      ),
    ).list();

    expect((listing.spaceId, listing.path), ('s1', '/To sort'));
    final [a, dir] = listing.entries;
    expect(a.key, 's1/n1');
    expect(a.item.category, Category.images);
    expect(a.item.hasThumbnail, isTrue);
    expect(a.item.thumbKey, 'k');
    expect(a.suggestion!.spaceId, 's2');
    expect(a.suggestion!.newFolder, isTrue);
    expect(a.suggestion!.reasonParams['count'], 2);
    expect(dir.item.isFolder, isTrue);
    expect((dir.children, dir.readOnly, dir.suggestion), (3, true, null));
    expect(dir.item.size, isNull);
  });

  test('posts the decisions to their paths', () async {
    const base = '/api/spaces/s1/inbox/n1';
    final adapter = FakeAdapter({
      'POST $base/accept': (200, {'node': null, 'job': null}),
      'POST $base/dismiss': (204, null),
      'POST $base/undo': (200, <String, Object>{}),
      'POST $base/trash': (200, {'id': 't1'}),
      'POST /api/spaces/s1/trash/t1/restore': (200, <String, Object>{}),
    });
    final api = HttpInboxApi(clientOn(adapter));

    expect(await api.accept('s1', 'n1'), isFalse);
    expect(adapter.requests.last.data, isEmpty);
    await api.accept(
      's1',
      'n1',
      destinationSpaceId: 's2',
      destinationPath: '/x',
    );
    expect(adapter.requests.last.data, {
      'destination_space_id': 's2',
      'destination_path': '/x',
    });
    await api.dismiss('s1', 'n1');
    await api.undo('s1', 'n1');
    expect(await api.trash('s1', 'n1'), 't1');
    await api.restore('s1', 't1');
    expect(adapter.requests.map((r) => r.path), [
      '$base/accept',
      '$base/accept',
      '$base/dismiss',
      '$base/undo',
      '$base/trash',
      '/api/spaces/s1/trash/t1/restore',
    ]);
  });

  test('a 202 says the entry goes to another space', () async {
    final api = HttpInboxApi(
      clientOn(
        FakeAdapter({
          'POST /api/spaces/s1/inbox/n1/accept': (
            202,
            {
              'node': null,
              'job': {'id': 'j'},
            },
          ),
        }),
      ),
    );
    expect(await api.accept('s1', 'n1'), isTrue);
  });

  test('failures are ApiFailures with their status', () async {
    final api = HttpInboxApi(
      clientOn(
        FakeAdapter({
          'GET /api/inbox': (403, {'error': 'forbidden'}),
        }),
      ),
    );
    await expectLater(
      api.list(),
      throwsA(isA<ApiFailure>().having((f) => f.statusCode, 'status', 403)),
    );
  });
}
