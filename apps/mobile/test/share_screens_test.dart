import 'package:edrive/core/backup/backup_remote.dart';
import 'package:edrive/core/credentials.dart';
import 'package:edrive/core/library/models.dart';
import 'package:edrive/core/share/share_models.dart';
import 'package:edrive/features/backup/uploads_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'app_test.dart' show appWith, creds;
import 'support/fakes.dart';
import 'support/library_fakes.dart';
import 'support/share_fakes.dart';

void main() {
  Future<void> start(
    WidgetTester tester,
    ShareRig rig, {
    bool paired = true,
  }) async {
    await tester.pumpWidget(
      appWith(
        store: MemoryCredentialsStore(paired ? creds : null),
        adapter: FakeAdapter({
          'GET /api/auth/me': (
            200,
            {'authenticated': true, 'setup_required': false},
          ),
        }),
        shares: rig.services,
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('a cold start share: files, destination, send, back', (
    tester,
  ) async {
    final rig = ShareRig();
    rig.platform.incoming = rig.share({'holiday.jpg': List.filled(2048, 1)});
    await start(tester, rig);

    expect(find.text('Send to e-drive'), findsOneWidget);
    expect(find.text('holiday.jpg'), findsOneWidget);
    expect(find.text('2 KB'), findsOneWidget);
    expect(find.text('To sort'), findsOneWidget);

    await tester.tap(find.byKey(const Key('share-send')));
    await tester.pumpAndSettle();
    expect(rig.store.items.values.single.name, 'holiday.jpg');
    expect(rig.platform.finished, [true]);
    expect(find.byKey(const Key('home')), findsOneWidget);
  });

  testWidgets(
    'a share while another screen is open goes on top; cancel copies nothing',
    (tester) async {
      final rig = ShareRig();
      await start(tester, rig);
      await tester.tap(find.byKey(const Key('search-button')));
      await tester.pumpAndSettle();

      rig.platform.deliver(
        rig.share({
          'a.pdf': [1],
        }),
      );
      await tester.pumpAndSettle();
      expect(find.text('a.pdf'), findsOneWidget);

      await tester.tap(find.byKey(const Key('share-cancel')));
      await tester.pumpAndSettle();
      expect(rig.platform.copies, isEmpty);
      expect(rig.platform.finished, [true]);
      expect(find.byKey(const Key('search-field')), findsOneWidget);
    },
  );

  testWidgets(
    'without a destination Send waits for a choice, read-only spaces hidden',
    (tester) async {
      final rig = ShareRig();
      rig.library.inbox = const ReceivingState(enabled: false, pending: 0);
      rig.library.folders['/'] = [
        file('Docs', space: 'sp1', path: '/Docs', folder: true),
      ];
      rig.remote.spaceList.add(
        const RemoteSpace(id: 'ro', name: 'Archive', writable: false),
      );
      rig.platform.incoming = rig.share({
        'a.pdf': [1],
      });
      await start(tester, rig);

      FilledButton send() =>
          tester.widget<FilledButton>(find.byKey(const Key('share-send')));
      expect(send().onPressed, isNull);

      await tester.tap(find.byKey(const Key('share-destination')));
      await tester.pumpAndSettle();
      expect(find.text('Archive'), findsNothing);
      expect(find.byKey(const Key('destination-inbox')), findsNothing);
      await tester.tap(find.byKey(const Key('destination-space-sp1')));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Docs'));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('choose-folder')));
      await tester.pumpAndSettle();

      expect(find.text('Photos/Docs'), findsOneWidget);
      expect(send().onPressed, isNotNull);
    },
  );

  testWidgets('not paired: says so and leads to pairing', (tester) async {
    final rig = ShareRig(paired: false);
    rig.platform.incoming = rig.share({
      'a.pdf': [1],
    });
    await start(tester, rig, paired: false);

    expect(find.textContaining('not paired'), findsOneWidget);
    await tester.tap(find.byKey(const Key('share-pair')));
    await tester.pumpAndSettle();
    expect(find.text('Pair this phone'), findsOneWidget);
    expect(rig.platform.finished, [false]);
  });

  testWidgets('the Uploads tab shows shared files with their states', (
    tester,
  ) async {
    final rig = ShareRig();
    Future<void> add(
      String name, {
      required ShareStatus status,
      int offset = 0,
      ShareFailure? failure,
    }) async {
      await rig.store.addAll([
        ShareItem(
          id: name,
          name: name,
          size: 100,
          path: '${rig.platform.dir.path}/$name',
          destination: const ShareDestination.inbox(),
          createdAt: rig.store.items.length,
          status: status,
          offset: offset,
          failure: failure,
        ),
      ]);
    }

    await add('waiting', status: ShareStatus.waiting);
    await add('half', status: ShareStatus.uploading, offset: 50);
    await add('sent', status: ShareStatus.done);
    await add('known', status: ShareStatus.duplicate);
    await add(
      'broken',
      status: ShareStatus.failed,
      failure: ShareFailure.destination,
    );
    tester.view.physicalSize = const Size(1080, 3000);
    addTearDown(tester.view.reset);

    await tester.pumpWidget(
      localised(
        Scaffold(
          body: UploadsPage(
            services: rig.backup.services,
            deviceName: () async => 'Pixel 8',
            active: true,
            shares: rig.services,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    for (final text in [
      'Shared with e-drive',
      'Waiting',
      '50 %',
      'Sent',
      'Already on your instance',
      'Failed: the destination does not accept files',
    ]) {
      expect(find.text(text), findsOneWidget, reason: text);
    }

    await tester.tap(find.byKey(const Key('share-retry-broken')));
    await tester.pumpAndSettle();
    expect(rig.store.items['broken']!.status, ShareStatus.waiting);
    expect(rig.scheduler.requests, [false]);

    await tester.tap(find.byKey(const Key('share-remove-waiting')));
    await tester.pumpAndSettle();
    expect(rig.store.items, isNot(contains('waiting')));
    // Stop the polling.
    await tester.pumpWidget(const SizedBox());
  });
}
