import 'dart:typed_data';

import 'package:dio/dio.dart';

import '../api_client.dart';

/// What `GET /api/app/android` says.
class UpdateInfo {
  const UpdateInfo({
    this.available = false,
    this.version,
    this.size,
    this.sha256,
    this.minApp,
  });

  /// Whether the instance has an APK to give.
  final bool available;
  final String? version;
  final int? size;

  /// Lower or upper case hex.
  final String? sha256;

  /// Oldest app the instance still works with.
  final String? minApp;

  static UpdateInfo fromJson(Map<dynamic, dynamic> j) {
    String? text(String k) => j[k] is String ? j[k] as String : null;
    return UpdateInfo(
      available: j['available'] == true,
      version: text('version'),
      size: j['size'] is int ? j['size'] as int : null,
      sha256: text('sha256'),
      minApp: text('min_app'),
    );
  }
}

/// The instance's side of the app update.
abstract interface class UpdateSource {
  /// Null when the instance knows nothing about updates (an older one). Throws on any other failure.
  Future<UpdateInfo?> info();

  /// The APK, as it arrives.
  Future<Stream<Uint8List>> apk(CancelToken cancel);
}

/// [UpdateSource] on the paired instance. Redirects are not followed, so the bearer token never leaves it.
class HttpUpdateSource implements UpdateSource {
  HttpUpdateSource(this._client);

  final ApiClient _client;

  @override
  Future<UpdateInfo?> info() async {
    try {
      final res = await _client.dio.get<dynamic>(
        '/api/app/android',
        options: Options(followRedirects: false),
      );
      final data = res.data;
      return data is Map && data.containsKey('available')
          ? UpdateInfo.fromJson(data)
          : null;
    } on DioException catch (e) {
      final code = e.response?.statusCode;
      if (code == 403 || code == 404) return null;
      rethrow;
    }
  }

  @override
  Future<Stream<Uint8List>> apk(CancelToken cancel) async {
    final res = await _client.dio.get<ResponseBody>(
      '/api/app/android/apk',
      cancelToken: cancel,
      options: Options(
        responseType: ResponseType.stream,
        followRedirects: false,
        receiveTimeout: const Duration(seconds: 60),
        headers: const {'Accept': 'application/vnd.android.package-archive'},
      ),
    );
    return res.data!.stream;
  }
}
