import 'package:flutter/material.dart';

import 'tokens.dart';

/// Material 3 themes built from the e-drive tokens.
abstract final class EDriveTheme {
  static ThemeData get light => _build(EDriveColors.light, Brightness.light);
  static ThemeData get dark => _build(EDriveColors.dark, Brightness.dark);

  static ThemeData _build(EDriveColors c, Brightness brightness) {
    final scheme = ColorScheme(
      brightness: brightness,
      primary: c.accent,
      onPrimary: c.accentContrast,
      primaryContainer: c.accentSoft,
      onPrimaryContainer: c.accentText,
      secondary: c.accentText,
      onSecondary: c.surface,
      secondaryContainer: c.accentSofter,
      onSecondaryContainer: c.accentText,
      tertiary: c.warn,
      onTertiary: brightness == Brightness.light ? Colors.white : c.bg,
      tertiaryContainer: c.warnSoft,
      onTertiaryContainer: c.warnText,
      error: c.danger,
      onError: c.dangerContrast,
      errorContainer: c.dangerSoft,
      onErrorContainer: c.dangerText,
      surface: c.surface,
      onSurface: c.text,
      onSurfaceVariant: c.textMuted,
      surfaceContainerLowest: c.bg,
      surfaceContainerLow: c.surface2,
      surfaceContainer: c.surface2,
      surfaceContainerHigh: c.surface3,
      surfaceContainerHighest: c.surface3,
      outline: c.borderInput,
      outlineVariant: c.border,
      inverseSurface: c.inverse,
      onInverseSurface: c.inverseText,
      inversePrimary: c.accentText,
      scrim: Colors.black,
      shadow: Colors.black,
    );

    final base = ThemeData(
      useMaterial3: true,
      colorScheme: scheme,
      brightness: brightness,
      fontFamily: EDriveTokens.fontSans,
      fontFamilyFallback: EDriveTokens.fontFallback,
      scaffoldBackgroundColor: c.bg,
      visualDensity: VisualDensity.standard,
    );

    final text = base.textTheme.apply(bodyColor: c.text, displayColor: c.text);
    final display = TextStyle(
      fontFamily: EDriveTokens.fontDisplay,
      fontFamilyFallback: EDriveTokens.fontFallback,
    );

    return base.copyWith(
      textTheme: text.copyWith(
        headlineMedium: text.headlineMedium?.merge(display),
        headlineSmall: text.headlineSmall?.merge(display),
        titleLarge: text.titleLarge?.merge(display),
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: c.bg,
        foregroundColor: c.text,
        elevation: 0,
        scrolledUnderElevation: 0,
      ),
      cardTheme: CardThemeData(
        color: c.surface,
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(EDriveTokens.radiusLg),
          side: BorderSide(color: c.border),
        ),
      ),
      // The accent itself is too dark for text on the dark surfaces.
      tabBarTheme: TabBarThemeData(
        labelColor: c.accentText,
        unselectedLabelColor: c.textMuted,
        indicatorColor: c.accentText,
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: c.surface,
        surfaceTintColor: Colors.transparent,
        indicatorColor: c.accentSoft,
        iconTheme: WidgetStateProperty.resolveWith(
          (s) => IconThemeData(
            color: s.contains(WidgetState.selected)
                ? c.accentText
                : c.textMuted,
          ),
        ),
        labelTextStyle: WidgetStateProperty.resolveWith(
          (s) => TextStyle(
            fontSize: 12,
            fontWeight: s.contains(WidgetState.selected)
                ? FontWeight.w600
                : FontWeight.w500,
            color: s.contains(WidgetState.selected)
                ? c.accentText
                : c.textMuted,
          ),
        ),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: c.accent,
          foregroundColor: c.accentContrast,
          minimumSize: const Size(64, 48),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(EDriveTokens.radiusInput),
          ),
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: c.text,
          minimumSize: const Size(64, 48),
          side: BorderSide(color: c.borderStrong),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(EDriveTokens.radiusInput),
          ),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: c.accentText,
          minimumSize: const Size(48, 48),
        ),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: c.surface,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(EDriveTokens.radiusInput),
          borderSide: BorderSide(color: c.borderInput),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(EDriveTokens.radiusInput),
          borderSide: BorderSide(color: c.borderInput),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(EDriveTokens.radiusInput),
          borderSide: BorderSide(color: c.accent, width: 2),
        ),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: c.surface,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(EDriveTokens.radiusXl),
        ),
      ),
      dividerTheme: DividerThemeData(color: c.border, space: 1),
    );
  }
}
