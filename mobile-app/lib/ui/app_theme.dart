import 'package:flutter/cupertino.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

abstract final class AppTheme {
  static const callColor = Color(0xFF34C759);
  // SF is supplied by Apple's OS. Android bundles Inter; no Apple font is embedded.
  static String get fontFamily => switch (defaultTargetPlatform) {
    TargetPlatform.iOS || TargetPlatform.macOS => '.SF Pro Text',
    _ => 'Inter',
  };
  static ThemeData light() => _build(Brightness.light);
  static ThemeData dark() => _build(Brightness.dark);

  static ThemeData _build(Brightness brightness) {
    final dark = brightness == Brightness.dark;
    final scheme =
        ColorScheme.fromSeed(
          seedColor: const Color(0xFF007AFF),
          brightness: brightness,
        ).copyWith(
          primary: dark ? const Color(0xFF0A84FF) : const Color(0xFF007AFF),
          onPrimary: Colors.white,
          surface: dark ? Colors.black : Colors.white,
          onSurface: dark ? Colors.white : Colors.black,
          onSurfaceVariant: dark
              ? const Color(0xFFA4A4AA)
              : const Color(0xFF74747C),
          surfaceContainerLow: dark ? const Color(0xFF1C1C1E) : Colors.white,
          surfaceContainerHigh: dark
              ? const Color(0xFF303033)
              : const Color(0xFFF0F0F3),
          surfaceContainerLowest: dark ? Colors.black : const Color(0xFFF2F2F7),
          outlineVariant: dark
              ? const Color(0xFF38383A)
              : const Color(0xFFC6C6C8),
          error: dark ? const Color(0xFFFF453A) : const Color(0xFFFF3B30),
        );
    final text = TextTheme(
      headlineLarge: TextStyle(
        fontFamily: fontFamily,
        fontSize: 32,
        height: 1.18,
        letterSpacing: -.9,
        fontWeight: FontWeight.w700,
      ),
      headlineMedium: TextStyle(
        fontFamily: fontFamily,
        fontSize: 28,
        height: 1.2,
        letterSpacing: -.7,
        fontWeight: FontWeight.w700,
      ),
      titleLarge: TextStyle(
        fontFamily: fontFamily,
        fontSize: 22,
        letterSpacing: -.4,
        fontWeight: FontWeight.w600,
      ),
      titleMedium: TextStyle(
        fontFamily: fontFamily,
        fontSize: 17,
        letterSpacing: -.3,
        fontWeight: FontWeight.w600,
      ),
      titleSmall: TextStyle(
        fontFamily: fontFamily,
        fontSize: 15,
        letterSpacing: -.2,
        fontWeight: FontWeight.w600,
      ),
      bodyLarge: TextStyle(
        fontFamily: fontFamily,
        fontSize: 17,
        height: 1.35,
        letterSpacing: -.35,
      ),
      bodyMedium: TextStyle(
        fontFamily: fontFamily,
        fontSize: 15,
        height: 1.35,
        letterSpacing: -.2,
      ),
      bodySmall: TextStyle(
        fontFamily: fontFamily,
        fontSize: 13,
        height: 1.35,
        letterSpacing: -.1,
      ),
      labelLarge: TextStyle(
        fontFamily: fontFamily,
        fontSize: 17,
        letterSpacing: -.3,
        fontWeight: FontWeight.w400,
      ),
      labelMedium: TextStyle(
        fontFamily: fontFamily,
        fontSize: 13,
        letterSpacing: -.1,
      ),
      labelSmall: TextStyle(
        fontFamily: fontFamily,
        fontSize: 12,
        letterSpacing: 0,
      ),
    ).apply(bodyColor: scheme.onSurface, displayColor: scheme.onSurface);
    return ThemeData(
      useMaterial3: true,
      platform: TargetPlatform.iOS,
      brightness: brightness,
      fontFamily: fontFamily,
      colorScheme: scheme,
      textTheme: text,
      scaffoldBackgroundColor: scheme.surface,
      cupertinoOverrideTheme: CupertinoThemeData(
        brightness: brightness,
        primaryColor: scheme.primary,
        textTheme: CupertinoTextThemeData(
          primaryColor: scheme.primary,
          textStyle: text.bodyLarge!,
          actionTextStyle: text.bodyLarge!.copyWith(color: scheme.primary),
          actionSmallTextStyle: text.bodyMedium!.copyWith(
            color: scheme.primary,
          ),
          navActionTextStyle: text.bodyLarge!.copyWith(color: scheme.primary),
          tabLabelTextStyle: TextStyle(
            fontFamily: fontFamily,
            fontSize: 10,
            fontWeight: FontWeight.w500,
            letterSpacing: 0,
          ),
          pickerTextStyle: text.titleLarge!,
          dateTimePickerTextStyle: text.titleLarge!,
          navTitleTextStyle: text.titleMedium!,
          navLargeTitleTextStyle: text.headlineLarge!,
        ),
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: scheme.surface,
        foregroundColor: scheme.primary,
        surfaceTintColor: Colors.transparent,
        elevation: 0,
        scrolledUnderElevation: 0,
        centerTitle: true,
        toolbarHeight: 44,
        titleTextStyle: text.titleMedium,
        iconTheme: IconThemeData(color: scheme.primary, size: 24),
      ),
      pageTransitionsTheme: const PageTransitionsTheme(
        builders: {
          TargetPlatform.android: CupertinoPageTransitionsBuilder(),
          TargetPlatform.iOS: CupertinoPageTransitionsBuilder(),
        },
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          minimumSize: const Size(44, 50),
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 14),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(12),
          ),
          textStyle: TextStyle(
            fontFamily: fontFamily,
            fontSize: 17,
            fontWeight: FontWeight.w600,
          ),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          textStyle: TextStyle(fontFamily: fontFamily, fontSize: 17),
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
        ),
      ),
      listTileTheme: ListTileThemeData(
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 2),
        titleTextStyle: text.bodyLarge,
        subtitleTextStyle: text.bodyMedium?.copyWith(
          color: scheme.onSurfaceVariant,
        ),
        minVerticalPadding: 10,
        minLeadingWidth: 30,
        horizontalTitleGap: 12,
      ),
      dividerTheme: DividerThemeData(
        color: scheme.outlineVariant.withValues(alpha: .65),
        thickness: .5,
        space: .5,
      ),
      inputDecorationTheme: const InputDecorationTheme(
        floatingLabelBehavior: FloatingLabelBehavior.always,
      ),
      splashFactory: NoSplash.splashFactory,
      popupMenuTheme: PopupMenuThemeData(
        color: scheme.surfaceContainerLow,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
        textStyle: text.bodyLarge,
        elevation: 6,
      ),
      snackBarTheme: SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        backgroundColor: scheme.onSurface,
        contentTextStyle: text.bodyMedium?.copyWith(color: scheme.surface),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
      ),
      dialogTheme: DialogThemeData(
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
        titleTextStyle: text.titleMedium,
        contentTextStyle: text.bodyMedium,
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: scheme.surfaceContainerLowest,
        modalBackgroundColor: scheme.surfaceContainerLowest,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(20)),
        ),
      ),
    );
  }
}
