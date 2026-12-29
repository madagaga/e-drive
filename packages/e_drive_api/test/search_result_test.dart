import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for SearchResult
void main() {
  final instance = SearchResultBuilder();
  // TODO add properties to the builder and call build()

  group(SearchResult, () {
    // String query
    test('to test the property `query`', () async {
      // TODO
    });

    // BuiltList<SearchHit> items
    test('to test the property `items`', () async {
      // TODO
    });

    // Spaces that were not queried, so their entries are missing from `items`.
    // BuiltList<SkippedSpace> skippedSpaces
    test('to test the property `skippedSpaces`', () async {
      // TODO
    });

  });
}
