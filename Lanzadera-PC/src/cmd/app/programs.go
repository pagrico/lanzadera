//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// Cerrar programas al activar un modo o al salir de él.

var (
	procEnumWindows = win.User32.NewProc("EnumWindows")

	// Nunca se cierran (el sistema o esta misma aplicación).
	protectedProcs = map[string]bool{
		"explorer.exe": true, "lanzadera.exe": true, "configuradorpantallas.exe": true, "dwm.exe": true, "csrss.exe": true,
		"winlogon.exe": true, "lsass.exe": true, "services.exe": true, "svchost.exe": true,
		"system": true, "smss.exe": true, "wininit.exe": true, "fontdrvhost.exe": true,
	}
)

func isSteamBigPicture(path string) bool {
	p := strings.ToLower(strings.TrimSpace(path))
	return strings.HasPrefix(p, "steam://") && strings.Contains(p, "bigpicture")
}

// itemProcesses deduce qué procesos corresponden a un elemento.
func itemProcesses(it LaunchItem) []string {
	if strings.TrimSpace(it.ProcessName) != "" {
		return splitNames(it.ProcessName)
	}
	p := strings.Trim(strings.TrimSpace(expandEnv(it.Path)), `"`)
	if p == "" || strings.Contains(p, "://") {
		return nil
	}
	switch strings.ToLower(filepath.Ext(p)) {
	case ".exe":
		return []string{strings.ToLower(filepath.Base(p))}
	case ".lnk":
		var target string
		withCOM(func() error { target = win.ShortcutTarget(p); return nil })
		if strings.EqualFold(filepath.Ext(target), ".exe") {
			return []string{strings.ToLower(filepath.Base(target))}
		}
	case "":
		// Solo un nombre, p. ej. "kodi"
		if !strings.ContainsAny(p, `\/`) {
			return splitNames(p)
		}
	}
	return nil
}

// closeItem cierra lo que representa un elemento (programa o Big Picture).
func closeItem(it LaunchItem) {
	if isSteamBigPicture(it.Path) {
		win.ShellOpen("steam://close/bigpicture", "")
		return
	}
	names := itemProcesses(it)
	if len(names) == 0 {
		return
	}
	go closeProcesses(names)
}

// exitItems cierra, al salir de prev, lo que tenía marcado «cerrar al salir»,
// salvo que el modo nuevo también lo abra.
func exitItems(prev, next Mode) {
	opensNext := map[string]bool{}
	for _, it := range next.Launch {
		if it.Action != "close" {
			opensNext[strings.ToLower(strings.TrimSpace(it.Path))] = true
		}
	}
	for _, it := range prev.Launch {
		if it.Action == "close" || !it.CloseOnExit || strings.TrimSpace(it.Path) == "" {
			continue
		}
		if opensNext[strings.ToLower(strings.TrimSpace(it.Path))] {
			continue
		}
		closeItem(it)
	}
}

// Una sola función de retorno para EnumWindows (Windows limita cuántas se crean).
var (
	enumMu       sync.Mutex
	enumPIDs     map[uint32]bool
	enumCallback = syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if enumPIDs[pid] {
			if v, _, _ := procIsWindowVisible.Call(hwnd); v != 0 {
				win.ProcPostMessageW.Call(hwnd, win.WM_CLOSE, 0, 0)
			}
		}
		return 1
	})
)

// closeProcesses pide a los programas que se cierren (como pulsar la X) y, si
// siguen abiertos a los 6 segundos, los termina.
func closeProcesses(names []string) {
	want := map[string]bool{}
	for _, n := range names {
		if !protectedProcs[n] {
			want[n] = true
		}
	}
	if len(want) == 0 {
		return
	}
	pids := findPIDs(want)
	if len(pids) == 0 {
		return
	}
	enumMu.Lock()
	enumPIDs = pids
	procEnumWindows.Call(enumCallback, 0)
	enumPIDs = nil
	enumMu.Unlock()

	for i := 0; i < 12; i++ {
		time.Sleep(500 * time.Millisecond)
		if len(findPIDs(want)) == 0 {
			return
		}
	}
	for pid := range findPIDs(want) {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			continue
		}
		windows.TerminateProcess(h, 0)
		windows.CloseHandle(h)
	}
}

func findPIDs(names map[string]bool) map[uint32]bool {
	out := map[uint32]bool{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	self := uint32(windows.GetCurrentProcessId())
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID != self && names[strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))] {
			out[e.ProcessID] = true
		}
	}
	return out
}
