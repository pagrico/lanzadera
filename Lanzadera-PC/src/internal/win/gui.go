//go:build windows

package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ProcRegisterClassExW     = User32.NewProc("RegisterClassExW")
	ProcCreateWindowExW      = User32.NewProc("CreateWindowExW")
	ProcDefWindowProcW       = User32.NewProc("DefWindowProcW")
	ProcDestroyWindow        = User32.NewProc("DestroyWindow")
	ProcGetMessageW          = User32.NewProc("GetMessageW")
	ProcTranslateMessage     = User32.NewProc("TranslateMessage")
	ProcDispatchMessageW     = User32.NewProc("DispatchMessageW")
	ProcIsDialogMessageW     = User32.NewProc("IsDialogMessageW")
	ProcPostMessageW         = User32.NewProc("PostMessageW")
	ProcSendMessageW         = User32.NewProc("SendMessageW")
	ProcPostQuitMessage      = User32.NewProc("PostQuitMessage")
	ProcShowWindow           = User32.NewProc("ShowWindow")
	ProcUpdateWindow         = User32.NewProc("UpdateWindow")
	ProcSetForegroundWindow  = User32.NewProc("SetForegroundWindow")
	ProcFindWindowW          = User32.NewProc("FindWindowW")
	ProcLoadCursorW          = User32.NewProc("LoadCursorW")
	ProcLoadImageW           = User32.NewProc("LoadImageW")
	ProcGetSystemMetrics     = User32.NewProc("GetSystemMetrics")
	ProcSetWindowTextW       = User32.NewProc("SetWindowTextW")
	ProcGetWindowTextW       = User32.NewProc("GetWindowTextW")
	ProcGetWindowTextLengthW = User32.NewProc("GetWindowTextLengthW")
	ProcEnableWindow         = User32.NewProc("EnableWindow")
	ProcGetDlgItem           = User32.NewProc("GetDlgItem")
	ProcRegisterWindowMsgW   = User32.NewProc("RegisterWindowMessageW")
	ProcSetTimer             = User32.NewProc("SetTimer")
	ProcKillTimer            = User32.NewProc("KillTimer")
	ProcBeginPaint           = User32.NewProc("BeginPaint")
	ProcEndPaint             = User32.NewProc("EndPaint")
	ProcFillRect             = User32.NewProc("FillRect")
	ProcDrawTextW            = User32.NewProc("DrawTextW")
	ProcGetClientRect        = User32.NewProc("GetClientRect")
	ProcInvalidateRect       = User32.NewProc("InvalidateRect")
	ProcIsWindow             = User32.NewProc("IsWindow")
	ProcCreateFontW          = Gdi32.NewProc("CreateFontW")
	ProcSelectObject         = Gdi32.NewProc("SelectObject")
	ProcSetTextColor         = Gdi32.NewProc("SetTextColor")
	ProcSetBkMode            = Gdi32.NewProc("SetBkMode")
	ProcSetBkColor           = Gdi32.NewProc("SetBkColor")
	ProcCreateSolidBrush     = Gdi32.NewProc("CreateSolidBrush")
	ProcDeleteObject         = Gdi32.NewProc("DeleteObject")
	ProcGetStockObject       = Gdi32.NewProc("GetStockObject")
	ProcInitCommonControlsEx = Comctl32.NewProc("InitCommonControlsEx")
)

const (
	WS_OVERLAPPED     = 0x00000000
	WS_POPUP          = 0x80000000
	WS_CHILD          = 0x40000000
	WS_VISIBLE        = 0x10000000
	WS_CAPTION        = 0x00C00000
	WS_SYSMENU        = 0x00080000
	WS_MINIMIZEBOX    = 0x00020000
	WS_TABSTOP        = 0x00010000
	WS_BORDER         = 0x00800000
	WS_DISABLED       = 0x08000000
	WS_EX_TOPMOST     = 0x00000008
	WS_EX_TOOLWINDOW  = 0x00000080
	WS_EX_CLIENTEDGE  = 0x00000200
	WS_EX_NOACTIVATE  = 0x08000000
	WS_EX_LAYERED     = 0x00080000
	ES_AUTOHSCROLL    = 0x0080
	BS_PUSHBUTTON     = 0x0
	BS_DEFPUSHBUTTON  = 0x1
	BS_AUTOCHECKBOX   = 0x3
	BM_GETCHECK       = 0x00F0
	BM_SETCHECK       = 0x00F1
	SS_LEFT           = 0x0
	SW_HIDE           = 0
	SW_SHOWNORMAL     = 1
	SW_SHOW           = 5
	SW_SHOWNOACTIVATE = 4
	SW_RESTORE        = 9
	WM_CREATE         = 0x0001
	WM_DESTROY        = 0x0002
	WM_PAINT          = 0x000F
	WM_CLOSE          = 0x0010
	WM_QUIT           = 0x0012
	WM_SETFONT        = 0x0030
	WM_COPYDATA       = 0x004A
	WM_COMMAND        = 0x0111
	WM_TIMER          = 0x0113
	WM_CTLCOLORSTATIC = 0x0138
	WM_CTLCOLORBTN    = 0x0135
	WM_HOTKEY         = 0x0312
	WM_APP            = 0x8000
	WM_LBUTTONUP      = 0x0202
	WM_LBUTTONDBLCLK  = 0x0203
	WM_RBUTTONUP      = 0x0205
	WM_CONTEXTMENU    = 0x007B
	CW_USEDEFAULT     = 0x80000000
	IDC_ARROW         = 32512
	IMAGE_ICON        = 1
	LR_DEFAULTSIZE    = 0x40
	LR_SHARED         = 0x8000
	SM_CXSCREEN       = 0
	SM_CYSCREEN       = 1
	SM_CXSMICON       = 49
	SM_CYSMICON       = 50
	COLOR_WINDOW      = 5
	TRANSPARENT       = 1
	DT_CENTER         = 0x1
	DT_VCENTER        = 0x4
	DT_SINGLELINE     = 0x20
	DT_WORDBREAK      = 0x10
	DT_LEFT           = 0x0
	FW_NORMAL         = 400
	FW_SEMIBOLD       = 600
	FW_BOLD           = 700
	DEFAULT_GUI_FONT  = 17
	CLEARTYPE_QUALITY = 5
	HWND_MESSAGE      = ^uintptr(2) // (HWND)-3
)

type WndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type Point struct{ X, Y int32 }

type Msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      Point
	Private uint32
}

type Rect struct{ Left, Top, Right, Bottom int32 }

type PaintStruct struct {
	Hdc         uintptr
	Erase       int32
	RcPaint     Rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

// CopyDataStruct es COPYDATASTRUCT.
type CopyDataStruct struct {
	DwData uintptr
	CbData uint32
	LpData uintptr
}

// RegisterClass registra una clase de ventana con el procedimiento dado.
func RegisterClass(name string, proc func(hwnd, msg, wp, lp uintptr) uintptr, icon uintptr, bg uintptr) {
	cursor, _, _ := ProcLoadCursorW.Call(0, IDC_ARROW)
	wc := WndClassEx{
		WndProc:    windows.NewCallback(proc),
		Instance:   ModuleHandle(),
		Icon:       icon,
		IconSm:     icon,
		Cursor:     cursor,
		Background: bg,
		ClassName:  Str(name),
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	ProcRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
}

// CreateWindow es un envoltorio de CreateWindowExW.
func CreateWindow(exStyle uintptr, class, title string, style uintptr, x, y, w, h int, parent, id uintptr) uintptr {
	hwnd, _, _ := ProcCreateWindowExW.Call(exStyle, StrP(class), StrP(title), style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, ModuleHandle(), 0)
	return hwnd
}

// DefProc llama a DefWindowProcW.
func DefProc(hwnd, msg, wp, lp uintptr) uintptr {
	r, _, _ := ProcDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

// ActiveDialog, si no es 0, recibe la navegación con teclado (Tab, Intro, Esc).
var ActiveDialog uintptr

// MessageLoop ejecuta el bucle de mensajes hasta WM_QUIT.
func MessageLoop(dialog uintptr) {
	var m Msg
	for {
		r, _, _ := ProcGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if dialog == 0 && ActiveDialog != 0 {
			if r, _, _ := ProcIsDialogMessageW.Call(ActiveDialog, uintptr(unsafe.Pointer(&m))); r != 0 {
				continue
			}
		}
		if dialog != 0 {
			if r, _, _ := ProcIsDialogMessageW.Call(dialog, uintptr(unsafe.Pointer(&m))); r != 0 {
				continue
			}
		}
		ProcTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		ProcDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// AppIcon carga el icono principal del ejecutable con el tamaño pedido.
func AppIcon(size int) uintptr {
	h, _, _ := ProcLoadImageW.Call(ModuleHandle(), 2 /* id del grupo de iconos (1 es el manifiesto) */, IMAGE_ICON, uintptr(size), uintptr(size), 0)
	return h
}

// Font crea una fuente Segoe UI escalada al DPI del sistema.
func Font(pt int, weight int) uintptr {
	h := -pt * SystemDPI() / 72
	f, _, _ := ProcCreateFontW.Call(uintptr(int32(h)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, CLEARTYPE_QUALITY, 0, StrP("Segoe UI"))
	return f
}

// GetText devuelve el texto de un control.
func GetText(hwnd uintptr) string {
	n, _, _ := ProcGetWindowTextLengthW.Call(hwnd)
	buf := make([]uint16, n+1)
	ProcGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}

// SetText cambia el texto de un control.
func SetText(hwnd uintptr, s string) { ProcSetWindowTextW.Call(hwnd, StrP(s)) }

// RGB construye un COLORREF.
func RGB(r, g, b byte) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }
