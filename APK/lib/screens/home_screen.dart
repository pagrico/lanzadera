import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../api.dart';
import '../deck.dart';
import '../models.dart';
import '../shortcuts.dart';
import '../theme.dart';
import '../updater.dart';
import 'connect_screen.dart';
import 'dashboard_tab.dart';
import 'deck_tab.dart';
import 'library_tab.dart';
import 'mouse_pane.dart';
import 'remote_tab.dart';

/// Pantalla principal: inicio, biblioteca, ratón y PC, con el Deck en el centro.
class HomeScreen extends StatefulWidget {
  final LanzaderaApi api;
  const HomeScreen({super.key, required this.api});

  @override
  State<HomeScreen> createState() => HomeScreenState();
}

/// Teclas del widget «Mando».
final _remoteKeys = [
  DeckKey(label: 'Menú rápido', icon: 'apps', color: Lz.accent, steps: [const DeckStep('quick')]),
  DeckKey(label: 'Anterior', icon: 'prev', color: Lz.green, steps: [const DeckStep('prev')]),
  DeckKey(label: 'Pausa', icon: 'play', color: Lz.green, steps: [const DeckStep('play')]),
  DeckKey(label: 'Siguiente', icon: 'next', color: Lz.green, steps: [const DeckStep('next')]),
  DeckKey(label: 'Micrófono', icon: 'mic_off', color: Lz.red, steps: [const DeckStep('micMute')]),
  DeckKey(label: 'Bajar', icon: 'volume_down', color: Lz.teal, steps: [const DeckStep('voldown')]),
  DeckKey(label: 'Subir', icon: 'volume_up', color: Lz.teal, steps: [const DeckStep('volup')]),
  DeckKey(label: 'Silencio', icon: 'mute', color: Lz.red, steps: [const DeckStep('mute')]),
];

const _tabs = ['inicio', 'biblioteca', 'deck', 'raton', 'sistema'];

class HomeScreenState extends State<HomeScreen> with WidgetsBindingObserver {
  RemoteState? _state;
  String? _error;
  bool _loading = false;
  bool _searching = false; // buscando el PC en la wifi tras perderlo
  bool _phoneVpn = false;
  int _tab = 0;

  /// Lo que cambia a menudo (volumen, modo, juego abierto, carga del PC…).
  final live = ValueNotifier<LiveState?>(null);
  Timer? _liveTimer;
  bool _liveBusy = false;
  int _liveMisses = 0;

  Deck? deck; // null hasta que se carga
  Color? _glow; // color del arte del juego principal
  String _glowFrom = '';
  final heroScroll = ValueNotifier<double>(0); // desplazamiento de Inicio, para el fondo

  LanzaderaApi get api => widget.api;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    LzNative.pendingTab.addListener(_onShortcut);
    _onShortcut();
    refresh();
    _liveTimer = Timer.periodic(const Duration(seconds: 3), (_) => pollLive());
    if (LzNative.available) Updater.instance.autoCheck();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    LzNative.pendingTab.removeListener(_onShortcut);
    _liveTimer?.cancel();
    live.dispose();
    heroScroll.dispose();
    api.close();
    super.dispose();
  }

  /// Un acceso directo del icono pide abrir una pestaña.
  void _onShortcut() {
    final t = LzNative.pendingTab.value;
    if (t == null) return;
    LzNative.pendingTab.value = null;
    // «mando» era la pestaña que ahora es Sistema (accesos directos antiguos).
    final i = _tabs.indexOf(t == 'mando' ? 'sistema' : t);
    if (i >= 0) setState(() => _tab = i);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      refresh();
      _liveTimer ??= Timer.periodic(const Duration(seconds: 3), (_) => pollLive());
    } else if (state == AppLifecycleState.paused) {
      _liveTimer?.cancel(); // en segundo plano no se gasta batería
      _liveTimer = null;
    }
  }

  Future<void> pollLive() async {
    if (_liveBusy || _state?.deck != true || _loading) return;
    _liveBusy = true;
    try {
      final l = await api.live();
      if (!mounted) return;
      live.value = l;
      _liveMisses = 0;
      if (_error != null) refresh(); // ha vuelto
    } on ApiException catch (e) {
      // Dos fallos seguidos: se ha apagado o se ha perdido la wifi.
      if (mounted && e.network && ++_liveMisses == 2) setState(() => _error = e.message);
    } catch (_) {
    } finally {
      _liveBusy = false;
    }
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
    if (!mounted) return;
    setState(() => (_state = st, _error = null, _phoneVpn = false));
    if (st.macs.isNotEmpty && st.macs.join() != api.pc.macs.join()) {
      api.pc.macs = st.macs;
      PcStore.save(api.pc);
    }
    unawaited(_pickGlow());
    unawaited(_loadDeck());
    unawaited(pollLive());
  }

  /// Juego de la portada: el que está abierto, el último o un favorito.
  LibItem? get heroGame {
    final st = _state;
    if (st == null) return null;
    for (final id in live.value?.playing.keys ?? const <String>[]) {
      final it = st.item(id);
      if (it != null) return it;
    }
    final games = st.items.where((i) => i.isGame).toList();
    if (games.isEmpty) return null;
    games.sort((a, b) => b.lastPlayed.compareTo(a.lastPlayed));
    return games.first.lastPlayed > 0 ? games.first : games.firstWhere((g) => g.favorite, orElse: () => games.first);
  }

  /// El color dominante del arte ilumina toda la app, como en el PC.
  Future<void> _pickGlow() async {
    final it = heroGame;
    final img = it == null ? '' : (it.cover.isNotEmpty ? it.cover : it.hero);
    if (img == _glowFrom) return;
    _glowFrom = img;
    Color? c;
    if (img.isNotEmpty) {
      try {
        c = (await ColorScheme.fromImageProvider(
                provider: ResizeImage(NetworkImage(api.imageUrl(img), headers: api.authHeaders), width: 96),
                brightness: Brightness.dark,
                dynamicSchemeVariant: DynamicSchemeVariant.vibrant))
            .primary;
        // El tono que da Material es pastel; como luz hace falta con más cuerpo.
        final h = HSLColor.fromColor(c);
        c = h.withSaturation(h.saturation < .12 ? h.saturation : .75).withLightness(.5).toColor();
      } catch (_) {}
    }
    if (mounted && img == _glowFrom) setState(() => _glow = c);
  }

  // --- Deck ------------------------------------------------------------------

  String get _deckCache => 'deck_${api.pc.id}';

  /// El Deck vive en el PC; en el móvil queda una copia por si no contesta.
  Future<void> _loadDeck() async {
    final st = _state;
    if (st == null || !st.deck) return;
    final prefs = await SharedPreferences.getInstance();
    Deck? d;
    try {
      final j = await api.deck();
      d = j == null ? Deck.starter(st) : Deck.fromJson(j);
      if (j != null) await prefs.setString(_deckCache, jsonEncode(j));
    } on ApiException {
      final raw = prefs.getString(_deckCache);
      if (deck == null && raw != null) d = Deck.fromJson(jsonDecode(raw));
    }
    if (!mounted || d == null) return;
    setState(() => deck = d);
    _pushWidgets();
  }

  /// Guarda el Deck en el PC. shortcut: si dos móviles lo editan a la vez gana
  /// el último; habría que mezclar cambios si llega a molestar.
  Future<bool> saveDeck() async {
    final d = deck;
    if (d == null) return false;
    setState(() {});
    try {
      await api.saveDeck(d.toJson());
      (await SharedPreferences.getInstance()).setString(_deckCache, jsonEncode(d.toJson()));
      _pushWidgets();
      return true;
    } on ApiException catch (e) {
      toast('El Deck no se ha guardado: ${e.message}', error: true);
      return false;
    }
  }

  /// Pulsa una tecla del Deck.
  Future<void> press(DeckKey k) async {
    if (k.steps.isEmpty) return;
    if (k.dangerous) {
      final what = k.steps.where((s) => s.dangerous).map((s) => describeStep(s, _state!).toLowerCase()).join(' y ');
      if (!await confirm(k.label.isEmpty ? 'Continuar' : k.label, 'Esta tecla va a $what ${api.pcName}.')) return;
    }
    await run(() => api.runSteps([for (final s in k.steps) s.toJson()]));
    await Future.delayed(const Duration(milliseconds: 350));
    pollLive();
  }

  /// Datos para los widgets de la pantalla de inicio: la primera página del
  /// Deck y los últimos juegos.
  void _pushWidgets() {
    final st = _state, d = deck;
    if (st == null || d == null || !LzNative.available) return;
    Map<String, dynamic> key(DeckKey k) {
      final game = k.launchId == null ? null : st.item(k.launchId!);
      return {
        'label': k.label,
        'glyph': (deckIcons[k.icon] ?? Icons.bolt_rounded).codePoint,
        'color': k.color.toARGB32(),
        'image': game?.cover ?? '',
        'danger': k.dangerous,
        'steps': [for (final s in k.steps) s.toJson()],
      };
    }

    final games = st.items.where((i) => i.isGame).toList()..sort((a, b) => b.lastPlayed.compareTo(a.lastPlayed));
    LzNative.updateWidgets({
      'mando': [for (final k in _remoteKeys) key(k)],
      'deck': [for (final k in d.pages.first.keys.nonNulls.where((k) => k.steps.isNotEmpty).take(8)) key(k)],
      'games': [
        for (final g in games.take(8))
          key(DeckKey(label: g.name, icon: 'game', color: g.color ?? Lz.accent, steps: [DeckStep('launch', g.id)])),
      ],
    });
  }

  Future<bool> confirm(String title, String text) async =>
      await showDialog<bool>(
        context: context,
        builder: (c) => AlertDialog(
          title: Text(title),
          content: Text(text),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Cancelar')),
            FilledButton(onPressed: () => Navigator.pop(c, true), child: Text(title)),
          ],
        ),
      ) ??
      false;

  bool _waking = false;

  /// Enciende el PC y espera a que conteste.
  Future<void> wake() async {
    setState(() => _waking = true);
    try {
      await wakePc(api.pc);
      for (var i = 0; i < 20 && mounted; i++) {
        await Future.delayed(const Duration(seconds: 3));
        try {
          await LanzaderaApi.hello(api.host, api.port, timeout: const Duration(seconds: 2));
          await refresh();
          return;
        } on ApiException catch (_) {}
      }
      toast('${api.pcName} no se ha encendido. Mira que tenga activado Wake-on-LAN en la BIOS.', error: true);
    } catch (_) {
      toast('No se ha podido mandar el aviso de encendido', error: true);
    } finally {
      if (mounted) setState(() => _waking = false);
    }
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

  /// Widgets y accesos para usar el PC sin entrar en la app.
  void shortcutsSheet() {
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
                child: Text('Widgets y atajos', style: Theme.of(c).textTheme.titleLarge),
              ),
              const Padding(
                padding: EdgeInsets.fromLTRB(8, 0, 8, 14),
                child: Text('Maneja el PC desde la pantalla de inicio, sin entrar en la app.', style: TextStyle(color: Lz.sub)),
              ),
              for (final (kind, icon, title, text) in const [
                ('mando', Icons.settings_remote_rounded, 'Widget «Mando»', 'Reproductor, volumen, silencio y menú rápido.'),
                ('deck', Icons.grid_view_rounded, 'Widget «Deck»', 'Las ocho primeras teclas de tu Deck.'),
                ('juegos', Icons.sports_esports_rounded, 'Widget «Juegos»', 'Tus últimos juegos, con su carátula.'),
              ])
                step(icon, title, text,
                    action: FilledButton.tonalIcon(
                      onPressed: () async {
                        if (!await LzNative.pinWidget(kind)) {
                          toast('Mantén pulsada la pantalla de inicio y busca Lanzadera en Widgets');
                        }
                      },
                      icon: const Icon(Icons.add),
                      label: const Text('Añadir widget'),
                    )),
              step(Icons.toggle_on_outlined, 'Ajustes rápidos',
                  'Un botón «Menú rápido» en la cortina de notificaciones, junto al wifi y la linterna.',
                  action: FilledButton.tonalIcon(
                    onPressed: () async {
                      final hint = await LzNative.addQuickSettingsTile();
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
                      final ok = await LzNative.pinHomeShortcut();
                      if (!ok) toast('Este móvil no permite añadirlo desde aquí', error: true);
                    },
                    icon: const Icon(Icons.add),
                    label: const Text('Añadir icono'),
                  )),
              step(Icons.touch_app_outlined, 'Mantener pulsado el icono de Lanzadera',
                  'Aparecen «Menú rápido», «Deck», «Ratón» y «PC». También puedes arrastrarlos a la pantalla de inicio.'),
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

  void goTo(String tab) {
    HapticFeedback.selectionClick();
    setState(() => _tab = _tabs.indexOf(tab));
  }

  void _menu(String v) {
    switch (v) {
      case 'show':
        run(() => api.action('show'), done: 'Abriendo Lanzadera en el PC');
      case 'tv':
        run(() => api.action('tv'), done: 'Lanzadera a pantalla completa');
      case 'minimize':
        run(() => api.action('minimize'));
      case 'shortcuts':
        shortcutsSheet();
      case 'switch':
        _switchPc();
      case 'disconnect':
        _disconnect();
    }
  }

  @override
  Widget build(BuildContext context) {
    final st = _state;
    final accent = st?.accent ?? Lz.accent;
    final online = _error == null && st != null;

    final Widget body;
    if (!online) {
      body = _searching
          ? _Searching(name: api.pcName)
          : _error == null
              ? const Center(child: CircularProgressIndicator())
              : _ErrorView(
                  message: _error!,
                  phoneVpn: _phoneVpn,
                  onRetry: refresh,
                  onSwitch: _switchPc,
                  onWake: api.pc.macs.isEmpty ? null : wake,
                  waking: _waking);
    } else {
      body = IndexedStack(index: _tab, children: [
        DashboardTab(home: this, state: st),
        LibraryTab(home: this, items: st.items),
        DeckTab(home: this, state: st),
        Center(
          child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 600), child: MousePane(home: this)),
        ),
        SystemTab(home: this, state: st),
      ]);
    }

    return Theme(
      data: buildTheme(accent),
      child: AmbientBackground(
        accent: _glow ?? accent,
        child: Scaffold(
          body: Stack(children: [
            if (online && _tab == 0)
              ValueListenableBuilder(
                valueListenable: live,
                builder: (_, _, _) => HeroBackdrop(api: api, item: heroGame, scroll: heroScroll),
              ),
            SafeArea(
              bottom: false,
              child: Column(children: [
                _TopBar(
                  name: api.pcName,
                  online: online,
                  loading: _loading,
                  onSwitch: _switchPc,
                  onRefresh: refresh,
                  onMenu: _menu,
                ),
                Expanded(child: body),
              ]),
            ),
          ]),
          bottomNavigationBar: _NavBar(index: _tab, enabled: online, onSelect: (i) => goTo(_tabs[i])),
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
      padding: const EdgeInsets.fromLTRB(12, 6, 4, 4),
      child: Row(children: [
        // Tocar el PC = cambiar de PC
        Expanded(
          child: Align(
            alignment: Alignment.centerLeft,
            child: InkWell(
              borderRadius: BorderRadius.circular(14),
              onTap: onSwitch,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
                child: Row(mainAxisSize: MainAxisSize.min, children: [
                  Container(
                    width: 9,
                    height: 9,
                    decoration: BoxDecoration(color: online ? Lz.green : Lz.red, shape: BoxShape.circle),
                  ),
                  const SizedBox(width: 10),
                  Flexible(
                    child: Text(name,
                        overflow: TextOverflow.ellipsis,
                        semanticsLabel: '$name, ${online ? 'conectado' : 'sin conexión'}',
                        style: const TextStyle(fontFamily: Lz.disp, fontSize: 20, fontWeight: FontWeight.w600)),
                  ),
                  const Icon(Icons.expand_more_rounded, color: Lz.sub),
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
          tooltip: 'Más opciones',
          icon: const Icon(Icons.more_vert_rounded),
          onSelected: onMenu,
          itemBuilder: (_) => const [
            PopupMenuItem(value: 'show', child: ListTile(leading: Icon(Icons.open_in_new), title: Text('Abrir Lanzadera'))),
            PopupMenuItem(value: 'tv', child: ListTile(leading: Icon(Icons.tv), title: Text('Lanzadera en modo TV'))),
            PopupMenuItem(value: 'minimize', child: ListTile(leading: Icon(Icons.minimize), title: Text('Minimizar Lanzadera'))),
            PopupMenuDivider(),
            PopupMenuItem(value: 'shortcuts', child: ListTile(leading: Icon(Icons.widgets_outlined), title: Text('Widgets y atajos'))),
            PopupMenuItem(value: 'switch', child: ListTile(leading: Icon(Icons.swap_horiz), title: Text('Cambiar de PC'))),
            PopupMenuItem(value: 'disconnect', child: ListTile(leading: Icon(Icons.link_off), title: Text('Desconectar este móvil'))),
          ],
        ),
      ]),
    );
  }
}

/// Barra inferior. El Deck, en el centro, es una tecla de verdad.
class _NavBar extends StatelessWidget {
  final int index;
  final bool enabled;
  final ValueChanged<int> onSelect;
  const _NavBar({required this.index, required this.enabled, required this.onSelect});

  @override
  Widget build(BuildContext context) {
    final accent = Theme.of(context).colorScheme.primary;
    Widget item(int i, IconData icon, IconData sel, String label) {
      final on = i == index;
      return Expanded(
        child: Semantics(
          selected: on,
          button: true,
          child: InkResponse(
            onTap: enabled ? () => onSelect(i) : null,
            radius: 38,
            child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
              Icon(on ? sel : icon, color: on ? Lz.text : Lz.dim, size: 25),
              const SizedBox(height: 4),
              Text(label,
                  maxLines: 1,
                  textScaler: MediaQuery.textScalerOf(context).clamp(maxScaleFactor: 1.2),
                  style: TextStyle(
                      fontSize: 12, fontWeight: on ? FontWeight.w700 : FontWeight.w500, color: on ? Lz.text : Lz.dim)),
            ]),
          ),
        ),
      );
    }

    final deckOn = index == 2;
    return DecoratedBox(
      decoration: const BoxDecoration(color: Lz.bg2, border: Border(top: BorderSide(color: Lz.border))),
      child: SafeArea(
        top: false,
        child: SizedBox(
          height: 70,
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 600),
              child: Row(children: [
                item(0, Icons.home_outlined, Icons.home_rounded, 'Inicio'),
                item(1, Icons.sports_esports_outlined, Icons.sports_esports_rounded, 'Juegos'),
                SizedBox(
                  width: 84,
                  child: Center(
                    child: Tooltip(
                      message: 'Deck',
                      child: Semantics(
                        selected: deckOn,
                        button: true,
                        label: 'Deck',
                        child: GestureDetector(
                          onTap: enabled ? () => onSelect(2) : null,
                          child: AnimatedContainer(
                            duration: const Duration(milliseconds: 180),
                            width: 58,
                            height: 52,
                            decoration: BoxDecoration(
                              color: deckOn ? Lz.text : accent,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(color: Colors.white.withValues(alpha: .25)),
                            ),
                            child: Icon(Icons.grid_view_rounded, size: 28, color: deckOn ? Lz.bg : Colors.white),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
                item(3, Icons.mouse_outlined, Icons.mouse_rounded, 'Ratón'),
                item(4, Icons.tune_outlined, Icons.tune_rounded, 'PC'),
              ]),
            ),
          ),
        ),
      ),
    );
  }
}

/// Arte del juego detrás de la cabecera de Inicio. Se queda atrás y se apaga al bajar.
class HeroBackdrop extends StatelessWidget {
  final LanzaderaApi api;
  final LibItem? item;
  final ValueListenable<double> scroll;
  const HeroBackdrop({super.key, required this.api, required this.item, required this.scroll});

  @override
  Widget build(BuildContext context) {
    final it = item;
    final img = it == null ? '' : (it.hero.isNotEmpty ? it.hero : it.cover);
    if (img.isEmpty) return const SizedBox();
    return ValueListenableBuilder(
      valueListenable: scroll,
      builder: (_, off, child) => Positioned(
        top: -off * .45,
        left: 0,
        right: 0,
        height: 430,
        child: Opacity(opacity: (1 - off / 340).clamp(0, 1), child: child),
      ),
      child: ShaderMask(
        blendMode: BlendMode.dstIn,
        shaderCallback: (r) => const LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          stops: [0, .22, .55, 1],
          colors: [Color(0x59000000), Color(0xE6000000), Color(0xCC000000), Color(0x00000000)],
        ).createShader(r),
        child: AnimatedSwitcher(
          duration: const Duration(milliseconds: 500),
          child: SizedBox.expand(key: ValueKey(img), child: LzNetImage(api: api, name: img)),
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
  final VoidCallback? onWake; // null si no se sabe la dirección física del PC
  final bool waking;
  const _ErrorView(
      {required this.message,
      required this.phoneVpn,
      required this.onRetry,
      required this.onSwitch,
      required this.onWake,
      required this.waking});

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
            if (onWake != null || waking) ...[
              FilledButton.icon(
                style: FilledButton.styleFrom(
                    minimumSize: const Size(220, 54), backgroundColor: Lz.text, foregroundColor: Lz.bg),
                onPressed: waking ? null : onWake,
                icon: waking
                    ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                    : const Icon(Icons.power_settings_new_rounded),
                label: Text(waking ? 'Encendiendo…' : 'Encender el PC'),
              ),
              const SizedBox(height: 10),
            ],
            OutlinedButton.icon(
              style: OutlinedButton.styleFrom(minimumSize: const Size(220, 50)),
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
