//go:build windows

package main

// Modo administrador.
//
// Windows no deja que un programa normal mueva el ratón ni pulse teclas en
// una ventana que se ejecuta como administrador (p. ej. algunos juegos,
// lanzadores o el Administrador de tareas). Para poder controlarlas con el
// mando, Lanzadera puede ejecutarse como administrador. En ese caso abre los
// juegos y las webs como el usuario normal (no como administrador), igual que
// si se abrieran desde el escritorio.

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	argLaunchAsUser = "--abrir-como-usuario"
	argRestarted    = "--reiniciado"
	argCreateTask   = "--crear-tarea-admin"
	argDeleteTask   = "--borrar-tarea-admin"
)

var procGetShellWindow = win.User32.NewProc("GetShellWindow")

// shellExec abre un archivo, programa o dirección. Si Lanzadera se ejecuta
// como administrador, lo abre como el usuario normal.
func shellExec(file, args, dir string) (windows.Handle, error) {
	if selfElevated {
		h, err := shellExecAsUser(file, args, dir)
		if err == nil {
			return h, nil
		}
		// Si no se puede (p. ej. sin Explorador), se abre de la forma normal.
	}
	return shellExecDirect(file, args, dir)
}

type userLaunch struct {
	File string `json:"f"`
	Args string `json:"a,omitempty"`
	Dir  string `json:"d,omitempty"`
}

// shellExecAsUser arranca una copia de Lanzadera sin privilegios (hija del
// Explorador) que abre el elemento y espera a que se cierre, para que se
// pueda seguir contando el tiempo de juego.
func shellExecAsUser(file, args, dir string) (windows.Handle, error) {
	shell, _, _ := procGetShellWindow.Call()
	if shell == 0 {
		return 0, errors.New("no hay Explorador")
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(shell, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0, errors.New("no hay Explorador")
	}
	parent, err := windows.OpenProcess(windows.PROCESS_CREATE_PROCESS, false, pid)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(parent)

	payload, _ := json.Marshal(userLaunch{File: file, Args: args, Dir: dir})
	cmdline := fmt.Sprintf(`"%s" %s %s`, exePath, argLaunchAsUser, hex.EncodeToString(payload))

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return 0, err
	}
	defer attrs.Delete()
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PARENT_PROCESS, unsafe.Pointer(&parent), unsafe.Sizeof(parent)); err != nil {
		return 0, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	cl, _ := windows.UTF16PtrFromString(cmdline)
	err = windows.CreateProcess(nil, cl, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, nil, nil, &si.StartupInfo, &pi)
	if err != nil {
		return 0, err
	}
	windows.CloseHandle(pi.Thread)

	// La copia termina enseguida si no hay proceso que vigilar (webs,
	// steam://…) o si falla; si sigue viva, está esperando al juego.
	ev, _ := windows.WaitForSingleObject(pi.Process, 1500)
	if ev == uint32(windows.WAIT_OBJECT_0) {
		var code uint32
		windows.GetExitCodeProcess(pi.Process, &code)
		windows.CloseHandle(pi.Process)
		if code == 1 {
			return 0, errors.New("Windows no pudo abrirlo")
		}
		return 0, nil
	}
	return pi.Process, nil
}

// runLaunchAsUser es lo que hace la copia sin privilegios. Devuelve el
// código de salida: 0 bien, 1 error.
func runLaunchAsUser(hexPayload string) int {
	b, err := hex.DecodeString(hexPayload)
	if err != nil {
		return 1
	}
	var l userLaunch
	if json.Unmarshal(b, &l) != nil || l.File == "" {
		return 1
	}
	h, err := shellExecDirect(l.File, l.Args, l.Dir)
	if err != nil {
		return 1
	}
	if h != 0 {
		windows.WaitForSingleObject(h, windows.INFINITE)
		windows.CloseHandle(h)
	}
	return 0
}

// ---------------------------------------------------------------------------
// Reiniciar como administrador

// runElevated ejecuta algo con permisos de administrador (pide permiso UAC).
func runElevated(file, args string, show int32) (windows.Handle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	win.CoInit(win.COINIT_APARTMENTTHREADED)
	sei := shellExecuteInfo{
		Mask:       seeMaskNoCloseProcess | seeMaskNoAsync,
		Verb:       win.Str("runas"),
		File:       win.Str(file),
		Parameters: win.Str(args),
		Show:       show,
	}
	sei.Size = uint32(unsafe.Sizeof(sei))
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r == 0 {
		if errno, ok := e.(syscall.Errno); ok && errno == 1223 {
			return 0, errors.New("se canceló la petición de permisos")
		}
		return 0, fmt.Errorf("no se pudo (%v)", e)
	}
	return sei.Process, nil
}

// restartAsAdmin vuelve a abrir Lanzadera como administrador (creando la
// tarea si hace falta, lo que pide permiso una sola vez) y cierra esta.
func restartAsAdmin() error {
	if selfElevated {
		return errors.New("Lanzadera ya se está ejecutando como administrador")
	}
	s := GetSettings()
	s.NoAdmin = false
	SaveSettings(s)
	if !strings.EqualFold(adminTaskCommand(), exePath) {
		if err := createAdminTask(); err != nil {
			return err
		}
	}
	if err := runAdminTask(); err != nil {
		return err
	}
	win.ProcPostMessageW.Call(mainHwnd, wmQuitApp, 0, 0)
	return nil
}

// restartAsUser deja de ejecutarse como administrador: borra la tarea y
// vuelve a abrir Lanzadera como usuario normal.
func restartAsUser() error {
	s := GetSettings()
	s.NoAdmin = true
	SaveSettings(s)
	if err := deleteAdminTask(); err != nil {
		return err
	}
	adminTaskOn.Store(false)
	if !selfElevated {
		return nil
	}
	h, err := shellExecAsUser(exePath, argRestarted+" "+restartViewArgs(), "")
	if err != nil {
		return err
	}
	if h != 0 {
		windows.CloseHandle(h)
	}
	win.ProcPostMessageW.Call(mainHwnd, wmQuitApp, 0, 0)
	return nil
}

func restartViewArgs() string {
	if mainWindow() == 0 || !isVisible() {
		return "--segundo-plano"
	}
	if isFullscreen() {
		return "--pantalla-completa"
	}
	return ""
}

// delegateToAdmin se ejecuta al arrancar sin permisos: si hay (o se puede
// crear) una tarea para abrir Lanzadera como administrador, la usa, le pasa
// la orden recibida y devuelve true para que esta copia se cierre.
func delegateToAdmin(mutex windows.Handle, class string) bool {
	s := GetSettings()
	if s.NoAdmin {
		return false
	}
	cmd := adminTaskCommand()
	if !strings.EqualFold(cmd, exePath) {
		if s.AdminAsked && cmd == "" {
			return false // ya se preguntó y no se quiso
		}
		// Primera vez (o la carpeta cambió de sitio): pide permiso a Windows
		// una sola vez para crear la tarea.
		s.AdminAsked = true
		SaveSettings(s)
		if createAdminTask() != nil {
			return false
		}
	}
	windows.CloseHandle(mutex)
	if runAdminTask() != nil {
		return false
	}
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if other, _, _ := win.ProcFindWindowW.Call(win.StrP(class), 0); other != 0 {
			time.Sleep(150 * time.Millisecond)
			sendCommand(other, startArgs.command())
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return true // la otra copia tardará algo más; no abrir dos
}

// allowLowerIntegrityMessages deja que el Explorador (icono de la bandeja) y
// los accesos directos le hablen a Lanzadera aunque se ejecute como
// administrador.
func allowLowerIntegrityMessages(hwnd uintptr) {
	if !selfElevated {
		return
	}
	p := win.User32.NewProc("ChangeWindowMessageFilterEx")
	for _, m := range []uintptr{win.WM_COPYDATA, wmTray, wmShow, wmTaskbarCreated} {
		if m != 0 {
			p.Call(hwnd, m, 1 /*MSGFLT_ALLOW*/, 0)
		}
	}
}

// ---------------------------------------------------------------------------
// Inicio con Windows como administrador (tarea programada)

func adminTaskName() string {
	if isPortable() {
		return AppName + " (administrador, portable)"
	}
	return AppName + " (administrador)"
}

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 /*CREATE_NO_WINDOW*/}
	return c
}

// adminTaskCommand devuelve el programa que abre la tarea de administrador
// ("" si no existe).
func adminTaskCommand() string {
	out, err := hiddenCmd("schtasks.exe", "/Query", "/TN", adminTaskName(), "/XML").Output()
	if err != nil {
		return ""
	}
	txt := string(out)
	if len(out) >= 2 && out[0] == 0xFF && out[1] == 0xFE {
		u := make([]uint16, (len(out)-2)/2)
		for i := range u {
			u[i] = uint16(out[2+2*i]) | uint16(out[3+2*i])<<8
		}
		txt = string(utf16.Decode(u))
	}
	i := strings.Index(txt, "<Command>")
	j := strings.Index(txt, "</Command>")
	if i < 0 || j < i {
		return ""
	}
	c := strings.TrimSpace(txt[i+len("<Command>") : j])
	c = strings.NewReplacer("&amp;", "&", "&quot;", `"`, "&lt;", "<", "&gt;", ">", "&apos;", "'").Replace(c)
	return strings.Trim(c, `"`)
}

func runAdminTask() error {
	return hiddenCmd("schtasks.exe", "/Run", "/TN", adminTaskName()).Run()
}

func xmlEsc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func adminTaskXML() string {
	u, _ := user.Current()
	uid := ""
	if u != nil {
		uid = u.Username
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Abre Lanzadera con permisos de administrador (sin preguntar cada vez) para que el mando pueda controlar todas las ventanas.</Description></RegistrationInfo>
  <Principals><Principal id="Author"><UserId>` + xmlEsc(uid) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings><StopOnIdleEnd>false</StopOnIdleEnd><RestartOnIdle>false</RestartOnIdle></IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + xmlEsc(exePath) + `</Command><Arguments>--segundo-plano --reiniciado</Arguments></Exec></Actions>
</Task>`
}

// runSchtasks ejecuta schtasks como administrador (pidiendo permiso si hace
// falta) y espera a que termine.
func runSchtasks(args string) error {
	if selfElevated {
		parts := splitArgs(args)
		out, err := hiddenCmd("schtasks.exe", parts...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	h, err := runElevated("schtasks.exe", args, windows.SW_HIDE)
	if err != nil {
		return err
	}
	if h == 0 {
		return nil
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, 20000)
	var code uint32
	windows.GetExitCodeProcess(h, &code)
	if code != 0 {
		return fmt.Errorf("schtasks terminó con el código %d", code)
	}
	return nil
}

// splitArgs separa una línea de argumentos respetando las comillas.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	q, has := false, false
	for _, c := range s {
		switch {
		case c == '"':
			q, has = !q, true
		case c == ' ' && !q:
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(c)
		}
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func createAdminTask() error {
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("lanzadera-tarea-%d.xml", os.Getpid()))
	u := utf16.Encode([]rune(adminTaskXML()))
	buf := make([]byte, 2+2*len(u))
	buf[0], buf[1] = 0xFF, 0xFE
	for i, c := range u {
		buf[2+2*i] = byte(c)
		buf[3+2*i] = byte(c >> 8)
	}
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if !selfElevated {
		// Lanzadera pide permiso a Windows (una vez) y crea la tarea.
		if err := runSelfElevated(argCreateTask); err != nil {
			return err
		}
		adminTaskOn.Store(true)
		return nil
	}
	if err := runSchtasks(fmt.Sprintf(`/Create /F /TN "%s" /XML "%s"`, adminTaskName(), tmp)); err != nil {
		return err
	}
	adminTaskOn.Store(true)
	return nil
}

func deleteAdminTask() error {
	if adminTaskCommand() == "" {
		return nil
	}
	if !selfElevated {
		return runSelfElevated(argDeleteTask)
	}
	return runSchtasks(fmt.Sprintf(`/Delete /F /TN "%s"`, adminTaskName()))
}

// ---------------------------------------------------------------------------
// Barra de juegos de Xbox y el botón Xbox del mando

const gameBarKey = `Software\Microsoft\GameBar`

// gameBarUsesGuide indica si el botón Xbox abre la Barra de juegos de
// Windows (que se pone encima del menú rápido de Lanzadera).
func gameBarUsesGuide() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, gameBarKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("UseNexusForGameBarEnabled")
	if err != nil {
		return true
	}
	return v != 0
}

func setGameBarGuide(on bool) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, gameBarKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	v := uint32(0)
	if on {
		v = 1
	}
	k.SetDWordValue("UseNexusForGameBarEnabled", v)
}

// waitPreviousInstance espera a que se cierre la Lanzadera anterior al
// reiniciarse (como administrador o como usuario).
func waitPreviousInstance(name string) windows.Handle {
	deadline := time.Now().Add(8 * time.Second)
	for {
		h, err := windows.CreateMutex(nil, false, win.Str(name))
		busy := err == windows.ERROR_ALREADY_EXISTS || err == windows.ERROR_ACCESS_DENIED
		if !busy || time.Now().After(deadline) {
			return h
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// runSelfElevated abre Lanzadera como administrador solo para crear o borrar
// la tarea (así Windows pregunta por «Lanzadera» y no por schtasks).
func runSelfElevated(arg string) error {
	h, err := runElevated(exePath, arg, windows.SW_HIDE)
	if err != nil {
		return err
	}
	if h == 0 {
		return nil
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, 30000)
	var code uint32
	windows.GetExitCodeProcess(h, &code)
	if code != 0 {
		return errors.New("Windows no dejó crear la tarea de administrador")
	}
	return nil
}

// runTaskHelper es lo que hace esa copia con permisos.
func runTaskHelper(arg string) int {
	if !selfElevated {
		return 1
	}
	var err error
	if arg == argCreateTask {
		err = createAdminTask()
	} else {
		err = deleteAdminTask()
	}
	if err != nil {
		return 1
	}
	return 0
}
