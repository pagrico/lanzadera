//go:build windows

package main

import (
	"encoding/json"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	webview2 "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
)

var (
	uiMu   sync.Mutex
	uiView webview2.WebView
	uiHwnd uintptr

	procGetForegroundWindow      = win.User32.NewProc("GetForegroundWindow")
	procGetWindowLongPtrW        = win.User32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW        = win.User32.NewProc("SetWindowLongPtrW")
	procSetWindowPos             = win.User32.NewProc("SetWindowPos")
	procGetWindowPlacement       = win.User32.NewProc("GetWindowPlacement")
	procSetWindowPlacement       = win.User32.NewProc("SetWindowPlacement")
	procMonitorFromWindow        = win.User32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = win.User32.NewProc("GetMonitorInfoW")
	procIsIconic                 = win.User32.NewProc("IsIconic")
	procIsWindowVisible          = win.User32.NewProc("IsWindowVisible")
	procBringWindowToTop         = win.User32.NewProc("BringWindowToTop")
	procAttachThreadInput        = win.User32.NewProc("AttachThreadInput")
	procGetWindowThreadProcessId = win.User32.NewProc("GetWindowThreadProcessId")
	procKeybdEvent               = win.User32.NewProc("keybd_event")
	procGetCurrentThreadId       = win.Kernel32.NewProc("GetCurrentThreadId")
	procShowCursor               = win.User32.NewProc("ShowCursor")
	procDwmSetWindowAttribute    = win.Dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	gwlStyle         = ^uintptr(15) // -16
	wsOverlappedWin  = 0x00CF0000
	wsPopup          = 0x80000000
	wsVisible        = 0x10000000
	swpNoZOrder      = 0x0004
	swpNoOwnerZOrder = 0x0200
	swpFrameChanged  = 0x0020
	swpNoMove        = 0x0002
	swpNoSize        = 0x0001
	swMinimize       = 6
	swMaximize       = 3
	monitorNearest   = 2
)

type windowPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    win.Point
	PtMaxPosition    win.Point
	RcNormalPosition win.Rect
}

type monitorInfo struct {
	Size    uint32
	Monitor win.Rect
	Work    win.Rect
	Flags   uint32
}

var (
	fullscreen     bool
	savedPlacement windowPlacement
	savedStyle     uintptr
)

// openMainWindow crea la ventana (en su propio hilo) o la muestra si ya existe.
func openMainWindow(full bool) {
	uiMu.Lock()
	if uiHwnd != 0 {
		uiMu.Unlock()
		showMainWindow(full)
		return
	}
	uiMu.Unlock()

	if _, err := webviewloader.GetInstalledVersion(); err != nil {
		if win.MsgBox(0, AppName, "Para mostrar Lanzadera hace falta «Microsoft Edge WebView2 Runtime», que no está instalado.\n\n¿Quieres abrir la página de descarga de Microsoft?", win.MB_YESNO|win.MB_ICONWARNING) == win.IDYES {
			shellOpen("https://developer.microsoft.com/microsoft-edge/webview2/", "")
		}
		postQuit()
		return
	}

	webview2.OnClose = func() bool {
		if quitting {
			return true
		}
		// Cerrar la ventana la deja en segundo plano (bandeja): atajos, mando,
		// menú rápido, modos y móvil siguen funcionando. Para cerrarla del
		// todo: bandeja › Salir o Menú › Salir de Lanzadera.
		hideMainWindow()
		go showOSD("Lanzadera sigue en segundo plano", "#7c5cff", "Para cerrarla del todo: icono de la bandeja › Salir")
		return false
	}

	// Los sonidos de navegación deben sonar también al usar solo el mando.
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--autoplay-policy=no-user-gesture-required")

	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		win.CoInit(win.COINIT_APARTMENTTHREADED)

		w := webview2.NewWithOptions(webview2.WebViewOptions{
			DataPath:  webviewDataDir(),
			AutoFocus: true,
			Debug:     false,
			WindowOptions: webview2.WindowOptions{
				Title:  AppName,
				Width:  uint(win.Scale(1360)),
				Height: uint(win.Scale(840)),
				IconId: 2,
				Center: true,
			},
		})
		if w == nil {
			close(ready)
			win.MsgBox(0, AppName, "No se pudo abrir la ventana (WebView2).", win.MB_ICONERROR)
			postQuit()
			return
		}
		w.SetSize(win.Scale(960), win.Scale(600), webview2.HintMin)
		hwnd := uintptr(w.Window())
		darkTitleBar(hwnd)
		w.Init(alexaInitScript())
		w.Navigate(serverURL + "?t=" + serverToken)

		uiMu.Lock()
		uiView = w
		uiHwnd = hwnd
		uiMu.Unlock()
		close(ready)

		w.Run()

		uiMu.Lock()
		uiView = nil
		uiHwnd = 0
		uiMu.Unlock()
		fullscreen = false
	}()
	<-ready
	topmostOnce.Do(startTopmostWatch)
	if full {
		time.Sleep(50 * time.Millisecond)
		setFullscreen(true)
	}
	bringToFront(mainWindow())
}

func mainWindow() uintptr {
	uiMu.Lock()
	defer uiMu.Unlock()
	return uiHwnd
}

func darkTitleBar(hwnd uintptr) {
	on := int32(1)
	// DWMWA_USE_IMMERSIVE_DARK_MODE = 20 (19 en versiones antiguas de Windows 10)
	if r, _, _ := procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&on)), 4); r != 0 {
		procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&on)), 4)
	}
	// Color del título (DWMWA_CAPTION_COLOR = 35, Windows 11)
	col := uint32(0x00140f0d)
	procDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&col)), 4)
}

// showMainWindow muestra la ventana (la crea si hace falta) y la trae al frente.
// pendingView: cómo debe abrirse Lanzadera la próxima vez (lo fija un modo
// de pantalla mientras estaba cerrada).
var pendingView string

func showMainWindow(full bool) {
	h := mainWindow()
	if h == 0 {
		switch pendingView {
		case "window":
			full = false
		case "fullscreen":
			full = true
		}
		pendingView = ""
		go openMainWindow(full)
		return
	}
	if full && !fullscreen {
		setFullscreen(true)
	}
	bringToFront(h)
	emit("__onShown")
}

// bringToFront pone Lanzadera delante de todo (también de las ventanas
// «siempre visibles») y le da el foco aunque otra aplicación lo tenga.
func bringToFront(h uintptr) {
	if h == 0 {
		return
	}
	if r, _, _ := procIsIconic.Call(h); r != 0 {
		win.ProcShowWindow.Call(h, win.SW_RESTORE)
	} else {
		win.ProcShowWindow.Call(h, win.SW_SHOW)
	}
	setTopmost(h, true)
	fg, _, _ := procGetForegroundWindow.Call()
	if fg != h {
		cur, _, _ := procGetCurrentThreadId.Call()
		fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
		if fgThread != 0 && fgThread != cur {
			procAttachThreadInput.Call(cur, fgThread, 1)
		}
		procBringWindowToTop.Call(h)
		ok, _, _ := win.ProcSetForegroundWindow.Call(h)
		if fgThread != 0 && fgThread != cur {
			procAttachThreadInput.Call(cur, fgThread, 0)
		}
		if ok == 0 {
			// Último recurso: una pulsación de Alt desbloquea SetForegroundWindow.
			procKeybdEvent.Call(0x12, 0, 0, 0)
			procKeybdEvent.Call(0x12, 0, 2, 0)
			win.ProcSetForegroundWindow.Call(h)
		}
		if now, _, _ := procGetForegroundWindow.Call(); now != h {
			procSwitchToThisWindow.Call(h, 1)
		}
	}
	if !keepOnTop() {
		// Queda la primera de las ventanas normales, pero sin bloquear a las demás.
		go func() {
			time.Sleep(500 * time.Millisecond)
			setTopmost(h, false)
		}()
	}
}

const (
	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2
	swpNoActivate = 0x0010
)

var (
	procSwitchToThisWindow = win.User32.NewProc("SwitchToThisWindow")
	topmostOn              bool
	topmostMu              sync.Mutex
)

// keepOnTop: en pantalla completa Lanzadera se mantiene por encima de todo
// mientras está en primer plano (se puede desactivar en Ajustes).
func keepOnTop() bool { return fullscreen && !GetSettings().NoTopmost }

func setTopmost(h uintptr, on bool) {
	if h == 0 {
		return
	}
	topmostMu.Lock()
	defer topmostMu.Unlock()
	after := hwndNoTopmost
	if on {
		after = hwndTopmost
	}
	procSetWindowPos.Call(h, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	topmostOn = on
}

// dropBehind quita el «siempre encima» y deja Lanzadera detrás de la ventana
// que tiene ahora el foco (p. ej. el juego que se acaba de abrir).
func dropBehind(h uintptr) {
	topmostMu.Lock()
	defer topmostMu.Unlock()
	procSetWindowPos.Call(h, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if fg, _, _ := procGetForegroundWindow.Call(); fg != 0 && fg != h {
		procSetWindowPos.Call(h, fg, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
	topmostOn = false
}

// releaseTopmost se usa antes de abrir un juego o una web.
func releaseTopmost() {
	if h := mainWindow(); h != 0 {
		setTopmost(h, false)
	}
}

// startTopmostWatch vigila el foco: si Lanzadera lo pierde deja de estar
// encima; si lo recupera en pantalla completa, vuelve a estarlo.
func startTopmostWatch() {
	go func() {
		for {
			time.Sleep(400 * time.Millisecond)
			h := mainWindow()
			if h == 0 {
				continue
			}
			fg := isForeground()
			topmostMu.Lock()
			on := topmostOn
			topmostMu.Unlock()
			switch {
			case on && !fg:
				dropBehind(h)
			case !on && fg && keepOnTop():
				setTopmost(h, true)
			}
		}
	}()
}

func isForeground() bool {
	h := mainWindow()
	if h == 0 {
		return false
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg != h {
		return false
	}
	// Una ventana oculta o minimizada puede seguir siendo «la activa» para
	// Windows si nadie la ha relevado: entonces no cuenta (el mando debe
	// funcionar fuera de Lanzadera).
	v, _, _ := procIsWindowVisible.Call(h)
	ic, _, _ := procIsIconic.Call(h)
	return v != 0 && ic == 0
}

func isVisible() bool {
	h := mainWindow()
	if h == 0 {
		return false
	}
	v, _, _ := procIsWindowVisible.Call(h)
	ic, _, _ := procIsIconic.Call(h)
	return v != 0 && ic == 0
}

func hideMainWindow() {
	if h := mainWindow(); h != 0 {
		setTopmost(h, false)
		win.ProcShowWindow.Call(h, win.SW_HIDE)
		handOffFocus(h)
	}
}

func minimizeMainWindow() {
	if h := mainWindow(); h != 0 {
		setTopmost(h, false)
		win.ProcShowWindow.Call(h, swMinimize)
		handOffFocus(h)
	}
}

var (
	procGetTopWindow    = win.User32.NewProc("GetTopWindow")
	procGetWindowNext   = win.User32.NewProc("GetWindow")
	procGetWindowLongW  = win.User32.NewProc("GetWindowLongW")
	procSetForegroundFg = win.User32.NewProc("SetForegroundWindow")
)

// handOffFocus: al ocultar o minimizar Lanzadera, la ventana que queda
// delante pasa a ser la activa, para que el mando, el teclado y el ratón con
// mando sigan funcionando fuera (en el juego, el escritorio…).
func handOffFocus(own uintptr) {
	if fg, _, _ := procGetForegroundWindow.Call(); fg != own && fg != 0 {
		return
	}
	const gwHwndNext, gwlExStyle, wsExToolWindow, wsExNoActivate = 2, ^uintptr(19) /* -20 */, 0x80, 0x08000000
	h, _, _ := procGetTopWindow.Call(0)
	for i := 0; h != 0 && i < 500; i++ {
		if h != own && h != mainHwnd && h != selHwnd.Load() {
			v, _, _ := procIsWindowVisible.Call(h)
			ic, _, _ := procIsIconic.Call(h)
			ex, _, _ := procGetWindowLongW.Call(h, gwlExStyle)
			owner, _, _ := procGetWindowNext.Call(h, 4 /*GW_OWNER*/)
			if v != 0 && ic == 0 && owner == 0 && ex&(wsExToolWindow|wsExNoActivate) == 0 && winTitle(h) != "" {
				procSetForegroundFg.Call(h)
				return
			}
		}
		h, _, _ = procGetWindowNext.Call(h, gwHwndNext)
	}
	// Nada delante: el escritorio
	if sh, _, _ := win.User32.NewProc("GetShellWindow").Call(); sh != 0 {
		procSetForegroundFg.Call(sh)
	}
}

func winTitle(h uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 128)
	return winUTF16(buf[:n])
}

func closeMainWindow() {
	if h := mainWindow(); h != 0 {
		win.ProcPostMessageW.Call(h, win.WM_CLOSE, 0, 0)
	}
}

func postQuit() { win.ProcPostMessageW.Call(mainHwnd, wmQuitApp, 0, 0) }

func isFullscreen() bool { return fullscreen && mainWindow() != 0 }

func toggleFullscreen() bool {
	setFullscreen(!fullscreen)
	return fullscreen
}

// setFullscreen quita los bordes y ocupa todo el monitor donde está la ventana.
func setFullscreen(on bool) {
	h := mainWindow()
	if h == 0 || on == fullscreen {
		return
	}
	if on {
		savedStyle, _, _ = procGetWindowLongPtrW.Call(h, gwlStyle)
		savedPlacement = windowPlacement{}
		savedPlacement.Length = uint32(unsafe.Sizeof(savedPlacement))
		procGetWindowPlacement.Call(h, uintptr(unsafe.Pointer(&savedPlacement)))
		mon, _, _ := procMonitorFromWindow.Call(h, monitorNearest)
		mi := monitorInfo{}
		mi.Size = uint32(unsafe.Sizeof(mi))
		procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
		procSetWindowLongPtrW.Call(h, gwlStyle, (savedStyle&^wsOverlappedWin)|wsPopup|wsVisible)
		r := mi.Monitor
		procSetWindowPos.Call(h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top),
			swpNoOwnerZOrder|swpFrameChanged)
		fullscreen = true
		if keepOnTop() {
			setTopmost(h, true)
		}
	} else {
		procSetWindowLongPtrW.Call(h, gwlStyle, savedStyle)
		procSetWindowPlacement.Call(h, uintptr(unsafe.Pointer(&savedPlacement)))
		procSetWindowPos.Call(h, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
		fullscreen = false
		setTopmost(h, false)
	}
	emit("__onFullscreen", fullscreen)
}

// emit llama a una función global de la interfaz (si la ventana existe).
func emit(fn string, args ...interface{}) {
	uiMu.Lock()
	w := uiView
	uiMu.Unlock()
	if w == nil {
		return
	}
	if args == nil {
		args = []interface{}{}
	}
	b, _ := json.Marshal(args)
	js := "window." + fn + " && window." + fn + ".apply(null," + string(b) + ")"
	w.Dispatch(func() { w.Eval(js) })
}

// postShow pide al hilo principal que muestre la ventana.
func postShow() { win.ProcPostMessageW.Call(mainHwnd, wmShow, 0, 0) }

var (
	topmostOnce sync.Once
	pendingMu   sync.Mutex
	pendingPage string
)

func setPendingPage(p string) { pendingMu.Lock(); pendingPage = p; pendingMu.Unlock() }

func takePendingPage() string {
	pendingMu.Lock()
	defer pendingMu.Unlock()
	p := pendingPage
	pendingPage = ""
	return p
}
