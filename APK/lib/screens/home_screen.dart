import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../api.dart';
import '../models.dart';
import '../shortcuts.dart';
import '../theme.dart';
import 'connect_screen.dart';
import 'dashboard_tab.dart';
import 'library_tab.dart';
import 'mouse_pane.dart';
import 'remote_tab.dart';

/// Pantalla principal: inicio, biblioteca, ratón y sistema, con el menú rápido en el centro.
class HomeScreen extends StatefulWidget {
  final LanzaderaApi api;
  const HomeScreen({super.key, required this.api});

  @override
  State<HomeScreen> createState() => HomeScreenState();
}

const _tabs = ['inicio', 'biblioteca', 'raton', 'sistema'];

class HomeScreenState extends State<HomeScreen> with WidgetsBindingObserver {
  RemoteState? _state;
  String? _error;
  bool _loading = false;
  bool _searching = false; // buscando el PC en la wifi tras perderlo
  bool _phoneVpn = false;
  int _tab = 0;

  LanzaderaApi get api => widget.api;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    LzShortcuts.pendingTab.addListener(_onShortcut);
    _onShortcut();
    refresh();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    LzShortcuts.pendingTab.removeListener(_onShortcut);
    api.close();
    super.dispose();
  }

  /// Un acceso directo del icono pide abrir una pestaña.
  void _onShortcut() {
    final t = LzShortcuts.pendingTab.value;
    if (t == null) return;
    LzShortcuts.pendingTab.value = null;
    // «mando» era la pestaña que ahora es Sistema (accesos directos antiguos).
    final i = _tabs.indexOf(t == 'mando' ? 'sistema' : t);
    if (i >= 0) setState(() => _tab = i);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) refresh();
  }

  Future<void> refresh() async {
    if (_loading) return;
    setState(() => _loading = true);
    try {
      await _loadState();
    } on ApiException catch (e) {
      if (e.unauthorized) return _lostPairing();
      var err = e;
      // Puede que el router le haya dado otra IP al PC: se busca en la wifi.
      if (e.network && mounted) {
        setState(() => _searching = true);
        final moved = await api.relocate();
        if (mounted) setState(() => _searching = false);
        if (moved) {
          try {
            await _loadState();
            toast('${api.pcName} estaba en otra dirección: ${api.host}');
            return;
          } on ApiException catch (e2) {
            err = e2;
          }
        }
      }
      final vpn = await phoneVpnActive();
      if (mounted) setState(() => (_error = err.message, _phoneVpn = vpn));
    } finally {
      if (mounted) setState(() => (_loading = false, _searching = false));
    }
  }

  Future<void> _loadState() async {
    final st = await api.state();
    if (mounted) setState(() => (_state = st, _error = null, _phoneVpn = false));
  }

  /// El PC ha contestado «no te conozco». Antes de darlo por perdido se
  /// comprueba que quien contesta es de verdad este PC (al reiniciar, el
  /// router puede dar su IP a otro equipo) y se repite una vez por si
  /// Lanzadera acaba de arrancar. Nunca se borra el PC guardado: solo se
  /// quita con «Desconectar».
  bool _checkingPairing = false;
  Future<void> _lostPairing() async {
    if (_checkingPairing) return;
    _checkingPairing = true;
    try {
      final info = await LanzaderaApi.hello(api.host, api.port);
      final samePc = info.id.isEmpty || info.id == api.pc.id || api.pc.id == api.pc.host;
      if (!samePc) {
        if (await api.relocate()) {
          await _loadState();
          return;
        }
        if (mounted) setState(() => _error = '${api.pcName} no está ahora en ${api.host}. Enciéndelo y vuelve a intentarlo.');
        return;
      }
      await Future.delayed(const Duration(seconds: 3));
      await _loadState();
      return;
    } on ApiException catch (e) {
      if (!e.unauthorized) {
        if (mounted) setState(() => _error = e.message);
        return;
      }
    } catch (_) {
      return;
    } finally {
      _checkingPairing = false;
    }
    if (!mounted) return;
    Navigator.of(context).pushAndRemoveUntil(
        MaterialPageRoute(
            builder: (_) => ConnectScreen(message: '${api.pcName} no reconoce este móvil. Vuelve a emparejarlo (sigue guardado en la lista).')),
        (_) => false);
  }

  void _openPc(SavedPc pc) {
    PcStore.setCurrent(pc.id);
    Navigator.of(context)
        .pushAndRemoveUntil(MaterialPageRoute(builder: (_) => HomeScreen(api: LanzaderaApi(pc))), (_) => false);
  }

  /// Ejecuta una orden en el PC mostrando el error si falla.
  Future<T?> run<T>(Future<T> Function() f, {String? done}) async {
    HapticFeedback.selectionClick();
    try {
      final r = await f();
      if (done != null) toast(done);
      return r;
    } on ApiException catch (e) {
      if (e.unauthorized) {
        _lostPairing();
      } else {
        toast(e.message, error: true);
      }
      return null;
    }
  }

  /// Abre (o cierra) el menú rápido en la pantalla del PC.
  Future<void> quickMenu() async {
    HapticFeedback.mediumImpact();
    await run(() => api.action('quick'), done: 'Menú rápido en ${api.pcName}');
  }

  void toast(String m, {bool error = false}) {
    if (!mounted) return;
    final sm = ScaffoldMessenger.of(context);
    sm.hideCurrentSnackBar();
    sm.showSnackBar(SnackBar(
      content: Row(children: [
        Icon(error ? Icons.error_outline : Icons.check_circle_outline, color: error ? Lz.red : Lz.green, size: 20),
        const SizedBox(width: 10),
        Expanded(child: Text(m)),
      ]),
      duration: Duration(milliseconds: error ? 4000 : 1600),
    ));
  }

  // --- Hojas -----------------------------------------------------------------

  /// Lista de PCs emparejados para cambiar de uno a otro.
  Future<void> _switchPc() async {
    final pcs = await PcStore.all();
    if (!mounted) return;
    showModalBottomSheet(
      context: context,
      showDragHandle: true,
      builder: (c) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(8, 0, 8, 12),
              child: Text('Tus PCs', style: Theme.of(c).textTheme.titleLarge),
            ),
            for (final pc in pcs)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Bento(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                  tint: pc.id == api.pc.id ? Theme.of(c).colorScheme.primary : null,
                  selected: pc.id == api.pc.id,
                  onTap: () {
                    Navigator.pop(c);
                    if (pc.id != api.pc.id) _openPc(pc);
                  },
                  child: Row(children: [
                    const Icon(Icons.desktop_windows_rounded, size: 28),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text(pc.name, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
                        Text(pc.address, style: const TextStyle(color: Lz.sub, fontSize: 13)),
                      ]),
                    ),
                    Icon(pc.id == api.pc.id ? Icons.check_circle : Icons.chevron_right,
                        color: pc.id == api.pc.id ? Theme.of(c).colorScheme.primary : Lz.dim),
                  ]),
                ),
              ),
            const SizedBox(height: 4),
            OutlinedButton.icon(
              style: OutlinedButton.styleFrom(minimumSize: const Size.fromHeight(50)),
              onPressed: () {
                Navigator.pop(c);
                Navigator.of(context).push(MaterialPageRoute(builder: (_) => const ConnectScreen()));
              },
              icon: const Icon(Icons.add),
              label: const Text('Añadir otro PC'),
            ),
          ]),
        ),
      ),
    );
  }

  /// Cómo abrir el menú rápido sin entrar en la app.
  void _shortcutsSheet() {
    showModalBottomSheet(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (c) {
        final accent = Theme.of(context).colorScheme.primary;
        Widget step(IconData icon, String title, String text, {Widget? action}) => Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Bento(
                padding: const EdgeInsets.all(16),
                child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Icon(icon, color: accent),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(title, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15)),
                      const SizedBox(height: 4),
                      Text(text, style: const TextStyle(color: Lz.sub, height: 1.35)),
                      if (action != null) ...[const SizedBox(height: 10), action],
                    ]),
                  ),
                ]),
              ),
            );
        return SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(8, 0, 8, 4),
                child: Text('Atajos del menú rápido', style: Theme.of(c).textTheme.titleLarge),
              ),
              const Padding(
                padding: EdgeInsets.fromLTRB(8, 0, 8, 14),
                child: Text('Abre el menú rápido en el PC sin entrar en la app.', style: TextStyle(color: Lz.sub)),
              ),
              step(Icons.toggle_on_outlined, 'Ajustes rápidos',
                  'Un botón «Menú rápido» en la cortina de notificaciones, junto al wifi y la linterna.',
                  action: FilledButton.tonalIcon(
                    onPressed: () async {
                      final hint = await LzShortcuts.addQuickSettingsTile();
                      if (hint != null && c.mounted) {
                        showDialog(
                          context: c,
                          builder: (d) => AlertDialog(
                            title: const Text('Añadir a ajustes rápidos'),
                            content: Text(hint),
                            actions: [TextButton(onPressed: () => Navigator.pop(d), child: const Text('Entendido'))],
                          ),
                        );
                      }
                    },
                    icon: const Icon(Icons.add),
                    label: const Text('Añadir botón'),
                  )),
              step(Icons.add_to_home_screen, 'Icono en la pantalla de inicio',
                  'Un icono que solo abre el menú rápido del PC.',
                  action: FilledButton.tonalIcon(
                    onPressed: () async {
                      final ok = await LzShortcuts.pinHomeShortcut();
                      if (!ok) toast('Este móvil no permite añadirlo desde aquí', error: true);
                    },
                    icon: const Icon(Icons.add),
                    label: const Text('Añadir icono'),
                  )),
              step(Icons.touch_app_outlined, 'Mantener pulsado el icono de Lanzadera',
                  'Aparecen «Menú rápido», «Ratón» y «Sistema». También puedes arrastrarlos a la pantalla de inicio.'),
            ]),
          ),
        );
      },
    );
  }

  Future<void> _disconnect() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Desconectar'),
        content: Text('Este móvil dejará de estar emparejado con ${api.pcName}.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Cancelar')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Desconectar')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await api.unpair();
    } catch (_) {}
    await PcStore.remove(api.pc.id);
    final rest = await PcStore.all();
    if (!mounted) return;
    if (rest.isNotEmpty) {
      _openPc(rest.first);
    } else {
      Navigator.of(context).pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const ConnectScreen()), (_) => false);
    }
  }

  // --- Interfaz --------------------------------------------------------------

  @override
  Widget build(BuildContext context) {
    final st = _state;
    final accent = st?.accent ?? Lz.accent;
    final online = _error == null && st != null;

    final Widget body;
    if (st == null) {
      body = _searching
          ? _Searching(name: api.pcName)
          : _error == null
              ? const Center(child: CircularProgressIndicator())
              : _ErrorView(message: _error!, phoneVpn: _phoneVpn, onRetry: refresh, onSwitch: _switchPc);
    } else {
      body = IndexedStack(index: _tab, children: [
        DashboardTab(home: this, state: st),
        LibraryTab(home: this, items: st.items),
        Center(
          child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 600), child: MousePane(home: this)),
        ),
        SystemTab(home: this, state: st),
      ]);
    }

    return Theme(
      data: buildTheme(accent),
      child: AmbientBackground(
        accent: accent,
        child: Scaffold(
          body: SafeArea(
            bottom: false,
            child: Column(children: [
              _TopBar(
                name: api.pcName,
                online: online,
                loading: _loading,
                onSwitch: _switchPc,
                onRefresh: refresh,
                onMenu: (v) {
                  switch (v) {
                    case 'show':
                      run(() => api.action('show'), done: 'Abriendo Lanzadera en el PC');
                    case 'tv':
                      run(() => api.action('tv'), done: 'Lanzadera a pantalla completa');
                    case 'minimize':
                      run(() => api.action('minimize'));
                    case 'shortcuts':
                      _shortcutsSheet();
                    case 'switch':
                      _switchPc();
                    case 'disconnect':
                      _disconnect();
                  }
                },
              ),
              Expanded(child: body),
            ]),
          ),
          bottomNavigationBar: _NavCapsule(
            index: _tab,
            enabled: st != null,
            onSelect: (i) {
              HapticFeedback.selectionClick();
              setState(() => _tab = i);
            },
            onQuick: quickMenu,
            onQuickLong: _shortcutsSheet,
          ),
        ),
      ),
    );
  }
}

class _TopBar extends StatelessWidget {
  final String name;
  final bool online, loading;
  final VoidCallback onSwitch, onRefresh;
  final void Function(String) onMenu;
  const _TopBar({
    required this.name,
    required this.online,
    required this.loading,
    required this.onSwitch,
    required this.onRefresh,
    required this.onMenu,
  });

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 4, 4),
      child: Row(children: [
        const LzLogo(size: 36),
        const SizedBox(width: 10),
        // Tocar el PC = cambiar de PC
        Expanded(
          child: Align(
            alignment: Alignment.centerLeft,
            child: InkWell(
            borderRadius: BorderRadius.circular(14),
            onTap: onSwitch,
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                Row(mainAxisSize: MainAxisSize.min, children: [
                  Flexible(
                    child: Text(name,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w800, letterSpacing: -.2)),
                  ),
                  const Icon(Icons.expand_more_rounded, color: Lz.sub),
                ]),
                Row(mainAxisSize: MainAxisSize.min, children: [
                  Container(
                    width: 7,
                    height: 7,
                    decoration: BoxDecoration(
                      color: online ? Lz.green : Lz.red,
                      shape: BoxShape.circle,
                      boxShadow: [BoxShadow(color: (online ? Lz.green : Lz.red).withValues(alpha: .6), blurRadius: 6)],
                    ),
                  ),
                  const SizedBox(width: 6),
                  Text(online ? 'Conectado' : 'Sin conexión', style: const TextStyle(color: Lz.sub, fontSize: 12.5)),
                ]),
              ]),
            ),
          ),
          ),
        ),
        IconButton(
          tooltip: 'Actualizar',
          onPressed: loading ? null : onRefresh,
          icon: loading
              ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
              : const Icon(Icons.refresh_rounded),
        ),
        PopupMenuButton<String>(
          icon: const Icon(Icons.more_vert_rounded),
          onSelected: onMenu,
          itemBuilder: (_) => const [
            PopupMenuItem(value: 'show', child: ListTile(leading: Icon(Icons.open_in_new), title: Text('Abrir Lanzadera'))),
            PopupMenuItem(value: 'tv', child: ListTile(leading: Icon(Icons.tv), title: Text('Lanzadera en modo TV'))),
            PopupMenuItem(value: 'minimize', child: ListTile(leading: Icon(Icons.minimize), title: Text('Minimizar Lanzadera'))),
            PopupMenuDivider(),
            PopupMenuItem(value: 'shortcuts', child: ListTile(leading: Icon(Icons.bolt), title: Text('Atajos del menú rápido'))),
            PopupMenuItem(value: 'switch', child: ListTile(leading: Icon(Icons.swap_horiz), title: Text('Cambiar de PC'))),
            PopupMenuItem(value: 'disconnect', child: ListTile(leading: Icon(Icons.link_off), title: Text('Desconectar este móvil'))),
          ],
        ),
      ]),
    );
  }
}

/// Barra inferior flotante tipo cápsula con el menú rápido en el centro.
class _NavCapsule extends StatelessWidget {
  final int index;
  final bool enabled;
  final ValueChanged<int> onSelect;
  final VoidCallback onQuick, onQuickLong;
  const _NavCapsule({
    required this.index,
    required this.enabled,
    required this.onSelect,
    required this.onQuick,
    required this.onQuickLong,
  });

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    Widget item(int i, IconData icon, IconData sel, String label) {
      final on = i == index;
      return Expanded(
        child: InkResponse(
          onTap: enabled ? () => onSelect(i) : null,
          radius: 36,
          child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
            AnimatedContainer(
              duration: const Duration(milliseconds: 220),
              curve: Curves.easeOutCubic,
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
              decoration: BoxDecoration(
                color: on ? accent.withValues(alpha: .22) : Colors.transparent,
                borderRadius: BorderRadius.circular(20),
              ),
              child: Icon(on ? sel : icon, color: on ? Lz.text : Lz.dim, size: 24),
            ),
            const SizedBox(height: 4),
            Text(label,
                style: TextStyle(
                    fontSize: 11.5, fontWeight: on ? FontWeight.w700 : FontWeight.w500, color: on ? Lz.text : Lz.dim)),
          ]),
        ),
      );
    }

    return SafeArea(
      top: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
        child: SizedBox(
          height: 76,
          child: Stack(clipBehavior: Clip.none, alignment: Alignment.center, children: [
            Positioned.fill(
              top: 6,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(30),
                child: BackdropFilter(
                  filter: ImageFilter.blur(sigmaX: 18, sigmaY: 18),
                  child: Container(
                    decoration: BoxDecoration(
                      color: Lz.surfTop.withValues(alpha: .82),
                      borderRadius: BorderRadius.circular(30),
                      border: Border.all(color: Lz.border),
                    ),
                    child: Row(children: [
                      item(0, Icons.space_dashboard_outlined, Icons.space_dashboard_rounded, 'Inicio'),
                      item(1, Icons.grid_view_outlined, Icons.grid_view_rounded, 'Biblioteca'),
                      const SizedBox(width: 76),
                      item(2, Icons.mouse_outlined, Icons.mouse_rounded, 'Ratón'),
                      item(3, Icons.tune_outlined, Icons.tune_rounded, 'Sistema'),
                    ]),
                  ),
                ),
              ),
            ),
            // Menú rápido: el botón protagonista
            Positioned(
              top: -14,
              child: Tooltip(
                message: 'Menú rápido del PC (mantén pulsado para ver atajos)',
                child: GestureDetector(
                  onLongPress: onQuickLong,
                  // El brillo va en una capa redonda por debajo: dentro del
                  // Material quedaba recortado en cuadrado.
                  child: DecoratedBox(
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      boxShadow: [
                        BoxShadow(color: accent.withValues(alpha: .5), blurRadius: 20, spreadRadius: -4),
                        const BoxShadow(color: Color(0x99000000), blurRadius: 10, offset: Offset(0, 4)),
                      ],
                    ),
                    child: Container(
                      width: 66,
                      height: 66,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        gradient: LinearGradient(
                          begin: Alignment.topLeft,
                          end: Alignment.bottomRight,
                          colors: [Color.lerp(accent, Colors.white, .15)!, Color.lerp(accent, Lz.blue, .55)!],
                        ),
                        border: Border.all(color: Colors.white.withValues(alpha: .18), width: 1.5),
                      ),
                      child: Material(
                        type: MaterialType.transparency,
                        shape: const CircleBorder(),
                        clipBehavior: Clip.antiAlias,
                        child: InkWell(
                          onTap: enabled ? onQuick : null,
                          child: const Icon(Icons.apps_rounded, color: Colors.white, size: 30),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ]),
        ),
      ),
    );
  }
}

class _Searching extends StatelessWidget {
  final String name;
  const _Searching({required this.name});

  @override
  Widget build(BuildContext context) => Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const CircularProgressIndicator(),
          const SizedBox(height: 20),
          Text('Buscando $name en la wifi…', style: const TextStyle(color: Lz.sub)),
        ]),
      );
}

class _ErrorView extends StatelessWidget {
  final String message;
  final bool phoneVpn;
  final VoidCallback onRetry, onSwitch;
  const _ErrorView({required this.message, required this.phoneVpn, required this.onRetry, required this.onSwitch});

  @override
  Widget build(BuildContext context) => Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(32),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Container(
              width: 84,
              height: 84,
              decoration: BoxDecoration(color: Lz.red.withValues(alpha: .12), shape: BoxShape.circle),
              child: const Icon(Icons.wifi_off_rounded, size: 40, color: Lz.red),
            ),
            const SizedBox(height: 20),
            Text(message, textAlign: TextAlign.center, style: const TextStyle(fontSize: 15, height: 1.4)),
            if (phoneVpn) ...[const SizedBox(height: 16), const VpnHint()],
            const SizedBox(height: 24),
            FilledButton.icon(
              style: FilledButton.styleFrom(minimumSize: const Size(200, 50)),
              onPressed: onRetry,
              icon: const Icon(Icons.refresh),
              label: const Text('Reintentar'),
            ),
            const SizedBox(height: 8),
            TextButton.icon(onPressed: onSwitch, icon: const Icon(Icons.swap_horiz), label: const Text('Cambiar de PC')),
          ]),
        ),
      );
}

/// Aviso cuando el móvil tiene una VPN activa.
class VpnHint extends StatelessWidget {
  const VpnHint({super.key});

  @override
  Widget build(BuildContext context) => const Bento(
        tint: Lz.amber,
        tintStrength: .14,
        padding: EdgeInsets.all(14),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Icon(Icons.vpn_lock, color: Lz.amber),
          SizedBox(width: 12),
          Expanded(
            child: Text('Tienes una VPN activa en el móvil y puede impedir llegar al PC. '
                'Desactívala, o en sus ajustes permite el «acceso a la red local» (LAN).'),
          ),
        ]),
      );
}
