import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for PhotosPage
void main() {
  final instance = PhotosPageBuilder();
  // TODO add properties to the builder and call build()

  group(PhotosPage, () {
    // BuiltList<Photo> items
    test('to test the property `items`', () async {
      // TODO
    });

    // Pass it as `cursor` to get the next page; `null` on the last page.
    // String nextCursor
    test('to test the property `nextCursor`', () async {
      // TODO
    });

    // BuiltList<SkippedSpace> skippedSpaces
    test('to test the property `skippedSpaces`', () async {
      // TODO
    });

  });
}
