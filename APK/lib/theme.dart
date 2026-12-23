import 'package:flutter/material.dart';

/// Colores de Lanzadera 3 en el PC (style.css): negro casi neutro, superficies
/// lisas y una sola luz, la que da el arte del juego. Lo elegido va en blanco.
class Lz {
  static const bg = Color(0xFF0B0D12);
  static const bg2 = Color(0xFF12151D);
  static const surfTop = Color(0xFF1B1F29);
  static const surfBot = Color(0xFF161A22);
  static const surfHi = Color(0xFF272C38);
  static const border = Color(0x17FFFFFF);
  static const text = Color(0xFFEEF1F8);
  static const sub = Color(0xFFA6AEBF);
  static const dim = Color(0xFF81899B);
  static const accent = Color(0xFF7C5CFF);
  static const blue = Color(0xFF4E96FF);
  static const green = Color(0xFF40D688);
  static const red = Color(0xFFFF6270);
  static const amber = Color(0xFFFFB648);
  static const teal = Color(0xFF2CCABA);
  static const disp = 'Barlow'; // títulos y cifras
}

ThemeData buildTheme([Color accent = Lz.accent]) {
  final base = ColorScheme.fromSeed(seedColor: accent, brightness: Brightness.dark);
  final cs = base.copyWith(
    primary: accent,
    surface: Lz.bg,
    onSurface: Lz.text,
    onSurfaceVariant: Lz.sub,
    surfaceContainerLowest: Lz.bg,
    surfaceContainerLow: const Color(0xFF10121B),
    surfaceContainer: Lz.surfBot,
    surfaceContainerHigh: Lz.surfTop,
    surfaceContainerHighest: Lz.surfHi,
    outline: const Color(0x33FFFFFF),
    outlineVariant: const Color(0x1FFFFFFF),
    error: Lz.red,
  );
  final shape14 = RoundedRectangleBorder(borderRadius: BorderRadius.circular(14));
  return ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,
    colorScheme: cs,
    scaffoldBackgroundColor: Colors.transparent,
    canvasColor: Lz.bg2,
    splashFactory: InkSparkle.splashFactory,
    appBarTheme: const AppBarTheme(
      backgroundColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      scrolledUnderElevation: 0,
      foregroundColor: Lz.text,
    ),
    textTheme: Typography.whiteMountainView.apply(bodyColor: Lz.text, displayColor: Lz.text).copyWith(
          titleLarge: const TextStyle(fontFamily: Lz.disp, fontSize: 24, fontWeight: FontWeight.w700, color: Lz.text),
          titleMedium: const TextStyle(fontFamily: Lz.disp, fontSize: 18, fontWeight: FontWeight.w600, color: Lz.text),
        ),
    cardTheme: CardThemeData(
      color: Lz.surfBot,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20), side: const BorderSide(color: Lz.border)),
    ),
    filledButtonTheme: FilledButtonThemeData(style: FilledButton.styleFrom(shape: shape14)),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(shape: shape14, side: const BorderSide(color: Color(0x33FFFFFF))),
    ),
    chipTheme: ChipThemeData(
      backgroundColor: Lz.surfTop,
      selectedColor: Lz.text,
      side: const BorderSide(color: Lz.border),
      shape: const StadiumBorder(),
      labelStyle: const TextStyle(color: Lz.text, fontWeight: FontWeight.w600),
      secondaryLabelStyle: const TextStyle(color: Lz.bg, fontWeight: FontWeight.w700),
    ),
    segmentedButtonTheme: SegmentedButtonThemeData(
      style: SegmentedButton.styleFrom(
        backgroundColor: Lz.surfBot,
        selectedBackgroundColor: Lz.text,
        selectedForegroundColor: Lz.bg,
        foregroundColor: Lz.sub,
        side: const BorderSide(color: Lz.border),
      ),
    ),
    sliderTheme: SliderThemeData(
      trackHeight: 6,
      activeTrackColor: accent,
      inactiveTrackColor: Lz.surfHi,
      thumbColor: Colors.white,
      overlayColor: accent.withValues(alpha: .15),
    ),
    bottomSheetTheme: const BottomSheetThemeData(
      backgroundColor: Lz.bg2,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(28))),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: Lz.surfBot,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(24), side: const BorderSide(color: Lz.border)),
    ),
    popupMenuTheme: PopupMenuThemeData(
      color: Lz.surfTop,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16), side: const BorderSide(color: Lz.border)),
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      backgroundColor: Lz.surfHi,
      contentTextStyle: const TextStyle(color: Lz.text),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: Lz.surfTop,
      hintStyle: const TextStyle(color: Lz.dim),
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(16), borderSide: const BorderSide(color: Lz.border)),
      enabledBorder:
          OutlineInputBorder(borderRadius: BorderRadius.circular(16), borderSide: const BorderSide(color: Lz.border)),
      focusedBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(16), borderSide: BorderSide(color: accent)),
    ),
    listTileTheme: const ListTileThemeData(iconColor: Lz.sub),
    dividerTheme: const DividerThemeData(color: Lz.border, space: 1),
  );
}

/// Fondo iluminado por un solo color: el del arte del juego o el acento.
class AmbientBackground extends StatelessWidget {
  final Widget child;
  final Color? accent;
  const AmbientBackground({super.key, required this.child, this.accent});

  @override
  Widget build(BuildContext context) {
    final a = accent ?? Theme.of(context).colorScheme.primary;
    return ColoredBox(
      color: Lz.bg,
      child: TweenAnimationBuilder<Color?>(
        tween: ColorTween(end: a),
        duration: const Duration(milliseconds: 900),
        child: child,
        builder: (_, c, child) => DecoratedBox(
          decoration: BoxDecoration(
            gradient: RadialGradient(
              center: const Alignment(.9, -1.1),
              radius: 1.25,
              colors: [c!.withValues(alpha: .30), c.withValues(alpha: 0)],
            ),
          ),
          child: child,
        ),
      ),
    );
  }
}

/// Tarjeta lisa con borde de 1 px.
/// Con [tint] toma el color de lo que representa (un modo, el acento…).
class Bento extends StatelessWidget {
  final Widget child;
  final VoidCallback? onTap;
  final VoidCallback? onLongPress;
  final Color? tint;
  final double tintStrength;
  final EdgeInsetsGeometry padding;
  final double radius;
  final bool selected;

  const Bento({
    super.key,
    required this.child,
    this.onTap,
    this.onLongPress,
    this.tint,
    this.tintStrength = .22,
    this.padding = const EdgeInsets.all(16),
    this.radius = 22,
    this.selected = false,
  });

  @override
  Widget build(BuildContext context) {
    final t = tint;
    final br = BorderRadius.circular(radius);
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: br,
        color: t == null ? Lz.surfBot : Color.alphaBlend(t.withValues(alpha: tintStrength), Lz.surfBot),
        border: Border.all(color: selected ? Lz.text : Lz.border, width: selected ? 2 : 1),
      ),
      child: Material(
        type: MaterialType.transparency,
        borderRadius: br,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          onLongPress: onLongPress,
          child: Padding(padding: padding, child: child),
        ),
      ),
    );
  }
}

/// Título de sección con acción opcional a la derecha.
class SectionTitle extends StatelessWidget {
  final String text;
  final Widget? trailing;
  const SectionTitle(this.text, {super.key, this.trailing});

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(4, 26, 4, 10),
        child: Row(children: [
          Expanded(
            child: Text(text,
                style: const TextStyle(fontFamily: Lz.disp, color: Lz.text, fontSize: 20, fontWeight: FontWeight.w600)),
          ),
          ?trailing,
        ]),
      );
}

/// Logo de Lanzadera (el mismo que la app del PC).
class LzLogo extends StatelessWidget {
  final double size;
  const LzLogo({super.key, this.size = 32});

  @override
  Widget build(BuildContext context) =>
      Image.asset('assets/logo.png', width: size, height: size, filterQuality: FilterQuality.medium);
}
