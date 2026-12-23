//go:build windows

package main

import (
	"fmt"
	"sync"
	"unsafe"

	"lanzadera/internal/win"
)

const identifyClass = "Lanzadera.Identificar"

var (
	identifyOnce       sync.Once
	identifyLabels     = map[uintptr][2]string{}
	identifyWnds       []uintptr
	fontBig, fontSmall uintptr
	bgBrush            uintptr
)

// MonitorNumber devuelve el número (1..N) que la interfaz y la identificación
// muestran para cada pantalla.
func monitorNumbers(mons []Monitor) map[string]int {
	out := map[string]int{}
	for i, m := range mons {
		out[m.ID] = i + 1
	}
	return out
}

func identifyProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PaintStruct
		hdc, _, _ := win.ProcBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc win.Rect
		win.ProcGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		win.ProcFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), bgBrush)
		win.ProcSetBkMode.Call(hdc, win.TRANSPARENT)
		win.ProcSetTextColor.Call(hdc, win.RGB(255, 255, 255))
		lbl := identifyLabels[hwnd]
		top := rc
		top.Bottom = rc.Top + (rc.Bottom-rc.Top)*68/100
		win.ProcSelectObject.Call(hdc, fontBig)
		win.ProcDrawTextW.Call(hdc, win.StrP(lbl[0]), ^uintptr(0), uintptr(unsafe.Pointer(&top)), win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
		bot := rc
		bot.Top = top.Bottom
		bot.Left += 10
		bot.Right -= 10
		win.ProcSelectObject.Call(hdc, fontSmall)
		win.ProcSetTextColor.Call(hdc, win.RGB(200, 214, 255))
		win.ProcDrawTextW.Call(hdc, win.StrP(lbl[1]), ^uintptr(0), uintptr(unsafe.Pointer(&bot)), win.DT_CENTER|win.DT_WORDBREAK)
		win.ProcEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case win.WM_TIMER:
		win.ProcKillTimer.Call(hwnd, 1)
		win.ProcDestroyWindow.Call(hwnd)
		return 0
	case win.WM_DESTROY:
		delete(identifyLabels, hwnd)
		return 0
	}
	return win.DefProc(hwnd, msg, wp, lp)
}

// showIdentify muestra durante 3 s el número de cada pantalla encendida.
// Debe ejecutarse en el hilo principal.
func showIdentify() {
	identifyOnce.Do(func() {
		win.RegisterClass(identifyClass, identifyProc, 0, 0)
		fontBig = win.Font(96, win.FW_BOLD)
		fontSmall = win.Font(14, win.FW_NORMAL)
		bgBrush, _, _ = win.ProcCreateSolidBrush.Call(win.RGB(28, 36, 64))
	})
	for _, h := range identifyWnds {
		if r, _, _ := win.ProcIsWindow.Call(h); r != 0 {
			win.ProcDestroyWindow.Call(h)
		}
	}
	identifyWnds = nil

	mons, err := GetMonitors()
	if err != nil {
		return
	}
	nums := monitorNumbers(mons)
	w, h := win.Scale(300), win.Scale(240)
	for _, m := range mons {
		if !m.Active {
			continue
		}
		mw, mh := m.W, m.H
		if m.Orientation == 1 || m.Orientation == 3 {
			mw, mh = mh, mw
		}
		x := m.X + win.Scale(40)
		y := m.Y + mh - h - win.Scale(80)
		_ = mw
		hwnd := win.CreateWindow(win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE,
			identifyClass, "", win.WS_POPUP, x, y, w, h, 0, 0)
		if hwnd == 0 {
			continue
		}
		identifyLabels[hwnd] = [2]string{fmt.Sprint(nums[m.ID]), fmt.Sprintf("%s\n%s · %d×%d", m.Name, m.Connector, m.W, m.H)}
		win.ProcShowWindow.Call(hwnd, win.SW_SHOWNOACTIVATE)
		win.ProcUpdateWindow.Call(hwnd)
		win.ProcSetTimer.Call(hwnd, 1, 3000, 0)
		identifyWnds = append(identifyWnds, hwnd)
	}
}
