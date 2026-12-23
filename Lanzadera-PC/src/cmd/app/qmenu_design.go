package main

// Diseño del menú rápido: disposición y dibujo independientes del sistema.
// Windows lo pinta con GDI+ (selector_draw.go) y, al desarrollar, se puede
// previsualizar en otro sistema con el mismo código (qmenu_preview_linux.go).
//
// Dirección artística: centro de control nocturno. Negro azulado profundo,
// luz ambiental violeta y azul, superficies en capas, tarjetas tipo «bento»
// de distintos tamaños agrupadas por función, modos de pantalla como
// tarjetas protagonistas a la izquierda y una cápsula de controles abajo.
// Todas las medidas se expresan en U = 1 % del alto de la pantalla.

import (
	"fmt"
	"math"
	"strings"
)

// ---------------------------------------------------------------------------
// Colores

func argb(a, r, g, b uint8) uint32 { return uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b) }

func withAlpha(c uint32, a uint8) uint32 { return c&0x00FFFFFF | uint32(a)<<24 }

// mix mezcla dos colores ARGB (t = 0 → a, 1 → b).
func mix(a, b uint32, t float64) uint32 {
	ch := func(x uint32, s uint) float64 { return float64((x >> s) & 0xFF) }
	m := func(s uint) uint32 { return uint32(math.Round(ch(a, s)*(1-t)+ch(b, s)*t)) & 0xFF }
	return m(24)<<24 | m(16)<<16 | m(8)<<8 | m(0)
}

const (
	alNear   = 0
	alCenter = 1
	alFar    = 2
)

var (
	qcWhite  = argb(255, 255, 255, 255)
	qcBlack  = argb(255, 0, 0, 0)
	qcText   = argb(255, 238, 241, 248)
	qcSub    = argb(255, 160, 168, 190)
	qcDim    = argb(255, 112, 120, 142)
	qcGreen  = argb(255, 64, 214, 136)
	qcRed    = argb(255, 255, 98, 112)
	qcAmber  = argb(255, 255, 182, 72)
	qcBlue   = argb(255, 78, 150, 255)
	qcTeal   = argb(255, 44, 202, 186)
	qcSurfT  = argb(255, 27, 30, 44) // superficie (arriba)
	qcSurfB  = argb(255, 17, 19, 29) // superficie (abajo)
	qcBorder = argb(20, 255, 255, 255)
)

// Iconos (Segoe Fluent Icons / Segoe MDL2 Assets).
const (
	icMouse     = 0xE962
	icGame      = 0xE7FC
	icKeyboard  = 0xE765
	icSpeaker   = 0xE7F5
	icMic       = 0xE720
	icVolDown   = 0xE993
	icVolUp     = 0xE995
	icMute      = 0xE74F
	icVolume    = 0xE767
	icCamera    = 0xE722
	icTaskView  = 0xE7C4
	icHome      = 0xE80F
	icClose     = 0xE8BB
	icUndo      = 0xE7A7
	icMoon      = 0xE708
	icPower     = 0xE7E8
	icChevron   = 0xE76C
	icPC        = 0xE977
	icTV        = 0xE7F4
	icMulti     = 0xE8A9
	icCheck     = 0xE73E
	icHeadphone = 0xE7F6
	icMixer     = 0xE9E9 // Equalizer
	icSpeed     = 0xEC4A // SpeedHigh
)

// ---------------------------------------------------------------------------
// Pintor: lo implementa cada sistema.

type qmFont struct {
	Px     float64
	Weight int  // 300 fina, 400 normal, 600 seminegrita, 700 negrita
	Icon   bool // fuente de iconos
}

type qmPainter interface {
	SetAlpha(a float64) // multiplica la opacidad de todo lo que se pinte después
	Backdrop()          // fondo ya preparado (captura desenfocada + ambiente)
	FillRound(x, y, w, h, r float64, c uint32)
	Grad(x, y, w, h, r float64, c1, c2 uint32, vertical bool)
	StrokeRound(x, y, w, h, r, width float64, c uint32)
	Glow(x, y, w, h, r, size float64, c uint32)
	Radial(cx, cy, rx, ry float64, c uint32)
	Circle(cx, cy, rad float64, c uint32)
	Clip(x, y, w, h, r float64)
	Unclip()
	Text(s string, f qmFont, x, y, w, h float64, c uint32, align, valign int)
	Measure(s string, f qmFont) float64
	AppIcon(x, y, s float64) bool
	Image(path string, x, y, s float64) bool // icono de un programa
}

// ---------------------------------------------------------------------------
// Modelo de lo que se ve

type qmMode struct {
	Name, Hotkey string
	Color        uint32
	Desc         [2]string
	Active       bool
}

type qmAct struct {
	ID, Label, Sub, Verb, Group string
	Icon                        rune
	SubCol                      uint32 // 0: color normal
	Toggle, On                  bool   // tiene estado encendido/apagado
	Danger, Armed               bool
	Chevron                     bool // abre una lista
	// Mezclador
	Slider  bool   // tarjeta con control deslizante (izquierda/derecha = volumen)
	Level   int    // 0-100
	Muted   bool   // silenciada
	Playing bool   // está sonando ahora
	Note    string // limitación (p. ej. no se puede controlar)
	Img     string // ruta del programa para su icono
}

type qmPill struct {
	Text string
	Col  uint32
}

type qmView struct {
	W, H       float64
	Accent     uint32
	Sub        string // "" | "out" | "in"
	Modes      []qmMode
	Acts       []qmAct
	Volume     int // -1 desconocido
	Muted      bool
	Clock      string
	Date       string
	Pills      []qmPill
	MouseOn    bool
	Focus      int
	Hover      int
	Flash      int
	FlashT     float64 // 1 → 0 mientras dura el destello
	Alpha      float64 // aparición de la ventana (0..1)
	Elapsed    float64 // segundos desde que se abrió
	Pulse      float64 // 0..1, para la confirmación pendiente
	HL         [4]float64
	HLValid    bool
	Reduced    bool
	ActiveName string
	ActiveCol  uint32
	Note       string // aviso bajo el contenido (encima de la barra)
	Edit       bool   // la tarjeta enfocada se está ajustando (izquierda/derecha = volumen)
	OutName    string // salida de sonido activa
}

const (
	qkMode = iota
	qkHero
	qkWide
	qkSquare
	qkSlider // tarjeta de volumen del mezclador
	qkMeter  // medidor de volumen que abre el mezclador
)

type qmRect struct{ X, Y, W, H float64 }

type qmTile struct {
	Hidden bool // en otra página de la lista (no se dibuja)
	R      qmRect
	Mode   int // índice en Modes o -1
	Act    int // índice en Acts o -1
	Kind   int
	Order  int
}

type qmGroup struct {
	Key, Title string
	R          qmRect // zona de la etiqueta
}

type qmLayout struct {
	U      float64
	Tiles  []qmTile
	Groups []qmGroup
	Meter  qmRect
	Left   qmRect // columna general (x, ancho)
	Side   bool   // modos a la izquierda (pantallas anchas)
	// Mezclador
	List      qmRect  // zona visible de la lista de programas
	Scroll    float64 // página actual (para saber si hay que repintar)
	Page      int
	Pages     int
	Empty     qmRect // estado vacío
	AppsFirst int    // índice de la primera tarjeta de programa
}

func qmGroupColor(g string, acc uint32) uint32 {
	switch g {
	case "ctl":
		return mix(acc, argb(255, 150, 110, 255), 0.35)
	case "aud", "dev":
		return qcBlue
	case "desk":
		return qcTeal
	case "sys":
		return qcAmber
	case "mixg":
		return qcBlue
	case "mixa":
		return mix(acc, argb(255, 150, 110, 255), 0.35)
	}
	return acc
}

var qmGroupTitles = map[string]string{"ctl": "CONTROL", "aud": "AUDIO", "desk": "ESCRITORIO", "sys": "SISTEMA"}
var qmGroupIcons = map[string]rune{"ctl": icGame, "aud": icVolume, "desk": icTaskView, "sys": icPower, "mixg": icVolume, "mixa": icMixer}

func qmModeIcon(name string) rune {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "tv") || strings.Contains(n, "tele") || strings.Contains(n, "sof") || strings.Contains(n, "sal"):
		return icTV
	case strings.Contains(n, "complet") || strings.Contains(n, "todo") || strings.Contains(n, "todas") || strings.Contains(n, "full") || strings.Contains(n, "panor"):
		return icMulti
	case strings.Contains(n, "juego") || strings.Contains(n, "gaming"):
		return icGame
	}
	return icPC
}

// ---------------------------------------------------------------------------
// Disposición

func qmDoLayout(v *qmView) qmLayout {
	W, H := v.W, v.H
	U := H / 100
	L := qmLayout{U: U}
	cw := math.Min(W-10*U, 200*U)
	cx := (W - cw) / 2
	L.Left = qmRect{cx, 0, cw, H}
	top, bottom := 17.5*U, 88*U
	avail := bottom - top

	order := 0
	add := func(r qmRect, mode, act, kind int) {
		L.Tiles = append(L.Tiles, qmTile{R: r, Mode: mode, Act: act, Kind: kind, Order: order})
		order++
	}

	if v.Sub == "mix" {
		qmLayoutMix(v, &L, add, W, H, U, cx, cw)
		return L
	}
	// Submenú de dispositivos de audio: lista de tarjetas anchas.
	if v.Sub != "" {
		n := len(v.Acts)
		cols := 2
		if n > 6 {
			cols = 3
		}
		if n <= 3 {
			cols = 1
		}
		g := 1.8 * U
		th := 11 * U
		lw := math.Min(cw, float64(cols)*62*U+float64(cols-1)*g)
		rows := (n + cols - 1) / cols
		for k := 0; k < 8 && float64(rows)*(th+g)+4*U > avail; k++ {
			th *= 0.9
		}
		x0 := (W - lw) / 2
		tw := (lw - float64(cols-1)*g) / float64(cols)
		total := 4.4*U + float64(rows)*th + float64(rows-1)*g
		y0 := top + math.Max(0, (avail-total)/2)
		L.Groups = append(L.Groups, qmGroup{Key: "dev", R: qmRect{x0, y0, lw, 3.4 * U}})
		for i := range v.Acts {
			add(qmRect{x0 + float64(i%cols)*(tw+g), y0 + 4.4*U + float64(i/cols)*(th+g), tw, th}, -1, i, qkWide)
		}
		return L
	}

	groups := map[string][]int{}
	for i, a := range v.Acts {
		groups[a.Group] = append(groups[a.Group], i)
	}
	nModes := len(v.Modes)
	side := W/H >= 1.5 && nModes > 0
	// Medidas del «bento» de acciones para una escala s.
	lab := func(s float64) float64 { return 4.2 * U * s }
	g := func(s float64) float64 { return 1.7 * U * s }
	t := func(s float64) float64 { return 13.2 * U * s }  // alto de fila (control/audio)
	t2 := func(s float64) float64 { return 15.5 * U * s } // alto de fila (escritorio/sistema)
	bentoH := func(s float64) float64 { return lab(s) + 2*t(s) + g(s) + 3.2*U*s + lab(s) + t2(s) }

	modesW := 0.0
	bx, bw := cx, cw
	if side {
		modesW = math.Max(48*U, math.Min(cw*0.275, 60*U))
		bx = cx + modesW + 3.2*U
		bw = cw - modesW - 3.2*U
	}
	modesRowH := func(s float64) float64 {
		if side || nModes == 0 {
			return 0
		}
		rows := math.Ceil(float64(nModes) / 3)
		return lab(s) + rows*15*U*s + (rows-1)*g(s) + 3.2*U*s
	}
	// Elegir la escala: que quepa en alto y que las tarjetas cuadradas lo sean.
	s := 1.3
	for k := 0; k < 40; k++ {
		fitH := bentoH(s)+modesRowH(s) <= avail
		nd, ns := float64(len(groups["desk"])), float64(len(groups["sys"]))
		tw := (bw - 3.2*U*s - (nd-1)*g(s) - math.Max(0, ns-1)*g(s)) / math.Max(1, nd+ns)
		fitW := tw >= t2(s)*0.92 && (bw*0.46-g(s))*0.38 >= 15*U*s
		if fitH && fitW {
			break
		}
		s *= 0.96
	}
	contentH := bentoH(s) + modesRowH(s)
	y := top + math.Max(0, (avail-contentH)/2)

	// Modos de pantalla
	if nModes > 0 {
		if side {
			L.Groups = append(L.Groups, qmGroup{Key: "modes", Title: "MODO DE PANTALLA", R: qmRect{cx, y, modesW, 3.4 * U * s}})
			mh := (bentoH(s) - lab(s) - float64(nModes-1)*g(s)) / float64(nModes)
			mh = math.Min(mh, 26*U*s)
			for i := range v.Modes {
				add(qmRect{cx, y + lab(s) + float64(i)*(mh+g(s)), modesW, mh}, i, -1, qkMode)
			}
		} else {
			L.Groups = append(L.Groups, qmGroup{Key: "modes", Title: "MODO DE PANTALLA", R: qmRect{cx, y, cw, 3.4 * U * s}})
			cols := nModes
			if cols > 3 {
				cols = 3
			}
			mw := (cw - float64(cols-1)*g(s)) / float64(cols)
			mh := 15 * U * s
			for i := range v.Modes {
				add(qmRect{cx + float64(i%cols)*(mw+g(s)), y + lab(s) + float64(i/cols)*(mh+g(s)), mw, mh}, i, -1, qkMode)
			}
			y += modesRowH(s)
		}
	}

	// Fila 1: Control (tarjeta protagonista + pila) y Audio.
	gs, ts := g(s), t(s)
	half := (bw - 3.2*U*s) * 0.46
	ctl := groups["ctl"]
	if len(ctl) > 0 {
		L.Groups = append(L.Groups, qmGroup{Key: "ctl", Title: qmGroupTitles["ctl"], R: qmRect{bx, y, half, 3.4 * U * s}})
		ay := y + lab(s)
		A := 2*ts + gs
		heroW := (half - gs) * 0.38
		var rest []int
		hero := -1
		for _, i := range ctl {
			if v.Acts[i].ID == "mouse" && hero < 0 {
				hero = i
			} else {
				rest = append(rest, i)
			}
		}
		if hero < 0 {
			hero, rest = rest[0], rest[1:]
		}
		if len(rest) == 0 {
			heroW = half
		}
		add(qmRect{bx, ay, heroW, A}, -1, hero, qkHero)
		if n := float64(len(rest)); n > 0 {
			rh := (A - (n-1)*gs) / n
			for k, i := range rest {
				add(qmRect{bx + heroW + gs, ay + float64(k)*(rh+gs), half - heroW - gs, rh}, -1, i, qkWide)
			}
		}
	}
	if aud := groups["aud"]; len(aud) > 0 {
		ax := bx + half + 3.2*U*s
		aw := bw - half - 3.2*U*s
		if len(ctl) == 0 {
			ax, aw = bx, bw
		}
		L.Groups = append(L.Groups, qmGroup{Key: "aud", Title: qmGroupTitles["aud"], R: qmRect{ax, y, aw, 3.4 * U * s}})
		ay := y + lab(s)
		var wide []int
		down, up, mute := -1, -1, -1
		for _, i := range aud {
			switch v.Acts[i].ID {
			case "voldown":
				down = i
			case "volup":
				up = i
			case "mute":
				mute = i
			case "mixer":
			default:
				wide = append(wide, i)
			}
		}
		// Primera fila: [ Sonido ] [ Micrófono ]
		if n := float64(len(wide)); n > 0 {
			ww := (aw - (n-1)*gs) / n
			for k, i := range wide {
				add(qmRect{ax + float64(k)*(ww+gs), ay, ww, ts}, -1, i, qkWide)
			}
		}
		// Segunda fila: [ Mezclador (ancha) ] [ − ] [ + ] [ Silenciar ]
		ry := ay + ts + gs
		nb := ts * 0.7
		mixer := -1
		for _, i := range aud {
			if v.Acts[i].ID == "mixer" {
				mixer = i
			}
		}
		end := ax + aw
		var tail []int
		for _, i := range []int{down, up, mute} {
			if i >= 0 {
				tail = append(tail, i)
				end -= nb + gs
			}
		}
		if mute >= 0 {
			end -= ts * 0.12 // «Silenciar» un poco más ancha
		}
		if mixer >= 0 && len(tail) > 0 {
			// el mezclador ocupa media fila, como Sonido y Micrófono
			end = ax + (aw-gs)/2
			nb = (ax + aw - end - float64(len(tail))*gs) / float64(len(tail))
		}
		if mixer >= 0 {
			add(qmRect{ax, ry, end - ax, ts}, -1, mixer, qkMeter)
		} else {
			L.Meter = qmRect{ax, ry, end - ax, ts}
		}
		x := end + gs
		for k, i := range tail {
			w := nb
			if k == len(tail)-1 {
				w = ax + aw - x
			}
			add(qmRect{x, ry, w, ts}, -1, i, qkSquare)
			x += w + gs
		}
	}
	y += lab(s) + 2*ts + gs + 3.2*U*s

	// Fila 2: Escritorio y Sistema
	desk, sys := groups["desk"], groups["sys"]
	nd, ns := float64(len(desk)), float64(len(sys))
	if nd+ns > 0 {
		blockGap := 3.2 * U * s
		if nd == 0 || ns == 0 {
			blockGap = 0
		}
		tw := (bw - blockGap - math.Max(0, nd-1)*gs - math.Max(0, ns-1)*gs) / (nd + ns)
		x := bx
		for _, key := range []string{"desk", "sys"} {
			ids := groups[key]
			if len(ids) == 0 {
				continue
			}
			n := float64(len(ids))
			pw := n*tw + (n-1)*gs
			L.Groups = append(L.Groups, qmGroup{Key: key, Title: qmGroupTitles[key], R: qmRect{x, y, pw, 3.4 * U * s}})
			for k, i := range ids {
				add(qmRect{x + float64(k)*(tw+gs), y + lab(s), tw, t2(s)}, -1, i, qkSquare)
			}
			x += pw + blockGap
		}
	}
	L.Side = side
	return L
}

// ---------------------------------------------------------------------------
// Dibujo

func qmEase(t float64) float64 {
	t = math.Max(0, math.Min(1, t))
	return 1 - math.Pow(1-t, 3)
}

// qmIntro: 0 → 1 según aparece cada tarjeta (escalonado).
func qmIntro(v *qmView, order int) float64 {
	if v.Reduced {
		return 1
	}
	return qmEase((v.Elapsed - 0.06 - float64(order)*0.016) / 0.26)
}

// qmBackdrop pinta la atmósfera del fondo (se compone una vez al abrir).
func qmBackdrop(p qmPainter, W, H float64, acc uint32) {
	violet := mix(acc, argb(255, 140, 92, 255), 0.5)
	p.Radial(W*0.12, -H*0.08, W*0.62, H*0.72, withAlpha(violet, 92))
	p.Radial(W*0.98, H*1.08, W*0.6, H*0.7, argb(70, 40, 108, 255))
	p.Radial(W*0.55, H*0.42, W*0.5, H*0.42, argb(22, 96, 110, 255))
	p.Radial(W*0.82, H*0.1, W*0.3, H*0.3, argb(26, 70, 160, 255))
	// Horizonte: una franja de luz muy tenue bajo la cabecera
	p.Radial(W*0.5, H*0.155, W*0.55, H*0.02, argb(26, 170, 160, 255))
}

// Capas de dibujo: todo junto (entrada animada), solo la base estática
// (se guarda y se reutiliza) o solo lo que cambia en cada fotograma (foco,
// ratón encima, confirmación pendiente, destello y barra inferior).
const (
	qlAll = iota
	qlBase
	qlDynamic
)

// qmFast: sin sombras ni halos costosos (mientras dura la entrada).
var qmFast bool

func qmDraw(p qmPainter, v *qmView, L *qmLayout) { qmDrawLayer(p, v, L, qlAll) }

func qmDrawLayer(p qmPainter, v *qmView, L *qmLayout, layer int) {
	W, H := v.W, v.H
	U := L.U
	acc := v.Accent
	p.SetAlpha(1)
	ease := qmEase(v.Alpha)
	lift := (1 - ease) * 1.2 * U
	if layer != qlAll {
		lift = 0
	}
	if layer == qlDynamic {
		qmDrawTiles(p, v, L, layer, lift, U, acc)
		qmDrawHints(p, v, L, W, H, U, acc)
		return
	}
	p.Backdrop()

	cx, cw := L.Left.X, L.Left.W
	right := cx + cw

	// ------------------------------------------------------------ Cabecera
	hy := 4.6*U - lift
	logo := 8 * U
	p.Glow(cx, hy, logo, logo, logo*0.3, 2.6*U, withAlpha(acc, 120))
	// El icono de Lanzadera ya trae su propio fondo redondeado.
	if !p.AppIcon(cx, hy, logo) {
		p.Grad(cx, hy, logo, logo, logo*0.3, mix(acc, qcWhite, 0.12), mix(acc, argb(255, 30, 60, 200), 0.55), true)
		p.Text(string(rune(icGame)), qmFont{Px: 3.6 * U, Icon: true}, cx, hy, logo, logo, qcWhite, alCenter, alCenter)
	}
	tx := cx + logo + 2.2*U
	title := "Menú rápido"
	switch v.Sub {
	case "mix":
		title = "Mezclador de audio"
	case "out":
		title = "Salida de sonido"
	case "in":
		title = "Micrófono"
	}
	p.Text(title, qmFont{Px: 3.7 * U, Weight: 600}, tx, hy-0.4*U, W*0.45, 4.8*U, qcWhite, alNear, alCenter)
	// Estado: modo activo (o instrucción del submenú)
	chip := "Ningún modo activo"
	chipCol := qcDim
	if v.ActiveName != "" {
		chip, chipCol = "Modo activo · "+v.ActiveName, v.ActiveCol
	}
	switch v.Sub {
	case "":
	case "mix":
		chip, chipCol = "Salida: "+v.OutName, qcBlue
		if v.OutName == "" {
			chip = "Volumen de cada programa"
		}
	default:
		chip, chipCol = "Elige un dispositivo · B para volver", acc
	}
	cf := qmFont{Px: 1.75 * U, Weight: 600}
	ch := 3.1 * U
	cy := hy + 4.9*U
	chw := p.Measure(chip, cf) + ch*1.55
	p.FillRound(tx, cy, chw, ch, ch/2, argb(24, 255, 255, 255))
	p.StrokeRound(tx+0.5, cy+0.5, chw-1, ch-1, ch/2, 1, argb(18, 255, 255, 255))
	p.Circle(tx+ch*0.55, cy+ch/2, ch*0.3, withAlpha(chipCol, 70))
	p.Circle(tx+ch*0.55, cy+ch/2, ch*0.16, chipCol)
	p.Text(chip, cf, tx+ch*0.95, cy, chw-ch, ch, qcText, alNear, alCenter)

	// Hora y fecha
	clockF := qmFont{Px: 6.4 * U, Weight: 300}
	p.Text(v.Clock, clockF, right-40*U, hy-1.6*U, 40*U, 7.4*U, qcWhite, alFar, alCenter)
	p.Text(v.Date, qmFont{Px: 1.8 * U, Weight: 400}, right-40*U, hy+5.6*U, 40*U, 2.8*U, qcSub, alFar, alCenter)
	// Estado real (mando, ratón) a la izquierda del reloj
	px := right - p.Measure(v.Clock, clockF) - 2.6*U
	pf := qmFont{Px: 1.45 * U, Weight: 600}
	ph := 3 * U
	for _, pl := range v.Pills {
		w := p.Measure(pl.Text, pf) + ph*1.5
		x := px - w
		y := hy + 2.4*U
		p.FillRound(x, y, w, ph, ph/2, withAlpha(pl.Col, 30))
		p.StrokeRound(x+0.5, y+0.5, w-1, ph-1, ph/2, 1, withAlpha(pl.Col, 64))
		p.Circle(x+ph*0.52, y+ph/2, ph*0.17, pl.Col)
		p.Text(pl.Text, pf, x+ph*0.88, y, w-ph, ph, mix(pl.Col, qcWhite, 0.5), alNear, alCenter)
		px = x - 1.2*U
	}
	// Línea de horizonte
	ly := 14.6*U - lift
	p.Grad(cx, ly, cw/2, 1, 0, argb(0, 255, 255, 255), argb(46, 255, 255, 255), false)
	p.Grad(cx+cw/2, ly, cw/2, 1, 0, argb(46, 255, 255, 255), argb(0, 255, 255, 255), false)

	// ------------------------------------------------------------ Grupos
	for _, gr := range L.Groups {
		r := gr.R
		r.Y -= lift
		gc := qmGroupColor(gr.Key, acc)
		f := qmFont{Px: 1.6 * U, Weight: 700}
		switch gr.Key {
		case "modes":
			p.Text(gr.Title, f, r.X, r.Y, r.W, r.H, qcDim, alNear, alCenter)
		case "dev":
		default:
			p.Text(string(qmGroupIcons[gr.Key]), qmFont{Px: 1.8 * U, Icon: true}, r.X, r.Y, 2.6*U, r.H, gc, alNear, alCenter)
			p.Text(gr.Title, f, r.X+2.9*U, r.Y, r.W, r.H, mix(gc, qcWhite, 0.55), alNear, alCenter)
			// filete de color que acompaña a la etiqueta
			tw := p.Measure(gr.Title, f)
			lx := r.X + 2.9*U + tw + 1.4*U
			if lx < r.X+r.W {
				p.Grad(lx, r.Y+r.H/2, r.X+r.W-lx, 1, 0, withAlpha(gc, 70), withAlpha(gc, 0), false)
			}
		}
	}

	// ------------------------------------------------------------ Volumen
	if L.Meter.W > 0 {
		qmDrawMeter(p, v, L.Meter, lift, acc, L.U, false, false, false)
	}

	qmDrawTiles(p, v, L, layer, lift, U, acc)
	if layer == qlAll {
		qmDrawHints(p, v, L, W, H, U, acc)
	}
}

func qmDrawTiles(p qmPainter, v *qmView, L *qmLayout, layer int, lift, U float64, acc uint32) {
	for i, t := range L.Tiles {
		sel := i == v.Focus
		hov := i == v.Hover && !sel
		armed := t.Act >= 0 && v.Acts[t.Act].Armed
		flash := i == v.Flash && v.FlashT > 0
		switch layer {
		case qlBase:
			sel, hov = false, false
		case qlDynamic:
			if !sel && !hov && !armed && !flash {
				continue
			}
		}
		in := 1.0
		if layer == qlAll {
			in = qmIntro(v, t.Order)
		}
		if t.Hidden {
			continue
		}
		r := t.R
		r.Y += -lift + (1-in)*2.2*U
		p.SetAlpha(in)
		if sel {
			// el foco sigue a la tarjeta con una animación suave
			hr := r
			if v.HLValid {
				hr = qmRect{v.HL[0], v.HL[1] - lift, v.HL[2], v.HL[3]}
			}
			grow := 0.018 * math.Min(hr.W, hr.H*2)
			hr = qmRect{hr.X - grow, hr.Y - grow, hr.W + 2*grow, hr.H + 2*grow}
			qmFocus(p, hr, qmRadius(t.Kind, U)+grow, acc)
			d := 0.018 * math.Min(r.W, r.H*2)
			r = qmRect{r.X - d, r.Y - d, r.W + 2*d, r.H + 2*d}
		}
		switch t.Kind {
		case qkMode:
			qmDrawMode(p, v, &v.Modes[t.Mode], r, sel, hov, U)
		case qkSlider:
			qmDrawSlider(p, v, &v.Acts[t.Act], r, sel, hov, sel && v.Edit, U, acc)
		case qkMeter:
			qmDrawMeter(p, v, r, 0, acc, U, true, sel, hov)
		default:
			qmDrawAct(p, v, &v.Acts[t.Act], t.Kind, r, sel, hov, U, acc)
		}
		if flash && layer != qlBase {
			p.FillRound(r.X, r.Y, r.W, r.H, qmRadius(t.Kind, U), argb(uint8(110*v.FlashT), 255, 255, 255))
		}
	}
	if layer != qlDynamic {
		qmDrawMixExtras(p, v, L, U)
	}
	p.SetAlpha(1)
}

func qmRadius(kind int, U float64) float64 {
	switch kind {
	case qkMode, qkHero:
		return 2.2 * U
	}
	return 1.8 * U
}

// qmFocus: el foco del mando — halo del color de acento y doble filo.
func qmFocus(p qmPainter, r qmRect, rad float64, acc uint32) {
	c := mix(acc, qcWhite, 0.18)
	p.Glow(r.X, r.Y, r.W, r.H, rad, r.H*0.16+8, withAlpha(c, 150))
	p.StrokeRound(r.X-2, r.Y-2, r.W+4, r.H+4, rad+2, 3.2, mix(acc, qcWhite, 0.45))
}

// qmSurface: la superficie común de todas las tarjetas.
func qmSurface(p qmPainter, r qmRect, rad float64, tint uint32, tintAmt float64, sel, hov bool) {
	// sombra ambiental
	if !qmFast {
		p.Glow(r.X, r.Y+r.H*0.04, r.W, r.H, rad, r.H*0.12, argb(120, 0, 0, 0))
	}
	t1, t2 := mix(qcSurfT, tint, tintAmt), mix(qcSurfB, tint, tintAmt*0.5)
	if hov {
		t1, t2 = mix(t1, qcWhite, 0.1), mix(t2, qcWhite, 0.06)
	}
	if sel {
		t1, t2 = mix(argb(255, 44, 46, 70), tint, 0.22), mix(argb(255, 26, 28, 44), tint, 0.1)
	}
	p.Grad(r.X, r.Y, r.W, r.H, rad, t1, t2, true)
	// brillo superior tipo lacado
	p.Grad(r.X+1, r.Y+1, r.W-2, r.H*0.5, rad, argb(16, 255, 255, 255), argb(0, 255, 255, 255), true)
	p.FillRound(r.X+rad, r.Y+0.5, r.W-2*rad, 1, 0.5, argb(48, 255, 255, 255))
}

func qmBadge(p qmPainter, cx, cy, s float64, icon rune, gc uint32, lit, sel bool, warn uint32) {
	rad := s * 0.32
	if warn != 0 {
		gc = warn
	}
	if lit {
		p.Glow(cx-s/2, cy-s/2, s, s, rad, s*0.4, withAlpha(gc, 110))
		p.Grad(cx-s/2, cy-s/2, s, s, rad, mix(gc, qcWhite, 0.18), mix(gc, qcBlack, 0.28), true)
		p.Text(string(icon), qmFont{Px: s * 0.48, Icon: true}, cx-s, cy-s/2, s*2, s, qcWhite, alCenter, alCenter)
		return
	}
	a1, a2 := uint8(44), uint8(22)
	if sel {
		a1, a2 = 80, 40
	}
	p.Grad(cx-s/2, cy-s/2, s, s, rad, withAlpha(gc, a1), withAlpha(gc, a2), true)
	p.StrokeRound(cx-s/2+0.5, cy-s/2+0.5, s-1, s-1, rad, 1, withAlpha(gc, 50))
	p.Text(string(icon), qmFont{Px: s * 0.48, Icon: true}, cx-s, cy-s/2, s*2, s, mix(gc, qcWhite, 0.55), alCenter, alCenter)
}

func qmDrawMode(p qmPainter, v *qmView, m *qmMode, r qmRect, sel, hov bool, U float64) {
	col := m.Color
	rad := qmRadius(qkMode, U)
	tint := 0.1
	if m.Active {
		tint = 0.2
	}
	qmSurface(p, r, rad, col, tint, sel, hov)
	// luz del color del modo desde la izquierda y marca de agua a la derecha
	p.Clip(r.X, r.Y, r.W, r.H, rad)
	la := uint8(50)
	if m.Active || sel {
		la = 84
	}
	p.Radial(r.X+r.H*0.35, r.Y+r.H*0.45, r.W*0.6, r.H*1.15, withAlpha(col, la))
	ma := uint8(16)
	if m.Active || sel {
		ma = 32
	}
	ic := qmModeIcon(m.Name)
	p.Text(string(ic), qmFont{Px: r.H * 0.95, Icon: true}, r.X+r.W-r.H*1.15, r.Y-r.H*0.05, r.H*1.4, r.H*1.2, withAlpha(col, ma), alCenter, alCenter)
	p.Unclip()
	if m.Active {
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.6, withAlpha(col, 170))
		// barra lateral del modo activo
		p.Glow(r.X+0.9*U, r.Y+r.H*0.22, 0.55*U, r.H*0.56, 0.27*U, 1.4*U, withAlpha(col, 160))
		p.FillRound(r.X+0.9*U, r.Y+r.H*0.22, 0.55*U, r.H*0.56, 0.27*U, mix(col, qcWhite, 0.2))
	} else if !sel {
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1, qcBorder)
	}

	// Icono protagonista
	d := math.Min(r.H*0.42, 8.4*U)
	pad := math.Max(2.4*U, (r.H-d)/2*0.55)
	bx, by := r.X+pad+0.6*U, r.Y+pad
	p.Glow(bx, by, d, d, d*0.32, d*0.45, withAlpha(col, 120))
	p.Grad(bx, by, d, d, d*0.32, mix(col, qcWhite, 0.2), mix(col, qcBlack, 0.3), true)
	p.Grad(bx+1, by+1, d-2, d*0.5, d*0.32, argb(50, 255, 255, 255), argb(0, 255, 255, 255), true)
	p.Text(string(ic), qmFont{Px: d * 0.5, Icon: true}, bx, by, d, d, qcWhite, alCenter, alCenter)

	// Textos
	tx := bx + d + 2*U
	tw := r.X + r.W - tx - 2*U
	if m.Active {
		pf := qmFont{Px: 1.35 * U, Weight: 700}
		ph := 2.7 * U
		pw := p.Measure("ACTIVO", pf) + ph*1.4
		px, py := r.X+r.W-pw-1.6*U, r.Y+1.6*U
		p.FillRound(px, py, pw, ph, ph/2, withAlpha(col, 46))
		p.StrokeRound(px+0.5, py+0.5, pw-1, ph-1, ph/2, 1, withAlpha(col, 110))
		p.Circle(px+ph*0.5, py+ph/2, ph*0.17, mix(col, qcWhite, 0.3))
		p.Text("ACTIVO", pf, px+ph*0.8, py, pw-ph*0.9, ph, mix(col, qcWhite, 0.6), alNear, alCenter)
		if py+ph+0.4*U > by {
			tw = math.Min(tw, px-tx-1*U)
		}
	}
	nameF := qmFont{Px: math.Min(3.1*U, r.H*0.17), Weight: 600}
	descF := qmFont{Px: math.Min(1.75*U, r.H*0.1), Weight: 400}
	ny := by - 0.2*U
	p.Text(m.Name, nameF, tx, ny, tw, nameF.Px*1.45, qcWhite, alNear, alCenter)
	dy := ny + nameF.Px*1.5
	for _, line := range m.Desc {
		if line == "" {
			continue
		}
		p.Text(line, descF, tx, dy, r.X+r.W-tx-2*U, descF.Px*1.5, qcSub, alNear, alCenter)
		dy += descF.Px * 1.45
	}
	// Atajo de teclado, como teclas
	if m.Hotkey != "" {
		kf := qmFont{Px: 1.4 * U, Weight: 600}
		kh := 2.8 * U
		ky := r.Y + r.H - kh - 1.8*U
		if ky < dy+0.4*U {
			return // no cabe
		}
		kx := tx
		for i, part := range strings.Split(m.Hotkey, "+") {
			part = strings.TrimSpace(part)
			if i > 0 {
				p.Text("+", kf, kx, ky, kh*0.7, kh, qcDim, alCenter, alCenter)
				kx += kh * 0.7
			}
			kw := p.Measure(part, kf) + kh*0.85
			p.FillRound(kx, ky+2, kw, kh, kh*0.28, argb(70, 0, 0, 0))
			p.Grad(kx, ky, kw, kh, kh*0.28, argb(36, 255, 255, 255), argb(18, 255, 255, 255), true)
			p.StrokeRound(kx+0.5, ky+0.5, kw-1, kh-1, kh*0.28, 1, argb(36, 255, 255, 255))
			p.Text(part, kf, kx, ky, kw, kh, qcText, alCenter, alCenter)
			kx += kw
		}
	}
}

func qmDrawAct(p qmPainter, v *qmView, a *qmAct, kind int, r qmRect, sel, hov bool, U float64, acc uint32) {
	gc := qmGroupColor(a.Group, acc)
	rad := qmRadius(kind, U)
	lit := a.Toggle && a.On
	tintAmt := 0.04
	if lit {
		tintAmt = 0.14
	}
	qmSurface(p, r, rad, gc, tintAmt, sel, hov)
	if lit {
		p.Clip(r.X, r.Y, r.W, r.H, rad)
		p.Radial(r.X+r.W*0.12, r.Y+r.H*0.1, r.W*0.7, r.H*1.1, withAlpha(gc, 60))
		p.Unclip()
	}
	// borde según el estado
	switch {
	case a.Armed:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 2.4, withAlpha(qcRed, uint8(130+110*v.Pulse)))
	case sel:
	case lit:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.3, withAlpha(gc, 120))
	case a.Danger:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1, withAlpha(gc, 42))
	case hov:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.3, argb(70, 255, 255, 255))
	default:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1, qcBorder)
	}
	var warn uint32
	if a.Armed {
		warn = qcRed
	}
	if a.ID == "mute" && a.On {
		warn = qcRed
	}
	subCol := qcSub
	if a.SubCol != 0 {
		subCol = a.SubCol
	}
	if a.Armed {
		subCol = mix(qcRed, qcWhite, 0.25)
	}
	if sel {
		subCol = mix(subCol, qcWhite, 0.35)
	}

	switch kind {
	case qkHero:
		s := math.Min(r.H*0.3, 8*U)
		pad := 2.4 * U
		// marca de agua del icono
		p.Clip(r.X, r.Y, r.W, r.H, rad)
		wa := uint8(16)
		if lit {
			wa = 30
		}
		p.Text(string(a.Icon), qmFont{Px: r.H * 0.62, Icon: true}, r.X+r.W*0.25, r.Y+r.H*0.12, r.W, r.H*0.7, withAlpha(gc, wa), alCenter, alCenter)
		p.Unclip()
		qmBadge(p, r.X+pad+s/2, r.Y+pad+s/2, s, a.Icon, gc, lit, sel, warn)
		tf := qmFont{Px: math.Min(2.8*U, r.W*0.13), Weight: 600}
		sf := qmFont{Px: 1.7 * U, Weight: 400}
		ty := r.Y + r.H - pad - 3.6*U - tf.Px*1.4 - sf.Px*1.5
		p.Text(a.Label, tf, r.X+pad, ty, r.W-2*pad, tf.Px*1.4, qcWhite, alNear, alCenter)
		p.Text(a.Sub, sf, r.X+pad, ty+tf.Px*1.4, r.W-2*pad, sf.Px*1.5, subCol, alNear, alCenter)
		if a.Toggle {
			// interruptor
			sw, sh := 7.4*U, 3.8*U
			sx, sy := r.X+pad, r.Y+r.H-pad-sh
			if lit {
				p.Glow(sx, sy, sw, sh, sh/2, sh*0.4, withAlpha(gc, 90))
				p.Grad(sx, sy, sw, sh, sh/2, mix(gc, qcWhite, 0.15), mix(gc, qcBlack, 0.15), false)
				p.Circle(sx+sw-sh/2, sy+sh/2, sh*0.38, qcWhite)
			} else {
				p.FillRound(sx, sy, sw, sh, sh/2, argb(34, 255, 255, 255))
				p.StrokeRound(sx+0.5, sy+0.5, sw-1, sh-1, sh/2, 1, argb(40, 255, 255, 255))
				p.Circle(sx+sh/2, sy+sh/2, sh*0.34, argb(255, 150, 156, 176))
			}
			st := "APAGADO"
			if lit {
				st = "ACTIVADO"
			}
			if p.Measure(st, qmFont{Px: 1.45 * U, Weight: 700})+sw+1.4*U+pad > r.W-pad {
				st = ""
			}
			p.Text(st, qmFont{Px: 1.45 * U, Weight: 700}, sx+sw+1.4*U, sy, r.W, sh, map[bool]uint32{true: mix(gc, qcWhite, 0.5), false: qcDim}[lit], alNear, alCenter)
		}
	case qkWide:
		s := math.Min(r.H*0.56, 6*U)
		pad := math.Min(2*U, (r.H-s)/2)
		qmBadge(p, r.X+pad+s/2, r.Y+r.H/2, s, a.Icon, gc, lit, sel, warn)
		tx := r.X + pad + s + 1.7*U
		tw := r.X + r.W - tx - 1.6*U
		if a.Chevron {
			p.Text(string(rune(icChevron)), qmFont{Px: 1.7 * U, Icon: true}, r.X+r.W-4*U, r.Y, 3*U, r.H, qcDim, alCenter, alCenter)
			tw -= 2.6 * U
		}
		if a.Toggle && !a.Chevron {
			// punto de estado
			dc := qcDim
			if a.On {
				dc = qcGreen
				p.Circle(r.X+r.W-2.4*U, r.Y+r.H/2, 0.75*U, withAlpha(dc, 60))
			}
			p.Circle(r.X+r.W-2.4*U, r.Y+r.H/2, 0.42*U, dc)
			tw -= 2.4 * U
		}
		tf := qmFont{Px: math.Min(2.15*U, r.H*0.24), Weight: 600}
		sf := qmFont{Px: math.Min(1.65*U, r.H*0.18), Weight: 400}
		if a.Sub == "" {
			p.Text(a.Label, tf, tx, r.Y, tw, r.H, qcWhite, alNear, alCenter)
			return
		}
		blockH := tf.Px*1.35 + sf.Px*1.45
		ty := r.Y + (r.H-blockH)/2
		p.Text(a.Label, tf, tx, ty, tw, tf.Px*1.35, qcWhite, alNear, alCenter)
		p.Text(a.Sub, sf, tx, ty+tf.Px*1.35, tw, sf.Px*1.45, subCol, alNear, alCenter)
	case qkSquare:
		s := math.Min(r.H*0.38, math.Min(r.W*0.42, 6.4*U))
		label := a.Label
		if a.ID == "mute" && a.On {
			label = "Silenciado"
		}
		tf := qmFont{Px: math.Min(1.85*U, r.W*0.155), Weight: 600}
		sf := qmFont{Px: math.Min(1.5*U, r.W*0.12), Weight: 400}
		blockH := s + 1.3*U + tf.Px*1.35
		if a.Sub != "" {
			blockH += sf.Px * 1.4
		}
		y := r.Y + (r.H-blockH)/2
		qmBadge(p, r.X+r.W/2, y+s/2, s, a.Icon, gc, lit || (a.ID == "mute" && a.On), sel, warn)
		y += s + 1.3*U
		p.Text(label, tf, r.X+0.8*U, y, r.W-1.6*U, tf.Px*1.35, qcText, alCenter, alCenter)
		if a.Sub != "" {
			p.Text(a.Sub, sf, r.X+0.8*U, y+tf.Px*1.35, r.W-1.6*U, sf.Px*1.4, subCol, alCenter, alCenter)
		}
	}
}

// qmDrawMeter: el volumen real, como una pieza más del panel de audio.
func qmDrawMeter(p qmPainter, v *qmView, r qmRect, lift float64, acc uint32, U float64, tile, sel, hov bool) {
	r.Y -= lift
	gc := qcBlue
	rad := 1.8 * U
	pad := 2 * U
	lf := qmFont{Px: 1.45 * U, Weight: 700}
	if tile {
		qmDrawMixerTile(p, v, r, acc, U, sel, hov)
		return
	}
	{
		p.Glow(r.X, r.Y+r.H*0.04, r.W, r.H, rad, r.H*0.12, argb(90, 0, 0, 0))
		p.Grad(r.X, r.Y, r.W, r.H, rad, argb(255, 20, 23, 35), argb(255, 13, 15, 23), true)
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1, argb(14, 255, 255, 255))
	}
	if lf.Px > 0 {
		p.Text("VOLUMEN", lf, r.X+pad, r.Y+1.4*U, r.W, 2.6*U, qcDim, alNear, alCenter)
	}
	val, frac := "—", 0.0
	vc := qcWhite
	switch {
	case v.Muted:
		val, vc = "Silenciado", mix(qcRed, qcWhite, 0.25)
		if v.Volume >= 0 {
			frac = float64(v.Volume) / 100
		}
	case v.Volume >= 0:
		val, frac = itoa(v.Volume)+" %", float64(v.Volume)/100
	}
	vf := qmFont{Px: math.Min(4.2*U, r.H*0.32), Weight: 300}
	p.Text(val, vf, r.X+pad, r.Y+r.H*0.26, r.W-2*pad, vf.Px*1.4, vc, alNear, alCenter)
	// barra
	bh := 1.1 * U
	by := r.Y + r.H - pad - bh
	bw := r.W - 2*pad
	p.FillRound(r.X+pad, by, bw, bh, bh/2, argb(30, 255, 255, 255))
	if frac > 0 {
		c1, c2 := gc, mix(acc, qcWhite, 0.1)
		if v.Muted {
			c1, c2 = argb(255, 90, 96, 116), argb(255, 120, 126, 146)
		}
		fw := math.Max(bw*frac, bh)
		p.Glow(r.X+pad, by, fw, bh, bh/2, bh*1.2, withAlpha(c2, 70))
		p.Grad(r.X+pad, by, fw, bh, bh/2, c1, c2, false)
		p.Circle(r.X+pad+fw-bh/2, by+bh/2, bh*0.95, qcWhite)
	}
	// marcas
	for i := 1; i < 10; i++ {
		x := r.X + pad + bw*float64(i)/10
		p.FillRound(x, by-0.9*U, 1, 0.5*U, 0, argb(30, 255, 255, 255))
	}
}

// qmDrawHints: cápsula inferior con los botones reales del mando.
func qmDrawHints(p qmPainter, v *qmView, L *qmLayout, W, H, U float64, acc uint32) {
	verb := "Elegir"
	if v.Focus >= 0 && v.Focus < len(L.Tiles) {
		t := L.Tiles[v.Focus]
		switch {
		case t.Mode >= 0:
			verb = "Activar modo"
			if v.Modes[t.Mode].Active {
				verb = "Volver a aplicar"
			}
		case t.Act >= 0:
			a := v.Acts[t.Act]
			switch {
			case a.Danger && a.Armed:
				verb = "Confirmar"
			case a.Verb != "":
				verb = a.Verb
			}
		}
	}
	back := "Cerrar menú"
	if v.Sub != "" {
		back = "Volver"
	}
	mouse := "Activar ratón"
	if v.MouseOn {
		mouse = "Desactivar ratón"
	}
	type hint struct {
		k     string
		col   uint32
		label string
	}
	var items []hint
	cA, cB, cX, cY := argb(255, 52, 186, 96), argb(255, 226, 60, 72), argb(255, 50, 120, 232), argb(255, 236, 176, 26)
	if v.Focus >= 0 && v.Focus < len(L.Tiles) && L.Tiles[v.Focus].Kind == qkSlider {
		a := v.Acts[L.Tiles[v.Focus].Act]
		mute := "Silenciar"
		if a.Muted {
			mute = "Activar sonido"
		}
		if v.Edit {
			items = []hint{{"◀ ▶", argb(255, 70, 76, 98), "Volumen"}, {"A", cA, "Listo"}, {"B", cB, "Cancelar"}, {"X", cX, mute}}
		} else if a.Note != "" {
			items = []hint{{"B", cB, back}, {"Y", cY, "Abrir Lanzadera"}}
		} else {
			items = []hint{{"A", cA, "Ajustar volumen"}, {"X", cX, mute}, {"B", cB, back}, {"Y", cY, "Abrir Lanzadera"}}
		}
	}
	if items == nil {
		items = []hint{
			{"A", argb(255, 52, 186, 96), verb},
			{"B", argb(255, 226, 60, 72), back},
			{"X", argb(255, 50, 120, 232), mouse},
			{"Y", argb(255, 236, 176, 26), "Abrir Lanzadera"},
		}
	}
	f := qmFont{Px: 1.75 * U, Weight: 600}
	bf := qmFont{Px: 1.7 * U, Weight: 700}
	bd := 3.4 * U
	gap := 3.2 * U
	ws := make([]float64, len(items))
	total := 0.0
	kws := make([]float64, len(items))
	for i, it := range items {
		kws[i] = bd
		if it.k == "◀ ▶" {
			kws[i] = bd * 1.75
		}
		ws[i] = kws[i] + 1.1*U + p.Measure(it.label, f)
		total += ws[i]
	}
	total += float64(len(items)-1) * gap
	padX := 2.2 * U
	bh := bd + 2*1.2*U
	bw := total + 2*padX
	bx := (W - bw) / 2
	by := H - 3.6*U - bh
	p.Glow(bx, by+0.5*U, bw, bh, bh/2, 2*U, argb(130, 0, 0, 0))
	p.Grad(bx, by, bw, bh, bh/2, argb(240, 30, 33, 48), argb(240, 18, 20, 31), true)
	p.FillRound(bx+bh/2, by+0.5, bw-bh, 1, 0.5, argb(50, 255, 255, 255))
	p.StrokeRound(bx+0.5, by+0.5, bw-1, bh-1, bh/2, 1, argb(26, 255, 255, 255))
	x := bx + padX
	cy := by + bh/2
	for i, it := range items {
		if i > 0 {
			p.FillRound(x-gap/2, cy-bd*0.32, 1, bd*0.64, 0, argb(26, 255, 255, 255))
		}
		kw := kws[i]
		p.FillRound(x, cy-bd/2, kw, bd, bd/2, mix(it.col, qcBlack, 0.1))
		p.Grad(x+bd*0.14, cy-bd*0.42, kw-bd*0.28, bd*0.42, bd*0.21, argb(70, 255, 255, 255), argb(0, 255, 255, 255), true)
		if it.k == "◀ ▶" {
			// cruceta izquierda/derecha (iconos: sin depender de otras fuentes)
			icf := qmFont{Px: bd * 0.42, Icon: true}
			p.Text(string(rune(0xE76B)), icf, x+bd*0.12, cy-bd/2, kw/2, bd, qcWhite, alCenter, alCenter)
			p.Text(string(rune(0xE76C)), icf, x+kw/2-bd*0.12, cy-bd/2, kw/2, bd, qcWhite, alCenter, alCenter)
		} else {
			p.Text(it.k, bf, x, cy-bd/2, kw, bd, qcWhite, alCenter, alCenter)
		}
		p.Text(it.label, f, x+kw+1.1*U, cy-bd/2, ws[i], bd, qcText, alNear, alCenter)
		x += ws[i] + gap
	}
	_ = acc
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// qmViewKey resume todo lo que se ve en la capa estática: si cambia, hay que
// volver a pintarla.
func qmViewKey(v *qmView, L *qmLayout) string {
	skip := -1
	if L != nil && v.Focus >= 0 && v.Focus < len(L.Tiles) {
		skip = L.Tiles[v.Focus].Act
	}
	var b strings.Builder
	fmt.Fprint(&b, v.W, v.H, v.Sub, v.Volume, v.Muted, v.Clock, v.Date, v.ActiveName, v.ActiveCol, v.Accent, v.MouseOn, "|")
	for _, p := range v.Pills {
		fmt.Fprint(&b, p.Text, p.Col, "|")
	}
	for _, m := range v.Modes {
		fmt.Fprint(&b, m.Name, m.Active, m.Color, m.Desc, m.Hotkey, "|")
	}
	for i, a := range v.Acts {
		if i == skip && a.Slider {
			// la tarjeta enfocada se pinta encima en cada fotograma: cambiar
			// su volumen no obliga a repintar la base
			fmt.Fprint(&b, "*|")
			continue
		}
		fmt.Fprint(&b, a.Label, a.Sub, a.SubCol, a.On, a.Armed, a.Level, a.Muted, a.Playing, a.Note, a.Img, "|")
	}
	if L != nil {
		fmt.Fprint(&b, L.Scroll, len(L.Tiles))
	}
	fmt.Fprint(&b, v.Note, v.OutName, L.Page)
	return b.String()
}

// ---------------------------------------------------------------------------
// Mezclador de audio

func qmLayoutMix(v *qmView, L *qmLayout, add func(qmRect, int, int, int), W, H, U, cx, cw float64) {
	top, bottom := 17.5*U, 87*U
	g := 1.7 * U
	lab := 4.2 * U
	th := 13.5 * U
	var general, apps []int
	for i, a := range v.Acts {
		if a.Group == "mixa" {
			apps = append(apps, i)
		} else {
			general = append(general, i)
		}
	}
	y := top
	if len(general) > 0 {
		L.Groups = append(L.Groups, qmGroup{Key: "mixg", Title: "GENERAL", R: qmRect{cx, y, cw, 3.4 * U}})
		y += lab
		x := cx
		var rest []int
		for _, i := range general {
			if v.Acts[i].Slider {
				mw := math.Max(cw*0.48, 60*U)
				if cw < 120*U {
					mw = cw
				}
				add(qmRect{x, y, mw, th}, -1, i, qkSlider)
				x += mw + g
				if cw < 120*U {
					x = cx
					y += th + g
				}
			} else {
				rest = append(rest, i)
			}
		}
		if n := float64(len(rest)); n > 0 {
			ow := (cx + cw - x - (n-1)*g) / n
			for k, i := range rest {
				add(qmRect{x + float64(k)*(ow+g), y, ow, th}, -1, i, qkWide)
			}
		}
		y += th + 3.2*U
	}
	title := "APLICACIONES"
	if len(apps) > 0 {
		title += " · " + itoa(len(apps))
	}
	L.Groups = append(L.Groups, qmGroup{Key: "mixa", Title: title, R: qmRect{cx, y, cw, 3.4 * U}})
	y += lab
	L.AppsFirst = len(L.Tiles)
	areaH := bottom - y
	if len(apps) == 0 {
		L.Empty = qmRect{cx, y, cw, math.Min(areaH, 20*U)}
		return
	}
	cols := 1
	if cw >= 140*U && len(apps) > 1 {
		cols = 2
	}
	ch := 13.5 * U
	n := len(apps)
	visible := int(math.Max(1, math.Floor((areaH+g)/(ch+g))))
	per := visible * cols
	L.Pages = (n + per - 1) / per
	if k := v.Focus - L.AppsFirst; k >= 0 && k < n {
		L.Page = k / per
	}
	L.Scroll = float64(L.Page)
	cg := 3.2 * U
	colW := (cw - float64(cols-1)*cg) / float64(cols)
	// En cada página, por columnas (abajo = siguiente programa).
	onPage := per
	if rest := n - L.Page*per; rest < per {
		onPage = rest
	}
	rowsPer := (onPage + cols - 1) / cols
	L.List = qmRect{cx, y, cw, float64(rowsPer)*(ch+g) - g}
	for k, i := range apps {
		pg := k / per
		if pg != L.Page {
			add(qmRect{}, -1, i, qkSlider)
			L.Tiles[len(L.Tiles)-1].Hidden = true
			continue
		}
		j := k - pg*per
		c, r := j/rowsPer, j%rowsPer
		add(qmRect{cx + float64(c)*(colW+cg), y + float64(r)*(ch+g), colW, ch}, -1, i, qkSlider)
	}
}

// qmSliderGeom: dónde están la barra y el botón de silencio de una tarjeta
// de volumen (lo usa también el ratón).
func qmSliderGeom(r qmRect, U float64) (track, btn qmRect) {
	pad := 2.4 * U
	bd := math.Min(5*U, r.H*0.37)
	btn = qmRect{r.X + r.W - pad - bd, r.Y + r.H - pad - bd, bd, bd}
	th := 1.5 * U
	track = qmRect{r.X + pad, btn.Y + bd/2 - th/2, btn.X - 1.8*U - (r.X + pad), th}
	return
}

func qmDrawSlider(p qmPainter, v *qmView, a *qmAct, r qmRect, sel, hov, edit bool, U float64, acc uint32) {
	gc := qmGroupColor(a.Group, acc)
	rad := qmRadius(qkSlider, U)
	dis := a.Note != ""
	sounding := a.Playing && !a.Muted && !dis

	// Superficie: algo más clara que el resto para que se lea bien de lejos
	p.Glow(r.X, r.Y+r.H*0.05, r.W, r.H, rad, r.H*0.14, argb(130, 0, 0, 0))
	t1, t2 := argb(255, 34, 37, 54), argb(255, 22, 24, 37)
	switch {
	case edit:
		t1, t2 = mix(argb(255, 46, 44, 78), acc, 0.28), mix(argb(255, 28, 28, 50), acc, 0.12)
	case sel:
		t1, t2 = argb(255, 48, 50, 76), argb(255, 30, 32, 50)
	case hov:
		t1, t2 = argb(255, 42, 45, 64), argb(255, 27, 29, 44)
	case sounding:
		t1 = mix(t1, gc, 0.1)
	}
	p.Grad(r.X, r.Y, r.W, r.H, rad, t1, t2, true)
	p.FillRound(r.X+rad, r.Y+0.5, r.W-2*rad, 1, 0.5, argb(60, 255, 255, 255))
	switch {
	case edit:
		// borde vivo mientras se ajusta
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 2.4, mix(acc, qcWhite, 0.5))
	case sel:
	case a.Muted:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.4, withAlpha(qcRed, 110))
	case sounding:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.4, withAlpha(gc, 130))
	case hov:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.3, argb(90, 255, 255, 255))
	default:
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1.2, argb(40, 255, 255, 255))
	}

	pad := 2.4 * U
	s := math.Min(r.H*0.36, 5.4*U)
	ix, iy := r.X+pad, r.Y+pad*0.8
	// Icono del programa (o su inicial)
	if a.Img == "" || !p.Image(a.Img, ix, iy, s) {
		if a.Icon != 0 {
			qmBadge(p, ix+s/2, iy+s/2, s, a.Icon, gc, true, sel, 0)
		} else {
			p.Grad(ix, iy, s, s, s*0.3, mix(gc, qcWhite, 0.15), mix(gc, qcBlack, 0.3), true)
			ini := "?"
			if rs := []rune(a.Label); len(rs) > 0 {
				ini = strings.ToUpper(string(rs[0]))
			}
			p.Text(ini, qmFont{Px: s * 0.5, Weight: 700}, ix, iy, s, s, qcWhite, alCenter, alCenter)
		}
	}
	// Porcentaje grande
	vf := qmFont{Px: math.Min(4*U, r.H*0.3), Weight: 600}
	vw := p.Measure("100 %", vf) + 2*U
	vc := qcWhite
	if a.Muted || dis {
		vc = argb(255, 130, 136, 156)
	}
	p.Text(itoa(a.Level)+" %", vf, r.X+r.W-pad-vw, iy-0.5*U, vw, s+1*U, vc, alFar, alCenter)
	// Nombre y estado
	tx := ix + s + 1.8*U
	tw := r.X + r.W - pad - vw - 1.2*U - tx
	nf := qmFont{Px: math.Min(2.3*U, r.H*0.17), Weight: 600}
	sf := qmFont{Px: math.Min(1.65*U, r.H*0.125), Weight: 600}
	p.Text(a.Label, nf, tx, iy-0.3*U, tw, nf.Px*1.4, qcWhite, alNear, alCenter)
	st, sc := "Sin sonido ahora", argb(255, 150, 158, 180)
	switch {
	case edit:
		st, sc = "Ajustando · ◀ ▶", mix(acc, qcWhite, 0.55)
	case dis:
		st, sc = a.Note, qcAmber
	case a.Muted:
		st, sc = "Silenciado", mix(qcRed, qcWhite, 0.3)
	case a.Playing:
		st, sc = "Sonando", qcGreen
	case a.Sub != "":
		st, sc = a.Sub, argb(255, 170, 178, 200)
	}
	sy := iy - 0.3*U + nf.Px*1.4
	sx := tx
	if sounding && !edit {
		bw := 0.5 * U
		for k, hgt := range []float64{0.55, 1, 0.75} {
			bh := sf.Px * hgt
			p.FillRound(sx+float64(k)*(bw+0.3*U), sy+sf.Px*1.25-bh, bw, bh, bw/2, qcGreen)
		}
		sx += 3*(bw+0.3*U) + 0.7*U
	}
	if edit {
		st = "Ajustando"
	}
	p.Text(st, sf, sx, sy, tx+tw-sx, sf.Px*1.5, sc, alNear, alCenter)

	// Barra de volumen
	track, btn := qmSliderGeom(r, U)
	th := track.H
	if edit {
		th = 2.1 * U
	}
	ty := track.Y + track.H/2 - th/2
	p.FillRound(track.X, ty, track.W, th, th/2, argb(46, 255, 255, 255))
	frac := math.Max(0, math.Min(1, float64(a.Level)/100))
	c1, c2 := mix(gc, qcBlue, 0.35), mix(acc, qcWhite, 0.2)
	if a.Muted || dis {
		c1, c2 = argb(255, 92, 98, 120), argb(255, 124, 130, 150)
	}
	fw := math.Max(track.W*frac, th)
	if !dis {
		if edit || sel {
			p.Glow(track.X, ty, fw, th, th/2, th*1.3, withAlpha(c2, 100))
		}
		p.Grad(track.X, ty, fw, th, th/2, c1, c2, false)
		kx, ky := track.X+fw-th/2, ty+th/2
		kr := math.Max(th*0.95, 1.1*U)
		if edit {
			kr = th * 0.95
			p.Circle(kx, ky, kr*1.9, withAlpha(c2, 60))
			// flechas a los lados del tirador
			icf := qmFont{Px: 1.9 * U, Icon: true}
			p.Text(string(rune(0xE76B)), icf, kx-kr-3.2*U, ky-1.5*U, 2.4*U, 3*U, qcWhite, alCenter, alCenter)
			p.Text(string(rune(0xE76C)), icf, kx+kr+0.8*U, ky-1.5*U, 2.4*U, 3*U, qcWhite, alCenter, alCenter)
		}
		p.Circle(kx, ky, kr, qcWhite)
	}
	// Botón de silencio
	bc := argb(40, 255, 255, 255)
	ic := uint32(qcText)
	icon := rune(icVolume)
	if a.Muted {
		bc, ic, icon = withAlpha(qcRed, 210), qcWhite, icMute
	}
	p.Circle(btn.X+btn.W/2, btn.Y+btn.H/2, btn.W/2, bc)
	p.Text(string(icon), qmFont{Px: btn.W * 0.42, Icon: true}, btn.X, btn.Y, btn.W, btn.H, ic, alCenter, alCenter)
}

// qmDrawMixExtras: estado vacío, avisos de desplazamiento y nota al pie.
func qmDrawMixExtras(p qmPainter, v *qmView, L *qmLayout, U float64) {
	if v.Sub == "mix" && L.Empty.W > 0 {
		r := L.Empty
		p.Grad(r.X, r.Y, r.W, r.H, 2*U, argb(18, 255, 255, 255), argb(6, 255, 255, 255), true)
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, 2*U, 1, argb(22, 255, 255, 255))
		p.Text(string(rune(icMixer)), qmFont{Px: 4.6 * U, Icon: true}, r.X, r.Y+r.H*0.12, r.W, r.H*0.36, withAlpha(qcBlue, 150), alCenter, alCenter)
		p.Text("Ningún programa está usando el sonido", qmFont{Px: 2.3 * U, Weight: 600}, r.X, r.Y+r.H*0.5, r.W, 3.4*U, qcText, alCenter, alCenter)
		p.Text("Cuando un juego, el navegador o un reproductor suene, aparecerá aquí con su propio volumen.", qmFont{Px: 1.65 * U}, r.X+2*U, r.Y+r.H*0.5+3.6*U, r.W-4*U, 2.6*U, qcSub, alCenter, alCenter)
	}
	if L.Pages > 1 {
		// indicador de páginas a la derecha del título de la lista
		gy := L.List.Y - 4.2*U
		d := 1.1 * U
		x := L.List.X + L.List.W - float64(L.Pages)*(d+0.9*U)
		t := "Página " + itoa(L.Page+1) + " de " + itoa(L.Pages)
		tf := qmFont{Px: 1.5 * U, Weight: 600}
		tw := p.Measure(t, tf)
		p.Text(t, tf, x-tw-1.6*U, gy, tw+0.4*U, 3.4*U, qcSub, alNear, alCenter)
		for i := 0; i < L.Pages; i++ {
			c := argb(60, 255, 255, 255)
			if i == L.Page {
				c = mix(qcBlue, qcWhite, 0.3)
			}
			p.Circle(x+float64(i)*(d+0.9*U)+d/2, gy+1.7*U, d/2, c)
		}
	}
	if v.Note != "" {
		p.Text(v.Note, qmFont{Px: 1.55 * U}, L.Left.X, v.H-13.4*U, L.Left.W, 2.6*U, qcDim, alCenter, alCenter)
	}
}

// qmDrawMixerTile: la tarjeta «Mezclador» del menú (con el volumen general).
func qmDrawMixerTile(p qmPainter, v *qmView, r qmRect, acc uint32, U float64, sel, hov bool) {
	gc := qcBlue
	rad := 1.8 * U
	qmSurface(p, r, rad, gc, 0.06, sel, hov)
	if !sel {
		b := qcBorder
		if hov {
			b = argb(70, 255, 255, 255)
		}
		p.StrokeRound(r.X+0.5, r.Y+0.5, r.W-1, r.H-1, rad, 1, b)
	}
	pad := 1.9 * U
	s := math.Min(r.H*0.42, 5.6*U)
	bx, by := r.X+pad, r.Y+pad
	qmBadge(p, bx+s/2, by+s/2, s, icMixer, gc, sel, sel, 0)
	tx := bx + s + 1.5*U
	cw := 2.4 * U // chevron
	tw := r.X + r.W - pad - cw - tx
	tf := qmFont{Px: math.Min(2.15*U, r.H*0.17), Weight: 600}
	sf := qmFont{Px: math.Min(1.6*U, r.H*0.125), Weight: 600}
	p.Text("Mezclador", tf, tx, by-0.2*U, tw, tf.Px*1.4, qcWhite, alNear, alCenter)
	val, vc := "Por programa", qcSub
	switch {
	case v.Muted:
		val, vc = "Silenciado", mix(qcRed, qcWhite, 0.3)
	case v.Volume >= 0:
		val = "General " + itoa(v.Volume) + " %"
	}
	p.Text(val, sf, tx, by-0.2*U+tf.Px*1.4, tw, sf.Px*1.5, vc, alNear, alCenter)
	p.Text(string(rune(icChevron)), qmFont{Px: 1.6 * U, Icon: true}, r.X+r.W-pad-cw, by, cw, s, mix(gc, qcWhite, 0.4), alCenter, alCenter)
	// barra con el volumen general
	bh := 1.1 * U
	y := r.Y + r.H - pad - bh
	w := r.W - 2*pad
	p.FillRound(r.X+pad, y, w, bh, bh/2, argb(36, 255, 255, 255))
	if v.Volume > 0 {
		c1, c2 := gc, mix(acc, qcWhite, 0.15)
		if v.Muted {
			c1, c2 = argb(255, 90, 96, 116), argb(255, 120, 126, 146)
		}
		fw := math.Max(w*float64(v.Volume)/100, bh)
		p.Grad(r.X+pad, y, fw, bh, bh/2, c1, c2, false)
		p.Circle(r.X+pad+fw-bh/2, y+bh/2, bh*0.95, qcWhite)
	}
}
