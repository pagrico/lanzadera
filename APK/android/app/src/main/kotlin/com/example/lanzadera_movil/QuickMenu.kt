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

    /** Envía una acción («quick» abre el menú rápido) y avisa con un mensaje. */
    fun send(ctx: Context, action: String, done: (ok: Boolean, msg: String) -> Unit) {
        val app = ctx.applicationContext
        val main = Handler(Looper.getMainLooper())
        val pc = currentPc(app)
        if (pc == null) {
            main.post { done(false, "Abre Lanzadera y empareja un PC primero") }
            return
        }
        Thread {
            val (ok, msg) = try {
                val c = URL("http://${pc.host}:${pc.port}/r/action").openConnection() as HttpURLConnection
                c.connectTimeout = 3000
                c.readTimeout = 4000
                c.requestMethod = "POST"
                c.doOutput = true
                c.setRequestProperty("Content-Type", "application/json")
                c.setRequestProperty("X-Lanzadera-Token", pc.token)
                val body = JSONObject().put("action", action).put("value", JSONObject.NULL).toString()
                c.outputStream.use { it.write(body.toByteArray()) }
                val code = c.responseCode
                val text = (if (code < 400) c.inputStream else c.errorStream)?.bufferedReader()?.use { it.readText() } ?: ""
                c.disconnect()
                val good = code == 200 && runCatching { JSONObject(text).optBoolean("ok") }.getOrDefault(false)
                when {
                    good -> true to "Menú rápido en ${pc.name}"
                    code == 401 -> false to "${pc.name} ya no reconoce este móvil: abre la app para emparejarlo"
                    else -> false to "${pc.name} no ha podido abrir el menú rápido"
                }
            } catch (e: Exception) {
                false to "No se encuentra ${pc.name}. Abre la app para reconectar"
            }
            main.post { done(ok, msg) }
        }.start()
    }

    fun toast(ctx: Context, msg: String) = Toast.makeText(ctx.applicationContext, msg, Toast.LENGTH_SHORT).show()
}
