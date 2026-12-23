import 'package:flutter/material.dart';

import '../models.dart';
import '../shortcuts.dart';
import '../theme.dart';
import 'about.dart';
import 'home_screen.dart';
import 'sound_panel.dart';
import 'update_card.dart';

/// PC: reproductor, sonido, atajos de Windows, energía y la propia app.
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
  final _version = LzNative.version();
  HomeScreenState get home => widget.home;

  Future<void> _confirm(String title, String text, String action, {Object? value}) async {
    if (await home.confirm(title, text)) home.run(() => home.api.action(action, value), done: 'Hecho');
  }

  Future<void> _timer(String action, int minutes) async {
    await home.run(() => home.api.action('powerTimer', {'action': action, 'minutes': minutes}),
        done: minutes == 0 ? 'Temporizador cancelado' : 'Temporizador puesto');
    home.pollLive();
  }

  void _pickTimer() => showModalBottomSheet<void>(
        context: context,
        showDragHandle: true,
        builder: (c) => SafeArea(child: TimerPicker(onPick: (a, m) {
                  Navigator.pop(c);
                  _timer(a, m);
                })),
      );

  @override
  Widget build(BuildContext context) {
    final pc = home.api.pcName;
    return ListView(padding: const EdgeInsets.fromLTRB(16, 0, 16, 24), children: [
      const SectionTitle('Reproductor'),
      Bento(
        child: Row(mainAxisAlignment: MainAxisAlignment.spaceEvenly, children: [
          _CircleBtn(icon: Icons.skip_previous_rounded, label: 'Anterior', onTap: () => home.run(() => home.api.action('prev'))),
          _CircleBtn(
              icon: Icons.play_arrow_rounded,
              label: 'Reproducir o pausar',
              big: true,
              onTap: () => home.run(() => home.api.action('play'))),
          _CircleBtn(icon: Icons.skip_next_rounded, label: 'Siguiente', onTap: () => home.run(() => home.api.action('next'))),
        ]),
      ),
      const SectionTitle('Sonido'),
      SoundPanel(home: home, state: widget.state, mixer: true),
      const SizedBox(height: 10),
      ValueListenableBuilder(
        valueListenable: home.live,
        builder: (_, l, _) {
          final on = l?.padMouse ?? widget.state.padMouse;
          return Bento(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
            child: SwitchListTile(
              title: const Text('Ratón con el mando', style: TextStyle(fontWeight: FontWeight.w700)),
              subtitle: const Text('El mando de Xbox maneja Windows'),
              secondary: Icon(Icons.sports_esports_rounded, color: on ? Lz.green : Lz.sub),
              value: on,
              onChanged: (v) async {
                await home.run(() => home.api.action('padMouse', v));
                widget.state.deck ? home.pollLive() : home.refresh();
              },
            ),
          );
        },
      ),
      const SectionTitle('Atajos'),
      // Recuadros de alto fijo: no crecen con el ancho de la pantalla.
      GridView(
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
          maxCrossAxisExtent: 190,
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
      if (widget.state.deck)
        ValueListenableBuilder(
          valueListenable: home.live,
          builder: (_, l, _) {
            final at = l?.timerAt;
            final hm = at == null ? '' : '${at.hour}:${'${at.minute}'.padLeft(2, '0')}';
            return Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Bento(
                tint: at == null ? null : Lz.amber,
                onTap: at == null ? _pickTimer : null,
                child: Row(children: [
                  const Icon(Icons.timer_rounded, color: Lz.amber),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(at == null ? 'Apagar dentro de un rato' : 'Se ${l!.timerSleep ? 'suspenderá' : 'apagará'} a las $hm',
                          style: const TextStyle(fontWeight: FontWeight.w700)),
                      Text(at == null ? 'Para dormirte viendo una serie' : 'El PC avisa un minuto antes',
                          style: const TextStyle(color: Lz.sub, fontSize: 13)),
                    ]),
                  ),
                  at == null
                      ? const Icon(Icons.chevron_right_rounded, color: Lz.dim)
                      : TextButton(onPressed: () => _timer('', 0), child: const Text('Cancelar')),
                ]),
              ),
            );
          },
        ),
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
      const SectionTitle('Esta app'),
      const UpdateCard(),
      const SizedBox(height: 10),
      Bento(
        onTap: home.shortcutsSheet,
        child: const Row(children: [
          Icon(Icons.widgets_rounded),
          SizedBox(width: 14),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text('Widgets y atajos', style: TextStyle(fontWeight: FontWeight.w700)),
              Text('El PC desde la pantalla de inicio del móvil', style: TextStyle(color: Lz.sub, fontSize: 13)),
            ]),
          ),
          Icon(Icons.chevron_right_rounded, color: Lz.dim),
        ]),
      ),
      const SizedBox(height: 6),
      TextButton(
        onPressed: () => showPrivacy(context),
        child: FutureBuilder(
          future: _version,
          builder: (_, v) => Text('Lanzadera ${v.data ?? ''}  ·  Política de privacidad'),
        ),
      ),
    ]);
  }
}

class _CircleBtn extends StatelessWidget {
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final bool big;
  const _CircleBtn({required this.icon, required this.label, required this.onTap, this.big = false});

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: label,
      onPressed: onTap,
      style: IconButton.styleFrom(
        fixedSize: Size.square(big ? 72 : 58),
        backgroundColor: big ? Lz.text : Lz.surfHi,
        foregroundColor: big ? Lz.bg : Lz.text,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(big ? 24 : 20)),
      ),
      icon: Icon(icon, size: big ? 38 : 28),
    );
  }
}

/// Elegir cuándo y cómo se apaga el PC. También lo usa el editor del Deck.
class TimerPicker extends StatefulWidget {
  final void Function(String action, int minutes) onPick;
  const TimerPicker({super.key, required this.onPick});

  @override
  State<TimerPicker> createState() => _TimerPickerState();
}

class _TimerPickerState extends State<TimerPicker> {
  bool _sleep = false;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Text('Apagar dentro de un rato', style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 14),
          SegmentedButton<bool>(
            showSelectedIcon: false,
            segments: const [
              ButtonSegment(value: false, label: Text('Apagar')),
              ButtonSegment(value: true, label: Text('Suspender')),
            ],
            selected: {_sleep},
            onSelectionChanged: (s) => setState(() => _sleep = s.first),
          ),
          const SizedBox(height: 14),
          Wrap(spacing: 10, runSpacing: 10, children: [
            for (final m in const [15, 30, 45, 60, 90, 120, 180])
              ActionChip(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
                label: Text(m < 60 ? '$m min' : '${m ~/ 60} h${m % 60 == 0 ? '' : ' ${m % 60} min'}'),
                onPressed: () => widget.onPick(_sleep ? 'sleep' : 'shutdown', m),
              ),
          ]),
        ]),
      );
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
