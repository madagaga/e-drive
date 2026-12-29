import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for Space
void main() {
  final instance = SpaceBuilder();
  // TODO add properties to the builder and call build()

  group(Space, () {
    // String id
    test('to test the property `id`', () async {
      // TODO
    });

    // String name
    test('to test the property `name`', () async {
      // TODO
    });

    // String driver
    test('to test the property `driver`', () async {
      // TODO
    });

    // String root
    test('to test the property `root`', () async {
      // TODO
    });

    // String layout
    test('to test the property `layout`', () async {
      // TODO
    });

    // True when changes are refused (the user's choice, or a read-only mount).
    // bool readOnly
    test('to test the property `readOnly`', () async {
      // TODO
    });

    // Why the space is read-only. `mount`: the disk is mounted read-only (detected at each read, nothing is written, so a remount is picked up at once); `user`: marked read-only by the user. `mount` wins when both apply. Null when writable. 
    // String readOnlyReason
    test('to test the property `readOnlyReason`', () async {
      // TODO
    });

    // String status
    test('to test the property `status`', () async {
      // TODO
    });

    // Completion time of the last scan of the whole space.
    // DateTime lastScanAt
    test('to test the property `lastScanAt`', () async {
      // TODO
    });

    // Period of the scheduled scan as a Go duration; `0s` means disabled.
    // String scanInterval
    test('to test the property `scanInterval`', () async {
      // TODO
    });

    // DateTime createdAt
    test('to test the property `createdAt`', () async {
      // TODO
    });

    // SpaceCapacity capacity
    test('to test the property `capacity`', () async {
      // TODO
    });

  });
}
