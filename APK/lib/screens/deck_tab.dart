import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../deck.dart';
import '../models.dart';
import '../shortcuts.dart';
import '../theme.dart';
import 'dashboard_tab.dart';
import 'deck_editor.dart';
import 'home_screen.dart';
import 'library_tab.dart';

/// El Deck: el móvil convertido en una botonera para el PC.
class DeckTab extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  final bool fullscreen;
  final int page;
  const DeckTab({super.key, required this.home, required this.state, this.fullscreen = false, this.page = 0});

  @override
  State<DeckTab> createState() => _DeckTabState();
}

class _DeckTabState extends State<DeckTab> {
  late final _pages = PageController(initialPage: widget.page);
  late int _page = widget.page;
  bool _edit = false;
  Set<String> _playing = {};

  HomeScreenState get home => widget.home;
  Deck? get deck => home.deck;

  @override
  void initState() {
    super.initState();
    home.live.addListener(_onLive);
    if (widget.fullscreen) {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
      LzNative.keepAwake(true);
    }
  }

  @override
  void dispose() {
    home.live.removeListener(_onLive);
    if (widget.fullscreen) {
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
      LzNative.keepAwake(false);
    }
    _pages.dispose();
    super.dispose();
  }

  /// Al abrir un juego que tiene página propia, el Deck salta a ella.
  void _onLive() {
    final now = {...?home.live.value?.playing.keys};
    final opened = now.difference(_playing);
    _playing = now;
    final d = deck;
    if (opened.isEmpty || d == null || _edit) return;
    final i = d.pages.indexWhere((p) => opened.contains(p.game));
    if (i >= 0) _goTo(i);
  }

  void _goTo(int i) {
    if (!_pages.hasClients) return;
    _pages.animateToPage(i, duration: const Duration(milliseconds: 320), curve: Curves.easeOutCubic);
  }

  Future<void> _editKey(int page, int slot) async {
    final keys = deck!.pages[page].keys;
    final res = await Navigator.of(context).push<DeckEdit>(MaterialPageRoute(
        fullscreenDialog: true,
        builder: (_) => DeckKeyEditor(home: home, state: widget.state, original: keys[slot])));
    if (res == null) return;
    setState(() => keys[slot] = res.key);
    home.saveDeck();
  }

  void _swap(int page, int from, int to) {
    if (from == to) return;
    final keys = deck!.pages[page].keys;
    HapticFeedback.mediumImpact();
    setState(() {
      final a = keys[from];
      keys[from] = keys[to];
      keys[to] = a;
    });
    home.saveDeck();
  }

  void _addPage() {
    setState(() => deck!.pages.add(DeckPage('Página ${deck!.pages.length + 1}')));
    home.saveDeck();
    WidgetsBinding.instance.addPostFrameCallback((_) => _goTo(deck!.pages.length - 1));
  }

  Future<void> _pageSettings() async {
    final p = deck!.pages[_page];
    final name = TextEditingController(text: p.name);
    var game = p.game;
    final res = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => Padding(
          padding: EdgeInsets.fromLTRB(20, 0, 20, 20 + MediaQuery.viewInsetsOf(c).bottom),
          child: SafeArea(
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Text('Página del Deck', style: Theme.of(c).textTheme.titleLarge),
              const SizedBox(height: 14),
              TextField(controller: name, maxLength: 24, decoration: const InputDecoration(labelText: 'Nombre')),
              Bento(
                onTap: () async {
                  final it = await pickItem(c, home, widget.state, gamesOnly: true);
                  if (it != null) set(() => game = it.id);
                },
                child: Row(children: [
                  const Icon(Icons.auto_awesome_rounded),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      const Text('Abrir sola con un juego', style: TextStyle(fontWeight: FontWeight.w700)),
                      Text(game.isEmpty ? 'Ninguno' : widget.state.item(game)?.name ?? 'Un juego que ya no está',
                          style: const TextStyle(color: Lz.sub, fontSize: 13)),
                    ]),
                  ),
                  if (game.isNotEmpty)
                    IconButton(
                        tooltip: 'Quitar', onPressed: () => set(() => game = ''), icon: const Icon(Icons.close_rounded)),
                ]),
              ),
              const SizedBox(height: 16),
              Row(children: [
                if (deck!.pages.length > 1)
                  TextButton.icon(
                      style: TextButton.styleFrom(foregroundColor: Lz.red),
                      onPressed: () => Navigator.pop(c, 'delete'),
                      icon: const Icon(Icons.delete_outline_rounded),
                      label: const Text('Borrar página')),
                const Spacer(),
                FilledButton(onPressed: () => Navigator.pop(c, 'ok'), child: const Text('Guardar')),
              ]),
            ]),
          ),
        ),
      ),
    );
    if (res == null || !mounted) return;
    if (res == 'delete') {
      if (!await home.confirm('Borrar página', 'Se borrarán todas las teclas de «${p.name}».')) return;
      setState(() {
        deck!.pages.remove(p);
        _page = math.min(_page, deck!.pages.length - 1);
      });
    } else {
      setState(() {
        if (name.text.trim().isNotEmpty) p.name = name.text.trim();
        p.game = game;
      });
    }
    home.saveDeck();
  }

  void _openFullscreen() => Navigator.of(context).push(PageRouteBuilder(
        transitionDuration: const Duration(milliseconds: 250),
        transitionsBuilder: (_, a, _, child) => FadeTransition(opacity: a, child: child),
        pageBuilder: (_, _, _) => Theme(
          data: Theme.of(context),
          child: Scaffold(
              backgroundColor: Colors.black,
              body: SafeArea(child: DeckTab(home: home, state: widget.state, fullscreen: true, page: _page))),
        ),
      ));

  @override
  Widget build(BuildContext context) {
    if (!widget.state.deck) return const _NeedsUpdate();
    final d = deck;
    if (d == null) return const Center(child: CircularProgressIndicator());
    if (_page >= d.pages.length) _page = d.pages.length - 1;

    final grid = PageView.builder(
      controller: _pages,
      itemCount: d.pages.length,
      onPageChanged: (i) => setState(() => _page = i),
      itemBuilder: (_, i) => ValueListenableBuilder(
        valueListenable: home.live,
        builder: (_, live, _) => _Grid(
          keysCount: deckSlots,
          builder: (slot, size) => _slot(d.pages[i], i, slot, size, live),
        ),
      ),
    );

    if (widget.fullscreen) {
      return Stack(children: [
        Padding(padding: const EdgeInsets.all(4), child: grid),
        Positioned(
          bottom: 0,
          right: 0,
          child: IconButton(
              tooltip: 'Salir de pantalla completa',
              onPressed: () => Navigator.pop(context),
              icon: const Icon(Icons.fullscreen_exit_rounded, color: Lz.dim)),
        ),
      ]);
    }
    return Column(children: [
      SizedBox(
        height: 52,
        child: Row(children: [
          Expanded(
            child: ListView(scrollDirection: Axis.horizontal, padding: const EdgeInsets.only(left: 12), children: [
              for (final (i, p) in d.pages.indexed)
                Padding(
                  padding: const EdgeInsets.only(right: 4),
                  child: TextButton(
                    style: TextButton.styleFrom(
                        foregroundColor: i == _page ? Lz.text : Lz.dim, padding: const EdgeInsets.symmetric(horizontal: 8)),
                    onPressed: () => _edit && i == _page ? _pageSettings() : _goTo(i),
                    child: Row(children: [
                      Text(p.name, style: const TextStyle(fontFamily: Lz.disp, fontSize: 21, fontWeight: FontWeight.w600)),
                      if (_edit && i == _page) ...[const SizedBox(width: 6), const Icon(Icons.tune_rounded, size: 18)],
                    ]),
                  ),
                ),
              if (_edit)
                IconButton(tooltip: 'Añadir página', onPressed: _addPage, icon: const Icon(Icons.add_rounded)),
            ]),
          ),
          if (_edit)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: FilledButton(
                  style: FilledButton.styleFrom(backgroundColor: Lz.text, foregroundColor: Lz.bg),
                  onPressed: () => setState(() => _edit = false),
                  child: const Text('Listo')),
            )
          else ...[
            IconButton(
                tooltip: 'Editar el Deck', onPressed: () => setState(() => _edit = true), icon: const Icon(Icons.edit_rounded)),
            IconButton(
                tooltip: 'Pantalla completa', onPressed: _openFullscreen, icon: const Icon(Icons.fullscreen_rounded)),
            const SizedBox(width: 4),
          ],
        ]),
      ),
      Expanded(child: Padding(padding: const EdgeInsets.fromLTRB(6, 0, 6, 6), child: grid)),
      if (_edit)
        const Padding(
          padding: EdgeInsets.fromLTRB(16, 0, 16, 10),
          child: Text('Toca una tecla para cambiarla. Mantenla pulsada para moverla.',
              textAlign: TextAlign.center, style: TextStyle(color: Lz.sub, fontSize: 13)),
        ),
    ]);
  }

  Widget _slot(DeckPage p, int page, int slot, Size size, LiveState? live) {
    final k = p.keys[slot];
    if (!_edit) {
      if (k == null) return const _EmptySlot();
      return DeckKeyView(
        home: home,
        state: widget.state,
        live: live,
        k: k,
        onTap: () => home.press(k),
        onLongPress: widget.fullscreen ? null : () => _editKey(page, slot),
      );
    }
    final view = k == null
        ? _EmptySlot(onTap: () => _editKey(page, slot))
        : DeckKeyView(home: home, state: widget.state, live: live, k: k, onTap: () => _editKey(page, slot));
    return DragTarget<int>(
      onAcceptWithDetails: (d) => _swap(page, d.data, slot),
      builder: (_, over, _) => AnimatedScale(
        scale: over.isEmpty ? 1 : 1.06,
        duration: const Duration(milliseconds: 120),
        child: k == null
            ? view
            : LongPressDraggable<int>(
                data: slot,
                delay: const Duration(milliseconds: 220),
                feedback: SizedBox.fromSize(size: size, child: Material(type: MaterialType.transparency, child: view)),
                childWhenDragging: const _EmptySlot(),
                child: view,
              ),
      ),
    );
  }
}

/// 15 teclas: 3 por fila en vertical y 5 por fila con el móvil tumbado.
class _Grid extends StatelessWidget {
  final int keysCount;
  final Widget Function(int slot, Size size) builder;
  const _Grid({required this.keysCount, required this.builder});

  @override
  Widget build(BuildContext context) => LayoutBuilder(builder: (_, c) {
        final cols = c.maxWidth > c.maxHeight ? 5 : 3;
        final rows = keysCount ~/ cols;
        var w = c.maxWidth / cols, h = c.maxHeight / rows;
        w = math.min(w, h * 1.3); // ni muy anchas ni muy altas
        h = math.min(h, w * 1.18);
        final size = Size(w - 10, h - 10);
        return Center(
          child: SizedBox(
            width: w * cols,
            height: h * rows,
            child: Column(children: [
              for (var r = 0; r < rows; r++)
                Row(children: [
                  for (var i = r * cols; i < (r + 1) * cols; i++)
                    Padding(padding: const EdgeInsets.all(5), child: SizedBox.fromSize(size: size, child: builder(i, size))),
                ]),
            ]),
          ),
        );
      });
}

class _EmptySlot extends StatelessWidget {
  final VoidCallback? onTap;
  const _EmptySlot({this.onTap});

  @override
  Widget build(BuildContext context) => Semantics(
        button: onTap != null,
        label: onTap == null ? null : 'Añadir tecla',
        child: Material(
          color: onTap == null ? const Color(0x08FFFFFF) : const Color(0x12FFFFFF),
          borderRadius: BorderRadius.circular(20),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
              onTap: onTap,
              child: onTap == null ? const SizedBox.expand() : const Icon(Icons.add_rounded, color: Lz.dim, size: 30)),
        ),
      );
}

/// Una tecla. Se enciende con su color cuando lo que hace está activo (el modo
/// puesto, el sonido en silencio, el juego abierto…).
class DeckKeyView extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  final LiveState? live;
  final DeckKey k;
  final VoidCallback? onTap, onLongPress;
  const DeckKeyView(
      {super.key, required this.home, required this.state, required this.live, required this.k, this.onTap, this.onLongPress});

  @override
  State<DeckKeyView> createState() => _DeckKeyViewState();
}

class _DeckKeyViewState extends State<DeckKeyView> {
  bool _down = false;

  bool get _lit {
    final l = widget.live;
    if (l == null) return false;
    for (final s in widget.k.steps) {
      switch (s.act) {
        case 'mode' when s.value == l.lastMode:
        case 'mute' when l.muted:
        case 'micMute' when l.micMuted:
        case 'launch' when l.playing.containsKey(s.value):
        case 'powerTimer' when l.timerAt != null:
          return true;
      }
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    final k = widget.k, l = widget.live, lit = _lit;
    final game = k.launchId == null ? null : widget.state.item(k.launchId!);
    final cover = game?.cover ?? '';
    final bg = lit ? Color.alphaBlend(k.color.withValues(alpha: .82), Lz.bg) : Color.alphaBlend(k.color.withValues(alpha: .15), Lz.surfBot);
    return Semantics(
      button: true,
      selected: lit,
      label: k.label.isEmpty ? k.steps.map((s) => describeStep(s, widget.state)).join(', ') : k.label,
      excludeSemantics: true,
      onTap: widget.onTap,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTapDown: (_) => setState(() => _down = true),
        onTapCancel: () => setState(() => _down = false),
        onTapUp: (_) => setState(() => _down = false),
        onTap: widget.onTap,
        onLongPress: widget.onLongPress,
        child: AnimatedScale(
          scale: _down ? .93 : 1,
          duration: const Duration(milliseconds: 90),
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 220),
            decoration: BoxDecoration(
              color: bg,
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: lit ? Lz.text : const Color(0x24FFFFFF), width: lit ? 2.5 : 1),
            ),
            clipBehavior: Clip.antiAlias,
            child: Stack(fit: StackFit.expand, children: [
              if (cover.isNotEmpty && k.info.isEmpty)
                LzNetImage(api: widget.home.api, name: cover, fallback: _face(k, l, lit))
              else
                _face(k, l, lit, logo: k.info.isEmpty ? game?.logo ?? '' : ''),
              if (k.steps.length > 1)
                Positioned(
                  top: 8,
                  right: 8,
                  child: Icon(Icons.layers_rounded, size: 16, color: Colors.white.withValues(alpha: .6)),
                ),
            ]),
          ),
        ),
      ),
    );
  }

  Widget _face(DeckKey k, LiveState? l, bool lit, {String logo = ''}) => LayoutBuilder(builder: (_, c) {
        final s = math.min(c.maxWidth, c.maxHeight);
        final fg = lit ? Colors.white : Color.lerp(k.color, Colors.white, .25)!;
        final label = Text(k.label,
            maxLines: s < 84 ? 1 : 2,
            textAlign: TextAlign.center,
            overflow: TextOverflow.ellipsis,
            textScaler: MediaQuery.textScalerOf(context).clamp(maxScaleFactor: 1.25),
            style: TextStyle(fontSize: (s * .125).clamp(11, 17), height: 1.1, fontWeight: FontWeight.w700, color: Lz.text));
        if (logo.isNotEmpty) {
          return Padding(
              padding: EdgeInsets.all(s * .2),
              child: LzNetImage(api: widget.home.api, name: logo, fit: BoxFit.contain, fallback: Center(child: label)));
        }
        return Padding(
          padding: EdgeInsets.all(s * .08),
          child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
            Expanded(
                flex: 3,
                child: Center(
                    child: k.info.isEmpty
                        ? Icon(deckIcons[k.icon] ?? Icons.bolt_rounded, size: s * .42, color: fg)
                        : FittedBox(child: _info(k.info, l, fg)))),
            if (k.label.isNotEmpty) Expanded(flex: k.info.isEmpty ? 2 : 1, child: Center(child: label)),
          ]),
        );
      });

  Widget _info(String info, LiveState? l, Color fg) {
    Widget big(String t) => Text(t,
        textScaler: TextScaler.noScaling,
        style: const TextStyle(fontFamily: Lz.disp, fontSize: 40, fontWeight: FontWeight.w600));
    Widget arc(double v, Color c) => SizedBox(
        width: 84,
        height: 84,
        child: CustomPaint(painter: ArcPainter(math.max(0, v) / 100, c), child: Center(child: big(v < 0 ? '—' : '${v.round()}'))));
    switch (info) {
      case 'clock':
        return const _Clock();
      case 'cpu':
        return arc(l?.cpu ?? -1, Gauge.colorFor(l?.cpu ?? 0));
      case 'gpu':
        final v = (l?.gpu ?? -1).toDouble();
        return arc(v, Gauge.colorFor(v));
      case 'ram':
        return arc(l?.ram ?? -1, Gauge.colorFor(l?.ram ?? 0));
      case 'volume':
        return l?.muted == true ? Icon(Icons.volume_off_rounded, color: fg, size: 60) : arc((l?.volume ?? -1).toDouble(), fg);
      case 'temp':
        return big((l?.gpuTemp ?? -1) < 0 ? '—' : '${l!.gpuTemp}°');
      case 'timer':
        final at = l?.timerAt;
        return at == null
            ? Icon(Icons.timer_rounded, color: fg, size: 60)
            : big('${math.max(0, at.difference(DateTime.now()).inMinutes)}′');
    }
    return big('?');
  }
}

/// Hora del móvil. Se repinta con los datos en vivo del PC, cada pocos segundos.
class _Clock extends StatelessWidget {
  const _Clock();

  @override
  Widget build(BuildContext context) => StreamBuilder(
        stream: Stream.periodic(const Duration(seconds: 5)),
        builder: (_, _) => Text(TimeOfDay.now().format(context),
            textScaler: TextScaler.noScaling,
            style: const TextStyle(fontFamily: Lz.disp, fontSize: 40, fontWeight: FontWeight.w600)),
      );
}

class _NeedsUpdate extends StatelessWidget {
  const _NeedsUpdate();

  @override
  Widget build(BuildContext context) => Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            const Icon(Icons.grid_view_rounded, size: 56, color: Lz.dim),
            const SizedBox(height: 16),
            Text('Actualiza Lanzadera en el PC',
                textAlign: TextAlign.center, style: Theme.of(context).textTheme.titleLarge),
            const SizedBox(height: 8),
            const Text('El Deck necesita la versión 3.2 o posterior. En el PC: Ajustes › Actualizaciones.',
                textAlign: TextAlign.center, style: TextStyle(color: Lz.sub, height: 1.4)),
          ]),
        ),
      );
}
