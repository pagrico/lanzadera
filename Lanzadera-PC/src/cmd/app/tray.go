//go:build windows

package main

import (
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

type notifyIconData struct {
	Size            uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	TimeoutVersion  uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     uintptr
}

const (
	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifInfo    = 0x10
	niifError  = 0x3
	niifUser   = 0x4
	niifLarge  = 0x20
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifShowTip = 0x80

	mfString    = 0x0
	mfSeparator = 0x800
	mfChecked   = 0x8
	tpmRightBtn = 0x2
	tpmBottom   = 0x20

	cmdOpen       = 1
	cmdFullscreen = 2
	cmdQuit       = 3
	cmdDataDir    = 4
	cmdNext       = 5
	cmdUndo       = 6
	cmdSelector   = 7
	cmdIdentify   = 8
	cmdModes      = 9
	cmdPadMouse   = 10
	cmdMobile     = 11
	cmdMobileOn   = 12
	cmdMobileOff  = 13
	cmdQuick      = cmdSelector
	cmdModeBase   = 100
)

var (
	procShellNotifyIconW   = win.Shell32.NewProc("Shell_NotifyIconW")
	procCreatePopupMenu    = win.User32.NewProc("CreatePopupMenu")
	procAppendMenuW        = win.User32.NewProc("AppendMenuW")
	procTrackPopupMenu     = win.User32.NewProc("TrackPopupMenu")
	procDestroyMenu        = win.User32.NewProc("DestroyMenu")
	procGetCursorPos       = win.User32.NewProc("GetCursorPos")
	procSetMenuDefaultItem = win.User32.NewProc("SetMenuDefaultItem")
	trayAdded              bool
	menuModes              []string
)

func trayTipText() string {
	t := AppName
	if isPortable() {
		t += " (portable)"
	}
	c := GetConfig()
	for _, m := range c.Modes {
		if m.ID == c.LastMode {
			return t + "\n" + m.Name
		}
	}
	return t
}

func setTip(n *notifyIconData, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(n.Tip) {
		u = append(u[:len(n.Tip)-1], 0)
	}
	copy(n.Tip[:], u)
}

func updateTrayTip() {
	if !trayAdded {
		return
	}
	n := baseNID()
	n.Flags = nifTip | nifShowTip
	setTip(&n, trayTipText())
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&n)))
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// notifyUser muestra una notificación de Windows junto al reloj.
func notifyUser(title, text string, isError bool) {
	n := baseNID()
	n.Flags = nifInfo
	t, _ := windows.UTF16FromString(truncate(title, 63))
	copy(n.InfoTitle[:], t)
	i, _ := windows.UTF16FromString(truncate(text, 255))
	copy(n.Info[:], i)
	if isError {
		n.InfoFlags = niifError
	} else {
		n.InfoFlags = niifUser | niifLarge
		n.BalloonIcon = win.AppIcon(64)
	}
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&n)))
}

func baseNID() notifyIconData {
	var n notifyIconData
	n.Size = uint32(unsafe.Sizeof(n))
	n.Hwnd = mainHwnd
	n.ID = 1
	return n
}

func addTrayIcon() {
	sz, _, _ := win.ProcGetSystemMetrics.Call(win.SM_CXSMICON)
	n := baseNID()
	n.Flags = nifMessage | nifIcon | nifTip | nifShowTip
	n.CallbackMessage = wmTray
	n.Icon = win.AppIcon(int(sz))
	setTip(&n, trayTipText())
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&n)))
	trayAdded = true
}

func removeTrayIcon() {
	if !trayAdded {
		return
	}
	n := baseNID()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&n)))
	trayAdded = false
}

func showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	defer procDestroyMenu.Call(menu)
	procAppendMenuW.Call(menu, mfString, cmdOpen, win.StrP("Abrir Lanzadera"))
	fs := uintptr(mfString)
	if isFullscreen() {
		fs |= mfChecked
	}
	procAppendMenuW.Call(menu, fs, cmdFullscreen, win.StrP("Pantalla completa (modo TV)"))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	c := GetConfig()
	menuModes = menuModes[:0]
	for i, m := range c.Modes {
		f := uintptr(mfString)
		if m.ID == c.LastMode {
			f |= mfChecked
		}
		label := m.Name
		if m.Hotkey != "" {
			label += "\t" + m.Hotkey
		}
		procAppendMenuW.Call(menu, f, uintptr(cmdModeBase+i), win.StrP(label))
		menuModes = append(menuModes, m.ID)
	}
	if len(c.Modes) > 0 {
		procAppendMenuW.Call(menu, mfSeparator, 0, 0)
		procAppendMenuW.Call(menu, mfString, cmdNext, win.StrP("Siguiente modo"))
		procAppendMenuW.Call(menu, mfString, cmdUndo, win.StrP("Deshacer último cambio"))
	}
	pmf := uintptr(mfString)
	if padMouseOn.Load() {
		pmf |= mfChecked
	}
	if len(c.Modes) > 0 {
		procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	}
	procAppendMenuW.Call(menu, mfString, cmdQuick, win.StrP("Menú rápido"))
	procAppendMenuW.Call(menu, pmf, cmdPadMouse, win.StrP("Ratón con el mando"))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, cmdMobile, win.StrP("Conectar un móvil…"))
	rmf := uintptr(mfString)
	if remoteEnabled() {
		rmf |= mfChecked
	}
	procAppendMenuW.Call(menu, rmf, cmdMobileOn, win.StrP("Control desde el móvil"))
	if remoteDeviceCount() > 0 {
		procAppendMenuW.Call(menu, mfString, cmdMobileOff, win.StrP("Olvidar los móviles emparejados"))
	}
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, cmdIdentify, win.StrP("Identificar pantallas"))
	procAppendMenuW.Call(menu, mfString, cmdModes, win.StrP("Configurar modos de pantalla…"))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, cmdDataDir, win.StrP("Abrir carpeta de datos"))
	procAppendMenuW.Call(menu, mfString, cmdQuit, win.StrP("Salir"))
	procSetMenuDefaultItem.Call(menu, cmdOpen, 0)
	var pt win.Point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	win.ProcSetForegroundWindow.Call(mainHwnd)
	procTrackPopupMenu.Call(menu, tpmRightBtn|tpmBottom, uintptr(pt.X), uintptr(pt.Y), 0, mainHwnd, 0)
	win.ProcPostMessageW.Call(mainHwnd, 0, 0, 0)
}

func onMenuCommand(id int) {
	switch id {
	case cmdOpen:
		showMainWindow(false)
	case cmdFullscreen:
		if mainWindow() == 0 {
			showMainWindow(true)
		} else {
			toggleFullscreen()
			bringToFront(mainWindow())
		}
	case cmdDataDir:
		shellOpen(dataDir(), "")
	case cmdQuit:
		quitApp()
	case cmdNext:
		go cycleMode(srcTray)
	case cmdUndo:
		go undoLast()
	case cmdSelector:
		handleSelectorToggle()
	case cmdPadMouse:
		setPadMouse(!padMouseOn.Load(), true)
	case cmdIdentify:
		showIdentify()
	case cmdMobile:
		go showPairingDialog()
	case cmdMobileOn:
		on := !remoteEnabled()
		if err := setRemoteEnabled(on); err != nil {
			notifyUser("Control desde el móvil", "No se pudo activar: "+err.Error(), true)
		} else if on {
			showOSD("Control desde el móvil: activado", "#22c55e", "Empareja el móvil con «Conectar un móvil…»")
		} else {
			showOSD("Control desde el móvil: desactivado", "#64748b", "")
		}
	case cmdMobileOff:
		forgetRemoteDevices()
	case cmdModes:
		setPendingPage("displays")
		showMainWindow(false)
		emit("__goPage", "displays")
	default:
		if id >= cmdModeBase && id-cmdModeBase < len(menuModes) {
			go applyModeByKey(menuModes[id-cmdModeBase], srcTray)
		}
	}
}
