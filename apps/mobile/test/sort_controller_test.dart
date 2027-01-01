import 'dart:async';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/inbox/inbox_api.dart';
import 'package:edrive/features/inbox/sort_controller.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/inbox_fakes.dart';

const refused = ApiFailure(ApiFailureKind.server, statusCode: 409);

void main() {
  late DateTime time;
  late FakeInbox api;

  setUp(() => time = DateTime(2026));

  Future<SortController> open(List<InboxEntry> entries) async {
    api = FakeInbox(entries);
    final c = SortController(api, clock: () => time);
    await c.load();
    return c;
  }

  /// Lets the double tap guard pass and the background calls run.
  Future<void> settle() async {
    await pumpEventQueue();
    time = time.add(const Duration(seconds: 1));
  }

  List<String> sent() => api.calls.where((c) => c != 'list').toList();

  test('goes from one entry to the next and counts', () async {
    final c = await open([entry('a'), entry('b'), entry('c'), entry('d')]);
    c.accept();
    expect(c.current!.item.name, 'b');
    await settle();
    c.delete();
    await settle();
    c.leave();
    await settle();
    c.skip();
    expect(c.finished, isTrue);
    await settle();
    expect(sent(), ['accept id-a', 'trash id-b', 'dismiss id-c']);
    expect(c.count(SortKind.sorted), 1);
    expect(c.count(SortKind.deleted), 1);
    expect(c.count(SortKind.left), 1);
    expect(c.skipped.map((e) => e.item.name), ['d']);

    c.again();
    expect(c.queue.map((e) => e.item.name), ['d']);
    expect(c.current!.item.name, 'd');
    expect(c.canUndo, isFalse);
  });

  test('a double tap does not decide for the next entry', () async {
    final c = await open([entry('a'), entry('b'), entry('c')]);
    c.delete();
    time = time.add(const Duration(milliseconds: 200));
    c.delete();
    c.leave();
    c.accept();
    await pumpEventQueue();
    expect(sent(), ['trash id-a']);
    expect(c.current!.item.name, 'b');

    time = time.add(const Duration(milliseconds: 100));
    c.delete();
    await pumpEventQueue();
    expect(sent(), ['trash id-a', 'trash id-b']);
  });

  test('a refused decision gives the entry back and names it', () async {
    final c = await open([entry('a'), entry('b'), entry('c')]);
    api.failures['trash'] = refused;
    c.delete();
    expect(c.current!.item.name, 'b');
    await settle();
    expect(c.error!.name, 'a');
    expect(c.error!.failure.statusCode, 409);
    expect(c.outcomes, isEmpty);
    expect(c.canUndo, isFalse);
    // The next decision clears the line.
    c.leave();
    expect(c.error, isNull);
  });

  test('a refusal of an older server keeps its 403', () async {
    final c = await open([entry('a')]);
    api.failures['dismiss'] = const ApiFailure(
      ApiFailureKind.server,
      statusCode: 403,
    );
    c.leave();
    await settle();
    expect(c.error!.failure.statusCode, 403);
  });

  test('a failed listing is kept to be said', () async {
    api = FakeInbox();
    api.failures['list'] = const ApiFailure(
      ApiFailureKind.server,
      statusCode: 403,
    );
    final c = SortController(api);
    await c.load();
    expect(c.loadError!.statusCode, 403);
    expect(c.loading, isFalse);
  });

  test('undo waits for the decision to be sent, latest first', () async {
    final c = await open([entry('a'), entry('b'), entry('c')]);
    final gate = api.gates['dismiss'] = Completer<void>();
    c.delete();
    await settle();
    c.leave();
    await settle();

    final undone = c.undoLast();
    await pumpEventQueue();
    expect(sent(), ['trash id-a', 'dismiss id-b']);
    gate.complete();
    await undone;
    expect(sent().last, 'undo id-b');
    expect(c.current!.item.name, 'b');
    expect(c.outcomes.keys, ['s1/id-a']);

    await settle();
    await c.undoLast();
    expect(sent().last, 'restore trash-id-a');
    expect(c.current!.item.name, 'a');
    expect(c.canUndo, isFalse);
  });

  test('calls are sent one at a time', () async {
    final c = await open([entry('a'), entry('b'), entry('c')]);
    final gate = api.gates['trash'] = Completer<void>();
    c.delete();
    await settle();
    c.leave();
    await settle();
    expect(sent(), ['trash id-a']);
    gate.complete();
    await pumpEventQueue();
    expect(sent(), ['trash id-a', 'dismiss id-b']);
  });

  test('a move to another space cannot be undone', () async {
    final c = await open([
      entry('a', suggested: suggestion(space: 's2')),
      entry('b'),
    ]);
    c.accept();
    expect(c.canUndo, isFalse);
    await settle();
    expect(c.outcomes['s1/id-a']!.moving, isTrue);
    await c.undo('s1/id-a');
    expect(sent(), ['accept id-a']);
  });

  test('nor a move the server says goes to another space', () async {
    final c = await open([entry('a'), entry('b')]);
    api.moving = true;
    c.accept();
    await settle();
    expect(c.canUndo, isFalse);
    expect(c.outcomes['s1/id-a']!.moving, isTrue);
  });

  test('a chosen folder is sent and offered again', () async {
    final c = await open([
      for (var i = 0; i < 6; i++) entry('$i', noSuggestion: true),
    ]);
    c.accept();
    expect(c.current!.item.name, '0');
    for (var i = 0; i < 4; i++) {
      c.moveTo(c.current!, SortFolder('s1', 'Docs', '/f$i'));
      await settle();
    }
    expect(sent().first, 'accept id-0 s1 /f0');
    expect(c.recent.map((f) => f.path), ['/f3', '/f2', '/f1']);
  });

  test('a choice made for another entry is dropped', () async {
    final c = await open([entry('a'), entry('b')]);
    final a = c.current!;
    c.skip();
    await settle();
    c.moveTo(a, const SortFolder('s1', 'Docs', '/x'));
    await settle();
    expect(sent(), isEmpty);
  });

  test('a read-only entry can only be left', () async {
    final c = await open([entry('a', readOnly: true), entry('b')]);
    c.accept();
    c.delete();
    c.moveTo(c.current!, const SortFolder('s1', 'Docs', '/x'));
    expect(c.current!.item.name, 'a');
    c.leave();
    await settle();
    expect(sent(), ['dismiss id-a']);
  });

  test('leaving waits for the calls, and stays after a refusal', () async {
    final c = await open([entry('a')]);
    final gate = api.gates['trash'] = Completer<void>();
    api.failures['trash'] = refused;
    c.delete();
    bool? left;
    unawaited(c.close().then((v) => left = v));
    await pumpEventQueue();
    expect((left, c.leaving), (null, true));
    gate.complete();
    await pumpEventQueue();
    expect(left, isFalse);
    expect(c.error!.name, 'a');
    // It has been said: leaving again works.
    expect(await c.close(), isTrue);
  });

  test('the receiving folder and what is in it are no destination', () {
    const listing = InboxListing(spaceId: 's1', path: '/To sort', entries: []);
    expect(listing.isInside('s1', '/To sort'), isTrue);
    expect(listing.isInside('s1', '/To sort/x'), isTrue);
    expect(listing.isInside('s1', '/To sorting'), isFalse);
    expect(listing.isInside('s2', '/To sort'), isFalse);
    expect(
      const InboxListing(
        spaceId: 's1',
        path: '/',
        entries: [],
      ).isInside('s1', '/anything'),
      isTrue,
    );
  });
}
