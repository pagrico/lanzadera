import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../models.dart';
import '../theme.dart';
import 'audio_sheet.dart';
import 'home_screen.dart';
import 'library_tab.dart';

/// Inicio: un centro de control como el menú rápido del PC. Seguir jugando,
/// menú rápido, modos de pantalla, sonido, favoritos y multimedia.
class DashboardTab extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  const DashboardTab({super.key, required this.home, required this.state});

  @override
  State<DashboardTab> createState() => _DashboardTabState();
}

class _DashboardTabState extends State<DashboardTab> with AutomaticKeepAliveClientMixin {
  late double _vol = widget.state.volume.clamp(0, 100).toDouble();
  late bool _muted = widget.state.muted;
  late bool _padMouse = widget.state.padMouse;
  Timer? _volTimer;

  HomeScreenState get home => widget.home;
  RemoteState get st => widget.state;

  @override
  bool get wantKeepAlive => true;

  @override
  void didUpdateWidget(DashboardTab old) {
    super.didUpdateWidget(old);
    if (old.state != widget.state) {
      _vol = st.volume.clamp(0, 100).toDouble();
      _muted = st.muted;
      _padMouse = st.padMouse;
    }
  }

  @override
  void dispose() {
    _volTimer?.cancel();
    super.dispose();
  }

  void _setVolume(double v) {
    setState(() => (_vol = v, _muted = false));
    _volTimer?.cancel();
    _volTimer = Timer(const Duration(milliseconds: 120), () => home.api.action('volume', v.round()).catchError((_) {}));
  }

  Future<void> _applyMode(DisplayMode m) async {
    HapticFeedback.mediumImpact();
    await home.run(() => home.api.applyMode(m.id), done: '${m.name} activado');
    home.refresh();
  }

  Future<void> _later(Future<void> Function() f, String msg) async {
    await home.run(f, done: msg);
    await Future.delayed(const Duration(seconds: 3));
    home.refresh();
  }

  void _launch(LibItem it) => home.run(() => home.api.launch(it.id), done: 'Abriendo ${it.name}…');

  /// El juego para «Seguir jugando»: el último abierto, o un favorito.
  LibItem? get _continue {
    final games = st.items.where((i) => i.isGame).toList();
    if (games.isEmpty) return null;
    games.sort((a, b) => b.lastPlayed.compareTo(a.lastPlayed));
    if (games.first.lastPlayed > 0) return games.first;
    return games.firstWhere((g) => g.favorite, orElse: () => games.first);
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final accent = Theme.of(context).colorScheme.primary;
    // Con el texto grande del sistema, las tarjetas de alto fijo crecen con él.
    final scale = (MediaQuery.textScalerOf(context).scale(16) / 16).clamp(1.0, 2.0);
    final cont = _continue;
    final favs = st.items.where((i) => i.isGame && i.favorite && i.id != cont?.id).toList()
      ..sort((a, b) => a.order.compareTo(b.order));
    final media = st.items.where((i) => !i.isGame).toList()..sort((a, b) => a.order.compareTo(b.order));

    return RefreshIndicator(
      onRefresh: home.refresh,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          if (cont != null) _ContinueCard(home: home, item: cont, onPlay: () => _launch(cont)),
          const SizedBox(height: 12),
          // Fila bento: menú rápido grande + dos accesos pequeños. Mide al menos
          // 156 y crece con el contenido (texto grande del sistema).
          ConstrainedBox(
            constraints: BoxConstraints(minHeight: 156 * scale),
            child: IntrinsicHeight(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Expanded(
                    flex: 6,
                    child: Bento(
                      tint: accent,
                      tintStrength: .38,
                      onTap: home.quickMenu,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Container(
                            padding: const EdgeInsets.all(10),
                            decoration: BoxDecoration(
                              color: Colors.white.withValues(alpha: .12),
                              borderRadius: BorderRadius.circular(14),
                            ),
                            child: const Icon(Icons.apps_rounded, size: 28),
                          ),
                          const Spacer(),
                          const SizedBox(height: 14),
                          const Text('Menú rápido', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800)),
                          const SizedBox(height: 2),
                          const Text('Ábrelo en la pantalla del PC', style: TextStyle(color: Lz.sub, fontSize: 12.5)),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    flex: 5,
                    child: Column(
                      children: [
                        Expanded(
                          child: _MiniTile(
                            icon: Icons.tv_rounded,
                            label: 'Lanzadera TV',
                            color: Lz.blue,
                            onTap: () => home.run(() => home.api.action('tv'), done: 'Lanzadera a pantalla completa'),
                          ),
                        ),
                        const SizedBox(height: 10),
                        Expanded(
                          child: _MiniTile(
                            icon: Icons.sports_esports_rounded,
                            label: 'Ratón con mando',
                            color: Lz.green,
                            on: _padMouse,
                            onTap: () async {
                              final v = !_padMouse;
                              setState(() => _padMouse = v);
                              await home.run(() => home.api.action('padMouse', v));
                            },
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),

          // Modos de pantalla
          if (st.modes.isNotEmpty) ...[
            SectionTitle(
              'Pantallas',
              trailing: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  _SmallAction(
                    icon: Icons.undo_rounded,
                    tooltip: 'Deshacer el último cambio',
                    onTap: () => _later(() => home.api.action('undo'), 'Deshaciendo el último cambio…'),
                  ),
                  const SizedBox(width: 6),
                  _SmallAction(
                    icon: Icons.skip_next_rounded,
                    tooltip: 'Siguiente modo',
                    onTap: () => _later(() => home.api.action('nextMode'), 'Cambiando al siguiente modo…'),
                  ),
                ],
              ),
            ),
            GridView.builder(
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              itemCount: st.modes.length,
              gridDelegate: SliverGridDelegateWithMaxCrossAxisExtent(
                maxCrossAxisExtent: 220,
                mainAxisExtent: 92 * scale,
                mainAxisSpacing: 10,
                crossAxisSpacing: 10,
              ),
              itemBuilder: (_, i) {
                final m = st.modes[i];
                return _ModeTile(mode: m, active: m.id == st.lastMode, onTap: () => _applyMode(m));
              },
            ),
          ],

          // Sonido
          const SectionTitle('Sonido'),
          Bento(
            padding: const EdgeInsets.fromLTRB(8, 8, 16, 8),
            child: Column(
              children: [
                Row(
                  children: [
                    IconButton(
                      onPressed: () async {
                        final m = await home.run(() => home.api.action('mute'));
                        if (m is bool && mounted) setState(() => _muted = m);
                      },
                      icon: Icon(
                        _muted ? Icons.volume_off_rounded : Icons.volume_up_rounded,
                        color: _muted ? Lz.red : Lz.text,
                      ),
                    ),
                    Expanded(
                      child: Slider(
                        value: _vol,
                        max: 100,
                        divisions: 50,
                        label: '${_vol.round()} %',
                        onChanged: st.volume < 0 ? null : _setVolume,
                      ),
                    ),
                    SizedBox(
                      width: 46,
                      child: Text(
                        _muted ? 'Mudo' : '${_vol.round()}%',
                        textAlign: TextAlign.right,
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ),
                  ],
                ),
                const Divider(indent: 8),
                AudioRow(home: home, state: st, input: false),
                AudioRow(home: home, state: st, input: true),
              ],
            ),
          ),

          // Favoritos
          if (favs.isNotEmpty) ...[
            const SectionTitle('Favoritos'),
            SizedBox(
              height: 180,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: favs.length,
                separatorBuilder: (_, _) => const SizedBox(width: 10),
                itemBuilder: (_, i) => SizedBox(
                  width: 120,
                  child: ItemCard(home: home, item: favs[i], onTap: () => _launch(favs[i])),
                ),
              ),
            ),
          ],

          // Multimedia
          if (media.isNotEmpty) ...[
            const SectionTitle('Multimedia'),
            SizedBox(
              height: 96,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: media.length,
                separatorBuilder: (_, _) => const SizedBox(width: 10),
                itemBuilder: (_, i) => SizedBox(
                  width: 170,
                  child: ItemCard(home: home, item: media[i], onTap: () => _launch(media[i])),
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

/// «Seguir jugando»: fondo panorámico del juego, logotipo y botón Jugar.
class _ContinueCard extends StatelessWidget {
  final HomeScreenState home;
  final LibItem item;
  final VoidCallback onPlay;
  const _ContinueCard({required this.home, required this.item, required this.onPlay});

  String get _when {
    if (item.lastPlayed <= 0) return item.platform.isNotEmpty ? item.platform : 'Favorito';
    final d = DateTime.now().difference(DateTime.fromMillisecondsSinceEpoch(item.lastPlayed * 1000));
    if (d.inMinutes < 60) return 'Hace ${d.inMinutes.clamp(1, 59)} min';
    if (d.inHours < 24) return 'Hace ${d.inHours} h';
    if (d.inDays == 1) return 'Ayer';
    return 'Hace ${d.inDays} días';
  }

  @override
  Widget build(BuildContext context) {
    final api = home.api;
    final img = item.hero.isNotEmpty ? item.hero : item.cover;
    final accent = Theme.of(context).colorScheme.primary;
    return Container(
      height: 210,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: Lz.border),
        boxShadow: const [BoxShadow(color: Color(0x88000000), blurRadius: 24, offset: Offset(0, 10), spreadRadius: -8)],
      ),
      clipBehavior: Clip.antiAlias,
      child: Material(
        color: item.color ?? Lz.surfTop,
        child: InkWell(
          onTap: onPlay,
          child: Stack(
            fit: StackFit.expand,
            children: [
              if (img.isNotEmpty) LzNetImage(api: api, name: img, fit: BoxFit.cover),
              const DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    stops: [.25, 1],
                    colors: [Color(0x00000000), Color(0xE6070810)],
                  ),
                ),
              ),
              Positioned(
                left: 16,
                top: 14,
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                  decoration: BoxDecoration(
                    color: Colors.black.withValues(alpha: .45),
                    borderRadius: BorderRadius.circular(20),
                  ),
                  child: const Text(
                    'SEGUIR JUGANDO',
                    style: TextStyle(fontSize: 11, fontWeight: FontWeight.w800, letterSpacing: 1.2),
                  ),
                ),
              ),
              Positioned(
                left: 16,
                right: 16,
                bottom: 16,
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          if (item.logo.isNotEmpty)
                            SizedBox(
                              height: 52,
                              child: Align(
                                alignment: Alignment.bottomLeft,
                                child: LzNetImage(
                                  api: api,
                                  name: item.logo,
                                  fit: BoxFit.contain,
                                  fallback: _Title(item.name),
                                ),
                              ),
                            )
                          else
                            _Title(item.name),
                          const SizedBox(height: 4),
                          Text(_when, style: const TextStyle(color: Lz.sub, fontSize: 13)),
                        ],
                      ),
                    ),
                    const SizedBox(width: 12),
                    FilledButton.icon(
                      style: FilledButton.styleFrom(
                        backgroundColor: accent,
                        foregroundColor: Colors.white,
                        minimumSize: const Size(0, 48),
                        padding: const EdgeInsets.symmetric(horizontal: 18),
                      ),
                      onPressed: onPlay,
                      icon: const Icon(Icons.play_arrow_rounded),
                      label: const Text('Jugar', style: TextStyle(fontWeight: FontWeight.w800)),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Title extends StatelessWidget {
  final String text;
  const _Title(this.text);

  @override
  Widget build(BuildContext context) => Text(
    text,
    maxLines: 2,
    overflow: TextOverflow.ellipsis,
    style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w800, height: 1.1),
  );
}

class _MiniTile extends StatelessWidget {
  final IconData icon;
  final String label;
  final Color color;
  final bool? on;
  final VoidCallback onTap;
  const _MiniTile({required this.icon, required this.label, required this.color, required this.onTap, this.on});

  @override
  Widget build(BuildContext context) {
    final active = on ?? false;
    return Bento(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      tint: active ? color : null,
      tintStrength: .3,
      onTap: onTap,
      child: Row(
        children: [
          Container(
            padding: const EdgeInsets.all(7),
            decoration: BoxDecoration(color: color.withValues(alpha: .18), borderRadius: BorderRadius.circular(11)),
            child: Icon(icon, color: color, size: 20),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13.5, height: 1.15),
                ),
                if (on != null)
                  Text(
                    active ? 'Activado' : 'Desactivado',
                    style: TextStyle(color: active ? color : Lz.dim, fontSize: 12, fontWeight: FontWeight.w600),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _SmallAction extends StatelessWidget {
  final IconData icon;
  final String tooltip;
  final VoidCallback onTap;
  const _SmallAction({required this.icon, required this.tooltip, required this.onTap});

  @override
  Widget build(BuildContext context) => Tooltip(
    message: tooltip,
    child: Material(
      color: Lz.surfTop,
      shape: const CircleBorder(side: BorderSide(color: Lz.border)),
      child: InkWell(
        customBorder: const CircleBorder(),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(7),
          child: Icon(icon, size: 18, color: Lz.sub),
        ),
      ),
    ),
  );
}

/// Un modo de pantalla: su color, su nombre y si está activo.
class _ModeTile extends StatelessWidget {
  final DisplayMode mode;
  final bool active;
  final VoidCallback onTap;
  const _ModeTile({required this.mode, required this.active, required this.onTap});

  @override
  Widget build(BuildContext context) {
    final c = mode.color ?? Theme.of(context).colorScheme.primary;
    return Bento(
      tint: c,
      tintStrength: active ? .42 : .16,
      selected: active,
      padding: const EdgeInsets.all(12),
      onTap: onTap,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: 30,
                height: 30,
                decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(9)),
                child: const Icon(Icons.monitor_rounded, size: 17, color: Colors.white),
              ),
              const Spacer(),
              if (active) Icon(Icons.check_circle_rounded, color: c, size: 20),
            ],
          ),
          const Spacer(),
          Text(
            mode.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14.5),
          ),
          Text(
            active ? 'Activo' : (mode.hotkey.isNotEmpty ? mode.hotkey : 'Toca para activar'),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: active ? c : Lz.dim, fontSize: 12),
          ),
        ],
      ),
    );
  }
}
