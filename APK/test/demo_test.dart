import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:lanzadera_movil/demo.dart';

void main() {
  test('el PC de demostración contesta como uno de verdad', () async {
    final api = DemoApi();
    final st = await api.state();
    expect(st.deck, isTrue);
    expect(st.macs, isEmpty); // si no, se guardaría como PC emparejado
    for (final i in st.items.where((i) => i.isGame)) {
      expect(File('assets/demo/${i.cover}').existsSync(), isTrue, reason: i.cover);
      expect(File('assets/demo/${i.hero}').existsSync(), isTrue, reason: i.hero);
    }
    expect(await api.deck(), isNull);
    await api.saveDeck({'v': 1, 'pages': []});
    expect(await api.deck(), {'v': 1, 'pages': []});

    await api.launch('g3');
    await api.applyMode('all');
    await api.action('nextMode'); // da la vuelta
    await api.action('powerTimer', {'action': 'sleep', 'minutes': 30});
    await api.runSteps([
      {'do': 'volume', 'value': 98},
      {'do': 'volup', 'value': null},
    ]);
    var l = await api.live();
    expect(l.playing.keys, ['g3']);
    expect(l.lastMode, 'pc');
    expect(l.volume, 100);
    expect(l.timerSleep, isTrue);
    await api.action('powerTimer', {'action': 'sleep', 'minutes': 0});
    l = await api.live();
    expect(l.timerAt, isNull);

    expect(await api.action('mute'), isTrue);
    await api.action('setMix', {'key': 'b', 'mute': false});
    expect((await api.action('mixer') as List)[1]['muted'], isFalse);
    final audio = await api.action('setAudio', 'o2');
    expect(audio['outputs'][1]['default'], isTrue);
    expect((await api.state()).audioOut, 'Televisor');
    await api.mouse(dx: 1);
    await api.text('hola');
    await api.unpair();
  });
}
