import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for Media
void main() {
  //final instance = MediaBuilder();
  // TODO add properties to the builder and call build()

  group(Media, () {
    // String kind
    test('to test the property `kind`', () async {
      // TODO
    });

    // Judged from the file extension.
    // String mime
    test('to test the property `mime`', () async {
      // TODO
    });

    // Capture time: the EXIF or QuickTime date when there is one, else the modification time of the file. `null` until the file has been processed in the background. 
    // DateTime takenAt
    test('to test the property `takenAt`', () async {
      // TODO
    });

    // Where `taken_at` comes from, in order of precedence: `exif` (the metadata inside the file), `sidecar` (the JSON delivered next to the file by a Google Takeout import, stored in the database), `file` (the modification time), `upload` (the time the file was indexed, when it has no usable file time). 
    // String takenSource
    test('to test the property `takenSource`', () async {
      // TODO
    });

    // Displayed width in pixels (orientation and rotation applied); `null` when unknown.
    // int width
    test('to test the property `width`', () async {
      // TODO
    });

    // Displayed height in pixels (orientation and rotation applied); `null` when unknown.
    // int height
    test('to test the property `height`', () async {
      // TODO
    });

    // Duration of a video in milliseconds; `null` for images or when unknown.
    // int durationMs
    test('to test the property `durationMs`', () async {
      // TODO
    });

    // Whether the grid thumbnail is ready (`thumb_status` is `done`).
    // bool hasThumb
    test('to test the property `hasThumb`', () async {
      // TODO
    });

    // `pending`: queued or being generated (see `getThumbnail`); `unsupported`: no tool or format support on this server (libvips or ffmpeg missing, raw format without a usable preview); `failed`: the tool could not read the file. 
    // String thumbStatus
    test('to test the property `thumbStatus`', () async {
      // TODO
    });

    // Identifies the content of the thumbnail (null until it is ready), the rotation included. Pass it as `v` to `getThumbnail` to make the URL immutable. 
    // String thumbKey
    test('to test the property `thumbKey`', () async {
      // TODO
    });

    // The user's rotation in degrees clockwise (see `setRotation`).
    // int rotation
    test('to test the property `rotation`', () async {
      // TODO
    });

    // Live Photo: the node id (same space) of the short video that goes with this still, paired by base name in the same folder (`IMG_0001.HEIC` + `IMG_0001.MOV`, captured within 3 s when both times come from the metadata, no ambiguity). Play it with `downloadFile`. `null` for anything else. The paired video is left out of `listPhotos` (it stays a normal file in the folder listing). 
    // String liveVideo
    test('to test the property `liveVideo`', () async {
      // TODO
    });

    // Video codec as a four-character code from the MP4 sample description (`avc1`, `hvc1`, `hev1`, `av01`, `vp09`...); `null` when unknown or for images. Lets a client ask `video.canPlayType` before loading the file. (There is no server-side transcoding.) 
    // String codec
    test('to test the property `codec`', () async {
      // TODO
    });

    // True when the thumbnail was made from a JPEG preview embedded in the file (raw formats, some HEIC) instead of a full decode: a candidate for a later \"regenerate in full quality\". 
    // bool thumbFromPreview
    test('to test the property `thumbFromPreview`', () async {
      // TODO
    });

  });
}
