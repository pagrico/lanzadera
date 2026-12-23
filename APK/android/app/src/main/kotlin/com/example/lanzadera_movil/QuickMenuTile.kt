package com.example.lanzadera_movil

import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/** Botón «Menú rápido» de los ajustes rápidos (la cortina de notificaciones). */
class QuickMenuTile : TileService() {
    override fun onStartListening() {
        super.onStartListening()
        val tile = qsTile ?: return
        tile.state = Tile.STATE_INACTIVE
        tile.label = getString(R.string.atajo_menu_rapido)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = QuickMenu.currentPc(this)?.name ?: "Lanzadera"
        }
        tile.updateTile()
    }

    override fun onClick() {
        super.onClick()
        qsTile?.let {
            it.state = Tile.STATE_ACTIVE
            it.updateTile()
        }
        val app = applicationContext
        QuickMenu.send(app, "quick") { _, msg ->
            QuickMenu.toast(app, msg)
            qsTile?.let {
                it.state = Tile.STATE_INACTIVE
                it.updateTile()
            }
        }
    }
}
