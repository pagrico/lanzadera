import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api.dart';
import '../demo.dart';
import '../models.dart';
import '../shortcuts.dart';
import '../theme.dart';
import 'about.dart';
import 'home_screen.dart';

/// Busca PCs con Lanzadera en la wifi y los empareja con el PIN que muestra el PC.
class ConnectScreen extends StatefulWidget {
  final String? message;
  const ConnectScreen({super.key, this.message});

  @override
  State<ConnectScreen> createState() => _ConnectScreenState();
}

class _ConnectScreenState extends State<ConnectScreen> {
  final List<PcInfo> _pcs = [];
  List<SavedPc> _saved = [];
  StreamSubscription<PcInfo>? _sub;
  bool _searching = false;
  bool _phoneVpn = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _search();
    PcStore.all().then((v) {
      if (mounted) setState(() => _saved = v);
    });
    if (!kIsWeb) {
      phoneVpnActive().then((v) {
        if (mounted) setState(() => _phoneVpn = v);
      });
    }
    if (widget.message != null) {
      WidgetsBinding.instance.addPostFrameCallback(
          (_) => ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(widget.message!))));
    }
  }

  @override
  void dispose() {
    _sub?.cancel();
    super.dispose();
  }

  void _search() {
    _sub?.cancel();
    // En el navegador (pruebas en el PC) no se puede buscar por UDP.
    if (kIsWeb) {
      setState(() => _error = 'En el navegador no se pueden buscar PCs automáticamente. '
          'Usa «Escribir la dirección a mano» con 127.0.0.1 (este mismo PC).');
      return;
    }
    setState(() {
      _pcs.clear();
      _searching = true;
      _error = null;
    });
    _sub = discoverPcs().listen(
      (pc) => setState(() => _pcs.add(pc)),
      onError: (e) => setState(() => _error = 'No se pudo buscar en la red: $e'),
      onDone: () {
        if (mounted) setState(() => _searching = false);
      },
    );
  }

  Future<void> _manual() async {
    final ctrl = TextEditingController(text: await PcStore.lastHost() ?? (kIsWeb ? '127.0.0.1' : '192.168.'));
    if (!mounted) return;
    final addr = await showDialog<String>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Conectar por dirección'),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text('La dirección aparece en el PC al pulsar «Conectar un móvil…» en el icono de la bandeja.',
              style: TextStyle(color: Lz.sub)),
          const SizedBox(height: 14),
          TextField(
            controller: ctrl,
            autofocus: true,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            decoration: const InputDecoration(labelText: 'IP del PC', hintText: '192.168.1.20'),
            onSubmitted: (v) => Navigator.pop(c, v),
          ),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c), child: const Text('Cancelar')),
          FilledButton(onPressed: () => Navigator.pop(c, ctrl.text), child: const Text('Conectar')),
        ],
      ),
    );
    if (addr == null || addr.trim().isEmpty) return;
    var host = addr.trim();
    var port = defaultPort;
    final i = host.lastIndexOf(':');
    if (i > 0) {
      port = int.tryParse(host.substring(i + 1)) ?? defaultPort;
      host = host.substring(0, i);
    }
    try {
      final pc = await LanzaderaApi.hello(host, port);
      if (mounted) _pair(pc);
    } on ApiException catch (e) {
      if (mounted) _snack(e.message);
    }
  }

  /// PC ya emparejado (por id o dirección), si lo hay.
  SavedPc? _savedFor(PcInfo pc) {
    for (final s in _saved) {
      if ((pc.id.isNotEmpty && s.id == pc.id) || s.host == pc.host) return s;
    }
    return null;
  }

  void _open(SavedPc pc) {
    PcStore.setCurrent(pc.id);
    Navigator.of(context)
        .pushAndRemoveUntil(MaterialPageRoute(builder: (_) => HomeScreen(api: LanzaderaApi(pc))), (_) => false);
  }

  Future<void> _tapFound(PcInfo pc) async {
    final s = _savedFor(pc);
    if (s == null) return _pair(pc);
    // Ya emparejado: se actualiza la dirección por si ha cambiado y se abre.
    s
      ..host = pc.host
      ..port = pc.port
      ..name = pc.name;
    await PcStore.save(s);
    if (mounted) _open(s);
  }

  Future<void> _pair(PcInfo pc) async {
    final pin = await showDialog<String>(context: context, builder: (_) => _PinDialog(pc: pc));
    if (pin == null || !mounted) return;
    try {
      final api = await LanzaderaApi.pair(pc, pin, await LzNative.deviceName());
      if (!mounted) return;
      HapticFeedback.mediumImpact();
      Navigator.of(context).pushAndRemoveUntil(MaterialPageRoute(builder: (_) => HomeScreen(api: api)), (_) => false);
    } on ApiException catch (e) {
      if (mounted) _snack(e.message);
    }
  }

  void _snack(String m) => ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(m)));

  Widget _pcTile({required String name, required String sub, required VoidCallback onTap, Widget? trailing}) =>
      Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: Bento(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
          onTap: onTap,
          child: Row(children: [
            Container(
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.primary.withValues(alpha: .18),
                borderRadius: BorderRadius.circular(14),
              ),
              child: const Icon(Icons.desktop_windows_rounded),
            ),
            const SizedBox(width: 14),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(name, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
                Text(sub, style: const TextStyle(color: Lz.sub, fontSize: 13)),
              ]),
            ),
            trailing ?? const Icon(Icons.chevron_right_rounded, color: Lz.dim),
          ]),
        ),
      );

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    final canPop = Navigator.of(context).canPop();
    return AmbientBackground(
      child: Scaffold(
        appBar: canPop ? AppBar() : null,
        body: SafeArea(
          child: RefreshIndicator(
            onRefresh: () async => _search(),
            child: Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 560),
                child: ListView(padding: const EdgeInsets.fromLTRB(20, 24, 20, 24), children: [
                  const Center(child: LzLogo(size: 96)),
                  const SizedBox(height: 16),
                  const Text('Lanzadera',
                      textAlign: TextAlign.center,
                      style: TextStyle(fontSize: 28, fontWeight: FontWeight.w800, letterSpacing: -.4)),
                  const SizedBox(height: 4),
                  const Text('Tu PC, desde el sofá', textAlign: TextAlign.center, style: TextStyle(color: Lz.sub)),
                  const SizedBox(height: 24),
                  Bento(
                    tint: accent,
                    tintStrength: .18,
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      const Text('En el PC', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
                      const SizedBox(height: 12),
                      for (final (n, t) in const [
                        ('1', 'Clic derecho en el icono de Lanzadera de la bandeja (junto al reloj).'),
                        ('2', 'Elige «Conectar un móvil…». Aparecerá un PIN de 6 cifras.'),
                        ('3', 'Aquí, toca tu PC y escribe el PIN.'),
                      ])
                        Padding(
                          padding: const EdgeInsets.only(bottom: 8),
                          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Container(
                              width: 24,
                              height: 24,
                              alignment: Alignment.center,
                              decoration: BoxDecoration(color: accent, shape: BoxShape.circle),
                              child: Text(n,
                                  style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 13, color: Colors.white)),
                            ),
                            const SizedBox(width: 12),
                            Expanded(child: Text(t, style: const TextStyle(height: 1.35))),
                          ]),
                        ),
                    ]),
                  ),
                  if (_phoneVpn) ...[const SizedBox(height: 10), const VpnHint()],
                  if (_saved.isNotEmpty) ...[
                    const SectionTitle('Tus PCs'),
                    for (final pc in _saved) _pcTile(name: pc.name, sub: pc.address, onTap: () => _open(pc)),
                  ],
                  SectionTitle('PCs en esta wifi',
                      trailing: _searching
                          ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                          : TextButton.icon(
                              onPressed: _search, icon: const Icon(Icons.refresh_rounded), label: const Text('Buscar'))),
                  for (final pc in _pcs)
                    _pcTile(
                      name: pc.name,
                      sub: '${pc.address}  ·  Lanzadera ${pc.version}',
                      onTap: () => _tapFound(pc),
                      trailing: _savedFor(pc) != null
                          ? Container(
                              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                              decoration: BoxDecoration(
                                  color: Lz.green.withValues(alpha: .15), borderRadius: BorderRadius.circular(20)),
                              child: const Text('Emparejado',
                                  style: TextStyle(color: Lz.green, fontSize: 12, fontWeight: FontWeight.w700)),
                            )
                          : null,
                    ),
                  if (!_searching && _pcs.isEmpty)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 16),
                      child: Text(
                        _error ??
                            'No se ha encontrado ningún PC.\n\nComprueba que el móvil y el PC están en la misma wifi y que '
                                'en el PC está activado «Control desde el móvil» (menú de la bandeja).',
                        textAlign: TextAlign.center,
                        style: const TextStyle(color: Lz.sub, height: 1.4),
                      ),
                    ),
                  const SizedBox(height: 8),
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(minimumSize: const Size.fromHeight(50)),
                    onPressed: _manual,
                    icon: const Icon(Icons.edit_location_alt_outlined),
                    label: const Text('Escribir la dirección a mano'),
                  ),
                  const SizedBox(height: 10),
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(minimumSize: const Size.fromHeight(50)),
                    onPressed: () => Navigator.of(context).pushAndRemoveUntil(
                        MaterialPageRoute(builder: (_) => HomeScreen(api: DemoApi())), (_) => false),
                    icon: const Icon(Icons.play_circle_outline_rounded),
                    label: const Text('Probar sin PC'),
                  ),
                  const SizedBox(height: 14),
                  const Text('Necesitas Lanzadera en un PC con Windows. Es gratis: github.com/pagrico/lanzadera',
                      textAlign: TextAlign.center, style: TextStyle(color: Lz.sub, fontSize: 13, height: 1.4)),
                  TextButton(onPressed: () => showPrivacy(context), child: const Text('Política de privacidad')),
                ]),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _PinDialog extends StatefulWidget {
  final PcInfo pc;
  const _PinDialog({required this.pc});

  @override
  State<_PinDialog> createState() => _PinDialogState();
}

class _PinDialogState extends State<_PinDialog> {
  final _ctrl = TextEditingController();

  @override
  Widget build(BuildContext context) {
    final ok = _ctrl.text.length == 6;
    return AlertDialog(
      title: Text('Emparejar con ${widget.pc.name}'),
      content: Column(mainAxisSize: MainAxisSize.min, children: [
        const Text('Escribe el PIN que muestra el PC.', style: TextStyle(color: Lz.sub)),
        const SizedBox(height: 16),
        TextField(
          controller: _ctrl,
          autofocus: true,
          maxLength: 6,
          textAlign: TextAlign.center,
          keyboardType: TextInputType.number,
          inputFormatters: [FilteringTextInputFormatter.digitsOnly],
          style: const TextStyle(fontSize: 32, letterSpacing: 10, fontWeight: FontWeight.bold),
          decoration: const InputDecoration(counterText: '', hintText: '······'),
          onChanged: (v) {
            setState(() {});
            if (v.length == 6) Navigator.pop(context, v);
          },
        ),
      ]),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancelar')),
        FilledButton(onPressed: ok ? () => Navigator.pop(context, _ctrl.text) : null, child: const Text('Emparejar')),
      ],
    );
  }
}
