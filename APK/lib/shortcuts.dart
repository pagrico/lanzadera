import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

/// Atajos de Android (MainActivity.kt): accesos directos del icono, botón de
/// ajustes rápidos y acceso directo en la pantalla de inicio.
class LzShortcuts {
  static const _ch = MethodChannel('lanzadera/atajos');

  /// Pestaña que pide un acceso directo («raton», «mando», «biblioteca»…).
  static final pendingTab = ValueNotifier<String?>(null);

  static Future<void> init() async {
    if (kIsWeb || defaultTargetPlatform != TargetPlatform.android) return;
    _ch.setMethodCallHandler((call) async {
      if (call.method == 'abrir' && call.arguments is String) pendingTab.value = call.arguments as String;
    });
    try {
      final tab = await _ch.invokeMethod<String>('pestanaInicial');
      if (tab != null) pendingTab.value = tab;
    } catch (_) {}
  }

  static bool get available => !kIsWeb && defaultTargetPlatform == TargetPlatform.android;

  /// Pide a Android que añada el botón «Menú rápido» a los ajustes rápidos.
  /// Devuelve null si se ha mostrado el aviso del sistema, o un texto con
  /// instrucciones si este Android no lo permite (antes de Android 13).
  static Future<String?> addQuickSettingsTile() async {
    try {
      final ok = await _ch.invokeMethod<bool>('anadirAjustesRapidos');
      if (ok == true) return null;
    } catch (_) {}
    return 'Desliza la cortina de notificaciones hacia abajo dos veces, toca el lápiz (editar) '
        'y arrastra «Menú rápido» a tus botones.';
  }

  /// Pide a Android que ponga un icono «Menú rápido» en la pantalla de inicio.
  static Future<bool> pinHomeShortcut() async {
    try {
      return await _ch.invokeMethod<bool>('anadirAccesoDirecto') ?? false;
    } catch (_) {
      return false;
    }
  }
}
