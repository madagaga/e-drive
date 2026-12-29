# e_drive_api.model.ReceivingFolder

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**enabled** | **bool** |  | 
**spaceId** | **String** | Space of the folder (empty when it was never set). | 
**spaceName** | **String** |  | 
**path** | **String** | Folder of the space (`/` for the root of the space). | 
**includeSubfolders** | **bool** |  | 
**problem** | **String** | Why uploads would be refused now (only while enabled), else null. | 
**pending** | **int** | Entries waiting to be sorted. | 
**proposed** | [**ReceivingFolderProposed**](ReceivingFolderProposed.md) |  | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


