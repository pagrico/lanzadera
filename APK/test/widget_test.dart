import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:lanzadera_movil/models.dart';
import 'package:lanzadera_movil/screens/connect_screen.dart';
import 'package:lanzadera_movil/theme.dart';

void main() {
  test('parseHexColor', () {
    expect(parseHexColor('#7c5cff'), const Color(0xFF7C5CFF));
    expect(parseHexColor('#fff'), const Color(0xFFFFFFFF));
    expect(parseHexColor('nope'), isNull);
    expect(parseHexColor(null), isNull);
  });

  test('RemoteState.fromJson con los datos que manda el PC', () {
    final s = RemoteState.fromJson({
      'pc': 'SALON',
      'accent': '#7c5cff',
      'items': [
        {'id': 'a', 'section': 'games', 'name': 'Juego', 'addedAt': 1, 'order': 0, 'favorite': true},
        {'id': 'b', 'section': 'media', 'name': 'YouTube', 'addedAt': 2, 'order': 1, 'color': '#ff0033'},
      ],
      'modes': [
        {'id': 'm1', 'name': 'Modo TV', 'color': '#22c55e'},
      ],
      'lastMode': 'm1',
      'volume': 40,
      'muted': false,
    });
    expect(s.pc, 'SALON');
    expect(s.items.where((i) => i.isGame).length, 1);
    expect(s.items.last.color, const Color(0xFFFF0033));
    expect(s.modes.single.name, 'Modo TV');
    expect(s.volume, 40);
  });

  testWidgets('La pantalla de conexión explica cómo emparejar', (tester) async {
    await tester.pumpWidget(MaterialApp(theme: buildTheme(), home: const ConnectScreen()));
    expect(find.text('Lanzadera'), findsOneWidget);
    expect(find.text('En el PC'), findsOneWidget);
    expect(find.text('Escribir la dirección a mano'), findsOneWidget);
    await tester.pump(const Duration(seconds: 4));
  });
}
