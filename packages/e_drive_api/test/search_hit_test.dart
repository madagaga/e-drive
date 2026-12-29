import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for SearchHit
void main() {
  final instance = SearchHitBuilder();
  // TODO add properties to the builder and call build()

  group(SearchHit, () {
    // String spaceId
    test('to test the property `spaceId`', () async {
      // TODO
    });

    // String spaceName
    test('to test the property `spaceName`', () async {
      // TODO
    });

    // Path of the folder that contains the node (`/` for the root of the space).
    // String parentPath
    test('to test the property `parentPath`', () async {
      // TODO
    });

    // Node node
    test('to test the property `node`', () async {
      // TODO
    });

    // What matched: the name of the node, or the text extracted from the document. Name matches are listed before content matches. Absent on favourites. 
    // String match
    test('to test the property `match`', () async {
      // TODO
    });

    // For a content match: a piece of the text around the matching words, which are wrapped in U+0002 (start) and U+0003 (end). It is plain text, never HTML: clients must escape it and only turn the two markers into highlights. The text of a document never contains these control characters. 
    // String snippet
    test('to test the property `snippet`', () async {
      // TODO
    });

  });
}
