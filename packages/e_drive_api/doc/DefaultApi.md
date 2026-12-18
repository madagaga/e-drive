# e_drive_api.api.DefaultApi

## Load the API package
```dart
import 'package:e_drive_api/api.dart';
```

All URIs are relative to *http://localhost*

Method | HTTP request | Description
------------- | ------------- | -------------
[**claimDevicePairing**](DefaultApi.md#claimdevicepairing) | **POST** /api/devices/pair/claim | Claim a pairing with the scanned code (phone)
[**getAuthState**](DefaultApi.md#getauthstate) | **GET** /api/auth/me | Authentication state
[**getVersion**](DefaultApi.md#getversion) | **GET** /api/version | Server version and instance identifier
[**pollDevicePairing**](DefaultApi.md#polldevicepairing) | **POST** /api/devices/pair/poll | Follow a claimed pairing and collect the device token (phone)
[**revokeDevice**](DefaultApi.md#revokedevice) | **DELETE** /api/devices/{id} | Revoke a paired device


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

