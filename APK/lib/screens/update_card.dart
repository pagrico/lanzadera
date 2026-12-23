import 'package:flutter/material.dart';

import '../theme.dart';
import '../updater.dart';

/// Versión instalada y, si hay una nueva, qué trae y el botón para ponerla.
class UpdateCard extends StatelessWidget {
  const UpdateCard({super.key});

  @override
  Widget build(BuildContext context) {
    final u = Updater.instance;
    return ListenableBuilder(
      listenable: u,
      builder: (context, _) {
        final r = u.release;
        final busy = u.phase == UpdatePhase.downloading || u.phase == UpdatePhase.installing;
        return Bento(
          tint: r == null ? null : Theme.of(context).colorScheme.primary,
          tintStrength: .3,
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Row(children: [
              Icon(r == null ? Icons.verified_rounded : Icons.system_update_rounded, size: 28),
              const SizedBox(width: 14),
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(
                      r != null
                          ? 'Lanzadera ${r.version} está lista'
                          : u.checked
                              ? 'Tienes la última versión'
                              : 'Lanzadera para el móvil',
                      style: Theme.of(context).textTheme.titleMedium),
                  if (u.current.isNotEmpty)
                    Text('Instalada: ${u.current}', style: const TextStyle(color: Lz.sub, fontSize: 13)),
                ]),
              ),
            ]),
            if (u.error != null) ...[
              const SizedBox(height: 12),
              Text(u.error!, style: const TextStyle(color: Lz.amber, height: 1.35)),
            ],
            const SizedBox(height: 14),
            if (busy) ...[
              ClipRRect(
                borderRadius: BorderRadius.circular(6),
                child: LinearProgressIndicator(
                    minHeight: 10,
                    color: Lz.text,
                    backgroundColor: Lz.surfHi,
                    value: u.phase == UpdatePhase.downloading ? u.progress : null),
              ),
              const SizedBox(height: 8),
              Text(
                  u.phase == UpdatePhase.downloading
                      ? 'Descargando… ${(u.progress * 100).round()} %'
                      : 'Instalando. La app se cerrará sola: vuelve a abrirla.',
                  style: const TextStyle(color: Lz.sub)),
            ] else if (r != null)
              Row(children: [
                Expanded(
                  child: FilledButton(
                    style: FilledButton.styleFrom(
                        backgroundColor: Lz.text, foregroundColor: Lz.bg, minimumSize: const Size.fromHeight(50)),
                    onPressed: u.install,
                    child: const Text('Actualizar ahora', style: TextStyle(fontWeight: FontWeight.w800)),
                  ),
                ),
                if (r.notes.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  TextButton(
                      style: TextButton.styleFrom(foregroundColor: Lz.text),
                      onPressed: () => _notes(context, r),
                      child: const Text('Qué trae')),
                ],
              ])
            else
              OutlinedButton(
                style: OutlinedButton.styleFrom(minimumSize: const Size.fromHeight(48)),
                onPressed: u.phase == UpdatePhase.checking ? null : u.check,
                child: Text(u.phase == UpdatePhase.checking ? 'Buscando…' : 'Buscar actualizaciones'),
              ),
          ]),
        );
      },
    );
  }

  void _notes(BuildContext context, AppRelease r) => showModalBottomSheet<void>(
        context: context,
        showDragHandle: true,
        isScrollControlled: true,
        builder: (c) => SafeArea(
          child: ConstrainedBox(
            constraints: BoxConstraints(maxHeight: MediaQuery.of(c).size.height * .75),
            child: ListView(shrinkWrap: true, padding: const EdgeInsets.fromLTRB(24, 0, 24, 24), children: [
              Text('Lanzadera ${r.version}', style: Theme.of(c).textTheme.titleLarge),
              const SizedBox(height: 12),
              // Las notas usan solo títulos, listas y negritas.
              for (final line in r.notes.split('\n').map((l) => l.trim().replaceAll('**', '')).where((l) => l.isNotEmpty))
                Padding(
                  padding: EdgeInsets.only(top: line.startsWith('#') ? 14 : 5),
                  child: Text(
                      line.startsWith('#')
                          ? line.replaceFirst(RegExp('^#+ *'), '')
                          : line.replaceFirst(RegExp(r'^[-*] '), '•  '),
                      style: line.startsWith('#')
                          ? Theme.of(c).textTheme.titleMedium
                          : const TextStyle(color: Lz.sub, height: 1.4)),
                ),
            ]),
          ),
        ),
      );
}
