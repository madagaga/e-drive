import 'dart:async';

import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/backup/backup_remote.dart';
import 'package:edrive/core/inbox/inbox_api.dart';
import 'package:edrive/core/library/models.dart';

InboxSuggestion suggestion({String space = 's1', String path = '/Bills'}) =>
    InboxSuggestion(
      spaceId: space,
      spaceName: space == 's1' ? 'Docs' : 'Photos',
      path: path,
      reason: 'r',
      reasonCode: 'folderName',
      reasonParams: const {'folder': 'Bills'},
    );

InboxEntry entry(
  String name, {
  InboxSuggestion? suggested,
  bool noSuggestion = false,
  bool readOnly = false,
  bool folder = false,
  int children = 0,
}) => InboxEntry(
  spaceName: 'Docs',
  readOnly: readOnly,
  children: children,
  suggestion: noSuggestion ? null : suggested ?? suggestion(),
  item: FileItem(
    spaceId: 's1',
    id: 'id-$name',
    name: name,
    path: '/To sort/$name',
    date: DateTime(2026, 6, 10),
    category: folder ? Category.other : categoryOfName(name),
    isFolder: folder,
    size: folder ? null : 10,
  ),
);

/// Records the calls; [failures] and [gates] are by the first word of a call.
class FakeInbox implements InboxApi {
  FakeInbox([List<InboxEntry> entries = const []]) : entries = [...entries];

  List<InboxEntry> entries;
  final List<String> calls = [];
  final Map<String, ApiFailure> failures = {};
  final Map<String, Completer<void>> gates = {};

  /// What [accept] answers without a chosen destination.
  bool moving = false;

  Future<void> _call(String call) async {
    calls.add(call);
    final name = call.split(' ').first;
    await gates[name]?.future;
    final f = failures[name];
    if (f != null) throw f;
  }

  @override
  Future<InboxListing> list() async {
    await _call('list');
    return InboxListing(spaceId: 's1', path: '/To sort', entries: entries);
  }

  @override
  Future<List<RemoteSpace>> spaces() async => const [
    RemoteSpace(id: 's1', name: 'Docs', writable: true),
    RemoteSpace(id: 's3', name: 'Archive', writable: false),
  ];

  @override
  Future<bool> accept(
    String spaceId,
    String nodeId, {
    String? destinationSpaceId,
    String? destinationPath,
  }) async {
    await _call(
      destinationPath == null
          ? 'accept $nodeId'
          : 'accept $nodeId $destinationSpaceId $destinationPath',
    );
    return destinationSpaceId == null ? moving : destinationSpaceId != spaceId;
  }

  @override
  Future<void> dismiss(String spaceId, String nodeId) =>
      _call('dismiss $nodeId');

  @override
  Future<void> undo(String spaceId, String nodeId) => _call('undo $nodeId');

  @override
  Future<String> trash(String spaceId, String nodeId) async {
    await _call('trash $nodeId');
    return 'trash-$nodeId';
  }

  @override
  Future<void> restore(String spaceId, String trashId) =>
      _call('restore $trashId');
}
