import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for KindStats
void main() {
  final instance = KindStatsBuilder();
  // TODO add properties to the builder and call build()

  group(KindStats, () {
    // One entry per kind, always all six, in the order of `FileKind`.
    // BuiltList<KindTotal> kinds
    test('to test the property `kinds`', () async {
      // TODO
    });

    // Spaces that were not queried, so their files are missing from `kinds`.
    // BuiltList<SkippedSpace> skippedSpaces
    test('to test the property `skippedSpaces`', () async {
      // TODO
    });

  });
}
