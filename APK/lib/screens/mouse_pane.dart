import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../api.dart';
import '../theme.dart';
import 'home_screen.dart';

/// Panel táctil como el de un portátil, con botones de ratón y teclado en directo.
///
/// Gestos: 1 dedo mueve · toque = clic · toque con 2 dedos = clic derecho ·
/// 2 dedos arrastrando = desplazar · doble toque y deslizar = arrastrar ·
/// mantener quieto = clic derecho.
class MousePane extends StatefulWidget {
  final HomeScreenState home;
  final bool fullscreen;
  const MousePane({super.key, required this.home, this.fullscreen = false});

  @override
  State<MousePane> createState() => _MousePaneState();
}

enum _Mode { idle, move, scroll, drag }

class _MoveRec {
  final double dx, dy, scroll;
  const _MoveRec(this.dx, this.dy, this.scroll);
}

class _Ripple {
  final Offset pos;
  final Color color;
  final Duration start;
  _Ripple(this.pos, this.color, this.start);
}

class _TrailPoint {
  final Offset pos;
  final Duration t;
  _TrailPoint(this.pos, this.t);
}

class _MousePaneState extends State<MousePane> with SingleTickerProviderStateMixin {
  static const _tapMaxMove = 10.0;
  static const _tapMaxTime = Duration(milliseconds: 260);
  static const _doubleTapGap = Duration(milliseconds: 320);
  static const _longPress = Duration(milliseconds: 550);

  LanzaderaApi get api => widget.home.api;

  // Envío: el movimiento se acumula y sale a ritmo fijo, con varios envíos a la
  // vez (son desplazamientos relativos: da igual en qué orden lleguen). Los
  // clics van en una cola ordenada: lo movido antes de un clic sale antes que él.
  static const _sendEvery = Duration(milliseconds: 11);
  static const _maxInFlight = 3;
  double _dx = 0, _dy = 0, _scroll = 0;
  final List<Object> _queue = []; // _MoveRec o String (clic), en orden
  int _inFlight = 0;
  bool _ordered = false; // hay un envío de la cola en curso
  Timer? _sendTimer;

  // Aceleración: velocidad del dedo (px/ms) suavizada.
  double _vel = 0;
  Duration? _lastMoveAt;

  // Gestos
  final Map<int, Offset> _pointers = {};
  _Mode _mode = _Mode.idle;
  Offset _downPos = Offset.zero;
  Duration _downAt = Duration.zero;
  double _travel = 0;
  int _maxPointers = 0;
  Offset? _lastTapPos;
  Duration _lastTapAt = Duration.zero;
  bool _dragArmed = false;
  bool _longPressed = false;
  Timer? _longTimer;
  Offset? _twoFingerLast;

  // Dibujo
  late final Ticker _ticker;
  final _repaint = ValueNotifier<int>(0);
  final List<_Ripple> _ripples = [];
  final List<_TrailPoint> _trail = [];
  Duration _now = Duration.zero;
  final Stopwatch _clock = Stopwatch()..start();

  // Ajustes
  double _speed = 1.0;
  bool _leftHeld = false;
  bool _rightHeld = false;

  // Teclado
  bool _keyboard = false;
  final _kbCtrl = TextEditingController();
  final _kbFocus = FocusNode();
  String _kbSent = '';
  Future<void> _kbChain = Future.value();

  @override
  void initState() {
    super.initState();
    _ticker = createTicker(_onTick);
    SharedPreferences.getInstance().then((p) {
      if (mounted) setState(() => _speed = p.getDouble('mouseSpeed') ?? 1.0);
    });
  }

  @override
  void dispose() {
    _ticker.dispose();
    _longTimer?.cancel();
    _sendTimer?.cancel();
    _kbCtrl.dispose();
    _kbFocus.dispose();
    _repaint.dispose();
    if (_mode == _Mode.drag || _leftHeld) api.mouse(click: 'up').catchError((_) {});
    super.dispose();
  }

  Duration get _t => _clock.elapsed;

  void _onTick(Duration _) {
    _now = _t;
    _ripples.removeWhere((r) => _now - r.start > const Duration(milliseconds: 450));
    _trail.removeWhere((p) => _now - p.t > const Duration(milliseconds: 260));
    _repaint.value++;
    if (_ripples.isEmpty && _trail.isEmpty && _pointers.isEmpty) _ticker.stop();
  }

  void _animate() {
    if (!_ticker.isActive) _ticker.start();
  }

  // --- Envío ---------------------------------------------------------------

  /// Movimiento del dedo → movimiento del puntero, con aceleración suave:
  /// despacio es preciso (×1,2) y rápido llega lejos (hasta ×4), sin saltos
  /// porque la velocidad se mide por tiempo y se promedia.
  void _move(Offset delta, Duration at) {
    final last = _lastMoveAt;
    _lastMoveAt = at;
    final ms = last == null ? 8.0 : ((at - last).inMicroseconds / 1000).clamp(4.0, 40.0);
    _vel = _vel * .65 + (delta.distance / ms) * .35;
    final t = ((_vel - .08) / 1.8).clamp(0.0, 1.0);
    final k = _speed * (1.2 + 2.8 * t * t * (3 - 2 * t)); // curva en S
    _dx += delta.dx * k;
    _dy += delta.dy * k;
    _kick();
  }

  void _click(String c) {
    final mv = _takeMove();
    if (mv != null) _queue.add(mv);
    _queue.add(c);
    _kick();
  }

  /// Saca del acumulador la parte entera del movimiento (el resto se guarda).
  _MoveRec? _takeMove() {
    final dx = _dx.truncateToDouble(), dy = _dy.truncateToDouble(), sc = _scroll.truncateToDouble();
    if (dx == 0 && dy == 0 && sc == 0) return null;
    _dx -= dx;
    _dy -= dy;
    _scroll -= sc;
    return _MoveRec(dx, dy, sc);
  }

  void _kick() {
    _sendTimer ??= Timer.periodic(_sendEvery, (_) => _flush());
    _flush();
  }

  void _flush() {
    // Primero la cola ordenada (clics y lo movido antes de ellos), de uno en uno.
    if (_queue.isNotEmpty) {
      if (_ordered || _inFlight > 0) return;
      final op = _queue.removeAt(0);
      _ordered = true;
      final f = op is _MoveRec ? api.mouse(dx: op.dx, dy: op.dy, scroll: op.scroll) : api.mouse(click: op as String);
      f.catchError((_) {}).whenComplete(() {
        _ordered = false;
        _flush();
      });
      return;
    }
    if (_ordered) return;
    if (_inFlight < _maxInFlight) {
      final mv = _takeMove();
      if (mv != null) {
        _inFlight++;
        api.mouse(dx: mv.dx, dy: mv.dy, scroll: mv.scroll).catchError((_) {}).whenComplete(() {
          _inFlight--;
          _flush();
        });
        return;
      }
    }
    // Nada pendiente: se para el temporizador.
    if (_inFlight == 0 && _sendTimer != null && _dx.abs() < 1 && _dy.abs() < 1 && _scroll.abs() < 1) {
      _sendTimer!.cancel();
      _sendTimer = null;
    }
  }

  // --- Gestos --------------------------------------------------------------

  void _ripple(Offset p, Color c) {
    _ripples.add(_Ripple(p, c, _t));
    _animate();
  }

  void _onDown(PointerDownEvent e) {
    _pointers[e.pointer] = e.localPosition;
    _maxPointers = math.max(_maxPointers, _pointers.length);
    _animate();
    if (_pointers.length == 1) {
      _lastMoveAt = null;
      _vel = 0;
      _downPos = e.localPosition;
      _downAt = _t;
      _travel = 0;
      _longPressed = false;
      // Segundo toque justo después de uno: si se desliza, arrastra.
      _dragArmed = _lastTapPos != null &&
          _t - _lastTapAt < _doubleTapGap &&
          (_lastTapPos! - e.localPosition).distance < 60;
      _mode = _Mode.idle;
      _longTimer?.cancel();
      _longTimer = Timer(_longPress, () {
        if (_pointers.length == 1 && _travel < _tapMaxMove && _mode == _Mode.idle && !_dragArmed) {
          _longPressed = true;
          HapticFeedback.heavyImpact();
          _click('right');
          _ripple(_downPos, Colors.orangeAccent);
          setState(() {});
        }
      });
    } else if (_pointers.length == 2) {
      _longTimer?.cancel();
      _twoFingerLast = _centroid();
    }
    setState(() {});
  }

  Offset _centroid() {
    var s = Offset.zero;
    for (final p in _pointers.values) {
      s += p;
    }
    return s / _pointers.length.toDouble();
  }

  void _onMove(PointerMoveEvent e) {
    if (!_pointers.containsKey(e.pointer)) return;
    _pointers[e.pointer] = e.localPosition;
    if (_pointers.length >= 2) {
      final c = _centroid();
      final d = c - (_twoFingerLast ?? c);
      _twoFingerLast = c;
      _travel += d.distance;
      if (_travel > _tapMaxMove) {
        if (_mode != _Mode.scroll) HapticFeedback.selectionClick();
        _setMode(_Mode.scroll);
        _scroll += -d.dy * 5 * _speed;
        _kick();
      }
      return;
    }
    _travel += e.delta.distance;
    if (_travel <= _tapMaxMove && _mode == _Mode.idle) return;
    if (_longPressed) return;
    if (_mode == _Mode.idle) {
      _longTimer?.cancel();
      if (_dragArmed) {
        HapticFeedback.mediumImpact();
        _click('down');
        _setMode(_Mode.drag);
      } else {
        _setMode(_Mode.move);
      }
    }
    _trail.add(_TrailPoint(e.localPosition, _t));
    _animate();
    _move(e.delta, e.timeStamp);
  }

  void _onUp(PointerEvent e) {
    _pointers.remove(e.pointer);
    if (_pointers.isNotEmpty) {
      _twoFingerLast = _centroid();
      return;
    }
    _longTimer?.cancel();
    final quick = _t - _downAt < _tapMaxTime && _travel < _tapMaxMove;
    if (_mode == _Mode.drag) {
      _click('up');
    } else if (!_longPressed && quick && e is PointerUpEvent) {
      if (_maxPointers >= 2) {
        HapticFeedback.mediumImpact();
        _click('right');
        _ripple(_downPos, Colors.orangeAccent);
      } else {
        HapticFeedback.lightImpact();
        _click('left');
        _ripple(e.localPosition, Theme.of(context).colorScheme.primary);
        _lastTapPos = e.localPosition;
        _lastTapAt = _t;
      }
    }
    if (!quick || _maxPointers >= 2) _lastTapPos = null;
    _maxPointers = 0;
    _dragArmed = false;
    _setMode(_Mode.idle);
  }

  void _setMode(_Mode m) {
    if (_mode != m) setState(() => _mode = m);
  }

  // --- Teclado en directo -----------------------------------------------------

  void _toggleKeyboard() {
    setState(() => _keyboard = !_keyboard);
    if (_keyboard) {
      _kbCtrl.clear();
      _kbSent = '';
      Future.delayed(const Duration(milliseconds: 50), () => _kbFocus.requestFocus());
    } else {
      _kbFocus.unfocus();
    }
  }

  void _send(Future<void> Function() f) {
    _kbChain = _kbChain.then((_) => f()).catchError((_) {});
  }

  /// Manda solo lo que ha cambiado: letras nuevas o borrados (también autocorrecciones).
  void _onKbChanged(String now) {
    final old = _kbSent;
    var i = 0;
    while (i < old.length && i < now.length && old[i] == now[i]) {
      i++;
    }
    final del = old.length - i;
    final add = now.substring(i);
    for (var k = 0; k < del; k++) {
      _send(() => api.action('key', 'back'));
    }
    if (add.isNotEmpty) _send(() => api.text(add));
    _kbSent = now;
    if (now.length > 300) {
      _kbCtrl.clear();
      _kbSent = '';
    }
  }

  void _key(String k) {
    HapticFeedback.selectionClick();
    _send(() => api.action('key', k));
  }

  // --- Ajustes ---------------------------------------------------------------

  void _settings() {
    showModalBottomSheet(
      context: context,
      showDragHandle: true,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(24, 0, 24, 24),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text('Velocidad del puntero', style: Theme.of(c).textTheme.titleMedium),
              Row(children: [
                const Icon(Icons.slow_motion_video),
                Expanded(
                  child: Slider(
                    value: _speed,
                    min: .4,
                    max: 2.5,
                    divisions: 21,
                    label: '${(_speed * 100).round()} %',
                    onChanged: (v) {
                      set(() {});
                      setState(() => _speed = v);
                    },
                    onChangeEnd: (v) => SharedPreferences.getInstance().then((p) => p.setDouble('mouseSpeed', v)),
                  ),
                ),
                const Icon(Icons.speed),
              ]),
              const SizedBox(height: 8),
              const _GestureHelp(),
            ]),
          ),
        ),
      ),
    );
  }

  void _openFullscreen() {
    Navigator.of(context).push(MaterialPageRoute(
      builder: (_) => Theme(
        data: Theme.of(context),
        child: AmbientBackground(child: Scaffold(body: SafeArea(child: MousePane(home: widget.home, fullscreen: true)))),
      ),
    ));
  }

  // --- Interfaz --------------------------------------------------------------

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    return Padding(
      padding: EdgeInsets.fromLTRB(12, widget.fullscreen ? 8 : 0, 12, 12),
      child: Column(children: [
        _toolbar(cs),
        const SizedBox(height: 8),
        Expanded(child: _pad(cs)),
        _mouseButtons(cs),
        if (_keyboard) ...[const SizedBox(height: 10), _keyboardBar(cs)],
      ]),
    );
  }

  Widget _toolbar(ColorScheme cs) {
    return Row(children: [
      IconButton.filledTonal(
        tooltip: 'Velocidad y ayuda',
        onPressed: _settings,
        icon: const Icon(Icons.tune),
      ),
      const SizedBox(width: 8),
      IconButton.filledTonal(
        tooltip: 'Teclado',
        isSelected: _keyboard,
        onPressed: _toggleKeyboard,
        icon: const Icon(Icons.keyboard_outlined),
        selectedIcon: const Icon(Icons.keyboard_hide),
      ),
      const Spacer(),
      if (widget.fullscreen)
        IconButton.filledTonal(
          tooltip: 'Salir de pantalla completa',
          onPressed: () => Navigator.of(context).pop(),
          icon: const Icon(Icons.fullscreen_exit),
        )
      else
        IconButton.filledTonal(
          tooltip: 'Pantalla completa',
          onPressed: _openFullscreen,
          icon: const Icon(Icons.fullscreen),
        ),
    ]);
  }

  Widget _pad(ColorScheme cs) {
    final (label, icon) = switch (_mode) {
      _Mode.move => ('Moviendo', Icons.near_me),
      _Mode.scroll => ('Desplazando', Icons.swap_vert),
      _Mode.drag => ('Arrastrando', Icons.pan_tool),
      _Mode.idle => _longPressed ? ('Clic derecho', Icons.ads_click) : ('', Icons.touch_app),
    };
    final active = _mode != _Mode.idle;
    return ClipRRect(
      borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
      child: Listener(
        behavior: HitTestBehavior.opaque,
        onPointerDown: _onDown,
        onPointerMove: _onMove,
        onPointerUp: _onUp,
        onPointerCancel: _onUp,
        child: Stack(fit: StackFit.expand, children: [
          AnimatedContainer(
            duration: const Duration(milliseconds: 180),
            decoration: BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [
                  Color.alphaBlend(cs.primary.withValues(alpha: active ? .16 : .08), cs.surfaceContainerHigh),
                  cs.surfaceContainer,
                ],
              ),
              border: Border.all(color: active ? cs.primary.withValues(alpha: .7) : cs.outlineVariant, width: 1.5),
              borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
            ),
          ),
          CustomPaint(
            painter: _PadPainter(
              repaint: _repaint,
              pointers: _pointers,
              ripples: _ripples,
              trail: _trail,
              now: () => _t,
              accent: cs.primary,
              grid: cs.onSurface.withValues(alpha: .06),
              mode: _mode,
            ),
          ),
          // Indicador de lo que está pasando
          Positioned(
            top: 12,
            left: 0,
            right: 0,
            child: Center(
              child: AnimatedOpacity(
                opacity: label.isEmpty ? 0 : 1,
                duration: const Duration(milliseconds: 150),
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
                  decoration: BoxDecoration(color: cs.primary, borderRadius: BorderRadius.circular(20)),
                  child: Row(mainAxisSize: MainAxisSize.min, children: [
                    Icon(icon, size: 16, color: cs.onPrimary),
                    const SizedBox(width: 6),
                    Text(label, style: TextStyle(color: cs.onPrimary, fontWeight: FontWeight.w600)),
                  ]),
                ),
              ),
            ),
          ),
          // Ayuda discreta cuando no se toca
          if (_pointers.isEmpty && !active)
            IgnorePointer(
              child: Center(
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  Icon(Icons.touch_app_outlined, size: 44, color: cs.onSurfaceVariant.withValues(alpha: .35)),
                  const SizedBox(height: 10),
                  Text(
                    'Desliza para mover\nToca = clic  ·  2 dedos = clic derecho\nArrastra con 2 dedos para desplazar',
                    textAlign: TextAlign.center,
                    style: TextStyle(color: cs.onSurfaceVariant.withValues(alpha: .55), height: 1.5),
                  ),
                ]),
              ),
            ),
        ]),
      ),
    );
  }

  /// Botones como los de un ratón: izquierdo (se puede mantener), rueda y derecho.
  Widget _mouseButtons(ColorScheme cs) {
    Widget button({required bool left}) {
      final held = left ? _leftHeld : _rightHeld;
      return Expanded(
        child: Listener(
          onPointerDown: (_) {
            HapticFeedback.lightImpact();
            setState(() => left ? _leftHeld = true : _rightHeld = true);
            if (left) _click('down');
          },
          onPointerUp: (_) {
            setState(() => left ? _leftHeld = false : _rightHeld = false);
            _click(left ? 'up' : 'right');
          },
          onPointerCancel: (_) {
            setState(() => left ? _leftHeld = false : _rightHeld = false);
            if (left) _click('up');
          },
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 70),
            height: 64,
            decoration: BoxDecoration(
              color: held ? cs.primary.withValues(alpha: .55) : cs.surfaceContainerHighest,
              borderRadius: BorderRadius.only(
                bottomLeft: Radius.circular(left ? 24 : 0),
                bottomRight: Radius.circular(left ? 0 : 24),
              ),
            ),
            alignment: Alignment.center,
            child: Text(left ? 'Izquierdo' : 'Derecho',
                style: TextStyle(color: held ? cs.onPrimary : cs.onSurfaceVariant, fontWeight: FontWeight.w600)),
          ),
        ),
      );
    }

    return Row(children: [
      button(left: true),
      const SizedBox(width: 2),
      // Rueda: deslizar arriba/abajo
      GestureDetector(
        onVerticalDragStart: (_) => HapticFeedback.selectionClick(),
        onVerticalDragUpdate: (d) {
          _scroll += -d.delta.dy * 6;
          _kick();
        },
        onTap: () => _click('middle'),
        child: Container(
          width: 56,
          height: 64,
          color: cs.surfaceContainerHighest,
          child: Center(
            child: Container(
              width: 16,
              height: 40,
              decoration: BoxDecoration(
                color: cs.surfaceContainerLow,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: cs.outline),
              ),
              child: Column(mainAxisAlignment: MainAxisAlignment.spaceEvenly, children: [
                for (var i = 0; i < 4; i++) Container(width: 8, height: 2, color: cs.outline),
              ]),
            ),
          ),
        ),
      ),
      const SizedBox(width: 2),
      button(left: false),
    ]);
  }

  Widget _keyboardBar(ColorScheme cs) {
    const keys = [
      ('esc', 'Esc'),
      ('tab', 'Tab'),
      ('left', '←'),
      ('up', '↑'),
      ('down', '↓'),
      ('right', '→'),
      ('back', '⌫'),
      ('enter', 'Intro'),
    ];
    return Column(children: [
      SizedBox(
        height: 40,
        child: ListView(scrollDirection: Axis.horizontal, children: [
          for (final k in keys)
            Padding(
              padding: const EdgeInsets.only(right: 6),
              child: ActionChip(label: Text(k.$2), onPressed: () => _key(k.$1)),
            ),
        ]),
      ),
      const SizedBox(height: 8),
      TextField(
        controller: _kbCtrl,
        focusNode: _kbFocus,
        autocorrect: false,
        enableSuggestions: false,
        textInputAction: TextInputAction.send,
        onChanged: _onKbChanged,
        onSubmitted: (_) {
          _key('enter');
          _kbCtrl.clear();
          _kbSent = '';
          _kbFocus.requestFocus();
        },
        decoration: InputDecoration(
          hintText: 'Lo que escribas aparece en el PC al momento',
          prefixIcon: const Icon(Icons.keyboard),
          filled: true,
          isDense: true,
          border: OutlineInputBorder(borderRadius: BorderRadius.circular(28), borderSide: BorderSide.none),
        ),
      ),
    ]);
  }
}

class _PadPainter extends CustomPainter {
  final Map<int, Offset> pointers;
  final List<_Ripple> ripples;
  final List<_TrailPoint> trail;
  final Duration Function() now;
  final Color accent, grid;
  final _Mode mode;

  _PadPainter({
    required Listenable repaint,
    required this.pointers,
    required this.ripples,
    required this.trail,
    required this.now,
    required this.accent,
    required this.grid,
    required this.mode,
  }) : super(repaint: repaint);

  @override
  void paint(Canvas canvas, Size size) {
    // Rejilla de puntos, como la superficie de un panel táctil
    final dot = Paint()..color = grid;
    for (var x = 14.0; x < size.width; x += 22) {
      for (var y = 14.0; y < size.height; y += 22) {
        canvas.drawCircle(Offset(x, y), 1.4, dot);
      }
    }
    final t = now();

    // Estela del dedo
    for (var i = 1; i < trail.length; i++) {
      final age = (t - trail[i].t).inMilliseconds / 260;
      final a = (1 - age).clamp(0.0, 1.0);
      canvas.drawLine(
        trail[i - 1].pos,
        trail[i].pos,
        Paint()
          ..color = accent.withValues(alpha: a * .7)
          ..strokeWidth = 2 + 8 * a
          ..strokeCap = StrokeCap.round,
      );
    }

    // Ondas de los clics
    for (final r in ripples) {
      final p = ((t - r.start).inMilliseconds / 450).clamp(0.0, 1.0);
      final e = Curves.easeOut.transform(p);
      canvas.drawCircle(r.pos, 18 + 50 * e, Paint()..color = r.color.withValues(alpha: .25 * (1 - p)));
      canvas.drawCircle(
        r.pos,
        18 + 50 * e,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 3
          ..color = r.color.withValues(alpha: 1 - p),
      );
    }

    // Dedos
    for (final p in pointers.values) {
      canvas.drawCircle(
          p, 34, Paint()..shader = RadialGradient(colors: [accent.withValues(alpha: .45), accent.withValues(alpha: 0)])
              .createShader(Rect.fromCircle(center: p, radius: 34)));
      canvas.drawCircle(p, 12, Paint()..color = mode == _Mode.drag ? Colors.amber : accent);
    }
  }

  @override
  bool shouldRepaint(_PadPainter old) => true;
}

class _GestureHelp extends StatelessWidget {
  const _GestureHelp();

  @override
  Widget build(BuildContext context) {
    const rows = [
      (Icons.near_me, 'Deslizar 1 dedo', 'Mover el puntero'),
      (Icons.touch_app, 'Tocar', 'Clic'),
      (Icons.back_hand, 'Tocar con 2 dedos o mantener', 'Clic derecho'),
      (Icons.swap_vert, 'Deslizar 2 dedos', 'Desplazar la página'),
      (Icons.pan_tool, 'Doble toque y deslizar', 'Arrastrar (o mantener «Izquierdo»)'),
    ];
    return Column(children: [
      for (final r in rows)
        ListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          leading: Icon(r.$1),
          title: Text(r.$2),
          trailing: Text(r.$3, style: TextStyle(color: Theme.of(context).colorScheme.onSurfaceVariant)),
        ),
    ]);
  }
}
