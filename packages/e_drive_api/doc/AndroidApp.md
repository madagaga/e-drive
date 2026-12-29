# e_drive_api.model.AndroidApp

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**available** | **bool** | False when this server has no app to offer; the four next fields are then null. | 
**version** | **String** |  | 
**versionCode** | **int** | Android version code (major*10000 + minor*100 + patch). | 
**size** | **int** | Size of the APK in bytes. | 
**sha256** | **String** | SHA-256 of the APK, lowercase hexadecimal. | 
**minApp** | **String** | Oldest app version the running server still serves. | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


