import 'package:flutter/material.dart';

import 'models.dart';
import 'theme.dart';

/// El Deck: páginas de 15 teclas (3×5 en vertical, 5×3 tumbado). Cada tecla
/// encadena una o varias acciones que ejecuta el PC (remote_deck.go).
const deckSlots = 15;

class DeckStep {
  final String act;
  final Object? value;
  const DeckStep(this.act, [this.value]);

  DeckStep.fromJson(Map<String, dynamic> j) : this(j['do'] ?? '', j['value']);
  Map<String, dynamic> toJson() => {'do': act, 'value': value};

  /// Apaga, reinicia o cierra la sesión: se pregunta antes.
  bool get dangerous => act == 'power' && const {'shutdown', 'restart', 'signout'}.contains(value);
}

class DeckKey {
  String label;
  String icon; // clave de deckIcons
  Color color;
  String info; // dato en vivo que enseña la tecla (deckInfos), o vacío
  List<DeckStep> steps;

  DeckKey({this.label = '', this.icon = 'bolt', this.color = Lz.accent, this.info = '', List<DeckStep>? steps})
      : steps = steps ?? [];

  DeckKey.fromJson(Map<String, dynamic> j)
      : label = j['label'] ?? '',
        icon = j['icon'] ?? 'bolt',
        color = parseHexColor(j['color']) ?? Lz.accent,
        info = j['info'] ?? '',
        steps = [for (final s in (j['steps'] as List? ?? [])) DeckStep.fromJson(s)];

  Map<String, dynamic> toJson() => {
        'label': label,
        'icon': icon,
        'color': hexColor(color),
        if (info.isNotEmpty) 'info': info,
        'steps': [for (final s in steps) s.toJson()],
      };

  DeckKey copy() => DeckKey.fromJson(toJson());
  bool get dangerous => steps.any((s) => s.dangerous);

  /// Juego que abre la tecla, para enseñar su carátula.
  String? get launchId => steps.length == 1 && steps.first.act == 'launch' ? '${steps.first.value}' : null;
}

class DeckPage {
  String name;
  String game; // si este juego está abierto, el Deck salta solo a esta página
  final List<DeckKey?> keys;

  DeckPage(this.name, {this.game = '', List<DeckKey?> keys = const []})
      : keys = [for (var i = 0; i < deckSlots; i++) i < keys.length ? keys[i] : null];

  DeckPage.fromJson(Map<String, dynamic> j)
      : this(j['name'] ?? 'Página', game: j['game'] ?? '', keys: [
          for (final k in (j['keys'] as List? ?? [])) k == null ? null : DeckKey.fromJson(k),
        ]);

  Map<String, dynamic> toJson() => {
        'name': name,
        if (game.isNotEmpty) 'game': game,
        'keys': [for (final k in keys) k?.toJson()],
      };
}

class Deck {
  final List<DeckPage> pages;
  Deck(this.pages);

  factory Deck.fromJson(Map<String, dynamic> j) {
    final p = [for (final x in (j['pages'] as List? ?? [])) DeckPage.fromJson(x)];
    return Deck(p.isEmpty ? [DeckPage('Principal')] : p);
  }

  Map<String, dynamic> toJson() => {'v': 1, 'pages': [for (final p in pages) p.toJson()]};

  /// Un Deck listo para usar, hecho con lo que ya hay en la biblioteca.
  factory Deck.starter(RemoteState st) {
    final games = st.items.where((i) => i.isGame).toList()..sort((a, b) => b.lastPlayed.compareTo(a.lastPlayed));
    final media = st.items.where((i) => !i.isGame).toList()..sort((a, b) => b.lastPlayed.compareTo(a.lastPlayed));
    DeckKey open(LibItem i) => DeckKey(
        label: i.name,
        icon: i.isGame ? 'game' : 'movie',
        color: i.color ?? Lz.accent,
        steps: [DeckStep('launch', i.id)]);
    DisplayMode? tv;
    for (final m in st.modes) {
      if (RegExp(r'\b(tv|tele|televisión|salón|cine)\b', caseSensitive: false).hasMatch(m.name)) tv ??= m;
    }
    return Deck([
      DeckPage('Principal', keys: [
        DeckKey(label: 'Menú rápido', icon: 'apps', color: Lz.accent, steps: [const DeckStep('quick')]),
        for (final m in st.modes.take(3))
          DeckKey(label: m.name, icon: 'monitor', color: m.color ?? Lz.blue, steps: [DeckStep('mode', m.id)]),
        if (tv != null && media.isNotEmpty)
          DeckKey(label: 'Noche de cine', icon: 'movie', color: Lz.red, steps: [
            DeckStep('mode', tv.id),
            const DeckStep('wait', 2000),
            const DeckStep('volume', 50),
            DeckStep('launch', media.first.id),
          ]),
        DeckKey(label: 'Silenciar', icon: 'mute', color: Lz.red, steps: [const DeckStep('mute')]),
        DeckKey(label: 'Micrófono', icon: 'mic_off', color: Lz.red, steps: [const DeckStep('micMute')]),
        DeckKey(label: 'Pausa', icon: 'play', color: Lz.green, steps: [const DeckStep('play')]),
        DeckKey(label: 'Siguiente', icon: 'next', color: Lz.green, steps: [const DeckStep('next')]),
        DeckKey(label: 'Captura', icon: 'shot', color: Lz.blue, steps: [const DeckStep('shot')]),
        DeckKey(label: 'Escritorio', icon: 'desktop', color: Lz.teal, steps: [const DeckStep('desktop')]),
        DeckKey(label: 'GPU', icon: 'gpu', color: Lz.amber, info: 'gpu'),
        DeckKey(label: 'Bloquear', icon: 'lock', color: Lz.blue, steps: [const DeckStep('power', 'lock')]),
      ]),
      DeckPage('Juegos', keys: [for (final g in games.take(9)) open(g), for (final m in media.take(6)) open(m)]),
    ]);
  }
}

String hexColor(Color c) => '#${(c.toARGB32() & 0xFFFFFF).toRadixString(16).padLeft(6, '0')}';

/// Colores para las teclas.
const deckColors = [
  Lz.accent, Lz.blue, Lz.teal, Lz.green, Lz.amber, Color(0xFFFF8A4C), Lz.red, Color(0xFFFF5FA8), //
  Color(0xFFB06CFF), Color(0xFF7C879E),
];

/// Iconos de las teclas. Los widgets de Android los dibujan con la misma letra
/// de iconos de la app, por eso tienen que ser constantes.
const deckIcons = <String, IconData>{
  'bolt': Icons.bolt_rounded,
  'apps': Icons.apps_rounded,
  'game': Icons.sports_esports_rounded,
  'play': Icons.play_arrow_rounded,
  'next': Icons.skip_next_rounded,
  'prev': Icons.skip_previous_rounded,
  'volume_up': Icons.volume_up_rounded,
  'volume_down': Icons.volume_down_rounded,
  'mute': Icons.volume_off_rounded,
  'mic': Icons.mic_rounded,
  'mic_off': Icons.mic_off_rounded,
  'headphones': Icons.headphones_rounded,
  'speaker': Icons.speaker_rounded,
  'music': Icons.music_note_rounded,
  'movie': Icons.movie_rounded,
  'tv': Icons.tv_rounded,
  'monitor': Icons.monitor_rounded,
  'desktop': Icons.desktop_windows_rounded,
  'windows': Icons.view_carousel_rounded,
  'fullscreen': Icons.fullscreen_rounded,
  'shot': Icons.screenshot_monitor_rounded,
  'record': Icons.fiber_manual_record_rounded,
  'live': Icons.sensors_rounded,
  'camera': Icons.videocam_rounded,
  'chat': Icons.forum_rounded,
  'keyboard': Icons.keyboard_rounded,
  'text': Icons.text_fields_rounded,
  'web': Icons.public_rounded,
  'mouse': Icons.mouse_rounded,
  'undo': Icons.undo_rounded,
  'close': Icons.close_rounded,
  'lock': Icons.lock_rounded,
  'sleep': Icons.bedtime_rounded,
  'restart': Icons.restart_alt_rounded,
  'power': Icons.power_settings_new_rounded,
  'logout': Icons.logout_rounded,
  'timer': Icons.timer_rounded,
  'clock': Icons.schedule_rounded,
  'cpu': Icons.memory_rounded,
  'gpu': Icons.developer_board_rounded,
  'ram': Icons.storage_rounded,
  'star': Icons.star_rounded,
  'heart': Icons.favorite_rounded,
  'fire': Icons.local_fire_department_rounded,
  'rocket': Icons.rocket_launch_rounded,
  'home': Icons.home_rounded,
  'folder': Icons.folder_rounded,
  'light': Icons.lightbulb_rounded,
  'coffee': Icons.coffee_rounded,
  'work': Icons.work_rounded,
};

/// Datos en vivo que puede enseñar una tecla.
const deckInfos = <String, (String, String)>{
  // clave: (nombre, icono)
  'clock': ('Reloj', 'clock'),
  'cpu': ('Procesador', 'cpu'),
  'gpu': ('Gráfica', 'gpu'),
  'temp': ('Temperatura', 'fire'),
  'ram': ('Memoria', 'ram'),
  'volume': ('Volumen', 'volume_up'),
  'timer': ('Temporizador', 'timer'),
};

/// Qué hay que preguntar al añadir una acción.
enum DeckAsk { nothing, game, mode, output, input, volume, hotkey, text, url, wait, timer }

class DeckAction {
  final String group, name, act, icon;
  final Object? value;
  final Color color;
  final DeckAsk ask;
  const DeckAction(this.group, this.name, this.act, this.icon, this.color, {this.value, this.ask = DeckAsk.nothing});
}

const deckActions = <DeckAction>[
  DeckAction('Juegos y pantallas', 'Abrir un juego o una app', 'launch', 'game', Lz.accent, ask: DeckAsk.game),
  DeckAction('Juegos y pantallas', 'Activar un modo de pantalla', 'mode', 'monitor', Lz.blue, ask: DeckAsk.mode),
  DeckAction('Juegos y pantallas', 'Siguiente modo', 'nextMode', 'monitor', Lz.blue),
  DeckAction('Juegos y pantallas', 'Deshacer el cambio de modo', 'undo', 'undo', Lz.blue),
  DeckAction('Sonido', 'Poner el volumen a…', 'volume', 'volume_up', Lz.teal, ask: DeckAsk.volume),
  DeckAction('Sonido', 'Subir volumen', 'volup', 'volume_up', Lz.teal),
  DeckAction('Sonido', 'Bajar volumen', 'voldown', 'volume_down', Lz.teal),
  DeckAction('Sonido', 'Silenciar el PC', 'mute', 'mute', Lz.red),
  DeckAction('Sonido', 'Silenciar el micrófono', 'micMute', 'mic_off', Lz.red),
  DeckAction('Sonido', 'Cambiar la salida de sonido', 'setAudio', 'headphones', Lz.teal, ask: DeckAsk.output),
  DeckAction('Sonido', 'Cambiar de micrófono', 'setAudio', 'mic', Lz.teal, ask: DeckAsk.input),
  DeckAction('Reproductor', 'Reproducir o pausar', 'play', 'play', Lz.green),
  DeckAction('Reproductor', 'Siguiente', 'next', 'next', Lz.green),
  DeckAction('Reproductor', 'Anterior', 'prev', 'prev', Lz.green),
  DeckAction('Teclado y web', 'Pulsar un atajo de teclado', 'hotkey', 'keyboard', Lz.amber, ask: DeckAsk.hotkey),
  DeckAction('Teclado y web', 'Escribir un texto', 'text', 'text', Lz.amber, ask: DeckAsk.text),
  DeckAction('Teclado y web', 'Abrir una web', 'openUrl', 'web', Lz.amber, ask: DeckAsk.url),
  DeckAction('Lanzadera', 'Menú rápido', 'quick', 'apps', Lz.accent),
  DeckAction('Lanzadera', 'Abrir Lanzadera', 'show', 'rocket', Lz.accent),
  DeckAction('Lanzadera', 'Lanzadera en modo TV', 'tv', 'tv', Lz.accent),
  DeckAction('Windows', 'Captura de pantalla', 'shot', 'shot', Lz.blue),
  DeckAction('Windows', 'Cambiar de ventana', 'tasks', 'windows', Lz.blue),
  DeckAction('Windows', 'Ver el escritorio', 'desktop', 'desktop', Lz.blue),
  DeckAction('Windows', 'Teclado en pantalla', 'osk', 'keyboard', Lz.blue),
  DeckAction('Windows', 'Cerrar la ventana de delante', 'closeApp', 'close', Lz.red),
  DeckAction('Energía', 'Bloquear', 'power', 'lock', Lz.blue, value: 'lock'),
  DeckAction('Energía', 'Suspender', 'power', 'sleep', Lz.accent, value: 'sleep'),
  DeckAction('Energía', 'Reiniciar', 'power', 'restart', Lz.amber, value: 'restart'),
  DeckAction('Energía', 'Apagar', 'power', 'power', Lz.red, value: 'shutdown'),
  DeckAction('Energía', 'Apagar dentro de un rato', 'powerTimer', 'timer', Lz.amber, ask: DeckAsk.timer),
  DeckAction('Combinar', 'Esperar', 'wait', 'clock', Color(0xFF7C879E), ask: DeckAsk.wait),
];

/// Texto de una acción ya configurada («Modo TV», «Volumen al 50 %»…).
String describeStep(DeckStep s, RemoteState st) {
  final v = s.value;
  switch (s.act) {
    case 'launch':
      return st.item('$v')?.name ?? 'Juego que ya no está';
    case 'mode':
      for (final m in st.modes) {
        if (m.id == v) return m.name;
      }
      return 'Modo que ya no existe';
    case 'volume':
      return 'Volumen al $v %';
    case 'hotkey':
      return '$v';
    case 'text':
      return 'Escribir «$v»';
    case 'openUrl':
      return Uri.tryParse('$v')?.host ?? '$v';
    case 'wait':
      final sec = (v as num) / 1000;
      return 'Esperar ${sec == sec.roundToDouble() ? sec.round() : sec} s';
    case 'powerTimer':
      final m = v as Map;
      return '${m['action'] == 'sleep' ? 'Suspender' : 'Apagar'} en ${m['minutes']} min';
    case 'setAudio':
      return 'Cambiar el sonido';
  }
  for (final a in deckActions) {
    if (a.act == s.act && a.value == s.value) return a.name;
  }
  return s.act;
}

DeckAction? actionFor(DeckStep s) {
  for (final a in deckActions) {
    if (a.act == s.act && (a.value == null || a.value == s.value)) return a;
  }
  return null;
}
