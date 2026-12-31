import 'package:edrive/core/backup/backup_remote.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/fakes.dart';

void main() {
  Future<CheckResult> check(Map<String, Object> body) => HttpBackupRemote(
    clientOn(FakeAdapter({'POST /api/uploads/check': (200, body)})),
  ).check(['aa', 'bb']);

  test('the check reads the deleted hashes, in lowercase', () async {
    final res = await check({
      'present': ['AA'],
      'deleted': ['BB'],
      'complete': true,
    });
    expect(res.present, {'aa'});
    expect(res.deleted, {'bb'});
  });

  test('an older server sends none', () async {
    final res = await check({'present': <String>[], 'complete': true});
    expect(res.deleted, isEmpty);
  });
}
