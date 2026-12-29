import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/library/loaders.dart';
import 'package:edrive/core/library/models.dart';
import 'package:edrive/features/browse/category_screen.dart';
import 'package:edrive/features/browse/folder_screen.dart';
import 'package:edrive/features/browse/home_page.dart';
import 'package:edrive/features/browse/photos_page.dart';
import 'package:edrive/features/browse/viewer_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/library_fakes.dart';

FakeLibrary homeLibrary() => FakeLibrary()
  ..recentFolders = [
    RecentFolder(
      spaceId: 's1',
      spaceName: 'Photos NAS',
      path: '/Phone',
      name: 'Phone',
      count: 17,
      items: [file('a.jpg'), file('b.jpg')],
    ),
  ]
  ..folders = {
    '/Phone': [file('sub', folder: true, path: '/Phone/sub'), file('c.pdf')],
    '/Phone/sub': [file('deep.txt')],
  };

void main() {
  testWidgets('Home shows recents, categories, collections and spaces', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(400, 1600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      localised(HomePage(services: fakeServices(homeLibrary()))),
    );
    await tester.pumpAndSettle();

    expect(find.text('Phone'), findsOneWidget);
    expect(find.text('17 items'), findsOneWidget);
    expect(find.text('3 MB'), findsOneWidget);
    expect(find.text('To sort'), findsOneWidget);
    expect(find.text('9'), findsOneWidget);
    expect(find.text('Shared links'), findsOneWidget);
    expect(find.text('3 files · 3 MB'), findsOneWidget);
    expect(find.text('Offline'), findsOneWidget);
  });

  testWidgets('a failing section does not blank Home, and retries', (
    tester,
  ) async {
    final library = homeLibrary()
      ..failures['recent'] = const ApiFailure(ApiFailureKind.network)
      ..failures['spaces'] = const ApiFailure(ApiFailureKind.server);
    tester.view.physicalSize = const Size(400, 1600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      localised(HomePage(services: fakeServices(library))),
    );
    await tester.pumpAndSettle();

    expect(find.text('Images'), findsOneWidget);
    expect(find.textContaining('Could not reach'), findsOneWidget);
    expect(find.textContaining('answered with an error'), findsOneWidget);

    library.failures.clear();
    await tester.tap(find.text('Retry').first);
    await tester.pumpAndSettle();
    expect(find.text('Phone'), findsOneWidget);
  });

  testWidgets('a recent folder opens, goes down and back up', (tester) async {
    await tester.pumpWidget(
      localised(HomePage(services: fakeServices(homeLibrary()))),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('17 items'));
    await tester.pumpAndSettle();
    expect(find.byType(FolderScreen), findsOneWidget);
    expect(find.text('c.pdf'), findsOneWidget);

    await tester.tap(find.text('sub'));
    await tester.pumpAndSettle();
    expect(find.text('deep.txt'), findsOneWidget);

    // System back goes to the parent folder first, then leaves.
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.text('c.pdf'), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.byType(FolderScreen), findsNothing);
  });

  testWidgets('category browse: tabs, days, pages on scroll, list toggle', (
    tester,
  ) async {
    final library = FakeLibrary()
      ..pages = {
        null: ItemPage([
          for (var i = 0; i < 40; i++) file('today$i.jpg'),
        ], 'p2'),
        'p2': ItemPage([file('old.jpg', date: DateTime(2025, 1, 2))]),
      };
    await tester.pumpWidget(
      localised(
        CategoryScreen(
          services: fakeServices(library),
          title: 'Images',
          category: Category.images,
        ),
      ),
    );
    await tester.pumpAndSettle();
    for (final tab in ['All', 'To sort', 'Photos NAS', 'Old disk']) {
      expect(find.widgetWithText(Tab, tab), findsOneWidget);
    }
    expect(find.text('Today'), findsOneWidget);

    await tester.tap(find.byKey(const Key('layout-toggle')));
    await tester.pumpAndSettle();
    expect(find.text('today0.jpg'), findsOneWidget);

    await tester.scrollUntilVisible(
      find.text('old.jpg'),
      400,
      scrollable: find.descendant(
        of: find.byType(ListView),
        matching: find.byType(Scrollable),
      ),
    );
    expect(library.calls.where((c) => c.startsWith('browse images')), [
      'browse images null false null',
      'browse images null false p2',
    ]);
    expect(find.text('January 2, 2025'), findsOneWidget);

    await tester.tap(find.widgetWithText(Tab, 'Photos NAS'));
    await tester.pumpAndSettle();
    expect(library.calls, contains('browse images s1 false null'));
  });

  testWidgets('offline listing explains and retries', (tester) async {
    final library = FakeLibrary()
      ..pages = {
        null: ItemPage([file('a.jpg')]),
      }
      ..failures['browse'] = const ApiFailure(ApiFailureKind.network);
    await tester.pumpWidget(
      localised(
        CategoryScreen(services: fakeServices(library), title: 'Images'),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('Could not reach'), findsOneWidget);
    library.failures.clear();
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(find.text('Today'), findsOneWidget);
  });

  testWidgets('a tap opens a document on its details, with download', (
    tester,
  ) async {
    final files = FakeDeviceFiles();
    final library = FakeLibrary()
      ..pages = {
        null: ItemPage([file('report.pdf')]),
      };
    await tester.pumpWidget(
      localised(
        CategoryScreen(
          services: fakeServices(library, files: files),
          title: 'Documents',
          category: Category.documents,
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('report.pdf'));
    await tester.pumpAndSettle();
    expect(find.textContaining('No preview'), findsOneWidget);
    expect(find.text('2 KB'), findsOneWidget);

    await tester.tap(find.byKey(const Key('download')));
    await tester.pumpAndSettle();
    expect(find.text('Downloaded'), findsOneWidget);
    await tester.tap(find.text('Open'));
    expect(files.calls.last, 'open content://downloads/1');
    await tester.tap(find.byKey(const Key('download-close')));
    await tester.pump();
    expect(find.byKey(const Key('download-bar')), findsNothing);
  });

  testWidgets('viewer: swipe to the next item, video player, info sheet', (
    tester,
  ) async {
    final library = FakeLibrary();
    final source = FixedItems([
      file('a.jpg'),
      file('notes.txt'),
      file('b.mp4'),
    ]);
    await tester.pumpWidget(
      localised(
        ViewerScreen(
          services: fakeServices(library),
          source: source,
          initial: source.items.first,
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 100));
    // The text file is not part of the slideshow.
    expect(find.textContaining('a.jpg · 1 of 2'), findsOneWidget);

    await tester.tap(find.byKey(const Key('info')));
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pump(const Duration(milliseconds: 500));
    expect(find.text('Acme Cam 3'), findsOneWidget);
    expect(find.text('4 KB'), findsOneWidget);
    expect(find.text('/Trips'), findsOneWidget);
    await tester.tapAt(const Offset(10, 10));
    await tester.pump(const Duration(milliseconds: 500));

    await tester.drag(find.byType(PageView), const Offset(-600, 0));
    await tester.pumpAndSettle();
    expect(find.textContaining('b.mp4 · 2 of 2'), findsOneWidget);
    expect(find.textContaining('active=true'), findsOneWidget);
  });

  testWidgets('Photos fetches when opened and jumps to a month', (
    tester,
  ) async {
    final library = FakeLibrary()
      ..pages = {
        null: ItemPage([file('a.jpg', date: DateTime(2026, 6, 14))]),
      };
    final services = fakeServices(library);
    await tester.pumpWidget(
      localised(PhotosPage(services: services, active: false)),
    );
    expect(library.calls, isEmpty);
    await tester.pumpWidget(
      localised(PhotosPage(services: services, active: true)),
    );
    await tester.pumpAndSettle();
    expect(find.text('June 2026'), findsOneWidget);
    expect(find.text('Yesterday'), findsOneWidget);

    await tester.tap(find.byKey(const Key('jump-to-month')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('March 2025'));
    await tester.pumpAndSettle();
    expect(find.text('From March 2025'), findsOneWidget);
    expect(library.calls.last, 'photos null 2025-04-01 00:00:00.000');
  });

  testWidgets('French strings and dates', (tester) async {
    final library = FakeLibrary()
      ..pages = {
        null: ItemPage([file('a.jpg', date: DateTime(2025, 1, 2))]),
      };
    await tester.pumpWidget(
      localised(
        PhotosPage(services: fakeServices(library), active: true),
        locale: const Locale('fr'),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text('Janvier 2025'), findsOneWidget);
    expect(find.text('2 janvier 2025'), findsOneWidget);
  });
}
