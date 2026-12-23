import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../models.dart';
import '../theme.dart';
import '../updater.dart';
import 'home_screen.dart';
import 'library_tab.dart';
import 'sound_panel.dart';
import 'update_card.dart';

/// Inicio: el juego en grande, los modos de pantalla, cómo va el PC, el sonido
/// y lo último que has abierto.
class DashboardTab extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  const DashboardTab({super.key, required this.home, required this.state});

  @override
  State<DashboardTab> createState() => _DashboardTabState();
}

class _DashboardTabState extends State<DashboardTab> {
  final _scroll = ScrollController();

  HomeScreenState get home => widget.home;
  RemoteState get st => widget.state;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(() => home.heroScroll.value = math.max(0, _scroll.offset));
  }

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  Future<void> _applyMode(DisplayMode m) async {
    HapticFeedback.mediumImpact();
    await home.run(() => home.api.applyMode(m.id), done: '${m.name} activado');
    home.refresh();
  }

  Future<void> _later(String action, String msg) async {
    await home.run(() => home.api.action(action), done: msg);
    await Future.delayed(const Duration(seconds: 3));
    home.refresh();
  }

  void _launch(LibItem it) => home.run(() => home.api.launch(it.id), done: 'Abriendo ${it.name}…');

  @override
  Widget build(BuildContext context) {
    final scale = MediaQuery.textScalerOf(context).scale(16) / 16;
    final hero = home.heroGame;
    int recent(LibItem a, LibItem b) {
      final c = b.lastPlayed.compareTo(a.lastPlayed);
      return c != 0 ? c : b.addedAt.compareTo(a.addedAt);
    }

    final games = st.items.where((i) => i.isGame && i.id != hero?.id).toList()..sort(recent);
    final media = st.items.where((i) => !i.isGame).toList()..sort(recent);

    return RefreshIndicator(
      onRefresh: home.refresh,
      child: ListView(
        controller: _scroll,
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 28),
        children: [
          ValueListenableBuilder(
            valueListenable: home.live,
            builder: (_, l, _) {
              final it = home.heroGame;
              return it == null
                  ? const SizedBox(height: 8)
                  : _Hero(home: home, item: it, since: l?.playing[it.id], onPlay: () => _launch(it));
            },
          ),
          ListenableBuilder(
            listenable: Updater.instance,
            builder: (_, _) => Updater.instance.release == null
                ? const SizedBox()
                : const Padding(padding: EdgeInsets.only(top: 16), child: UpdateCard()),
          ),
          const SizedBox(height: 18),
          Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            _Quick(Icons.apps_rounded, 'Menú rápido', home.quickMenu),
            _Quick(Icons.tv_rounded, 'Modo TV',
                () => home.run(() => home.api.action('tv'), done: 'Lanzadera a pantalla completa')),
            _Quick(Icons.screenshot_monitor_rounded, 'Captura',
                () => home.run(() => home.api.action('shot'), done: 'Captura guardada en el PC')),
            _Quick(Icons.lock_rounded, 'Bloquear',
                () => home.run(() => home.api.action('power', 'lock'), done: 'PC bloqueado')),
          ]),
          if (st.modes.isNotEmpty) ...[
            SectionTitle('Pantallas',
                trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                  IconButton(
                      tooltip: 'Deshacer el último cambio',
                      onPressed: () => _later('undo', 'Deshaciendo el último cambio…'),
                      icon: const Icon(Icons.undo_rounded, color: Lz.sub)),
                  IconButton(
                      tooltip: 'Siguiente modo',
                      onPressed: () => _later('nextMode', 'Cambiando al siguiente modo…'),
                      icon: const Icon(Icons.skip_next_rounded, color: Lz.sub)),
                ])),
            ValueListenableBuilder(
              valueListenable: home.live,
              builder: (_, l, _) => SizedBox(
                height: 104 * math.max(1, scale),
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  clipBehavior: Clip.none,
                  itemCount: st.modes.length,
                  separatorBuilder: (_, _) => const SizedBox(width: 10),
                  itemBuilder: (_, i) {
                    final m = st.modes[i];
                    return SizedBox(
                      width: 156,
                      child: _ModeTile(mode: m, active: m.id == (l?.lastMode ?? st.lastMode), onTap: () => _applyMode(m)),
                    );
                  },
                ),
              ),
            ),
          ],
          if (st.deck) ...[
            const SectionTitle('Cómo va el PC'),
            ValueListenableBuilder(valueListenable: home.live, builder: (_, l, _) => _Gauges(live: l)),
          ],
          const SectionTitle('Sonido'),
          SoundPanel(home: home, state: st),
          if (games.isNotEmpty) ...[
            SectionTitle('Últimos juegos',
                trailing: TextButton(onPressed: () => home.goTo('biblioteca'), child: const Text('Ver todos'))),
            SizedBox(
              height: 174,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                clipBehavior: Clip.none,
                itemCount: math.min(games.length, 10),
                separatorBuilder: (_, _) => const SizedBox(width: 10),
                itemBuilder: (_, i) => SizedBox(
                    width: 116,
                    child: ItemCard(
                        home: home,
                        item: games[i],
                        onTap: () => _launch(games[i]),
                        onLongPress: () => showItemSheet(context, home, games[i]))),
              ),
            ),
          ],
          if (media.isNotEmpty) ...[
            const SectionTitle('Multimedia'),
            SizedBox(
              height: 92,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                clipBehavior: Clip.none,
                itemCount: media.length,
                separatorBuilder: (_, _) => const SizedBox(width: 10),
                itemBuilder: (_, i) =>
                    SizedBox(width: 156, child: ItemCard(home: home, item: media[i], onTap: () => _launch(media[i]))),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

/// El juego de la portada, sobre su arte (HeroBackdrop).
class _Hero extends StatelessWidget {
  final HomeScreenState home;
  final LibItem item;
  final DateTime? since; // abierto desde
  final VoidCallback onPlay;
  const _Hero({required this.home, required this.item, required this.since, required this.onPlay});

  String get _when {
    if (since != null) {
      final d = DateTime.now().difference(since!);
      return '${item.isGame ? 'Jugando ahora' : 'Abierto ahora'}  ·  ${d.inHours > 0 ? '${d.inHours} h ' : ''}${d.inMinutes % 60} min';
    }
    if (item.lastPlayed <= 0) return item.platform.isNotEmpty ? item.platform : 'Favorito';
    final d = DateTime.now().difference(DateTime.fromMillisecondsSinceEpoch(item.lastPlayed * 1000));
    final again = item.isGame ? 'Seguir jugando' : 'Seguir viendo';
    if (d.inMinutes < 60) return '$again  ·  hace ${d.inMinutes.clamp(1, 59)} min';
    if (d.inHours < 24) return '$again  ·  hace ${d.inHours} h';
    return '$again  ·  ${d.inDays == 1 ? 'ayer' : 'hace ${d.inDays} días'}';
  }

  @override
  Widget build(BuildContext context) {
    final playing = since != null;
    final title = Text(item.name,
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(fontFamily: Lz.disp, fontSize: 38, fontWeight: FontWeight.w700, height: 1.02));
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      // Hueco para el arte del juego; tumbado no cabe tanto.
      SizedBox(height: MediaQuery.sizeOf(context).height < 500 ? 24 : 176),
      if (item.logo.isNotEmpty && item.isGame)
        SizedBox(
          height: 76,
          width: 250,
          child: Align(
              alignment: Alignment.bottomLeft,
              child: Semantics(
                  label: item.name,
                  child: LzNetImage(api: home.api, name: item.logo, fit: BoxFit.contain, fallback: title))),
        )
      else
        title,
      const SizedBox(height: 10),
      Row(children: [
        if (playing) ...[
          Container(width: 8, height: 8, decoration: const BoxDecoration(color: Lz.green, shape: BoxShape.circle)),
          const SizedBox(width: 8),
        ],
        Flexible(
            child: Text(_when,
                style: TextStyle(color: playing ? Lz.text : Lz.sub, fontSize: 15, fontWeight: FontWeight.w600))),
      ]),
      const SizedBox(height: 16),
      Row(children: [
        Expanded(
          child: FilledButton.icon(
            style: FilledButton.styleFrom(
                backgroundColor: Lz.text,
                foregroundColor: Lz.bg,
                minimumSize: const Size.fromHeight(56),
                shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18))),
            onPressed: playing ? home.quickMenu : onPlay,
            icon: Icon(playing ? Icons.apps_rounded : Icons.play_arrow_rounded, size: 28),
            label: Text(playing ? 'Menú rápido' : item.isGame ? 'Jugar en el PC' : 'Abrir en el PC',
                style: const TextStyle(fontFamily: Lz.disp, fontSize: 19, fontWeight: FontWeight.w700)),
          ),
        ),
        const SizedBox(width: 10),
        IconButton.filledTonal(
          tooltip: 'Ficha de ${item.name}',
          style: IconButton.styleFrom(
              fixedSize: const Size(56, 56),
              backgroundColor: Lz.surfHi.withValues(alpha: .85),
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18))),
          onPressed: () => showItemSheet(context, home, item),
          icon: const Icon(Icons.info_outline_rounded),
        ),
      ]),
    ]);
  }
}

class _Quick extends StatelessWidget {
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  const _Quick(this.icon, this.label, this.onTap);

  @override
  Widget build(BuildContext context) => Expanded(
        child: InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Column(children: [
              Container(
                width: 56,
                height: 56,
                decoration: BoxDecoration(
                    color: Lz.surfBot, border: Border.all(color: Lz.border), borderRadius: BorderRadius.circular(18)),
                child: Icon(icon, size: 26),
              ),
              const SizedBox(height: 7),
              Text(label,
                  textAlign: TextAlign.center,
                  style: const TextStyle(fontSize: 12.5, color: Lz.sub, fontWeight: FontWeight.w600)),
            ]),
          ),
        ),
      );
}

/// Un modo de pantalla: el dibujo de un monitor con su color.
class _ModeTile extends StatelessWidget {
  final DisplayMode mode;
  final bool active;
  final VoidCallback onTap;
  const _ModeTile({required this.mode, required this.active, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final c = mode.color ?? Theme.of(context).colorScheme.primary;
    return Semantics(
      selected: active,
      child: Bento(
        tint: c,
        tintStrength: active ? .5 : .14,
        selected: active,
        padding: const EdgeInsets.all(14),
        onTap: onTap,
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Icon(Icons.monitor_rounded, size: 26, color: active ? Lz.text : c),
            const Spacer(),
            if (active) const Icon(Icons.check_circle_rounded, size: 20),
          ]),
          const Spacer(),
          Text(mode.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontFamily: Lz.disp, fontWeight: FontWeight.w600, fontSize: 17)),
          Text(active ? 'Activo' : 'Tocar para activar',
              maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Lz.sub, fontSize: 12.5)),
        ]),
      ),
    );
  }
}

/// Procesador, gráfica y memoria, con la temperatura de la gráfica.
class _Gauges extends StatelessWidget {
  final LiveState? live;
  const _Gauges({required this.live});

  @override
  Widget build(BuildContext context) {
    final l = live;
    final gb = (l?.ramUsed ?? 0) / (1 << 30);
    return Bento(
      padding: const EdgeInsets.fromLTRB(8, 18, 8, 14),
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Expanded(child: Gauge(value: l?.cpu ?? -1, name: 'Procesador')),
        if ((l?.gpu ?? -1) >= 0)
          Expanded(
              child: Gauge(
                  value: l!.gpu.toDouble(), name: 'Gráfica', detail: l.gpuTemp >= 0 ? '${l.gpuTemp} °C' : null)),
        Expanded(
            child: Gauge(
                value: l?.ram ?? -1, name: 'Memoria', detail: gb > 0 ? '${gb.toStringAsFixed(1).replaceFirst('.', ',')} GB' : null)),
      ]),
    );
  }
}

/// Medidor en arco: verde, ámbar desde el 70 % y rojo desde el 90 %.
class Gauge extends StatelessWidget {
  final double value; // negativo = no se sabe
  final String name;
  final String? detail;
  final double size;
  const Gauge({super.key, required this.value, required this.name, this.detail, this.size = 78});

  static Color colorFor(double v) => v >= 90 ? Lz.red : (v >= 70 ? Lz.amber : Lz.green);

  @override
  Widget build(BuildContext context) => Semantics(
        label: '$name ${value < 0 ? 'sin datos' : '${value.round()} por ciento'} ${detail ?? ''}',
        excludeSemantics: true,
        child: Column(children: [
          SizedBox(
            width: size,
            height: size,
            child: TweenAnimationBuilder<double>(
              tween: Tween(end: math.max(0, value)),
              duration: const Duration(milliseconds: 700),
              curve: Curves.easeOutCubic,
              builder: (_, v, _) => CustomPaint(
                painter: ArcPainter(v / 100, value < 0 ? Lz.dim : colorFor(v)),
                child: Center(
                  child: Text(value < 0 ? '—' : '${v.round()}',
                      textScaler: TextScaler.noScaling,
                      style: TextStyle(fontFamily: Lz.disp, fontSize: size * .34, fontWeight: FontWeight.w600)),
                ),
              ),
            ),
          ),
          const SizedBox(height: 6),
          Text(name, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
          Text(detail ?? '', style: const TextStyle(fontSize: 12.5, color: Lz.sub)),
        ]),
      );
}

class ArcPainter extends CustomPainter {
  final double v;
  final Color color;
  const ArcPainter(this.v, this.color);

  @override
  void paint(Canvas canvas, Size s) {
    final w = s.width * .1;
    final r = Rect.fromLTWH(w / 2, w / 2, s.width - w, s.height - w);
    final p = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeWidth = w;
    const start = math.pi * .75, sweep = math.pi * 1.5;
    canvas.drawArc(r, start, sweep, false, p..color = Lz.surfHi);
    if (v > .005) canvas.drawArc(r, start, sweep * v.clamp(0, 1), false, p..color = color);
  }

  @override
  bool shouldRepaint(ArcPainter o) => o.v != v || o.color != color;
}
