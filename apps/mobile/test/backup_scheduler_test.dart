import 'package:edrive/core/backup/backup_engine.dart';
import 'package:edrive/core/backup/backup_scheduler.dart';
import 'package:edrive/core/backup/backup_worker.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:workmanager/workmanager.dart';

void main() {
  test('"Back up now" never replaces a run in progress', () {
    expect(runNowPolicy(WorkState.running), ExistingWorkPolicy.update);
    expect(runNowPolicy(WorkState.scheduled), ExistingWorkPolicy.replace);
    expect(runNowPolicy(null), ExistingWorkPolicy.replace);
  });

  test('a run waits for the lease of a killed one, but not forever', () async {
    var calls = 0;
    final s = await runWhenFree(
      () async => ++calls < 4
          ? const RunSummary.notRun(busy: true)
          : const RunSummary(uploaded: 1),
      pause: Duration.zero,
    );
    expect((calls, s.uploaded), (4, 1));

    calls = 0;
    final busy = await runWhenFree(() async {
      calls++;
      return const RunSummary.notRun(busy: true);
    }, pause: Duration.zero);
    expect((calls, busy.incomplete), (11, true));

    calls = 0;
    await runWhenFree(() async {
      calls++;
      return const RunSummary.notRun();
    }, pause: Duration.zero);
    expect(calls, 1); // backup off: nothing to wait for
  });
}
