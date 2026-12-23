package com.example.lanzadera_movil

import android.app.Activity
import android.os.Bundle

/**
 * Pantalla invisible que abren los accesos directos «Menú rápido» (del icono o
 * de la pantalla de inicio): manda la orden al PC y se cierra al momento.
 */
class QuickMenuActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = applicationContext
        QuickMenu.send(app, "quick") { _, msg -> QuickMenu.toast(app, msg) }
        finish()
    }
}
