import 'package:flutter/material.dart';

/// Un PC con Lanzadera encontrado en la red.
class PcInfo {
  final String id; // vacío en Lanzadera 2.3.0
  final String name;
  final String host;
  final int port;
  final String version;

  const PcInfo({this.id = '', required this.name, required this.host, required this.port, this.version = ''});

  String get address => '$host:$port';
}

/// Juego o servicio multimedia de la biblioteca.
class LibItem {
  final String id;
  final String section; // games | media
  final String name;
  final String platform;
  final String cover;
  final String hero;
  final String logo;
  final Color? color;
  final bool favorite;
  final int addedAt;
  final int lastPlayed;
  final int playCount;
  final int playSeconds;
  final int order;

  LibItem.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        section = j['section'] ?? 'games',
        name = j['name'] ?? '',
        platform = j['platform'] ?? '',
        cover = j['cover'] ?? '',
        hero = j['hero'] ?? '',
        logo = j['logo'] ?? '',
        color = parseHexColor(j['color']),
        favorite = j['favorite'] ?? false,
        addedAt = (j['addedAt'] ?? 0) as int,
        lastPlayed = (j['lastPlayed'] ?? 0) as int,
        playCount = (j['playCount'] ?? 0) as int,
        playSeconds = (j['playSeconds'] ?? 0) as int,
        order = (j['order'] ?? 0) as int;

  bool get isGame => section != 'media';
}

/// Modo de pantalla (pantallas + sonido) configurado en Lanzadera.
class DisplayMode {
  final String id;
  final String name;
  final Color? color;
  final String hotkey;

  DisplayMode.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        name = j['name'] ?? '',
        color = parseHexColor(j['color']),
        hotkey = j['hotkey'] ?? '';
}

class RemoteState {
  final String pc;
  final String version;
  final Color accent;
  final List<LibItem> items;
  final List<DisplayMode> modes;
  final String lastMode;
  final bool padMouse;
  final int volume; // -1 si no se sabe
  final bool muted;
  final bool fullscreen;
  final bool window;
  final String audioOut; // salida de sonido en uso
  final String audioIn; // micrófono en uso

  RemoteState.fromJson(Map<String, dynamic> j)
      : pc = j['pc'] ?? 'PC',
        version = j['version'] ?? '',
        accent = parseHexColor(j['accent']) ?? const Color(0xFF7C5CFF),
        items = [for (final i in (j['items'] as List? ?? [])) LibItem.fromJson(i)],
        modes = [for (final m in (j['modes'] as List? ?? [])) DisplayMode.fromJson(m)],
        lastMode = j['lastMode'] ?? '',
        padMouse = j['padMouse'] ?? false,
        volume = (j['volume'] ?? -1) as int,
        muted = j['muted'] ?? false,
        fullscreen = j['fullscreen'] ?? false,
        window = j['window'] ?? false,
        audioOut = j['audioOut'] ?? '',
        audioIn = j['audioIn'] ?? '';
}

Color? parseHexColor(dynamic v) {
  if (v is! String) return null;
  var s = v.trim().replaceFirst('#', '');
  if (s.length == 3) s = s.split('').map((c) => '$c$c').join();
  if (s.length != 6) return null;
  final n = int.tryParse(s, radix: 16);
  return n == null ? null : Color(0xFF000000 | n);
}
