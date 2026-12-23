//go:build windows

package main

// Ratón y teclado con el mando: mover el cursor, hacer clic, desplazar y
// pulsar teclas en cualquier programa de Windows.

import (
	"math"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// SendInput

type rawInput struct {
	Type uint32
	_    uint32
	Data [4]uint64
}

type mouseInput struct {
	Dx, Dy    int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	_         uint32
	Extra     uintptr
}

type keybdInput struct {
	Vk, Scan uint16
	Flags    uint32
	Time     uint32
	_        uint32
	Extra    uintptr
}

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove       = 0x0001
	mouseLeftDown   = 0x0002
	mouseLeftUp     = 0x0004
	mouseRightDown  = 0x0008
	mouseRightUp    = 0x0010
	mouseMiddleDown = 0x0020
	mouseMiddleUp   = 0x0040
	mouseWheel      = 0x0800
	mouseHWheel     = 0x1000

	keyExtended = 0x0001
	keyUp       = 0x0002

	vkBack        = 0x08
	vkTab         = 0x09
	vkEnter       = 0x0D
	vkShift       = 0x10
	vkControl     = 0x11
	vkMenu        = 0x12
	vkEsc         = 0x1B
	vkLeftArrow   = 0x25
	vkUpArrow     = 0x26
	vkRightArrow  = 0x27
	vkDownArrow   = 0x28
	vkSnapshot    = 0x2C
	vkLWin        = 0x5B
	vkBrowserBack = 0xA6
	vkBrowserFwd  = 0xA7
	vkVolMute     = 0xAD
	vkVolDown     = 0xAE
	vkVolUp       = 0xAF
	vkMediaNext   = 0xB0
	vkMediaPrev   = 0xB1
	vkMediaPlay   = 0xB3
)

var procSendInput = win.User32.NewProc("SendInput")

func sendInputs(in []rawInput) {
	if len(in) == 0 {
		return
	}
	procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

func mouseEvt(flags uint32, dx, dy int32, data int32) rawInput {
	r := rawInput{Type: inputMouse}
	m := (*mouseInput)(unsafe.Pointer(&r.Data[0]))
	m.Dx, m.Dy, m.MouseData, m.Flags = dx, dy, uint32(data), flags
	return r
}

func keyEvt(vk uint16, up bool) rawInput {
	r := rawInput{Type: inputKeyboard}
	k := (*keybdInput)(unsafe.Pointer(&r.Data[0]))
	k.Vk = vk
	switch vk {
	case vkLeftArrow, vkUpArrow, vkRightArrow, vkDownArrow, vkLWin, 0x2D, 0x2E, 0x21, 0x22, 0x23, 0x24:
		k.Flags |= keyExtended
	}
	if up {
		k.Flags |= keyUp
	}
	return r
}

// keyCombo pulsa varias teclas a la vez (p. ej. Win+Tab) y las suelta.
func keyCombo(vks ...uint16) {
	var in []rawInput
	for _, v := range vks {
		in = append(in, keyEvt(v, false))
	}
	for i := len(vks) - 1; i >= 0; i-- {
		in = append(in, keyEvt(vks[i], true))
	}
	sendInputs(in)
}

func keyDownUp(vk uint16, up bool) { sendInputs([]rawInput{keyEvt(vk, up)}) }

// ---------------------------------------------------------------------------
// Estado

var (
	padMouseOn  atomic.Bool // activado por el usuario
	padMouseRun atomic.Bool // funcionando ahora mismo (no pausado)
	padMouseMu  sync.Mutex
)

func initPadMouse() { padMouseOn.Store(GetSettings().PadMouse) }

// setPadMouse activa o desactiva el ratón con el mando y lo recuerda.
func setPadMouse(on bool, announce bool) {
	padMouseOn.Store(on)
	s := GetSettings()
	if s.PadMouse != on {
		s.PadMouse = on
		SaveSettings(s)
	}
	if announce {
		if on {
			showOSD("Ratón con el mando: activado", "#22c55e", "A clic · B clic derecho · Stick dcho. desplazar · X teclado")
		} else {
			showOSD("Ratón con el mando: desactivado", "#64748b", "El mando vuelve a ser solo mando")
		}
		if on {
			go vibratePattern(lastPadUsed, 1)
		} else {
			go vibratePattern(lastPadUsed, 2)
		}
	}
	emit("__onPadMouse", on)
	win.ProcPostMessageW.Call(mainHwnd, wmApplied, 0, 0)
}

func mouseSpeed() float64 {
	switch GetSettings().MouseSpeed {
	case "slow":
		return 0.55
	case "fast":
		return 1.5
	case "vfast":
		return 2.2
	}
	return 1.0
}

// ---------------------------------------------------------------------------
// Pausa automática en juegos a pantalla completa

var (
	// Programas a pantalla completa en los que el ratón SÍ tiene sentido.
	mouseFriendly = map[string]bool{
		"explorer.exe": true, "chrome.exe": true, "msedge.exe": true, "firefox.exe": true, "opera.exe": true,
		"opera_gx.exe": true, "brave.exe": true, "vivaldi.exe": true, "vlc.exe": true, "kodi.exe": true,
		"mpc-hc64.exe": true, "mpc-be64.exe": true, "mpv.exe": true, "potplayermini64.exe": true,
		"applicationframehost.exe": true, "lanzadera.exe": true, "spotify.exe": true, "discord.exe": true,
		"powerpnt.exe": true, "acrord32.exe": true, "acrobat.exe": true, "photos.exe": true,
		"steamwebhelper.exe": true, "steam.exe": true, "nvidia overlay.exe": true, "nvidia share.exe": true,
		"gamebar.exe": true, "gamebarftserver.exe": true, "searchhost.exe": true, "startmenuexperiencehost.exe": true,
		"shellexperiencehost.exe": true, "textinputhost.exe": true, "msedgewebview2.exe": true, "netflix.exe": true,
		"wwahost.exe": true, "plex.exe": true, "plex htpc.exe": true, "stremio.exe": true, "jellyfin media player.exe": true,
	}
	procGetWindowRect = win.User32.NewProc("GetWindowRect")
	procGetClassNameW = win.User32.NewProc("GetClassNameW")
)

func fgProcessName(hwnd uintptr) string {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n])))
}

func windowClass(hwnd uintptr) string {
	buf := make([]uint16, 256)
	procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

// fgInfo describe la ventana que hay delante, para decidir si el ratón con
// el mando debe funcionar en ella.
type fgInfo struct {
	hwnd     uintptr
	exe      string // nombre del ejecutable («juego.exe»); "" si no se puede leer
	title    string
	game     bool // pantalla completa sin bordes que no es un navegador ni un reproductor
	elevated bool // se ejecuta como administrador y Lanzadera no
}

var (
	fgCache   fgInfo
	fgCacheAt time.Time
	fgMu      sync.Mutex

	procSHQueryUserNotificationState = win.Shell32.NewProc("SHQueryUserNotificationState")
	selfElevated                     = isProcessElevated(windows.CurrentProcess())
)

func isProcessElevated(h windows.Handle) bool {
	var tok windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok) != nil {
		return false
	}
	defer tok.Close()
	return tok.IsElevated()
}

func windowElevated(hwnd uintptr) bool {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		// Sin acceso: procesos protegidos (antitrampas) o de otro usuario.
		return !selfElevated
	}
	defer windows.CloseHandle(h)
	return isProcessElevated(h)
}

// d3dFullscreen indica si Windows considera que hay una aplicación a pantalla
// completa exclusiva (juego DirectX) o en modo «no molestar».
func d3dFullscreen() bool {
	var st uint32
	if r, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&st))); r != 0 {
		return false
	}
	return st == 3 /*QUNS_RUNNING_D3D_FULL_SCREEN*/
}

func foregroundInfo() fgInfo {
	fgMu.Lock()
	defer fgMu.Unlock()
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == fgCache.hwnd && time.Since(fgCacheAt) < 600*time.Millisecond {
		return fgCache
	}
	fgCacheAt = time.Now()
	fgCache = classifyWindow(fg)
	return fgCache
}

func classifyWindow(fg uintptr) fgInfo {
	inf := fgInfo{hwnd: fg}
	if fg == 0 {
		return inf
	}
	switch windowClass(fg) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Windows.UI.Core.CoreWindow",
		"XamlExplorerHostIslandWindow", "TopLevelWindowForOverflowXamlIsland", "MultitaskingViewFrame", "ForegroundStaging":
		return inf
	}
	inf.exe = fgProcessName(fg)
	buf := make([]uint16, 256)
	procGetWindowTextW.Call(fg, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	inf.title = strings.TrimSpace(winUTF16(buf))
	if !selfElevated {
		inf.elevated = windowElevated(fg)
	}

	var r win.Rect
	procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&r)))
	mon, _, _ := procMonitorFromWindow.Call(fg, monitorNearest)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	full := r.Left <= mi.Monitor.Left && r.Top <= mi.Monitor.Top && r.Right >= mi.Monitor.Right && r.Bottom >= mi.Monitor.Bottom
	style, _, _ := procGetWindowLongPtrW.Call(fg, ^uintptr(15) /*GWL_STYLE = -16*/)
	const wsCaption, wsMaximize = 0x00C00000, 0x01000000
	// Una ventana maximizada con barra de título (p. ej. con la barra de
	// tareas oculta) no es un juego, aunque ocupe toda la pantalla.
	if full && (style&wsCaption == wsCaption || style&wsMaximize != 0) && !d3dFullscreen() {
		full = false
	}
	if full && !mouseFriendly[inf.exe] {
		inf.game = true
	}
	return inf
}

// mouseAppRule devuelve «on», «off» o "" para un ejecutable.
func mouseAppRule(exe string) string {
	if exe == "" {
		return ""
	}
	return GetSettings().MouseApps[exe]
}

// mousePausedHere dice si, con el ratón activado, debe estar en pausa en la
// ventana de delante (y por qué).
func mousePausedHere(inf fgInfo) (bool, string) {
	switch mouseAppRule(inf.exe) {
	case "on":
		return false, ""
	case "off":
		return true, "rule"
	}
	if inf.game && !GetSettings().MouseInGames {
		return true, "game"
	}
	return false, ""
}

// setMouseAppRule fija la regla del ratón para un programa ("" = automático).
func setMouseAppRule(exe, rule string) {
	if exe == "" {
		return
	}
	s := GetSettings()
	m := map[string]string{}
	for k, v := range s.MouseApps {
		m[k] = v
	}
	if rule == "" {
		delete(m, exe)
	} else {
		m[exe] = rule
	}
	s.MouseApps = m
	SaveSettings(s)
	fgMu.Lock()
	fgCacheAt = time.Time{}
	fgMu.Unlock()
}

func appLabel(inf fgInfo) string {
	t := strings.TrimSuffix(inf.exe, ".exe")
	if inf.title != "" && len([]rune(inf.title)) <= 28 {
		t = inf.title
	}
	if t == "" {
		t = "esta ventana"
	}
	return t
}

// toggleMouseCombo: la combinación del mando. Si el ratón está en pausa por
// un juego, la combinación lo activa SOLO para ese juego (y otra pulsación lo
// vuelve a pausar); si no, lo activa o desactiva para todo.
func toggleMouseCombo() {
	inf := foregroundInfo()
	if padMouseOn.Load() && inf.exe != "" && inf.hwnd != mainWindow() {
		rule := mouseAppRule(inf.exe)
		paused, why := mousePausedHere(inf)
		switch {
		case paused && why == "game":
			setMouseAppRule(inf.exe, "on")
			showOSD("Ratón con el mando activado en "+appLabel(inf), "#22c55e", "Pulsa otra vez la combinación para volver a pausarlo aquí")
			go vibratePattern(lastPadUsed, 1)
			return
		case rule == "on" && inf.game:
			setMouseAppRule(inf.exe, "")
			showOSD("Ratón con el mando en pausa en "+appLabel(inf), "#64748b", "Sigue activado en el resto de Windows")
			go vibratePattern(lastPadUsed, 2)
			return
		}
	}
	setPadMouse(!padMouseOn.Load(), true)
}

// vibratePattern: 1 pulso = activado, 2 pulsos = desactivado (se nota aunque
// el aviso en pantalla quede detrás de un juego).
func vibratePattern(i, n int) {
	for k := 0; k < n; k++ {
		if k > 0 {
			time.Sleep(110 * time.Millisecond)
		}
		if n == 1 {
			vibrate(i, 160, 30000)
		} else {
			vibrate(i, 70, 26000)
		}
	}
}

var (
	elevWarned   = map[uintptr]bool{}
	elevWarnedMu sync.Mutex
)

// warnElevated avisa (una vez por ventana) de que Windows no deja controlar
// un programa que se ejecuta como administrador.
func warnElevated(inf fgInfo) {
	elevWarnedMu.Lock()
	seen := elevWarned[inf.hwnd]
	elevWarned[inf.hwnd] = true
	elevWarnedMu.Unlock()
	if seen {
		return
	}
	showOSD(appLabel(inf)+" se ejecuta como administrador", "#f59e0b", "Windows no deja que el mando la controle. Ajustes › Ratón con el mando › Ejecutar como administrador")
}

// padMouseActive decide si este mando mueve el ratón ahora mismo.
func padMouseActive(lanzaderaFg bool) bool {
	run := padMouseOn.Load() && !lanzaderaFg && !selectorOpen() && !kbdOpen()
	if run {
		inf := foregroundInfo()
		if p, _ := mousePausedHere(inf); p {
			run = false
		} else if inf.elevated {
			warnElevated(inf)
		}
	}
	if padMouseRun.Swap(run) != run {
		if !run {
			releaseHeldMouse()
		}
	}
	return run
}

// ---------------------------------------------------------------------------
// Traducción del mando a ratón y teclado

type padMouseState struct {
	accX, accY   float64
	accWX, accWY float64
	held         uint32    // botones pulsados (para «soltar» al final)
	tapStart     time.Time // pulsación de botones de «toque»
	tapDirty     uint32    // botones que se combinaron con otros durante la pulsación
	repeatAt     time.Time
	lastDir      uint16
	last         time.Time
}

var (
	pmStates [4]padMouseState
	heldMu   sync.Mutex
)

// releaseHeldMouse suelta los botones del ratón si se pausa con algo pulsado.
func releaseHeldMouse() {
	heldMu.Lock()
	defer heldMu.Unlock()
	for i := range pmStates {
		st := &pmStates[i]
		if st.held&padA != 0 {
			sendInputs([]rawInput{mouseEvt(mouseLeftUp, 0, 0, 0)})
		}
		if st.held&padB != 0 {
			sendInputs([]rawInput{mouseEvt(mouseRightUp, 0, 0, 0)})
		}
		if st.lastDir != 0 {
			keyDownUp(st.lastDir, true)
			st.lastDir = 0
		}
		st.held = 0
	}
}

func applyDead(v int16, dead float64) float64 {
	f := float64(v) / 32767
	a := math.Abs(f)
	if a < dead {
		return 0
	}
	a = (a - dead) / (1 - dead)
	if a > 1 {
		a = 1
	}
	return math.Copysign(a, f)
}

// Botones que actúan al soltarse (para no chocar con combinaciones como
// View + Menú): solo cuentan si se pulsaron solos.
const tapButtons = padBack | padStart | padLB | padRB | padL3 | padR3

func handlePadMouse(i int, g xinputGamepad, b, prev uint32, now time.Time) {
	heldMu.Lock()
	defer heldMu.Unlock()
	st := &pmStates[i]
	dt := now.Sub(st.last).Seconds()
	if dt <= 0 || dt > 0.1 {
		dt = 0.016
	}
	st.last = now
	pressed, released := b&^prev, prev&^b

	// --- Cursor (stick izquierdo) con curva y precisión/turbo en los gatillos.
	lx, ly := applyDead(g.ThumbLX, 0.16), applyDead(g.ThumbLY, 0.16)
	if lx != 0 || ly != 0 {
		mag := math.Hypot(lx, ly)
		if mag > 1 {
			mag = 1
		}
		curve := math.Pow(mag, 2.2) / mag
		speed := float64(screenHeight()) * 1.15 * mouseSpeed()
		if b&padLT != 0 {
			speed *= 0.3
		}
		if b&padRT != 0 {
			speed *= 2.2
		}
		st.accX += lx * curve * speed * dt
		st.accY -= ly * curve * speed * dt
		dx, dy := int32(st.accX), int32(st.accY)
		if dx != 0 || dy != 0 {
			st.accX -= float64(dx)
			st.accY -= float64(dy)
			sendInputs([]rawInput{mouseEvt(mouseMove, dx, dy, 0)})
		}
	} else {
		st.accX, st.accY = 0, 0
	}

	// --- Desplazamiento (stick derecho), vertical y horizontal.
	rx, ry := applyDead(g.ThumbRX, 0.22), applyDead(g.ThumbRY, 0.22)
	if ry != 0 {
		st.accWY += math.Copysign(math.Pow(math.Abs(ry), 2), ry) * 1500 * dt
		if w := int32(st.accWY); w != 0 {
			st.accWY -= float64(w)
			sendInputs([]rawInput{mouseEvt(mouseWheel, 0, 0, w)})
		}
	} else {
		st.accWY = 0
	}
	if rx != 0 {
		st.accWX += math.Copysign(math.Pow(math.Abs(rx), 2), rx) * 1200 * dt
		if w := int32(st.accWX); w != 0 {
			st.accWX -= float64(w)
			sendInputs([]rawInput{mouseEvt(mouseHWheel, 0, 0, w)})
		}
	} else {
		st.accWX = 0
	}

	// --- Clics: A izquierdo (mantener = arrastrar), B derecho.
	if pressed&padA != 0 {
		sendInputs([]rawInput{mouseEvt(mouseLeftDown, 0, 0, 0)})
		st.held |= padA
	}
	if released&padA != 0 && st.held&padA != 0 {
		sendInputs([]rawInput{mouseEvt(mouseLeftUp, 0, 0, 0)})
		st.held &^= padA
	}
	if pressed&padB != 0 {
		sendInputs([]rawInput{mouseEvt(mouseRightDown, 0, 0, 0)})
		st.held |= padB
	}
	if released&padB != 0 && st.held&padB != 0 {
		sendInputs([]rawInput{mouseEvt(mouseRightUp, 0, 0, 0)})
		st.held &^= padB
	}
	if pressed&padX != 0 {
		go toggleOnScreenKeyboard()
	}
	if pressed&padY != 0 {
		keyCombo(vkEnter)
	}

	// --- Cruceta: flechas con repetición.
	dir := uint16(0)
	switch {
	case b&padUp != 0:
		dir = vkUpArrow
	case b&padDown != 0:
		dir = vkDownArrow
	case b&padLeft != 0:
		dir = vkLeftArrow
	case b&padRight != 0:
		dir = vkRightArrow
	}
	if dir != st.lastDir {
		if st.lastDir != 0 {
			keyDownUp(st.lastDir, true)
		}
		if dir != 0 {
			keyDownUp(dir, false)
			st.repeatAt = now.Add(420 * time.Millisecond)
		}
		st.lastDir = dir
	} else if dir != 0 && now.After(st.repeatAt) {
		keyDownUp(dir, false)
		st.repeatAt = now.Add(70 * time.Millisecond)
	}

	// --- Botones de toque: actúan al soltar si se pulsaron solos.
	tp := b & tapButtons
	if prev&tapButtons == 0 && tp != 0 {
		st.tapStart, st.tapDirty = now, 0
	}
	if b&tapButtons != 0 {
		if n := bitsSet(b & (tapButtons | padA | padB | padX | padY | padGuide)); n > 1 {
			st.tapDirty |= b
		}
	}
	rel := released & tapButtons
	if rel != 0 && st.tapDirty == 0 && now.Sub(st.tapStart) < 700*time.Millisecond {
		switch {
		case rel&padBack != 0:
			keyCombo(vkEsc)
		case rel&padStart != 0:
			keyCombo(vkLWin)
		case rel&padLB != 0:
			keyCombo(vkBrowserBack)
		case rel&padRB != 0:
			keyCombo(vkBrowserFwd)
		case rel&padL3 != 0:
			sendInputs([]rawInput{mouseEvt(mouseMiddleDown, 0, 0, 0), mouseEvt(mouseMiddleUp, 0, 0, 0)})
		case rel&padR3 != 0:
			keyCombo(vkLWin, vkTab)
		}
	}
	if b&tapButtons == 0 {
		st.tapDirty = 0
	}
}

// padMouseSwallow evita que los botones de una combinación (p. ej. L3 + R3)
// se interpreten después como «toques» al soltarlos.
func padMouseSwallow(i int, b uint32) {
	heldMu.Lock()
	pmStates[i].tapDirty |= b | tapButtons
	heldMu.Unlock()
}

func bitsSet(v uint32) int {
	n := 0
	for v != 0 {
		v &= v - 1
		n++
	}
	return n
}

func screenHeight() int {
	h, _, _ := win.ProcGetSystemMetrics.Call(win.SM_CYSCREEN)
	if h < 480 {
		return 1080
	}
	return int(h)
}

// ---------------------------------------------------------------------------
// Teclado en pantalla de Windows

var procFindWindowExW = win.User32.NewProc("FindWindowW")

// toggleMute silencia o activa el sonido de la salida predeterminada.
func toggleMute() bool {
	muted := false
	withEndpointVolume("", eRender, func(vol uintptr) error {
		var m int32
		win.ComCall(vol, 15, uintptr(unsafe.Pointer(&m))) // GetMute
		muted = m == 0
		v := uintptr(0)
		if muted {
			v = 1
		}
		win.ComCall(vol, 14, v, 0) // SetMute
		return nil
	})
	return muted
}

func isMuted() bool {
	muted := false
	withEndpointVolume("", eRender, func(vol uintptr) error {
		var m int32
		win.ComCall(vol, 15, uintptr(unsafe.Pointer(&m)))
		muted = m != 0
		return nil
	})
	return muted
}
