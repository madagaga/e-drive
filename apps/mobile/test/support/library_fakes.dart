import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:edrive/core/api_client.dart';
import 'package:edrive/core/inbox/inbox_api.dart';
import 'package:edrive/core/library/device_files.dart';
import 'package:edrive/core/library/downloads.dart';
import 'package:edrive/core/library/library_api.dart';
import 'package:edrive/core/library/models.dart';
import 'package:edrive/core/library/thumbnails.dart';
import 'package:edrive/features/browse/services.dart';
import 'package:edrive/l10n/gen/app_localizations.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

/// The fixed "today" of the widget tests.
final now = DateTime(2026, 6, 15, 12);

FileItem file(
  String name, {
  String space = 's1',
  String? path,
  DateTime? date,
  Category? category,
  int? size = 2048,
  bool folder = false,
}) => FileItem(
  spaceId: space,
  spaceName: 'Photos NAS',
  id: 'id-$name',
  name: name,
  path: path ?? '/Trips/$name',
  date: date ?? now,
  category: category ?? categoryOfName(name),
  size: folder ? null : size,
  isFolder: folder,
);

class FakeLibrary implements LibraryApi {
  Map<Category, CategoryTotal> totals = const {
    Category.images: CategoryTotal(count: 3, bytes: 3 * 1024 * 1024),
  };
  List<RecentFolder> recentFolders = [];
  List<SpaceInfo> spaceList = const [
    SpaceInfo(id: 's1', name: 'Photos NAS', state: SpaceState.active),
    SpaceInfo(id: 's2', name: 'Old disk', state: SpaceState.offline),
  ];

  /// Pages of [browse] and [photos], by cursor (null first).
  Map<String?, ItemPage> pages = {null: const ItemPage([])};
  Map<String, List<FileItem>> folders = {};
  List<FileItem> found = [];
  ReceivingState inbox = const ReceivingState(enabled: true, pending: 9);

  /// Calls named here throw.
  final Map<String, ApiFailure> failures = {};
  final List<String> calls = [];

  Future<T> _answer<T>(String call, T Function() value) async {
    calls.add(call);
    final f = failures[call.split(' ').first];
    if (f != null) throw f;
    return value();
  }

  @override
  Future<Map<Category, CategoryTotal>> categoryTotals({String? space}) =>
      _answer('totals ${space ?? ''}', () => totals);
  @override
  Future<List<RecentFolder>> recent() => _answer('recent', () => recentFolders);
  @override
  Future<List<SpaceInfo>> spaces() => _answer('spaces', () => spaceList);

  @override
  Future<ItemPage> browse({
    Category? category,
    String? space,
    bool inbox = false,
    String? cursor,
  }) => _answer(
    'browse ${category?.name} $space $inbox $cursor',
    () => pages[cursor]!,
  );

  @override
  Future<ItemPage> photos({String? cursor, DateTime? before}) =>
      _answer('photos $cursor $before', () => pages[cursor]!);
  @override
  Future<List<MonthCount>> photoMonths(int tzOffsetMinutes) =>
      _answer('months', () => const [MonthCount(2025, 3, 4)]);
  @override
  Future<List<FileItem>> folder(String spaceId, String path) =>
      _answer('folder $spaceId $path', () => folders[path] ?? []);
  @override
  Future<List<FileItem>> search(
    String query, {
    Category? category,
    CancelToken? cancel,
  }) => _answer('search $query', () => found);
  @override
  Future<List<FileItem>> favorites() => _answer('favorites', () => found);
  @override
  Future<List<AlbumInfo>> albums() => _answer('albums', () => []);
  @override
  Future<List<FileItem>> album(String id) => _answer('album $id', () => []);
  @override
  Future<List<LinkInfo>> links() => _answer('links', () => []);
  @override
  Future<ReceivingState> receiving() => _answer('receiving', () => inbox);
  @override
  Future<MediaInfo> mediaInfo(FileItem item) => _answer(
    'info ${item.name}',
    () => MediaInfo(
      name: item.name,
      size: 4096,
      date: item.date,
      folderPath: '/Trips',
      spaceName: 'Photos NAS',
      camera: 'Acme Cam 3',
      width: 4000,
      height: 3000,
    ),
  );

  Future<ThumbAnswer> Function(FileItem, bool, CancelToken?)? onThumbnail;
  @override
  Future<ThumbAnswer> thumbnail(
    FileItem item, {
    required bool large,
    CancelToken? cancel,
  }) =>
      onThumbnail?.call(item, large, cancel) ??
      Future<ThumbAnswer>.value(ThumbNone());

  @override
  Uri contentUri(FileItem item) =>
      Uri.parse('http://nas.local/content?path=${item.path}');
  @override
  Map<String, String> get headers => {'Authorization': 'Bearer t'};

  Future<DownloadStream> Function(FileItem, CancelToken)? onDownload;
  @override
  Future<DownloadStream> download(FileItem item, CancelToken cancel) =>
      onDownload?.call(item, cancel) ??
      Future.value(
        DownloadStream(Stream.value(Uint8List.fromList([1, 2, 3])), 3),
      );
}

class FakeDeviceFiles implements DeviceFiles {
  FakeDeviceFiles([this.cache]);

  final Directory? cache;
  final List<String> calls = [];
  final List<int> chunkSizes = [];
  final List<int> written = [];
  bool refuse = false;
  bool writeFails = false;

  @override
  Future<Directory> cacheDirectory() async => cache!;
  @override
  Future<String?> create(String name, String mime) async {
    calls.add('create $name $mime');
    return refuse ? null : 'h1';
  }

  @override
  Future<void> write(String handle, Uint8List bytes) async {
    if (writeFails) throw const FileSystemException('disk full');
    chunkSizes.add(bytes.length);
    written.addAll(bytes);
  }

  @override
  Future<String> finish(String handle) async {
    calls.add('finish');
    return 'content://downloads/1';
  }

  @override
  Future<void> abort(String handle) async => calls.add('abort');
  @override
  Future<bool> open(String uri, String mime) async {
    calls.add('open $uri');
    return true;
  }

  @override
  Future<bool> share(String uri, String mime) async => true;
}

/// Services on fakes; the player is a box that names its URL.
BrowseServices fakeServices(
  FakeLibrary library, {
  FakeDeviceFiles? files,
  ThumbnailSource thumbnails = const NoThumbnails(),
  InboxApi? inbox,
}) => BrowseServices(
  api: library,
  inbox: inbox,
  thumbnails: thumbnails,
  downloads: DownloadManager(library, files ?? FakeDeviceFiles()),
  clock: () => now,
  video: (context, url, headers, {required active, required onError}) =>
      Text(key: const Key('fake-video'), '$url active=$active'),
);

/// A screen inside the localised app.
Widget localised(Widget child, {Locale locale = const Locale('en')}) =>
    MaterialApp(
      locale: locale,
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      home: child,
    );
