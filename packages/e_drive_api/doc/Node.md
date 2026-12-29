# e_drive_api.model.Node

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**id** | **String** |  | 
**name** | **String** |  | 
**path** | **String** |  | 
**kind** | **String** |  | 
**size** | **int** |  | 
**mtime** | [**DateTime**](DateTime.md) |  | 
**favorite** | **bool** | Whether the node is a favourite. Accurate in folder listings, search results and the favourites list; the responses of mutations (create folder, move, restore) always report `false`.  | 
**hidden** | **bool** | True on a node flagged as hidden or named with a leading dot. Only reported by `listNodes` with `include_hidden=true`; absent (false) everywhere else.  | [optional] 
**media** | [**Media**](Media.md) |  | [optional] 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


