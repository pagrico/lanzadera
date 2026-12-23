import 'package:flutter/material.dart';

/// Colores del «centro de control nocturno», los mismos que el menú rápido del PC
/// (qmenu_design.go): negro azulado, luz ambiental violeta y azul, superficies en capas.
class Lz {
  static const bg = Color(0xFF07080F);
  static const bg2 = Color(0xFF0B0D17);
  static const surfTop = Color(0xFF1B1E2C);
  static const surfBot = Color(0xFF11131D);
  static const surfHi = Color(0xFF232738);
  static const border = Color(0x14FFFFFF);
  static const text = Color(0xFFEEF1F8);
  static const sub = Color(0xFFA0A8BE);
  static const dim = Color(0xFF70788E);
  static const accent = Color(0xFF7C5CFF);
  static const blue = Color(0xFF4E96FF);
  static const green = Color(0xFF40D688);
  static const red = Color(0xFFFF6270);
  static const amber = Color(0xFFFFB648);
  static const teal = Color(0xFF2CCABA);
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
          titleLarge: const TextStyle(fontSize: 22, fontWeight: FontWeight.w700, letterSpacing: -.2, color: Lz.text),
          titleMedium: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700, color: Lz.text),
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
      selectedColor: accent.withValues(alpha: .28),
      side: const BorderSide(color: Lz.border),
      shape: const StadiumBorder(),
      labelStyle: const TextStyle(color: Lz.text, fontWeight: FontWeight.w600),
    ),
    segmentedButtonTheme: SegmentedButtonThemeData(
      style: SegmentedButton.styleFrom(
        backgroundColor: Lz.surfBot,
        selectedBackgroundColor: accent.withValues(alpha: .3),
        selectedForegroundColor: Lz.text,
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

/// Fondo con luz ambiental violeta (arriba) y azul (abajo).
class AmbientBackground extends StatelessWidget {
  final Widget child;
  final Color? accent;
  const AmbientBackground({super.key, required this.child, this.accent});

  @override
  Widget build(BuildContext context) {
    final a = accent ?? Theme.of(context).colorScheme.primary;
    return DecoratedBox(
      decoration: const BoxDecoration(color: Lz.bg),
      child: Stack(fit: StackFit.expand, children: [
        Positioned.fill(
          child: DecoratedBox(
            decoration: BoxDecoration(
              gradient: RadialGradient(
                center: const Alignment(-.9, -1.05),
                radius: 1.1,
                colors: [a.withValues(alpha: .28), a.withValues(alpha: 0)],
              ),
            ),
          ),
        ),
        Positioned.fill(
          child: DecoratedBox(
            decoration: BoxDecoration(
              gradient: RadialGradient(
                center: const Alignment(1.1, .9),
                radius: 1.0,
                colors: [Lz.blue.withValues(alpha: .14), Lz.blue.withValues(alpha: 0)],
              ),
            ),
          ),
        ),
        child,
      ]),
    );
  }
}

/// Tarjeta en capas (degradado sutil, borde de 1 px) como las del menú rápido del PC.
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
    final top = t == null ? Lz.surfTop : Color.alphaBlend(t.withValues(alpha: tintStrength), Lz.surfTop);
    final bot = t == null ? Lz.surfBot : Color.alphaBlend(t.withValues(alpha: tintStrength * .45), Lz.surfBot);
    final br = BorderRadius.circular(radius);
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: br,
        gradient: LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: [top, bot]),
        border: Border.all(color: selected && t != null ? t : Lz.border, width: selected ? 1.6 : 1),
        boxShadow: selected && t != null
            ? [BoxShadow(color: t.withValues(alpha: .35), blurRadius: 22, spreadRadius: -6)]
            : const [BoxShadow(color: Color(0x66000000), blurRadius: 18, offset: Offset(0, 8), spreadRadius: -8)],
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
        padding: const EdgeInsets.fromLTRB(4, 22, 4, 10),
        child: Row(children: [
          Text(text.toUpperCase(),
              style: const TextStyle(color: Lz.sub, fontSize: 12.5, fontWeight: FontWeight.w800, letterSpacing: 1.4)),
          const Spacer(),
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
