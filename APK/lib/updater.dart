import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import 'shortcuts.dart';

const _releases = String.fromEnvironment('LZ_RELEASES',
    defaultValue: 'https://api.github.com/repos/pagrico/lanzadera/releases/latest');
const _downloads = String.fromEnvironment('LZ_DOWNLOADS',
    defaultValue: 'https://github.com/pagrico/lanzadera/releases/download/');
const _asset = 'Lanzadera-movil.apk';
const _maxSize = 200 << 20;

class AppRelease {
  final String version, notes, url, sha256;
  final int size;
  const AppRelease(this.version, this.notes, this.url, this.sha256, this.size);
}

/// ¿Es [a] más nueva que [b]? («3.10.0» > «3.9.1»)
bool newerVersion(String a, String b) {
  List<int> n(String s) => [for (final p in s.replaceFirst('v', '').split('.')) int.tryParse(p) ?? 0];
  final x = n(a), y = n(b);
  for (var i = 0; i < x.length || i < y.length; i++) {
    final d = (i < x.length ? x[i] : 0) - (i < y.length ? y[i] : 0);
    if (d != 0) return d > 0;
  }
  return false;
}

/// Lee la respuesta de GitHub. Null si esa versión no trae un APK del repositorio con su huella.
AppRelease? parseRelease(Map<String, dynamic> j) {
  if (j['draft'] == true || j['prerelease'] == true) return null;
  for (final a in (j['assets'] as List? ?? [])) {
    final url = '${a['browser_download_url']}', digest = '${a['digest']}';
    if (a['name'] != _asset || !url.startsWith(_downloads)) continue;
    if (!RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(digest)) continue;
    return AppRelease('${j['tag_name']}'.replaceFirst('v', ''), '${j['body'] ?? ''}'.trim(), url, digest.substring(7),
        (a['size'] ?? 0) as int);
  }
  return null;
}

enum UpdatePhase { idle, checking, downloading, installing }

/// Actualiza la app desde GitHub: mira si hay versión nueva, baja el APK,
/// comprueba su huella y se lo da a Android para que lo instale.
class Updater extends ChangeNotifier {
  Updater._();
  static final instance = Updater._();

  String current = '';
  AppRelease? release; // solo si es más nueva que la instalada
  UpdatePhase phase = UpdatePhase.idle;
  double progress = 0;
  String? error;
  bool checked = false;

  void _set(void Function() f) {
    f();
    notifyListeners();
  }

  /// Al abrir la app: como mucho cada 6 horas y sin molestar si falla.
  Future<void> autoCheck() async {
    final p = await SharedPreferences.getInstance();
    final now = DateTime.now().millisecondsSinceEpoch;
    if (now - (p.getInt('updateCheck') ?? 0) < const Duration(hours: 6).inMilliseconds && release == null) {
      final v = p.getString('updateFound');
      current = await LzNative.version();
      if (v == null || !newerVersion(v, current)) return;
    }
    await check();
    if (error != null) _set(() => error = null);
  }

  Future<void> check() async {
    if (phase != UpdatePhase.idle) return;
    _set(() => (phase = UpdatePhase.checking, error = null));
    try {
      current = await LzNative.version();
      final r = await http.get(Uri.parse(_releases),
          headers: {'Accept': 'application/vnd.github+json'}).timeout(const Duration(seconds: 12));
      if (r.statusCode != 200) throw HttpException('GitHub ha contestado ${r.statusCode}');
      final found = parseRelease(jsonDecode(utf8.decode(r.bodyBytes)));
      release = found != null && newerVersion(found.version, current) ? found : null;
      checked = true;
      final p = await SharedPreferences.getInstance();
      await p.setInt('updateCheck', DateTime.now().millisecondsSinceEpoch);
      release == null ? await p.remove('updateFound') : await p.setString('updateFound', release!.version);
    } catch (_) {
      error = 'No se ha podido mirar si hay versiones nuevas. Comprueba que tienes internet.';
    }
    _set(() => phase = UpdatePhase.idle);
  }

  Future<void> install() async {
    final r = release;
    if (r == null || phase != UpdatePhase.idle) return;
    // Primero el permiso, para no descargar en balde.
    if (!await LzNative.canInstall()) {
      _set(() => error = 'Activa «Permitir de esta fuente» para Lanzadera, vuelve aquí y pulsa Actualizar otra vez.');
      await LzNative.askInstallPermission();
      return;
    }
    _set(() => (phase = UpdatePhase.downloading, progress = 0, error = null));
    final file = File('${Directory.systemTemp.path}/lanzadera-$_asset');
    final client = http.Client();
    try {
      final res = await client.send(http.Request('GET', Uri.parse(r.url))).timeout(const Duration(seconds: 20));
      if (res.statusCode != 200) throw HttpException('${res.statusCode}');
      final out = file.openWrite();
      var got = 0;
      try {
        await for (final chunk in res.stream.timeout(const Duration(seconds: 30))) {
          got += chunk.length;
          if (got > _maxSize) throw const HttpException('demasiado grande');
          out.add(chunk);
          final p = r.size > 0 ? got / r.size : 0.0;
          if (p - progress > .01) _set(() => progress = p.clamp(0, 1));
        }
      } finally {
        await out.close();
      }
      _set(() => phase = UpdatePhase.installing);
      // Android comprueba la huella mientras copia el archivo y luego avisa.
      final msg = await LzNative.install(file.path, r.sha256);
      if (msg != null) error = msg;
    } catch (_) {
      error = 'La descarga se ha cortado. Vuelve a intentarlo.';
    } finally {
      client.close();
      if (file.existsSync()) file.deleteSync();
    }
    _set(() => phase = UpdatePhase.idle);
  }
}
