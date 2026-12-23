import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:lanzadera_movil/api.dart';
import 'package:lanzadera_movil/deck.dart';
import 'package:lanzadera_movil/models.dart';
import 'package:lanzadera_movil/updater.dart';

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

  test('versiones', () {
    expect(newerVersion('3.10.0', '3.9.1'), isTrue);
    expect(newerVersion('v3.2.0', '3.2.0'), isFalse);
    expect(newerVersion('3.2', '3.2.0'), isFalse);
    expect(newerVersion('3.1.9', '3.2.0'), isFalse);
  });

  test('solo vale un APK del repositorio y con huella', () {
    Map<String, dynamic> rel(String url, String digest, {bool pre = false}) => {
          'tag_name': 'v3.3.0', 'prerelease': pre,
          'assets': [
            {'name': 'Lanzadera-movil.apk', 'size': 5, 'browser_download_url': url, 'digest': digest}
          ],
        };
    const good = 'https://github.com/pagrico/lanzadera/releases/download/v3.3.0/Lanzadera-movil.apk';
    final sha = 'sha256:${'a' * 64}';
    expect(parseRelease(rel(good, sha))?.version, '3.3.0');
    expect(parseRelease(rel('https://github.com/otro/x/releases/download/v1/Lanzadera-movil.apk', sha)), isNull);
    expect(parseRelease(rel(good, 'null')), isNull);
    expect(parseRelease(rel(good, sha, pre: true)), isNull);
    expect(parseRelease({'tag_name': 'v3.3.0'}), isNull);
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
