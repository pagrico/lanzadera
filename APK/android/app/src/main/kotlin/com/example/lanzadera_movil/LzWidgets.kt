package com.example.lanzadera_movil

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Typeface
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import android.text.TextUtils
import android.view.View
import android.widget.RemoteViews
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.URL

/**
 * Widgets de la pantalla de inicio. Los tres son teclas como las del Deck: la
 * app manda qué enseña cada uno (nombre, icono, color y acciones) y al tocar
 * una tecla se le pide al PC que ejecute sus acciones, sin abrir la app.
 */
object LzWidgets {
    private val kinds = mapOf(
        "mando" to RemoteWidget::class.java,
        "deck" to DeckWidget::class.java,
        "games" to GamesWidget::class.java,
    )
    private val cells = intArrayOf(R.id.k0, R.id.k1, R.id.k2, R.id.k3, R.id.k4, R.id.k5, R.id.k6, R.id.k7)

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("LzWidgets", Context.MODE_PRIVATE)
    private fun imageDir(ctx: Context) = File(ctx.filesDir, "widgets").apply { mkdirs() }

    /** Guarda lo que manda la app, baja las carátulas que falten y repinta. */
    fun store(ctx: Context, json: String) {
        val app = ctx.applicationContext
        if (prefs(app).getString("datos", null) == json) return
        prefs(app).edit().putString("datos", json).apply()
        redraw(app)
        Thread {
            val data = runCatching { JSONObject(json) }.getOrNull() ?: return@Thread
            val names = kinds.keys.flatMap { keys(data, it) }.map { it.optString("image") }.filter { it.isNotEmpty() }.toSet()
            imageDir(app).listFiles()?.filter { it.name !in names }?.forEach { it.delete() }
            var changed = false
            for (n in names) changed = fetchImage(app, n) || changed
            if (changed) redraw(app)
        }.start()
    }

    private fun keys(data: JSONObject, kind: String): List<JSONObject> {
        val a: JSONArray = data.optJSONArray(kind) ?: return emptyList()
        return (0 until minOf(a.length(), cells.size)).map { a.getJSONObject(it) }
    }

    private fun fetchImage(ctx: Context, name: String): Boolean {
        if (name.contains('/') || name.contains("..")) return false
        val out = File(imageDir(ctx), name)
        val pc = QuickMenu.currentPc(ctx)
        if (out.exists() || pc == null) return false
        return runCatching {
            val c = URL("http://${pc.host}:${pc.port}/r/img/${Uri.encode(name)}").openConnection() as HttpURLConnection
            c.connectTimeout = 4000
            c.readTimeout = 8000
            c.setRequestProperty("X-Lanzadera-Token", pc.token)
            val bytes = c.inputStream.use { it.readBytes() }
            val opt = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opt)
            val sample = maxOf(1, opt.outWidth / 260)
            val bmp = BitmapFactory.decodeByteArray(bytes, 0, bytes.size,
                BitmapFactory.Options().apply { inSampleSize = sample }) ?: return false
            out.outputStream().use { bmp.compress(Bitmap.CompressFormat.JPEG, 88, it) }
            true
        }.getOrDefault(false)
    }

    private fun redraw(ctx: Context) {
        val m = AppWidgetManager.getInstance(ctx)
        for ((kind, cls) in kinds) for (id in m.getAppWidgetIds(ComponentName(ctx, cls))) draw(ctx, m, kind, id)
    }

    fun draw(ctx: Context, m: AppWidgetManager, kind: String, id: Int) {
        val v = RemoteViews(ctx.packageName, R.layout.widget_teclas)
        val data = prefs(ctx).getString("datos", null)?.let { runCatching { JSONObject(it) }.getOrNull() }
        val keys = if (data == null) emptyList() else keys(data, kind)
        val o = m.getAppWidgetOptions(id)
        val land = ctx.resources.configuration.orientation == android.content.res.Configuration.ORIENTATION_LANDSCAPE
        val wDp = o.getInt(if (land) AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH else AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, 300).coerceIn(120, 900)
        val hDp = o.getInt(if (land) AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT else AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT, 150).coerceIn(50, 700)
        val rows = if (keys.size > 4 && hDp >= 104) 2 else 1
        val dp = ctx.resources.displayMetrics.density
        val w = ((wDp - 14) / 4f - 6) * dp
        val h = ((hDp - 14) / rows.toFloat() - 6) * dp

        v.setViewVisibility(R.id.vacio, if (keys.isEmpty()) View.VISIBLE else View.GONE)
        v.setViewVisibility(R.id.fila0, if (keys.isEmpty()) View.GONE else View.VISIBLE)
        v.setViewVisibility(R.id.fila1, if (rows == 2) View.VISIBLE else View.GONE)
        val open = Intent(ctx, MainActivity::class.java).setAction(Intent.ACTION_VIEW)
        v.setOnClickPendingIntent(android.R.id.background,
            PendingIntent.getActivity(ctx, 0, open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT))
        for (i in 0 until rows * 4) {
            val k = keys.getOrNull(i)
            v.setViewVisibility(cells[i], if (k == null) View.INVISIBLE else View.VISIBLE)
            if (k == null) continue
            v.setImageViewBitmap(cells[i], keyBitmap(ctx, k, w.toInt().coerceAtLeast(40), h.toInt().coerceAtLeast(40)))
            v.setContentDescription(cells[i], k.optString("label"))
            v.setOnClickPendingIntent(cells[i], press(ctx, kind, i, k))
        }
        m.updateAppWidget(id, v)
    }

    private fun press(ctx: Context, kind: String, i: Int, k: JSONObject): PendingIntent {
        val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        val uri = Uri.parse("lanzadera://tecla/$kind/$i") // distingue cada PendingIntent
        // Apagar o reiniciar se confirma dentro de la app.
        if (k.optBoolean("danger")) {
            return PendingIntent.getActivity(ctx, 0, Intent(ctx, MainActivity::class.java)
                .setAction(Intent.ACTION_VIEW).setData(uri).putExtra(MainActivity.EXTRA_TAB, "deck"), flags)
        }
        return PendingIntent.getBroadcast(ctx, 0, Intent(ctx, WidgetKeyReceiver::class.java)
            .setData(uri).putExtra("pasos", k.optJSONArray("steps").toString()).putExtra("nombre", k.optString("label")), flags)
    }

    /** Dibuja una tecla: carátula, o icono y nombre sobre su color. */
    private fun keyBitmap(ctx: Context, k: JSONObject, w: Int, h: Int): Bitmap {
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val c = Canvas(bmp)
        val dp = ctx.resources.displayMetrics.density
        val all = RectF(0f, 0f, w.toFloat(), h.toFloat())
        c.clipPath(Path().apply { addRoundRect(all, 16 * dp, 16 * dp, Path.Direction.CW) })
        val color = k.optLong("color", 0xFF7C5CFF).toInt()
        c.drawColor(mix(color, 0xFF161A22.toInt(), .2f))
        val image = k.optString("image")
        val cover = if (image.isEmpty()) null else BitmapFactory.decodeFile(File(imageDir(ctx), image).path)
        if (cover != null) {
            // Recorte centrado que llena la tecla.
            val s = maxOf(w / cover.width.toFloat(), h / cover.height.toFloat())
            val sw = (w / s).toInt()
            val sh = (h / s).toInt()
            val x = (cover.width - sw) / 2
            val y = (cover.height - sh) / 3
            c.drawBitmap(cover, Rect(x, y, x + sw, y + sh), all, Paint(Paint.FILTER_BITMAP_FLAG))
            return bmp
        }
        val label = k.optString("label")
        val withLabel = label.isNotEmpty() && h > 58 * dp
        val size = minOf(w * .5f, h * if (withLabel) .42f else .6f)
        val icon = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            this.color = mix(Color.WHITE, color, .3f)
            textSize = size
            textAlign = Paint.Align.CENTER
            typeface = Typeface.createFromAsset(ctx.assets, "flutter_assets/fonts/MaterialIcons-Regular.otf")
        }
        val cy = if (withLabel) h * .4f else h / 2f
        c.drawText(String(Character.toChars(k.optInt("glyph"))), w / 2f, cy - (icon.ascent() + icon.descent()) / 2, icon)
        if (withLabel) {
            val t = TextPaint(Paint.ANTI_ALIAS_FLAG).apply {
                this.color = 0xFFEEF1F8.toInt()
                textSize = 12 * dp
                typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
            }
            val text = StaticLayout.Builder.obtain(label, 0, label.length, t, (w - 8 * dp).toInt().coerceAtLeast(1))
                .setAlignment(Layout.Alignment.ALIGN_CENTER)
                .setMaxLines(if (h > 90 * dp) 2 else 1)
                .setEllipsize(TextUtils.TruncateAt.END)
                .setIncludePad(false)
                .build()
            c.translate(4 * dp, h * .8f - text.height / 2f)
            text.draw(c)
        }
        return bmp
    }

    private fun mix(a: Int, b: Int, t: Float): Int = Color.rgb(
        (Color.red(a) * t + Color.red(b) * (1 - t)).toInt(),
        (Color.green(a) * t + Color.green(b) * (1 - t)).toInt(),
        (Color.blue(a) * t + Color.blue(b) * (1 - t)).toInt(),
    )

    /** Android 8+: el sistema pregunta dónde poner el widget. */
    fun pin(ctx: Context, name: String): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return false
        val cls = kinds[if (name == "juegos") "games" else name] ?: return false
        val m = AppWidgetManager.getInstance(ctx)
        return m.isRequestPinAppWidgetSupported && m.requestPinAppWidget(ComponentName(ctx, cls), null, null)
    }
}

abstract class LzWidget(private val kind: String) : AppWidgetProvider() {
    override fun onUpdate(ctx: Context, m: AppWidgetManager, ids: IntArray) = ids.forEach { LzWidgets.draw(ctx, m, kind, it) }
    override fun onAppWidgetOptionsChanged(ctx: Context, m: AppWidgetManager, id: Int, o: Bundle) = LzWidgets.draw(ctx, m, kind, id)
}

class RemoteWidget : LzWidget("mando")
class DeckWidget : LzWidget("deck")
class GamesWidget : LzWidget("games")

/** Una tecla pulsada: el PC ejecuta sus acciones. Solo avisa si falla o si abre algo. */
class WidgetKeyReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        val steps = runCatching { JSONArray(intent.getStringExtra("pasos")) }.getOrNull() ?: return
        val name = intent.getStringExtra("nombre") ?: ""
        val opens = (0 until steps.length()).any { steps.getJSONObject(it).optString("do") in setOf("launch", "mode", "openUrl") }
        val pending = goAsync()
        QuickMenu.post(ctx, "run", JSONObject().put("steps", steps)) { error, pc ->
            if (error != null) QuickMenu.toast(ctx, error) else if (opens) QuickMenu.toast(ctx, "$name en $pc")
            pending.finish()
        }
    }
}
