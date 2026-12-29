import 'dart:io';

import 'package:edrive/core/backup/backup_scheduler.dart';
import 'package:edrive/core/share/share_models.dart';
import 'package:edrive/core/share/share_platform.dart';
import 'package:edrive/core/share/share_scheduler.dart';
import 'package:edrive/core/share/share_services.dart';
import 'package:edrive/core/share/share_store.dart';

import 'backup_fakes.dart';
import 'library_fakes.dart';

const texts = BackupNotificationTexts(channelName: 'c', title: 't', text: '');

/// The phone: the bytes behind each shared URI, copied into a real temporary directory.
class FakeSharePlatform implements SharePlatform {
  final Directory dir = Directory.systemTemp.createTempSync('edrive_share');
  final Map<String, List<int>> content = {};
  final Map<String, CopyFailure> failures = {};
  IncomingShare? incoming;
  int free = 1 << 40;
  int cancels = 0;
  final List<bool> finished = [];
  void Function()? _onShare;

  /// Runs before each copy.
  Future<void> Function(String uri)? beforeCopy;

  @override
  set onShare(void Function()? callback) => _onShare = callback;

  void deliver(IncomingShare share) {
    incoming = share;
    _onShare?.call();
  }

  @override
  Future<IncomingShare?> take() async {
    final s = incoming;
    incoming = null;
    return s;
  }

  @override
  Future<Directory> directory() async => dir;

  @override
  Future<int> freeSpace() async => free;

  @override
  Future<int> copy(String uri, String id) async {
    await beforeCopy?.call(uri);
    final f = failures[uri];
    if (f != null) throw CopyException(f);
    final bytes = content[uri]!;
    // Synchronous: widget tests run in a fake async zone, where real I/O futures do not complete.
    File('${dir.path}/$id').writeAsBytesSync(bytes);
    return bytes.length;
  }

  @override
  Future<void> cancelCopy() async => cancels++;

  @override
  Future<void> finish({required bool leave}) async => finished.add(leave);

  List<String> get copies => [
    for (final f in dir.listSync()) f.path.split(RegExp(r'[\\/]')).last,
  ];
}

class FakeShareScheduler implements ShareScheduler {
  /// The `running` flag of each request.
  final List<bool> requests = [];
  int cancels = 0;

  @override
  Future<void> enqueue(
    BackupNotificationTexts texts, {
    required bool running,
  }) async => requests.add(running);

  @override
  Future<void> cancel() async => cancels++;
}

class ShareRig {
  ShareRig({this.paired = true});

  bool paired;
  final MemoryShareStore store = MemoryShareStore();
  final FakeSharePlatform platform = FakeSharePlatform();
  final FakeShareScheduler scheduler = FakeShareScheduler();
  final BackupRig backup = BackupRig();
  final FakeLibrary library = FakeLibrary();
  DateTime time = DateTime(2026, 6, 15, 12);

  FakeRemote get remote => backup.remote;

  late final ShareServices services = ShareServices(
    store: store,
    platform: platform,
    scheduler: scheduler,
    backupSettings: backup.services.settings,
    remote: () => paired ? remote : null,
    library: () => paired ? library : null,
    clock: () => time,
  );

  /// A share of one file per entry, not copied yet.
  IncomingShare share(Map<String, List<int>> files) {
    final list = <IncomingFile>[];
    for (final e in files.entries) {
      final uri = 'content://other/${e.key}';
      platform.content[uri] = e.value;
      list.add(IncomingFile(uri: uri, name: e.key, size: e.value.length));
    }
    return IncomingShare(list);
  }

  /// A file already copied and queued.
  Future<ShareItem> queue(
    String name,
    List<int> bytes, {
    ShareDestination destination = const ShareDestination.inbox(),
  }) async {
    final path = '${platform.dir.path}/$name';
    File(path).writeAsBytesSync(bytes);
    final item = ShareItem(
      id: name,
      name: name,
      size: bytes.length,
      path: path,
      destination: destination,
      createdAt: store.items.length,
    );
    await store.addAll([item]);
    return item;
  }
}
