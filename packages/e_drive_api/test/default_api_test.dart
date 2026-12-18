import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';


/// tests for DefaultApi
void main() {
  final instance = EDriveApi().getDefaultApi();

  group(DefaultApi, () {
    // Claim a pairing with the scanned code (phone)
    //
    // Unauthenticated, and exempt from the CSRF header (the app has no cookie). An unknown, expired or already used code answers `404` (`invalid_pairing_code`) and counts as a failure of the caller's address: like login, 5 failures in 15 minutes lock it for a minute, doubling up to an hour (`429`). The pairing then waits for the owner's decision in the web UI. 
    //
    //Future<ClaimDevicePairing200Response> claimDevicePairing(ClaimDevicePairingRequest claimDevicePairingRequest) async
    test('test claimDevicePairing', () async {
      // TODO
    });

    // Authentication state
    //
    // Always public. `setup_required` is true while no account exists; the one-time setup token is then printed in the server log (and in `edrive serve` output). 
    //
    //Future<AuthState> getAuthState() async
    test('test getAuthState', () async {
      // TODO
    });

    // Server version and instance identifier
    //
    //Future<Version> getVersion() async
    test('test getVersion', () async {
      // TODO
    });

    // Follow a claimed pairing and collect the device token (phone)
    //
    // Unauthenticated; the phone polls every couple of seconds. `state` is `claimed` (waiting for the owner), `denied`, `expired`, or `approved` with `token` and `device_id`, returned exactly once: the following polls answer `collected`. Only the hash of the token is stored; send it as `Authorization: Bearer <token>`. An unknown poll token answers `404` and counts as a failure of the caller's address (see `claimDevicePairing`). 
    //
    //Future<PollDevicePairing200Response> pollDevicePairing(PollDevicePairingRequest pollDevicePairingRequest) async
    test('test pollDevicePairing', () async {
      // TODO
    });

    // Revoke a paired device
    //
    // The token stops working immediately. Allowed with a browser session, or by the device itself (a bearer request whose `id` is its own). 
    //
    //Future revokeDevice(String id) async
    test('test revokeDevice', () async {
      // TODO
    });

  });
}
