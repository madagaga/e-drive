import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for RecentGroup
void main() {
  final instance = RecentGroupBuilder();
  // TODO add properties to the builder and call build()

  group(RecentGroup, () {
    // String spaceId
    test('to test the property `spaceId`', () async {
      // TODO
    });

    // String spaceName
    test('to test the property `spaceName`', () async {
      // TODO
    });

    // Path of the folder (`/` for the root of the space).
    // String folderPath
    test('to test the property `folderPath`', () async {
      // TODO
    });

    // Name of the folder (the name of the space for its root).
    // String folderName
    test('to test the property `folderName`', () async {
      // TODO
    });

    // Number of recent files of the folder per kind; the kinds without a file are absent.
    // BuiltMap<String, int> kindSummary
    test('to test the property `kindSummary`', () async {
      // TODO
    });

    // Number of recent files in the folder (among the newest files of the space).
    // int count
    test('to test the property `count`', () async {
      // TODO
    });

    // Modification time of the newest file of the group.
    // DateTime updatedAt
    test('to test the property `updatedAt`', () async {
      // TODO
    });

    // The newest files of the group, newest first (at most `per_folder`).
    // BuiltList<BrowseItem> items
    test('to test the property `items`', () async {
      // TODO
    });

  });
}
