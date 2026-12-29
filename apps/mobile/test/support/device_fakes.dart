import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:edrive/core/device_platform.dart';
import 'package:edrive/core/update/update_source.dart';
import 'package:edrive/features/lock/authenticator.dart';
import 'package:hashlib/hashlib.dart';

class FakeDevice implements DevicePlatform {
  String? version = '0.1.0';
  late final Directory updates = Directory.systemTemp.createTempSync(
    'edrive_update',
  );
  int free = 1 << 40;
  bool installAllowed = true;
  bool screenLock = true;
  bool secure = false;
  InstallResult installResult = InstallResult.launched;
  final List<String> installed = [];
  final List<String> nightModes = [];
  int settingsOpened = 0;
  int notificationSettingsOpened = 0;
  int reveals = 0;

  @override
  Future<String?> versionName() async => version;
  @override
  Future<Directory> updatesDirectory() async => updates;
  @override
  Future<int> freeSpace() async => free;
  @override
  Future<bool> canInstall() async => installAllowed;
  @override
  Future<void> openInstallSettings() async => settingsOpened++;
  @override
  Future<InstallResult> install(String path) async {
    installed.add(path);
    return installResult;
  }

  @override
  Future<bool> screenLockSet() async => screenLock;
  @override
  Future<void> setSecure(bool on) async => secure = on;
  @override
  Future<void> reveal() async => reveals++;
  @override
  Future<void> setNightMode(String mode) async => nightModes.add(mode);
  @override
  Future<void> openNotificationSettings() async => notificationSettingsOpened++;
}

class FakeAuthenticator implements Authenticator {
  /// What the next prompts answer.
  bool succeed = true;
  final List<String> reasons = [];

  @override
  Future<bool> authenticate(String reason) async {
    reasons.add(reason);
    return succeed;
  }
}

/// An instance offering [apkBytes] as version [version].
class FakeUpdateSource implements UpdateSource {
  FakeUpdateSource({this.version = '0.4.0', this.minApp = '0.0.0'});

  String version;
  String minApp;
  bool available = true;
  Uint8List apkBytes = Uint8List.fromList(List.generate(1000, (i) => i % 251));

  /// What is announced, when it differs from the bytes served.
  int? size;
  String? hash;

  /// The instance has no update endpoint.
  bool old = false;
  Object? infoError;
  int infoCalls = 0;

  /// Replaces the served stream.
  Stream<Uint8List> Function(CancelToken cancel)? stream;

  @override
  Future<UpdateInfo?> info() async {
    infoCalls++;
    if (infoError != null) throw infoError!;
    if (old) return null;
    return UpdateInfo(
      available: available,
      version: available ? version : null,
      size: available ? size ?? apkBytes.length : null,
      sha256: available ? hash ?? sha256.convert(apkBytes).hex() : null,
      minApp: minApp,
    );
  }

  @override
  Future<Stream<Uint8List>> apk(CancelToken cancel) async =>
      stream?.call(cancel) ??
      Stream.fromIterable([
        Uint8List.sublistView(apkBytes, 0, 400),
        Uint8List.sublistView(apkBytes, 400),
      ]);
}
