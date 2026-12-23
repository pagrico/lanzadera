import 'dart:async';

import 'package:flutter/material.dart';

import '../models.dart';
import '../theme.dart';
import 'audio_sheet.dart';
import 'home_screen.dart';

/// Barra gruesa para arrastrar (volumen): se toca en cualquier sitio.
class LzSlider extends StatelessWidget {
  final double value; // 0-100
  final ValueChanged<double>? onChanged;
  final IconData icon;
  final bool off;
  final VoidCallback onIcon;
  final String label;
  final double height;
  const LzSlider(
      {super.key,
      required this.value,
      required this.onChanged,
      required this.icon,
      required this.onIcon,
      required this.label,
      this.off = false,
      this.height = 56});

  @override
  Widget build(BuildContext context) => Semantics(
        slider: true,
        label: label,
        value: off ? 'silenciado' : '${value.round()} %',
        onIncrease: onChanged == null ? null : () => onChanged!((value + 5).clamp(0, 100)),
        onDecrease: onChanged == null ? null : () => onChanged!((value - 5).clamp(0, 100)),
        child: LayoutBuilder(builder: (_, c) {
          void at(double x) => onChanged?.call(((x - height) / (c.maxWidth - height) * 100).clamp(0, 100));
          final fill = height + (c.maxWidth - height) * value / 100;
          return GestureDetector(
            behavior: HitTestBehavior.opaque,
            onHorizontalDragUpdate: (d) => at(d.localPosition.dx),
            onTapUp: (d) => d.localPosition.dx < height ? onIcon() : at(d.localPosition.dx),
            child: Container(
              height: height,
              decoration: BoxDecoration(color: Lz.surfHi, borderRadius: BorderRadius.circular(height * .32)),
              clipBehavior: Clip.antiAlias,
              child: Stack(children: [
                Container(width: fill, color: off ? Lz.dim.withValues(alpha: .45) : Lz.text),
                SizedBox(
                    width: height,
                    height: height,
                    child: Icon(icon, size: height * .44, color: off ? Lz.red : Lz.bg)),
                Positioned(
                  left: height + 2,
                  right: 16,
                  top: 0,
                  bottom: 0,
                  child: _TwoTone(
                    split: fill - height - 2,
                    child: Row(children: [
                      Expanded(
                          child: Text(label,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontWeight: FontWeight.w700, color: Colors.white))),
                      Text(off ? 'Mudo' : '${value.round()}',
                          style: const TextStyle(
                              fontFamily: Lz.disp, fontSize: 20, fontWeight: FontWeight.w600, color: Colors.white)),
                    ]),
                  ),
                ),
              ]),
            ),
          );
        }),
      );
}

/// Pinta el texto oscuro sobre la parte llena de la barra y claro sobre la vacía.
class _TwoTone extends StatelessWidget {
  final double split;
  final Widget child;
  const _TwoTone({required this.split, required this.child});

  @override
  Widget build(BuildContext context) => ShaderMask(
        blendMode: BlendMode.srcIn,
        shaderCallback: (r) {
          final p = (split / r.width).clamp(0.0, 1.0);
          return LinearGradient(colors: const [Lz.bg, Lz.bg, Lz.text, Lz.text], stops: [0, p, p, 1]).createShader(r);
        },
        child: child,
      );
}

/// Volumen general, salida y micrófono, y el volumen de cada programa.
class SoundPanel extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  final bool mixer;
  const SoundPanel({super.key, required this.home, required this.state, this.mixer = false});

  @override
  State<SoundPanel> createState() => _SoundPanelState();
}

class _SoundPanelState extends State<SoundPanel> {
  late double _vol = widget.state.volume.clamp(0, 100).toDouble();
  late bool _muted = widget.state.muted;
  bool _micMuted = false;
  Timer? _send;
  DateTime _touched = DateTime(0); // lo que se acaba de mover manda sobre lo que diga el PC
  List<Map<String, dynamic>>? _apps;

  HomeScreenState get home => widget.home;

  @override
  void initState() {
    super.initState();
    home.live.addListener(_onLive);
  }

  @override
  void didUpdateWidget(SoundPanel old) {
    super.didUpdateWidget(old);
    if (old.state != widget.state && !widget.state.deck) {
      _vol = widget.state.volume.clamp(0, 100).toDouble();
      _muted = widget.state.muted;
    }
  }

  @override
  void dispose() {
    home.live.removeListener(_onLive);
    _send?.cancel();
    super.dispose();
  }

  void _onLive() {
    final l = home.live.value;
    if (l == null || !mounted || DateTime.now().difference(_touched) < const Duration(seconds: 2)) return;
    setState(() {
      if (l.volume >= 0) _vol = l.volume.toDouble();
      _muted = l.muted;
      _micMuted = l.micMuted;
    });
  }

  void _later(Future<dynamic> Function() f) {
    _touched = DateTime.now();
    _send?.cancel();
    _send = Timer(const Duration(milliseconds: 90), () => f().catchError((_) {}));
  }

  Future<void> _loadApps() async {
    final r = await home.run(() => home.api.action('mixer'));
    if (r is List && mounted) setState(() => _apps = [for (final a in r) Map<String, dynamic>.from(a as Map)]);
  }

  @override
  Widget build(BuildContext context) {
    final st = widget.state;
    return Bento(
      padding: const EdgeInsets.all(12),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        LzSlider(
          value: _vol,
          off: _muted,
          label: 'Volumen',
          icon: _muted ? Icons.volume_off_rounded : Icons.volume_up_rounded,
          onChanged: st.volume < 0
              ? null
              : (v) {
                  setState(() => (_vol = v, _muted = false));
                  _later(() => home.api.action('volume', v.round()));
                },
          onIcon: () async {
            _touched = DateTime.now();
            final m = await home.run(() => home.api.action('mute'));
            if (m is bool && mounted) setState(() => _muted = m);
          },
        ),
        const SizedBox(height: 6),
        AudioRow(home: home, state: st, input: false),
        AudioRow(
          home: home,
          state: st,
          input: true,
          trailing: !st.deck
              ? null
              : IconButton(
                  tooltip: _micMuted ? 'Activar el micrófono' : 'Silenciar el micrófono',
                  onPressed: () async {
                    _touched = DateTime.now();
                    final m = await home.run(() => home.api.action('micMute'));
                    if (m is bool && mounted) setState(() => _micMuted = m);
                  },
                  icon: Icon(_micMuted ? Icons.mic_off_rounded : Icons.mic_none_rounded,
                      color: _micMuted ? Lz.red : Lz.sub),
                ),
        ),
        if (widget.mixer && st.deck) ...[
          const Divider(height: 13),
          if (_apps == null)
            TextButton.icon(
                onPressed: _loadApps,
                icon: const Icon(Icons.graphic_eq_rounded),
                label: const Text('Volumen de cada programa'))
          else if (_apps!.isEmpty)
            const Padding(
                padding: EdgeInsets.all(12),
                child: Text('Ningún programa está usando el sonido ahora.', style: TextStyle(color: Lz.sub)))
          else
            for (final a in _apps!)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: LzSlider(
                  height: 46,
                  value: (a['volume'] as num).toDouble(),
                  off: a['muted'] == true,
                  label: '${a['name']}',
                  icon: a['muted'] == true
                      ? Icons.volume_off_rounded
                      : a['playing'] == true
                          ? Icons.graphic_eq_rounded
                          : Icons.volume_up_rounded,
                  onChanged: (v) {
                    setState(() => (a['volume'] = v.round(), a['muted'] = false));
                    _later(() => home.api.action('setMix', {'key': a['key'], 'volume': v.round(), 'mute': false}));
                  },
                  onIcon: () {
                    final m = a['muted'] != true;
                    setState(() => a['muted'] = m);
                    home.run(() => home.api.action('setMix', {'key': a['key'], 'mute': m}));
                  },
                ),
              ),
        ],
      ]),
    );
  }
}
