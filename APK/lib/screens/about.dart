import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../theme.dart';

/// Política de privacidad. Es el mismo archivo que enlaza la ficha de Google Play.
Future<void> showPrivacy(BuildContext context) async {
  final text = await rootBundle.loadString('assets/privacidad.md');
  if (!context.mounted) return;
  await showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (c) => SafeArea(
      child: ConstrainedBox(
        constraints: BoxConstraints(maxHeight: MediaQuery.of(c).size.height * .8),
        child: ListView(shrinkWrap: true, padding: const EdgeInsets.fromLTRB(24, 0, 24, 24), children: [
          // El texto usa solo títulos, listas y negritas.
          for (final line in text.split('\n').map((l) => l.trim().replaceAll('**', '')).where((l) => l.isNotEmpty))
            Padding(
              padding: EdgeInsets.only(top: line.startsWith('#') ? 14 : 5),
              child: Text(
                  line.startsWith('#') ? line.replaceFirst(RegExp('^#+ *'), '') : line.replaceFirst(RegExp(r'^- '), '•  '),
                  style: line.startsWith('# ')
                      ? Theme.of(c).textTheme.titleLarge
                      : line.startsWith('#')
                          ? Theme.of(c).textTheme.titleMedium
                          : const TextStyle(color: Lz.sub, height: 1.4)),
            ),
        ]),
      ),
    ),
  );
}
