// ignore_for_file: prefer_initializing_formals
// (private named parameters cannot be initializing formals)

import 'package:dio/dio.dart';
import 'package:e_drive_api/e_drive_api.dart';

/// The one place that talks HTTP to an e-drive instance.
///
/// Wraps a [Dio] configured with timeouts, adds `Authorization: Bearer <token>` when the phone is paired (the app has
/// no cookie and sends no CSRF header) and reports a `401` on an authenticated call through [onUnauthorized]: the
/// token was revoked, so the app goes back to pairing. The generated client ([api]) is built on top of it.
class ApiClient {
  ApiClient({
    required Uri baseUrl,
    String? token,
    this.onUnauthorized,
    HttpClientAdapter? adapter,
    Duration connectTimeout = const Duration(seconds: 10),
    Duration sendTimeout = const Duration(seconds: 15),
    Duration receiveTimeout = const Duration(seconds: 20),
  }) : baseUrl = _withoutTrailingSlash(baseUrl),
       _token = token,
       dio = Dio(
         BaseOptions(
           baseUrl: _withoutTrailingSlash(baseUrl).toString(),
           connectTimeout: connectTimeout,
           sendTimeout: sendTimeout,
           receiveTimeout: receiveTimeout,
           headers: const {'Accept': 'application/json'},
         ),
       ) {
    if (adapter != null) dio.httpClientAdapter = adapter;
    dio.interceptors.add(
      InterceptorsWrapper(
        onRequest: (options, handler) {
          final t = _token;
          if (t != null) options.headers['Authorization'] = 'Bearer $t';
          handler.next(options);
        },
        onError: (error, handler) {
          if (error.response?.statusCode == 401 && _token != null) {
            onUnauthorized?.call();
          }
          handler.next(error);
        },
      ),
    );
    // No generated auth interceptors: the bearer is added above.
    api = EDriveApi(dio: dio, interceptors: const []);
  }

  final Uri baseUrl;
  final Dio dio;
  final String? _token;
  late final EDriveApi api;

  /// Called when an authenticated request answers 401 (the device was revoked on the server).
  final void Function()? onUnauthorized;

  DefaultApi get defaultApi => api.getDefaultApi();

  /// For what does not go through [dio] (the video player).
  Map<String, String> get authHeaders => {
    if (_token != null) 'Authorization': 'Bearer $_token',
  };

  void close() => dio.close(force: true);

  static Uri _withoutTrailingSlash(Uri u) {
    final path = u.path.endsWith('/')
        ? u.path.substring(0, u.path.length - 1)
        : u.path;
    return u.replace(path: path);
  }
}

/// Why a call to the instance failed, in terms the UI can explain.
enum ApiFailureKind {
  /// Unreachable, DNS failure, TLS error or timeout.
  network,

  /// 401: the token is no longer valid.
  unauthorized,

  /// 404: for pairing, an unknown, expired or already used code.
  notFound,

  /// 429: too many attempts from this address.
  rateLimited,

  /// Any other HTTP status or an unreadable answer.
  server,
}

class ApiFailure implements Exception {
  const ApiFailure(this.kind, {this.statusCode, this.cause});

  final ApiFailureKind kind;
  final int? statusCode;
  final Object? cause;

  /// Maps what Dio throws; anything else becomes [ApiFailureKind.server].
  factory ApiFailure.from(Object error) {
    if (error is ApiFailure) return error;
    if (error is DioException) {
      final code = error.response?.statusCode;
      if (code != null) {
        return ApiFailure(
          switch (code) {
            401 => ApiFailureKind.unauthorized,
            404 => ApiFailureKind.notFound,
            429 => ApiFailureKind.rateLimited,
            _ => ApiFailureKind.server,
          },
          statusCode: code,
          cause: error,
        );
      }
      // Serialization problems of the generated client surface as `unknown` with an Error; socket and TLS problems
      // carry an Exception.
      final unreadable =
          error.type == DioExceptionType.unknown && error.error is Error;
      return ApiFailure(
        unreadable ? ApiFailureKind.server : ApiFailureKind.network,
        cause: error,
      );
    }
    return ApiFailure(ApiFailureKind.server, cause: error);
  }

  @override
  String toString() =>
      'ApiFailure($kind${statusCode == null ? '' : ', $statusCode'})';
}
