//go:build windows

// Package win reúne las llamadas a la API de Windows que comparten la
// aplicación y el instalador.
package win

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	User32   = windows.NewLazySystemDLL("user32.dll")
	Kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	Ole32    = windows.NewLazySystemDLL("ole32.dll")
	Shell32  = windows.NewLazySystemDLL("shell32.dll")
	Gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	Comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	Dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")

	procCoCreateInstance  = Ole32.NewProc("CoCreateInstance")
	procCoInitializeEx    = Ole32.NewProc("CoInitializeEx")
	procMessageBoxW       = User32.NewProc("MessageBoxW")
	procSetDpiAwarenessCx = User32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAw   = User32.NewProc("SetProcessDPIAware")
	procGetDpiForSystem   = User32.NewProc("GetDpiForSystem")
	procGetModuleHandleW  = Kernel32.NewProc("GetModuleHandleW")
)

const (
	COINIT_APARTMENTTHREADED = 0x2
	COINIT_MULTITHREADED     = 0x0
	CLSCTX_ALL               = 0x17
)

// Str convierte una cadena Go en un puntero UTF-16 terminado en cero.
func Str(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// StrP devuelve el puntero como uintptr para pasarlo a syscall.
func StrP(s string) uintptr { return uintptr(unsafe.Pointer(Str(s))) }

// GoStr lee una cadena UTF-16 terminada en cero.
func GoStr(p uintptr) string {
	if p == 0 {
		return ""
	}
	return windows.UTF16PtrToString((*uint16)(unsafe.Pointer(p)))
}

// MustGUID convierte un GUID textual.
func MustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

// CoInit inicializa COM en el hilo actual (ignora S_FALSE / RPC_E_CHANGED_MODE).
func CoInit(mode uintptr) {
	procCoInitializeEx.Call(0, mode)
}

// CoCreate crea un objeto COM y devuelve el puntero a la interfaz pedida.
func CoCreate(clsid, iid *windows.GUID) (uintptr, error) {
	var obj uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsid)), 0, CLSCTX_ALL,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 {
		return 0, fmt.Errorf("CoCreateInstance: 0x%08X", uint32(hr))
	}
	return obj, nil
}

// ComCall invoca el método número idx de la vtable del objeto COM obj.
func ComCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	all := append([]uintptr{obj}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// Release libera un objeto COM.
func Release(obj uintptr) {
	if obj != 0 {
		ComCall(obj, 2)
	}
}

// HRErr convierte un HRESULT en error.
func HRErr(what string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s: 0x%08X", what, uint32(hr))
	}
	return nil
}

const (
	MB_OK              = 0x0
	MB_OKCANCEL        = 0x1
	MB_YESNO           = 0x4
	MB_ICONERROR       = 0x10
	MB_ICONQUESTION    = 0x20
	MB_ICONWARNING     = 0x30
	MB_ICONINFORMATION = 0x40
	MB_SETFOREGROUND   = 0x10000
	MB_TOPMOST         = 0x40000
	IDOK               = 1
	IDYES              = 6
)

// MsgBox muestra un cuadro de mensaje.
func MsgBox(hwnd uintptr, title, text string, flags uintptr) int {
	r, _, _ := procMessageBoxW.Call(hwnd, StrP(text), StrP(title), flags|MB_SETFOREGROUND)
	return int(r)
}

// EnableDPIAwareness hace que el proceso trabaje en píxeles reales.
func EnableDPIAwareness() {
	if procSetDpiAwarenessCx.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
		r, _, _ := procSetDpiAwarenessCx.Call(^uintptr(3))
		if r != 0 {
			return
		}
	}
	if procSetProcessDPIAw.Find() == nil {
		procSetProcessDPIAw.Call()
	}
}

// SystemDPI devuelve el DPI del sistema (96 = 100 %).
func SystemDPI() int {
	if procGetDpiForSystem.Find() == nil {
		r, _, _ := procGetDpiForSystem.Call()
		if r != 0 {
			return int(r)
		}
	}
	return 96
}

// Scale ajusta un valor en píxeles lógicos (96 DPI) al DPI del sistema.
func Scale(v int) int { return v * SystemDPI() / 96 }

// ModuleHandle devuelve el HINSTANCE del ejecutable.
func ModuleHandle() uintptr {
	h, _, _ := procGetModuleHandleW.Call(0)
	return h
}

// ---------------------------------------------------------------------------
// Accesos directos (.lnk) mediante IShellLinkW

var (
	clsidShellLink   = MustGUID("{00021401-0000-0000-C000-000000000046}")
	iidIShellLinkW   = MustGUID("{000214F9-0000-0000-C000-000000000046}")
	iidIPersistFile  = MustGUID("{0000010B-0000-0000-C000-000000000046}")
	ErrNoShellObject = errors.New("no se pudo crear el objeto ShellLink")
)

// Shortcut describe un acceso directo.
type Shortcut struct {
	Path        string // ruta del .lnk a crear
	Target      string
	Args        string
	WorkDir     string
	Description string
	IconPath    string
	IconIndex   int
}

// CreateShortcut crea o sobrescribe un acceso directo. COM debe estar
// inicializado en el hilo que llama.
func CreateShortcut(s Shortcut) error {
	link, err := CoCreate(&clsidShellLink, &iidIShellLinkW)
	if err != nil {
		return err
	}
	defer Release(link)
	ComCall(link, 20, StrP(s.Target)) // SetPath
	if s.Args != "" {
		ComCall(link, 11, StrP(s.Args)) // SetArguments
	}
	if s.WorkDir != "" {
		ComCall(link, 9, StrP(s.WorkDir)) // SetWorkingDirectory
	}
	if s.Description != "" {
		ComCall(link, 7, StrP(s.Description)) // SetDescription
	}
	if s.IconPath != "" {
		ComCall(link, 17, StrP(s.IconPath), uintptr(s.IconIndex)) // SetIconLocation
	}
	var pf uintptr
	hr := ComCall(link, 0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&pf)))
	if err := HRErr("QueryInterface(IPersistFile)", hr); err != nil {
		return err
	}
	defer Release(pf)
	hr = ComCall(pf, 6, StrP(s.Path), 1) // Save
	return HRErr("IPersistFile.Save", hr)
}

// KnownFolder devuelve rutas como el Escritorio o el menú Inicio.
func KnownFolder(id *windows.KNOWNFOLDERID) string {
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return ""
	}
	return p
}

// ShellOpen abre un archivo, carpeta o URL con la aplicación asociada.
func ShellOpen(target, args string) error {
	var a *uint16
	if args != "" {
		a = Str(args)
	}
	return windows.ShellExecute(0, Str("open"), Str(target), a, nil, windows.SW_SHOWNORMAL)
}
