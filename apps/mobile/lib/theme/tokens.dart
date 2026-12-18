import 'package:flutter/material.dart';

/// e-drive design tokens.
///
/// Mirrors `apps/web/src/styles/tokens.css` (itself ported from the Claude Design "Fondations" sheet): when a value
/// changes there, change it here. Only the tokens the app uses are copied; names follow the CSS custom properties
/// (`--color-accent` is [EDriveColors.accent], `--radius-lg` is [EDriveTokens.radiusLg]).
///
/// Fonts: none is bundled. Inter and Space Grotesk are used when they are installed on the phone; otherwise Flutter
/// falls back to the system font (Roboto on Android), like the web falls back to `system-ui`.
abstract final class EDriveTokens {
  static const String fontSans = 'Inter';
  static const String fontDisplay = 'Space Grotesk';
  static const List<String> fontFallback = ['Roboto', 'sans-serif'];

  // Radii (--radius-*)
  static const double radiusSm = 6;
  static const double radius = 10;
  static const double radiusLg = 14;
  static const double radiusXl = 20;
  static const double radiusInput = 12;
  static const double radiusPill = 999;

  // Spacing (--space-*)
  static const double space1 = 4;
  static const double space2 = 8;
  static const double space3 = 12;
  static const double space4 = 16;
  static const double space5 = 24;
}

/// One theme's colours (`:root` for light, `[data-theme='dark']` for dark).
class EDriveColors {
  const EDriveColors({
    required this.bg,
    required this.surface,
    required this.surface2,
    required this.surface3,
    required this.border,
    required this.borderStrong,
    required this.borderInput,
    required this.text,
    required this.text2,
    required this.textMuted,
    required this.accent,
    required this.accentHover,
    required this.accentText,
    required this.accentContrast,
    required this.accentSoft,
    required this.accentSofter,
    required this.warn,
    required this.warnSoft,
    required this.warnText,
    required this.danger,
    required this.dangerContrast,
    required this.dangerSoft,
    required this.dangerText,
    required this.ok,
    required this.okSoft,
    required this.hero,
    required this.inverse,
    required this.inverseText,
    required this.scrim,
  });

  final Color bg;
  final Color surface;
  final Color surface2;
  final Color surface3;
  final Color border;
  final Color borderStrong;
  final Color borderInput;
  final Color text;
  final Color text2;
  final Color textMuted;
  final Color accent;
  final Color accentHover;
  final Color accentText;
  final Color accentContrast;
  final Color accentSoft;
  final Color accentSofter;
  final Color warn;
  final Color warnSoft;
  final Color warnText;
  final Color danger;
  final Color dangerContrast;
  final Color dangerSoft;
  final Color dangerText;
  final Color ok;
  final Color okSoft;
  final Color hero;
  final Color inverse;
  final Color inverseText;
  final Color scrim;

  static const light = EDriveColors(
    bg: Color(0xFFF1F1EE),
    surface: Color(0xFFFFFFFF),
    surface2: Color(0xFFF4F4F1),
    surface3: Color(0xFFE6E6E1),
    border: Color(0xFFE4E4E0),
    borderStrong: Color(0xFFD6D6D0),
    borderInput: Color(0xFF949490),
    text: Color(0xFF1C1D1F),
    text2: Color(0xFF3C3D40),
    textMuted: Color(0xFF5F6368),
    accent: Color(0xFF0F766E),
    accentHover: Color(0xFF0B5F58),
    accentText: Color(0xFF0B5F58),
    accentContrast: Color(0xFFFFFFFF),
    accentSoft: Color(0xFFD7EBE7),
    accentSofter: Color(0xFFEEF6F4),
    warn: Color(0xFFB45309),
    warnSoft: Color(0xFFFDF0E1),
    warnText: Color(0xFF7A3A06),
    danger: Color(0xFFB91C1C),
    dangerContrast: Color(0xFFFFFFFF),
    dangerSoft: Color(0xFFFDECEC),
    dangerText: Color(0xFF7F1D1D),
    ok: Color(0xFF15803D),
    okSoft: Color(0xFFE6F4EA),
    hero: Color(0xFF0C3B37),
    inverse: Color(0xFF1C1D1F),
    inverseText: Color(0xFFFFFFFF),
    scrim: Color(0x730E0F10), // rgb(14 15 16 / 45%)
  );

  static const dark = EDriveColors(
    bg: Color(0xFF121413),
    surface: Color(0xFF1B1D1C),
    surface2: Color(0xFF242726),
    surface3: Color(0xFF2C2F2E),
    border: Color(0xFF2F3231),
    borderStrong: Color(0xFF484C4A),
    borderInput: Color(0xFF6B706D),
    text: Color(0xFFECEDEC),
    text2: Color(0xFFCFD2D0),
    textMuted: Color(0xFFA0A6A3),
    accent: Color(0xFF0F766E),
    accentHover: Color(0xFF128278),
    accentText: Color(0xFF6FD6CA),
    accentContrast: Color(0xFFFFFFFF),
    accentSoft: Color(0xFF17403C),
    accentSofter: Color(0xFF162B29),
    warn: Color(0xFFE08A2E),
    warnSoft: Color(0xFF3A2A14),
    warnText: Color(0xFFF3C48B),
    danger: Color(0xFFEF6B6B),
    dangerContrast: Color(0xFF1C1D1F),
    dangerSoft: Color(0xFF3B1F1F),
    dangerText: Color(0xFFF5B5B5),
    ok: Color(0xFF4ADE80),
    okSoft: Color(0xFF173223),
    hero: Color(0xFF0A2F2C),
    inverse: Color(0xFFECEDEC),
    inverseText: Color(0xFF1C1D1F),
    scrim: Color(0x99000000), // rgb(0 0 0 / 60%)
  );
}
