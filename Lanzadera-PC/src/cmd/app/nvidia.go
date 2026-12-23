//go:build windows

package main

// Botón «FPS NVIDIA» del menú rápido: pulsa Alt+R (estadísticas de la
// superposición de NVIDIA) en el juego. Si la superposición no está en
// marcha, abre antes la app de NVIDIA (o GeForce Experience).

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

type nvidiaTool struct {
	app     string // ejecutable que hay que abrir
	overlay string // proceso de la superposición
}

func nvidiaFind() (nvidiaTool, bool) {
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		pf = `C:\Program Files`
	}
	base := filepath.Join(pf, "NVIDIA Corporation")
	for _, t := range []nvidiaTool{
		{filepath.Join(base, "NVIDIA App", "CEF", "NVIDIA App.exe"), "nvidia overlay.exe"},
		{filepath.Join(base, "NVIDIA GeForce Experience", "NVIDIA GeForce Experience.exe"), "nvidia share.exe"},
	} {
		if _, err := os.Stat(t.app); err == nil {
			return t, true
		}
	}
	return nvidiaTool{}, false
}

func nvidiaRunning(t nvidiaTool) bool {
	return len(findPIDs(map[string]bool{strings.ToLower(t.overlay): true})) > 0
}

// nvidiaStats se llama con el menú ya cerrado y el juego otra vez delante.
func nvidiaStats(game uintptr) {
	t, ok := nvidiaFind()
	if !ok {
		showOSD("No se encuentra la app de NVIDIA", "#ff5a6a", "Instala la app de NVIDIA para ver los FPS con Alt+R")
		return
	}
	if !nvidiaRunning(t) {
		showOSD("Abriendo NVIDIA…", "#76b900", "Las estadísticas saldrán en cuanto esté lista")
		if err := shellOpen(t.app, ""); err != nil {
			showOSD("No se pudo abrir la app de NVIDIA", "#ff5a6a", err.Error())
			return
		}
		deadline := time.Now().Add(20 * time.Second)
		for !nvidiaRunning(t) {
			if time.Now().After(deadline) {
				showOSD("La superposición de NVIDIA no arranca", "#ff5a6a", "Actívala en la app de NVIDIA › Ajustes › Superposición")
				return
			}
			time.Sleep(400 * time.Millisecond)
		}
		time.Sleep(2500 * time.Millisecond) // que termine de prepararse
		// La app de NVIDIA se pone delante al abrirse: vuelve el juego.
		if game != 0 {
			if v, _, _ := procIsWindowVisible.Call(game); v != 0 {
				focusWindow(game)
				time.Sleep(500 * time.Millisecond)
			}
		}
	} else {
		time.Sleep(350 * time.Millisecond)
	}
	keyCombo(vkMenu, 'R')
}
