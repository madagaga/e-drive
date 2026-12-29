# e_drive_api.model.MediaDetail

## Load the model package
```dart
import 'package:e_drive_api/api.dart';
```

## Properties
Name | Type | Description | Notes
------------ | ------------- | ------------- | -------------
**kind** | **String** |  | 
**mime** | **String** | Judged from the file extension. | 
**takenAt** | [**DateTime**](DateTime.md) | Capture time: the EXIF or QuickTime date when there is one, else the modification time of the file. `null` until the file has been processed in the background.  | 
**takenSource** | **String** | Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time).  | 
**width** | **int** | Displayed width in pixels (orientation and rotation applied); `null` when unknown. | 
**height** | **int** | Displayed height in pixels (orientation and rotation applied); `null` when unknown. | 
**durationMs** | **int** | Duration of a video in milliseconds; `null` for images or when unknown. | 
**hasThumb** | **bool** | Whether the grid thumbnail is ready (`thumb_status` is `done`). | 
**thumbStatus** | **String** | `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file.  | 
**thumbKey** | **String** | Identifies the content of the thumbnail (null until it is ready), the rotation included. Pass it as `v` to `getThumbnail` to make the URL immutable.  | 
**rotation** | **int** | The user's rotation in degrees clockwise (see `setRotation`). | 
**liveVideo** | **String** | Live Photo: the node id (same space) of the short video that goes with this still, paired by base name in the same folder (`IMG_0001.HEIC` + `IMG_0001.MOV`, captured within 3 s when both times come from the metadata, no ambiguity). Play it with `downloadFile`. `null` for anything else. The paired video is left out of `listPhotos` (it stays a normal file in the folder listing).  | [optional] 
**codec** | **String** | Video codec as a four-character code from the MP4 sample description (`avc1`, `hvc1`, `hev1`, `av01`, `vp09`...); `null` when unknown or for images. Lets a client ask `video.canPlayType` before loading the file. (There is no server-side transcoding.)  | [optional] 
**thumbFromPreview** | **bool** | True when the thumbnail was made from a JPEG preview embedded in the file (raw formats, some HEIC) instead of a full decode: a candidate for a later \"regenerate in full quality\".  | [optional] 
**id** | **String** |  | 
**spaceId** | **String** |  | 
**spaceName** | **String** |  | 
**name** | **String** |  | 
**path** | **String** |  | 
**folderPath** | **String** | Path of the folder that contains the file (`/` for the root of the space). | 
**size** | **int** |  | 
**mtime** | [**DateTime**](DateTime.md) |  | 
**cameraMake** | **String** |  | 
**cameraModel** | **String** |  | 
**favorite** | **bool** |  | 
**albums** | [**BuiltList&lt;MediaDetailAllOfAlbums&gt;**](MediaDetailAllOfAlbums.md) | The virtual albums that contain the file. | 

[[Back to Model list]](../README.md#documentation-for-models) [[Back to API list]](../README.md#documentation-for-api-endpoints) [[Back to README]](../README.md)


