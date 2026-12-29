import 'dart:io';

import 'package:flutter/services.dart';

/// What the checks on a downloaded update said.
enum InstallResult {
  /// The system installer is open.
  launched,

  /// Another application.
  wrongPackage,

  /// Signed with another key than the installed app: Android would refuse it.
  wrongSignature,

  /// Not a higher version code than the installed one.
  notNewer,
  unreadable,
}

/// The phone, as seen by the update, the app lock and the settings. Implemented in `DeviceChannel.kt`.
abstract interface class DevicePlatform {
  /// The installed versionName, or null when it cannot be known.
  Future<String?> versionName();

  /// Private cache directory of the downloaded update.
  Future<Directory> updatesDirectory();
  Future<int> freeSpace();

  /// Whether the user allows this app to open the installer.
  Future<bool> canInstall();
  Future<void> openInstallSettings();

  /// Checks the package, its signature and its version, then opens the system installer.
  Future<InstallResult> install(String path);

  /// Whether the phone has a screen lock (PIN, pattern, password).
  Future<bool> screenLockSet();

  /// Hides the content in the recent apps and screenshots, and covers it while the app is away.
  Future<void> setSecure(bool on);

  /// Removes that cover once what may be shown is drawn.
  Future<void> reveal();

  /// `system`, `light` or `dark`, for the launch window of the next start.
  Future<void> setNightMode(String mode);
  Future<void> openNotificationSettings();
}

const kAppChannel = MethodChannel('io.github.madagaga.edrive/app');

class ChannelDevicePlatform implements DevicePlatform {
  ChannelDevicePlatform([this._channel = kAppChannel]);

  final MethodChannel _channel;

  @override
  Future<String?> versionName() async {
    try {
      return await _channel.invokeMethod<String>('versionName');
    } on MissingPluginException {
      return null;
    }
  }

  @override
  Future<Directory> updatesDirectory() async =>
      Directory((await _channel.invokeMethod<String>('updatesDir'))!);

  @override
  Future<int> freeSpace() async =>
      (await _channel.invokeMethod<int>('freeSpace'))!;

  @override
  Future<bool> canInstall() async =>
      await _channel.invokeMethod<bool>('canInstall') ?? false;

  @override
  Future<void> openInstallSettings() =>
      _channel.invokeMethod<void>('openInstallSettings');

  @override
  Future<InstallResult> install(String path) async =>
      switch (await _channel.invokeMethod<String>('install', {'path': path})) {
        'launched' => InstallResult.launched,
        'package' => InstallResult.wrongPackage,
        'signature' => InstallResult.wrongSignature,
        'version' => InstallResult.notNewer,
        _ => InstallResult.unreadable,
      };

  @override
  Future<bool> screenLockSet() async =>
      await _channel.invokeMethod<bool>('screenLockSet') ?? false;

  @override
  Future<void> setSecure(bool on) =>
      _channel.invokeMethod<void>('setSecure', {'on': on});

  @override
  Future<void> reveal() => _channel.invokeMethod<void>('reveal');

  @override
  Future<void> setNightMode(String mode) =>
      _channel.invokeMethod<void>('setNightMode', {'mode': mode});

  @override
  Future<void> openNotificationSettings() =>
      _channel.invokeMethod<void>('openNotificationSettings');
}
