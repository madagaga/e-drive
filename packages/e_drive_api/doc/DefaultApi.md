# e_drive_api.api.DefaultApi

## Load the API package
```dart
import 'package:e_drive_api/api.dart';
```

All URIs are relative to *http://localhost*

Method | HTTP request | Description
------------- | ------------- | -------------
[**browseFiles**](DefaultApi.md#browsefiles) | **GET** /api/browse | The files of a kind, newest first
[**claimDevicePairing**](DefaultApi.md#claimdevicepairing) | **POST** /api/devices/pair/claim | Claim a pairing with the scanned code (phone)
[**getAlbum**](DefaultApi.md#getalbum) | **GET** /api/albums/{albumId} | Get an album with its items
[**getAndroidApp**](DefaultApi.md#getandroidapp) | **GET** /api/app/android | The Android app this instance offers
[**getAuthState**](DefaultApi.md#getauthstate) | **GET** /api/auth/me | Authentication state
[**getKindStats**](DefaultApi.md#getkindstats) | **GET** /api/stats/kinds | Number and size of the files per kind
[**getMediaInfo**](DefaultApi.md#getmediainfo) | **GET** /api/spaces/{id}/nodes/{nodeId}/info | Details of an image or a video
[**getPhotosSummary**](DefaultApi.md#getphotossummary) | **GET** /api/photos/summary | Entries of the timeline per month
[**getReceivingFolder**](DefaultApi.md#getreceivingfolder) | **GET** /api/receiving-folder | The receiving folder (\&quot;To sort\&quot;)
[**getVersion**](DefaultApi.md#getversion) | **GET** /api/version | Server version and instance identifier
[**listAlbums**](DefaultApi.md#listalbums) | **GET** /api/albums | List the virtual albums
[**listFavorites**](DefaultApi.md#listfavorites) | **GET** /api/favorites | List the favourites of every space
[**listLinks**](DefaultApi.md#listlinks) | **GET** /api/links | List the public links
[**listNodes**](DefaultApi.md#listnodes) | **GET** /api/spaces/{id}/nodes | List the children of a folder
[**listPhotos**](DefaultApi.md#listphotos) | **GET** /api/photos | The photo timeline of every space
[**listRecentFiles**](DefaultApi.md#listrecentfiles) | **GET** /api/recent | Recently added or modified files, grouped by folder
[**listSpaces**](DefaultApi.md#listspaces) | **GET** /api/spaces | List spaces
[**pollDevicePairing**](DefaultApi.md#polldevicepairing) | **POST** /api/devices/pair/poll | Follow a claimed pairing and collect the device token (phone)
[**revokeDevice**](DefaultApi.md#revokedevice) | **DELETE** /api/devices/{id} | Revoke a paired device
[**searchNodes**](DefaultApi.md#searchnodes) | **GET** /api/search | Search files and folders by name, and documents by content


# **browseFiles**
> BrowsePage browseFiles(kind, space, source_, cursor, limit)

The files of a kind, newest first

The files of every active space (or one) of a kind, newest modification first (then space id, then node id), paged by an opaque cursor that names a position in that order: files that appear or disappear between two requests never cause duplicates or gaps among the others. A client groups the page by day from `node.mtime`. The visibility rules are those of `getKindStats`. Every item carries the size, the date, the favourite flag and, for images and videos, the `media` block with the thumbnail fields (as in folder listings).  With `source=inbox` only the files waiting in the receiving folder are listed (see `getReceivingFolder`): none when the feature is off, and the subfolders are included only when the setting says so; a file the owner already accepted or dismissed is not listed. Spaces that are not active are not queried and are listed in `skipped_spaces`. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String kind = kind_example; // String | The kind of file (default any file). `media` is images and videos together; `other` is every file that is none of documents, images, videos, audio or archives. 
final String space = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Restrict the listing to this space (`404` when it does not exist).
final String source_ = source__example; // String | Restrict the listing to the files waiting in the receiving folder.
final String cursor = cursor_example; // String | The `next_cursor` of the previous page.
final int limit = 56; // int | Page size (default 100, at most 500).

try {
    final response = api.browseFiles(kind, space, source_, cursor, limit);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->browseFiles: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **kind** | **String**| The kind of file (default any file). `media` is images and videos together; `other` is every file that is none of documents, images, videos, audio or archives.  | [optional] 
 **space** | **String**| Restrict the listing to this space (`404` when it does not exist). | [optional] 
 **source_** | **String**| Restrict the listing to the files waiting in the receiving folder. | [optional] 
 **cursor** | **String**| The `next_cursor` of the previous page. | [optional] 
 **limit** | **int**| Page size (default 100, at most 500). | [optional] [default to 100]

### Return type

[**BrowsePage**](BrowsePage.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **claimDevicePairing**
> ClaimDevicePairing200Response claimDevicePairing(claimDevicePairingRequest)

Claim a pairing with the scanned code (phone)

Unauthenticated, and exempt from the CSRF header (the app has no cookie). An unknown, expired or already used code answers `404` (`invalid_pairing_code`) and counts as a failure of the caller's address: like login, 5 failures in 15 minutes lock it for a minute, doubling up to an hour (`429`). The pairing then waits for the owner's decision in the web UI. 

### Example
```dart
import 'package:e_drive_api/api.dart';

final api = EDriveApi().getDefaultApi();
final ClaimDevicePairingRequest claimDevicePairingRequest = ; // ClaimDevicePairingRequest | 

try {
    final response = api.claimDevicePairing(claimDevicePairingRequest);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->claimDevicePairing: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **claimDevicePairingRequest** | [**ClaimDevicePairingRequest**](ClaimDevicePairingRequest.md)|  | 

### Return type

[**ClaimDevicePairing200Response**](ClaimDevicePairing200Response.md)

### Authorization

No authorization required

### HTTP request headers

 - **Content-Type**: application/json
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getAlbum**
> AlbumView getAlbum(albumId)

Get an album with its items

The items in the order of the album. Items whose file has vanished (or whose space is not active) are left out of `items`, not deleted from the album: they come back with the file. `album.count` is the number of items stored. All the items are returned at once. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String albumId = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Id of a virtual album.

try {
    final response = api.getAlbum(albumId);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getAlbum: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **albumId** | **String**| Id of a virtual album. | 

### Return type

[**AlbumView**](AlbumView.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getAndroidApp**
> AndroidApp getAndroidApp()

The Android app this instance offers

Public: a phone that does not have the app yet has no credential. `HEAD` is accepted too. A server without an app (a development build, a binary outside the image) answers `available: false` with null fields. 

### Example
```dart
import 'package:e_drive_api/api.dart';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.getAndroidApp();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getAndroidApp: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**AndroidApp**](AndroidApp.md)

### Authorization

No authorization required

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getAuthState**
> AuthState getAuthState()

Authentication state

Always public. `setup_required` is true while no account exists; the one-time setup token is then printed in the server log (and in `edrive serve` output). 

### Example
```dart
import 'package:e_drive_api/api.dart';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.getAuthState();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getAuthState: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**AuthState**](AuthState.md)

### Authorization

No authorization required

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getKindStats**
> KindStats getKindStats(space)

Number and size of the files per kind

For every kind of file (images, videos, documents, audio, archives, other; always all six, in that order, with zeros when there is none), the number of files and their total size in bytes, over every active space or one. The kind is decided from the file extension, like the `kind` filter of `searchNodes` (`other` is every file that is none of the others). Folders, tombstoned files, files hidden by the owner and everything below a hidden or tombstoned folder (or a folder named with a leading dot) are not counted. The figures come from one aggregate pass over the index of each space, kept for a couple of minutes: they can lag behind the latest changes by that long. Spaces that are not active are not queried and are listed in `skipped_spaces`. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String space = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Restrict the figures to this space (`404` when it does not exist).

try {
    final response = api.getKindStats(space);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getKindStats: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **space** | **String**| Restrict the figures to this space (`404` when it does not exist). | [optional] 

### Return type

[**KindStats**](KindStats.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getMediaInfo**
> MediaDetail getMediaInfo(id, nodeId)

Details of an image or a video

What the lightbox shows and the listings leave out: camera make and model, the folder, the size on disk and the virtual albums that contain the file. `404` for a node that is not an image or a video. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String id = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | 
final String nodeId = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | The `id` of a node (stable across renames and moves).

try {
    final response = api.getMediaInfo(id, nodeId);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getMediaInfo: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **id** | **String**|  | 
 **nodeId** | **String**| The `id` of a node (stable across renames and moves). | 

### Return type

[**MediaDetail**](MediaDetail.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getPhotosSummary**
> PhotosSummary getPhotosSummary(space, folder, favorite, kind, camera, q, album, from, to, tzOffset)

Entries of the timeline per month

Counts per calendar month (UTC) across the active spaces, for the scrubber and the section headers, and the number of media still being processed: `indexing` (metadata not extracted yet, not in the timeline) and `thumbnails_pending` (in the timeline, thumbnail still to come). The same exclusions and the same filters as `listPhotos` apply (`space`, `folder`, `favorite`, `kind`, `camera`, `album`, `from`, `to`); `indexing` and `thumbnails_pending` only follow `space`, `folder` and `album`. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String space = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Restrict the timeline to one space (id). Required with `folder`.
final String folder = folder_example; // String | Path of a folder of `space` (\"/\" or empty for its root): only the media directly in it are listed (no sub-folders). 
final String favorite = favorite_example; // String | `1` keeps only the favourites.
final String kind = kind_example; // String | Keeps only the pictures (`image`) or only the videos (`video`).
final String camera = camera_example; // String | Keeps only the media of that camera, as named by `listPhotoCameras` (make and model).
final String q = q_example; // String | A search: keeps only the media whose name or camera matches every word of this text. A word of three characters or more matches anywhere in the name (`2026` finds `IMG20260715.jpg`, case- and diacritic-insensitive), a shorter one as a prefix of a word of the name; a word of the camera matches anywhere in \"make model\". Plain text, like the `q` of `searchNodes`; a text without any word does not filter. 
final String album = album_example; // String | Keeps only the members of that virtual album (`404` when it does not exist).
final DateTime from = 2013-10-20T19:20:30+01:00; // DateTime | Keeps only the media captured at or after this time (start of the period).
final DateTime to = 2013-10-20T19:20:30+01:00; // DateTime | Keeps only the media captured strictly before this time (end of the period); must be after `from`.
final int tzOffset = 56; // int | Minutes east of UTC of the time zone whose calendar months are counted (a fixed offset; the client sends its current one). Default 0 (UTC). 

try {
    final response = api.getPhotosSummary(space, folder, favorite, kind, camera, q, album, from, to, tzOffset);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getPhotosSummary: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **space** | **String**| Restrict the timeline to one space (id). Required with `folder`. | [optional] 
 **folder** | **String**| Path of a folder of `space` (\"/\" or empty for its root): only the media directly in it are listed (no sub-folders).  | [optional] 
 **favorite** | **String**| `1` keeps only the favourites. | [optional] 
 **kind** | **String**| Keeps only the pictures (`image`) or only the videos (`video`). | [optional] 
 **camera** | **String**| Keeps only the media of that camera, as named by `listPhotoCameras` (make and model). | [optional] 
 **q** | **String**| A search: keeps only the media whose name or camera matches every word of this text. A word of three characters or more matches anywhere in the name (`2026` finds `IMG20260715.jpg`, case- and diacritic-insensitive), a shorter one as a prefix of a word of the name; a word of the camera matches anywhere in \"make model\". Plain text, like the `q` of `searchNodes`; a text without any word does not filter.  | [optional] 
 **album** | **String**| Keeps only the members of that virtual album (`404` when it does not exist). | [optional] 
 **from** | **DateTime**| Keeps only the media captured at or after this time (start of the period). | [optional] 
 **to** | **DateTime**| Keeps only the media captured strictly before this time (end of the period); must be after `from`. | [optional] 
 **tzOffset** | **int**| Minutes east of UTC of the time zone whose calendar months are counted (a fixed offset; the client sends its current one). Default 0 (UTC).  | [optional] [default to 0]

### Return type

[**PhotosSummary**](PhotosSummary.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getReceivingFolder**
> ReceivingFolder getReceivingFolder()

The receiving folder (\"To sort\")

An opt-in feature, off by default. The instance has one single receiving folder, somewhere in a space (a folder, or the root of a dedicated space). It receives what has no other destination (the uploads of a phone that name none) and what the user drops there to deal with later; the inbox applies to it and to nothing else. `proposed` is the writable, online space with the most free room, to offer when the feature is turned on. The location is kept while the feature is off. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.getReceivingFolder();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getReceivingFolder: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**ReceivingFolder**](ReceivingFolder.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **getVersion**
> Version getVersion()

Server version and instance identifier

### Example
```dart
import 'package:e_drive_api/api.dart';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.getVersion();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->getVersion: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**Version**](Version.md)

### Authorization

No authorization required

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listAlbums**
> ListAlbums200Response listAlbums()

List the virtual albums

Most recently changed first. The cover is the chosen one, else the first readable item.

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.listAlbums();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listAlbums: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**ListAlbums200Response**](ListAlbums200Response.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listFavorites**
> SearchResult listFavorites()

List the favourites of every space

Most recently added first. Items whose node is gone (deleted, trashed or tombstoned) are not listed. Spaces that are not active are not queried and are listed in `skipped_spaces`. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.listFavorites();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listFavorites: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**SearchResult**](SearchResult.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listLinks**
> ListLinks200Response listLinks()

List the public links

Every link of the owner, newest first, whatever its state. The token is never returned again after creation (only a hash is stored). 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.listLinks();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listLinks: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**ListLinks200Response**](ListLinks200Response.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listNodes**
> ListNodes200Response listNodes(id, path, includeHidden)

List the children of a folder

When the mini-scan is enabled (`EDRIVE_MINISCAN`, default true) the direct entries of the folder are first listed on the disk and reconciled with the index (added, updated, removed, moved; not recursive), then the index is returned. The call never waits for a running scan and never touches an offline or suspended space: the index is returned as it is, and `refreshed` / `space_status` tell what happened. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String id = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | 
final String path = path_example; // String | Folder path inside the space. Defaults to the root.
final bool includeHidden = true; // bool | Also list the hidden children: the ones flagged with `maskNodes`, and those whose name starts with a dot (always treated as hidden here, whatever the flag). They come back with `hidden: true`. Without it they are left out. Photos and the search never include them. 

try {
    final response = api.listNodes(id, path, includeHidden);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listNodes: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **id** | **String**|  | 
 **path** | **String**| Folder path inside the space. Defaults to the root. | [optional] [default to '/']
 **includeHidden** | **bool**| Also list the hidden children: the ones flagged with `maskNodes`, and those whose name starts with a dot (always treated as hidden here, whatever the flag). They come back with `hidden: true`. Without it they are left out. Photos and the search never include them.  | [optional] [default to false]

### Return type

[**ListNodes200Response**](ListNodes200Response.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listPhotos**
> PhotosPage listPhotos(space, folder, favorite, kind, camera, q, album, from, to, cursor, before, archived, limit)

The photo timeline of every space

The images and videos of all active spaces, newest first: ordered by capture time (descending), then space id, then node id. Only files whose metadata has been extracted are listed. Files below a hidden folder (any path segment starting with `.`) or a tombstoned folder, hidden files, folders named like the cache of an application or of the system (`@eaDir`, `#recycle`, `Thumbs`... see `listPhotoExclusions`) and the folders or spaces that the owner excluded are left out. Spaces that are not active are not queried and are listed in `skipped_spaces`.  Paging is by an opaque cursor that names a position in the order, so media that appear or disappear between two requests never cause duplicates or gaps among the others.  With `space` and `folder` the timeline is restricted to the media directly in one folder of a space (a folder album, see `listFolderAlbums`); `404` when the space or the folder does not exist.  The optional filters `favorite`, `kind`, `camera`, `album`, `from` and `to` narrow the timeline and combine with AND; the order and the cursor paging do not change. `getPhotosSummary` takes the same filters, so the scrubber counts exactly what the filtered timeline lists. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String space = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Restrict the timeline to one space (id). Required with `folder`.
final String folder = folder_example; // String | Path of a folder of `space` (\"/\" or empty for its root): only the media directly in it are listed (no sub-folders). 
final String favorite = favorite_example; // String | `1` keeps only the favourites.
final String kind = kind_example; // String | Keeps only the pictures (`image`) or only the videos (`video`).
final String camera = camera_example; // String | Keeps only the media of that camera, as named by `listPhotoCameras` (make and model).
final String q = q_example; // String | A search: keeps only the media whose name or camera matches every word of this text. A word of three characters or more matches anywhere in the name (`2026` finds `IMG20260715.jpg`, case- and diacritic-insensitive), a shorter one as a prefix of a word of the name; a word of the camera matches anywhere in \"make model\". Plain text, like the `q` of `searchNodes`; a text without any word does not filter. 
final String album = album_example; // String | Keeps only the members of that virtual album (`404` when it does not exist).
final DateTime from = 2013-10-20T19:20:30+01:00; // DateTime | Keeps only the media captured at or after this time (start of the period).
final DateTime to = 2013-10-20T19:20:30+01:00; // DateTime | Keeps only the media captured strictly before this time (end of the period); must be after `from`.
final String cursor = cursor_example; // String | The `next_cursor` of the previous page. Wins over `before`.
final DateTime before = 2013-10-20T19:20:30+01:00; // DateTime | Start at the newest entry captured strictly before this time (jump to a date).
final String archived = archived_example; // String | `1` lists the archived pictures (see `archiveNodes`) instead of the timeline: the timeline never shows them. Hidden files (see `maskNodes`) are in neither list. 
final int limit = 56; // int | 

try {
    final response = api.listPhotos(space, folder, favorite, kind, camera, q, album, from, to, cursor, before, archived, limit);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listPhotos: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **space** | **String**| Restrict the timeline to one space (id). Required with `folder`. | [optional] 
 **folder** | **String**| Path of a folder of `space` (\"/\" or empty for its root): only the media directly in it are listed (no sub-folders).  | [optional] 
 **favorite** | **String**| `1` keeps only the favourites. | [optional] 
 **kind** | **String**| Keeps only the pictures (`image`) or only the videos (`video`). | [optional] 
 **camera** | **String**| Keeps only the media of that camera, as named by `listPhotoCameras` (make and model). | [optional] 
 **q** | **String**| A search: keeps only the media whose name or camera matches every word of this text. A word of three characters or more matches anywhere in the name (`2026` finds `IMG20260715.jpg`, case- and diacritic-insensitive), a shorter one as a prefix of a word of the name; a word of the camera matches anywhere in \"make model\". Plain text, like the `q` of `searchNodes`; a text without any word does not filter.  | [optional] 
 **album** | **String**| Keeps only the members of that virtual album (`404` when it does not exist). | [optional] 
 **from** | **DateTime**| Keeps only the media captured at or after this time (start of the period). | [optional] 
 **to** | **DateTime**| Keeps only the media captured strictly before this time (end of the period); must be after `from`. | [optional] 
 **cursor** | **String**| The `next_cursor` of the previous page. Wins over `before`. | [optional] 
 **before** | **DateTime**| Start at the newest entry captured strictly before this time (jump to a date). | [optional] 
 **archived** | **String**| `1` lists the archived pictures (see `archiveNodes`) instead of the timeline: the timeline never shows them. Hidden files (see `maskNodes`) are in neither list.  | [optional] 
 **limit** | **int**|  | [optional] [default to 200]

### Return type

[**PhotosPage**](PhotosPage.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listRecentFiles**
> RecentFiles listRecentFiles(space, limit, perFolder)

Recently added or modified files, grouped by folder

The folders that received or changed files lately, newest group first, each with its newest files. \"Recent\" is the modification time of the files (the time of an upload is the time of its file): the groups and their counts cover the newest 300 files of each space, whatever the size of the library. A group is ordered by its newest file. Hidden files and folders, tombstoned and trashed files are left out. Files carry the same `media` block as folder listings, so thumbnails can be shown. Spaces that are not active are not queried and are listed in `skipped_spaces`. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String space = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Restrict the groups to this space (`404` when it does not exist).
final int limit = 56; // int | Maximum number of groups (default 10, at most 50).
final int perFolder = 56; // int | Maximum number of files returned for each group (default 4, at most 20).

try {
    final response = api.listRecentFiles(space, limit, perFolder);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listRecentFiles: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **space** | **String**| Restrict the groups to this space (`404` when it does not exist). | [optional] 
 **limit** | **int**| Maximum number of groups (default 10, at most 50). | [optional] [default to 10]
 **perFolder** | **int**| Maximum number of files returned for each group (default 4, at most 20). | [optional] [default to 4]

### Return type

[**RecentFiles**](RecentFiles.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **listSpaces**
> ListSpaces200Response listSpaces()

List spaces

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();

try {
    final response = api.listSpaces();
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->listSpaces: $e\n');
}
```

### Parameters
This endpoint does not need any parameter.

### Return type

[**ListSpaces200Response**](ListSpaces200Response.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **pollDevicePairing**
> PollDevicePairing200Response pollDevicePairing(pollDevicePairingRequest)

Follow a claimed pairing and collect the device token (phone)

Unauthenticated; the phone polls every couple of seconds. `state` is `claimed` (waiting for the owner), `denied`, `expired`, or `approved` with `token` and `device_id`, returned exactly once: the following polls answer `collected`. Only the hash of the token is stored; send it as `Authorization: Bearer <token>`. An unknown poll token answers `404` and counts as a failure of the caller's address (see `claimDevicePairing`). 

### Example
```dart
import 'package:e_drive_api/api.dart';

final api = EDriveApi().getDefaultApi();
final PollDevicePairingRequest pollDevicePairingRequest = ; // PollDevicePairingRequest | 

try {
    final response = api.pollDevicePairing(pollDevicePairingRequest);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->pollDevicePairing: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **pollDevicePairingRequest** | [**PollDevicePairingRequest**](PollDevicePairingRequest.md)|  | 

### Return type

[**PollDevicePairing200Response**](PollDevicePairing200Response.md)

### Authorization

No authorization required

### HTTP request headers

 - **Content-Type**: application/json
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **revokeDevice**
> revokeDevice(id)

Revoke a paired device

The token stops working immediately. Allowed with a browser session, or by the device itself (a bearer request whose `id` is its own). 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String id = id_example; // String | 

try {
    api.revokeDevice(id);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->revokeDevice: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **id** | **String**|  | 

### Return type

void (empty response body)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

# **searchNodes**
> SearchResult searchNodes(q, space, path, limit, kind, content)

Search files and folders by name, and documents by content

Searches the names of the indexed nodes of every active space (or of one space), then the text extracted from the documents (PDF, docx/xlsx/pptx, odt/ods/odp, txt, md, csv, html...; see `match` and `snippet` of the items). Name matches come first, then content matches ranked by relevance (bm25); a node is listed once, as a name match when both apply. The text of a file is extracted in the background after it is indexed, so a new document is found by its name at once and by its content a little later. Only the first 20 pages of a PDF and the first 1 MiB of text of a document are indexed. The index is the one the listings use, so entries not scanned yet are not found; tombstoned entries and everything below a tombstoned folder are never returned. Matching is case- and diacritic-insensitive; names are split into words on every non-alphanumeric character (`_ - . space`...). Every word of `q` is a prefix match and all words must match (`rep` finds `Report.pdf`, `final docx` finds `Resume_final-v2.docx`). A word of three characters or more is also found anywhere in a name (`annual` finds `MyAnnualReport.pdf`); these names come after the prefix matches. `q` is plain text: quotes, `*`, `-`, `NEAR`, parentheses etc. have no special meaning, and a query without any word returns no item. Results are ordered by relevance, then by name. Spaces that are not active are not queried and are listed in `skipped_spaces`. 

### Example
```dart
import 'package:e_drive_api/api.dart';
// TODO Configure API key authorization: csrfHeader
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('csrfHeader').apiKeyPrefix = 'Bearer';
// TODO Configure API key authorization: cookieAuth
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKey = 'YOUR_API_KEY';
// uncomment below to setup prefix (e.g. Bearer) for API key, if needed
//defaultApiClient.getAuthentication<ApiKeyAuth>('cookieAuth').apiKeyPrefix = 'Bearer';

final api = EDriveApi().getDefaultApi();
final String q = q_example; // String | Text to search for (1 to 256 bytes once trimmed).
final String space = 38400000-8cf0-11bd-b23e-10b96e4ef00d; // String | Restrict the search to this space.
final String path = path_example; // String | Restrict the search to this folder of `space` (logical path, `/` for the root of the space) and its subfolders. Needs `space` (`400` without it); `404` when the folder does not exist. The scope is resolved in the index (a folder subtree), not by filtering the hits afterwards. 
final int limit = 56; // int | Maximum number of items (default 50, at most 200).
final String kind = kind_example; // String | Restrict the type of the results (default any). Pictures, videos and folders are matched by name only. `media` is pictures and videos together (what Photos shows). `other` is every file that is none of documents, images, videos, audio or archives. The file classes are decided from the extension, the same way as in `getKindStats` and `browseFiles`. 
final bool content = true; // bool | Set to `false` to search the names only (default `true`).

try {
    final response = api.searchNodes(q, space, path, limit, kind, content);
    print(response);
} catch on DioException (e) {
    print('Exception when calling DefaultApi->searchNodes: $e\n');
}
```

### Parameters

Name | Type | Description  | Notes
------------- | ------------- | ------------- | -------------
 **q** | **String**| Text to search for (1 to 256 bytes once trimmed). | 
 **space** | **String**| Restrict the search to this space. | [optional] 
 **path** | **String**| Restrict the search to this folder of `space` (logical path, `/` for the root of the space) and its subfolders. Needs `space` (`400` without it); `404` when the folder does not exist. The scope is resolved in the index (a folder subtree), not by filtering the hits afterwards.  | [optional] 
 **limit** | **int**| Maximum number of items (default 50, at most 200). | [optional] [default to 50]
 **kind** | **String**| Restrict the type of the results (default any). Pictures, videos and folders are matched by name only. `media` is pictures and videos together (what Photos shows). `other` is every file that is none of documents, images, videos, audio or archives. The file classes are decided from the extension, the same way as in `getKindStats` and `browseFiles`.  | [optional] 
 **content** | **bool**| Set to `false` to search the names only (default `true`). | [optional] [default to true]

### Return type

[**SearchResult**](SearchResult.md)

### Authorization

[csrfHeader](../README.md#csrfHeader), [cookieAuth](../README.md#cookieAuth), [bearerAuth](../README.md#bearerAuth)

### HTTP request headers

 - **Content-Type**: Not defined
 - **Accept**: application/json

[[Back to top]](#) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to Model list]](../README.md#documentation-for-models) [[Back to README]](../README.md)

