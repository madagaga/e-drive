# e_drive_api.model.Space

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**id** | **String** |  | 
**name** | **String** |  | 
**driver** | **String** |  | 
**root** | **String** |  | 
**layout** | **String** |  | 
**readOnly** | **bool** | True when changes are refused (the user's choice, or a read-only mount). | 
**readOnlyReason** | **String** | Why the space is read-only. `mount`: the disk is mounted read-only (detected at each read, nothing is written, so a remount is picked up at once); `user`: marked read-only by the user. `mount` wins when both apply. Null when writable.  | 
**status** | **String** |  | 
**lastScanAt** | [**DateTime**](DateTime.md) | Completion time of the last scan of the whole space. | 
**scanInterval** | **String** | Period of the scheduled scan as a Go duration; `0s` means disabled. | 
**createdAt** | [**DateTime**](DateTime.md) |  | 
**capacity** | [**SpaceCapacity**](SpaceCapacity.md) |  | [optional] 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


