import 'package:edrive/l10n/gen/app_localizations_en.dart';
import 'package:edrive/l10n/gen/app_localizations_fr.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  // French uses the singular for zero too: its text must show the count, not a fixed 1.
  test('zero is written as zero', () {
    final fr = AppLocalizationsFr();
    expect(fr.homeItems(0), '0 élément');
    expect(fr.homeItems(1), '1 élément');
    expect(fr.homeItems(2), '2 éléments');
    expect(fr.spaceUsage(0, '0 o'), '0 fichier · 0 o');
    expect(AppLocalizationsEn().homeItems(0), '0 items');
  });
}
