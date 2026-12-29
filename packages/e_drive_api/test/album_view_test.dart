import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for AlbumView
void main() {
  final instance = AlbumViewBuilder();
  // TODO add properties to the builder and call build()

  group(AlbumView, () {
    // Album album
    test('to test the property `album`', () async {
      // TODO
    });

    // BuiltList<Photo> items
    test('to test the property `items`', () async {
      // TODO
    });

    // Spaces that are not active: their items are missing from `items`.
    // BuiltList<SkippedSpace> skippedSpaces
    test('to test the property `skippedSpaces`', () async {
      // TODO
    });

    // Node id of the chosen cover; `null` when the cover is the first item.
    // String coverId
    test('to test the property `coverId`', () async {
      // TODO
    });

  });
}
