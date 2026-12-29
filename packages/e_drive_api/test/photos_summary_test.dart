import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for PhotosSummary
void main() {
  final instance = PhotosSummaryBuilder();
  // TODO add properties to the builder and call build()

  group(PhotosSummary, () {
    // Entries per calendar month (UTC), newest first; months without entry are absent.
    // BuiltList<PhotosSummaryMonthsInner> months
    test('to test the property `months`', () async {
      // TODO
    });

    // Number of entries of the timeline (the sum of the monthly counts).
    // int total
    test('to test the property `total`', () async {
      // TODO
    });

    // Visible media whose metadata is not extracted yet (they are not in the timeline).
    // int indexing
    test('to test the property `indexing`', () async {
      // TODO
    });

    // Media of the timeline whose thumbnail is still to be generated.
    // int thumbnailsPending
    test('to test the property `thumbnailsPending`', () async {
      // TODO
    });

    // `indexing` + `thumbnails_pending`.
    // int pending
    test('to test the property `pending`', () async {
      // TODO
    });

    // BuiltList<SkippedSpace> skippedSpaces
    test('to test the property `skippedSpaces`', () async {
      // TODO
    });

  });
}
