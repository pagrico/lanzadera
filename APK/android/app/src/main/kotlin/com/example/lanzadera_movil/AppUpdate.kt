package com.example.lanzadera_movil

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.security.MessageDigest

/**
 * Instala la versión nueva que ha bajado la app (updater.dart). La primera vez
 * Android pide permiso y confirmación; después, desde Android 12, la app puede
 * actualizarse sola sin más preguntas. Android solo acepta el APK si está
 * firmado con la misma clave que la versión instalada.
 */
object AppUpdate {
    private var pending: MethodChannel.Result? = null

    fun canInstall(ctx: Context): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.O || ctx.packageManager.canRequestPackageInstalls()

    fun askPermission(ctx: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        ctx.startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${ctx.packageName}"))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /** Contesta null cuando Android termina bien, o el motivo del fallo. */
    fun install(ctx: Context, path: String, sha256: String, result: MethodChannel.Result) {
        val app = ctx.applicationContext
        pending?.success("Se ha empezado otra instalación")
        pending = result
        Thread {
            val installer = app.packageManager.packageInstaller
            var id = -1
            try {
                val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
                params.setAppPackageName(app.packageName)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                    params.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
                }
                id = installer.createSession(params)
                installer.openSession(id).use { s ->
                    val file = File(path)
                    val md = MessageDigest.getInstance("SHA-256")
                    s.openWrite("lanzadera.apk", 0, file.length()).use { out ->
                        file.inputStream().use { input ->
                            val buf = ByteArray(1 shl 16)
                            while (true) {
                                val n = input.read(buf)
                                if (n < 0) break
                                md.update(buf, 0, n)
                                out.write(buf, 0, n)
                            }
                        }
                        s.fsync(out)
                    }
                    // La huella es la de lo que se acaba de entregar, no la de otra lectura.
                    if (md.digest().joinToString("") { "%02x".format(it) } != sha256) {
                        s.abandon()
                        finish("La descarga no coincide con la publicada y no se ha instalado.")
                        return@Thread
                    }
                    val flags = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0
                    val back = PendingIntent.getBroadcast(app, id, Intent(app, UpdateReceiver::class.java),
                        flags or PendingIntent.FLAG_UPDATE_CURRENT)
                    s.commit(back.intentSender)
                }
            } catch (e: Exception) {
                if (id >= 0) runCatching { installer.abandonSession(id) }
                finish("Android no ha podido instalar la versión nueva.")
            }
        }.start()
    }

    fun finish(msg: String?) {
        Handler(Looper.getMainLooper()).post {
            pending?.success(msg)
            pending = null
        }
    }
}

/** Lo que va diciendo Android durante la instalación. */
class UpdateReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val ask = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                if (ask == null) AppUpdate.finish("Android no ha podido pedir la confirmación.")
                else ctx.startActivity(ask.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
            PackageInstaller.STATUS_SUCCESS -> AppUpdate.finish(null)
            PackageInstaller.STATUS_FAILURE_ABORTED -> AppUpdate.finish("Has cancelado la instalación.")
            PackageInstaller.STATUS_FAILURE_CONFLICT, PackageInstaller.STATUS_FAILURE_INCOMPATIBLE ->
                AppUpdate.finish("Esta versión no es compatible con la instalada. Desinstala la app y descárgala de GitHub.")
            PackageInstaller.STATUS_FAILURE_STORAGE -> AppUpdate.finish("No queda espacio en el móvil.")
            else -> AppUpdate.finish("Android no ha podido instalar la versión nueva.")
        }
    }
}
