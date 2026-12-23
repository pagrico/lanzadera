//go:build windows

package main

import (
	"math"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"lanzadera/internal/win"
)

// ---------------------------------------------------------------------------
// Aviso en pantalla (OSD) al cambiar de modo

const (
	osdClass = "Lanzadera.OSD"
	lwaAlpha = 0x2
)

var (
	procSetLayeredWindowAttributes = win.User32.NewProc("SetLayeredWindowAttributes")
	procMonitorFromPoint           = win.User32.NewProc("MonitorFromPoint")
	procEllipse                    = win.Gdi32.NewProc("Ellipse")
	procCreatePen                  = win.Gdi32.NewProc("CreatePen")

	feedbackOnce sync.Once
	osdMu        sync.Mutex
	osdTitle     string
	osdSub       string
	osdColor     uintptr
	osdHwnd      uintptr
	fontOSD      uintptr
	fontOSDSmall uintptr
	osdBrush     uintptr
)

// primaryWorkArea devuelve el área de trabajo de la pantalla principal.
func primaryWorkArea() win.Rect {
	h, _, _ := procMonitorFromPoint.Call(0, 1 /*MONITOR_DEFAULTTOPRIMARY*/)
	var mi monitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&mi)))
	return mi.Work
}

func roundCorners(hwnd uintptr) {
	if procDwmSetWindowAttribute.Find() != nil {
		return
	}
	pref := uint32(2) // DWMWCP_ROUND
	procDwmSetWindowAttribute.Call(hwnd, 33 /*DWMWA_WINDOW_CORNER_PREFERENCE*/, uintptr(unsafe.Pointer(&pref)), 4)
}

func parseColor(hex string) uintptr {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return win.RGB(79, 140, 255)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return win.RGB(79, 140, 255)
	}
	return win.RGB(byte(v>>16), byte(v>>8), byte(v))
}

func initFeedback() {
	feedbackOnce.Do(func() {
		win.RegisterClass(osdClass, osdProc, 0, 0)
		fontOSD = win.Font(17, win.FW_SEMIBOLD)
		fontOSDSmall = win.Font(10, win.FW_NORMAL)
		osdBrush, _, _ = win.ProcCreateSolidBrush.Call(win.RGB(24, 28, 36))
	})
}

// showOSD se puede llamar desde cualquier goroutine.
func showOSD(title, color, sub string) {
	osdMu.Lock()
	osdTitle, osdSub, osdColor = title, sub, parseColor(color)
	osdMu.Unlock()
	win.ProcPostMessageW.Call(mainHwnd, wmOSD, 0, 0)
}

// showOSDNow crea la ventana; se ejecuta en el hilo principal.
// osdDuration: más tiempo si el aviso es largo.
func osdDuration() uintptr {
	osdMu.Lock()
	defer osdMu.Unlock()
	if len([]rune(osdSub)) > 60 {
		return 4500
	}
	return 1700
}

func showOSDNow() {
	initFeedback()
	if osdHwnd != 0 {
		win.ProcDestroyWindow.Call(osdHwnd)
		osdHwnd = 0
	}
	osdMu.Lock()
	tl, sl := len([]rune(osdTitle)), len([]rune(osdSub))
	osdMu.Unlock()
	need := math.Max(float64(tl)*10.5, float64(sl)*6.4) + 90
	w, h := win.Scale(int(math.Min(math.Max(need, 380), 760))), win.Scale(84)
	wa := primaryWorkArea()
	x := int(wa.Left) + (int(wa.Right-wa.Left)-w)/2
	y := int(wa.Bottom) - h - win.Scale(72)
	hwnd := win.CreateWindow(win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE|win.WS_EX_LAYERED|0x20, /*TRANSPARENT*/
		osdClass, "", win.WS_POPUP, x, y, w, h, 0, 0)
	if hwnd == 0 {
		return
	}
	procSetLayeredWindowAttributes.Call(hwnd, 0, 240, lwaAlpha)
	roundCorners(hwnd)
	win.ProcShowWindow.Call(hwnd, win.SW_SHOWNOACTIVATE)
	keepTopmost(hwnd)
	win.ProcUpdateWindow.Call(hwnd)
	win.ProcSetTimer.Call(hwnd, 1, osdDuration(), 0)
	osdHwnd = hwnd
}

func osdProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		osdMu.Lock()
		title, sub, color := osdTitle, osdSub, osdColor
		osdMu.Unlock()
		var ps win.PaintStruct
		hdc, _, _ := win.ProcBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc win.Rect
		win.ProcGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		win.ProcFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), osdBrush)
		// Punto de color del modo
		br, _, _ := win.ProcCreateSolidBrush.Call(color)
		pen, _, _ := procCreatePen.Call(0, 1, color)
		oldB, _, _ := win.ProcSelectObject.Call(hdc, br)
		oldP, _, _ := win.ProcSelectObject.Call(hdc, pen)
		d := int32(win.Scale(18))
		cx, cy := int32(win.Scale(30)), (rc.Bottom-rc.Top)/2
		procEllipse.Call(hdc, uintptr(cx-d/2), uintptr(cy-d/2), uintptr(cx+d/2), uintptr(cy+d/2))
		win.ProcSelectObject.Call(hdc, oldB)
		win.ProcSelectObject.Call(hdc, oldP)
		win.ProcDeleteObject.Call(br)
		win.ProcDeleteObject.Call(pen)

		win.ProcSetBkMode.Call(hdc, win.TRANSPARENT)
		txt := rc
		txt.Left = int32(win.Scale(54))
		txt.Right -= int32(win.Scale(16))
		if sub == "" {
			sub = "Modo activado"
		}
		top := txt
		top.Bottom = cy + int32(win.Scale(4))
		win.ProcSelectObject.Call(hdc, fontOSD)
		win.ProcSetTextColor.Call(hdc, win.RGB(255, 255, 255))
		win.ProcDrawTextW.Call(hdc, win.StrP(title), ^uintptr(0), uintptr(unsafe.Pointer(&top)), 0x8 /*DT_BOTTOM*/ |win.DT_SINGLELINE|0x8000 /*DT_END_ELLIPSIS*/)
		bot := txt
		bot.Top = cy + int32(win.Scale(6))
		win.ProcSelectObject.Call(hdc, fontOSDSmall)
		win.ProcSetTextColor.Call(hdc, win.RGB(160, 170, 186))
		win.ProcDrawTextW.Call(hdc, win.StrP(sub), ^uintptr(0), uintptr(unsafe.Pointer(&bot)), win.DT_SINGLELINE|0x8000)
		win.ProcEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case win.WM_TIMER:
		win.ProcKillTimer.Call(hwnd, 1)
		win.ProcDestroyWindow.Call(hwnd)
		if osdHwnd == hwnd {
			osdHwnd = 0
		}
		return 0
	}
	return win.DefProc(hwnd, msg, wp, lp)
}
