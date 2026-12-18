import 'package:flutter/material.dart';

import '../../l10n/gen/app_localizations.dart';
import 'pair_controller.dart';

/// Fallback when the camera cannot be used: the instance address and the code shown under the QR code in the web UI.
class ManualEntryScreen extends StatefulWidget {
  const ManualEntryScreen({super.key, required this.controller});

  final PairController controller;

  @override
  State<ManualEntryScreen> createState() => _ManualEntryScreenState();
}

class _ManualEntryScreenState extends State<ManualEntryScreen> {
  final _address = TextEditingController();
  final _code = TextEditingController();
  bool _invalid = false;

  @override
  void dispose() {
    _address.dispose();
    _code.dispose();
    super.dispose();
  }

  void _submit() {
    if (widget.controller.submitManual(_address.text, _code.text)) {
      Navigator.of(context).pop();
    } else {
      setState(() => _invalid = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.manualTitle)),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(24),
          children: [
            TextField(
              key: const Key('manual-address'),
              controller: _address,
              keyboardType: TextInputType.url,
              textInputAction: TextInputAction.next,
              autocorrect: false,
              enableSuggestions: false,
              decoration: InputDecoration(
                labelText: l10n.manualAddressLabel,
                hintText: l10n.manualAddressHint,
              ),
            ),
            const SizedBox(height: 16),
            TextField(
              key: const Key('manual-code'),
              controller: _code,
              textInputAction: TextInputAction.done,
              textCapitalization: TextCapitalization.characters,
              autocorrect: false,
              enableSuggestions: false,
              onSubmitted: (_) => _submit(),
              decoration: InputDecoration(
                labelText: l10n.manualCodeLabel,
                helperText: l10n.manualCodeHelp,
                helperMaxLines: 3,
                errorText: _invalid ? l10n.manualInvalid : null,
              ),
            ),
            const SizedBox(height: 24),
            FilledButton(
              key: const Key('manual-submit'),
              onPressed: _submit,
              child: Text(l10n.manualSubmit),
            ),
          ],
        ),
      ),
    );
  }
}
