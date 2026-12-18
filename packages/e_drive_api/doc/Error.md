# e_drive_api.model.Error

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**error** | **String** | English message, for logs and for a client that does not know the `code`. | 
**code** | **String** | Stable identifier that clients translate. Most errors have one: `offline`, `suspended`, `scan_running`, `case_collision`, `name_taken`, `read_only`, `cross_space_not_supported`, `storage_full` (507), `invalid_name`, `not_found`, `conflict`, `invalid`, `invalid_json`, `nothing_to_update`, `unauthenticated`, `csrf`, `rate_limited` (429), `invalid_credentials`, `invalid_setup_token`, `setup_not_found`, `invalid_code`, `weak_password`, `reauth_required`, `locked`, `internal`. The set may grow: ignore an unknown code and show `error`.  | [optional] 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


