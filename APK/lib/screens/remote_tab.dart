import 'dart:async';

import 'package:flutter/material.dart';

import '../models.dart';
import '../theme.dart';
import 'audio_sheet.dart';
import 'home_screen.dart';

/// Sistema: sonido, ratón con el mando, atajos de Windows y energía.
class SystemTab extends StatelessWidget {
  final HomeScreenState home;
  final RemoteState state;
  const SystemTab({super.key, required this.home, required this.state});

  @override
  Widget build(BuildContext context) => Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 600),
          child: _SystemPane(home: home, state: state),
        ),
      );
}

// ---------------------------------------------------------------------------
// Sonido, atajos y energía

class _SystemPane extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  const _SystemPane({required this.home, required this.state});

  @override
  State<_SystemPane> createState() => _SystemPaneState();
}

class _SystemPaneState extends State<_SystemPane> {
  late double _vol = widget.state.volume.clamp(0, 100).toDouble();
  late bool _muted = widget.state.muted;
  late bool _padMouse = widget.state.padMouse;
  Timer? _volTimer;

  @override
  void didUpdateWidget(_SystemPane old) {
    super.didUpdateWidget(old);
    if (old.state != widget.state) {
      _vol = widget.state.volume.clamp(0, 100).toDouble();
      _muted = widget.state.muted;
      _padMouse = widget.state.padMouse;
    }
  }

  @override
  void dispose() {
    _volTimer?.cancel();
    super.dispose();
  }

  HomeScreenState get home => widget.home;

  void _setVolume(double v) {
    setState(() => _vol = v);
    _volTimer?.cancel();
    _volTimer = Timer(const Duration(milliseconds: 120), () => home.api.action('volume', v.round()).catchError((_) {}));
  }

  Future<void> _step(String a) async {
    final v = await home.run(() => home.api.action(a));
    if (v is num && mounted) setState(() => (_vol = v.toDouble(), _muted = false));
  }

  Future<void> _confirm(String title, String text, String action, {Object? value}) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(title),
        content: Text(text),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Cancelar')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: Text(title)),
        ],
      ),
    );
    if (ok == true) home.run(() => home.api.action(action, value), done: 'Hecho');
  }

  @override
  Widget build(BuildContext context) {
    final pc = home.api.pcName;
    return ListView(padding: const EdgeInsets.fromLTRB(16, 0, 16, 24), children: [
      const SectionTitle('Sonido'),
      Bento(
        padding: const EdgeInsets.fromLTRB(8, 8, 16, 14),
        child: Column(children: [
          Row(children: [
            IconButton(
              onPressed: () async {
                final m = await home.run(() => home.api.action('mute'));
                if (m is bool && mounted) setState(() => _muted = m);
              },
              icon: Icon(_muted ? Icons.volume_off_rounded : Icons.volume_up_rounded, color: _muted ? Lz.red : Lz.text),
            ),
            Expanded(
              child: Slider(
                value: _vol,
                max: 100,
                divisions: 50,
                label: '${_vol.round()} %',
                onChanged: widget.state.volume < 0 ? null : _setVolume,
              ),
            ),
            SizedBox(
              width: 46,
              child: Text(_muted ? 'Mudo' : '${_vol.round()}%',
                  textAlign: TextAlign.right, style: const TextStyle(fontWeight: FontWeight.w700)),
            ),
          ]),
          const SizedBox(height: 4),
          Row(mainAxisAlignment: MainAxisAlignment.spaceEvenly, children: [
            _CircleBtn(icon: Icons.volume_down_rounded, onTap: () => _step('voldown')),
            _CircleBtn(icon: Icons.skip_previous_rounded, onTap: () => home.run(() => home.api.action('prev'))),
            _CircleBtn(icon: Icons.play_arrow_rounded, big: true, onTap: () => home.run(() => home.api.action('play'))),
            _CircleBtn(icon: Icons.skip_next_rounded, onTap: () => home.run(() => home.api.action('next'))),
            _CircleBtn(icon: Icons.volume_up_rounded, onTap: () => _step('volup')),
          ]),
        ]),
      ),
      const SizedBox(height: 10),
      AudioCard(home: home, state: widget.state),
      const SizedBox(height: 10),
      Bento(
        tint: _padMouse ? Lz.green : null,
        tintStrength: .2,
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
        child: SwitchListTile(
          title: const Text('Ratón con el mando', style: TextStyle(fontWeight: FontWeight.w700)),
          subtitle: const Text('El mando de Xbox maneja Windows'),
          secondary: Icon(Icons.sports_esports_rounded, color: _padMouse ? Lz.green : Lz.sub),
          value: _padMouse,
          onChanged: (v) async {
            setState(() => _padMouse = v);
            await home.run(() => home.api.action('padMouse', v));
          },
        ),
      ),
      const SectionTitle('Atajos'),
      // Recuadros de alto fijo: no crecen con el ancho de la pantalla.
      GridView(
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
          maxCrossAxisExtent: 130,
          mainAxisExtent: 78,
          mainAxisSpacing: 10,
          crossAxisSpacing: 10,
        ),
        children: [
          _Tile(Icons.screenshot_monitor_rounded, 'Captura', Lz.blue,
              () => home.run(() => home.api.action('shot'), done: 'Captura guardada en el PC')),
          _Tile(Icons.view_carousel_rounded, 'Cambiar ventana', Lz.teal, () => home.run(() => home.api.action('tasks'))),
          _Tile(Icons.desktop_windows_rounded, 'Escritorio', Lz.accent, () => home.run(() => home.api.action('desktop'))),
          _Tile(Icons.keyboard_rounded, 'Teclado PC', Lz.amber, () => home.run(() => home.api.action('osk'))),
          _Tile(Icons.fullscreen_rounded, 'Lanzadera TV', Lz.green, () => home.run(() => home.api.action('fullscreen'))),
          _Tile(Icons.close_rounded, 'Cerrar app', Lz.red,
              () => _confirm('Cerrar', 'Se cerrará la aplicación que está delante en $pc (Alt+F4).', 'closeApp')),
        ],
      ),
      const SectionTitle('Energía'),
      Row(children: [
        Expanded(
          child: _PowerBtn(Icons.lock_rounded, 'Bloquear', Lz.blue,
              () => home.run(() => home.api.action('power', 'lock'), done: 'PC bloqueado')),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: _PowerBtn(Icons.bedtime_rounded, 'Suspender', Lz.accent,
              () => _confirm('Suspender', '$pc se suspenderá.', 'power', value: 'sleep')),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: _PowerBtn(Icons.restart_alt_rounded, 'Reiniciar', Lz.amber,
              () => _confirm('Reiniciar', '$pc se reiniciará ahora. Lo que no esté guardado se perderá.', 'power', value: 'restart')),
        ),
        const SizedBox(width: 8),
        Expanded(
          child: _PowerBtn(Icons.power_settings_new_rounded, 'Apagar', Lz.red,
              () => _confirm('Apagar', '$pc se apagará ahora. Lo que no esté guardado se perderá.', 'power', value: 'shutdown')),
        ),
      ]),
      Align(
        alignment: Alignment.center,
        child: TextButton.icon(
          onPressed: () => _confirm('Cerrar sesión', 'Se cerrará la sesión de Windows en $pc.', 'power', value: 'signout'),
          icon: const Icon(Icons.logout_rounded, size: 18),
          label: const Text('Cerrar sesión de Windows'),
        ),
      ),
    ]);
  }
}

class _CircleBtn extends StatelessWidget {
  final IconData icon;
  final VoidCallback onTap;
  final bool big;
  const _CircleBtn({required this.icon, required this.onTap, this.big = false});

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    return Material(
      color: big ? accent : Lz.surfHi,
      shape: const CircleBorder(side: BorderSide(color: Lz.border)),
      child: InkWell(
        customBorder: const CircleBorder(),
        onTap: onTap,
        child: Padding(
          padding: EdgeInsets.all(big ? 14 : 11),
          child: Icon(icon, size: big ? 28 : 22, color: big ? Colors.white : Lz.text),
        ),
      ),
    );
  }
}

class _Tile extends StatelessWidget {
  final IconData icon;
  final String label;
  final Color color;
  final VoidCallback onTap;
  const _Tile(this.icon, this.label, this.color, this.onTap);

  @override
  Widget build(BuildContext context) => Bento(
        radius: 18,
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
        onTap: onTap,
        child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
          Icon(icon, size: 24, color: color),
          const SizedBox(height: 6),
          Text(label,
              textAlign: TextAlign.center,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600)),
        ]),
      );
}

class _PowerBtn extends StatelessWidget {
  final IconData icon;
  final String label;
  final Color color;
  final VoidCallback onTap;
  const _PowerBtn(this.icon, this.label, this.color, this.onTap);

  @override
  Widget build(BuildContext context) => Bento(
        radius: 18,
        tint: color,
        tintStrength: .12,
        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 4),
        onTap: onTap,
        child: Column(children: [
          Icon(icon, color: color, size: 24),
          const SizedBox(height: 6),
          Text(label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600)),
        ]),
      );
}
