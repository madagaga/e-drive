# e_drive_api.model.ShareLink

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**id** | **String** |  | 
**spaceId** | **String** |  | 
**nodeId** | **String** | The shared node; the link follows it across renames and moves. | 
**kind** | **String** |  | 
**name** | **String** |  | 
**path** | **String** | Current path of the target; empty when it is no longer in the drive. | 
**status** | **String** | `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants). | 
**hasPassword** | **bool** |  | 
**maxDownloads** | **int** | 0 means unlimited. | 
**downloads** | **int** |  | 
**allowDownload** | **bool** |  | 
**allowFederation** | **bool** | Another e-drive may claim the link (paste it in its Import view); the link is then consumed. | 
**role** | **String** | What an e-drive that claims the link may do (viewer by default). | 
**claimedAt** | [**DateTime**](DateTime.md) | When another e-drive consumed the link. | 
**expiresAt** | [**DateTime**](DateTime.md) |  | 
**createdAt** | [**DateTime**](DateTime.md) |  | 
**lastAccessAt** | [**DateTime**](DateTime.md) |  | 
**revokedAt** | [**DateTime**](DateTime.md) |  | 
**token** | **String** | Only in the answers of `createLink` and `rotateLinkToken`; cannot be read again. | [optional] 
**url** | **String** | Full address built from the host of the request; same rule as `token`. | [optional] 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


