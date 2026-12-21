import 'package:material_ui/material_ui.dart';

/// Palette taken from the PWA (`web/static/index.html`): dark gray base
/// aligned with the Discord dark theme, with a green accent.
abstract final class NoticordColors {
  static const bg = Color(0xFF313338);
  static const sidebar = Color(0xFF2B2D31);
  static const surface = Color(0xFF383A40);
  static const surfaceAlt = Color(0xFF2E3035);
  static const fg = Color(0xFFDBDEE1);
  static const muted = Color(0xFF949BA4);
  static const accent = Color(0xFF3BA55D);
  static const accentHover = Color(0xFF2F9153);
  static const accentSoft = Color(0xFF26332B);
  static const danger = Color(0xFFF23F43);
  static const dangerSoft = Color(0xFF3D2427);
  static const ok = Color(0xFF23A55A);
  static const line = Color(0xFF3F4147);
  static const lineStrong = Color(0xFF4E5058);
  static const tooltip = Color(0xFF111214);
}

const _fontFallback = <String>[
  'Noto Sans CJK JP',
  'Hiragino Sans',
  'Yu Gothic UI',
];

ThemeData buildNoticordTheme() {
  final base = ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,
    fontFamilyFallback: _fontFallback,
    scaffoldBackgroundColor: NoticordColors.bg,
    colorScheme: const ColorScheme.dark(
      primary: NoticordColors.accent,
      onPrimary: Colors.white,
      secondary: NoticordColors.accent,
      onSecondary: Colors.white,
      surface: NoticordColors.surface,
      onSurface: NoticordColors.fg,
      error: NoticordColors.danger,
      onError: Colors.white,
    ),
    dividerColor: NoticordColors.line,
  );

  const textTheme = TextTheme(
    bodyLarge: TextStyle(fontSize: 16, height: 1.65, color: NoticordColors.fg),
    bodyMedium: TextStyle(fontSize: 16, height: 1.6, color: NoticordColors.fg),
    bodySmall: TextStyle(fontSize: 14, height: 1.5, color: NoticordColors.muted),
    titleLarge: TextStyle(fontSize: 24, fontWeight: FontWeight.w700, color: NoticordColors.fg),
    titleMedium: TextStyle(fontSize: 16, fontWeight: FontWeight.w700, color: NoticordColors.fg),
    titleSmall: TextStyle(fontSize: 14, fontWeight: FontWeight.w700, color: NoticordColors.muted),
    labelLarge: TextStyle(fontSize: 16, fontWeight: FontWeight.w600, color: NoticordColors.fg),
  );

  return base.copyWith(
    textTheme: textTheme.apply(fontFamilyFallback: _fontFallback),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: NoticordColors.surface,
      isDense: true,
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 14),
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(8),
        borderSide: const BorderSide(color: NoticordColors.lineStrong),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(8),
        borderSide: const BorderSide(color: NoticordColors.lineStrong),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(8),
        borderSide: const BorderSide(color: NoticordColors.accent, width: 2),
      ),
      labelStyle: const TextStyle(color: NoticordColors.muted, fontSize: 14),
      hintStyle: const TextStyle(color: NoticordColors.muted, fontSize: 16),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: NoticordColors.accent,
        foregroundColor: Colors.white,
        disabledBackgroundColor: NoticordColors.lineStrong,
        disabledForegroundColor: NoticordColors.muted,
        minimumSize: const Size(0, 44),
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
        textStyle: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: NoticordColors.fg,
        backgroundColor: NoticordColors.surface,
        side: const BorderSide(color: NoticordColors.lineStrong),
        minimumSize: const Size(0, 44),
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
        textStyle: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
      ),
    ),
    snackBarTheme: const SnackBarThemeData(
      backgroundColor: NoticordColors.surface,
      contentTextStyle: TextStyle(color: NoticordColors.fg, fontSize: 14),
      behavior: SnackBarBehavior.floating,
    ),
    tooltipTheme: const TooltipThemeData(
      textStyle: TextStyle(color: Colors.white, fontSize: 13),
      decoration: BoxDecoration(color: NoticordColors.tooltip),
    ),
  );
}
