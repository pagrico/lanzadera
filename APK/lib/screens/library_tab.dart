import 'package:flutter/material.dart';

import '../api.dart';
import '../models.dart';
import '../theme.dart';
import 'home_screen.dart';

enum _Sort { recent, favorites, az, played }

/// Imagen de la biblioteca del PC (carátula, fondo o logotipo).
class LzNetImage extends StatelessWidget {
  final LanzaderaApi api;
  final String name;
  final BoxFit fit;
  final Widget? fallback;
  const LzNetImage({super.key, required this.api, required this.name, this.fit = BoxFit.cover, this.fallback});

  @override
  Widget build(BuildContext context) => Image.network(
        api.imageUrl(name),
        headers: api.authHeaders,
        fit: fit,
        gaplessPlayback: true,
        frameBuilder: (_, child, frame, sync) => sync
            ? child
            : AnimatedOpacity(opacity: frame == null ? 0 : 1, duration: const Duration(milliseconds: 250), child: child),
        errorBuilder: (_, _, _) => fallback ?? const SizedBox(),
      );
}

/// Carátula de un juego (2:3) o imagen de un servicio (16:9). Tocar = abrir en el PC.
class ItemCard extends StatelessWidget {
  final HomeScreenState home;
  final LibItem item;
  final VoidCallback onTap;
  final VoidCallback? onLongPress;
  const ItemCard({super.key, required this.home, required this.item, required this.onTap, this.onLongPress});

  @override
  Widget build(BuildContext context) {
    final bg = item.color ?? Lz.surfTop;
    final name = Text(item.name,
        textAlign: TextAlign.center,
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(fontFamily: Lz.disp, fontSize: 17, fontWeight: FontWeight.w700, color: Colors.white));
    final fallback = Container(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [bg, Color.alphaBlend(Colors.black.withValues(alpha: .45), bg)],
        ),
      ),
      alignment: Alignment.center,
      padding: const EdgeInsets.all(10),
      child: item.logo.isEmpty
          ? name
          : FractionallySizedBox(
              widthFactor: .72,
              heightFactor: .62,
              child: LzNetImage(api: home.api, name: item.logo, fit: BoxFit.contain, fallback: Center(child: name))),
    );
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(16),
        boxShadow: const [BoxShadow(color: Color(0x80000000), blurRadius: 14, offset: Offset(0, 6), spreadRadius: -6)],
      ),
      child: Material(
        color: bg,
        clipBehavior: Clip.antiAlias,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16), side: const BorderSide(color: Lz.border)),
        child: InkWell(
          onTap: onTap,
          onLongPress: onLongPress,
          child: Stack(fit: StackFit.expand, children: [
            if (item.cover.isEmpty) fallback else LzNetImage(api: home.api, name: item.cover, fallback: fallback),
            if (item.favorite)
              Positioned(
                top: 6,
                right: 6,
                child: Container(
                  padding: const EdgeInsets.all(3),
                  decoration: BoxDecoration(color: Colors.black.withValues(alpha: .45), shape: BoxShape.circle),
                  child: const Icon(Icons.star_rounded, color: Lz.amber, size: 16),
                ),
              ),
          ]),
        ),
      ),
    );
  }
}

/// Biblioteca: juegos y multimedia, con búsqueda y orden. Tocar = abrir en el PC.
class LibraryTab extends StatefulWidget {
  final HomeScreenState home;
  final List<LibItem> items;
  const LibraryTab({super.key, required this.home, required this.items});

  @override
  State<LibraryTab> createState() => _LibraryTabState();
}

class _LibraryTabState extends State<LibraryTab> with AutomaticKeepAliveClientMixin {
  bool _games = true;
  _Sort _sort = _Sort.recent;
  String _query = '';

  @override
  bool get wantKeepAlive => true;

  List<LibItem> get _visible {
    var list = widget.items
        .where((i) => i.isGame == _games && i.name.toLowerCase().contains(_query.toLowerCase()))
        .toList();
    switch (_sort) {
      case _Sort.recent:
        list.sort((a, b) {
          final c = b.lastPlayed.compareTo(a.lastPlayed);
          return c != 0 ? c : b.addedAt.compareTo(a.addedAt);
        });
      case _Sort.favorites:
        list = list.where((i) => i.favorite).toList()..sort((a, b) => a.order.compareTo(b.order));
      case _Sort.az:
        list.sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
      case _Sort.played:
        list.sort((a, b) {
          final c = b.playSeconds.compareTo(a.playSeconds);
          return c != 0 ? c : b.playCount.compareTo(a.playCount);
        });
    }
    return list;
  }

  void _open(LibItem it) {
    widget.home.run(() => widget.home.api.launch(it.id), done: 'Abriendo ${it.name}…');
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final list = _visible;
    final games = _games;
    final sorts = {
      _Sort.recent: 'Recientes',
      _Sort.favorites: 'Favoritos',
      _Sort.az: 'A-Z',
      if (games) _Sort.played: 'Más jugados',
    };
    return RefreshIndicator(
      onRefresh: widget.home.refresh,
      child: CustomScrollView(slivers: [
        SliverToBoxAdapter(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Column(children: [
              SizedBox(
                width: double.infinity,
                child: SegmentedButton<bool>(
                  showSelectedIcon: false,
                  segments: const [
                    ButtonSegment(value: true, icon: Icon(Icons.sports_esports_rounded), label: Text('Juegos')),
                    ButtonSegment(value: false, icon: Icon(Icons.play_circle_rounded), label: Text('Multimedia')),
                  ],
                  selected: {_games},
                  onSelectionChanged: (s) => setState(() {
                    _games = s.first;
                    if (!_games && _sort == _Sort.played) _sort = _Sort.recent;
                  }),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                decoration: InputDecoration(
                  hintText: games ? 'Buscar juego' : 'Buscar servicio',
                  prefixIcon: const Icon(Icons.search_rounded),
                  isDense: true,
                ),
                onChanged: (v) => setState(() => _query = v),
              ),
            ]),
          ),
        ),
        SliverToBoxAdapter(
          child: SizedBox(
            height: 54,
            child: ListView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
              children: [
                for (final e in sorts.entries)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: ChoiceChip(
                      label: Text(e.value),
                      selected: _sort == e.key,
                      showCheckmark: false,
                      onSelected: (_) => setState(() => _sort = e.key),
                    ),
                  ),
              ],
            ),
          ),
        ),
        if (list.isEmpty)
          SliverFillRemaining(
            hasScrollBody: false,
            child: Center(
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                Icon(games ? Icons.sports_esports_outlined : Icons.play_circle_outline, size: 48, color: Lz.dim),
                const SizedBox(height: 10),
                Text(
                  _sort == _Sort.favorites ? 'No hay favoritos' : (games ? 'No hay juegos' : 'No hay servicios'),
                  style: const TextStyle(color: Lz.sub),
                ),
              ]),
            ),
          )
        else
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
            sliver: SliverGrid.builder(
              gridDelegate: SliverGridDelegateWithMaxCrossAxisExtent(
                maxCrossAxisExtent: games ? 130 : 220,
                childAspectRatio: games ? 2 / 3 : 16 / 9,
                mainAxisSpacing: 12,
                crossAxisSpacing: 12,
              ),
              itemCount: list.length,
              itemBuilder: (_, i) => ItemCard(
                home: widget.home,
                item: list[i],
                onTap: () => _open(list[i]),
                onLongPress: () => showItemSheet(context, widget.home, list[i]),
              ),
            ),
          ),
      ]),
    );
  }
}

class _StatChip extends StatelessWidget {
  final IconData icon;
  final String text;
  const _StatChip(this.icon, this.text);

  @override
  Widget build(BuildContext context) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
        decoration: BoxDecoration(
          color: Lz.surfTop,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: Lz.border),
        ),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          Icon(icon, size: 15, color: Lz.sub),
          const SizedBox(width: 6),
          Text(text, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
        ]),
      );
}

/// Ficha de un juego: arte, datos y botón para abrirlo en el PC.
void showItemSheet(BuildContext context, HomeScreenState home, LibItem it) {
    final api = home.api;
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      clipBehavior: Clip.antiAlias,
      builder: (c) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          AspectRatio(
            aspectRatio: 16 / 9,
            child: Stack(fit: StackFit.expand, children: [
              Container(color: it.color ?? Lz.surfTop),
              if (it.hero.isNotEmpty || it.cover.isNotEmpty)
                LzNetImage(api: api, name: it.hero.isNotEmpty ? it.hero : it.cover),
              const DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topCenter,
                    end: Alignment.bottomCenter,
                    stops: [.4, 1],
                    colors: [Color(0x00000000), Lz.bg2],
                  ),
                ),
              ),
              if (it.logo.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.fromLTRB(32, 32, 32, 20),
                  child: Align(
                    alignment: Alignment.bottomCenter,
                    child: SizedBox(height: 70, child: LzNetImage(api: api, name: it.logo, fit: BoxFit.contain)),
                  ),
                ),
            ]),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(it.name, style: Theme.of(c).textTheme.titleLarge),
              const SizedBox(height: 10),
              Wrap(spacing: 8, runSpacing: 8, children: [for (final s in _stats(it)) _StatChip(s.$1, s.$2)]),
              const SizedBox(height: 20),
              FilledButton.icon(
                style: FilledButton.styleFrom(
                    backgroundColor: Lz.text, foregroundColor: Lz.bg, minimumSize: const Size.fromHeight(56)),
                onPressed: () {
                  Navigator.pop(c);
                  home.run(() => api.launch(it.id), done: 'Abriendo ${it.name}…');
                },
                icon: Icon(it.isGame ? Icons.play_arrow_rounded : Icons.open_in_new),
                label: Text(it.isGame ? 'Jugar en el PC' : 'Abrir en el PC',
                    style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w800)),
              ),
            ]),
          ),
        ]),
      ),
    );
  }

  List<(IconData, String)> _stats(LibItem it) {
    final out = <(IconData, String)>[if (it.platform.isNotEmpty) (Icons.storefront_rounded, it.platform)];
    if (it.lastPlayed > 0) {
      final d = DateTime.fromMillisecondsSinceEpoch(it.lastPlayed * 1000);
      out.add((Icons.history_rounded, '${d.day}/${d.month}/${d.year}'));
    }
    if (it.playSeconds >= 60) {
      final h = it.playSeconds ~/ 3600, m = (it.playSeconds % 3600) ~/ 60;
      out.add((Icons.timer_outlined, h > 0 ? '$h h $m min' : '$m min'));
    }
    if (it.playCount > 0) out.add((Icons.play_circle_outline, '${it.playCount} ${it.playCount == 1 ? 'vez' : 'veces'}'));
    if (out.isEmpty) out.add((Icons.info_outline, 'Sin estadísticas todavía'));
    return out;
  }
