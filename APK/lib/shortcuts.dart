import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

/// Lo que solo sabe hacer Android (MainActivity.kt): accesos directos, botón de
/// ajustes rápidos, widgets, instalar actualizaciones y pantalla encendida.
class LzNative {
  static const _ch = MethodChannel('lanzadera/atajos');

  /// Pestaña que pide un acceso directo o un widget («raton», «deck»…).
  static final pendingTab = ValueNotifier<String?>(null);

  static bool get available => !kIsWeb && defaultTargetPlatform == TargetPlatform.android;

  static Future<T?> _call<T>(String m, [Object? args]) async {
    if (!available) return null;
    try {
      return await _ch.invokeMethod<T>(m, args);
    } catch (_) {
      return null;
    }
  }

  static Future<void> init() async {
    if (!available) return;
    _ch.setMethodCallHandler((call) async {
      if (call.method == 'abrir' && call.arguments is String) pendingTab.value = call.arguments as String;
    });
    final tab = await _call<String>('pestanaInicial');
    if (tab != null) pendingTab.value = tab;
  }

  static Future<String> version() async => await _call<String>('version') ?? '3.2.0';

  /// Nombre del móvil («Pixel 8»), para distinguirlo en el PC.
  static Future<String> deviceName() async => await _call<String>('nombreMovil') ?? 'Móvil';

  static Future<void> keepAwake(bool on) => _call<void>('pantallaEncendida', on);

  // --- Actualizaciones ---------------------------------------------------------

  static Future<bool> canInstall() async => await _call<bool>('puedeInstalar') ?? false;
  static Future<void> askInstallPermission() => _call<void>('pedirPermisoInstalar');

  /// Instala el APK. Devuelve null si ha ido bien o el motivo del fallo.
  static Future<String?> install(String path, String sha256) async {
    if (!available) return 'Solo se puede actualizar en Android.';
    try {
      return await _ch.invokeMethod<String>('instalar', {'ruta': path, 'sha256': sha256});
    } catch (_) {
      return 'Android no ha podido instalar la versión nueva.';
    }
  }

  // --- Widgets y accesos directos ----------------------------------------------

  /// Datos para los widgets «Deck» y «Juegos» de la pantalla de inicio.
  static Future<void> updateWidgets(Map<String, dynamic> data) => _call<void>('actualizarWidgets', jsonEncode(data));

  /// Pide a Android que ponga un widget («mando», «deck» o «juegos»).
  static Future<bool> pinWidget(String kind) async => await _call<bool>('anadirWidget', kind) ?? false;

  /// Pide a Android que añada el botón «Menú rápido» a los ajustes rápidos.
  /// Devuelve null si se ha mostrado el aviso del sistema, o un texto con
  /// instrucciones si este Android no lo permite (antes de Android 13).
  static Future<String?> addQuickSettingsTile() async {
    if (await _call<bool>('anadirAjustesRapidos') == true) return null;
    return 'Desliza la cortina de notificaciones hacia abajo dos veces, toca el lápiz (editar) '
        'y arrastra «Menú rápido» a tus botones.';
  }

  /// Pide a Android que ponga un icono «Menú rápido» en la pantalla de inicio.
  static Future<bool> pinHomeShortcut() async => await _call<bool>('anadirAccesoDirecto') ?? false;
}
