import 'dart:async';

import 'package:app_links/app_links.dart';
import 'package:device_info_plus/device_info_plus.dart';

/// `edrive://pair?...` links that open the app: the one that launched it, then the ones that arrive later.
abstract interface class DeepLinks {
  Future<Uri?> initial();
  Stream<Uri> get stream;
}

class AppLinksDeepLinks implements DeepLinks {
  AppLinksDeepLinks([AppLinks? links]) : _links = links ?? AppLinks();

  final AppLinks _links;

  @override
  Future<Uri?> initial() => _links.getInitialLink();

  @override
  Stream<Uri> get stream => _links.uriLinkStream;
}

/// Name shown to the owner when the phone asks to pair: the phone model, prefixed by the brand when the model does
/// not already say it ("Samsung SM-S918B", "Pixel 8"). At most 64 characters, the server's limit.
Future<String> phoneModelName() async {
  try {
    final info = await DeviceInfoPlugin().androidInfo;
    return composeDeviceName(brand: info.brand, model: info.model);
  } catch (_) {
    return 'Android phone';
  }
}

String composeDeviceName({required String brand, required String model}) {
  final m = model.trim();
  final b = brand.trim();
  var name = m;
  if (m.isEmpty) {
    name = b;
  } else if (b.isNotEmpty && !m.toLowerCase().contains(b.toLowerCase())) {
    name = '${b[0].toUpperCase()}${b.substring(1)} $m';
  }
  if (name.isEmpty) name = 'Android phone';
  return name.length > 64 ? name.substring(0, 64) : name;
}
