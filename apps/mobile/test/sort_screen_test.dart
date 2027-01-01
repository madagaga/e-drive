import 'dart:async';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/inbox/inbox_api.dart';
import 'package:edrive/core/library/models.dart';
import 'package:edrive/features/browse/category_screen.dart';
import 'package:edrive/features/inbox/sort_screen.dart';
import 'package:edrive/l10n/gen/app_localizations_en.dart';
import 'package:edrive/theme/theme.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/inbox_fakes.dart';
import 'support/library_fakes.dart';

const tap = Duration(milliseconds: 400);

void main() {
  late FakeInbox inbox;
  late FakeLibrary library;

  setUp(() => library = FakeLibrary());

  void screen(WidgetTester tester, Size size, {double textScale = 1}) {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = textScale;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  }

  /// The screen, pushed over a button so that leaving can be seen.
  Future<void> open(
    WidgetTester tester,
    List<InboxEntry> entries, {
    Locale locale = const Locale('en'),
    ThemeData? theme,
  }) async {
    inbox = FakeInbox(entries);
    final services = fakeServices(library, inbox: inbox);
    await tester.pumpWidget(
      localised(
        Builder(
          builder: (context) => Theme(
            data: theme ?? EDriveTheme.light,
            child: TextButton(
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => Theme(
                    data: theme ?? EDriveTheme.light,
                    child: SortScreen(
                      services: services,
                      clock: tester.binding.clock.now,
                    ),
                  ),
                ),
              ),
              child: const Text('open'),
            ),
          ),
        ),
        locale: locale,
      ),
    );
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    await tester.pump(tap);
  }

  Future<void> press(WidgetTester tester, String key) async {
    await tester.ensureVisible(find.byKey(Key(key)));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(Key(key)));
    await tester.pumpAndSettle();
    await tester.pump(tap);
  }

  testWidgets('shows the entry and what can be done with it', (tester) async {
    await open(tester, [entry('a.pdf'), entry('b.pdf')]);
    expect(find.text('1 of 2'), findsOneWidget);
    expect(find.text('a.pdf'), findsOneWidget);
    expect(find.text('10 B · Docs'), findsOneWidget);
    expect(find.textContaining('/Bills · Docs'), findsOneWidget);
    expect(find.text('File name matches folder “Bills”'), findsOneWidget);
    for (final label in [
      'Delete',
      'Leave it here',
      'Elsewhere…',
      'Accept',
      'Previous',
      'Skip',
    ]) {
      expect(find.text(label), findsOneWidget);
    }
    expect(find.byTooltip('Undo the last one'), findsOneWidget);
    expect(find.byTooltip('Leave'), findsOneWidget);

    await press(tester, 'sort-accept');
    expect(inbox.calls.last, 'accept id-a.pdf');
    expect(find.text('2 of 2'), findsOneWidget);

    await press(tester, 'sort-previous');
    expect(find.textContaining('Sorted: /Bills'), findsOneWidget);
    expect(find.byKey(const Key('sort-accept')), findsNothing);
    await press(tester, 'sort-undo');
    expect(inbox.calls.last, 'undo id-a.pdf');
    expect(find.byKey(const Key('sort-accept')), findsOneWidget);
  });

  testWidgets('a folder, and a file without suggestion', (tester) async {
    await open(tester, [
      entry('dir', folder: true, children: 3, noSuggestion: true),
    ]);
    expect(find.text('Folder · 3 items · Docs'), findsOneWidget);
    expect(find.text('No suggestion'), findsOneWidget);
    expect(find.byKey(const Key('sort-accept')), findsNothing);
    expect(
      find.widgetWithText(FilledButton, 'Choose a folder'),
      findsOneWidget,
    );
  });

  testWidgets('a read-only file can only be left', (tester) async {
    await open(tester, [entry('a.pdf', readOnly: true)]);
    expect(find.byKey(const Key('sort-keep')), findsOneWidget);
    for (final key in ['sort-delete', 'sort-choose', 'sort-accept']) {
      expect(find.byKey(Key(key)), findsNothing);
    }
  });

  testWidgets('a video plays on demand', (tester) async {
    await open(tester, [entry('a.mp4')]);
    expect(find.byKey(const Key('fake-video')), findsNothing);
    await press(tester, 'sort-play');
    expect(find.byKey(const Key('fake-video')), findsOneWidget);
  });

  testWidgets('another folder: writable spaces, never To sort itself', (
    tester,
  ) async {
    library.folders = {
      '/': [
        file('Bills', folder: true, path: '/Bills'),
        file('To sort', folder: true, path: '/To sort'),
      ],
    };
    await open(tester, [entry('a.pdf'), entry('b.pdf')]);
    await press(tester, 'sort-choose');
    expect(find.text('Docs'), findsOneWidget);
    expect(find.text('Archive'), findsNothing);
    expect(find.byKey(const Key('destination-inbox')), findsNothing);
    await tester.tap(find.text('Docs'));
    await tester.pumpAndSettle();
    expect(find.text('To sort'), findsNothing);
    await tester.tap(find.text('Bills'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('choose-folder')));
    await tester.pumpAndSettle();
    await tester.pump(tap);
    expect(inbox.calls.last, 'accept id-a.pdf s1 /Bills');
    // Offered in one tap for the next one, where it is not the suggestion already.
    expect(find.byType(ActionChip), findsNothing);
  });

  testWidgets('sums up, goes through the skipped ones and leaves', (
    tester,
  ) async {
    await open(tester, [entry('a.pdf'), entry('b.pdf')]);
    await press(tester, 'sort-delete');
    await press(tester, 'sort-skip');
    expect(find.text('You went through everything'), findsOneWidget);
    expect(find.text('1 deleted'), findsOneWidget);
    expect(find.text('1 skipped'), findsOneWidget);
    await press(tester, 'sort-again');
    expect(find.text('b.pdf'), findsOneWidget);
    await press(tester, 'sort-keep');
    await press(tester, 'sort-finish');
    expect(find.byType(SortScreen), findsNothing);
  });

  testWidgets('system back waits, and stays to say a refusal', (tester) async {
    await open(tester, [entry('a.pdf'), entry('b.pdf')]);
    final gate = inbox.gates['trash'] = Completer<void>();
    inbox.failures['trash'] = const ApiFailure(
      ApiFailureKind.server,
      statusCode: 403,
    );
    await tester.tap(find.byKey(const Key('sort-delete')));
    await tester.pump();
    await tester.binding.handlePopRoute();
    await tester.pump(tap);
    expect(find.byType(SortScreen), findsOneWidget);
    gate.complete();
    await tester.pumpAndSettle();
    expect(find.byType(SortScreen), findsOneWidget);
    expect(
      find.text('“a.pdf”: Update your instance to sort from the phone.'),
      findsOneWidget,
    );
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.byType(SortScreen), findsNothing);
  });

  testWidgets('an older instance is asked to be updated', (tester) async {
    inbox = FakeInbox()
      ..failures['list'] = const ApiFailure(
        ApiFailureKind.server,
        statusCode: 403,
      );
    await tester.pumpWidget(
      localised(
        SortScreen(services: fakeServices(library, inbox: inbox)),
        locale: const Locale('fr'),
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Mettez votre instance à jour pour trier depuis le téléphone.'),
      findsOneWidget,
    );
  });

  test('reasons are translated, with the English of the server if unknown', () {
    final l10n = AppLocalizationsEn();
    expect(
      suggestionReason(l10n, suggestion()),
      'File name matches folder “Bills”',
    );
    const unknown = InboxSuggestion(
      spaceId: 's1',
      spaceName: 'Docs',
      path: '/',
      reason: 'Because',
      reasonCode: 'somethingNew',
    );
    expect(suggestionReason(l10n, unknown), 'Because');
  });

  // A small phone with its system bars and large text, and the same on its side: nothing may overflow.
  for (final (name, size, scale, dark, locale) in [
    ('large text', const Size(360, 640), 2.0, false, 'en'),
    ('large text, French, dark', const Size(360, 640), 2.0, true, 'fr'),
    ('landscape', const Size(640, 360), 1.0, false, 'en'),
    ('landscape, large text', const Size(640, 360), 2.0, true, 'fr'),
  ]) {
    testWidgets('fits: $name', (tester) async {
      screen(tester, size, textScale: scale);
      tester.view.padding = const FakeViewPadding(top: 24, bottom: 48);
      const long = 'a rather long file name of a scanned invoice 2026.pdf';
      await open(
        tester,
        [
          entry(long, suggested: suggestion(path: '/Admin/Bank/Statements')),
          entry('b.mp4', noSuggestion: true),
          entry('c.pdf'),
        ],
        locale: Locale(locale),
        theme: dark ? EDriveTheme.dark : EDriveTheme.light,
      );
      inbox.failures['dismiss'] = const ApiFailure(ApiFailureKind.network);
      await press(tester, 'sort-keep');
      // The error line and the video entry; then the recent folders.
      await press(tester, 'sort-play');
      await press(tester, 'sort-previous');
      await press(tester, 'sort-accept');
      await press(tester, 'sort-previous');
      await press(tester, 'sort-skip');
      await press(tester, 'sort-skip');
      await press(tester, 'sort-delete');
      expect(find.byKey(const Key('sort-summary')), findsOneWidget);
      await press(tester, 'sort-finish');
      expect(tester.takeException(), isNull);
    });
  }

  group('entry point', () {
    Future<void> category(WidgetTester tester) async {
      await tester.pumpWidget(
        localised(
          CategoryScreen(
            services: fakeServices(library, inbox: inbox),
            title: 'To sort',
            inboxOnly: true,
          ),
        ),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('opens the sorting, then reads the list again', (tester) async {
      inbox = FakeInbox([entry('a.pdf')]);
      library.pages = {
        null: ItemPage([file('a.pdf')]),
      };
      await category(tester);
      await tester.tap(find.text('Sort one by one'));
      await tester.pumpAndSettle();
      expect(find.byType(SortScreen), findsOneWidget);
      library.calls.clear();
      library.inbox = const ReceivingState(enabled: true, pending: 0);
      await tester.tap(find.byKey(const Key('sort-close')));
      await tester.pumpAndSettle();
      expect(library.calls, contains('browse null null true null'));
      expect(find.text('Sort one by one'), findsNothing);
    });

    testWidgets('is not offered when nothing waits', (tester) async {
      inbox = FakeInbox();
      library
        ..inbox = const ReceivingState(enabled: true, pending: 0)
        ..pages = {null: const ItemPage([])};
      await category(tester);
      expect(find.text('Sort one by one'), findsNothing);
    });
  });
}
