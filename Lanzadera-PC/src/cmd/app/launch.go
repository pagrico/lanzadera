//go:build windows

package main

import (
	"errors"
	"fmt"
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

type shellExecuteInfo struct {
	Size       uint32
	Mask       uint32
	Hwnd       uintptr
	Verb       *uint16
	File       *uint16
	Parameters *uint16
	Directory  *uint16
	Show       int32
	InstApp    uintptr
	IDList     uintptr
	Class      *uint16
	KeyClass   uintptr
	HotKey     uint32
	IconOrMon  uintptr
	Process    windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskFlagNoUI       = 0x00000400
	seeMaskNoAsync        = 0x00000100
)

var procShellExecuteExW = win.Shell32.NewProc("ShellExecuteExW")

// shellExec abre cualquier cosa (programa, acceso directo, URL, protocolo) como
// lo haría el Explorador y, si es un programa, devuelve su proceso.
func shellExecDirect(file, args, dir string) (windows.Handle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	win.CoInit(win.COINIT_APARTMENTTHREADED)
	sei := shellExecuteInfo{
		Mask: seeMaskNoCloseProcess | seeMaskFlagNoUI | seeMaskNoAsync,
		Verb: win.Str("open"),
		File: win.Str(file),
		Show: windows.SW_SHOWNORMAL,
	}
	sei.Size = uint32(unsafe.Sizeof(sei))
	if args != "" {
		sei.Parameters = win.Str(args)
	}
	if dir != "" {
		sei.Directory = win.Str(dir)
	}
	r, _, e := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r == 0 {
		if errno, ok := e.(syscall.Errno); ok && errno == 1223 { // ERROR_CANCELLED (UAC rechazado)
			return 0, errors.New("se canceló la petición de permisos de administrador")
		}
		return 0, fmt.Errorf("Windows no pudo abrirlo (%v)", e)
	}
	return sei.Process, nil
}

func shellOpen(target, args string) error {
	h, err := shellExec(target, args, "")
	if h != 0 {
		windows.CloseHandle(h)
	}
	return err
}

func expandEnv(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	buf := make([]uint16, 32768)
	n, err := windows.ExpandEnvironmentStrings(win.Str(s), &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		return s
	}
	return windows.UTF16ToString(buf[:n])
}

// Launch abre un elemento de la biblioteca y lleva sus estadísticas.
func Launch(id string) error {
	it, ok := FindItem(id)
	if !ok {
		return errors.New("ese elemento ya no existe")
	}
	return launchItem(it, true)
}

func launchItem(it Item, track bool) error {
	target := strings.TrimSpace(expandEnv(it.Target))
	args := expandEnv(it.Args)
	dir := strings.TrimSpace(expandEnv(it.WorkDir))
	var proc windows.Handle
	var err error

	// Modo de pantalla asociado (p. ej. «Modo TV» antes de un juego).
	if track && it.DisplayMode != "" {
		if m, ok := FindMode(it.DisplayMode); ok && GetConfig().LastMode != m.ID {
			if e := ApplyMode(m); e != nil {
				notifyUser("Error al aplicar "+m.Name, e.Error(), true)
			} else {
				giveFeedback(m.Name, m.Color, "")
			}
		}
	}

	// Lo que se abra tiene que quedar por encima de Lanzadera.
	releaseTopmost()

	switch it.Kind {
	case "steam":
		target = fmt.Sprintf("steam://rungameid/%d", it.SteamAppID)
		err = shellOpen(target, "")
	case "url":
		if !strings.Contains(target, "://") {
			target = "https://" + target
		}
		err = openWeb(target, it.OpenMode)
	case "exe", "lnk":
		target = strings.Trim(target, `"`)
		if _, e := os.Stat(target); e != nil {
			return fmt.Errorf("no se encuentra el archivo:\n%s", target)
		}
		if dir == "" && it.Kind == "exe" {
			dir = filepath.Dir(target)
		}
		proc, err = shellExec(target, args, dir)
	default: // uri, epic y cualquier otra cosa que Windows sepa abrir
		proc, err = shellExec(target, args, dir)
	}
	if err != nil {
		if proc != 0 {
			windows.CloseHandle(proc)
		}
		return err
	}

	if track && it.ID != "" {
		updated, _ := updateItem(it.ID, func(i *Item) {
			i.LastPlayed = time.Now().Unix()
			i.PlayCount++
		})
		emit("__onItemUpdated", updated)
	}
	s := GetSettings()
	restore := it.Section == "games" && track && s.RestoreAfterGame
	if track && it.Section == "games" && it.ID != "" && trackLaunched(it, restore) {
		if proc != 0 {
			windows.CloseHandle(proc)
		}
	} else if proc != 0 {
		go watchProcess(it.ID, proc, restore)
	}
	if s.MinimizeOnLaunch && track {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			minimizeMainWindow()
		}()
	}
	return nil
}

// watchProcess es el plan B de trackGame, para lo que no está en una carpeta
// propia: suma el tiempo y, al cerrarse, vuelve a mostrar Lanzadera. Si el proceso se cierra enseguida (era un lanzador intermedio) no
// se hace nada.
func watchProcess(id string, h windows.Handle, restore bool) {
	defer windows.CloseHandle(h)
	start := time.Now()
	windows.WaitForSingleObject(h, windows.INFINITE)
	d := time.Since(start)
	if d < 20*time.Second {
		return
	}
	if id != "" {
		addPlay(id, start.Unix(), int64(d.Seconds()))
	}
	if restore && !isForeground() {
		win.ProcPostMessageW.Call(mainHwnd, wmShow, 0, 0)
	}
}

// edgePath localiza Microsoft Edge para abrir webs en modo aplicación.
func edgePath() string {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE); err == nil {
			v, _, _ := k.GetStringValue("")
			k.Close()
			if v != "" {
				if _, err := os.Stat(v); err == nil {
					return v
				}
			}
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		p := filepath.Join(os.Getenv(env), "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// openWeb abre una web en el navegador predeterminado o en una ventana de Edge
// sin barras (modo aplicación), opcionalmente a pantalla completa.
func openWeb(url, mode string) error {
	if mode == "app" || mode == "fullscreen" {
		if edge := edgePath(); edge != "" {
			args := []string{"--app=" + url, "--no-first-run"}
			if mode == "fullscreen" {
				args = append(args, "--start-fullscreen")
			} else {
				args = append(args, "--start-maximized")
			}
			cmd := exec.Command(edge, args...)
			if err := cmd.Start(); err == nil {
				go cmd.Wait()
				return nil
			}
		}
	}
	return shellOpen(url, "")
}

// OpenLocation muestra el archivo del juego en el Explorador.
func OpenLocation(id string) error {
	it, ok := FindItem(id)
	if !ok {
		return errors.New("ese elemento ya no existe")
	}
	t := strings.Trim(strings.TrimSpace(expandEnv(it.Target)), `"`)
	switch it.Kind {
	case "exe", "lnk":
		if _, err := os.Stat(t); err != nil {
			return fmt.Errorf("no se encuentra:\n%s", t)
		}
		return exec.Command(filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), "/select,", t).Start()
	case "steam":
		return shellOpen(fmt.Sprintf("steam://nav/games/details/%d", it.SteamAppID), "")
	}
	return errors.New("este elemento no tiene una carpeta en el equipo")
}

// Power apaga, reinicia, suspende o bloquea el equipo.
func Power(action string) error {
	sys := filepath.Join(os.Getenv("WINDIR"), "System32")
	run := func(exe string, args ...string) error {
		cmd := exec.Command(filepath.Join(sys, exe), args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		return cmd.Start()
	}
	switch action {
	case "shutdown":
		return run("shutdown.exe", "/s", "/t", "0")
	case "restart":
		return run("shutdown.exe", "/r", "/t", "0")
	case "signout":
		return run("shutdown.exe", "/l")
	case "lock":
		r, _, e := win.User32.NewProc("LockWorkStation").Call()
		if r == 0 {
			return e
		}
		return nil
	case "sleep":
		go func() {
			time.Sleep(400 * time.Millisecond)
			windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState").Call(0, 0, 0)
		}()
		return nil
	}
	return errors.New("acción desconocida")
}
