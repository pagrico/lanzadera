//go:build windows

package main

// Mezclador de audio dentro del menú rápido: estado, acciones, sondeo de las
// sesiones de Windows y cola de cambios (el último valor manda).

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lanzadera/internal/win"
)

const wmMixData = win.WM_APP + 21

var (
	mixApps  []MixApp                 // lo que se muestra (hilo de la ventana)
	mixHold  = map[string]time.Time{} // cambios locales recientes: el sondeo no los pisa
	mixOpen  atomic.Bool
	mixGen   atomic.Int64
	mixFails = map[string]string{} // programas que Windows no deja cambiar

	mixEditing  bool // A pulsado: izquierda/derecha ajustan el volumen
	mixEditIdx  int
	mixEditOrig int

	mixPendMu sync.Mutex
	mixPend   *mixSnapshot

	mixReqMu   sync.Mutex
	mixReqs    = map[string]*mixReq{}
	mixKick    = make(chan struct{}, 1)
	mixWorker  sync.Once
	mixFailMu  sync.Mutex
	mixFailNew = map[string]string{}
)

type mixSnapshot struct {
	apps     []MixApp
	vol      int
	muted    bool
	out, in  string
	hasNames bool
}

type mixReq struct {
	vol  int
	mute *bool
}

// mixStep: cuánto sube o baja cada pulsación (Ajustes › Sonido).
func mixStep() int {
	if n, err := strconv.Atoi(GetSettings().MixStep); err == nil && n > 0 && n <= 25 {
		return n
	}
	return 5
}

func mixFind(key string) *MixApp {
	for i := range mixApps {
		if mixApps[i].Key == key {
			return &mixApps[i]
		}
	}
	return nil
}

// --- Apertura y cierre --------------------------------------------------------

func openMixer(focusID string) {
	if !mixOpen.Load() {
		apps, _ := ListMixApps()
		mixApps = apps
		if v, err := GetVolume(""); err == nil {
			selVolume = v
		}
		selMuted = isMuted()
	}
	selSub = "mix"
	selActions = buildMixActions()
	layoutTiles()
	selIndex = 0
	if focusID != "" {
		selFocusID(focusID)
	}
	if !mixOpen.Swap(true) {
		gen := mixGen.Add(1)
		go mixPoll(gen)
	}
	mixWorker.Do(func() { go mixWork() })
	if h := selHwnd.Load(); h != 0 {
		selRedraw()
	}
}

func closeMixer() {
	stopMixer()
	selSub = ""
	selOutName, selInName = currentAudioName(false), currentAudioName(true)
	selActions = buildActions()
	layoutTiles()
	selIndex = 0
	selFocusID("mixer")
	if h := selHwnd.Load(); h != 0 {
		selRedraw()
	}
}

func stopMixer() {
	mixEditing = false
	if mixOpen.Swap(false) {
		mixGen.Add(1)
	}
}

// selFocusID pone el foco en la tarjeta de esa acción (si está).
func selFocusID(id string) {
	for i, t := range selTiles {
		if t.act != nil && t.act.id == id {
			selIndex = i
			return
		}
	}
}

// --- Acciones -------------------------------------------------------------------

func buildMixActions() []*qAction {
	var a []*qAction
	a = append(a, &qAction{id: "mix:master", icon: icVolume, label: "Volumen general", group: "mixg", keepOpen: true, slider: true,
		sub:      func() string { return selOutName },
		level:    func() int { return maxInt(selVolume, 0) },
		muted:    func() bool { return selMuted },
		verbF:    func() string { return muteVerb(selMuted) },
		adjust:   func(d int) { mixSetMaster(maxInt(selVolume, 0) + d) },
		setLevel: func(v int) { mixSetMaster(v) },
		run: func() {
			selMuted = !selMuted
			m := selMuted
			queueMix("__master", -1, &m)
		}})
	a = append(a, &qAction{id: "mix:out", icon: icSpeaker, label: "Salida", group: "mixg", keepOpen: true, verb: "Elegir salida",
		sub: func() string { return selOutName }, subColor: func() uintptr { return win.RGB(61, 220, 132) },
		run: func() { openAudioSub("out") }})
	a = append(a, &qAction{id: "mix:in", icon: icMic, label: "Micrófono", group: "mixg", keepOpen: true, verb: "Elegir micrófono",
		sub: func() string { return selInName },
		run: func() { openAudioSub("in") }})
	for _, app := range mixApps {
		key := app.Key
		var icon rune
		if app.System {
			icon = icVolume
		}
		a = append(a, &qAction{id: "app:" + key, icon: icon, label: app.Name, group: "mixa", keepOpen: true, slider: true, iconPath: app.Path,
			level: func() int {
				if m := mixFind(key); m != nil {
					return m.Volume
				}
				return 0
			},
			muted: func() bool {
				m := mixFind(key)
				return m != nil && m.Muted
			},
			playing: func() bool {
				m := mixFind(key)
				return m != nil && m.Playing
			},
			note: func() string {
				if f := mixFails[key]; f != "" {
					return f
				}
				if m := mixFind(key); m != nil && !m.Controlled {
					return "Windows no deja cambiar su volumen"
				}
				return ""
			},
			verbF: func() string {
				m := mixFind(key)
				return muteVerb(m != nil && m.Muted)
			},
			adjust: func(d int) {
				if m := mixFind(key); m != nil {
					mixSetApp(key, m.Volume+d)
				}
			},
			setLevel: func(v int) { mixSetApp(key, v) },
			run: func() {
				m := mixFind(key)
				if m == nil || !m.Controlled {
					return
				}
				m.Muted = !m.Muted
				mixHold[key] = time.Now()
				mu := m.Muted
				queueMix(key, -1, &mu)
			}})
	}
	return a
}

func muteVerb(muted bool) string {
	if muted {
		return "Activar sonido"
	}
	return "Silenciar"
}

func clampVol(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func mixSetMaster(v int) {
	v = clampVol(v)
	selVolume = v
	if v > 0 {
		selMuted = false // Windows quita el silencio al subir el volumen
	}
	mixHold["__master"] = time.Now()
	queueMix("__master", v, nil)
}

func mixSetApp(key string, v int) {
	m := mixFind(key)
	if m == nil || !m.Controlled {
		return
	}
	m.Volume = clampVol(v)
	mixHold[key] = time.Now()
	queueMix(key, m.Volume, nil)
}

// --- Cola de cambios (un hilo aparte; nunca bloquea la ventana) -----------------

func queueMix(key string, vol int, mute *bool) {
	mixReqMu.Lock()
	r := mixReqs[key]
	if r == nil {
		r = &mixReq{vol: -1}
		mixReqs[key] = r
	}
	if vol >= 0 {
		r.vol = vol
	}
	if mute != nil {
		m := *mute
		r.mute = &m
	}
	mixReqMu.Unlock()
	mixWorker.Do(func() { go mixWork() })
	select {
	case mixKick <- struct{}{}:
	default:
	}
}

func mixWork() {
	for range mixKick {
		mixReqMu.Lock()
		reqs := mixReqs
		mixReqs = map[string]*mixReq{}
		mixReqMu.Unlock()
		for key, r := range reqs {
			if key == "__master" {
				if r.vol >= 0 {
					SetVolume("", r.vol)
				}
				if r.mute != nil {
					SetMasterMute(*r.mute)
				}
				continue
			}
			if err := SetMixApp(key, r.vol, r.mute); err != nil {
				mixFailMu.Lock()
				mixFailNew[key] = err.Error()
				mixFailMu.Unlock()
			}
		}
	}
}

// --- Sondeo: lo que de verdad hay en Windows -------------------------------------

func mixPoll(gen int64) {
	lastNames := time.Time{}
	for mixGen.Load() == gen {
		snap := &mixSnapshot{vol: -1}
		snap.apps, _ = ListMixApps()
		if v, err := GetVolume(""); err == nil {
			snap.vol = v
		}
		snap.muted = isMuted()
		if time.Since(lastNames) > 2*time.Second {
			snap.out, snap.in, snap.hasNames = currentAudioName(false), currentAudioName(true), true
			lastNames = time.Now()
		}
		if mixGen.Load() != gen {
			return
		}
		mixPendMu.Lock()
		mixPend = snap
		mixPendMu.Unlock()
		if h := selHwnd.Load(); h != 0 {
			win.ProcPostMessageW.Call(h, wmMixData, 0, 0)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// mixApply incorpora el último sondeo (en el hilo de la ventana).
func mixApply() {
	mixPendMu.Lock()
	snap := mixPend
	mixPend = nil
	mixPendMu.Unlock()
	if snap == nil || !mixOpen.Load() || selSub != "mix" {
		return
	}
	mixFailMu.Lock()
	for k, v := range mixFailNew {
		mixFails[k] = v
	}
	mixFailNew = map[string]string{}
	mixFailMu.Unlock()

	held := func(k string) bool { t, ok := mixHold[k]; return ok && time.Since(t) < 900*time.Millisecond }
	if !held("__master") {
		if snap.vol >= 0 {
			selVolume = snap.vol
		}
		selMuted = snap.muted
	}
	if snap.hasNames {
		selOutName, selInName = snap.out, snap.in
	}
	// ¿Han cambiado los programas?
	same := len(snap.apps) == len(mixApps)
	if same {
		for i := range snap.apps {
			if snap.apps[i].Key != mixApps[i].Key {
				same = false
				break
			}
		}
	}
	old := map[string]MixApp{}
	for _, a := range mixApps {
		old[a.Key] = a
	}
	for i := range snap.apps {
		k := snap.apps[i].Key
		if o, ok := old[k]; ok && held(k) {
			snap.apps[i].Volume, snap.apps[i].Muted = o.Volume, o.Muted
		}
	}
	mixApps = snap.apps
	if !same {
		mixEditing = false
		focus := ""
		if selIndex >= 0 && selIndex < len(selTiles) && selTiles[selIndex].act != nil {
			focus = selTiles[selIndex].act.id
		}
		selActions = buildMixActions()
		layoutTiles()
		if selIndex >= len(selTiles) {
			selIndex = len(selTiles) - 1
		}
		if focus != "" {
			selFocusID(focus)
		}
	}
	qd.viewDirty = true
	selRedraw()
}

// mixKeyNav: arriba/abajo recorren la lista de programas en orden (la lista
// va por columnas); devuelve false si no le toca.
func mixKeyNav(dir int) bool {
	if selSub != "mix" || selIndex < 0 || selIndex >= len(selTiles) {
		return false
	}
	first := selLayout.AppsFirst
	if selIndex < first {
		return false
	}
	switch dir {
	case navDown:
		if selIndex+1 < len(selTiles) {
			selIndex++
		}
		return true
	case navUp:
		if selIndex > first {
			selIndex--
			return true
		}
	}
	return false
}

func isAppAction(a *qAction) bool { return a != nil && strings.HasPrefix(a.id, "app:") }
