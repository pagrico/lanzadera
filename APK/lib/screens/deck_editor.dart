import 'package:flutter/material.dart';

import '../deck.dart';
import '../models.dart';
import '../theme.dart';
import 'audio_sheet.dart';
import 'deck_tab.dart';
import 'home_screen.dart';
import 'library_tab.dart';
import 'remote_tab.dart';

/// Resultado del editor: la tecla nueva, o null si se ha borrado.
class DeckEdit {
  final DeckKey? key;
  const DeckEdit(this.key);
}

/// Editor de una tecla: qué hace (varias acciones en cadena), qué enseña y
/// cómo se ve.
class DeckKeyEditor extends StatefulWidget {
  final HomeScreenState home;
  final RemoteState state;
  final DeckKey? original;
  const DeckKeyEditor({super.key, required this.home, required this.state, required this.original});

  @override
  State<DeckKeyEditor> createState() => _DeckKeyEditorState();
}

class _DeckKeyEditorState extends State<DeckKeyEditor> {
  late final DeckKey k = widget.original?.copy() ?? DeckKey();
  late final _label = TextEditingController(text: k.label);

  @override
  void dispose() {
    _label.dispose();
    super.dispose();
  }

  Future<void> _add() async {
    final a = await showModalBottomSheet<DeckAction>(
        context: context, showDragHandle: true, isScrollControlled: true, builder: (_) => const _ActionSheet());
    if (a == null || !mounted) return;
    final res = await _ask(a);
    if (res == null || !mounted) return;
    final (step, name) = res;
    setState(() {
      // La primera acción da nombre, icono y color a la tecla.
      if (k.steps.isEmpty && k.info.isEmpty) {
        k
          ..icon = a.icon
          ..color = _colorOf(step) ?? a.color;
        if (_label.text.trim().isEmpty) _label.text = k.label = name;
      }
      k.steps.add(step);
    });
  }

  Color? _colorOf(DeckStep s) {
    if (s.act == 'launch') return widget.state.item('${s.value}')?.color;
    if (s.act == 'mode') {
      for (final m in widget.state.modes) {
        if (m.id == s.value) return m.color;
      }
    }
    return null;
  }

  /// Pregunta lo que le falta a la acción. Devuelve el paso y un nombre corto.
  Future<(DeckStep, String)?> _ask(DeckAction a) async {
    final st = widget.state;
    switch (a.ask) {
      case DeckAsk.nothing:
        return (DeckStep(a.act, a.value), a.name);
      case DeckAsk.game:
        final it = await pickItem(context, widget.home, st);
        return it == null ? null : (DeckStep('launch', it.id), it.name);
      case DeckAsk.mode:
        final m = await _choose<DisplayMode>('Modo de pantalla', [
          for (final m in st.modes) (m, m.name, Icon(Icons.monitor_rounded, color: m.color)),
        ]);
        return m == null ? null : (DeckStep('mode', m.id), m.name);
      case DeckAsk.output:
      case DeckAsk.input:
        final res = await widget.home.run(() => widget.home.api.action('audioDevices'));
        if (res is! Map || !mounted) return null;
        final raw = (res[a.ask == DeckAsk.input ? 'inputs' : 'outputs'] as List?) ?? const [];
        final d = await _choose<AudioDev>(a.ask == DeckAsk.input ? 'Micrófono' : 'Salida de sonido', [
          for (final j in raw)
            if (AudioDev.fromJson(Map<String, dynamic>.from(j as Map)) case final d) (d, d.name, Icon(audioIcon(d.icon))),
        ]);
        return d == null ? null : (DeckStep('setAudio', d.id), d.name);
      case DeckAsk.volume:
        final v = await _number('Volumen', 0, 100, 40, 20, (v) => '${v.round()} %');
        return v == null ? null : (DeckStep('volume', v.round()), 'Volumen ${v.round()}');
      case DeckAsk.wait:
        final v = await _number('Esperar', .5, 30, 2, 59, (v) => '${v.toStringAsFixed(1).replaceFirst('.', ',')} s');
        return v == null ? null : (DeckStep('wait', (v * 1000).round()), 'Esperar');
      case DeckAsk.hotkey:
        final s = await showDialog<String>(context: context, builder: (_) => const _HotkeyDialog());
        return s == null ? null : (DeckStep('hotkey', s), s);
      case DeckAsk.text:
        final s = await _type('Texto', 'Lo que se escribirá en el PC', lines: 4);
        return s == null ? null : (DeckStep('text', s), 'Escribir');
      case DeckAsk.url:
        var s = await _type('Dirección web', 'https://www.twitch.tv', keyboard: TextInputType.url);
        if (s == null) return null;
        if (!s.contains('://')) s = 'https://$s';
        final host = Uri.tryParse(s)?.host ?? '';
        if (host.isEmpty) {
          widget.home.toast('Esa dirección no es válida', error: true);
          return null;
        }
        return (DeckStep('openUrl', s), host.replaceFirst('www.', ''));
      case DeckAsk.timer:
        final t = await showModalBottomSheet<Map<String, Object>>(
          context: context,
          showDragHandle: true,
          builder: (c) => SafeArea(
              child: TimerPicker(onPick: (act, m) => Navigator.pop(c, {'action': act, 'minutes': m}))),
        );
        return t == null ? null : (DeckStep('powerTimer', t), '${t['action'] == 'sleep' ? 'Suspender' : 'Apagar'} en ${t['minutes']} min');
    }
  }

  Future<T?> _choose<T>(String title, List<(T, String, Widget)> options) => showModalBottomSheet<T>(
        context: context,
        showDragHandle: true,
        isScrollControlled: true,
        builder: (c) => SafeArea(
          child: ConstrainedBox(
            constraints: BoxConstraints(maxHeight: MediaQuery.of(c).size.height * .7),
            child: ListView(shrinkWrap: true, children: [
              Padding(
                  padding: const EdgeInsets.fromLTRB(24, 0, 24, 8),
                  child: Text(title, style: Theme.of(c).textTheme.titleLarge)),
              if (options.isEmpty) const ListTile(title: Text('No hay nada para elegir')),
              for (final o in options)
                ListTile(leading: o.$3, title: Text(o.$2), onTap: () => Navigator.pop(c, o.$1)),
              const SizedBox(height: 8),
            ]),
          ),
        ),
      );

  Future<double?> _number(String title, double min, double max, double start, int div, String Function(double) fmt) {
    var v = start;
    return showDialog<double>(
      context: context,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => AlertDialog(
          title: Text(title),
          content: Column(mainAxisSize: MainAxisSize.min, children: [
            Text(fmt(v), style: const TextStyle(fontFamily: Lz.disp, fontSize: 44, fontWeight: FontWeight.w600)),
            Slider(value: v, min: min, max: max, divisions: div, onChanged: (x) => set(() => v = x)),
          ]),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c), child: const Text('Cancelar')),
            FilledButton(onPressed: () => Navigator.pop(c, v), child: const Text('Añadir')),
          ],
        ),
      ),
    );
  }

  Future<String?> _type(String title, String hint, {int lines = 1, TextInputType? keyboard}) async {
    final ctrl = TextEditingController();
    final s = await showDialog<String>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(title),
        content: TextField(
            controller: ctrl,
            autofocus: true,
            maxLines: lines,
            minLines: 1,
            maxLength: 2000,
            keyboardType: keyboard,
            decoration: InputDecoration(hintText: hint, counterText: '')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c), child: const Text('Cancelar')),
          FilledButton(onPressed: () => Navigator.pop(c, ctrl.text), child: const Text('Añadir')),
        ],
      ),
    );
    return s == null || s.trim().isEmpty ? null : (lines == 1 ? s.trim() : s);
  }

  void _save() {
    k.label = _label.text.trim();
    Navigator.pop(context, DeckEdit(k));
  }

  @override
  Widget build(BuildContext context) {
    final empty = k.steps.isEmpty && k.info.isEmpty;
    return Theme(
      data: buildTheme(widget.state.accent),
      child: AmbientBackground(
        accent: k.color,
        child: Scaffold(
          appBar: AppBar(
            title: Text(widget.original == null ? 'Tecla nueva' : 'Editar tecla',
                style: const TextStyle(fontFamily: Lz.disp, fontWeight: FontWeight.w600)),
            actions: [
              if (widget.original != null)
                IconButton(
                    tooltip: 'Borrar tecla',
                    onPressed: () => Navigator.pop(context, const DeckEdit(null)),
                    icon: const Icon(Icons.delete_outline_rounded, color: Lz.red)),
              Padding(
                padding: const EdgeInsets.only(right: 12, left: 4),
                child: FilledButton(
                    style: FilledButton.styleFrom(backgroundColor: Lz.text, foregroundColor: Lz.bg),
                    onPressed: empty ? null : _save,
                    child: const Text('Guardar')),
              ),
            ],
          ),
          body: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 600),
              child: ListView(padding: const EdgeInsets.fromLTRB(16, 8, 16, 32), children: [
                Row(children: [
                  SizedBox(
                      width: 116,
                      height: 128,
                      child: DeckKeyView(home: widget.home, state: widget.state, live: widget.home.live.value, k: k)),
                  const SizedBox(width: 16),
                  Expanded(
                    child: TextField(
                      controller: _label,
                      maxLength: 24,
                      onChanged: (v) => setState(() => k.label = v),
                      decoration: const InputDecoration(labelText: 'Nombre', counterText: ''),
                    ),
                  ),
                ]),
                const SectionTitle('Qué hace'),
                if (k.steps.length > 1)
                  const Padding(
                    padding: EdgeInsets.fromLTRB(4, 0, 4, 10),
                    child: Text('Se hace todo seguido, de arriba abajo. Arrastra para cambiar el orden.',
                        style: TextStyle(color: Lz.sub)),
                  ),
                ReorderableListView.builder(
                  shrinkWrap: true,
                  physics: const NeverScrollableScrollPhysics(),
                  buildDefaultDragHandles: false,
                  itemCount: k.steps.length,
                  onReorderItem: (a, b) => setState(() => k.steps.insert(b, k.steps.removeAt(a))),
                  itemBuilder: (_, i) {
                    final s = k.steps[i], a = actionFor(s);
                    return Padding(
                      key: ObjectKey(s),
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Bento(
                        padding: const EdgeInsets.fromLTRB(14, 6, 4, 6),
                        child: Row(children: [
                          Icon(deckIcons[a?.icon] ?? Icons.bolt_rounded, color: a?.color),
                          const SizedBox(width: 14),
                          Expanded(
                              child: Text(describeStep(s, widget.state),
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(fontWeight: FontWeight.w600))),
                          IconButton(
                              tooltip: 'Quitar',
                              onPressed: () => setState(() => k.steps.removeAt(i)),
                              icon: const Icon(Icons.close_rounded, color: Lz.dim)),
                          if (k.steps.length > 1)
                            ReorderableDragStartListener(
                                index: i,
                                child: const Padding(
                                    padding: EdgeInsets.all(12), child: Icon(Icons.drag_handle_rounded, color: Lz.dim))),
                        ]),
                      ),
                    );
                  },
                ),
                if (k.steps.length < 20)
                  OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(minimumSize: const Size.fromHeight(54), foregroundColor: Lz.text),
                      onPressed: _add,
                      icon: const Icon(Icons.add_rounded),
                      label: Text(k.steps.isEmpty ? 'Elegir una acción' : 'Añadir otra acción')),
                const SectionTitle('Qué enseña'),
                Wrap(spacing: 8, runSpacing: 4, children: [
                  ChoiceChip(
                      label: const Text('Icono'),
                      showCheckmark: false,
                      selected: k.info.isEmpty,
                      onSelected: (_) => setState(() => k.info = '')),
                  for (final e in deckInfos.entries)
                    ChoiceChip(
                        label: Text(e.value.$1),
                        showCheckmark: false,
                        selected: k.info == e.key,
                        onSelected: (_) => setState(() {
                              k.info = e.key;
                              k.icon = e.value.$2;
                              if (_label.text.trim().isEmpty) _label.text = k.label = e.value.$1;
                            })),
                ]),
                const SectionTitle('Color'),
                Wrap(spacing: 10, runSpacing: 10, children: [
                  for (final c in {k.color, ...deckColors})
                    Semantics(
                      button: true,
                      selected: c == k.color,
                      label: 'Color ${hexColor(c)}',
                      child: InkWell(
                        borderRadius: BorderRadius.circular(16),
                        onTap: () => setState(() => k.color = c),
                        child: Container(
                          width: 48,
                          height: 48,
                          decoration: BoxDecoration(
                              color: c,
                              borderRadius: BorderRadius.circular(16),
                              border: Border.all(color: c == k.color ? Lz.text : Colors.transparent, width: 3)),
                        ),
                      ),
                    ),
                ]),
                if (k.info.isEmpty) ...[
                  const SectionTitle('Icono'),
                  Wrap(spacing: 6, runSpacing: 6, children: [
                    for (final e in deckIcons.entries)
                      IconButton(
                        style: IconButton.styleFrom(
                            fixedSize: const Size(50, 50),
                            backgroundColor: e.key == k.icon ? Lz.text : Lz.surfBot,
                            foregroundColor: e.key == k.icon ? Lz.bg : Lz.sub,
                            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16))),
                        onPressed: () => setState(() => k.icon = e.key),
                        icon: Icon(e.value, semanticLabel: 'Icono ${e.key}'),
                      ),
                  ]),
                ],
              ]),
            ),
          ),
        ),
      ),
    );
  }
}

/// Todas las acciones, por grupos.
class _ActionSheet extends StatelessWidget {
  const _ActionSheet();

  @override
  Widget build(BuildContext context) {
    final groups = <String, List<DeckAction>>{};
    for (final a in deckActions) {
      (groups[a.group] ??= []).add(a);
    }
    return DraggableScrollableSheet(
      expand: false,
      initialChildSize: .75,
      maxChildSize: .95,
      builder: (c, scroll) => ListView(controller: scroll, padding: const EdgeInsets.fromLTRB(16, 0, 16, 24), children: [
        for (final g in groups.entries) ...[
          SectionTitle(g.key),
          for (final a in g.value)
            ListTile(
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
              leading: Icon(deckIcons[a.icon], color: a.color),
              title: Text(a.name),
              onTap: () => Navigator.pop(c, a),
            ),
        ],
      ]),
    );
  }
}

/// Compone un atajo como «Ctrl+Shift+M», que es como lo entiende el PC.
class _HotkeyDialog extends StatefulWidget {
  const _HotkeyDialog();

  @override
  State<_HotkeyDialog> createState() => _HotkeyDialogState();
}

class _HotkeyDialogState extends State<_HotkeyDialog> {
  final _mods = <String>{};
  String _key = '';
  final _ctrl = TextEditingController();

  static const _named = ['Enter', 'Espacio', 'Tab', 'Esc', 'Supr', 'Inicio', 'Fin', 'Arriba', 'Abajo', 'Izquierda', 'Derecha'];

  String get _combo => [for (final m in const ['Ctrl', 'Shift', 'Alt', 'Win']) if (_mods.contains(m)) m, _key].join('+');

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text(_key.isEmpty && _mods.isEmpty ? 'Atajo de teclado' : _combo),
        scrollable: true,
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Wrap(spacing: 8, children: [
            for (final m in const ['Ctrl', 'Shift', 'Alt', 'Win'])
              FilterChip(
                  label: Text(m),
                  showCheckmark: false,
                  selected: _mods.contains(m),
                  onSelected: (v) => setState(() => v ? _mods.add(m) : _mods.remove(m))),
          ]),
          const SizedBox(height: 10),
          TextField(
            controller: _ctrl,
            maxLength: 1,
            textAlign: TextAlign.center,
            decoration: const InputDecoration(labelText: 'Letra o número', counterText: ''),
            onChanged: (v) => setState(() => _key = RegExp('^[a-zA-Z0-9]\$').hasMatch(v) ? v.toUpperCase() : ''),
          ),
          const SizedBox(height: 10),
          Wrap(spacing: 6, children: [
            for (final n in [for (var i = 1; i <= 24; i++) 'F$i', ..._named])
              ChoiceChip(
                  label: Text(n),
                  showCheckmark: false,
                  selected: _key == n,
                  onSelected: (_) => setState(() {
                        _key = n;
                        _ctrl.clear();
                      })),
          ]),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancelar')),
          FilledButton(onPressed: _key.isEmpty ? null : () => Navigator.pop(context, _combo), child: const Text('Añadir')),
        ],
      );
}

/// Elegir un juego o una app de la biblioteca del PC.
Future<LibItem?> pickItem(BuildContext context, HomeScreenState home, RemoteState st, {bool gamesOnly = false}) {
  final items = st.items.where((i) => !gamesOnly || i.isGame).toList()
    ..sort((a, b) => b.lastPlayed.compareTo(a.lastPlayed));
  var q = '';
  return showModalBottomSheet<LibItem>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (c) => StatefulBuilder(builder: (c, set) {
      final list = items.where((i) => i.name.toLowerCase().contains(q)).toList();
      return Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(c).bottom),
        child: SizedBox(
          height: MediaQuery.of(c).size.height * .72,
          child: Column(children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
              child: TextField(
                  decoration: const InputDecoration(
                      hintText: 'Buscar', prefixIcon: Icon(Icons.search_rounded), isDense: true),
                  onChanged: (v) => set(() => q = v.toLowerCase())),
            ),
            Expanded(
              child: list.isEmpty
                  ? const Center(child: Text('No hay nada con ese nombre', style: TextStyle(color: Lz.sub)))
                  : GridView.builder(
                      padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
                      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
                          maxCrossAxisExtent: 120, childAspectRatio: 2 / 3, mainAxisSpacing: 10, crossAxisSpacing: 10),
                      itemCount: list.length,
                      itemBuilder: (_, i) => ItemCard(home: home, item: list[i], onTap: () => Navigator.pop(c, list[i])),
                    ),
            ),
          ]),
        ),
      );
    }),
  );
}
