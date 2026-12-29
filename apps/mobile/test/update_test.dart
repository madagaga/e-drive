import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:edrive/core/app_settings.dart';
import 'package:edrive/core/backup/backup_store.dart';
import 'package:edrive/core/device_platform.dart';
import 'package:edrive/core/update/app_version.dart';
import 'package:edrive/core/update/update_controller.dart';
import 'package:edrive/core/update/update_source.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support/device_fakes.dart';
import 'support/fakes.dart';

void main() {
  late FakeDevice device;
  late FakeUpdateSource source;
  late AppSettings settings;
  late DateTime now;
  late UpdateController updates;

  setUp(() async {
    device = FakeDevice();
    source = FakeUpdateSource();
    settings = await AppSettings.load(MemoryBackupStore());
    now = DateTime(2026, 6, 15, 12);
    updates = UpdateController(
      device: device,
      source: () => source,
      settings: settings,
      clock: () => now,
    );
  });

  tearDown(() {
    updates.dispose();
    device.updates.deleteSync(recursive: true);
  });

  List<String> leftovers() => [
    for (final f in device.updates.listSync()) f.path,
  ];

  test('versions compare by number, suffixes aside', () {
    AppVersion v(String s) => AppVersion.tryParse(s)!;
    expect(v('0.10.0') > v('0.9.9'), isTrue);
    expect(v('1.0.0') > v('0.99.99'), isTrue);
    expect(v('0.4.1') < v('0.4.2'), isTrue);
    expect(v('v1.2.3-rc1').compareTo(v('1.2.3+7')), 0);
    expect(v('1.2').compareTo(v('1.2.0')), 0);
    expect(AppVersion.tryParse('dev'), isNull);
    expect(AppVersion.tryParse(null), isNull);
  });

  test('newer on the instance: offered until the banner is closed', () async {
    await updates.check();
    expect(updates.newVersion, '0.4.0');
    expect(updates.tooOld, isFalse);
    expect(updates.bannerVisible, isTrue);

    await updates.dismissBanner();
    expect(updates.bannerVisible, isFalse);
    expect(updates.newVersion, '0.4.0');

    // Remembered for that version only.
    source.version = '0.5.0';
    await updates.check();
    expect(updates.bannerVisible, isTrue);
  });

  test('same or older version, or nothing to give: nothing', () async {
    for (final v in ['0.1.0', '0.0.9']) {
      source.version = v;
      await updates.check();
      expect(updates.newVersion, isNull);
    }
    source.available = false;
    await updates.check();
    expect(updates.newVersion, isNull);
    expect(updates.tooOld, isFalse);
  });

  test('below min_app: too old, with or without an APK', () async {
    source.minApp = '0.2.0';
    await updates.check();
    expect(updates.tooOld, isTrue);
    source.available = false;
    await updates.check();
    expect(updates.tooOld, isTrue);
    expect(updates.newVersion, isNull);
  });

  test('an older instance, or a failed check: as before, silently', () async {
    source.old = true;
    await updates.check();
    expect(updates.newVersion, isNull);
    expect(updates.tooOld, isFalse);

    source.old = false;
    await updates.check();
    source.infoError = const SocketException('down');
    await updates.check();
    expect(updates.newVersion, '0.4.0');
    expect(updates.problem, isNull);
  });

  test('a return to the foreground checks at most once a day', () async {
    await updates.checkIfDue();
    await updates.checkIfDue();
    expect(source.infoCalls, 1);
    now = now.add(const Duration(hours: 23));
    await updates.checkIfDue();
    expect(source.infoCalls, 1);
    now = now.add(const Duration(hours: 2));
    await updates.checkIfDue();
    expect(source.infoCalls, 2);
  });

  test('download: verified, then handed to the installer', () async {
    await updates.check();
    File('${device.updates.path}/old.apk').writeAsStringSync('x');
    await updates.start();
    expect(updates.problem, isNull);
    expect(updates.phase, UpdatePhase.idle);
    expect(device.installed.single, endsWith('edrive.apk'));
    expect(File(device.installed.single).readAsBytesSync(), source.apkBytes);
    expect(leftovers(), hasLength(1));

    await updates.clearLeftovers();
    expect(leftovers(), isEmpty);
  });

  test('a wrong size or hash is refused and the file deleted', () async {
    for (final breakIt in <void Function()>[
      () => source.size = source.apkBytes.length + 1,
      () => source.size = source.apkBytes.length - 1,
      () => source
        ..size = null
        ..hash = 'ab' * 32,
    ]) {
      breakIt();
      await updates.check();
      await updates.start();
      expect(updates.problem, UpdateProblem.corrupted);
      expect(updates.phase, UpdatePhase.idle);
      expect(device.installed, isEmpty);
      expect(leftovers(), isEmpty);
    }
  });

  test('not enough free space: nothing is downloaded', () async {
    await updates.check();
    device.free = 1000;
    await updates.start();
    expect(updates.problem, UpdateProblem.noSpace);
    expect(leftovers(), isEmpty);
  });

  test('cancel stops the download and deletes the part', () async {
    final chunks = StreamController<Uint8List>();
    final first = Completer<void>();
    source.stream = (cancel) {
      first.complete();
      return chunks.stream;
    };
    await updates.check();
    final running = updates.start();
    await first.future;
    expect(updates.phase, UpdatePhase.downloading);

    await updates.cancel();
    chunks.add(Uint8List.fromList([1, 2, 3]));
    await chunks.close();
    await running;
    expect(updates.phase, UpdatePhase.idle);
    expect(updates.problem, isNull);
    expect(device.installed, isEmpty);
    expect(leftovers(), isEmpty);
  });

  test('a broken connection is reported and leaves nothing', () async {
    source.stream = (_) => Stream.error(const SocketException('reset'));
    await updates.check();
    await updates.start();
    expect(updates.problem, UpdateProblem.network);
    expect(leftovers(), isEmpty);
  });

  test('not allowed to install: settings first, then it resumes', () async {
    device.installAllowed = false;
    await updates.check();
    await updates.start();
    expect(updates.phase, UpdatePhase.needsPermission);
    expect(device.settingsOpened, 1);
    await updates.resumed();
    expect(device.installed, isEmpty);

    device.installAllowed = true;
    await updates.resumed();
    expect(device.installed, hasLength(1));
    expect(updates.phase, UpdatePhase.idle);
  });

  test('another signing key is explained and the file deleted', () async {
    device.installResult = InstallResult.wrongSignature;
    await updates.check();
    await updates.start();
    expect(updates.problem, UpdateProblem.wrongSignature);
    expect(leftovers(), isEmpty);
  });

  test('the instance answers: 404 and 403 mean no update endpoint', () async {
    for (final status in [404, 403]) {
      final adapter = FakeAdapter({
        'GET /api/app/android': (status, {'code': 'forbidden_for_device'}),
      });
      final s = HttpUpdateSource(clientOn(adapter, token: 'edv_t'));
      expect(await s.info(), isNull);
    }
  });

  test('the request carries the token and follows no redirect', () async {
    final adapter = FakeAdapter({
      'GET /api/app/android': (
        200,
        {
          'available': true,
          'version': '0.4.0',
          'version_code': 400,
          'size': 3,
          'sha256': 'aa',
          'min_app': '0.0.0',
        },
      ),
    });
    final s = HttpUpdateSource(clientOn(adapter, token: 'edv_t'));
    final info = await s.info();
    expect(info!.version, '0.4.0');
    expect(adapter.requests.single.headers['Authorization'], 'Bearer edv_t');
    expect(adapter.requests.single.followRedirects, isFalse);

    adapter.routes['GET /api/app/android'] = (302, null);
    await expectLater(s.info(), throwsA(anything));
  });
}
