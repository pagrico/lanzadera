package com.example.lanzadera_movil

import android.content.Context
import android.content.SharedPreferences
import android.os.Handler
import android.os.Looper
import android.widget.Toast
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/**
 * Manda órdenes al PC sin arrancar Flutter: lo usan el botón de ajustes
 * rápidos y los accesos directos. Lee el PC actual de lo que guarda la app
 * (shared_preferences: archivo «FlutterSharedPreferences», claves con «flutter.»).
 */
object QuickMenu {
    data class Pc(val name: String, val host: String, val port: Int, val token: String)

    private fun prefs(ctx: Context): SharedPreferences =
        ctx.getSharedPreferences("FlutterSharedPreferences", Context.MODE_PRIVATE)

    fun currentPc(ctx: Context): Pc? {
        val p = prefs(ctx)
        val raw = p.getString("flutter.pcs", null)
        if (raw == null) {
            // Versión antigua de la app: un único PC en claves sueltas.
            val host = p.getString("flutter.host", null) ?: return null
            val token = p.getString("flutter.token", null) ?: return null
            val port = runCatching { p.getLong("flutter.port", 47800L).toInt() }.getOrDefault(47800)
            return Pc(p.getString("flutter.pcName", null) ?: host, host, port, token)
        }
        val arr = runCatching { JSONArray(raw) }.getOrNull() ?: return null
        if (arr.length() == 0) return null
        val cur = p.getString("flutter.currentPc", null)
        var chosen = arr.getJSONObject(0)
        for (i in 0 until arr.length()) {
            val o = arr.getJSONObject(i)
            if (o.optString("id") == cur) chosen = o
        }
        return Pc(
            chosen.optString("name"),
            chosen.optString("host"),
            chosen.optInt("port", 47800),
            chosen.optString("token"),
        )
    }

    /** Abre el menú rápido en el PC y avisa con un mensaje. */
    fun openMenu(ctx: Context, done: (ok: Boolean, msg: String) -> Unit) =
        post(ctx, "action", JSONObject().put("action", "quick").put("value", JSONObject.NULL)) { err, pc ->
            done(err == null, err ?: "Menú rápido en $pc")
        }

    /** Manda una orden al PC. [done] recibe el error (null si ha ido bien) y el nombre del PC. */
    fun post(ctx: Context, path: String, body: JSONObject, done: (error: String?, pc: String) -> Unit) {
        val app = ctx.applicationContext
        val main = Handler(Looper.getMainLooper())
        val pc = currentPc(app)
        if (pc == null) {
            main.post { done("Abre Lanzadera y empareja un PC primero", "") }
            return
        }
        Thread {
            val error = try {
                val c = URL("http://${pc.host}:${pc.port}/r/$path").openConnection() as HttpURLConnection
                c.connectTimeout = 3000
                c.readTimeout = 5000
                c.requestMethod = "POST"
                c.doOutput = true
                c.setRequestProperty("Content-Type", "application/json")
                c.setRequestProperty("X-Lanzadera-Token", pc.token)
                c.outputStream.use { it.write(body.toString().toByteArray()) }
                val code = c.responseCode
                val text = (if (code < 400) c.inputStream else c.errorStream)?.bufferedReader()?.use { it.readText() } ?: ""
                c.disconnect()
                val res = runCatching { JSONObject(text) }.getOrNull()
                when {
                    code == 401 -> "${pc.name} no reconoce este móvil: abre la app para emparejarlo"
                    code == 404 -> "Actualiza Lanzadera en ${pc.name}"
                    code == 200 && res?.optBoolean("ok") == true -> null
                    else -> res?.optString("error")?.ifEmpty { null } ?: "${pc.name} no ha podido hacerlo"
                }
            } catch (e: Exception) {
                "No se encuentra ${pc.name}. ¿Está encendido?"
            }
            main.post { done(error, pc.name) }
        }.start()
    }

    fun toast(ctx: Context, msg: String) = Toast.makeText(ctx.applicationContext, msg, Toast.LENGTH_SHORT).show()
}
