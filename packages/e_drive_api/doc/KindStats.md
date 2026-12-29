# e_drive_api.model.KindStats

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**kinds** | [**BuiltList&lt;KindTotal&gt;**](KindTotal.md) | One entry per kind, always all six, in the order of `FileKind`. | 
**skippedSpaces** | [**BuiltList&lt;SkippedSpace&gt;**](SkippedSpace.md) | Spaces that were not queried, so their files are missing from `kinds`. | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


