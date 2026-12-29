import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for ShareLink
void main() {
  final instance = ShareLinkBuilder();
  // TODO add properties to the builder and call build()

  group(ShareLink, () {
    // String id
    test('to test the property `id`', () async {
      // TODO
    });

    // String spaceId
    test('to test the property `spaceId`', () async {
      // TODO
    });

    // The shared node; the link follows it across renames and moves.
    // String nodeId
    test('to test the property `nodeId`', () async {
      // TODO
    });

    // String kind
    test('to test the property `kind`', () async {
      // TODO
    });

    // String name
    test('to test the property `name`', () async {
      // TODO
    });

    // Current path of the target; empty when it is no longer in the drive.
    // String path
    test('to test the property `path`', () async {
      // TODO
    });

    // `broken` means the target was trashed or deleted; `consumed` that another e-drive claimed the link (see the peer grants).
    // String status
    test('to test the property `status`', () async {
      // TODO
    });

    // bool hasPassword
    test('to test the property `hasPassword`', () async {
      // TODO
    });

    // 0 means unlimited.
    // int maxDownloads
    test('to test the property `maxDownloads`', () async {
      // TODO
    });

    // int downloads
    test('to test the property `downloads`', () async {
      // TODO
    });

    // bool allowDownload
    test('to test the property `allowDownload`', () async {
      // TODO
    });

    // Another e-drive may claim the link (paste it in its Import view); the link is then consumed.
    // bool allowFederation
    test('to test the property `allowFederation`', () async {
      // TODO
    });

    // What an e-drive that claims the link may do (viewer by default).
    // String role
    test('to test the property `role`', () async {
      // TODO
    });

    // When another e-drive consumed the link.
    // DateTime claimedAt
    test('to test the property `claimedAt`', () async {
      // TODO
    });

    // DateTime expiresAt
    test('to test the property `expiresAt`', () async {
      // TODO
    });

    // DateTime createdAt
    test('to test the property `createdAt`', () async {
      // TODO
    });

    // DateTime lastAccessAt
    test('to test the property `lastAccessAt`', () async {
      // TODO
    });

    // DateTime revokedAt
    test('to test the property `revokedAt`', () async {
      // TODO
    });

    // Only in the answers of `createLink` and `rotateLinkToken`; cannot be read again.
    // String token
    test('to test the property `token`', () async {
      // TODO
    });

    // Full address built from the host of the request; same rule as `token`.
    // String url
    test('to test the property `url`', () async {
      // TODO
    });

  });
}
