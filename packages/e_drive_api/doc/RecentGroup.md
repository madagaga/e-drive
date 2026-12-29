# e_drive_api.model.RecentGroup

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**spaceId** | **String** |  | 
**spaceName** | **String** |  | 
**folderPath** | **String** | Path of the folder (`/` for the root of the space). | 
**folderName** | **String** | Name of the folder (the name of the space for its root). | 
**kindSummary** | **BuiltMap&lt;String, int&gt;** | Number of recent files of the folder per kind; the kinds without a file are absent. | 
**count** | **int** | Number of recent files in the folder (among the newest files of the space). | 
**updatedAt** | [**DateTime**](DateTime.md) | Modification time of the newest file of the group. | 
**items** | [**BuiltList&lt;BrowseItem&gt;**](BrowseItem.md) | The newest files of the group, newest first (at most `per_folder`). | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


