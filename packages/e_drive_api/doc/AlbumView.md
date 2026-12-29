# e_drive_api.model.AlbumView

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**album** | [**Album**](Album.md) |  | 
**items** | [**BuiltList&lt;Photo&gt;**](Photo.md) |  | 
**skippedSpaces** | [**BuiltList&lt;SkippedSpace&gt;**](SkippedSpace.md) | Spaces that are not active: their items are missing from `items`. | 
**coverId** | **String** | Node id of the chosen cover; `null` when the cover is the first item. | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


