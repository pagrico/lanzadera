//go:build windows

package main

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"lanzadera/internal/win"
)

// ---------------------------------------------------------------------------
// Menú rápido a pantalla completa (botón Xbox, atajo de teclado o bandeja):
// modos de pantalla + acciones (ratón con el mando, volumen, teclado en
// pantalla, capturas…). Se maneja con mando, teclado o ratón y todo se dibuja
// en proporción al alto de la pantalla.

const (
	selectorClass = "Lanzadera.Selector"
	wmSelector    = win.WM_APP + 8
	wmNav         = win.WM_APP + 9
	wmKeyDown     = 0x0100
	vkReturn      = 0x0D
	vkEscape      = 0x1B
	vkSpace       = 0x20
	vkLeft        = 0x25
	vkUp          = 0x26
	vkRight       = 0x27
	vkDown        = 0x28
	srcGamepad    = "mando"
)

type qTile struct {
	r       win.Rect
	section int // 0 modos, 1 acciones
	mode    *Mode
	act     *qAction
	wide    bool // tarjeta ancha (icono a la izquierda)
	order   int  // orden de aparición (animación de entrada)
}

type qAction struct {
	id       string
	icon     rune
	label    string
	sub      func() string
	subColor func() uintptr
	keepOpen bool
	run      func()

	group  string      // ctl | aud | desk | sys | dev
	wide   bool        // se dibuja como tarjeta ancha
	verb   string      // texto del botón A en la barra inferior
	on     func() bool // estado real «activado» (si tiene)
	pill   func() string
	danger bool // acción delicada (cerrar, suspender)

	// Mezclador
	slider   bool // izquierda/derecha cambian el volumen
	level    func() int
	adjust   func(d int)
	setLevel func(v int)
	muted    func() bool
	playing  func() bool
	note     func() string
	verbF    func() string
	iconPath string
}

var (
	procCreateCompatibleDC     = win.Gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = win.Gdi32.NewProc("CreateCompatibleBitmap")
	procBitBlt                 = win.Gdi32.NewProc("BitBlt")
	procDeleteDC               = win.Gdi32.NewProc("DeleteDC")
	procRoundRect              = win.Gdi32.NewProc("RoundRect")
	procGetStockObject         = win.Gdi32.NewProc("GetStockObject")
	procGetAncestor            = win.User32.NewProc("GetAncestor")
	procGetWindowTextW         = win.User32.NewProc("GetWindowTextW")

	selHwnd       atomic.Uintptr
	selRegistered bool
	selModes      []Mode
	selActive     string
	selIndex      int
	selW, selH    int
	selX, selY    int
	selTiles      []qTile
	selActions    []*qAction
	selFonts      [7]uintptr // título, nombre, detalle, botones, iconos, etiqueta acción, iconos grandes
	selPrevFg     uintptr
	selVolume     = -1
	selMuted      bool
	selArmed      string // acción que pide una segunda pulsación
	selHeaderY    [2]int32
	selPrevInfo   fgInfo
	selLayout     qmLayout
	selNoActivate bool        // abierto sin quitarle el foco al juego
	selByPad      atomic.Bool // la próxima apertura la pide el mando
	selHover      = -1
	selModeDesc   = map[string][2]string{}
	selFlash      int
	selFlashAt    time.Time
	selSub        string // "" menú normal | "out" salidas de audio | "in" micrófonos | "mix" mezclador
	selSubFrom    string // de dónde se abrió la lista de dispositivos ("" o "mix")
	selOutName    string
	selInName     string
)

func selectorOpen() bool { return selHwnd.Load() != 0 }

// toggleSelector se puede llamar desde cualquier goroutine.
func toggleSelector() { win.ProcPostMessageW.Call(mainHwnd, wmSelector, 0, 0) }

func sendNav(action int) {
	if h := selHwnd.Load(); h != 0 {
		win.ProcPostMessageW.Call(h, wmNav, uintptr(action), 0)
	}
}

// handleSelectorToggle se ejecuta en el hilo principal.
func handleSelectorToggle() {
	if h := selHwnd.Load(); h != 0 {
		closeSelector()
		restorePrevFg()
		return
	}
	openSelector()
}

func closeSelector() {
	stopMixer()
	if h := selHwnd.Swap(0); h != 0 {
		win.ProcDestroyWindow.Call(h)
	}
	qd.animating = false
	hiResTimer(false)
	qmenuFree()
	for i, f := range selFonts {
		if f != 0 {
			win.ProcDeleteObject.Call(f)
			selFonts[i] = 0
		}
	}
}

func restorePrevFg() {
	if selNoActivate {
		return // el juego no llegó a perder el foco
	}
	if selPrevFg != 0 {
		if v, _, _ := win.ProcIsWindow.Call(selPrevFg); v != 0 {
			win.ProcSetForegroundWindow.Call(selPrevFg)
		}
	}
}

// prevAppName devuelve el título de la ventana que estaba delante, si se
// puede cerrar (no es el escritorio, la barra de tareas ni Lanzadera).
func prevAppName() string {
	h := selPrevFg
	if h == 0 {
		return ""
	}
	if v, _, _ := win.ProcIsWindow.Call(h); v == 0 {
		return ""
	}
	switch windowClass(h) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Windows.UI.Core.CoreWindow":
		return ""
	}
	if h == mainWindow() || strings.HasPrefix(fgProcessName(h), "lanzadera") {
		return ""
	}
	buf := make([]uint16, 256)
	procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	t := strings.TrimSpace(winUTF16(buf))
	if t == "" {
		t = strings.TrimSuffix(fgProcessName(h), ".exe")
	}
	if r := []rune(t); len(r) > 22 {
		t = string(r[:21]) + "…"
	}
	return t
}

func winUTF16(b []uint16) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	return utf16ToString(b[:n])
}

// --- Acciones ---------------------------------------------------------------

func buildActions() []*qAction {
	green, gray := win.RGB(61, 220, 132), win.RGB(150, 160, 178)
	var a []*qAction
	a = append(a, &qAction{id: "mouse", icon: 0xE962, label: "Ratón", keepOpen: true,
		sub: func() string {
			if padMouseOn.Load() {
				return "Activado"
			}
			return "Desactivado"
		},
		subColor: func() uintptr {
			if padMouseOn.Load() {
				return green
			}
			return gray
		},
		run: func() { setPadMouse(!padMouseOn.Load(), false) }})
	if inf := selPrevInfo; inf.exe != "" && !strings.HasPrefix(inf.exe, "lanzadera") && inf.exe != "explorer.exe" {
		mlabel := "Ratón aquí"
		if n := prevAppName(); n != "" {
			mlabel = "Ratón en " + truncate(n, 16)
		}
		a = append(a, &qAction{id: "mouseapp", icon: 0xE7FC, label: mlabel, keepOpen: true,
			sub: func() string {
				switch mouseAppRule(inf.exe) {
				case "on":
					return "Siempre activo"
				case "off":
					return "Nunca"
				}
				if p, _ := mousePausedHere(inf); p {
					return "Auto: en pausa"
				}
				return "Auto: activo"
			},
			subColor: func() uintptr {
				if p, _ := mousePausedHere(inf); p || !padMouseOn.Load() {
					return gray
				}
				return green
			},
			run: func() {
				next := map[string]string{"": "on", "on": "off", "off": ""}[mouseAppRule(inf.exe)]
				setMouseAppRule(inf.exe, next)
			}})
		a[len(a)-1].icon = 0xE962
	}
	a = append(a, &qAction{id: "launcher", icon: 0xE7FC, label: "Lanzadera", run: func() { postShow() }})
	a = append(a, &qAction{id: "osk", icon: 0xE765, label: "Teclado", run: func() { go toggleOnScreenKeyboard() }})
	a = append(a, &qAction{id: "audioout", icon: 0xE7F5, label: "Sonido", keepOpen: true,
		sub: func() string { return truncate(selOutName, 22) }, subColor: func() uintptr { return green },
		run: func() { openAudioSub("out") }})
	a = append(a, &qAction{id: "audioin", icon: 0xE720, label: "Micrófono", keepOpen: true,
		sub: func() string { return truncate(selInName, 22) },
		run: func() { openAudioSub("in") }})
	volSub := func() string {
		if selMuted {
			return "Silenciado"
		}
		if selVolume < 0 {
			return ""
		}
		return fmt.Sprintf("%d %%", selVolume)
	}
	a = append(a, &qAction{id: "voldown", icon: 0xE993, label: "Bajar", keepOpen: true, sub: volSub, run: func() { changeVolume(-5) }})
	a = append(a, &qAction{id: "volup", icon: 0xE995, label: "Subir", keepOpen: true, sub: volSub, run: func() { changeVolume(5) }})
	a = append(a, &qAction{id: "mute", icon: 0xE74F, label: "Silenciar", keepOpen: true,
		sub: func() string {
			if selMuted {
				return "Sin sonido"
			}
			return ""
		},
		run: func() { selMuted = toggleMute() }})
	a = append(a, &qAction{id: "mixer", icon: icMixer, label: "Mezclador", keepOpen: true, run: func() { openMixer("") }})
	a = append(a, &qAction{id: "shot", icon: 0xE722, label: "Captura", run: func() {
		go func() {
			time.Sleep(450 * time.Millisecond)
			keyCombo(vkLWin, vkSnapshot)
			showOSD("Captura guardada", "#4f8cff", "Imágenes › Capturas de pantalla")
		}()
	}})
	if _, ok := nvidiaFind(); ok {
		game := selPrevFg
		a = append(a, &qAction{id: "nvperf", icon: icSpeed, label: "FPS NVIDIA", sub: func() string { return "Alt + R" },
			run: func() { go nvidiaStats(game) }})
	}
	a = append(a, &qAction{id: "tasks", icon: 0xE7C4, label: "Ventanas", run: func() {
		go func() { time.Sleep(250 * time.Millisecond); keyCombo(vkLWin, vkTab) }()
	}})
	a = append(a, &qAction{id: "desktop", icon: 0xE80F, label: "Escritorio", run: func() {
		go func() { time.Sleep(250 * time.Millisecond); keyCombo(vkLWin, 'D') }()
	}})
	if name := prevAppName(); name != "" {
		target := selPrevFg
		a = append(a, &qAction{id: "close", icon: 0xE8BB, label: "Cerrar app", keepOpen: true,
			sub: func() string {
				if selArmed == "close" {
					return "Pulsa otra vez"
				}
				return truncate(name, 18)
			},
			subColor: func() uintptr { return win.RGB(255, 138, 149) },
			run: func() {
				if selArmed != "close" {
					selArmed = "close"
					return
				}
				selArmed = ""
				root, _, _ := procGetAncestor.Call(target, 2 /*GA_ROOT*/)
				if root == 0 {
					root = target
				}
				win.ProcPostMessageW.Call(root, win.WM_CLOSE, 0, 0)
				selPrevFg = 0
				closeSelector()
			}})
	}
	a = append(a, &qAction{id: "undo", icon: 0xE7A7, label: "Deshacer", run: func() { go undoLast() }})
	a = append(a, &qAction{id: "sleep", icon: 0xE708, label: "Suspender", keepOpen: true,
		sub: func() string {
			if selArmed == "sleep" {
				return "Pulsa otra vez"
			}
			return ""
		},
		subColor: func() uintptr { return win.RGB(255, 199, 90) },
		run: func() {
			if selArmed != "sleep" {
				selArmed = "sleep"
				return
			}
			selArmed = ""
			closeSelector()
			Power("sleep")
		}})
	applyActionMeta(a)
	return a
}

// applyActionMeta reparte las acciones en grupos y les da su presentación.
func applyActionMeta(list []*qAction) {
	type meta struct {
		group, verb string
		wide        bool
	}
	m := map[string]meta{
		"mouse": {"ctl", "Activar o desactivar", true}, "mouseapp": {"ctl", "Cambiar regla", true},
		"launcher": {"ctl", "Abrir Lanzadera", true}, "osk": {"ctl", "Teclado en pantalla", true},
		"audioout": {"aud", "Elegir salida", true}, "audioin": {"aud", "Elegir micrófono", true},
		"mixer": {"aud", "Abrir mezclador", false}, "voldown": {"aud", "Bajar volumen", false}, "volup": {"aud", "Subir volumen", false}, "mute": {"aud", "Silenciar", false},
		"shot": {"desk", "Hacer captura", false}, "nvperf": {"desk", "Ver FPS (Alt+R)", false}, "tasks": {"desk", "Ver ventanas", false},
		"desktop": {"desk", "Ir al escritorio", false}, "undo": {"desk", "Deshacer pantalla", false},
		"close": {"sys", "Cerrar la app", false}, "sleep": {"sys", "Suspender", false},
	}
	for _, a := range list {
		if mm, ok := m[a.id]; ok {
			a.group, a.verb, a.wide = mm.group, mm.verb, mm.wide
		}
		switch a.id {
		case "mouse":
			a.on = func() bool { return padMouseOn.Load() }
			a.sub = func() string { return "Con el mando" }
			a.subColor = nil
		case "launcher":
			a.on = func() bool { return isVisible() }
			a.sub = func() string {
				if isVisible() {
					return "Abierta"
				}
				return "En segundo plano"
			}
		case "osk":
			a.on = func() bool { return kbdOpen() }
			a.sub = func() string {
				if kbdOpen() {
					return "Abierto"
				}
				return "Escribe con el mando"
			}
		case "mute":
			a.on = func() bool { return selMuted }
			a.label = "Silenciar"
			a.sub = nil
		case "voldown", "volup":
			a.sub = nil
		case "close", "sleep":
			a.danger = true
		}
	}
}

func changeVolume(d int) {
	v, err := GetVolume("")
	if err != nil {
		if d > 0 {
			keyCombo(vkVolUp)
		} else {
			keyCombo(vkVolDown)
		}
		return
	}
	v += d
	if v < 0 {
		v = 0
	}
	if v > 100 {
		v = 100
	}
	SetVolume("", v)
	selVolume, selMuted = v, isMuted()
}

// --- Apertura y disposición ---------------------------------------------------

func openSelector() {
	c := GetConfig()
	if !selRegistered {
		win.RegisterClass(selectorClass, selectorProc, 0, 0)
		selRegistered = true
	}
	selPrevFg, _, _ = procGetForegroundWindow.Call()
	selPrevInfo = classifyWindow(selPrevFg)
	selModes, selActive = c.Modes, c.LastMode
	selArmed = ""
	if v, err := GetVolume(""); err == nil {
		selVolume = v
	} else {
		selVolume = -1
	}
	selMuted = isMuted()
	selSub = ""
	selHover = -1
	selOutName, selInName = currentAudioName(false), currentAudioName(true)
	selModeDesc = modeDescriptions(selModes)
	selActions = buildActions()

	// Siempre en la pantalla principal (el punto 0,0 está siempre en ella).
	mon, _, _ := procMonitorFromPoint.Call(0, 1 /*MONITOR_DEFAULTTOPRIMARY*/)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	r := mi.Monitor
	selX, selY = int(r.Left), int(r.Top)
	selW, selH = int(r.Right-r.Left), int(r.Bottom-r.Top)
	if testSize[0] > 0 {
		selW, selH = testSize[0], testSize[1]
	}

	font := func(frac float64, weight int, face string) uintptr {
		px := int(float64(selH) * frac)
		f, _, _ := win.ProcCreateFontW.Call(uintptr(int32(-px)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, win.CLEARTYPE_QUALITY, 0, win.StrP(face))
		return f
	}
	selFonts = [7]uintptr{
		font(0.040, 700, "Segoe UI"), font(0.024, 600, "Segoe UI"), font(0.0165, 400, "Segoe UI"), font(0.019, 600, "Segoe UI"),
		font(0.032, 400, "Segoe MDL2 Assets"), font(0.0165, 600, "Segoe UI"), font(0.045, 400, "Segoe MDL2 Assets"),
	}
	layoutTiles()
	selIndex = 0
	for i, t := range selTiles {
		if t.mode != nil && t.mode.ID == selActive {
			selIndex = i
		}
	}

	// Se captura lo que hay detrás (para el fondo desenfocado) antes de mostrarse.
	qmenuPrepare()
	// Abierto con el mando encima de un juego en pantalla completa exclusiva:
	// el menú no se queda con el foco (si el juego lo pierde, sale de pantalla
	// completa, como Red Dead Redemption 2). El mando funciona igual porque
	// Lanzadera lo lee directamente.
	selNoActivate = selByPad.Swap(false) && d3dFullscreen()
	ex := uintptr(win.WS_EX_TOPMOST | win.WS_EX_TOOLWINDOW | win.WS_EX_LAYERED)
	if selNoActivate {
		ex |= 0x08000000 // WS_EX_NOACTIVATE
	}
	hwnd := win.CreateWindow(ex,
		selectorClass, "Menú rápido", win.WS_POPUP, selX, selY, selW, selH, 0, 0)
	if hwnd == 0 {
		return
	}
	selHwnd.Store(hwnd)
	if !qd.ready {
		// Sin GDI+: el dibujo clásico.
		procSetLayeredWindowAttributes.Call(hwnd, 0, 246, lwaAlpha)
	}
	selRender(hwnd)
	if selNoActivate {
		win.ProcShowWindow.Call(hwnd, 4 /*SW_SHOWNOACTIVATE*/)
		keepTopmost(hwnd)
	} else {
		win.ProcShowWindow.Call(hwnd, win.SW_SHOW)
		forceForeground(hwnd)
	}
	win.ProcUpdateWindow.Call(hwnd)
	win.ProcSetTimer.Call(hwnd, 1, 30000, 0) // se cierra solo si no se usa
	win.ProcSetTimer.Call(hwnd, 2, 15000, 0) // refresca el reloj
	win.ProcSetTimer.Call(hwnd, 3, 250, 0)   // se mantiene encima de todo
}

// forceForeground pone una ventana propia delante de todo y le da el foco,
// aunque delante haya un juego a pantalla completa o una ventana «siempre
// visible». Si Windows se resiste, prueba los trucos habituales.
func forceForeground(h uintptr) {
	keepTopmost(h)
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == h {
		return
	}
	cur, _, _ := procGetCurrentThreadId.Call()
	fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	attached := false
	if fgThread != 0 && fgThread != cur {
		r, _, _ := procAttachThreadInput.Call(cur, fgThread, 1)
		attached = r != 0
	}
	procBringWindowToTop.Call(h)
	win.ProcSetForegroundWindow.Call(h)
	if attached {
		procAttachThreadInput.Call(cur, fgThread, 0)
	}
	if now, _, _ := procGetForegroundWindow.Call(); now != h {
		// Una pulsación de Alt desbloquea SetForegroundWindow.
		procKeybdEvent.Call(0x12, 0, 0, 0)
		procKeybdEvent.Call(0x12, 0, 2, 0)
		win.ProcSetForegroundWindow.Call(h)
	}
	if now, _, _ := procGetForegroundWindow.Call(); now != h {
		procSwitchToThisWindow.Call(h, 1)
	}
	keepTopmost(h)
}

// focusWindow pone delante otra ventana (aunque Windows ponga pegas).
func focusWindow(h uintptr) {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == h {
		return
	}
	cur, _, _ := procGetCurrentThreadId.Call()
	fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	attached := false
	if fgThread != 0 && fgThread != cur {
		r, _, _ := procAttachThreadInput.Call(cur, fgThread, 1)
		attached = r != 0
	}
	procBringWindowToTop.Call(h)
	win.ProcSetForegroundWindow.Call(h)
	if attached {
		procAttachThreadInput.Call(cur, fgThread, 0)
	}
	if now, _, _ := procGetForegroundWindow.Call(); now != h {
		procSwitchToThisWindow.Call(h, 1)
	}
}

// keepTopmost la vuelve a colocar la primera de las ventanas «siempre visibles».
func keepTopmost(h uintptr) {
	procSetWindowPos.Call(h, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

// layoutTiles coloca los modos y las acciones con el diseño común
// (qmenu_design.go) y deja en selTiles los rectángulos para la navegación.
func layoutTiles() {
	qd.viewDirty = true
	v := selBuildView()
	prevPage := selLayout.Page
	selLayout = qmDoLayout(v)
	if selLayout.Page != prevPage {
		qd.hlValid = false // otra página: el foco aparece directamente en su sitio
	}
	selTiles = selTiles[:0]
	for _, t := range selLayout.Tiles {
		r := t.R
		if t.Hidden {
			r = qmRect{} // en otra página: ni se ve ni responde al ratón
		}
		q := qTile{r: win.Rect{Left: int32(r.X), Top: int32(r.Y), Right: int32(r.X + r.W), Bottom: int32(r.Y + r.H)}, order: t.Order}
		if t.Mode >= 0 {
			m := selModes[t.Mode]
			q.mode = &m
		} else {
			q.act = selActions[t.Act]
			q.section = 1
		}
		selTiles = append(selTiles, q)
	}
	// Para el dibujo clásico de reserva
	selHeaderY = [2]int32{int32(float64(selH) * 0.17), int32(float64(selH) * 0.5)}
	for _, g := range selLayout.Groups {
		if g.Key == "modes" {
			selHeaderY[0] = int32(g.R.Y)
		}
	}
}

// selBuildView reúne el estado real que muestra el menú. Las consultas al
// sistema (mando, audio, ventanas) se repiten como mucho cada 0,4 s o
// cuando algo cambia; en cada fotograma solo se actualiza la animación.
func selBuildView() *qmView {
	if c := qd.view; c != nil && !qd.viewDirty && time.Since(qd.viewAt) < 400*time.Millisecond && c.W == float64(selW) && c.Sub == selSub && len(c.Acts) == len(selActions) {
		v := *c
		v.Focus, v.Hover, v.Alpha, v.Elapsed = selIndex, selHover, qd.alpha, time.Since(qd.openedAt).Seconds()
		v.HL, v.HLValid, v.Reduced = qd.hl, qd.hlValid, qd.reduced
		v.Flash, v.FlashT = -1, 0
		if el := time.Since(selFlashAt).Seconds(); el < 0.35 {
			v.Flash, v.FlashT = selFlash, 1-el/0.35
		}
		v.Pulse = 0.5 + 0.5*math.Sin(float64(time.Now().UnixMilli())/120)
		return &v
	}
	v := selBuildViewNow()
	qd.view, qd.viewAt, qd.viewDirty = v, time.Now(), false
	return v
}

func selBuildViewNow() *qmView {
	acc := fromColorRef(parseColor(GetSettings().Accent), 255)
	v := &qmView{W: float64(selW), H: float64(selH), Accent: acc, Sub: selSub, Volume: selVolume, Muted: selMuted,
		Focus: selIndex, Hover: selHover, Flash: -1, Alpha: qd.alpha, Elapsed: time.Since(qd.openedAt).Seconds(),
		HL: qd.hl, HLValid: qd.hlValid, Reduced: qd.reduced, MouseOn: padMouseOn.Load()}
	now := time.Now()
	v.Clock, v.Date = now.Format("15:04"), spanishDate(now)
	if el := time.Since(selFlashAt).Seconds(); el < 0.35 {
		v.Flash, v.FlashT = selFlash, 1-el/0.35
	}
	v.Pulse = 0.5 + 0.5*math.Sin(float64(now.UnixMilli())/120)
	// Estado real del mando y del ratón
	if padMouseOn.Load() {
		if p, _ := mousePausedHere(selPrevInfo); p && selPrevInfo.exe != "" {
			v.Pills = append(v.Pills, qmPill{"RATÓN EN PAUSA", qcAmber})
		} else {
			v.Pills = append(v.Pills, qmPill{"RATÓN CON MANDO", qcGreen})
		}
	}
	if ps := gamepadStatus(); len(ps.Connected) > 0 {
		txt, col := "MANDO CONECTADO", qcGreen
		switch {
		case ps.Wired:
			txt = "MANDO · CABLE"
		case ps.Battery >= 0:
			b := ps.Battery % 4
			txt = "MANDO · " + []string{"BATERÍA VACÍA", "BATERÍA BAJA", "BATERÍA MEDIA", "BATERÍA LLENA"}[b]
			col = []uint32{qcRed, qcAmber, argb(255, 255, 214, 90), qcGreen}[b]
		}
		v.Pills = append(v.Pills, qmPill{txt, col})
	}
	for _, m := range selModes {
		qm := qmMode{Name: m.Name, Hotkey: m.Hotkey, Color: fromColorRef(parseColor(m.Color), 255), Desc: selModeDesc[m.ID], Active: m.ID == selActive}
		if qm.Active {
			v.ActiveName, v.ActiveCol = qm.Name, qm.Color
		}
		if selSub == "" {
			v.Modes = append(v.Modes, qm)
		}
	}
	v.OutName = selOutName
	v.Edit = mixEditing && selIndex == mixEditIdx
	if selSub == "out" && selSubFrom == "mix" {
		v.Note = "Los programas que tengan elegida una salida concreta en sus propios ajustes seguirán usándola."
	}
	for _, a := range selActions {
		q := qmAct{ID: a.id, Label: a.label, Verb: a.verb, Group: a.group, Icon: a.icon, Danger: a.danger, Armed: a.danger && selArmed == a.id}
		if a.sub != nil {
			q.Sub = a.sub()
		}
		if a.subColor != nil {
			q.SubCol = fromColorRef(a.subColor(), 255)
		}
		if a.on != nil {
			q.Toggle, q.On = true, a.on()
		}
		q.Chevron = a.id == "audioout" || a.id == "audioin" || a.id == "mix:out" || a.id == "mix:in"
		if a.slider {
			q.Slider = true
			if a.level != nil {
				q.Level = a.level()
			}
			if a.muted != nil {
				q.Muted = a.muted()
			}
			if a.playing != nil {
				q.Playing = a.playing()
			}
			if a.note != nil {
				q.Note = a.note()
			}
			q.Img = a.iconPath
		}
		if a.verbF != nil {
			q.Verb = a.verbF()
		}
		switch {
		case a.id == "mouse" && q.On:
			q.Verb = "Desactivar ratón"
		case a.id == "mouse":
			q.Verb = "Activar ratón"
		case a.id == "osk" && q.On:
			q.Verb = "Cerrar teclado"
		case a.id == "mute" && q.On:
			q.Verb = "Quitar silencio"
		}
		if selSub == "out" || selSub == "in" || q.Group == "" {
			q.Group = "dev"
			if strings.HasPrefix(a.id, "dev:") {
				q.Verb = "Usar este"
				if strings.Contains(q.Sub, "En uso") {
					q.Sub, q.Toggle, q.On = "En uso", true, true
				}
			}
			if a.id == "back" {
				q.Verb = "Volver"
			}
		}
		v.Acts = append(v.Acts, q)
	}
	return v
}

var (
	selDrag             = -1 // tarjeta de volumen que se arrastra con el ratón
	selClickDone        bool
	procSetCapture      = win.User32.NewProc("SetCapture")
	procReleaseCapture  = win.User32.NewProc("ReleaseCapture")
	procGetCursorPosSel = win.User32.NewProc("GetCursorPos")
)

// sliderFromMouse pone el volumen según dónde está el ratón en la barra.
func sliderFromMouse(i int, x float64) {
	if i < 0 || i >= len(selTiles) || i >= len(selLayout.Tiles) || selTiles[i].act == nil || selTiles[i].act.setLevel == nil {
		return
	}
	track, _ := qmSliderGeom(selLayout.Tiles[i].R, selLayout.U)
	v := int(math.Round((x - track.X) / track.W * 100))
	selTiles[i].act.setLevel(v)
}

// --- Ventana --------------------------------------------------------------------

func selectorProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		if qd.ready {
			var ps win.PaintStruct
			win.ProcBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			win.ProcEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			selRender(hwnd)
			return 0
		}
		paintSelector(hwnd)
		return 0
	case 0x0014: // WM_ERASEBKGND
		return 1
	case wmNav:
		selectorNav(int(wp))
		return 0
	case wmKeyDown:
		switch wp {
		case vkLeft:
			selectorNav(navLeft)
		case vkRight:
			selectorNav(navRight)
		case vkUp:
			selectorNav(navUp)
		case vkDown:
			selectorNav(navDown)
		case vkReturn, vkSpace:
			selectorNav(navAccept)
		case vkEscape:
			selectorNav(navCancel)
		case 'M':
			if selSub == "mix" {
				selectorNav(navMouse)
			}
		}
		return 0
	case wmMixData:
		mixApply()
		return 0
	case 0x0201: // WM_LBUTTONDOWN: botón de silencio y barras del mezclador
		x, y := int32(int16(lp&0xFFFF)), int32(int16((lp>>16)&0xFFFF))
		selClickDone = false
		win.ProcSetTimer.Call(hwnd, 1, 30000, 0)
		for i, t := range selTiles {
			if t.act == nil || !t.act.slider || x < t.r.Left || x >= t.r.Right || y < t.r.Top || y >= t.r.Bottom || i >= len(selLayout.Tiles) {
				continue
			}
			selClickDone = true
			selIndex = i
			track, btn := qmSliderGeom(selLayout.Tiles[i].R, selLayout.U)
			fx, fy := float64(x), float64(y)
			m := selLayout.U * 0.8
			switch {
			case fx >= btn.X-m && fx <= btn.X+btn.W+m && fy >= btn.Y-m && fy <= btn.Y+btn.H+m:
				t.act.run()
			case fy >= track.Y-2.4*selLayout.U && (t.act.note == nil || t.act.note() == ""):
				selDrag = i
				procSetCapture.Call(hwnd)
				sliderFromMouse(i, fx)
			}
			qd.viewDirty = true
			selRedraw()
			return 0
		}
		return 0
	case 0x020A: // WM_MOUSEWHEEL: la rueda cambia el volumen de la tarjeta de debajo
		var pt win.Point
		procGetCursorPosSel.Call(uintptr(unsafe.Pointer(&pt)))
		x, y := pt.X-int32(selX), pt.Y-int32(selY)
		delta := int16(wp >> 16)
		for _, t := range selTiles {
			if t.act != nil && t.act.slider && x >= t.r.Left && x < t.r.Right && y >= t.r.Top && y < t.r.Bottom {
				if t.act.note == nil || t.act.note() == "" {
					d := mixStep()
					if delta < 0 {
						d = -d
					}
					t.act.adjust(d)
					qd.viewDirty = true
					selRedraw()
				}
				break
			}
		}
		return 0
	case 0x0200: // WM_MOUSEMOVE
		x, y := int32(int16(lp&0xFFFF)), int32(int16((lp>>16)&0xFFFF))
		if selDrag >= 0 {
			sliderFromMouse(selDrag, float64(x))
			qd.viewDirty = true
			selRedraw()
			return 0
		}
		hov := -1
		for i, t := range selTiles {
			if x >= t.r.Left && x < t.r.Right && y >= t.r.Top && y < t.r.Bottom {
				hov = i
			}
		}
		// El ratón resalta, pero no mueve el foco del mando.
		if hov != selHover {
			selHover = hov
			selRedraw()
		}
		return 0
	case win.WM_LBUTTONUP:
		x, y := int32(int16(lp&0xFFFF)), int32(int16((lp>>16)&0xFFFF))
		if selDrag >= 0 {
			selDrag = -1
			procReleaseCapture.Call()
		}
		if selClickDone {
			selClickDone = false
			return 0
		}
		for i, t := range selTiles {
			if x >= t.r.Left && x < t.r.Right && y >= t.r.Top && y < t.r.Bottom {
				selIndex = i
				selectorNav(navAccept)
				return 0
			}
		}
		selectorNav(navCancel)
		return 0
	case win.WM_RBUTTONUP:
		selectorNav(navCancel)
		return 0
	case win.WM_TIMER:
		if wp == 2 {
			selRedraw()
			return 0
		}
		if wp == 3 {
			keepTopmost(hwnd)
			return 0
		}
		if wp == 4 {
			if !selRender(hwnd) {
				win.ProcKillTimer.Call(hwnd, 4)
				qd.animating = false
				hiResTimer(false)
				hiResTimer(false)
			}
			return 0
		}
		closeSelector()
		restorePrevFg()
		return 0
	case win.WM_DESTROY:
		if selHwnd.Load() == hwnd {
			selHwnd.Store(0)
		}
		return 0
	}
	return win.DefProc(hwnd, msg, wp, lp)
}

// Acción extra del menú: alternar el ratón con el mando (botón X).
const navMouse = 100

func selectorNav(action int) {
	h := selHwnd.Load()
	if h == 0 || len(selTiles) == 0 {
		return
	}
	win.ProcSetTimer.Call(h, 1, 30000, 0)
	if action != navLeft && action != navRight && action != navUp && action != navDown {
		qd.viewDirty = true
	}
	switch action {
	case navLeft, navRight, navUp, navDown:
		var cur *qAction
		if selIndex >= 0 && selIndex < len(selTiles) {
			cur = selTiles[selIndex].act
		}
		// Ajustando una tarjeta de volumen: izquierda/derecha cambian el
		// volumen; arriba/abajo terminan el ajuste y siguen navegando.
		if mixEditing && cur != nil && cur.slider && selIndex == mixEditIdx {
			if action == navLeft || action == navRight {
				d := mixStep()
				if action == navLeft {
					d = -d
				}
				cur.adjust(d)
				qd.viewDirty = true
				break
			}
			mixEditing = false
			qd.viewDirty = true
		}
		if mixKeyNav(action) {
			layoutTiles()
			break
		}
		if next := spatialNext(selIndex, action); next >= 0 {
			selIndex = next
			if selSub == "mix" {
				layoutTiles()
			}
			if selArmed != "" {
				selArmed = ""
				qd.viewDirty = true
			}
		}
	case navAccept:
		if t := selTiles[selIndex]; t.act != nil && t.act.slider {
			// A: empezar o terminar de ajustar el volumen
			if mixEditing && mixEditIdx == selIndex {
				mixEditing = false
			} else if t.act.note == nil || t.act.note() == "" {
				mixEditing, mixEditIdx, mixEditOrig = true, selIndex, t.act.level()
			}
			qd.viewDirty = true
			break
		}
		selFlash, selFlashAt = selIndex, time.Now()
		t := selTiles[selIndex]
		if t.mode != nil {
			m := *t.mode
			closeSelector()
			pad := lastPadUsed
			go func() {
				applyModeByKey(m.ID, srcGamepad)
				if GetConfig().GamepadVibrate {
					vibrate(pad, 180, 30000)
				}
			}()
			return
		}
		a := t.act
		if !a.keepOpen {
			closeSelector()
			if a.id != "launcher" {
				restorePrevFg()
			}
		}
		a.run()
		if a.keepOpen && selHwnd.Load() != 0 {
			go vibrate(lastPadUsed, 40, 16000)
		}
	case navMouse:
		// En el mezclador, X silencia o devuelve el sonido de la tarjeta.
		if t := selTiles[selIndex]; selSub == "mix" && t.act != nil && t.act.slider {
			if t.act.note == nil || t.act.note() == "" {
				t.act.run()
			}
			qd.viewDirty = true
			break
		}
		setPadMouse(!padMouseOn.Load(), false)
	case navCancel:
		if mixEditing {
			// B mientras se ajusta: deshace el cambio
			if t := selTiles[selIndex]; t.act != nil && t.act.setLevel != nil && mixEditIdx == selIndex {
				t.act.setLevel(mixEditOrig)
			}
			mixEditing = false
			qd.viewDirty = true
			break
		}
		if selSub == "mix" {
			closeMixer()
			break
		}
		if selSub != "" {
			closeAudioSub(selSub)
			break
		}
		closeSelector()
		restorePrevFg()
		return
	case navTestMix: // solo pruebas
		openMixer("")
	case navLauncher:
		closeSelector()
		postShow()
		return
	}
	if hh := selHwnd.Load(); hh != 0 {
		selRedraw()
	}
}

// spatialNext elige la tarjeta vecina siguiendo la disposición visual:
// izquierda/derecha dentro de la misma fila (sin dar la vuelta) y
// arriba/abajo a la más cercana en esa dirección.
func spatialNext(cur, dir int) int {
	c := selTiles[cur].r
	cx, cy := float64(c.Left+c.Right)/2, float64(c.Top+c.Bottom)/2
	best, bestD := -1, math.MaxFloat64
	for i, t := range selTiles {
		if i == cur || t.r.Right <= t.r.Left {
			continue
		}
		tx, ty := float64(t.r.Left+t.r.Right)/2, float64(t.r.Top+t.r.Bottom)/2
		var main, cross float64
		switch dir {
		case navLeft, navRight:
			// misma fila: que se solapen en vertical
			if t.r.Bottom <= c.Top || t.r.Top >= c.Bottom {
				continue
			}
			if dir == navLeft && tx >= cx-1 || dir == navRight && tx <= cx+1 {
				continue
			}
			main, cross = math.Abs(tx-cx), math.Abs(ty-cy)
		default:
			if dir == navUp && ty >= cy-1 || dir == navDown && ty <= cy+1 {
				continue
			}
			main, cross = math.Abs(ty-cy), math.Abs(tx-cx)
			// preferir lo que queda justo encima/debajo
			if t.r.Right > c.Left && t.r.Left < c.Right {
				cross *= 0.3
			}
		}
		d := main + cross*2.5
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// --- Dibujo -----------------------------------------------------------------

func fillRound(hdc uintptr, r win.Rect, radius int, fill, border uintptr, borderW int) {
	br, _, _ := win.ProcCreateSolidBrush.Call(fill)
	pen, _, _ := procCreatePen.Call(0, uintptr(borderW), border)
	ob, _, _ := win.ProcSelectObject.Call(hdc, br)
	op, _, _ := win.ProcSelectObject.Call(hdc, pen)
	procRoundRect.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(radius), uintptr(radius))
	win.ProcSelectObject.Call(hdc, ob)
	win.ProcSelectObject.Call(hdc, op)
	win.ProcDeleteObject.Call(br)
	win.ProcDeleteObject.Call(pen)
}

func drawText(hdc uintptr, s string, r win.Rect, font uintptr, color uintptr, flags uintptr) {
	win.ProcSelectObject.Call(hdc, font)
	win.ProcSetTextColor.Call(hdc, color)
	win.ProcDrawTextW.Call(hdc, win.StrP(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}

// buttonHint dibuja un botón de mando (círculo con letra) seguido de un texto.
func buttonHint(hdc uintptr, x, cy int32, letter string, color uintptr, label string) int32 {
	d := int32(float64(selH) * 0.034)
	fillRound(hdc, win.Rect{Left: x, Top: cy - d/2, Right: x + d, Bottom: cy + d/2}, int(d), color, color, 1)
	drawText(hdc, letter, win.Rect{Left: x, Top: cy - d/2, Right: x + d, Bottom: cy + d/2}, selFonts[3], win.RGB(255, 255, 255), win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
	tx := x + d + d/3
	w := int32(len([]rune(label))) * int32(float64(selH)*0.0115)
	drawText(hdc, label, win.Rect{Left: tx, Top: cy - d, Right: tx + w + d, Bottom: cy + d}, selFonts[2], win.RGB(200, 208, 222), win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE)
	return tx + w + d
}

func paintSelector(hwnd uintptr) {
	var ps win.PaintStruct
	hdc, _, _ := win.ProcBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(selW), uintptr(selH))
	oldBmp, _, _ := win.ProcSelectObject.Call(mem, bmp)
	H := float64(selH)

	all := win.Rect{Right: int32(selW), Bottom: int32(selH)}
	bg, _, _ := win.ProcCreateSolidBrush.Call(win.RGB(10, 12, 18))
	win.ProcFillRect.Call(mem, uintptr(unsafe.Pointer(&all)), bg)
	win.ProcDeleteObject.Call(bg)
	win.ProcSetBkMode.Call(mem, win.TRANSPARENT)

	// Cabecera: título, modo activo, reloj y mando.
	left := int32(float64(selW) * 0.06)
	right := int32(float64(selW) * 0.94)
	drawText(mem, "Menú rápido", win.Rect{Left: left, Top: int32(H * 0.05), Right: right, Bottom: int32(H * 0.11)}, selFonts[0], win.RGB(255, 255, 255), win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE)
	active := "Ningún modo activo"
	for _, m := range selModes {
		if m.ID == selActive {
			active = "Modo activo: " + m.Name
		}
	}
	if padMouseOn.Load() {
		if p, _ := mousePausedHere(selPrevInfo); p && selPrevInfo.exe != "" {
			active += "     ·     Ratón con el mando en pausa en " + appLabel(selPrevInfo)
		} else {
			active += "     ·     Ratón con el mando activado"
		}
	}
	drawText(mem, active, win.Rect{Left: left, Top: int32(H * 0.11), Right: right, Bottom: int32(H * 0.145)}, selFonts[2], win.RGB(150, 160, 178), win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE)
	info := time.Now().Format("15:04")
	ps2 := gamepadStatus()
	if len(ps2.Connected) > 0 {
		if ps2.Wired {
			info = "Mando con cable     " + info
		} else if ps2.Battery >= 0 {
			info = "Batería del mando " + []string{"vacía", "baja", "media", "llena"}[ps2.Battery%4] + "     " + info
		}
	}
	drawText(mem, info, win.Rect{Left: left, Top: int32(H * 0.05), Right: right, Bottom: int32(H * 0.11)}, selFonts[1], win.RGB(220, 226, 238), dtRight|win.DT_VCENTER|win.DT_SINGLELINE)

	// Títulos de sección
	secColor := win.RGB(120, 130, 150)
	if len(selModes) > 0 && selSub == "" {
		drawText(mem, "MODO DE PANTALLA", win.Rect{Left: left, Top: selHeaderY[0], Right: right, Bottom: selHeaderY[0] + int32(H*0.035)}, selFonts[5], secColor, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
	}
	secTitle := "ACCIONES"
	switch selSub {
	case "out":
		secTitle = "ELIGE POR DÓNDE SALE EL SONIDO"
	case "in":
		secTitle = "ELIGE EL MICRÓFONO"
	}
	drawText(mem, secTitle, win.Rect{Left: left, Top: selHeaderY[1], Right: right, Bottom: selHeaderY[1] + int32(H*0.035)}, selFonts[5], secColor, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)

	radius := int(H * 0.016)
	bw := int(H * 0.004)
	if bw < 3 {
		bw = 3
	}
	for i, t := range selTiles {
		r := t.r
		sel := i == selIndex
		fill, border, b := win.RGB(24, 29, 40), win.RGB(44, 52, 68), 2
		if sel {
			fill, border, b = win.RGB(38, 46, 66), win.RGB(255, 255, 255), bw
		}
		th := r.Bottom - r.Top
		pad := int32(float64(r.Right-r.Left) * 0.07)
		if t.mode != nil {
			m := t.mode
			col := parseColor(m.Color)
			if m.ID == selActive && !sel {
				border = col
			}
			fillRound(mem, r, radius, fill, border, b)
			d := int32(float64(th) * 0.26)
			cx, cy := r.Left+pad+d/2, r.Top+th*38/100
			fillRound(mem, win.Rect{Left: cx - d/2, Top: cy - d/2, Right: cx + d/2, Bottom: cy + d/2}, int(d), col, col, 1)
			drawText(mem, m.Name, win.Rect{Left: cx + d/2 + pad/2, Top: r.Top, Right: r.Right - pad, Bottom: r.Top + th*76/100}, selFonts[1], win.RGB(255, 255, 255), win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE|0x8000)
			detail, dc := m.Hotkey, win.RGB(140, 150, 168)
			if m.ID == selActive {
				detail, dc = "● ACTIVO", win.RGB(61, 220, 132)
			}
			if detail != "" {
				drawText(mem, detail, win.Rect{Left: r.Left + pad, Top: r.Top + th*62/100, Right: r.Right - pad, Bottom: r.Bottom - th/12}, selFonts[2], dc, win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE)
			}
			continue
		}
		a := t.act
		if a.id == "mouse" && padMouseOn.Load() && !sel {
			border = win.RGB(61, 220, 132)
		}
		fillRound(mem, r, radius, fill, border, b)
		iconColor := win.RGB(225, 230, 240)
		if sel {
			iconColor = win.RGB(255, 255, 255)
		}
		drawText(mem, string(a.icon), win.Rect{Left: r.Left, Top: r.Top + th/10, Right: r.Right, Bottom: r.Top + th*48/100}, selFonts[4], iconColor, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
		drawText(mem, a.label, win.Rect{Left: r.Left + pad/2, Top: r.Top + th*50/100, Right: r.Right - pad/2, Bottom: r.Top + th*74/100}, selFonts[5], win.RGB(235, 238, 245), win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE|0x8000)
		if a.sub != nil {
			if s := a.sub(); s != "" {
				c := win.RGB(150, 160, 178)
				if a.subColor != nil {
					c = a.subColor()
				}
				drawText(mem, s, win.Rect{Left: r.Left + pad/2, Top: r.Top + th*72/100, Right: r.Right - pad/2, Bottom: r.Bottom - th/14}, selFonts[2], c, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
			}
		}
	}

	// Ayuda inferior
	cy := int32(H * 0.93)
	totalW := int32(H * 0.86)
	x := int32(selW)/2 - totalW/2
	x = buttonHint(mem, x, cy, "A", win.RGB(34, 160, 80), "Elegir")
	x = buttonHint(mem, x, cy, "B", win.RGB(200, 50, 50), "Cerrar")
	x = buttonHint(mem, x, cy, "X", win.RGB(42, 111, 216), "Ratón on/off")
	buttonHint(mem, x, cy, "Y", win.RGB(217, 164, 0), "Lanzadera")

	procBitBlt.Call(hdc, 0, 0, uintptr(selW), uintptr(selH), mem, 0, 0, 0x00CC0020)
	win.ProcSelectObject.Call(mem, oldBmp)
	win.ProcDeleteObject.Call(bmp)
	procDeleteDC.Call(mem)
	win.ProcEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

// --- Submenú de audio -----------------------------------------------------------

var audioIcons = map[string]rune{"speaker": 0xE7F5, "headphones": 0xE7F6, "headset": 0xE95B, "tv": 0xE7F4, "mic": 0xE720}

// openAudioSub muestra las salidas (o micrófonos) visibles para elegir uno.
func openAudioSub(kind string) {
	lists := audioLists(true)
	list := lists.Outputs
	if kind == "in" {
		list = lists.Inputs
	}
	green := win.RGB(61, 220, 132)
	var acts []*qAction
	sel := 0
	for i, c := range list {
		c := c
		if c.Default {
			sel = i
		}
		ic := audioIcons[c.Icon]
		if ic == 0 {
			ic = 0xE7F5
		}
		acts = append(acts, &qAction{id: "dev:" + c.ID, icon: ic, label: c.Name, keepOpen: true,
			sub: func() string {
				if c.Default {
					return "● En uso"
				}
				return ""
			},
			subColor: func() uintptr { return green },
			run: func() {
				if err := chooseAudio(c.ID, true); err != nil {
					showOSD("No se pudo cambiar el sonido", "#ff5a6a", err.Error())
					return
				}
				closeAudioSub(kind)
			}})
	}
	if len(acts) == 0 {
		showOSD("No hay dispositivos para elegir", "#64748b", "Revisa Ajustes › Sonido (puede que estén ocultos)")
		return
	}
	acts = append(acts, &qAction{id: "back", icon: 0xE72B, label: "Volver", keepOpen: true, run: func() { closeAudioSub(kind) }})
	if selSub == "mix" || selSub == "" {
		selSubFrom = selSub
	}
	selSub = kind
	selActions = acts
	layoutTiles()
	selIndex = sel
	if h := selHwnd.Load(); h != 0 {
		selRedraw()
	}
}

// closeAudioSub vuelve al menú principal (con el foco en la tarjeta de audio).
func closeAudioSub(from string) {
	if selSubFrom == "mix" {
		selSubFrom = ""
		selOutName, selInName = currentAudioName(false), currentAudioName(true)
		openMixer("mix:" + map[bool]string{true: "in", false: "out"}[from == "in"])
		return
	}
	selSub = ""
	selOutName, selInName = currentAudioName(false), currentAudioName(true)
	selActions = buildActions()
	layoutTiles()
	selIndex = 0
	want := "audioout"
	if from == "in" {
		want = "audioin"
	}
	for i, t := range selTiles {
		if t.act != nil && t.act.id == want {
			selIndex = i
		}
	}
	if h := selHwnd.Load(); h != 0 {
		selRedraw()
	}
}

// modeDescriptions resume cada modo con datos reales: pantallas que usa y
// por dónde sale el sonido.
func modeDescriptions(modes []Mode) map[string][2]string {
	out := map[string][2]string{}
	outs, _ := ListOutputs()
	names := map[string]string{}
	for _, c := range audioChoices(outs, false, false) {
		names[c.ID] = c.Name
	}
	for _, m := range modes {
		n, primary := 0, ""
		for _, d := range m.Displays {
			if d.Enabled {
				n++
				if d.Primary || primary == "" {
					primary = d.Name
				}
			}
		}
		l1 := ""
		switch {
		case n == 1:
			l1 = "1 pantalla · " + primary
		case n > 1:
			l1 = itoa(n) + " pantallas · principal: " + primary
		}
		l2 := ""
		if m.AudioOut != "" {
			if nm := names[m.AudioOut]; nm != "" {
				l2 = "Sonido por " + nm
			} else {
				l2 = "Sonido por un dispositivo no conectado"
			}
		}
		out[m.ID] = [2]string{l1, l2}
	}
	return out
}
