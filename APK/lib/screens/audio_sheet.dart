import 'package:flutter/material.dart';

import '../models.dart';
import '../theme.dart';
import 'home_screen.dart';

/// Un altavoz, auriculares, TV o micrófono del PC.
class AudioDev {
  final String id;
  final String name;
  final String icon;
  final bool isDefault;

  AudioDev.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        name = j['name'] ?? '',
        icon = j['icon'] ?? 'speaker',
        isDefault = j['default'] ?? false;
}

IconData audioIcon(String kind) => switch (kind) {
      'headphones' => Icons.headphones,
      'headset' => Icons.headset_mic,
      'tv' => Icons.tv,
      'mic' => Icons.mic,
      _ => Icons.speaker,
    };

/// Lista de salidas (o micrófonos) del PC para elegir una.
Future<void> showAudioPicker(BuildContext context, HomeScreenState home, {required bool input}) async {
  final res = await home.run(() => home.api.action('audioDevices'));
  if (res is! Map || !context.mounted) return;
  final raw = (res[input ? 'inputs' : 'outputs'] as List?) ?? const [];
  final list = [for (final j in raw) AudioDev.fromJson(Map<String, dynamic>.from(j as Map))];
  await showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (c) {
      final t = Theme.of(c).textTheme;
      final cs = Theme.of(c).colorScheme;
      return SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(maxHeight: MediaQuery.of(c).size.height * .8),
          child: ListView(shrinkWrap: true, children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 0, 24, 4),
              child: Text(input ? 'Micrófono del PC' : 'Salida de sonido del PC', style: t.titleLarge),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
              child: Text(
                'Solo salen los visibles en Lanzadera › Ajustes › Sonido. '
                'Al cambiar de modo de pantalla vuelve el sonido del modo.',
                style: t.bodySmall?.copyWith(color: cs.onSurfaceVariant),
              ),
            ),
            if (list.isEmpty) const ListTile(title: Text('No hay dispositivos para elegir')),
            for (final d in list)
              ListTile(
                leading: CircleAvatar(
                  backgroundColor: d.isDefault ? cs.primary : cs.surfaceContainerHighest,
                  foregroundColor: d.isDefault ? cs.onPrimary : cs.onSurface,
                  child: Icon(audioIcon(d.icon)),
                ),
                title: Text(d.name),
                subtitle: d.isDefault ? const Text('En uso') : null,
                trailing: d.isDefault ? Icon(Icons.check_circle, color: cs.primary) : const Icon(Icons.chevron_right),
                onTap: () async {
                  Navigator.pop(c);
                  if (d.isDefault) return;
                  await home.run(() => home.api.action('setAudio', d.id),
                      done: input ? 'Micrófono: ${d.name}' : 'Sonido por: ${d.name}');
                  home.refresh();
                },
              ),
            const SizedBox(height: 8),
          ]),
        ),
      );
    },
  );
}

/// Fila con la salida (o el micrófono) que usa el PC ahora; al tocarla se cambia.
class AudioRow extends StatelessWidget {
  final HomeScreenState home;
  final RemoteState state;
  final bool input;
  const AudioRow({super.key, required this.home, required this.state, required this.input});

  @override
  Widget build(BuildContext context) {
    final name = input ? state.audioIn : state.audioOut;
    final color = input ? Lz.teal : Lz.blue;
    return InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: () => showAudioPicker(context, home, input: input),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
        child: Row(children: [
          Container(
            padding: const EdgeInsets.all(7),
            decoration: BoxDecoration(color: color.withValues(alpha: .16), borderRadius: BorderRadius.circular(11)),
            child: Icon(input ? Icons.mic_rounded : Icons.speaker_rounded, size: 20, color: color),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(input ? 'Micrófono' : 'Salida de sonido', style: const TextStyle(color: Lz.sub, fontSize: 12.5)),
              Text(name.isEmpty ? 'Toca para elegir' : name,
                  maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600)),
            ]),
          ),
          const Icon(Icons.unfold_more_rounded, color: Lz.dim),
        ]),
      ),
    );
  }
}

/// Tarjeta con la salida y el micrófono que usa el PC ahora, para cambiarlos.
class AudioCard extends StatelessWidget {
  final HomeScreenState home;
  final RemoteState state;
  const AudioCard({super.key, required this.home, required this.state});

  @override
  Widget build(BuildContext context) => Bento(
        padding: const EdgeInsets.all(6),
        child: Column(children: [
          AudioRow(home: home, state: state, input: false),
          const Divider(indent: 12, endIndent: 12),
          AudioRow(home: home, state: state, input: true),
        ]),
      );
}
