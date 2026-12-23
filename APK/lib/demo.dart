import 'dart:convert';
import 'dart:math';

import 'package:flutter/painting.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'api.dart';

/// Un PC inventado para probar la app sin tener Lanzadera en el PC. Contesta
/// lo mismo que remote.go, dentro del móvil: no sale nada a la red.
class DemoApi extends LanzaderaApi {
  DemoApi()
      : super(SavedPc(id: 'demo', name: 'PC de demostración', host: 'demo', port: 0, token: ''),
            MockClient(_DemoPc().answer));

  @override
  ImageProvider image(String name) => AssetImage('assets/demo/$name');
}

int _now() => DateTime.now().millisecondsSinceEpoch ~/ 1000;

class _DemoPc {
  static const _games = [
    // nombre, color, horas desde la última vez, horas jugadas
    ('Órbita Cero', '#ff8f5a', 2, 61),
    ('Neón 88', '#ff5fa8', 26, 44),
    ('Cumbre', '#ffd27a', 49, 19),
    ('Marea Baja', '#7fe8d8', 74, 33),
    ('Bosque Hondo', '#d8f08a', 98, 27),
    ('Última Vuelta', '#ffb347', 122, 52),
    ('Reino de Sal', '#ffe0c0', 170, 12),
    ('Puerto Gris', '#9fc0ff', 230, 8),
    ('Distrito 9 PM', '#4fe0ff', 300, 38),
  ];
  static const _media = [('Cine', '#ff5c6c'), ('Música', '#40d688'), ('Directos', '#7c5cff')];

  final _items = [
    for (final (n, (name, color, ago, hours)) in _games.indexed)
      {
        'id': 'g$n', 'section': 'games', 'name': name, 'platform': 'PC', 'color': color, //
        'cover': 'c$n.webp', 'hero': 'h$n.webp', 'favorite': n == 0 || n == 2, 'order': n,
        'lastPlayed': _now() - ago * 3600, 'playCount': 9, 'playSeconds': hours * 3600,
      },
    for (final (n, (name, color)) in _media.indexed)
      {
        'id': 'm$n', 'section': 'media', 'name': name, 'platform': 'Web', 'color': color, 'order': n, //
        'lastPlayed': _now() - (5 + n) * 86400,
      },
  ];
  final _modes = const [
    {'id': 'pc', 'name': 'Escritorio', 'color': '#4e96ff'},
    {'id': 'tv', 'name': 'Modo TV', 'color': '#22a955'},
    {'id': 'all', 'name': 'Todas', 'color': '#ffb347'},
  ];
  final _mix = [
    {'key': 'a', 'name': 'Música', 'volume': 70, 'muted': false, 'playing': true},
    {'key': 'b', 'name': 'Chat de voz', 'volume': 45, 'muted': true, 'playing': false},
  ];
  final _audio = {
    'outputs': [
      {'id': 'o1', 'name': 'Altavoces', 'icon': 'speaker', 'default': true},
      {'id': 'o2', 'name': 'Televisor', 'icon': 'tv', 'default': false},
    ],
    'inputs': [
      {'id': 'i1', 'name': 'Micrófono', 'icon': 'mic', 'default': true},
    ],
  };
  final _live = <String, dynamic>{
    'volume': 40, 'muted': false, 'micMuted': false, 'padMouse': false, 'lastMode': 'pc', 'playing': [], 'timer': null, //
  };
  Object? _deck;

  String _inUse(String kind) => '${_audio[kind]!.firstWhere((d) => d['default'] == true)['name']}';

  Future<http.Response> answer(http.Request r) async {
    final b = r.body.isEmpty ? null : jsonDecode(r.body) as Map<String, dynamic>;
    final Object? result = switch (r.url.pathSegments.last) {
      'state' => {
          ..._live, 'pc': 'PC de demostración', 'version': '3.2.0', 'accent': '#7c5cff', 'deck': true, //
          'items': _items, 'modes': _modes, 'audioOut': _inUse('outputs'), 'audioIn': _inUse('inputs'),
        },
      'live' => {
          ..._live,
          'stats': {
            'cpu': 18 + Random().nextInt(16), 'gpu': 60 + Random().nextInt(12), 'gpuTemp': 64, //
            'ramUsed': 14 << 30, 'ramAll': 32 << 30,
          },
        },
      'deck' => b == null ? _deck : _deck = b,
      'run' => [for (final s in b!['steps'] as List) _do(s['do'], s['value'])].lastOrNull,
      'launch' => _do('launch', b!['id']),
      'mode' => _do('mode', b!['id']),
      'action' => _do(b!['action'], b['value']),
      _ => null,
    };
    return http.Response.bytes(utf8.encode(jsonEncode({'ok': true, 'result': result})), 200);
  }

  Object? _do(String action, Object? v) {
    switch (action) {
      case 'mute':
        return _live['muted'] = !_live['muted'];
      case 'micMute':
        return _live['micMuted'] = !_live['micMuted'];
      case 'volume':
        return _live['volume'] = v;
      case 'volup' || 'voldown':
        return _live['volume'] = ((_live['volume'] as int) + (action == 'volup' ? 5 : -5)).clamp(0, 100);
      case 'padMouse':
        return _live['padMouse'] = v;
      case 'mode':
        _live['lastMode'] = v;
      case 'nextMode' || 'undo':
        final i = _modes.indexWhere((m) => m['id'] == _live['lastMode']);
        _live['lastMode'] = _modes[(i + (action == 'undo' ? -1 : 1)) % _modes.length]['id'];
      case 'launch':
        _live['playing'] = [
          {'id': v, 'start': _now()}
        ];
      case 'powerTimer':
        final t = v as Map;
        _live['timer'] = t['minutes'] == 0 ? null : {'action': t['action'], 'at': _now() + (t['minutes'] as int) * 60};
      case 'mixer':
        return _mix;
      case 'setMix':
        final m = v as Map, a = _mix.firstWhere((a) => a['key'] == m['key']);
        if (m['volume'] != null) a['volume'] = m['volume'];
        a['muted'] = m['mute'];
      case 'audioDevices' || 'setAudio':
        for (final list in _audio.values) {
          if (list.any((d) => d['id'] == v)) {
            for (final d in list) {
              d['default'] = d['id'] == v;
            }
          }
        }
        return _audio;
    }
    return null;
  }
}
