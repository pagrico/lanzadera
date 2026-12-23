package com.example.lanzadera_movil

import android.app.StatusBarManager
import android.content.ComponentName
import android.content.Intent
import android.content.pm.ShortcutInfo
import android.content.pm.ShortcutManager
import android.graphics.drawable.Icon
import android.os.Build
import android.provider.Settings
import android.view.WindowManager
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

/**
 * Además de Flutter: atajos de Android (canal «lanzadera/atajos").
 * - Los accesos directos «Ratón» y «Mando» del icono traen el extra «pestana».
 * - Desde la app se puede pedir añadir el botón de ajustes rápidos o un icono
 *   «Menú rápido» en la pantalla de inicio.
 */
class MainActivity : FlutterActivity() {
    private var channel: MethodChannel? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val ch = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "lanzadera/atajos")
        channel = ch
        ch.setMethodCallHandler { call, result ->
            when (call.method) {
                "pestanaInicial" -> {
                    result.success(intent?.getStringExtra(EXTRA_TAB))
                    intent?.removeExtra(EXTRA_TAB)
                }
                "anadirAjustesRapidos" -> result.success(requestTile())
                "anadirAccesoDirecto" -> result.success(pinShortcut())
                "anadirWidget" -> result.success(LzWidgets.pin(this, call.arguments as String))
                "actualizarWidgets" -> {
                    LzWidgets.store(this, call.arguments as String)
                    result.success(null)
                }
                "version" -> result.success(packageManager.getPackageInfo(packageName, 0).versionName)
                "nombreMovil" -> result.success(deviceName())
                "pantallaEncendida" -> {
                    if (call.arguments == true) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                    else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
                    result.success(null)
                }
                "puedeInstalar" -> result.success(AppUpdate.canInstall(this))
                "pedirPermisoInstalar" -> {
                    AppUpdate.askPermission(this)
                    result.success(null)
                }
                "instalar" -> AppUpdate.install(this, call.argument("ruta")!!, call.argument("sha256")!!, result)
                else -> result.notImplemented()
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        intent.getStringExtra(EXTRA_TAB)?.let { channel?.invokeMethod("abrir", it) }
    }

    /** «Pixel 8», «TCL 55C735»… para distinguir cada móvil en el PC. */
    private fun deviceName(): String =
        Settings.Global.getString(contentResolver, Settings.Global.DEVICE_NAME)?.ifBlank { null } ?: Build.MODEL ?: "Móvil"

    /** Android 13+: el sistema pregunta si se añade el botón a los ajustes rápidos. */
    private fun requestTile(): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return false
        val sbm = getSystemService(StatusBarManager::class.java) ?: return false
        sbm.requestAddTileService(
            ComponentName(this, QuickMenuTile::class.java),
            getString(R.string.atajo_menu_rapido),
            Icon.createWithResource(this, R.drawable.ic_qs_quick),
            mainExecutor,
        ) { }
        return true
    }

    /** Android 8+: icono «Menú rápido» en la pantalla de inicio. */
    private fun pinShortcut(): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return false
        val sm = getSystemService(ShortcutManager::class.java) ?: return false
        if (!sm.isRequestPinShortcutSupported) return false
        val info = ShortcutInfo.Builder(this, "menu_rapido_inicio")
            .setShortLabel(getString(R.string.atajo_menu_rapido))
            .setLongLabel(getString(R.string.atajo_menu_rapido_largo))
            .setIcon(Icon.createWithResource(this, R.mipmap.ic_sc_quick))
            .setIntent(Intent(this, QuickMenuActivity::class.java).setAction(Intent.ACTION_VIEW))
            .build()
        return sm.requestPinShortcut(info, null)
    }

    companion object {
        const val EXTRA_TAB = "pestana"
    }
}
