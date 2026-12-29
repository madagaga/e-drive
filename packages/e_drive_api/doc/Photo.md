# e_drive_api.model.Photo

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**spaceId** | **String** |  | 
**id** | **String** | Node id of the file (use it with `getThumbnail`, `addFavorite`). | 
**name** | **String** |  | 
**path** | **String** | Path of the file in its space (for `downloadFile` and `trashNode`). | 
**kind** | **String** |  | 
**mime** | **String** |  | 
**takenAt** | [**DateTime**](DateTime.md) | Capture time (UTC). | 
**takenSource** | **String** |  | 
**width** | **int** |  | 
**height** | **int** |  | 
**durationMs** | **int** |  | 
**hasThumb** | **bool** |  | 
**thumbKey** | **String** |  | 
**thumbStatus** | **String** |  | 
**favorite** | **bool** |  | 
**rotation** | **int** |  | 
**liveVideo** | **String** | See `Media.live_video`. | [optional] 
**codec** | **String** | See `Media.codec`. | [optional] 
**thumbFromPreview** | **bool** |  | [optional] 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


