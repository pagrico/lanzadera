//go:build windows

package main

// Teclado en pantalla propio para usar con el mando fuera de Lanzadera.
//
// El teclado de Windows (osk.exe) se ejecuta con privilegios de accesibilidad
// (uiAccess) y Windows impide que un programa normal le envíe clics o teclas:
// al tocarlo, el mando dejaba de funcionar. Este teclado es una ventana que
// nunca toma el foco, así que las letras van a la ventana donde se escribe y
// se maneja con el mando (o con el ratón).

import (
	"math"
	"sync/atomic"
	"time"
	"unicode"
	"unsafe"

	"lanzadera/internal/win"
)

const (
	kbdClass     = "Lanzadera.Teclado"
	wmKbdToggle  = win.WM_APP + 10
	wmKbdNav     = win.WM_APP + 11
	keyUnicode   = 0x0004
	maNoActivate = 3
)

// Acciones del mando sobre el teclado.
const (
	kNavLeft = iota + 1
	kNavRight
	kNavUp
	kNavDown
	kPress
	kBack
	kSpace
	kShift
	kLayer
	kEnter
	kCursorLeft
	kCursorRight
	kClose
	kMove
)

type kKind int

const (
	kChar kKind = iota
	kkBack
	kkEnter
	kkShift
	kkLayer
	kkSpace
	kkLeft
	kkRight
	kkClose
	kkGap
)

type kKey struct {
	ch   rune
	kind kKind
	w    float64 // ancho en unidades (una tecla normal = 1)
	r    win.Rect
}

var (
	kbdHwnd       atomic.Uintptr
	kbdRegistered bool
	kbdLayer      int // 0 letras, 1 símbolos
	kbdShift      bool
	kbdCaps       bool
	kbdShiftAt    time.Time
	kbdRows       [][]*kKey
	kbdRow        int
	kbdCol        int
	kbdW, kbdH    int
	kbdX, kbdY    int
	kbdMonTop     int
	kbdMonBottom  int
	kbdTop        bool // colocado arriba en lugar de abajo
	kbdFonts      [4]uintptr
	kbdFlash      *kKey
	kbdUnit       float64
)

func kbdOpen() bool { return kbdHwnd.Load() != 0 }

// toggleOnScreenKeyboard abre o cierra el teclado (desde cualquier goroutine).
func toggleOnScreenKeyboard() { win.ProcPostMessageW.Call(mainHwnd, wmKbdToggle, 0, 0) }

func kbdNav(action int) {
	if h := kbdHwnd.Load(); h != 0 {
		win.ProcPostMessageW.Call(h, wmKbdNav, uintptr(action), 0)
	}
}

// --- Distribución -------------------------------------------------------------

func charRow(s string) []*kKey {
	var r []*kKey
	for _, c := range s {
		r = append(r, &kKey{ch: c, w: 1})
	}
	return r
}

func gap(w float64) *kKey { return &kKey{kind: kkGap, w: w} }

func kbdLayout(layer int) [][]*kKey {
	rows := [5]string{"1234567890", "qwertyuiop", "asdfghjklñ", "zxcvbnm,.-"}
	extra1 := '@'
	if layer == 1 {
		rows = [5]string{`!?@#&/\:;"`, "()[]{}<>_=", "%$€'~^|¿¡ç", "áéíóúü*`´°"}
		extra1 = '+'
	}
	r0 := append(charRow(rows[0]), &kKey{kind: kkBack, w: 2})
	r1 := append([]*kKey{gap(0.5)}, charRow(rows[1])...)
	r1 = append(r1, &kKey{ch: extra1, w: 1.5})
	r2 := append([]*kKey{gap(1)}, charRow(rows[2])...)
	r2 = append(r2, &kKey{kind: kkEnter, w: 1})
	r3 := append([]*kKey{{kind: kkShift, w: 2}}, charRow(rows[3])...)
	r4 := []*kKey{{kind: kkLayer, w: 2}, {kind: kkSpace, w: 6}, {kind: kkLeft, w: 1}, {kind: kkRight, w: 1}, {kind: kkClose, w: 2}}
	return [][]*kKey{r0, r1, r2, r3, r4}
}

func kbdPlace() {
	u := kbdUnit
	pad := u * 0.25
	kh := u * 0.86
	g := u * 0.1
	top := pad + u*0.05
	for ri, row := range kbdRows {
		x := pad
		y := top + float64(ri)*(kh+g)
		for _, k := range row {
			w := k.w*u - g
			k.r = win.Rect{Left: int32(x), Top: int32(y), Right: int32(x + w), Bottom: int32(y + kh)}
			x += k.w * u
		}
	}
}

func kbdSetLayer(l int) {
	// Conserva la posición del foco por cercanía.
	var cx, cy float64
	if k := kbdFocused(); k != nil {
		cx, cy = float64(k.r.Left+k.r.Right)/2, float64(k.r.Top+k.r.Bottom)/2
	}
	kbdLayer = l
	kbdRows = kbdLayout(l)
	kbdPlace()
	if cx != 0 {
		kbdFocusNearest(cx, cy, -1)
	}
}

func kbdFocused() *kKey {
	if kbdRow < 0 || kbdRow >= len(kbdRows) || kbdCol < 0 || kbdCol >= len(kbdRows[kbdRow]) {
		return nil
	}
	return kbdRows[kbdRow][kbdCol]
}

// kbdFocusNearest enfoca la tecla más cercana a cx dentro de la fila dada
// (o de todas si row < 0), saltándose los huecos.
func kbdFocusNearest(cx, cy float64, row int) {
	best := math.MaxFloat64
	for ri, r := range kbdRows {
		if row >= 0 && ri != row {
			continue
		}
		for ci, k := range r {
			if k.kind == kkGap {
				continue
			}
			kx, ky := float64(k.r.Left+k.r.Right)/2, float64(k.r.Top+k.r.Bottom)/2
			d := math.Abs(kx-cx) + math.Abs(ky-cy)*2
			if d < best {
				best, kbdRow, kbdCol = d, ri, ci
			}
		}
	}
}

// --- Apertura -------------------------------------------------------------------

func handleKbdToggle() {
	if h := kbdHwnd.Load(); h != 0 {
		closeKbd()
		return
	}
	openKbd()
}

func closeKbd() {
	if h := kbdHwnd.Swap(0); h != 0 {
		win.ProcDestroyWindow.Call(h)
	}
	for i, f := range kbdFonts {
		if f != 0 {
			win.ProcDeleteObject.Call(f)
			kbdFonts[i] = 0
		}
	}
}

func openKbd() {
	if !kbdRegistered {
		win.RegisterClass(kbdClass, kbdProc, 0, 0)
		kbdRegistered = true
	}
	fg, _, _ := procGetForegroundWindow.Call()
	var mon uintptr
	if fg != 0 {
		mon, _, _ = procMonitorFromWindow.Call(fg, monitorNearest)
	} else {
		mon, _, _ = procMonitorFromPoint.Call(0, 1)
	}
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	wa := mi.Work
	mw, mh := float64(wa.Right-wa.Left), float64(mi.Monitor.Bottom-mi.Monitor.Top)
	width := math.Min(mw*0.94, mh*1.25)
	kbdUnit = (width - 0) / 12.5
	kbdW = int(width)
	kh := kbdUnit * 0.86
	kbdH = int(kbdUnit*0.3 + 5*kh + 4*kbdUnit*0.1 + kbdUnit*0.62)
	kbdX = int(wa.Left) + (int(mw)-kbdW)/2
	kbdMonTop, kbdMonBottom = int(wa.Top), int(wa.Bottom)
	margin := int(mh * 0.02)
	if kbdTop {
		kbdY = kbdMonTop + margin
	} else {
		kbdY = kbdMonBottom - kbdH - margin
	}

	font := func(px float64, weight int, face string) uintptr {
		f, _, _ := win.ProcCreateFontW.Call(uintptr(int32(-int(px))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, win.CLEARTYPE_QUALITY, 0, win.StrP(face))
		return f
	}
	kbdFonts = [4]uintptr{
		font(kbdUnit*0.36, 600, "Segoe UI"),          // teclas
		font(kbdUnit*0.21, 600, "Segoe UI"),          // teclas con texto
		font(kbdUnit*0.32, 400, "Segoe MDL2 Assets"), // iconos
		font(kbdUnit*0.165, 400, "Segoe UI"),         // ayuda
	}
	kbdShift, kbdCaps = false, false
	kbdRows = kbdLayout(0)
	kbdLayer = 0
	kbdPlace()
	kbdRow, kbdCol = 2, 5 // la «g», en el centro

	hwnd := win.CreateWindow(win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE|win.WS_EX_LAYERED,
		kbdClass, "Teclado de Lanzadera", win.WS_POPUP, kbdX, kbdY, kbdW, kbdH, 0, 0)
	if hwnd == 0 {
		return
	}
	procSetLayeredWindowAttributes.Call(hwnd, 0, 242, lwaAlpha)
	kbdHwnd.Store(hwnd)
	win.ProcShowWindow.Call(hwnd, 4 /*SW_SHOWNOACTIVATE*/)
	keepTopmost(hwnd)
	win.ProcUpdateWindow.Call(hwnd)
	win.ProcSetTimer.Call(hwnd, 2, 300, 0) // se mantiene encima de todo
}

func kbdReposition() {
	h := kbdHwnd.Load()
	if h == 0 {
		return
	}
	kbdTop = !kbdTop
	margin := (kbdMonBottom - kbdMonTop) / 50
	if kbdTop {
		kbdY = kbdMonTop + margin
	} else {
		kbdY = kbdMonBottom - kbdH - margin
	}
	procSetWindowPos.Call(h, ^uintptr(0) /*HWND_TOPMOST*/, uintptr(kbdX), uintptr(kbdY), 0, 0, 0x0001|0x0010 /*NOSIZE|NOACTIVATE*/)
}

// --- Escritura ------------------------------------------------------------------

func typeRune(c rune) {
	var in []rawInput
	for _, u := range utf16Units(c) {
		for _, up := range []bool{false, true} {
			r := rawInput{Type: inputKeyboard}
			k := (*keybdInput)(unsafe.Pointer(&r.Data[0]))
			k.Scan = u
			k.Flags = keyUnicode
			if up {
				k.Flags |= keyUp
			}
			in = append(in, r)
		}
	}
	sendInputs(in)
}

func utf16Units(c rune) []uint16 {
	if c < 0x10000 {
		return []uint16{uint16(c)}
	}
	c -= 0x10000
	return []uint16{uint16(0xD800 + (c >> 10)), uint16(0xDC00 + (c & 0x3FF))}
}

func kbdUpper() bool { return kbdShift || kbdCaps }

func kbdActivate(k *kKey) {
	if k == nil {
		return
	}
	kbdFlash = k
	switch k.kind {
	case kChar:
		c := k.ch
		if kbdUpper() {
			c = unicode.ToUpper(c)
		}
		typeRune(c)
		if kbdShift && !kbdCaps {
			kbdShift = false
		}
	case kkBack:
		keyCombo(vkBack)
	case kkEnter:
		keyCombo(vkEnter)
	case kkSpace:
		typeRune(' ')
	case kkLeft:
		keyCombo(vkLeftArrow)
	case kkRight:
		keyCombo(vkRightArrow)
	case kkShift:
		kbdToggleShift()
	case kkLayer:
		kbdSetLayer(1 - kbdLayer)
	case kkClose:
		closeKbd()
		return
	}
	if h := kbdHwnd.Load(); h != 0 {
		win.ProcInvalidateRect.Call(h, 0, 0)
		win.ProcSetTimer.Call(h, 1, 140, 0)
	}
}

// Mayúsculas: una pulsación = la siguiente letra; dos seguidas = bloqueo.
func kbdToggleShift() {
	now := time.Now()
	switch {
	case kbdCaps:
		kbdCaps, kbdShift = false, false
	case kbdShift && now.Sub(kbdShiftAt) < 450*time.Millisecond:
		kbdCaps = true
	case kbdShift:
		kbdShift = false
	default:
		kbdShift = true
	}
	kbdShiftAt = now
}

func kbdMove(dir int) {
	k := kbdFocused()
	if k == nil {
		kbdRow, kbdCol = 2, 5
		return
	}
	cx, cy := float64(k.r.Left+k.r.Right)/2, float64(k.r.Top+k.r.Bottom)/2
	switch dir {
	case kNavLeft, kNavRight:
		row := kbdRows[kbdRow]
		c := kbdCol
		for n := 0; n < len(row); n++ {
			if dir == kNavLeft {
				c = (c - 1 + len(row)) % len(row)
			} else {
				c = (c + 1) % len(row)
			}
			if row[c].kind != kkGap {
				break
			}
		}
		kbdCol = c
	case kNavUp:
		r := (kbdRow - 1 + len(kbdRows)) % len(kbdRows)
		kbdFocusNearest(cx, cy, r)
	case kNavDown:
		r := (kbdRow + 1) % len(kbdRows)
		kbdFocusNearest(cx, cy, r)
	}
}

func kbdHandleNav(a int) {
	switch a {
	case kNavLeft, kNavRight, kNavUp, kNavDown:
		kbdMove(a)
	case kPress:
		kbdActivate(kbdFocused())
		return
	case kBack:
		keyCombo(vkBack)
	case kSpace:
		typeRune(' ')
	case kShift:
		kbdToggleShift()
	case kLayer:
		kbdSetLayer(1 - kbdLayer)
	case kEnter:
		keyCombo(vkEnter)
	case kCursorLeft:
		keyCombo(vkLeftArrow)
	case kCursorRight:
		keyCombo(vkRightArrow)
	case kMove:
		kbdReposition()
	case kClose:
		closeKbd()
		return
	}
	if h := kbdHwnd.Load(); h != 0 {
		win.ProcInvalidateRect.Call(h, 0, 0)
	}
}

// --- Ventana --------------------------------------------------------------------

func kbdHit(lp uintptr) *kKey {
	x, y := int32(int16(lp&0xFFFF)), int32(int16((lp>>16)&0xFFFF))
	for ri, row := range kbdRows {
		for ci, k := range row {
			if k.kind != kkGap && x >= k.r.Left && x < k.r.Right && y >= k.r.Top && y < k.r.Bottom {
				kbdRow, kbdCol = ri, ci
				return k
			}
		}
	}
	return nil
}

func kbdProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0021: // WM_MOUSEACTIVATE: nunca quitar el foco a la otra ventana
		return maNoActivate
	case win.WM_PAINT:
		paintKbd(hwnd)
		return 0
	case 0x0014: // WM_ERASEBKGND
		return 1
	case wmKbdNav:
		kbdHandleNav(int(wp))
		return 0
	case 0x0201, 0x0203: // también doble clic
		if k := kbdHit(lp); k != nil {
			kbdActivate(k)
		}
		return 0
	case win.WM_TIMER:
		if wp == 2 {
			keepTopmost(hwnd)
			return 0
		}
		win.ProcKillTimer.Call(hwnd, wp)
		kbdFlash = nil
		win.ProcInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case win.WM_DESTROY:
		if kbdHwnd.Load() == hwnd {
			kbdHwnd.Store(0)
		}
		return 0
	}
	return win.DefProc(hwnd, msg, wp, lp)
}

func kbdKeyLabel(k *kKey) (string, int) {
	switch k.kind {
	case kChar:
		c := k.ch
		if kbdUpper() {
			c = unicode.ToUpper(c)
		}
		return string(c), 0
	case kkBack:
		return string(rune(0xE750)), 2
	case kkEnter:
		return string(rune(0xE751)), 2
	case kkShift:
		return string(rune(0xE752)), 2
	case kkLeft:
		return string(rune(0xE76B)), 2
	case kkRight:
		return string(rune(0xE76C)), 2
	case kkSpace:
		return "Espacio", 1
	case kkLayer:
		if kbdLayer == 1 {
			return "abc", 1
		}
		return "?123  áé", 1
	case kkClose:
		return "Ocultar", 1
	}
	return "", 1
}

func paintKbd(hwnd uintptr) {
	var ps win.PaintStruct
	hdc, _, _ := win.ProcBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(kbdW), uintptr(kbdH))
	oldBmp, _, _ := win.ProcSelectObject.Call(mem, bmp)

	all := win.Rect{Right: int32(kbdW), Bottom: int32(kbdH)}
	bg, _, _ := win.ProcCreateSolidBrush.Call(win.RGB(12, 14, 20))
	win.ProcFillRect.Call(mem, uintptr(unsafe.Pointer(&all)), bg)
	win.ProcDeleteObject.Call(bg)
	fillRound(mem, all, int(kbdUnit*0.3), win.RGB(16, 19, 27), win.RGB(52, 60, 80), 2)
	win.ProcSetBkMode.Call(mem, win.TRANSPARENT)

	radius := int(kbdUnit * 0.16)
	focusW := int(kbdUnit * 0.05)
	if focusW < 3 {
		focusW = 3
	}
	accent := parseColor(GetSettings().Accent)
	foc := kbdFocused()
	for _, row := range kbdRows {
		for _, k := range row {
			if k.kind == kkGap {
				continue
			}
			fill, border, bw := win.RGB(32, 38, 52), win.RGB(44, 52, 70), 1
			text := win.RGB(236, 240, 247)
			switch k.kind {
			case kkBack, kkEnter, kkShift, kkLayer, kkLeft, kkRight, kkClose:
				fill = win.RGB(24, 29, 40)
			}
			if k.kind == kkShift && kbdUpper() {
				fill, text = accent, win.RGB(255, 255, 255)
			}
			if k.kind == kkEnter {
				fill = win.RGB(28, 70, 48)
			}
			if k == foc {
				fill, border, bw = win.RGB(52, 62, 88), win.RGB(255, 255, 255), focusW
			}
			if k == kbdFlash {
				fill = accent
			}
			fillRound(mem, k.r, radius, fill, border, bw)
			label, font := kbdKeyLabel(k)
			drawText(mem, label, k.r, kbdFonts[font], text, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
			if k.kind == kkShift && kbdCaps {
				drawText(mem, "BLOQ", win.Rect{Left: k.r.Left, Top: k.r.Bottom - int32(kbdUnit*0.3), Right: k.r.Right - int32(kbdUnit*0.12), Bottom: k.r.Bottom - 2}, kbdFonts[3], text, dtRight|win.DT_VCENTER|win.DT_SINGLELINE)
			}
		}
	}

	// Ayuda del mando
	hint := "A escribir  ·  B borrar  ·  Y espacio  ·  LB mayús.  ·  RB símbolos  ·  Menú intro  ·  LT/RT cursor  ·  View subir/bajar  ·  Stick dcho. puntero, R3 clic  ·  X ocultar"
	hy := int32(float64(kbdH) - kbdUnit*0.5)
	drawText(mem, hint, win.Rect{Left: 0, Top: hy, Right: int32(kbdW), Bottom: int32(kbdH) - int32(kbdUnit*0.1)}, kbdFonts[3], win.RGB(150, 160, 178), win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)

	procBitBlt.Call(hdc, 0, 0, uintptr(kbdW), uintptr(kbdH), mem, 0, 0, 0x00CC0020)
	win.ProcSelectObject.Call(mem, oldBmp)
	win.ProcDeleteObject.Call(bmp)
	procDeleteDC.Call(mem)
	win.ProcEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

// --- Mando ------------------------------------------------------------------------

type kbdPadState struct {
	dir      int
	repeatAt time.Time
	backAt   time.Time
	accX     float64
	accY     float64
	last     time.Time
	tapDirty bool
}

var kbdPads [4]kbdPadState

// handlePadKbd traduce el mando mientras el teclado está abierto.
func handlePadKbd(i int, g xinputGamepad, b, prev uint32, now time.Time) {
	st := &kbdPads[i]
	pressed := b &^ prev
	dt := now.Sub(st.last).Seconds()
	if dt <= 0 || dt > 0.1 {
		dt = 0.016
	}
	st.last = now

	// Dirección: cruceta o stick izquierdo, con repetición.
	dir := 0
	lx, ly := applyDead(g.ThumbLX, 0.45), applyDead(g.ThumbLY, 0.45)
	switch {
	case b&padUp != 0:
		dir = kNavUp
	case b&padDown != 0:
		dir = kNavDown
	case b&padLeft != 0:
		dir = kNavLeft
	case b&padRight != 0:
		dir = kNavRight
	case math.Abs(lx) > math.Abs(ly) && lx < 0:
		dir = kNavLeft
	case math.Abs(lx) > math.Abs(ly) && lx > 0:
		dir = kNavRight
	case ly > 0:
		dir = kNavUp
	case ly < 0:
		dir = kNavDown
	}
	if dir != 0 && dir != st.dir {
		kbdNav(dir)
		st.repeatAt = now.Add(330 * time.Millisecond)
	} else if dir != 0 && now.After(st.repeatAt) {
		kbdNav(dir)
		st.repeatAt = now.Add(85 * time.Millisecond)
	}
	st.dir = dir

	switch {
	case pressed&padA != 0:
		kbdNav(kPress)
	case pressed&padY != 0:
		kbdNav(kSpace)
	case pressed&padX != 0:
		kbdNav(kClose)
	case pressed&padLB != 0:
		kbdNav(kShift)
	case pressed&padRB != 0:
		kbdNav(kLayer)
	case pressed&padLT != 0:
		kbdNav(kCursorLeft)
	case pressed&padRT != 0:
		kbdNav(kCursorRight)
	}
	// View y Menú actúan al soltarse, si se pulsaron solos (así View + Menú
	// sigue sirviendo para mostrar Lanzadera).
	const taps = padBack | padStart
	if pressed&taps != 0 && prev&taps == 0 {
		st.tapDirty = false
	}
	if bitsSet(b&(taps|padA|padB|padX|padY|padLB|padRB|padGuide)) > 1 {
		st.tapDirty = true
	}
	if rel := prev &^ b; rel&taps != 0 && b&taps == 0 && !st.tapDirty {
		if rel&padStart != 0 {
			kbdNav(kEnter)
		} else {
			kbdNav(kMove)
		}
	}

	// B borra; mantenido, sigue borrando.
	if pressed&padB != 0 {
		kbdNav(kBack)
		st.backAt = now.Add(450 * time.Millisecond)
	} else if b&padB != 0 && now.After(st.backAt) {
		kbdNav(kBack)
		st.backAt = now.Add(70 * time.Millisecond)
	}

	// Stick derecho: mueve el puntero (para cambiar de campo con un clic, R3).
	rx, ry := applyDead(g.ThumbRX, 0.2), applyDead(g.ThumbRY, 0.2)
	if rx != 0 || ry != 0 {
		mag := math.Min(math.Hypot(rx, ry), 1)
		curve := math.Pow(mag, 2.2) / mag
		speed := float64(screenHeight()) * 0.9 * mouseSpeed()
		st.accX += rx * curve * speed * dt
		st.accY -= ry * curve * speed * dt
		dx, dy := int32(st.accX), int32(st.accY)
		if dx != 0 || dy != 0 {
			st.accX -= float64(dx)
			st.accY -= float64(dy)
			sendInputs([]rawInput{mouseEvt(mouseMove, dx, dy, 0)})
		}
	} else {
		st.accX, st.accY = 0, 0
	}
	if pressed&padR3 != 0 {
		sendInputs([]rawInput{mouseEvt(mouseLeftDown, 0, 0, 0), mouseEvt(mouseLeftUp, 0, 0, 0)})
	}
}
