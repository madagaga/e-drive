//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//

import 'dart:async';

import 'package:built_value/json_object.dart';
import 'package:built_value/serializer.dart';
import 'package:dio/dio.dart';

import 'package:e_drive_api/src/api_util.dart';
import 'package:e_drive_api/src/model/album_view.dart';
import 'package:e_drive_api/src/model/android_app.dart';
import 'package:e_drive_api/src/model/auth_state.dart';
import 'package:e_drive_api/src/model/browse_page.dart';
import 'package:e_drive_api/src/model/claim_device_pairing200_response.dart';
import 'package:e_drive_api/src/model/claim_device_pairing_request.dart';
import 'package:e_drive_api/src/model/error.dart';
import 'package:e_drive_api/src/model/inline_object1.dart';
import 'package:e_drive_api/src/model/kind_stats.dart';
import 'package:e_drive_api/src/model/list_albums200_response.dart';
import 'package:e_drive_api/src/model/list_links200_response.dart';
import 'package:e_drive_api/src/model/list_nodes200_response.dart';
import 'package:e_drive_api/src/model/list_spaces200_response.dart';
import 'package:e_drive_api/src/model/media_detail.dart';
import 'package:e_drive_api/src/model/photos_page.dart';
import 'package:e_drive_api/src/model/photos_summary.dart';
import 'package:e_drive_api/src/model/poll_device_pairing200_response.dart';
import 'package:e_drive_api/src/model/poll_device_pairing_request.dart';
import 'package:e_drive_api/src/model/receiving_folder.dart';
import 'package:e_drive_api/src/model/recent_files.dart';
import 'package:e_drive_api/src/model/search_result.dart';
import 'package:e_drive_api/src/model/version.dart';

class DefaultApi {

  final Dio _dio;

  final Serializers _serializers;

  const DefaultApi(this._dio, this._serializers);

  /// The files of a kind, newest first
  /// The files of every active space (or one) of a kind, newest modification first (then space id, then node id), paged by an opaque cursor that names a position in that order: files that appear or disappear between two requests never cause duplicates or gaps among the others. A client groups the page by day from &#x60;node.mtime&#x60;. The visibility rules are those of &#x60;getKindStats&#x60;. Every item carries the size, the date, the favourite flag and, for images and videos, the &#x60;media&#x60; block with the thumbnail fields (as in folder listings).  With &#x60;source&#x3D;inbox&#x60; only the files waiting in the receiving folder are listed (see &#x60;getReceivingFolder&#x60;): none when the feature is off, and the subfolders are included only when the setting says so; a file the owner already accepted or dismissed is not listed. Spaces that are not active are not queried and are listed in &#x60;skipped_spaces&#x60;. 
  ///
  /// Parameters:
  /// * [kind] - The kind of file (default any file). `media` is images and videos together; `other` is every file that is none of documents, images, videos, audio or archives. 
  /// * [space] - Restrict the listing to this space (`404` when it does not exist).
  /// * [source_] - Restrict the listing to the files waiting in the receiving folder.
  /// * [cursor] - The `next_cursor` of the previous page.
  /// * [limit] - Page size (default 100, at most 500).
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [BrowsePage] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<BrowsePage>> browseFiles({ 
    String? kind,
    String? space,
    String? source_,
    String? cursor,
    int? limit = 100,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/browse';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      if (kind != null) r'kind': encodeQueryParameter(_serializers, kind, const FullType(String)),
      if (space != null) r'space': encodeQueryParameter(_serializers, space, const FullType(String)),
      if (source_ != null) r'source': encodeQueryParameter(_serializers, source_, const FullType(String)),
      if (cursor != null) r'cursor': encodeQueryParameter(_serializers, cursor, const FullType(String)),
      if (limit != null) r'limit': encodeQueryParameter(_serializers, limit, const FullType(int)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    BrowsePage? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(BrowsePage),
      ) as BrowsePage;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<BrowsePage>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Claim a pairing with the scanned code (phone)
  /// Unauthenticated, and exempt from the CSRF header (the app has no cookie). An unknown, expired or already used code answers &#x60;404&#x60; (&#x60;invalid_pairing_code&#x60;) and counts as a failure of the caller&#39;s address: like login, 5 failures in 15 minutes lock it for a minute, doubling up to an hour (&#x60;429&#x60;). The pairing then waits for the owner&#39;s decision in the web UI. 
  ///
  /// Parameters:
  /// * [claimDevicePairingRequest] 
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [ClaimDevicePairing200Response] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<ClaimDevicePairing200Response>> claimDevicePairing({ 
    required ClaimDevicePairingRequest claimDevicePairingRequest,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/devices/pair/claim';
    final _options = Options(
      method: r'POST',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[],
        ...?extra,
      },
      contentType: 'application/json',
      validateStatus: validateStatus,
    );

    dynamic _bodyData;

    try {
      const _type = FullType(ClaimDevicePairingRequest);
      _bodyData = _serializers.serialize(claimDevicePairingRequest, specifiedType: _type);

    } catch(error, stackTrace) {
      throw DioException(
         requestOptions: _options.compose(
          _dio.options,
          _path,
        ),
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    final _response = await _dio.request<Object>(
      _path,
      data: _bodyData,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    ClaimDevicePairing200Response? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(ClaimDevicePairing200Response),
      ) as ClaimDevicePairing200Response;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<ClaimDevicePairing200Response>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Get an album with its items
  /// The items in the order of the album. Items whose file has vanished (or whose space is not active) are left out of &#x60;items&#x60;, not deleted from the album: they come back with the file. &#x60;album.count&#x60; is the number of items stored. All the items are returned at once. 
  ///
  /// Parameters:
  /// * [albumId] - Id of a virtual album.
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [AlbumView] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<AlbumView>> getAlbum({ 
    required String albumId,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/albums/{albumId}'.replaceAll('{' r'albumId' '}', encodeQueryParameter(_serializers, albumId, const FullType(String)).toString());
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    AlbumView? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(AlbumView),
      ) as AlbumView;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<AlbumView>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// The Android app this instance offers
  /// Public: a phone that does not have the app yet has no credential. &#x60;HEAD&#x60; is accepted too. A server without an app (a development build, a binary outside the image) answers &#x60;available: false&#x60; with null fields. 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [AndroidApp] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<AndroidApp>> getAndroidApp({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/app/android';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    AndroidApp? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(AndroidApp),
      ) as AndroidApp;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<AndroidApp>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Authentication state
  /// Always public. &#x60;setup_required&#x60; is true while no account exists; the one-time setup token is then printed in the server log (and in &#x60;edrive serve&#x60; output). 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [AuthState] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<AuthState>> getAuthState({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/auth/me';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    AuthState? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(AuthState),
      ) as AuthState;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<AuthState>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Number and size of the files per kind
  /// For every kind of file (images, videos, documents, audio, archives, other; always all six, in that order, with zeros when there is none), the number of files and their total size in bytes, over every active space or one. The kind is decided from the file extension, like the &#x60;kind&#x60; filter of &#x60;searchNodes&#x60; (&#x60;other&#x60; is every file that is none of the others). Folders, tombstoned files, files hidden by the owner and everything below a hidden or tombstoned folder (or a folder named with a leading dot) are not counted. The figures come from one aggregate pass over the index of each space, kept for a couple of minutes: they can lag behind the latest changes by that long. Spaces that are not active are not queried and are listed in &#x60;skipped_spaces&#x60;. 
  ///
  /// Parameters:
  /// * [space] - Restrict the figures to this space (`404` when it does not exist).
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [KindStats] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<KindStats>> getKindStats({ 
    String? space,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/stats/kinds';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      if (space != null) r'space': encodeQueryParameter(_serializers, space, const FullType(String)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    KindStats? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(KindStats),
      ) as KindStats;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<KindStats>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Details of an image or a video
  /// What the lightbox shows and the listings leave out: camera make and model, the folder, the size on disk and the virtual albums that contain the file. &#x60;404&#x60; for a node that is not an image or a video. 
  ///
  /// Parameters:
  /// * [id] 
  /// * [nodeId] - The `id` of a node (stable across renames and moves).
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [MediaDetail] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<MediaDetail>> getMediaInfo({ 
    required String id,
    required String nodeId,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/spaces/{id}/nodes/{nodeId}/info'.replaceAll('{' r'id' '}', encodeQueryParameter(_serializers, id, const FullType(String)).toString()).replaceAll('{' r'nodeId' '}', encodeQueryParameter(_serializers, nodeId, const FullType(String)).toString());
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    MediaDetail? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(MediaDetail),
      ) as MediaDetail;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<MediaDetail>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Entries of the timeline per month
  /// Counts per calendar month (UTC) across the active spaces, for the scrubber and the section headers, and the number of media still being processed: &#x60;indexing&#x60; (metadata not extracted yet, not in the timeline) and &#x60;thumbnails_pending&#x60; (in the timeline, thumbnail still to come). The same exclusions and the same filters as &#x60;listPhotos&#x60; apply (&#x60;space&#x60;, &#x60;folder&#x60;, &#x60;favorite&#x60;, &#x60;kind&#x60;, &#x60;camera&#x60;, &#x60;album&#x60;, &#x60;from&#x60;, &#x60;to&#x60;); &#x60;indexing&#x60; and &#x60;thumbnails_pending&#x60; only follow &#x60;space&#x60;, &#x60;folder&#x60; and &#x60;album&#x60;. 
  ///
  /// Parameters:
  /// * [space] - Restrict the timeline to one space (id). Required with `folder`.
  /// * [folder] - Path of a folder of `space` (\"/\" or empty for its root): only the media directly in it are listed (no sub-folders). 
  /// * [favorite] - `1` keeps only the favourites.
  /// * [kind] - Keeps only the pictures (`image`) or only the videos (`video`).
  /// * [camera] - Keeps only the media of that camera, as named by `listPhotoCameras` (make and model).
  /// * [q] - A search: keeps only the media whose name or camera matches every word of this text. A word of three characters or more matches anywhere in the name (`2026` finds `IMG20260715.jpg`, case- and diacritic-insensitive), a shorter one as a prefix of a word of the name; a word of the camera matches anywhere in \"make model\". Plain text, like the `q` of `searchNodes`; a text without any word does not filter. 
  /// * [album] - Keeps only the members of that virtual album (`404` when it does not exist).
  /// * [from] - Keeps only the media captured at or after this time (start of the period).
  /// * [to] - Keeps only the media captured strictly before this time (end of the period); must be after `from`.
  /// * [tzOffset] - Minutes east of UTC of the time zone whose calendar months are counted (a fixed offset; the client sends its current one). Default 0 (UTC). 
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [PhotosSummary] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<PhotosSummary>> getPhotosSummary({ 
    String? space,
    String? folder,
    String? favorite,
    String? kind,
    String? camera,
    String? q,
    String? album,
    DateTime? from,
    DateTime? to,
    int? tzOffset = 0,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/photos/summary';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      if (space != null) r'space': encodeQueryParameter(_serializers, space, const FullType(String)),
      if (folder != null) r'folder': encodeQueryParameter(_serializers, folder, const FullType(String)),
      if (favorite != null) r'favorite': encodeQueryParameter(_serializers, favorite, const FullType(String)),
      if (kind != null) r'kind': encodeQueryParameter(_serializers, kind, const FullType(String)),
      if (camera != null) r'camera': encodeQueryParameter(_serializers, camera, const FullType(String)),
      if (q != null) r'q': encodeQueryParameter(_serializers, q, const FullType(String)),
      if (album != null) r'album': encodeQueryParameter(_serializers, album, const FullType(String)),
      if (from != null) r'from': encodeQueryParameter(_serializers, from, const FullType(DateTime)),
      if (to != null) r'to': encodeQueryParameter(_serializers, to, const FullType(DateTime)),
      if (tzOffset != null) r'tz_offset': encodeQueryParameter(_serializers, tzOffset, const FullType(int)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    PhotosSummary? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(PhotosSummary),
      ) as PhotosSummary;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<PhotosSummary>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// The receiving folder (\&quot;To sort\&quot;)
  /// An opt-in feature, off by default. The instance has one single receiving folder, somewhere in a space (a folder, or the root of a dedicated space). It receives what has no other destination (the uploads of a phone that name none) and what the user drops there to deal with later; the inbox applies to it and to nothing else. &#x60;proposed&#x60; is the writable, online space with the most free room, to offer when the feature is turned on. The location is kept while the feature is off. 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [ReceivingFolder] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<ReceivingFolder>> getReceivingFolder({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/receiving-folder';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    ReceivingFolder? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(ReceivingFolder),
      ) as ReceivingFolder;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<ReceivingFolder>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Server version and instance identifier
  /// 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [Version] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<Version>> getVersion({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/version';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    Version? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(Version),
      ) as Version;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<Version>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// List the virtual albums
  /// Most recently changed first. The cover is the chosen one, else the first readable item.
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [ListAlbums200Response] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<ListAlbums200Response>> listAlbums({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/albums';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    ListAlbums200Response? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(ListAlbums200Response),
      ) as ListAlbums200Response;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<ListAlbums200Response>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// List the favourites of every space
  /// Most recently added first. Items whose node is gone (deleted, trashed or tombstoned) are not listed. Spaces that are not active are not queried and are listed in &#x60;skipped_spaces&#x60;. 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [SearchResult] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<SearchResult>> listFavorites({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/favorites';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    SearchResult? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(SearchResult),
      ) as SearchResult;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<SearchResult>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// List the public links
  /// Every link of the owner, newest first, whatever its state. The token is never returned again after creation (only a hash is stored). 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [ListLinks200Response] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<ListLinks200Response>> listLinks({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/links';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    ListLinks200Response? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(ListLinks200Response),
      ) as ListLinks200Response;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<ListLinks200Response>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// List the children of a folder
  /// When the mini-scan is enabled (&#x60;EDRIVE_MINISCAN&#x60;, default true) the direct entries of the folder are first listed on the disk and reconciled with the index (added, updated, removed, moved; not recursive), then the index is returned. The call never waits for a running scan and never touches an offline or suspended space: the index is returned as it is, and &#x60;refreshed&#x60; / &#x60;space_status&#x60; tell what happened. 
  ///
  /// Parameters:
  /// * [id] 
  /// * [path] - Folder path inside the space. Defaults to the root.
  /// * [includeHidden] - Also list the hidden children: the ones flagged with `maskNodes`, and those whose name starts with a dot (always treated as hidden here, whatever the flag). They come back with `hidden: true`. Without it they are left out. Photos and the search never include them. 
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [ListNodes200Response] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<ListNodes200Response>> listNodes({ 
    required String id,
    String? path = '/',
    bool? includeHidden = false,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/spaces/{id}/nodes'.replaceAll('{' r'id' '}', encodeQueryParameter(_serializers, id, const FullType(String)).toString());
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      if (path != null) r'path': encodeQueryParameter(_serializers, path, const FullType(String)),
      if (includeHidden != null) r'include_hidden': encodeQueryParameter(_serializers, includeHidden, const FullType(bool)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    ListNodes200Response? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(ListNodes200Response),
      ) as ListNodes200Response;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<ListNodes200Response>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// The photo timeline of every space
  /// The images and videos of all active spaces, newest first: ordered by capture time (descending), then space id, then node id. Only files whose metadata has been extracted are listed. Files below a hidden folder (any path segment starting with &#x60;.&#x60;) or a tombstoned folder, hidden files, folders named like the cache of an application or of the system (&#x60;@eaDir&#x60;, &#x60;#recycle&#x60;, &#x60;Thumbs&#x60;... see &#x60;listPhotoExclusions&#x60;) and the folders or spaces that the owner excluded are left out. Spaces that are not active are not queried and are listed in &#x60;skipped_spaces&#x60;.  Paging is by an opaque cursor that names a position in the order, so media that appear or disappear between two requests never cause duplicates or gaps among the others.  With &#x60;space&#x60; and &#x60;folder&#x60; the timeline is restricted to the media directly in one folder of a space (a folder album, see &#x60;listFolderAlbums&#x60;); &#x60;404&#x60; when the space or the folder does not exist.  The optional filters &#x60;favorite&#x60;, &#x60;kind&#x60;, &#x60;camera&#x60;, &#x60;album&#x60;, &#x60;from&#x60; and &#x60;to&#x60; narrow the timeline and combine with AND; the order and the cursor paging do not change. &#x60;getPhotosSummary&#x60; takes the same filters, so the scrubber counts exactly what the filtered timeline lists. 
  ///
  /// Parameters:
  /// * [space] - Restrict the timeline to one space (id). Required with `folder`.
  /// * [folder] - Path of a folder of `space` (\"/\" or empty for its root): only the media directly in it are listed (no sub-folders). 
  /// * [favorite] - `1` keeps only the favourites.
  /// * [kind] - Keeps only the pictures (`image`) or only the videos (`video`).
  /// * [camera] - Keeps only the media of that camera, as named by `listPhotoCameras` (make and model).
  /// * [q] - A search: keeps only the media whose name or camera matches every word of this text. A word of three characters or more matches anywhere in the name (`2026` finds `IMG20260715.jpg`, case- and diacritic-insensitive), a shorter one as a prefix of a word of the name; a word of the camera matches anywhere in \"make model\". Plain text, like the `q` of `searchNodes`; a text without any word does not filter. 
  /// * [album] - Keeps only the members of that virtual album (`404` when it does not exist).
  /// * [from] - Keeps only the media captured at or after this time (start of the period).
  /// * [to] - Keeps only the media captured strictly before this time (end of the period); must be after `from`.
  /// * [cursor] - The `next_cursor` of the previous page. Wins over `before`.
  /// * [before] - Start at the newest entry captured strictly before this time (jump to a date).
  /// * [archived] - `1` lists the archived pictures (see `archiveNodes`) instead of the timeline: the timeline never shows them. Hidden files (see `maskNodes`) are in neither list. 
  /// * [limit] 
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [PhotosPage] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<PhotosPage>> listPhotos({ 
    String? space,
    String? folder,
    String? favorite,
    String? kind,
    String? camera,
    String? q,
    String? album,
    DateTime? from,
    DateTime? to,
    String? cursor,
    DateTime? before,
    String? archived,
    int? limit = 200,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/photos';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      if (space != null) r'space': encodeQueryParameter(_serializers, space, const FullType(String)),
      if (folder != null) r'folder': encodeQueryParameter(_serializers, folder, const FullType(String)),
      if (favorite != null) r'favorite': encodeQueryParameter(_serializers, favorite, const FullType(String)),
      if (kind != null) r'kind': encodeQueryParameter(_serializers, kind, const FullType(String)),
      if (camera != null) r'camera': encodeQueryParameter(_serializers, camera, const FullType(String)),
      if (q != null) r'q': encodeQueryParameter(_serializers, q, const FullType(String)),
      if (album != null) r'album': encodeQueryParameter(_serializers, album, const FullType(String)),
      if (from != null) r'from': encodeQueryParameter(_serializers, from, const FullType(DateTime)),
      if (to != null) r'to': encodeQueryParameter(_serializers, to, const FullType(DateTime)),
      if (cursor != null) r'cursor': encodeQueryParameter(_serializers, cursor, const FullType(String)),
      if (before != null) r'before': encodeQueryParameter(_serializers, before, const FullType(DateTime)),
      if (archived != null) r'archived': encodeQueryParameter(_serializers, archived, const FullType(String)),
      if (limit != null) r'limit': encodeQueryParameter(_serializers, limit, const FullType(int)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    PhotosPage? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(PhotosPage),
      ) as PhotosPage;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<PhotosPage>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Recently added or modified files, grouped by folder
  /// The folders that received or changed files lately, newest group first, each with its newest files. \&quot;Recent\&quot; is the modification time of the files (the time of an upload is the time of its file): the groups and their counts cover the newest 300 files of each space, whatever the size of the library. A group is ordered by its newest file. Hidden files and folders, tombstoned and trashed files are left out. Files carry the same &#x60;media&#x60; block as folder listings, so thumbnails can be shown. Spaces that are not active are not queried and are listed in &#x60;skipped_spaces&#x60;. 
  ///
  /// Parameters:
  /// * [space] - Restrict the groups to this space (`404` when it does not exist).
  /// * [limit] - Maximum number of groups (default 10, at most 50).
  /// * [perFolder] - Maximum number of files returned for each group (default 4, at most 20).
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [RecentFiles] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<RecentFiles>> listRecentFiles({ 
    String? space,
    int? limit = 10,
    int? perFolder = 4,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/recent';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      if (space != null) r'space': encodeQueryParameter(_serializers, space, const FullType(String)),
      if (limit != null) r'limit': encodeQueryParameter(_serializers, limit, const FullType(int)),
      if (perFolder != null) r'per_folder': encodeQueryParameter(_serializers, perFolder, const FullType(int)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    RecentFiles? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(RecentFiles),
      ) as RecentFiles;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<RecentFiles>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// List spaces
  /// 
  ///
  /// Parameters:
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [ListSpaces200Response] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<ListSpaces200Response>> listSpaces({ 
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/spaces';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    ListSpaces200Response? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(ListSpaces200Response),
      ) as ListSpaces200Response;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<ListSpaces200Response>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Follow a claimed pairing and collect the device token (phone)
  /// Unauthenticated; the phone polls every couple of seconds. &#x60;state&#x60; is &#x60;claimed&#x60; (waiting for the owner), &#x60;denied&#x60;, &#x60;expired&#x60;, or &#x60;approved&#x60; with &#x60;token&#x60; and &#x60;device_id&#x60;, returned exactly once: the following polls answer &#x60;collected&#x60;. Only the hash of the token is stored; send it as &#x60;Authorization: Bearer &lt;token&gt;&#x60;. An unknown poll token answers &#x60;404&#x60; and counts as a failure of the caller&#39;s address (see &#x60;claimDevicePairing&#x60;). 
  ///
  /// Parameters:
  /// * [pollDevicePairingRequest] 
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [PollDevicePairing200Response] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<PollDevicePairing200Response>> pollDevicePairing({ 
    required PollDevicePairingRequest pollDevicePairingRequest,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/devices/pair/poll';
    final _options = Options(
      method: r'POST',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[],
        ...?extra,
      },
      contentType: 'application/json',
      validateStatus: validateStatus,
    );

    dynamic _bodyData;

    try {
      const _type = FullType(PollDevicePairingRequest);
      _bodyData = _serializers.serialize(pollDevicePairingRequest, specifiedType: _type);

    } catch(error, stackTrace) {
      throw DioException(
         requestOptions: _options.compose(
          _dio.options,
          _path,
        ),
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    final _response = await _dio.request<Object>(
      _path,
      data: _bodyData,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    PollDevicePairing200Response? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(PollDevicePairing200Response),
      ) as PollDevicePairing200Response;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<PollDevicePairing200Response>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

  /// Revoke a paired device
  /// The token stops working immediately. Allowed with a browser session, or by the device itself (a bearer request whose &#x60;id&#x60; is its own). 
  ///
  /// Parameters:
  /// * [id] 
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future]
  /// Throws [DioException] if API call or serialization fails
  Future<Response<void>> revokeDevice({ 
    required String id,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/devices/{id}'.replaceAll('{' r'id' '}', encodeQueryParameter(_serializers, id, const FullType(String)).toString());
    final _options = Options(
      method: r'DELETE',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    return _response;
  }

  /// Search files and folders by name, and documents by content
  /// Searches the names of the indexed nodes of every active space (or of one space), then the text extracted from the documents (PDF, docx/xlsx/pptx, odt/ods/odp, txt, md, csv, html...; see &#x60;match&#x60; and &#x60;snippet&#x60; of the items). Name matches come first, then content matches ranked by relevance (bm25); a node is listed once, as a name match when both apply. The text of a file is extracted in the background after it is indexed, so a new document is found by its name at once and by its content a little later. Only the first 20 pages of a PDF and the first 1 MiB of text of a document are indexed. The index is the one the listings use, so entries not scanned yet are not found; tombstoned entries and everything below a tombstoned folder are never returned. Matching is case- and diacritic-insensitive; names are split into words on every non-alphanumeric character (&#x60;_ - . space&#x60;...). Every word of &#x60;q&#x60; is a prefix match and all words must match (&#x60;rep&#x60; finds &#x60;Report.pdf&#x60;, &#x60;final docx&#x60; finds &#x60;Resume_final-v2.docx&#x60;). A word of three characters or more is also found anywhere in a name (&#x60;annual&#x60; finds &#x60;MyAnnualReport.pdf&#x60;); these names come after the prefix matches. &#x60;q&#x60; is plain text: quotes, &#x60;*&#x60;, &#x60;-&#x60;, &#x60;NEAR&#x60;, parentheses etc. have no special meaning, and a query without any word returns no item. Results are ordered by relevance, then by name. Spaces that are not active are not queried and are listed in &#x60;skipped_spaces&#x60;. 
  ///
  /// Parameters:
  /// * [q] - Text to search for (1 to 256 bytes once trimmed).
  /// * [space] - Restrict the search to this space.
  /// * [path] - Restrict the search to this folder of `space` (logical path, `/` for the root of the space) and its subfolders. Needs `space` (`400` without it); `404` when the folder does not exist. The scope is resolved in the index (a folder subtree), not by filtering the hits afterwards. 
  /// * [limit] - Maximum number of items (default 50, at most 200).
  /// * [kind] - Restrict the type of the results (default any). Pictures, videos and folders are matched by name only. `media` is pictures and videos together (what Photos shows). `other` is every file that is none of documents, images, videos, audio or archives. The file classes are decided from the extension, the same way as in `getKindStats` and `browseFiles`. 
  /// * [content] - Set to `false` to search the names only (default `true`).
  /// * [cancelToken] - A [CancelToken] that can be used to cancel the operation
  /// * [headers] - Can be used to add additional headers to the request
  /// * [extras] - Can be used to add flags to the request
  /// * [validateStatus] - A [ValidateStatus] callback that can be used to determine request success based on the HTTP status of the response
  /// * [onSendProgress] - A [ProgressCallback] that can be used to get the send progress
  /// * [onReceiveProgress] - A [ProgressCallback] that can be used to get the receive progress
  ///
  /// Returns a [Future] containing a [Response] with a [SearchResult] as data
  /// Throws [DioException] if API call or serialization fails
  Future<Response<SearchResult>> searchNodes({ 
    required String q,
    String? space,
    String? path,
    int? limit = 50,
    String? kind,
    bool? content = true,
    CancelToken? cancelToken,
    Map<String, dynamic>? headers,
    Map<String, dynamic>? extra,
    ValidateStatus? validateStatus,
    ProgressCallback? onSendProgress,
    ProgressCallback? onReceiveProgress,
  }) async {
    final _path = r'/api/search';
    final _options = Options(
      method: r'GET',
      headers: <String, dynamic>{
        ...?headers,
      },
      extra: <String, dynamic>{
        'secure': <Map<String, String>>[
          {
            'type': 'apiKey',
            'name': 'csrfHeader',
            'keyName': 'X-Requested-With',
            'where': 'header',
          },{
            'type': 'apiKey',
            'name': 'cookieAuth',
            'keyName': 'edrive_session',
            'where': '',
          },{
            'type': 'http',
            'scheme': 'bearer',
            'name': 'bearerAuth',
          },
        ],
        ...?extra,
      },
      validateStatus: validateStatus,
    );

    final _queryParameters = <String, dynamic>{
      r'q': encodeQueryParameter(_serializers, q, const FullType(String)),
      if (space != null) r'space': encodeQueryParameter(_serializers, space, const FullType(String)),
      if (path != null) r'path': encodeQueryParameter(_serializers, path, const FullType(String)),
      if (limit != null) r'limit': encodeQueryParameter(_serializers, limit, const FullType(int)),
      if (kind != null) r'kind': encodeQueryParameter(_serializers, kind, const FullType(String)),
      if (content != null) r'content': encodeQueryParameter(_serializers, content, const FullType(bool)),
    };

    final _response = await _dio.request<Object>(
      _path,
      options: _options,
      queryParameters: _queryParameters,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
      onReceiveProgress: onReceiveProgress,
    );

    SearchResult? _responseData;

    try {
      final rawResponse = _response.data;
      _responseData = rawResponse == null ? null : _serializers.deserialize(
        rawResponse,
        specifiedType: const FullType(SearchResult),
      ) as SearchResult;

    } catch (error, stackTrace) {
      throw DioException(
        requestOptions: _response.requestOptions,
        response: _response,
        type: DioExceptionType.unknown,
        error: error,
        stackTrace: stackTrace,
      );
    }

    return Response<SearchResult>(
      data: _responseData,
      headers: _response.headers,
      isRedirect: _response.isRedirect,
      requestOptions: _response.requestOptions,
      redirects: _response.redirects,
      statusCode: _response.statusCode,
      statusMessage: _response.statusMessage,
      extra: _response.extra,
    );
  }

}
