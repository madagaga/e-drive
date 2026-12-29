import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for AndroidApp
void main() {
  final instance = AndroidAppBuilder();
  // TODO add properties to the builder and call build()

  group(AndroidApp, () {
    // False when this server has no app to offer; the four next fields are then null.
    // bool available
    test('to test the property `available`', () async {
      // TODO
    });

    // String version
    test('to test the property `version`', () async {
      // TODO
    });

    // Android version code (major*10000 + minor*100 + patch).
    // int versionCode
    test('to test the property `versionCode`', () async {
      // TODO
    });

    // Size of the APK in bytes.
    // int size
    test('to test the property `size`', () async {
      // TODO
    });

    // SHA-256 of the APK, lowercase hexadecimal.
    // String sha256
    test('to test the property `sha256`', () async {
      // TODO
    });

    // Oldest app version the running server still serves.
    // String minApp
    test('to test the property `minApp`', () async {
      // TODO
    });

  });
}
