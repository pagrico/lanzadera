//go:build windows

// Instalador (y desinstalador) de Lanzadera.
package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed payload/Lanzadera.exe
var payload []byte

const (
	appName     = "Lanzadera"
	appVersion  = "3.1.0"
	publisher   = "Pablo Grimao"
	exeName     = "Lanzadera.exe"
	uninstName  = "Desinstalar.exe"
	uninstKey   = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Lanzadera`
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue    = "Lanzadera"
	appMsgClass = "Lanzadera.Msg"
	wmQuitApp   = win.WM_APP + 5
	wndClass    = "Lanzadera.Setup"

	idEdit      = 101
	idBrowse    = 102
	idDesktop   = 103
	idStartMenu = 104
	idAutostart = 105
	idLaunch    = 106
	idInstall   = 107
	idCancel    = 108
	idStatus    = 109
	idOptions   = 110
	idSubtitle  = 111
	idInfo      = 112
	idTitle     = 113
	idTV        = 114
)

var (
	hwndMain               uintptr
	ctrls                  = map[int]uintptr{}
	whiteBrush             uintptr
	installing             bool
	updateMode             bool   // ya está instalada: solo se reemplaza el programa
	instDir                string // carpeta de la instalación existente
	instVersion            string // versión instalada
	procAdjustWindowRectEx = win.User32.NewProc("AdjustWindowRectEx")
	procSendMessageTimeout = win.User32.NewProc("SendMessageTimeoutW")
)

func main() {
	runtime.LockOSThread()
	win.EnableDPIAwareness()
	win.CoInit(win.COINIT_APARTMENTTHREADED)

	self, _ := os.Executable()
	args := os.Args[1:]
	if len(args) >= 2 && strings.EqualFold(args[0], "/desinstalar-desde") {
		uninstall(args[1], self)
		return
	}
	if (len(args) >= 1 && strings.EqualFold(args[0], "/desinstalar")) ||
		strings.HasPrefix(strings.ToLower(filepath.Base(self)), "desinstalar") {
		// Se copia a %TEMP% para poder borrar la carpeta de instalación entera.
		tmp := filepath.Join(os.TempDir(), fmt.Sprintf("Lanzadera-desinstalar-%d.exe", time.Now().Unix()))
		if err := copyFile(self, tmp); err != nil {
			win.MsgBox(0, appName, "No se pudo preparar la desinstalación:\n"+err.Error(), win.MB_ICONERROR)
			return
		}
		cmd := exec.Command(tmp, "/desinstalar-desde", filepath.Dir(self))
		if err := cmd.Start(); err != nil {
			win.MsgBox(0, appName, "No se pudo iniciar la desinstalación:\n"+err.Error(), win.MB_ICONERROR)
		}
		return
	}
	instDir, instVersion = installedInfo()
	if len(args) >= 1 && strings.EqualFold(args[0], "/actualizar") && instDir != "" {
		// Actualización directa, sin asistente.
		wasRunning := appRunning()
		if err := update(instDir); err != nil {
			win.MsgBox(0, appName, "No se pudo actualizar:\n\n"+err.Error(), win.MB_ICONERROR)
			return
		}
		if wasRunning {
			launchApp(instDir)
		}
		// Desde Ajustes › Actualizaciones ya lo cuenta la propia aplicación.
		if len(args) < 2 || !strings.EqualFold(args[1], "/silencioso") {
			win.MsgBox(0, appName, appName+" se ha actualizado a la versión "+appVersion+".", win.MB_ICONINFORMATION)
		}
		return
	}
	runWizard()
}

// installedInfo devuelve la carpeta y versión de una instalación existente.
func installedInfo() (dir, version string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstKey, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()
	dir, _, _ = k.GetStringValue("InstallLocation")
	version, _, _ = k.GetStringValue("DisplayVersion")
	if dir == "" {
		return "", ""
	}
	if _, err := os.Stat(filepath.Join(dir, exeName)); err != nil {
		return "", "" // registrada pero borrada a mano
	}
	return dir, version
}

// compareVersions devuelve -1, 0 o 1 comparando "1.2.3".
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			fmt.Sscanf(pa[i], "%d", &x)
		}
		if i < len(pb) {
			fmt.Sscanf(pb[i], "%d", &y)
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func appRunning() bool {
	h, _, _ := win.ProcFindWindowW.Call(win.StrP(appMsgClass), 0)
	return h != 0
}

// launchApp abre la app a través del Explorador para que NO se ejecute como administrador.
func launchApp(dir string) {
	exec.Command(filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), filepath.Join(dir, exeName)).Start()
}

// ---------------------------------------------------------------------------
// Asistente de instalación

func defaultDir() string {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstKey, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("InstallLocation"); err == nil && v != "" {
			return v
		}
	}
	pf := os.Getenv("ProgramW6432")
	if pf == "" {
		pf = os.Getenv("ProgramFiles")
	}
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, appName)
}

func runWizard() {
	whiteBrush, _, _ = win.ProcCreateSolidBrush.Call(win.RGB(255, 255, 255))
	icon := win.AppIcon(32)
	win.RegisterClass(wndClass, wizardProc, icon, whiteBrush)

	cw, ch := win.Scale(580), win.Scale(448)
	style := uintptr(win.WS_OVERLAPPED | win.WS_CAPTION | win.WS_SYSMENU | win.WS_MINIMIZEBOX)
	rc := win.Rect{Right: int32(cw), Bottom: int32(ch)}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0)
	w, h := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	sw, _, _ := win.ProcGetSystemMetrics.Call(win.SM_CXSCREEN)
	sh, _, _ := win.ProcGetSystemMetrics.Call(win.SM_CYSCREEN)
	updateMode = instDir != ""
	title := "Instalar " + appName
	if updateMode {
		title = "Actualizar " + appName
	}
	hwndMain = win.CreateWindow(0, wndClass, title, style,
		(int(sw)-w)/2, (int(sh)-h)/2, w, h, 0, 0)
	buildControls()
	win.ProcShowWindow.Call(hwndMain, win.SW_SHOW)
	win.ProcUpdateWindow.Call(hwndMain)
	win.ProcSetForegroundWindow.Call(hwndMain)
	win.MessageLoop(hwndMain)
}

func buildControls() {
	s := win.Scale
	fTitle := win.Font(15, win.FW_SEMIBOLD)
	fText := win.Font(9, win.FW_NORMAL)
	add := func(id int, class, text string, style uintptr, x, y, w, h int, font uintptr, ex uintptr) uintptr {
		c := win.CreateWindow(ex, class, text, win.WS_CHILD|win.WS_VISIBLE|style, s(x), s(y), s(w), s(h), hwndMain, uintptr(id))
		win.ProcSendMessageW.Call(c, win.WM_SETFONT, font, 1)
		if id != 0 {
			ctrls[id] = c
		}
		return c
	}
	add(idTitle, "STATIC", appName, win.SS_LEFT, 32, 26, 516, 34, fTitle, 0)
	add(idSubtitle, "STATIC", "Este asistente instalará la aplicación en tu equipo. Elige la carpeta de instalación y las opciones, y pulsa «Instalar».", win.SS_LEFT, 32, 66, 516, 40, fText, 0)
	add(0, "STATIC", "Carpeta de instalación:", win.SS_LEFT, 32, 122, 300, 20, fText, 0)
	add(idEdit, "EDIT", defaultDir(), win.WS_TABSTOP|win.ES_AUTOHSCROLL, 32, 144, 404, 26, fText, win.WS_EX_CLIENTEDGE)
	add(idBrowse, "BUTTON", "Examinar…", win.WS_TABSTOP|win.BS_PUSHBUTTON, 444, 143, 104, 28, fText, 0)
	add(idInfo, "STATIC", fmt.Sprintf("Espacio necesario: %.0f MB", float64(len(payload))*2/1024/1024+0.5), win.SS_LEFT, 32, 176, 516, 20, fText, 0)

	chk := func(id int, text string, y int) {
		c := add(id, "BUTTON", text, win.WS_TABSTOP|win.BS_AUTOCHECKBOX, 32, y, 516, 24, fText, 0)
		win.ProcSendMessageW.Call(c, win.BM_SETCHECK, 1, 0)
	}
	chk(idDesktop, "Crear un acceso directo en el escritorio", 214)
	chk(idTV, "Crear también «Lanzadera (modo TV)» que abre en pantalla completa", 242)
	chk(idStartMenu, "Crear un acceso directo en el menú Inicio", 270)
	chk(idAutostart, "Iniciar con Windows en segundo plano (atajos, mando y modos de pantalla)", 298)
	chk(idLaunch, "Abrir la aplicación al terminar", 326)
	win.ProcSendMessageW.Call(ctrls[idTV], win.BM_SETCHECK, 0, 0)
	if oldDir, _ := oldConfigurador(); oldDir != "" {
		win.SetText(ctrls[idInfo], "Sustituye a «Configurador de Pantallas»: tus modos, atajos y accesos directos pasan a Lanzadera.")
	}

	add(idStatus, "STATIC", "", win.SS_LEFT, 32, 374, 300, 40, fText, 0)
	add(idInstall, "BUTTON", "Instalar", win.WS_TABSTOP|win.BS_DEFPUSHBUTTON, 336, 394, 104, 32, fText, 0)
	add(idCancel, "BUTTON", "Cancelar", win.WS_TABSTOP|win.BS_PUSHBUTTON, 444, 394, 104, 32, fText, 0)
	add(idOptions, "BUTTON", "Cambiar opciones…", win.WS_TABSTOP|win.BS_PUSHBUTTON, 32, 394, 150, 32, fText, 0)

	if updateMode {
		setUpdateLayout()
	} else {
		win.ProcShowWindow.Call(ctrls[idOptions], win.SW_HIDE)
	}
}

// setUpdateLayout prepara la ventana para actualizar una instalación existente.
func setUpdateLayout() {
	cmp := compareVersions(appVersion, instVersion)
	win.SetText(ctrls[idTitle], "Actualizar "+appName)
	switch {
	case cmp > 0:
		win.SetText(ctrls[idSubtitle], "Ya tienes la aplicación instalada. Pulsa «Actualizar» para pasar a la versión nueva. Tu biblioteca, carátulas y ajustes se conservan.")
		win.SetText(ctrls[idInstall], "Actualizar")
	case cmp == 0:
		win.SetText(ctrls[idSubtitle], "Ya tienes instalada esta misma versión. Puedes reinstalarla; tu biblioteca y ajustes se conservan.")
		win.SetText(ctrls[idInstall], "Reinstalar")
	default:
		win.SetText(ctrls[idSubtitle], "Tienes instalada una versión MÁS NUEVA que la de este instalador. Si continúas, volverás a la versión anterior.")
		win.SetText(ctrls[idInstall], "Instalar igualmente")
	}
	old := instVersion
	if old == "" {
		old = "desconocida"
	}
	win.SetText(ctrls[idInfo], fmt.Sprintf("Versión instalada: %s     →     Nueva versión: %s", old, appVersion))
	win.SetText(ctrls[idEdit], instDir)
	win.ProcSendMessageW.Call(ctrls[idEdit], 0x00CF /*EM_SETREADONLY*/, 1, 0)
	for _, id := range []int{idBrowse, idDesktop, idTV, idStartMenu, idAutostart} {
		win.ProcShowWindow.Call(ctrls[id], win.SW_HIDE)
	}
	win.ProcShowWindow.Call(ctrls[idOptions], win.SW_SHOW)
}

// setFullLayout vuelve al asistente completo (cambiar carpeta y opciones).
func setFullLayout() {
	updateMode = false
	win.SetText(ctrls[idTitle], appName)
	win.SetText(ctrls[idSubtitle], "Elige la carpeta de instalación y las opciones, y pulsa «Instalar». Tu biblioteca y ajustes se conservan.")
	win.SetText(ctrls[idInfo], fmt.Sprintf("Espacio necesario: %.0f MB", float64(len(payload))*2/1024/1024+0.5))
	win.SetText(ctrls[idInstall], "Instalar")
	win.ProcSendMessageW.Call(ctrls[idEdit], 0x00CF /*EM_SETREADONLY*/, 0, 0)
	for _, id := range []int{idBrowse, idDesktop, idTV, idStartMenu, idAutostart} {
		win.ProcShowWindow.Call(ctrls[id], win.SW_SHOW)
	}
	win.ProcShowWindow.Call(ctrls[idOptions], win.SW_HIDE)
}

func checked(id int) bool {
	r, _, _ := win.ProcSendMessageW.Call(ctrls[id], win.BM_GETCHECK, 0, 0)
	return r == 1
}

func setStatus(s string) {
	win.SetText(ctrls[idStatus], s)
	win.ProcUpdateWindow.Call(hwndMain)
}

func wizardProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_CTLCOLORSTATIC, win.WM_CTLCOLORBTN:
		win.ProcSetBkColor.Call(wp, win.RGB(255, 255, 255))
		win.ProcSetTextColor.Call(wp, win.RGB(32, 32, 32))
		return whiteBrush
	case win.WM_COMMAND:
		switch int(wp & 0xFFFF) {
		case idBrowse:
			cur := win.GetText(ctrls[idEdit])
			start := cur
			for start != "" {
				if fi, err := os.Stat(start); err == nil && fi.IsDir() {
					break
				}
				parent := filepath.Dir(start)
				if parent == start {
					start = ""
					break
				}
				start = parent
			}
			if p := win.PickFolder(hwnd, "Elige dónde instalar "+appName, start); p != "" {
				if !strings.EqualFold(filepath.Base(p), appName) {
					p = filepath.Join(p, appName)
				}
				win.SetText(ctrls[idEdit], p)
			}
		case idInstall:
			if !installing {
				if updateMode {
					doUpdate()
				} else {
					doInstall()
				}
			}
		case idOptions:
			if !installing {
				setFullLayout()
			}
		case idCancel:
			if !installing {
				win.ProcDestroyWindow.Call(hwnd)
			}
		}
		return 0
	case win.WM_CLOSE:
		if installing {
			return 0
		}
		win.ProcDestroyWindow.Call(hwnd)
		return 0
	case win.WM_DESTROY:
		win.ProcPostQuitMessage.Call(0)
		return 0
	}
	return win.DefProc(hwnd, msg, wp, lp)
}

func enableAll(on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	for _, id := range []int{idEdit, idBrowse, idDesktop, idTV, idStartMenu, idAutostart, idLaunch, idInstall, idCancel, idOptions} {
		win.ProcEnableWindow.Call(ctrls[id], v)
	}
}

func doInstall() {
	dir := strings.TrimSpace(win.GetText(ctrls[idEdit]))
	dir = strings.Trim(dir, `"`)
	if dir == "" || !filepath.IsAbs(dir) || len(dir) < 4 {
		win.MsgBox(hwndMain, appName, "Escribe una ruta completa, por ejemplo:\nC:\\Program Files\\"+appName, win.MB_ICONWARNING)
		return
	}
	dir = filepath.Clean(dir)
	installing = true
	enableAll(false)
	err := install(dir, checked(idDesktop), checked(idTV), checked(idStartMenu), checked(idAutostart))
	installing = false
	if err != nil {
		setStatus("")
		enableAll(true)
		win.MsgBox(hwndMain, appName, "La instalación no se pudo completar:\n\n"+err.Error(), win.MB_ICONERROR)
		return
	}
	setStatus("Instalación completada.")
	launch := checked(idLaunch)
	msg := appName + " se ha instalado en:\n" + dir + "\n\nÚsala con ratón, teclado o mando de Xbox. En la sección «Pantallas» tienes tus modos de pantalla y sonido. Desde cualquier juego: View + Menú vuelve a Lanzadera y el botón Xbox abre el selector de modos."
	win.MsgBox(hwndMain, appName, msg, win.MB_ICONINFORMATION)
	if launch {
		// Se abre a través del Explorador para que NO se ejecute como administrador.
		exec.Command(filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), filepath.Join(dir, exeName)).Start()
	}
	win.ProcDestroyWindow.Call(hwndMain)
}

func doUpdate() {
	if compareVersions(appVersion, instVersion) < 0 &&
		win.MsgBox(hwndMain, appName, fmt.Sprintf("Vas a sustituir la versión %s por la %s, que es más antigua.\n\n¿Continuar?", instVersion, appVersion), win.MB_YESNO|win.MB_ICONWARNING) != win.IDYES {
		return
	}
	wasRunning := appRunning()
	installing = true
	enableAll(false)
	err := update(instDir)
	installing = false
	if err != nil {
		setStatus("")
		enableAll(true)
		win.MsgBox(hwndMain, appName, "La actualización no se pudo completar:\n\n"+err.Error(), win.MB_ICONERROR)
		return
	}
	setStatus("Actualización completada.")
	win.MsgBox(hwndMain, appName, fmt.Sprintf("%s se ha actualizado a la versión %s.\n\nTu biblioteca, carátulas y ajustes se han conservado.", appName, appVersion), win.MB_ICONINFORMATION)
	if checked(idLaunch) || wasRunning {
		launchApp(instDir)
	}
	win.ProcDestroyWindow.Call(hwndMain)
}

// update sustituye el programa de una instalación existente sin tocar los
// accesos directos, el inicio con Windows ni la configuración del usuario.
func update(dir string) error {
	setStatus("Cerrando la aplicación…")
	closeRunningApp()
	setStatus("Actualizando archivos…")
	exe := filepath.Join(dir, exeName)
	backup := exe + ".anterior"
	os.Remove(backup)
	os.Rename(exe, backup) // copia de seguridad por si falla la escritura
	var err error
	for i := 0; i < 10; i++ {
		if err = os.WriteFile(exe, payload, 0o755); err == nil {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	if err != nil {
		os.Rename(backup, exe)
		return fmt.Errorf("no se pudo escribir %s:\n%v", exeName, err)
	}
	os.Remove(backup)
	self, _ := os.Executable()
	if !strings.EqualFold(filepath.Clean(self), filepath.Clean(filepath.Join(dir, uninstName))) {
		copyFile(self, filepath.Join(dir, uninstName))
	}
	setStatus("Registrando la versión…")
	if err := writeUninstallKey(dir); err != nil {
		return err
	}
	createAdminTask(exe)
	replaceConfigurador(dir, false)
	return nil
}

func install(dir string, desktop, tv, startMenu, autostart bool) error {
	setStatus("Cerrando la aplicación si estaba abierta…")
	closeRunningApp()

	setStatus("Copiando archivos…")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("no se pudo crear la carpeta:\n%v", err)
	}
	exe := filepath.Join(dir, exeName)
	var err error
	for i := 0; i < 10; i++ { // el ejecutable puede tardar un momento en liberarse
		if err = os.WriteFile(exe, payload, 0o755); err == nil {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	if err != nil {
		return fmt.Errorf("no se pudo escribir %s:\n%v", exeName, err)
	}
	self, _ := os.Executable()
	if err := copyFile(self, filepath.Join(dir, uninstName)); err != nil {
		return fmt.Errorf("no se pudo crear el desinstalador:\n%v", err)
	}

	setStatus("Creando accesos directos…")
	lnk := win.Shortcut{Target: exe, WorkDir: dir, Description: "Juegos y multimedia con ratón, teclado o mando", IconPath: exe}
	if desktop {
		lnk.Path = filepath.Join(win.KnownFolder(windows.FOLDERID_Desktop), appName+".lnk")
		win.CreateShortcut(lnk)
	}
	if tv {
		tvl := lnk
		tvl.Args = "--pantalla-completa"
		tvl.Description = "Abre Lanzadera en pantalla completa (modo TV)"
		tvl.Path = filepath.Join(win.KnownFolder(windows.FOLDERID_Desktop), appName+" (modo TV).lnk")
		win.CreateShortcut(tvl)
	}
	if startMenu {
		lnk.Path = filepath.Join(win.KnownFolder(windows.FOLDERID_CommonPrograms), appName+".lnk")
		if err := win.CreateShortcut(lnk); err != nil {
			lnk.Path = filepath.Join(win.KnownFolder(windows.FOLDERID_Programs), appName+".lnk")
			win.CreateShortcut(lnk)
		}
	}

	setStatus("Registrando la aplicación…")
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		if autostart {
			k.SetStringValue(runValue, fmt.Sprintf(`"%s" --segundo-plano`, exe))
		} else {
			k.DeleteValue(runValue)
		}
		k.Close()
	}
	if err := writeUninstallKey(dir); err != nil {
		return err
	}
	createAdminTask(exe)
	replaceConfigurador(dir, true)
	return nil
}

// createAdminTask prepara la tarea que abre Lanzadera como administrador sin
// preguntar cada vez (la crea la propia aplicación, que hereda los permisos
// del instalador).
func createAdminTask(exe string) {
	c := exec.Command(exe, "--crear-tarea-admin")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	c.Run()
}

func writeUninstallKey(dir string) error {
	exe := filepath.Join(dir, exeName)
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("no se pudo registrar el desinstalador:\n%v", err)
	}
	defer k.Close()
	un := filepath.Join(dir, uninstName)
	k.SetStringValue("DisplayName", appName)
	k.SetStringValue("DisplayVersion", appVersion)
	k.SetStringValue("Publisher", publisher)
	k.SetStringValue("InstallLocation", dir)
	k.SetStringValue("DisplayIcon", exe+",0")
	k.SetStringValue("UninstallString", fmt.Sprintf(`"%s" /desinstalar`, un))
	k.SetStringValue("QuietUninstallString", fmt.Sprintf(`"%s" /desinstalar`, un))
	k.SetDWordValue("NoModify", 1)
	k.SetDWordValue("NoRepair", 1)
	k.SetDWordValue("EstimatedSize", uint32((len(payload)*2)/1024))
	k.SetStringValue("InstallDate", time.Now().Format("20060102"))
	return nil
}

// closeRunningApp pide a la aplicación que se cierre y espera a que lo haga.
func closeRunningApp() {
	for i := 0; i < 30; i++ {
		h, _, _ := win.ProcFindWindowW.Call(win.StrP(appMsgClass), 0)
		if h == 0 {
			if i > 0 {
				time.Sleep(500 * time.Millisecond)
			}
			return
		}
		var res uintptr
		procSendMessageTimeout.Call(h, wmQuitApp, 0, 0, 0x2 /*SMTO_ABORTIFHUNG*/, 2000, uintptr(unsafe.Pointer(&res)))
		time.Sleep(200 * time.Millisecond)
	}
	exec.Command("taskkill", "/F", "/IM", exeName).Run()
	time.Sleep(500 * time.Millisecond)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ---------------------------------------------------------------------------
// Desinstalación (se ejecuta desde una copia en %TEMP%)

func uninstall(dir, self string) {
	defer selfDelete(self)
	if win.MsgBox(0, "Desinstalar "+appName, "¿Quieres desinstalar "+appName+" de tu equipo?", win.MB_YESNO|win.MB_ICONQUESTION) != win.IDYES {
		return
	}
	closeRunningApp()

	exe := filepath.Join(dir, exeName)
	// Accesos directos creados por el instalador.
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop, windows.FOLDERID_CommonPrograms, windows.FOLDERID_Programs} {
		base := win.KnownFolder(folder)
		if base == "" {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(base, "*.lnk"))
		for _, f := range files {
			if strings.EqualFold(filepath.Clean(win.ShortcutTarget(f)), filepath.Clean(exe)) {
				os.Remove(f)
			}
		}
	}

	os.Remove(exe)
	os.Remove(filepath.Join(dir, uninstName))
	os.Remove(dir) // solo si quedó vacía

	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		k.DeleteValue(runValue)
		k.Close()
	}
	registry.DeleteKey(registry.LOCAL_MACHINE, uninstKey)
	// Inicio como administrador (tarea programada), si se activó.
	st := exec.Command("schtasks.exe", "/Delete", "/F", "/TN", appName+" (administrador)")
	st.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	st.Run()

	if win.MsgBox(0, "Desinstalar "+appName, "¿Borrar también tu biblioteca, carátulas y ajustes?\n\nSi vas a reinstalar la aplicación, elige «No» para conservarlos.", win.MB_YESNO|win.MB_ICONQUESTION) == win.IDYES {
		os.RemoveAll(filepath.Join(os.Getenv("APPDATA"), "Lanzadera"))
		os.RemoveAll(filepath.Join(os.Getenv("LOCALAPPDATA"), "Lanzadera"))
	}
	if _, err := os.Stat(exe); err == nil {
		win.MsgBox(0, appName, "No se pudieron borrar todos los archivos. Puedes eliminar a mano la carpeta:\n"+dir, win.MB_ICONWARNING)
		return
	}
	win.MsgBox(0, appName, appName+" se ha desinstalado.", win.MB_ICONINFORMATION)
}

func selfDelete(self string) {
	cmd := exec.Command(filepath.Join(os.Getenv("WINDIR"), "System32", "cmd.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd.exe /C ping 127.0.0.1 -n 3 > nul & del /F /Q "` + self + `"`,
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
	cmd.Start()
}

// ---------------------------------------------------------------------------
// Sustituir el antiguo «Configurador de Pantallas» (ahora integrado)

const (
	oldUninstKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ConfiguradorPantallas`
	oldExeName   = "ConfiguradorPantallas.exe"
	oldMsgClass  = "ConfiguradorPantallas.Msg"
	oldRunValue  = "ConfiguradorPantallas"
)

// oldConfigurador devuelve la carpeta y el exe de una instalación antigua.
func oldConfigurador() (dir, exe string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, oldUninstKey, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()
	dir, _, _ = k.GetStringValue("InstallLocation")
	if dir == "" {
		return "", ""
	}
	return dir, filepath.Join(dir, oldExeName)
}

type lnkInfo struct {
	target, args, icon string
	iconIdx            int
}

func readLnkFull(path string) (lnkInfo, bool) {
	var li lnkInfo
	clsid := win.MustGUID("{00021401-0000-0000-C000-000000000046}")
	iidLink := win.MustGUID("{000214F9-0000-0000-C000-000000000046}")
	iidPF := win.MustGUID("{0000010B-0000-0000-C000-000000000046}")
	link, err := win.CoCreate(&clsid, &iidLink)
	if err != nil {
		return li, false
	}
	defer win.Release(link)
	var pf uintptr
	if hr := win.ComCall(link, 0, uintptr(unsafe.Pointer(&iidPF)), uintptr(unsafe.Pointer(&pf))); int32(hr) < 0 {
		return li, false
	}
	defer win.Release(pf)
	if hr := win.ComCall(pf, 5, win.StrP(path), 0); int32(hr) < 0 {
		return li, false
	}
	buf := make([]uint16, 2048)
	if hr := win.ComCall(link, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0); int32(hr) >= 0 {
		li.target = windows.UTF16ToString(buf)
	}
	buf = make([]uint16, 4096)
	if hr := win.ComCall(link, 10, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); int32(hr) >= 0 {
		li.args = windows.UTF16ToString(buf)
	}
	buf = make([]uint16, 2048)
	var idx int32
	if hr := win.ComCall(link, 16, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&idx))); int32(hr) >= 0 {
		li.icon = windows.UTF16ToString(buf)
		li.iconIdx = int(idx)
	}
	return li, true
}

// replaceConfigurador cierra y quita la aplicación antigua. Sus modos los
// importa Lanzadera al arrancar; sus accesos directos de modo se redirigen a
// Lanzadera y su inicio con Windows pasa a Lanzadera.
func replaceConfigurador(dir string, fresh bool) {
	oldDir, oldExe := oldConfigurador()
	hadAutostart := false
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE); err == nil {
		if _, _, err := k.GetStringValue(oldRunValue); err == nil {
			hadAutostart = true
			k.DeleteValue(oldRunValue)
		}
		k.Close()
	}
	running := false
	for i := 0; i < 20; i++ {
		h, _, _ := win.ProcFindWindowW.Call(win.StrP(oldMsgClass), 0)
		if h == 0 {
			break
		}
		running = true
		var res uintptr
		procSendMessageTimeout.Call(h, wmQuitApp, 0, 0, 0x2, 2000, uintptr(unsafe.Pointer(&res)))
		time.Sleep(250 * time.Millisecond)
	}
	if running {
		exec.Command("taskkill", "/F", "/IM", oldExeName).Run()
		time.Sleep(300 * time.Millisecond)
	}
	if oldDir == "" && !hadAutostart {
		return
	}
	if hadAutostart {
		if k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
			if _, _, e := k.GetStringValue(runValue); e != nil {
				k.SetStringValue(runValue, fmt.Sprintf(`"%s" --segundo-plano`, filepath.Join(dir, exeName)))
			}
			k.Close()
		}
	}
	if oldExe == "" {
		return
	}
	newExe := filepath.Join(dir, exeName)
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop, windows.FOLDERID_CommonPrograms, windows.FOLDERID_Programs} {
		base := win.KnownFolder(folder)
		if base == "" {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(base, "*.lnk"))
		for _, f := range files {
			li, ok := readLnkFull(f)
			if !ok || !strings.EqualFold(filepath.Clean(li.target), filepath.Clean(oldExe)) {
				continue
			}
			a := strings.ToLower(li.args)
			if strings.Contains(a, "--modo") || strings.Contains(a, "--siguiente") {
				// Acceso directo a un modo: ahora lo abre Lanzadera.
				idx := li.iconIdx
				if !strings.EqualFold(filepath.Clean(li.icon), filepath.Clean(oldExe)) {
					idx = 0
				}
				win.CreateShortcut(win.Shortcut{Path: f, Target: newExe, Args: li.args, WorkDir: dir,
					Description: "Activa un modo de pantalla (Lanzadera)", IconPath: newExe, IconIndex: idx})
			} else {
				os.Remove(f)
			}
		}
	}
	os.Remove(oldExe)
	os.Remove(filepath.Join(oldDir, "Desinstalar.exe"))
	os.Remove(filepath.Join(oldDir, oldExeName+".anterior"))
	os.Remove(oldDir)
	registry.DeleteKey(registry.LOCAL_MACHINE, oldUninstKey)
}
