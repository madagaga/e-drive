import 'package:flutter/material.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../l10n/gen/app_localizations.dart';

/// The camera, as the pair screen sees it: a widget that reports QR contents and a torch. Behind an interface so the
/// screen can be tested without the camera plugin.
abstract class QrScanner extends ChangeNotifier {
  /// Camera preview; calls [onCode] with the raw value of every QR code in view.
  Widget build(BuildContext context, ValueChanged<String> onCode);

  bool get torchAvailable;
  bool get torchOn;
  Future<void> toggleTorch();
}

/// [QrScanner] on `mobile_scanner` (ML Kit bundled in the app: it needs no Google Play services).
class CameraQrScanner extends QrScanner {
  CameraQrScanner()
    : _controller = MobileScannerController(
        formats: const [BarcodeFormat.qrCode],
        detectionSpeed: DetectionSpeed.noDuplicates,
        facing: CameraFacing.back,
      ) {
    _controller.addListener(notifyListeners);
  }

  final MobileScannerController _controller;

  @override
  bool get torchAvailable {
    final s = _controller.value.torchState;
    return s == TorchState.on || s == TorchState.off;
  }

  @override
  bool get torchOn => _controller.value.torchState == TorchState.on;

  @override
  Future<void> toggleTorch() => _controller.toggleTorch();

  @override
  Widget build(BuildContext context, ValueChanged<String> onCode) {
    return MobileScanner(
      controller: _controller,
      onDetect: (capture) {
        for (final barcode in capture.barcodes) {
          final value = barcode.rawValue;
          if (value != null) onCode(value);
        }
      },
      errorBuilder: (context, error) => const _CameraUnavailable(),
    );
  }

  @override
  void dispose() {
    _controller.removeListener(notifyListeners);
    _controller.dispose();
    super.dispose();
  }
}

class _CameraUnavailable extends StatelessWidget {
  const _CameraUnavailable();

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return ColoredBox(
      color: Colors.black,
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(
                Icons.no_photography_outlined,
                color: Colors.white54,
                size: 48,
              ),
              const SizedBox(height: 12),
              Text(
                l10n.pairCameraUnavailable,
                textAlign: TextAlign.center,
                style: const TextStyle(color: Colors.white70),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
