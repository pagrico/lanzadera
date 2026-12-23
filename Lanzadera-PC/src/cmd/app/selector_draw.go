//go:build windows

package main

// Dibujo del menú rápido con GDI+: suavizado, degradados, transparencias,
// fondo desenfocado de lo que había detrás y pequeñas animaciones. La ventana
// es «layered»: cada fotograma se pinta en un mapa de bits de 32 bits y se
// entrega a Windows con UpdateLayeredWindow.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// GDI+ (API plana)

var (
	gdip                      = windows.NewLazySystemDLL("gdiplus.dll")
	gpStartup                 = gdip.NewProc("GdiplusStartup")
	gpCreateBitmapFromScan0   = gdip.NewProc("GdipCreateBitmapFromScan0")
	gpCreateBitmapFromHBITMAP = gdip.NewProc("GdipCreateBitmapFromHBITMAP")
	gpGetImageGraphics        = gdip.NewProc("GdipGetImageGraphicsContext")
	gpDeleteGraphics          = gdip.NewProc("GdipDeleteGraphics")
	gpDisposeImage            = gdip.NewProc("GdipDisposeImage")
	gpSetSmoothing            = gdip.NewProc("GdipSetSmoothingMode")
	gpSetTextHint             = gdip.NewProc("GdipSetTextRenderingHint")
	gpSetPixelOffset          = gdip.NewProc("GdipSetPixelOffsetMode")
	gpSetInterpolation        = gdip.NewProc("GdipSetInterpolationMode")
	gpClear                   = gdip.NewProc("GdipGraphicsClear")
	gpCreatePath              = gdip.NewProc("GdipCreatePath")
	gpAddPathArc              = gdip.NewProc("GdipAddPathArc")
	gpClosePathFigure         = gdip.NewProc("GdipClosePathFigure")
	gpDeletePath              = gdip.NewProc("GdipDeletePath")
	gpFillPath                = gdip.NewProc("GdipFillPath")
	gpDrawPath                = gdip.NewProc("GdipDrawPath")
	gpFillEllipse             = gdip.NewProc("GdipFillEllipse")
	gpFillRect                = gdip.NewProc("GdipFillRectangle")
	gpDrawLine                = gdip.NewProc("GdipDrawLine")
	gpCreateSolidFill         = gdip.NewProc("GdipCreateSolidFill")
	gpCreateLineBrushRect     = gdip.NewProc("GdipCreateLineBrushFromRect")
	gpCreatePathGradient      = gdip.NewProc("GdipCreatePathGradientFromPath")
	gpSetPGCenterColor        = gdip.NewProc("GdipSetPathGradientCenterColor")
	gpSetPGSurroundColors     = gdip.NewProc("GdipSetPathGradientSurroundColorsWithCount")
	gpDeleteBrush             = gdip.NewProc("GdipDeleteBrush")
	gpCreatePen               = gdip.NewProc("GdipCreatePen1")
	gpDeletePen               = gdip.NewProc("GdipDeletePen")
	gpCreateFontFamily        = gdip.NewProc("GdipCreateFontFamilyFromName")
	gpDeleteFontFamily        = gdip.NewProc("GdipDeleteFontFamily")
	gpCreateFont              = gdip.NewProc("GdipCreateFont")
	gpDeleteFont              = gdip.NewProc("GdipDeleteFont")
	gpCreateStringFormat      = gdip.NewProc("GdipCreateStringFormat")
	gpDeleteStringFormat      = gdip.NewProc("GdipDeleteStringFormat")
	gpSetSFAlign              = gdip.NewProc("GdipSetStringFormatAlign")
	gpSetSFLineAlign          = gdip.NewProc("GdipSetStringFormatLineAlign")
	gpSetSFTrimming           = gdip.NewProc("GdipSetStringFormatTrimming")
	gpDrawString              = gdip.NewProc("GdipDrawString")
	gpMeasureString           = gdip.NewProc("GdipMeasureString")
	gpDrawImageRectI          = gdip.NewProc("GdipDrawImageRectI")
	gpSaveImageToFile         = gdip.NewProc("GdipSaveImageToFile")
	gpCreateBitmapFromHICON   = gdip.NewProc("GdipCreateBitmapFromHICON")
	gpSetClipPath             = gdip.NewProc("GdipSetClipPath")
	gpResetClip               = gdip.NewProc("GdipResetClip")
	gpSetClipRect             = gdip.NewProc("GdipSetClipRect")
	procSystemParametersInfo  = win.User32.NewProc("SystemParametersInfoW")

	procCreateDIBSection    = win.Gdi32.NewProc("CreateDIBSection")
	procUpdateLayeredWindow = win.User32.NewProc("UpdateLayeredWindow")
	procGetDC               = win.User32.NewProc("GetDC")
	procReleaseDC           = win.User32.NewProc("ReleaseDC")
	procStretchBlt          = win.Gdi32.NewProc("StretchBlt")
	procSetStretchBltMode   = win.Gdi32.NewProc("SetStretchBltMode")

	gdipToken uintptr
	gdipOK    bool
)

type gpRectF struct{ X, Y, W, H float32 }

func f32(v float64) uintptr { return uintptr(math.Float32bits(float32(v))) }

func gdipInit() bool {
	if gdipToken != 0 {
		return gdipOK
	}
	in := struct {
		Version                  uint32
		DebugEventCallback       uintptr
		SuppressBackgroundThread int32
		SuppressExternalCodecs   int32
	}{Version: 1}
	r, _, _ := gpStartup.Call(uintptr(unsafe.Pointer(&gdipToken)), uintptr(unsafe.Pointer(&in)), 0)
	gdipOK = r == 0
	if !gdipOK {
		gdipToken = 1
	}
	return gdipOK
}

// fromColorRef pasa un COLORREF de GDI (0x00BBGGRR) a ARGB.
func fromColorRef(c uintptr, a uint8) uint32 {
	return argb(a, uint8(c), uint8(c>>8), uint8(c>>16))
}

// ---------------------------------------------------------------------------
// Lienzo

type canvas struct {
	g uintptr
}

func (c canvas) roundPath(x, y, w, h, r float64) uintptr {
	var p uintptr
	gpCreatePath.Call(0, uintptr(unsafe.Pointer(&p)))
	if r*2 > h {
		r = h / 2
	}
	if r*2 > w {
		r = w / 2
	}
	d := r * 2
	gpAddPathArc.Call(p, f32(x), f32(y), f32(d), f32(d), f32(180), f32(90))
	gpAddPathArc.Call(p, f32(x+w-d), f32(y), f32(d), f32(d), f32(270), f32(90))
	gpAddPathArc.Call(p, f32(x+w-d), f32(y+h-d), f32(d), f32(d), f32(0), f32(90))
	gpAddPathArc.Call(p, f32(x), f32(y+h-d), f32(d), f32(d), f32(90), f32(90))
	gpClosePathFigure.Call(p)
	return p
}

func (c canvas) fillRound(x, y, w, h, r float64, color uint32) {
	p := c.roundPath(x, y, w, h, r)
	var b uintptr
	gpCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	gpFillPath.Call(c.g, b, p)
	gpDeleteBrush.Call(b)
	gpDeletePath.Call(p)
}

// gradRound rellena con un degradado (vertical si vertical, si no horizontal).
func (c canvas) gradRound(x, y, w, h, r float64, c1, c2 uint32, vertical bool) {
	p := c.roundPath(x, y, w, h, r)
	rect := gpRectF{float32(x), float32(y - 1), float32(w), float32(h + 2)}
	mode := 0
	if vertical {
		mode = 1
	}
	var b uintptr
	gpCreateLineBrushRect.Call(uintptr(unsafe.Pointer(&rect)), uintptr(c1), uintptr(c2), uintptr(mode), 0, uintptr(unsafe.Pointer(&b)))
	gpFillPath.Call(c.g, b, p)
	gpDeleteBrush.Call(b)
	gpDeletePath.Call(p)
}

func (c canvas) strokeRound(x, y, w, h, r, width float64, color uint32) {
	p := c.roundPath(x, y, w, h, r)
	var pen uintptr
	gpCreatePen.Call(uintptr(color), f32(width), 2 /*UnitPixel*/, uintptr(unsafe.Pointer(&pen)))
	gpDrawPath.Call(c.g, pen, p)
	gpDeletePen.Call(pen)
	gpDeletePath.Call(p)
}

// glow dibuja un halo difuminado alrededor de un rectángulo redondeado.
func (c canvas) glow(x, y, w, h, r, size float64, color uint32, strength float64) {
	steps := 10
	a0 := float64(color>>24) * strength
	for i := steps; i >= 1; i-- {
		t := float64(i) / float64(steps)
		e := size * t
		a := a0 * math.Pow(1-t, 1.6) / 3.2
		if a < 1 {
			continue
		}
		c.fillRound(x-e, y-e, w+2*e, h+2*e, r+e, withAlpha(color, uint8(math.Min(255, a))))
	}
}

func (c canvas) fillCircle(cx, cy, rad float64, color uint32) {
	var b uintptr
	gpCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	gpFillEllipse.Call(c.g, b, f32(cx-rad), f32(cy-rad), f32(rad*2), f32(rad*2))
	gpDeleteBrush.Call(b)
}

// radial pinta un brillo circular que se desvanece hacia fuera.
func (c canvas) radial(cx, cy, rx, ry float64, color uint32) {
	var p uintptr
	gpCreatePath.Call(0, uintptr(unsafe.Pointer(&p)))
	gpAddPathArc.Call(p, f32(cx-rx), f32(cy-ry), f32(rx*2), f32(ry*2), f32(0), f32(360))
	var b uintptr
	gpCreatePathGradient.Call(p, uintptr(unsafe.Pointer(&b)))
	gpSetPGCenterColor.Call(b, uintptr(color))
	surround := withAlpha(color, 0)
	n := int32(1)
	gpSetPGSurroundColors.Call(b, uintptr(unsafe.Pointer(&surround)), uintptr(unsafe.Pointer(&n)))
	gpFillPath.Call(c.g, b, p)
	gpDeleteBrush.Call(b)
	gpDeletePath.Call(p)
}

func (c canvas) line(x1, y1, x2, y2, width float64, color uint32) {
	var pen uintptr
	gpCreatePen.Call(uintptr(color), f32(width), 2, uintptr(unsafe.Pointer(&pen)))
	gpDrawLine.Call(c.g, pen, f32(x1), f32(y1), f32(x2), f32(y2))
	gpDeletePen.Call(pen)
}

// --- Texto ---

type gpFont struct {
	fam, font uintptr
}

func newFont(faces []string, px float64, bold bool) gpFont {
	var f gpFont
	for _, face := range faces {
		fp := win.Str(face)
		r, _, _ := gpCreateFontFamily.Call(uintptr(unsafe.Pointer(fp)), 0, uintptr(unsafe.Pointer(&f.fam)))
		runtime.KeepAlive(fp)
		if r == 0 && f.fam != 0 {
			break
		}
		f.fam = 0
	}
	if f.fam == 0 {
		return f
	}
	style := 0
	if bold {
		style = 1
	}
	gpCreateFont.Call(f.fam, f32(px), uintptr(style), 2 /*UnitPixel*/, uintptr(unsafe.Pointer(&f.font)))
	return f
}

func (f gpFont) free() {
	if f.font != 0 {
		gpDeleteFont.Call(f.font)
	}
	if f.fam != 0 {
		gpDeleteFontFamily.Call(f.fam)
	}
}

func (c canvas) text(s string, f gpFont, x, y, w, h float64, color uint32, align, valign int) {
	if f.font == 0 || s == "" {
		return
	}
	var sf uintptr
	gpCreateStringFormat.Call(0x1000 /*NoWrap*/, 0, uintptr(unsafe.Pointer(&sf)))
	gpSetSFAlign.Call(sf, uintptr(align))
	gpSetSFLineAlign.Call(sf, uintptr(valign))
	gpSetSFTrimming.Call(sf, 3 /*EllipsisCharacter*/)
	var b uintptr
	gpCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	r := gpRectF{float32(x), float32(y), float32(w), float32(h)}
	sp := win.Str(s)
	gpDrawString.Call(c.g, uintptr(unsafe.Pointer(sp)), ^uintptr(0), f.font, uintptr(unsafe.Pointer(&r)), sf, b)
	runtime.KeepAlive(sp)
	gpDeleteBrush.Call(b)
	gpDeleteStringFormat.Call(sf)
}

func (c canvas) measure(s string, f gpFont) float64 {
	if f.font == 0 || s == "" {
		return 0
	}
	var sf uintptr
	gpCreateStringFormat.Call(0x1000, 0, uintptr(unsafe.Pointer(&sf)))
	lay := gpRectF{0, 0, 10000, 1000}
	var box gpRectF
	var fitted, lines int32
	sp := win.Str(s)
	defer runtime.KeepAlive(sp)
	gpMeasureString.Call(c.g, uintptr(unsafe.Pointer(sp)), ^uintptr(0), f.font, uintptr(unsafe.Pointer(&lay)), sf, uintptr(unsafe.Pointer(&box)),
		uintptr(unsafe.Pointer(&fitted)), uintptr(unsafe.Pointer(&lines)))
	gpDeleteStringFormat.Call(sf)
	return float64(box.W)
}

// ---------------------------------------------------------------------------
// Estado del dibujo

var (
	qd struct {
		ready     bool
		dc        uintptr // DC de memoria con el DIB
		dib       uintptr
		oldBmp    uintptr
		bits      uintptr
		bg        uintptr // fondo ya compuesto (imagen GDI+)
		fonts     map[qmFont]gpFont
		alpha     float64 // aparición (0..1)
		openedAt  time.Time
		hl        [4]float64 // resalte animado: x, y, w, h
		hlValid   bool
		animating bool
		saved     bool
		reduced   bool    // el sistema pide menos animaciones
		appIcon   uintptr // icono de Lanzadera (imagen GDI+)
		base      []byte  // capa estática ya pintada (se reutiliza)
		baseKey   string
		view      *qmView // estado leído hace poco (evita consultas en cada fotograma)
		viewAt    time.Time
		viewDirty bool
		lastTick  time.Time
		icons     map[string]uintptr // iconos de programas (imágenes GDI+)
	}
)

var (
	uiFaces   = []string{"Segoe UI Variable Display", "Segoe UI"}
	textFaces = []string{"Segoe UI Variable Text", "Segoe UI"}
	iconFaces = []string{"Segoe Fluent Icons", "Segoe MDL2 Assets"}
)

// qmenuPrepare captura y desenfoca lo que hay detrás y prepara fuentes y
// lienzo. Se llama antes de mostrar la ventana.
func qmenuPrepare() {
	qmenuFree()
	if !gdipInit() {
		qlog("GDI+ no se pudo iniciar")
		return
	}
	W, H := selW, selH
	scr, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, scr)

	// Lienzo de 32 bits (de arriba abajo).
	type bmiHeader struct {
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, SizeImage       uint32
		XPels, YPels, ClrUsed, ClrIm uint32
	}
	bi := bmiHeader{Size: 40, Width: int32(W), Height: -int32(H), Planes: 1, BitCount: 32}
	var bits uintptr
	dib, _, _ := procCreateDIBSection.Call(scr, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 {
		qlog("CreateDIBSection falló (%dx%d)", W, H)
		return
	}
	dc, _, _ := procCreateCompatibleDC.Call(scr)
	old, _, _ := win.ProcSelectObject.Call(dc, dib)
	qd.dc, qd.dib, qd.oldBmp, qd.bits = dc, dib, old, bits

	// Fondo: captura de la pantalla, reducida y ampliada (desenfoque suave).
	sw, sh := maxInt(W/24, 8), maxInt(H/24, 8)
	small, _, _ := procCreateCompatibleBitmap.Call(scr, uintptr(sw), uintptr(sh))
	full, _, _ := procCreateCompatibleBitmap.Call(scr, uintptr(W), uintptr(H))
	tmp, _, _ := procCreateCompatibleDC.Call(scr)
	tmp2, _, _ := procCreateCompatibleDC.Call(scr)
	o1, _, _ := win.ProcSelectObject.Call(tmp, small)
	o2, _, _ := win.ProcSelectObject.Call(tmp2, full)
	procSetStretchBltMode.Call(tmp, 4 /*HALFTONE*/)
	procStretchBlt.Call(tmp, 0, 0, uintptr(sw), uintptr(sh), scr, uintptr(selX), uintptr(selY), uintptr(W), uintptr(H), 0x00CC0020)
	procSetStretchBltMode.Call(tmp2, 4)
	procStretchBlt.Call(tmp2, 0, 0, uintptr(W), uintptr(H), tmp, 0, 0, uintptr(sw), uintptr(sh), 0x00CC0020)
	win.ProcSelectObject.Call(tmp, o1)
	win.ProcSelectObject.Call(tmp2, o2)
	procDeleteDC.Call(tmp)
	procDeleteDC.Call(tmp2)
	win.ProcDeleteObject.Call(small)

	var shot uintptr
	gpCreateBitmapFromHBITMAP.Call(full, 0, uintptr(unsafe.Pointer(&shot)))
	defer win.ProcDeleteObject.Call(full)

	// Fondo compuesto una vez: desenfoque + velo oscuro + brillos de color.
	var bg uintptr
	gpCreateBitmapFromScan0.Call(uintptr(W), uintptr(H), 0, 0xE200B /*32bppPARGB*/, 0, uintptr(unsafe.Pointer(&bg)))
	if bg != 0 {
		var g uintptr
		gpGetImageGraphics.Call(bg, uintptr(unsafe.Pointer(&g)))
		c := canvas{g}
		setQuality(g)
		gpClear.Call(g, uintptr(argb(255, 9, 11, 17)))
		if shot != 0 {
			gpDrawImageRectI.Call(g, shot, 0, 0, uintptr(W), uintptr(H))
		}
		Wf, Hf := float64(W), float64(H)
		// Velo: más oscuro arriba y abajo, algo más claro en el centro.
		var b uintptr
		r := gpRectF{0, -1, float32(Wf), float32(Hf + 2)}
		gpCreateLineBrushRect.Call(uintptr(unsafe.Pointer(&r)), uintptr(argb(238, 6, 8, 14)), uintptr(argb(248, 5, 6, 11)), 1, 0, uintptr(unsafe.Pointer(&b)))
		gpFillRect.Call(g, b, f32(0), f32(0), f32(Wf), f32(Hf))
		gpDeleteBrush.Call(b)
		acc := parseColor(GetSettings().Accent)
		// Atmósfera común al diseño (luz ambiental violeta y azul).
		qmBackdrop(&gdiPainter{c: c, alpha: 1}, Wf, Hf, fromColorRef(acc, 255))
		gpDeleteGraphics.Call(g)
	}
	if shot != 0 {
		gpDisposeImage.Call(shot)
	}
	qd.bg = bg

	Hf := float64(H)
	qd.fonts = map[qmFont]gpFont{}
	// Icono de Lanzadera para la cabecera.
	if hi := win.AppIcon(int(Hf * 0.08)); hi != 0 {
		gpCreateBitmapFromHICON.Call(hi, uintptr(unsafe.Pointer(&qd.appIcon)))
	}
	// ¿Animaciones del sistema desactivadas?
	var anim int32 = 1
	procSystemParametersInfo.Call(0x1042 /*SPI_GETCLIENTAREAANIMATION*/, 0, uintptr(unsafe.Pointer(&anim)), 0)
	qd.reduced = anim == 0
	qd.alpha = 0
	qd.saved = false
	qd.openedAt = time.Now()
	if startArgs.testMenu {
		qlog("menú preparado %dx%d en %d,%d (fondo %v)", W, H, selX, selY, qd.bg != 0)
	}
	qd.hlValid = false
	qd.ready = true
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func setQuality(g uintptr) {
	gpSetSmoothing.Call(g, 4 /*AntiAlias*/)
	gpSetTextHint.Call(g, 4 /*AntiAlias*/)
	gpSetPixelOffset.Call(g, 4 /*HighQuality*/)
	gpSetInterpolation.Call(g, 7 /*HighQualityBicubic*/)
}

func qmenuFree() {
	if qd.dc != 0 {
		win.ProcSelectObject.Call(qd.dc, qd.oldBmp)
		procDeleteDC.Call(qd.dc)
	}
	if qd.dib != 0 {
		win.ProcDeleteObject.Call(qd.dib)
	}
	if qd.bg != 0 {
		gpDisposeImage.Call(qd.bg)
	}
	for _, f := range qd.fonts {
		f.free()
	}
	if qd.appIcon != 0 {
		gpDisposeImage.Call(qd.appIcon)
		qd.appIcon = 0
	}
	qd.dc, qd.dib, qd.bg, qd.bits, qd.fonts, qd.ready = 0, 0, 0, 0, nil, false
	qd.base, qd.baseKey, qd.view = nil, "", nil
	for _, b := range qd.icons {
		if b != 0 {
			gpDisposeImage.Call(b)
		}
	}
	qd.icons = nil
}

// selRedraw vuelve a pintar el menú (desde el hilo de la ventana).
func selRedraw() {
	if h := selHwnd.Load(); h != 0 {
		selRender(h)
	}
}

// selAnimate arranca el temporizador de animación (≈60 fps).
func selAnimate(h uintptr) {
	if !qd.animating {
		qd.animating = true
		hiResTimer(true)
		win.ProcSetTimer.Call(h, 4, 10, 0)
	}
}

// selTick avanza las animaciones; devuelve false cuando han terminado.
func selTick() bool {
	defer func() { qd.lastTick = time.Now() }()
	busy := false
	el := time.Since(qd.openedAt).Seconds()
	if qd.reduced {
		qd.alpha = 1
	} else if qd.alpha < 1 {
		qd.alpha = math.Min(1, el/0.16)
		busy = true
	}
	// Aparición escalonada de las tarjetas
	if !qd.reduced && el < 0.06+float64(len(selTiles))*0.016+0.3 {
		busy = true
	}
	// Destello al pulsar y aviso de las acciones que piden confirmación
	if time.Since(selFlashAt) < 350*time.Millisecond || selArmed != "" {
		busy = true
	}
	if selIndex >= 0 && selIndex < len(selTiles) {
		r := selTiles[selIndex].r
		t := [4]float64{float64(r.Left), float64(r.Top), float64(r.Right - r.Left), float64(r.Bottom - r.Top)}
		if !qd.hlValid || qd.reduced {
			qd.hl, qd.hlValid = t, true
		}
		// avance según el tiempo real (igual de suave aunque un fotograma tarde más)
		dt := math.Min(0.1, time.Since(qd.lastTick).Seconds())
		k := 1 - math.Pow(1-0.3, dt/0.016)
		for i := range qd.hl {
			d := t[i] - qd.hl[i]
			if math.Abs(d) > 0.4 {
				qd.hl[i] += d * k
				busy = true
			} else {
				qd.hl[i] = t[i]
			}
		}
	}
	return busy
}

// selRender pinta un fotograma y lo entrega a la ventana. Devuelve true si
// queda animación pendiente.
func selRender(h uintptr) bool {
	if !qd.ready {
		return false
	}
	busy := selTick()
	if busy {
		selAnimate(h)
	}
	W, H := selW, selH
	var bmp uintptr
	gpCreateBitmapFromScan0.Call(uintptr(W), uintptr(H), uintptr(W*4), 0xE200B, qd.bits, uintptr(unsafe.Pointer(&bmp)))
	if bmp == 0 {
		qlog("GdipCreateBitmapFromScan0 falló")
		qmenuFree()
		procSetLayeredWindowAttributes.Call(h, 0, 246, lwaAlpha)
		win.ProcInvalidateRect.Call(h, 0, 0)
		return false
	}
	t0 := time.Now()
	paint := func(layer int) {
		var g uintptr
		gpGetImageGraphics.Call(bmp, uintptr(unsafe.Pointer(&g)))
		setQuality(g)
		v := selBuildView()
		qmDrawLayer(&gdiPainter{c: canvas{g}, alpha: 1}, v, &selLayout, layer)
		gpDeleteGraphics.Call(g)
	}
	el := time.Since(qd.openedAt).Seconds()
	introDone := qd.reduced || (qd.alpha >= 1 && el > 0.06+float64(len(selTiles))*0.016+0.3)
	if len(qd.base) == 0 {
		// Primer fotograma (aún invisible): se prepara ya la base para que
		// no haya ningún tirón al terminar la entrada.
		buf := unsafe.Slice((*byte)(unsafe.Pointer(qd.bits)), W*H*4)
		paint(qlBase)
		qd.base = append(qd.base[:0], buf...)
		qd.baseKey = qmViewKey(selBuildView(), &selLayout)
	}
	if !introDone {
		// Entrada: todo junto, sin sombras costosas, para que vaya fluida.
		qmFast = true
		paint(qlAll)
		qmFast = false
	} else {
		// Después: la base estática se pinta una sola vez y en cada fotograma
		// solo se copia y se dibuja lo que cambia (foco, ratón, barra).
		buf := unsafe.Slice((*byte)(unsafe.Pointer(qd.bits)), W*H*4)
		if key := qmViewKey(selBuildView(), &selLayout); key != qd.baseKey || len(qd.base) != len(buf) {
			paint(qlBase)
			qd.base = append(qd.base[:0], buf...)
			qd.baseKey = key
		} else {
			copy(buf, qd.base)
		}
		paint(qlDynamic)
	}
	if startArgs.testMenu {
		if d := time.Since(t0); d > 20*time.Millisecond {
			qlog("fotograma lento: %v (entrada %v)", d, !introDone)
		}
	}
	if name, _ := testCapture.Load().(string); name != "" && qd.alpha >= 1 && !busy {
		// Modo de prueba: guarda el fotograma para poder revisarlo.
		testCapture.Store("")
		png := win.MustGUID("{557CF406-1A04-11D3-9A73-0000F81EF32E}")
		fp := win.Str(filepath.Join(dataDir(), name))
		r, _, _ := gpSaveImageToFile.Call(bmp, uintptr(unsafe.Pointer(fp)), uintptr(unsafe.Pointer(&png)), 0)
		runtime.KeepAlive(fp)
		qlog("captura %s guardada (estado %d), fotograma en %v", name, r, time.Since(t0))
	}
	gpDisposeImage.Call(bmp)

	scr, _, _ := procGetDC.Call(0)
	pos := win.Point{X: int32(selX), Y: int32(selY)}
	size := struct{ CX, CY int32 }{int32(W), int32(H)}
	src := win.Point{}
	ease := 1 - math.Pow(1-qd.alpha, 3)
	// BLENDFUNCTION: AC_SRC_OVER, 0, opacidad, AC_SRC_ALPHA
	blend := [4]byte{0, 0, uint8(ease * 255), 1}
	ok, _, e := procUpdateLayeredWindow.Call(h, scr, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), qd.dc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2 /*ULW_ALPHA*/)
	procReleaseDC.Call(0, scr)
	if ok == 0 {
		// Si Windows no acepta este modo de dibujo, se vuelve al clásico
		// (nunca debe quedar un menú invisible).
		qlog("UpdateLayeredWindow falló: %v (pos %d,%d tamaño %dx%d)", e, selX, selY, W, H)
		qmenuFree()
		procSetLayeredWindowAttributes.Call(h, 0, 246, lwaAlpha)
		win.ProcInvalidateRect.Call(h, 0, 0)
		return false
	}
	return busy
}

func spanishDate(t time.Time) string {
	days := []string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}
	months := []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	d := days[t.Weekday()]
	return strings.ToUpper(d[:1]) + d[1:] + ", " + itoa(t.Day()) + " de " + months[t.Month()-1]
}

// qlog guarda un diagnóstico del menú rápido (para poder arreglar fallos).
func qlog(format string, args ...interface{}) {
	f, err := os.OpenFile(filepath.Join(dataDir(), "menu-rapido-diagnostico.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

// ---------------------------------------------------------------------------
// Pintor GDI+ del diseño (qmenu_design.go)

type gdiPainter struct {
	c     canvas
	alpha float64
}

func (p *gdiPainter) col(c uint32) uint32 {
	if p.alpha >= 1 {
		return c
	}
	return withAlpha(c, uint8(float64(c>>24)*math.Max(0, p.alpha)))
}

func (p *gdiPainter) SetAlpha(a float64) { p.alpha = a }

func (p *gdiPainter) Backdrop() {
	if qd.bg != 0 {
		gpDrawImageRectI.Call(p.c.g, qd.bg, 0, 0, uintptr(selW), uintptr(selH))
	} else {
		gpClear.Call(p.c.g, uintptr(argb(255, 8, 10, 16)))
	}
}

func (p *gdiPainter) FillRound(x, y, w, h, r float64, c uint32) {
	if r <= 0.01 {
		var b uintptr
		gpCreateSolidFill.Call(uintptr(p.col(c)), uintptr(unsafe.Pointer(&b)))
		gpFillRect.Call(p.c.g, b, f32(x), f32(y), f32(w), f32(h))
		gpDeleteBrush.Call(b)
		return
	}
	p.c.fillRound(x, y, w, h, r, p.col(c))
}

func (p *gdiPainter) Grad(x, y, w, h, r float64, c1, c2 uint32, vertical bool) {
	if r <= 0.01 {
		rect := gpRectF{float32(x), float32(y - 1), float32(w), float32(h + 2)}
		if !vertical {
			rect = gpRectF{float32(x - 1), float32(y), float32(w + 2), float32(h)}
		}
		mode := 0
		if vertical {
			mode = 1
		}
		var b uintptr
		gpCreateLineBrushRect.Call(uintptr(unsafe.Pointer(&rect)), uintptr(p.col(c1)), uintptr(p.col(c2)), uintptr(mode), 0, uintptr(unsafe.Pointer(&b)))
		gpFillRect.Call(p.c.g, b, f32(x), f32(y), f32(w), f32(h))
		gpDeleteBrush.Call(b)
		return
	}
	p.c.gradRound(x, y, w, h, r, p.col(c1), p.col(c2), vertical)
}

func (p *gdiPainter) StrokeRound(x, y, w, h, r, width float64, c uint32) {
	p.c.strokeRound(x, y, w, h, r, width, p.col(c))
}

func (p *gdiPainter) Glow(x, y, w, h, r, size float64, c uint32) {
	if qmFast {
		return
	}
	p.c.glow(x, y, w, h, r, size, p.col(c), 1)
}

func (p *gdiPainter) Radial(cx, cy, rx, ry float64, c uint32) { p.c.radial(cx, cy, rx, ry, p.col(c)) }

func (p *gdiPainter) Circle(cx, cy, rad float64, c uint32) { p.c.fillCircle(cx, cy, rad, p.col(c)) }

func (p *gdiPainter) Clip(x, y, w, h, r float64) {
	if r < 0.5 {
		gpSetClipRect.Call(p.c.g, f32(x), f32(y), f32(w), f32(h), 0)
		return
	}
	path := p.c.roundPath(x, y, w, h, r)
	gpSetClipPath.Call(p.c.g, path, 0)
	gpDeletePath.Call(path)
}

func (p *gdiPainter) Unclip() { gpResetClip.Call(p.c.g) }

func (p *gdiPainter) font(f qmFont) gpFont {
	f.Px = math.Round(f.Px*2) / 2
	if qd.fonts == nil {
		qd.fonts = map[qmFont]gpFont{}
	}
	if g, ok := qd.fonts[f]; ok {
		return g
	}
	var g gpFont
	switch {
	case f.Icon:
		g = newFont(iconFaces, f.Px, false)
	case f.Weight >= 700:
		g = newFont(uiFaces, f.Px, true)
	case f.Weight >= 600:
		g = newFont([]string{"Segoe UI Variable Display Semibold", "Segoe UI Semibold", "Segoe UI"}, f.Px, false)
	case f.Weight > 0 && f.Weight <= 300:
		g = newFont([]string{"Segoe UI Variable Display Light", "Segoe UI Light", "Segoe UI"}, f.Px, false)
	default:
		g = newFont(textFaces, f.Px, false)
	}
	qd.fonts[f] = g
	return g
}

func (p *gdiPainter) Text(s string, f qmFont, x, y, w, h float64, c uint32, align, valign int) {
	p.c.text(s, p.font(f), x, y, w, h, p.col(c), align, valign)
}

func (p *gdiPainter) Measure(s string, f qmFont) float64 { return p.c.measure(s, p.font(f)) }

func (p *gdiPainter) AppIcon(x, y, s float64) bool {
	if qd.appIcon == 0 {
		return false
	}
	gpDrawImageRectI.Call(p.c.g, qd.appIcon, uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(s)), uintptr(int32(s)))
	return true
}

// Image dibuja el icono de un programa (se extrae una vez y se guarda).
func (p *gdiPainter) Image(path string, x, y, s float64) bool {
	if path == "" {
		return false
	}
	if qd.icons == nil {
		qd.icons = map[string]uintptr{}
	}
	bmp, ok := qd.icons[path]
	if !ok {
		if hi := exeIcon(path, int(math.Max(32, math.Min(256, s*1.25)))); hi != 0 {
			gpCreateBitmapFromHICON.Call(hi, uintptr(unsafe.Pointer(&bmp)))
			procDestroyIcon.Call(hi)
		}
		qd.icons[path] = bmp
	}
	if bmp == 0 {
		return false
	}
	gpDrawImageRectI.Call(p.c.g, bmp, uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(s)), uintptr(int32(s)))
	return true
}

// drawQuickMenu pinta el menú con el diseño común.
func drawQuickMenu(c canvas) {
	v := selBuildView()
	qmDraw(&gdiPainter{c: c, alpha: 1}, v, &selLayout)
}

var (
	procTimeBeginPeriod = windows.NewLazySystemDLL("winmm.dll").NewProc("timeBeginPeriod")
	procTimeEndPeriod   = windows.NewLazySystemDLL("winmm.dll").NewProc("timeEndPeriod")
	hiRes               bool
)

// hiResTimer pide al sistema temporizadores de 1 ms mientras hay animación
// (sin esto Windows agrupa los avisos cada ~16-32 ms y se notan tirones).
func hiResTimer(on bool) {
	if on == hiRes {
		return
	}
	hiRes = on
	if on {
		procTimeBeginPeriod.Call(1)
	} else {
		procTimeEndPeriod.Call(1)
	}
}
