import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:lanzadera_movil/api.dart';
import 'package:lanzadera_movil/deck.dart';
import 'package:lanzadera_movil/models.dart';

void main() {
  final state = RemoteState.fromJson({
    'pc': 'PC', 'deck': true,
    'items': [
      {'id': 'g1', 'section': 'games', 'name': 'Juego'},
      {'id': 'm1', 'section': 'media', 'name': 'Cine'},
    ],
    'modes': [
      {'id': 'tv', 'name': 'Modo TV', 'color': '#22aa55'},
    ],
  });

  test('el Deck inicial sobrevive a guardarse y leerse', () {
    final d = Deck.starter(state);
    final json = jsonEncode(d.toJson());
    final back = Deck.fromJson(jsonDecode(json));
    expect(jsonEncode(back.toJson()), json);
    for (final p in back.pages) {
      expect(p.keys.length, deckSlots);
    }
    final keys = back.pages.expand((p) => p.keys).nonNulls.toList();
    expect(keys.any((k) => k.label == 'Noche de cine' && k.steps.length == 4), isTrue);
    expect(keys.any((k) => k.launchId == 'g1'), isTrue);
    // Todas las teclas y acciones usan iconos que existen.
    for (final k in keys) {
      expect(deckIcons.containsKey(k.icon), isTrue, reason: k.icon);
    }
    for (final a in deckActions) {
      expect(deckIcons.containsKey(a.icon), isTrue, reason: a.icon);
    }
    expect(keys.any((k) => k.dangerous), isFalse);
  });

  test('un Deck raro no rompe la app', () {
    expect(Deck.fromJson({}).pages.length, 1);
    final d = Deck.fromJson(jsonDecode(jsonEncode({
      'pages': [
        {'keys': [null, {}, for (var i = 0; i < 30; i++) null]}
      ]
    })));
    expect(d.pages.first.keys.length, deckSlots);
    expect(const DeckStep('power', 'shutdown').dangerous, isTrue);
    expect(const DeckStep('power', 'lock').dangerous, isFalse);
  });

  test('paquete para encender el PC', () {
    final p = magicPacket('aa:bb:cc:dd:ee:0f')!;
    expect(p.length, 102);
    expect(p.take(6).every((b) => b == 255), isTrue);
    expect(p.sublist(96), [0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x0f]);
    expect(magicPacket('aa:bb'), isNull);
    expect(magicPacket('zz:bb:cc:dd:ee:ff'), isNull);
  });
}
