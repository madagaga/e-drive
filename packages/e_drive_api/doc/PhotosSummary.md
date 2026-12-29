# e_drive_api.model.PhotosSummary

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**months** | [**BuiltList&lt;PhotosSummaryMonthsInner&gt;**](PhotosSummaryMonthsInner.md) | Entries per calendar month (UTC), newest first; months without entry are absent. | 
**total** | **int** | Number of entries of the timeline (the sum of the monthly counts). | 
**indexing** | **int** | Visible media whose metadata is not extracted yet (they are not in the timeline). | 
**thumbnailsPending** | **int** | Media of the timeline whose thumbnail is still to be generated. | 
**pending** | **int** | `indexing` + `thumbnails_pending`. | 
**skippedSpaces** | [**BuiltList&lt;SkippedSpace&gt;**](SkippedSpace.md) |  | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


