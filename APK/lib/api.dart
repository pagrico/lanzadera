import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/painting.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

import 'models.dart';

const int defaultPort = 47800;
const int discoveryPort = 47801;

class ApiException implements Exception {
  final String message;
  final bool unauthorized;
  final bool network; // el PC no contesta (apagado, otra IP, VPN…)
  ApiException(this.message, {this.unauthorized = false, this.network = false});
  @override
  String toString() => message;
}

/// Un PC emparejado, guardado en el móvil.
class SavedPc {
  final String id; // id de Lanzadera; en versiones antiguas, la IP
  String name;
  String host;
  int port;
  String token;
  List<String> macs; // tarjetas de red, para encenderlo a distancia

  SavedPc(
      {required this.id,
      required this.name,
      required this.host,
      required this.port,
      required this.token,
      this.macs = const []});

  SavedPc.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? j['host'] ?? '',
        name = j['name'] ?? '',
        host = j['host'] ?? '',
        port = (j['port'] ?? defaultPort) as int,
        token = j['token'] ?? '',
        macs = [for (final m in (j['macs'] as List? ?? [])) '$m'];

  Map<String, dynamic> toJson() =>
      {'id': id, 'name': name, 'host': host, 'port': port, 'token': token, 'macs': macs};

  String get address => '$host:$port';
}

/// Los PCs emparejados y cuál se está usando.
class PcStore {
  static Future<List<SavedPc>> all() async {
    final p = await SharedPreferences.getInstance();
    final raw = p.getString('pcs');
    if (raw != null) {
      return [for (final j in jsonDecode(raw) as List) SavedPc.fromJson(j)];
    }
    // Versión anterior de la app: un único PC en claves sueltas.
    final host = p.getString('host'), token = p.getString('token');
    if (host == null || token == null) return [];
    final pc = SavedPc(
        id: host, name: p.getString('pcName') ?? host, host: host, port: p.getInt('port') ?? defaultPort, token: token);
    await _write([pc], current: pc.id);
    return [pc];
  }

  static Future<void> _write(List<SavedPc> pcs, {String? current}) async {
    final p = await SharedPreferences.getInstance();
    await p.setString('pcs', jsonEncode([for (final pc in pcs) pc.toJson()]));
    if (current != null) await p.setString('currentPc', current);
  }

  static Future<SavedPc?> current() async {
    final pcs = await all();
    if (pcs.isEmpty) return null;
    final id = (await SharedPreferences.getInstance()).getString('currentPc');
    return pcs.firstWhere((pc) => pc.id == id, orElse: () => pcs.first);
  }

  /// Guarda (o actualiza) un PC; por defecto pasa a ser el actual.
  static Future<void> save(SavedPc pc, {bool makeCurrent = true}) async {
    final pcs = await all();
    pcs.removeWhere((x) => x.id == pc.id || (x.host == pc.host && x.port == pc.port));
    pcs.add(pc);
    await _write(pcs, current: makeCurrent ? pc.id : null);
  }

  static Future<void> setCurrent(String id) async =>
      (await SharedPreferences.getInstance()).setString('currentPc', id);

  static Future<void> remove(String id) async {
    final pcs = await all()
      ..removeWhere((x) => x.id == id);
    await _write(pcs);
  }

  static Future<String?> lastHost() async => (await current())?.host;
}

/// Cliente del «control desde el móvil» de Lanzadera (remote.go en el PC).
class LanzaderaApi {
  final SavedPc pc;
  final http.Client _client;

  LanzaderaApi(this.pc, [http.Client? client]) : _client = client ?? http.Client();

  String get host => pc.host;
  int get port => pc.port;
  String get token => pc.token;
  String get pcName => pc.name;

  Uri _uri(String path) => Uri.parse('http://$host:$port/r/$path');

  Map<String, String> get authHeaders => {'X-Lanzadera-Token': token};

  /// Imagen de la biblioteca del PC.
  ImageProvider image(String name) =>
      NetworkImage('http://$host:$port/r/img/${Uri.encodeComponent(name)}', headers: authHeaders);

  Future<dynamic> _send(String path, {Object? body, Duration timeout = const Duration(seconds: 5)}) async {
    http.Response r;
    try {
      if (body == null) {
        r = await _client.get(_uri(path), headers: authHeaders).timeout(timeout);
      } else {
        r = await _client
            .post(_uri(path), headers: {...authHeaders, 'Content-Type': 'application/json'}, body: jsonEncode(body))
            .timeout(timeout);
      }
    } on TimeoutException {
      throw ApiException('$pcName no responde. ¿Está encendido y con Lanzadera abierta?', network: true);
    } on SocketException {
      throw ApiException('No se puede conectar con $pcName. Comprueba que el móvil está en la misma wifi.',
          network: true);
    } on http.ClientException {
      throw ApiException('No se puede conectar con $pcName.', network: true);
    }
    return _decode(r);
  }

  Future<RemoteState> state() async => RemoteState.fromJson(await _send('state'));
  Future<LiveState> live() async => LiveState.fromJson(await _send('live', timeout: const Duration(seconds: 3)));

  /// El Deck guardado en el PC (null si todavía no hay ninguno).
  Future<Map<String, dynamic>?> deck() async => await _send('deck') as Map<String, dynamic>?;
  Future<void> saveDeck(Map<String, dynamic> d) => _send('deck', body: d);

  /// Ejecuta en el PC las acciones de un botón, una detrás de otra.
  Future<dynamic> runSteps(List<Map<String, dynamic>> steps) =>
      _send('run', body: {'steps': steps}, timeout: const Duration(seconds: 30));

  Future<void> launch(String id) => _send('launch', body: {'id': id}, timeout: const Duration(seconds: 20));
  Future<void> applyMode(String id) => _send('mode', body: {'id': id}, timeout: const Duration(seconds: 30));
  Future<dynamic> action(String action, [Object? value]) =>
      _send('action', body: {'action': action, 'value': value});
  Future<void> text(String text) => _send('text', body: {'text': text});
  Future<void> unpair() => _send('unpair', body: {});

  /// Ratón: movimiento relativo, rueda o clic.
  Future<void> mouse({double dx = 0, double dy = 0, double scroll = 0, String click = ''}) =>
      _send('mouse', body: {'dx': dx, 'dy': dy, 'scroll': scroll, 'click': click}, timeout: const Duration(seconds: 2));

  void close() => _client.close();

  /// Si el PC ha cambiado de IP (el router le dio otra), lo busca en la wifi y
  /// guarda la nueva dirección. Devuelve true si lo ha encontrado en otro sitio.
  Future<bool> relocate() async {
    await for (final found in discoverPcs()) {
      // Por id; o por nombre si se emparejó con una Lanzadera sin id (2.3.0).
      final same = (found.id.isNotEmpty && found.id == pc.id) || found.name == pc.name;
      if (same && found.address != pc.address) {
        pc
          ..host = found.host
          ..port = found.port
          ..name = found.name;
        await PcStore.save(pc);
        return true;
      }
    }
    return false;
  }

  // --- Emparejamiento --------------------------------------------------------

  static Future<LanzaderaApi> pair(PcInfo info, String pin, String device) async {
    http.Response r;
    try {
      r = await http
          .post(Uri.parse('http://${info.host}:${info.port}/r/pair'),
              headers: {'Content-Type': 'application/json'}, body: jsonEncode({'pin': pin, 'device': device}))
          .timeout(const Duration(seconds: 6));
    } on TimeoutException {
      throw ApiException('El PC no responde.', network: true);
    } on SocketException {
      throw ApiException('No se puede conectar con ${info.address}.', network: true);
    }
    final res = _decode(r) as Map<String, dynamic>;
    final pc = SavedPc(
      id: (res['id'] as String?)?.isNotEmpty == true ? res['id'] : (info.id.isNotEmpty ? info.id : info.host),
      name: res['name'] ?? info.name,
      host: info.host,
      port: info.port,
      token: res['token'],
    );
    await PcStore.save(pc);
    return LanzaderaApi(pc);
  }

  /// Comprueba que en esa dirección hay una Lanzadera (para la conexión manual).
  static Future<PcInfo> hello(String host, int port, {Duration timeout = const Duration(seconds: 4)}) async {
    try {
      final r = await http.get(Uri.parse('http://$host:$port/r/hello')).timeout(timeout);
      final j = _decode(r) as Map<String, dynamic>;
      if (j['app'] != 'lanzadera') throw ApiException('No es una Lanzadera');
      return PcInfo(
          id: j['id'] ?? '', name: j['name'] ?? host, host: host, port: port, version: j['version'] ?? '');
    } on ApiException {
      rethrow;
    } catch (_) {
      throw ApiException(
          'No hay ninguna Lanzadera en $host:$port.\n'
          'En el PC: icono de la bandeja › «Control desde el móvil» tiene que estar activado.',
          network: true);
    }
  }

  static dynamic _decode(http.Response r) {
    Map<String, dynamic> j;
    try {
      j = jsonDecode(utf8.decode(r.bodyBytes)) as Map<String, dynamic>;
    } catch (_) {
      throw ApiException('Respuesta inesperada del PC (${r.statusCode}).');
    }
    if (j['ok'] != true) {
      throw ApiException(j['error'] ?? 'Error ${r.statusCode}', unauthorized: r.statusCode == 401);
    }
    return j['result'];
  }
}

/// Paquete «mágico» de Wake-on-LAN: 6 bytes FF y la dirección física 16 veces.
List<int>? magicPacket(String mac) {
  final b = [for (final p in mac.split(RegExp('[:-]'))) int.tryParse(p, radix: 16) ?? -1];
  if (b.length != 6 || b.any((x) => x < 0 || x > 255)) return null;
  return [for (var i = 0; i < 6; i++) 0xFF, for (var i = 0; i < 16; i++) ...b];
}

/// Enciende un PC apagado o suspendido. Nadie contesta a este aviso: el PC
/// tiene que tener activado Wake-on-LAN en la BIOS y en su tarjeta de red.
Future<void> wakePc(SavedPc pc) async {
  final s = await RawDatagramSocket.bind(InternetAddress.anyIPv4, 0);
  try {
    s.broadcastEnabled = true;
    final targets = <InternetAddress>{InternetAddress('255.255.255.255')};
    for (final a in await _lanAddresses()) {
      final b = a.rawAddress;
      targets.add(InternetAddress('${b[0]}.${b[1]}.${b[2]}.255'));
    }
    for (var n = 0; n < 3; n++) {
      for (final p in pc.macs.map(magicPacket).nonNulls) {
        for (final t in targets) {
          try {
            s.send(p, t, 9);
          } catch (_) {}
        }
      }
      await Future.delayed(const Duration(milliseconds: 150));
    }
  } finally {
    s.close();
  }
}

/// Direcciones IPv4 del móvil en la wifi (sin VPN ni datos móviles).
Future<List<InternetAddress>> _lanAddresses() async {
  final out = <InternetAddress>[];
  try {
    for (final i in await NetworkInterface.list(type: InternetAddressType.IPv4)) {
      final n = i.name.toLowerCase();
      if (n.startsWith('tun') || n.startsWith('ppp') || n.startsWith('rmnet') || n.startsWith('ccmni')) continue;
      for (final a in i.addresses) {
        final b = a.rawAddress;
        final private = b[0] == 10 || (b[0] == 172 && b[1] >= 16 && b[1] < 32) || (b[0] == 192 && b[1] == 168);
        if (!a.isLoopback && private) out.add(a);
      }
    }
  } catch (_) {}
  return out;
}

/// ¿Hay una VPN activa en el móvil? (puede impedir llegar al PC)
Future<bool> phoneVpnActive() async {
  try {
    final list = await NetworkInterface.list();
    return list.any((i) => i.name.toLowerCase().startsWith('tun') || i.name.toLowerCase().startsWith('ppp'));
  } catch (_) {
    return false;
  }
}

/// Busca PCs con Lanzadera en la red local:
/// 1) difusión UDP (rápida), a 255.255.255.255 y a la difusión de la propia red;
/// 2) a la vez, prueba una a una las direcciones de la red por HTTP, por si el
///    router o el firewall bloquean la difusión.
Stream<PcInfo> discoverPcs({Duration timeout = const Duration(seconds: 6)}) {
  final ctrl = StreamController<PcInfo>();
  RawDatagramSocket? socket;
  Timer? resend, stop;
  final seen = <String>{}; // direcciones ya probadas o encontradas
  final pcsSeen = <String>{}; // un PC con varias direcciones (p. ej. con VPN) sale una vez
  var done = false;

  void found(PcInfo pc) {
    seen.add(pc.host);
    if (!done && pcsSeen.add(pc.id.isNotEmpty ? pc.id : pc.name)) ctrl.add(pc);
  }

  Future<void> finish() async {
    if (done) return;
    done = true;
    resend?.cancel();
    stop?.cancel();
    socket?.close();
    await ctrl.close();
  }

  () async {
    final lan = await _lanAddresses();
    final targets = <InternetAddress>{InternetAddress('255.255.255.255')};
    for (final a in lan) {
      final b = a.rawAddress;
      targets.add(InternetAddress('${b[0]}.${b[1]}.${b[2]}.255'));
    }
    try {
      socket = await RawDatagramSocket.bind(InternetAddress.anyIPv4, 0);
      socket!.broadcastEnabled = true;
      socket!.listen((e) {
        if (e != RawSocketEvent.read) return;
        final d = socket!.receive();
        if (d == null) return;
        try {
          final j = jsonDecode(utf8.decode(d.data)) as Map<String, dynamic>;
          if (j['app'] != 'lanzadera') return;
          found(PcInfo(
              id: j['id'] ?? '',
              name: j['name'] ?? d.address.address,
              host: d.address.address,
              port: (j['port'] ?? defaultPort) as int,
              version: j['version'] ?? ''));
        } catch (_) {}
      });
      final msg = utf8.encode('LANZADERA?');
      void ping() {
        for (final t in targets) {
          try {
            socket?.send(msg, t, discoveryPort);
          } catch (_) {}
        }
      }

      ping();
      resend = Timer.periodic(const Duration(milliseconds: 700), (_) => ping());
    } catch (_) {
      // Sin UDP: queda la búsqueda por HTTP.
    }
    stop = Timer(timeout, finish);

    // Plan B: probar cada dirección de la red (/24) por HTTP, de 32 en 32.
    final hosts = <String>[];
    for (final a in lan) {
      final b = a.rawAddress;
      for (var i = 1; i < 255; i++) {
        if (i != b[3]) hosts.add('${b[0]}.${b[1]}.${b[2]}.$i');
      }
    }
    await Future.delayed(const Duration(milliseconds: 600)); // da ventaja al UDP
    for (var i = 0; i < hosts.length && !done; i += 32) {
      await Future.wait(hosts.skip(i).take(32).where((h) => !seen.contains(h)).map((h) async {
        try {
          found(await LanzaderaApi.hello(h, defaultPort, timeout: const Duration(milliseconds: 800)));
        } catch (_) {}
      }));
    }
  }();
  ctrl.onCancel = finish;
  return ctrl.stream;
}
