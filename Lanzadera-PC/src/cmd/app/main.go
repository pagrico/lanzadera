//go:build windows

// Lanzadera: centro de juegos, multimedia y modos de pantalla para el PC que
// se maneja igual con ratón y teclado que con un mando de Xbox.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	AppName        = "Lanzadera"
	AppVersion     = "3.1.0"
	msgClass       = "Lanzadera.Msg"
	mutexName      = "Local\\Lanzadera.Instancia"
	runKey         = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue       = "Lanzadera"
	copyDataTag    = 0x4C4E5A44 // 'LNZD'
	wmTray         = win.WM_APP + 1
	wmShow         = win.WM_APP + 2
	wmRegHotkeys   = win.WM_APP + 3
	wmIdentify     = win.WM_APP + 4
	wmQuitApp      = win.WM_APP + 5 // también lo usa el instalador
	wmApplied      = win.WM_APP + 6
	wmOSD          = win.WM_APP + 7
	wmLauncherView = win.WM_APP + 30 // poner Lanzadera en ventana (0) o pantalla completa (1) sin abrirla
)

// portableBuild se fija al compilar la versión portable:
//
//	-ldflags "-X main.portableBuild=1"
//
// La versión portable guarda sus datos junto al ejecutable, en
// «Lanzadera-datos», para poder probar sin tocar la instalación.
var portableBuild = ""

var (
	mainHwnd         uintptr
	exePath          string
	wmTaskbarCreated uintptr
	startArgs        cliArgs
)

func isPortable() bool { return portableBuild == "1" }

// adminTaskOn: existe la tarea que abre Lanzadera como administrador.
var adminTaskOn atomic.Bool

func refreshAdminTask() { adminTaskOn.Store(adminTaskCommand() != "") }

func main() {
	runtime.LockOSThread()
	win.EnableDPIAwareness()
	exePath, _ = os.Executable()
	if len(os.Args) > 2 && os.Args[1] == argLaunchAsUser {
		os.Exit(runLaunchAsUser(os.Args[2]))
	}
	if len(os.Args) > 1 && (os.Args[1] == argCreateTask || os.Args[1] == argDeleteTask) {
		os.Exit(runTaskHelper(os.Args[1]))
	}
	if len(os.Args) > 1 && os.Args[1] == "--vigilar-pruebas" {
		runTestWatcher()
		return
	}
	startArgs = parseArgs(os.Args[1:])

	// Una sola instancia (la portable usa otro nombre para poder convivir).
	mname := mutexName
	mclass := msgClass
	if isPortable() {
		mname += ".Portable"
		mclass += ".Portable"
	}
	if startArgs.testMenu {
		// Prueba aislada: no habla con otra Lanzadera abierta.
		mname += ".Prueba"
		mclass += ".Prueba"
	}
	var h windows.Handle
	var err error
	if startArgs.restarted {
		h = waitPreviousInstance(mname)
	} else {
		h, err = windows.CreateMutex(nil, false, win.Str(mname))
	}
	// Si la otra instancia es de administrador, Windows no deja abrir su
	// mutex (acceso denegado): también cuenta como «ya está abierta».
	if err == windows.ERROR_ALREADY_EXISTS || err == windows.ERROR_ACCESS_DENIED {
		if other, _, _ := win.ProcFindWindowW.Call(win.StrP(mclass), 0); other != 0 {
			sendCommand(other, startArgs.command())
			return
		}
	}

	win.CoInit(win.COINIT_APARTMENTTHREADED)
	LoadData()
	loadSessions()

	// Lanzadera se ejecuta como administrador (sin preguntar cada vez) a
	// través de una tarea programada: esta copia la arranca y se cierra.
	if !selfElevated && !startArgs.restarted && !startArgs.testMenu && delegateToAdmin(h, mclass) {
		return
	}
	defer windows.CloseHandle(h)
	LoadConfig()
	go reclaimAutostart()
	initPadMouse()

	createMessageWindow(mclass)
	allowLowerIntegrityMessages(mainHwnd)
	go refreshAdminTask()
	addTrayIcon()
	if err := startServer(); err != nil {
		win.MsgBox(0, AppName, "No se pudo iniciar el servidor interno:\n"+err.Error(), win.MB_ICONERROR)
		return
	}
	initRemote()
	registerHotkeys()
	startAutoWatcher()
	startGamepadWatcher()
	startPlayWatcher()
	startUpdateWatcher()

	if startArgs.testMenu {
		go runMenuTest(startArgs.testSizes)
	}
	switch {
	case startArgs.mode != "":
		go applyModeByKey(startArgs.mode, srcShortcut)
	case startArgs.next:
		go cycleMode(srcShortcut)
	case !startArgs.background:
		openMainWindow(startArgs.fullscreen || GetSettings().StartFullscreen)
	}

	win.MessageLoop(0)
	removeTrayIcon()
}

type cliArgs struct {
	background bool
	fullscreen bool
	mode       string
	next       bool
	restarted  bool
	testMenu   bool   // --probar-menu: abre el menú rápido al arrancar (pruebas)
	testSizes  string // tamaños a probar, p. ej. "1920x1080,3840x2160"
}

func parseArgs(a []string) cliArgs {
	var c cliArgs
	for i := 0; i < len(a); i++ {
		switch strings.ToLower(strings.TrimLeft(a[i], "-/")) {
		case "segundo-plano", "background", "tray", "minimizado":
			c.background = true
		case "pantalla-completa", "fullscreen", "tv":
			c.fullscreen = true
		case "modo", "mode", "m":
			if i+1 < len(a) {
				c.mode = a[i+1]
				i++
			}
		case "siguiente", "next":
			c.next = true
		case "reiniciado":
			c.restarted = true
		case "probar-menu":
			c.testMenu, c.background = true, true
			if i+1 < len(a) && strings.Contains(a[i+1], "x") {
				c.testSizes = a[i+1]
				i++
			}
		}
	}
	return c
}

func (c cliArgs) command() string {
	switch {
	case c.mode != "":
		return "modo:" + c.mode
	case c.next:
		return "siguiente"
	case c.fullscreen:
		return "tv"
	case c.background:
		return ""
	}
	return "abrir"
}

func handleCommand(cmd string) {
	switch {
	case strings.HasPrefix(cmd, "modo:"):
		go applyModeByKey(strings.TrimPrefix(cmd, "modo:"), srcShortcut)
	case cmd == "siguiente":
		go cycleMode(srcShortcut)
	case cmd == "tv":
		showMainWindow(true)
	case cmd == "abrir":
		showMainWindow(false)
	}
}

func sendCommand(hwnd uintptr, cmd string) {
	if cmd == "" {
		return
	}
	// Deja que la otra instancia se ponga delante.
	win.User32.NewProc("AllowSetForegroundWindow").Call(^uintptr(0))
	data := []byte(cmd)
	cds := win.CopyDataStruct{DwData: copyDataTag, CbData: uint32(len(data)), LpData: uintptr(unsafe.Pointer(&data[0]))}
	win.ProcSendMessageW.Call(hwnd, win.WM_COPYDATA, 0, uintptr(unsafe.Pointer(&cds)))
}

func createMessageWindow(class string) {
	win.RegisterClass(class, msgProc, 0, 0)
	mainHwnd = win.CreateWindow(0, class, AppName, 0, 0, 0, 0, 0, 0, 0)
	r, _, _ := win.ProcRegisterWindowMsgW.Call(win.StrP("TaskbarCreated"))
	wmTaskbarCreated = r
}

func msgProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmTray:
		switch lp & 0xFFFF {
		case win.WM_LBUTTONUP, win.WM_LBUTTONDBLCLK:
			showMainWindow(false)
		case win.WM_RBUTTONUP, win.WM_CONTEXTMENU:
			showTrayMenu()
		}
		return 0
	case win.WM_COMMAND:
		onMenuCommand(int(wp & 0xFFFF))
		return 0
	case win.WM_COPYDATA:
		cds := (*win.CopyDataStruct)(unsafe.Pointer(lp))
		if cds.DwData == copyDataTag && cds.CbData > 0 {
			b := unsafe.Slice((*byte)(unsafe.Pointer(cds.LpData)), cds.CbData)
			handleCommand(string(append([]byte(nil), b...)))
		}
		return 1
	case wmShow:
		if wp == 2 {
			// «Abrir en una ventana»: si estaba a pantalla completa, sale de ella.
			setFullscreen(false)
		}
		showMainWindow(wp == 1)
		return 0
	case wmLauncherView:
		if mainWindow() == 0 {
			pendingView = map[bool]string{true: "fullscreen", false: "window"}[wp == 1]
		} else {
			pendingView = ""
			setFullscreen(wp == 1)
		}
		return 0
	case win.WM_HOTKEY:
		onHotkey(int(wp))
		return 0
	case wmRegHotkeys:
		registerHotkeys()
		return 0
	case wmIdentify:
		showIdentify()
		return 0
	case wmApplied:
		updateTrayTip()
		return 0
	case wmSelector:
		handleSelectorToggle()
		return 0
	case wmOSD:
		showOSDNow()
		return 0
	case wmKbdToggle:
		handleKbdToggle()
		return 0
	case wmQuitApp:
		quitApp()
		return 0
	}
	if wmTaskbarCreated != 0 && msg == wmTaskbarCreated {
		addTrayIcon()
		return 0
	}
	return win.DefProc(hwnd, msg, wp, lp)
}

var quitting bool

func quitApp() {
	quitting = true
	closeSelector()
	closeKbd()
	unregisterHotkeys()
	closeMainWindow()
	removeTrayIcon()
	win.ProcPostQuitMessage.Call(0)
}

// ---------------------------------------------------------------------------
// Datos

// dataDir es la carpeta de datos: %APPDATA%\Lanzadera, o junto al ejecutable
// en la versión portable.
func dataDir() string {
	if isPortable() {
		return filepath.Join(filepath.Dir(exePath), "Lanzadera-datos")
	}
	return filepath.Join(roamingAppData(), "Lanzadera")
}

// roamingAppData: %APPDATA% del usuario. Si Lanzadera arranca sin esa
// variable (algunas tareas programadas o arranques tempranos), se pregunta a
// Windows; nunca se usa una ruta relativa, que acabaría en otra carpeta con
// una lista de móviles vacía.
func roamingAppData() string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0); err == nil && p != "" {
		return p
	}
	if p := os.Getenv("APPDATA"); p != "" {
		return p
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "AppData", "Roaming")
	}
	return os.Getenv("APPDATA")
}

func imagesDir() string { return filepath.Join(dataDir(), "imagenes") }

func webviewDataDir() string {
	if isPortable() {
		return filepath.Join(dataDir(), "WebView2")
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Lanzadera", "WebView2")
}

// ---------------------------------------------------------------------------
// Inicio con Windows

func autostartValue() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runName())
	if err != nil {
		return ""
	}
	return v
}

// runName: la portable usa su propia entrada de inicio para no ocupar la de
// la instalada (si no, al encender el PC arrancaba la portable).
func runName() string {
	if isPortable() {
		return runValue + " (portable)"
	}
	return runValue
}

// reclaimAutostart: si la entrada de inicio de la instalada apunta a otro
// programa (una portable de antes), vuelve a apuntar a la instalada con el
// mismo modo.
func reclaimAutostart() {
	if isPortable() {
		return
	}
	v := autostartValue()
	if v == "" || strings.Contains(strings.ToLower(v), strings.ToLower(exePath)) {
		return
	}
	if strings.Contains(strings.ToLower(v), "lanzadera") {
		setAutostart(autostartMode())
	}
}

// autostartMode devuelve "", "background" o "fullscreen".
func autostartMode() string {
	v := autostartValue()
	switch {
	case v == "":
		return ""
	case strings.Contains(v, "--pantalla-completa"):
		return "fullscreen"
	case strings.Contains(v, "--segundo-plano"):
		return "background"
	}
	return "window"
}

func setAutostart(mode string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	switch mode {
	case "background":
		return k.SetStringValue(runName(), fmt.Sprintf(`"%s" --segundo-plano`, exePath))
	case "fullscreen":
		return k.SetStringValue(runName(), fmt.Sprintf(`"%s" --pantalla-completa`, exePath))
	case "window":
		return k.SetStringValue(runName(), fmt.Sprintf(`"%s"`, exePath))
	}
	err = k.DeleteValue(runName())
	if err == registry.ErrNotExist {
		return nil
	}
	return err
}
