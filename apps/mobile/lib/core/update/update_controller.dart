import 'dart:async';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:hashlib/hashlib.dart';

import '../app_settings.dart';
import '../device_platform.dart';
import 'app_version.dart';
import 'update_source.dart';

enum UpdatePhase {
  idle,
  downloading,

  /// Downloaded and waiting for the user to allow installing from this app.
  needsPermission,
}

enum UpdateProblem {
  noSpace,
  network,

  /// The file is not the one announced (size or SHA-256).
  corrupted,
  wrongPackage,
  wrongSignature,
  notNewer,
  unreadable,
}

/// Compares the installed app with the instance's, and downloads and installs the newer one.
class UpdateController extends ChangeNotifier {
  UpdateController({
    required this.device,
    required this.source,
    required this.settings,
    DateTime Function()? clock,
  }) : _clock = clock ?? DateTime.now {
    settings.addListener(_notify);
  }

  final DevicePlatform device;

  /// Null when the phone is not paired.
  final UpdateSource? Function() source;
  final AppSettings settings;
  final DateTime Function() _clock;

  static const checkEvery = Duration(hours: 24);

  /// Left free beyond the download and the copy the installer makes of it.
  static const spareSpace = 50 * 1024 * 1024;

  String? installed;
  UpdateInfo? info;
  UpdatePhase phase = UpdatePhase.idle;
  UpdateProblem? problem;
  int received = 0;

  DateTime? _checkedAt;
  CancelToken? _cancel;
  String? _apk;
  int _generation = 0;
  bool _disposed = false;

  /// The newer version the instance offers, or null.
  String? get newVersion {
    final i = info;
    final mine = AppVersion.tryParse(installed);
    final theirs = AppVersion.tryParse(i?.version);
    if (i == null || mine == null || theirs == null) return null;
    final complete = i.available && (i.size ?? 0) > 0 && i.sha256 != null;
    return complete && theirs > mine ? i.version : null;
  }

  /// The instance no longer works with a version as old as the installed one.
  bool get tooOld {
    final mine = AppVersion.tryParse(installed);
    final min = AppVersion.tryParse(info?.minApp);
    return mine != null && min != null && mine < min;
  }

  bool get bannerVisible =>
      newVersion != null && newVersion != settings.dismissedUpdate;

  double? get progress {
    final size = info?.size;
    return size == null || size <= 0 ? null : (received / size).clamp(0.0, 1.0);
  }

  Future<void> dismissBanner() async {
    final v = newVersion;
    if (v != null) await settings.dismissUpdate(v);
  }

  Future<void> readInstalled() async {
    // Nothing to say when known: this is called while the Account page is being updated.
    if (installed != null) return;
    installed = await device.versionName();
    _notify();
  }

  /// Asks the instance. A failure keeps what was known.
  Future<void> check() async {
    final s = source();
    if (s == null) return;
    final generation = _generation;
    try {
      installed ??= await device.versionName();
      final answer = await s.info();
      if (generation != _generation) return;
      info = answer;
      _checkedAt = _clock();
      _notify();
    } catch (_) {
      // Offline or a server error: ask again later, without a message.
    }
  }

  /// For a return to the foreground: at most once a day, or each time while the app is too old.
  Future<void> checkIfDue() async {
    final at = _checkedAt;
    if (at == null || tooOld || _clock().difference(at) >= checkEvery) {
      await check();
    }
  }

  /// Deletes what an earlier download or installation left behind.
  Future<void> clearLeftovers() async {
    if (phase != UpdatePhase.idle) return;
    try {
      await _empty(await device.updatesDirectory());
    } catch (_) {
      // The cache directory is emptied by the system when it needs to.
    }
  }

  static Future<void> _empty(Directory dir) async {
    if (!await dir.exists()) return;
    await for (final e in dir.list()) {
      await e.delete(recursive: true);
    }
  }

  /// Downloads, verifies and hands the APK to the installer.
  Future<void> start() async {
    final s = source();
    final i = info;
    if (s == null ||
        i == null ||
        newVersion == null ||
        phase != UpdatePhase.idle) {
      return;
    }
    final generation = _generation;
    final cancel = _cancel = CancelToken();
    phase = UpdatePhase.downloading;
    problem = null;
    received = 0;
    _apk = null;
    _notify();

    UpdateProblem? failed;
    String? apk;
    try {
      apk = await _download(s, i, cancel);
      if (apk == null) failed = UpdateProblem.corrupted;
    } on _NoSpace {
      failed = UpdateProblem.noSpace;
    } on FileSystemException catch (e) {
      // 28: ENOSPC.
      failed = e.osError?.errorCode == 28
          ? UpdateProblem.noSpace
          : UpdateProblem.unreadable;
    } catch (_) {
      failed = UpdateProblem.network;
    }
    // Cancelled, unpaired or replaced meanwhile: whoever did it set the state.
    if (generation != _generation || cancel.isCancelled) {
      if (identical(cancel, _cancel)) await clearLeftovers();
      return;
    }
    phase = UpdatePhase.idle;
    problem = failed;
    _apk = apk;
    _notify();
    if (apk != null) await _install();
  }

  /// The path of the verified APK; null when it is not the file that was announced.
  Future<String?> _download(
    UpdateSource s,
    UpdateInfo i,
    CancelToken cancel,
  ) async {
    final size = i.size!;
    final dir = await device.updatesDirectory();
    await dir.create(recursive: true);
    await _empty(dir);
    if (await device.freeSpace() < 2 * size + spareSpace) {
      throw const _NoSpace();
    }
    final part = File('${dir.path}/edrive.apk.part');
    final hash = sha256.createSink();
    var complete = false;
    try {
      final out = await part.open(mode: FileMode.write);
      try {
        var notified = _clock();
        await for (final chunk in await s.apk(cancel)) {
          if (cancel.isCancelled) break;
          received += chunk.length;
          if (received > size) break;
          await out.writeFrom(chunk);
          hash.add(chunk);
          final now = _clock();
          if (now.difference(notified) > const Duration(milliseconds: 200)) {
            notified = now;
            _notify();
          }
        }
      } finally {
        await out.close();
      }
      if (cancel.isCancelled ||
          received != size ||
          hash.digest().hex() != i.sha256!.toLowerCase()) {
        return null;
      }
      final apk = await part.rename('${dir.path}/edrive.apk');
      complete = true;
      return apk.path;
    } finally {
      if (!complete && await part.exists()) await part.delete();
    }
  }

  Future<void> _install() async {
    final apk = _apk;
    if (apk == null) return;
    try {
      if (!await device.canInstall()) {
        phase = UpdatePhase.needsPermission;
        _notify();
        await device.openInstallSettings();
        return;
      }
      phase = UpdatePhase.idle;
      _apk = null;
      problem = switch (await device.install(apk)) {
        InstallResult.launched => null,
        InstallResult.wrongPackage => UpdateProblem.wrongPackage,
        InstallResult.wrongSignature => UpdateProblem.wrongSignature,
        InstallResult.notNewer => UpdateProblem.notNewer,
        InstallResult.unreadable => UpdateProblem.unreadable,
      };
      if (problem != null) await clearLeftovers();
    } catch (_) {
      phase = UpdatePhase.idle;
      problem = UpdateProblem.unreadable;
    }
    _notify();
  }

  Future<void> openInstallSettings() => device.openInstallSettings();

  /// Back from the settings: carry on if installing is now allowed.
  Future<void> resumed() async {
    if (phase == UpdatePhase.needsPermission && await device.canInstall()) {
      await _install();
    }
  }

  Future<void> cancel() async {
    _cancel?.cancel();
    _apk = null;
    phase = UpdatePhase.idle;
    problem = null;
    _notify();
    await clearLeftovers();
  }

  /// The pairing ended: forget what the instance said.
  Future<void> reset() {
    _generation++;
    info = null;
    _checkedAt = null;
    return cancel();
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _cancel?.cancel();
    settings.removeListener(_notify);
    super.dispose();
  }
}

class _NoSpace implements Exception {
  const _NoSpace();
}
