# e_drive_api.model.SearchHit

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**spaceId** | **String** |  | 
**spaceName** | **String** |  | 
**parentPath** | **String** | Path of the folder that contains the node (`/` for the root of the space). | 
**node** | [**Node**](Node.md) |  | 
**match** | **String** | What matched: the name of the node, or the text extracted from the document. Name matches are listed before content matches. Absent on favourites.  | [optional] 
**snippet** | **String** | For a content match: a piece of the text around the matching words, which are wrapped in U+0002 (start) and U+0003 (end). It is plain text, never HTML: clients must escape it and only turn the two markers into highlights. The text of a document never contains these control characters.  | [optional] 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


