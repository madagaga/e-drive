import 'package:test/test.dart';
import 'package:e_drive_api/e_drive_api.dart';

// tests for Error
void main() {
  final instance = ErrorBuilder();
  // TODO add properties to the builder and call build()

  group(Error, () {
    // English message, for logs and for a client that does not know the `code`.
    // String error
    test('to test the property `error`', () async {
      // TODO
    });

    // Stable identifier that clients translate. Most errors have one: `offline`, `suspended`, `scan_running`, `case_collision`, `name_taken`, `read_only`, `cross_space_not_supported`, `storage_full` (507), `invalid_name`, `not_found`, `conflict`, `invalid`, `invalid_json`, `nothing_to_update`, `unauthenticated`, `csrf`, `rate_limited` (429), `invalid_credentials`, `invalid_setup_token`, `setup_not_found`, `invalid_code`, `weak_password`, `reauth_required`, `locked`, `internal`. The set may grow: ignore an unknown code and show `error`. 
    // String code
    test('to test the property `code`', () async {
      // TODO
    });

  });
}
