import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for ReceivingFolder
void main() {
  final instance = ReceivingFolderBuilder();
  // TODO add properties to the builder and call build()

  group(ReceivingFolder, () {
    // bool enabled
    test('to test the property `enabled`', () async {
      // TODO
    });

    // Space of the folder (empty when it was never set).
    // String spaceId
    test('to test the property `spaceId`', () async {
      // TODO
    });

    // String spaceName
    test('to test the property `spaceName`', () async {
      // TODO
    });

    // Folder of the space (`/` for the root of the space).
    // String path
    test('to test the property `path`', () async {
      // TODO
    });

    // bool includeSubfolders
    test('to test the property `includeSubfolders`', () async {
      // TODO
    });

    // Why uploads would be refused now (only while enabled), else null.
    // String problem
    test('to test the property `problem`', () async {
      // TODO
    });

    // Entries waiting to be sorted.
    // int pending
    test('to test the property `pending`', () async {
      // TODO
    });

    // ReceivingFolderProposed proposed
    test('to test the property `proposed`', () async {
      // TODO
    });

  });
}
