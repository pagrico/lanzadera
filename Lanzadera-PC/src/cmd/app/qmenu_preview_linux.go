//go:build linux

package main

// Vista previa del menú rápido fuera de Windows (solo para desarrollo):
//
//	go run ./cmd/app <carpeta>
//
// Escribe una página HTML por escenario con las órdenes de dibujo; un script
// de Playwright las convierte en imágenes. Las fuentes y los iconos son
// aproximados (no hay Segoe UI), pero la composición es la misma.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type recPainter struct {
	ops [][]any
	W   float64
	H   float64
	acc uint32
}

func (r *recPainter) add(op ...any) { r.ops = append(r.ops, op) }

func (r *recPainter) SetAlpha(a float64) { r.add("alpha", a) }
func (r *recPainter) Backdrop() {
	r.add("bg")
	qmBackdrop(r, r.W, r.H, r.acc)
}
func (r *recPainter) FillRound(x, y, w, h, rad float64, c uint32) { r.add("fill", x, y, w, h, rad, c) }
func (r *recPainter) Grad(x, y, w, h, rad float64, c1, c2 uint32, vertical bool) {
	r.add("grad", x, y, w, h, rad, c1, c2, vertical)
}
func (r *recPainter) StrokeRound(x, y, w, h, rad, width float64, c uint32) {
	r.add("stroke", x, y, w, h, rad, width, c)
}
func (r *recPainter) Glow(x, y, w, h, rad, size float64, c uint32) {
	// mismo algoritmo que en Windows: anillos concéntricos
	steps := 10
	a0 := float64(c >> 24)
	for i := steps; i >= 1; i-- {
		t := float64(i) / float64(steps)
		e := size * t
		a := a0 * math.Pow(1-t, 1.6) / 3.2
		if a < 1 {
			continue
		}
		r.FillRound(x-e, y-e, w+2*e, h+2*e, rad+e, withAlpha(c, uint8(math.Min(255, a))))
	}
}
func (r *recPainter) Radial(cx, cy, rx, ry float64, c uint32) { r.add("radial", cx, cy, rx, ry, c) }
func (r *recPainter) Circle(cx, cy, rad float64, c uint32)    { r.add("circle", cx, cy, rad, c) }
func (r *recPainter) Clip(x, y, w, h, rad float64)            { r.add("clip", x, y, w, h, rad) }
func (r *recPainter) Unclip()                                 { r.add("unclip") }
func (r *recPainter) Text(s string, f qmFont, x, y, w, h float64, c uint32, align, valign int) {
	if f.Icon {
		s = previewIcon(s)
	}
	r.add("text", s, f.Px, f.Weight, f.Icon, x, y, w, h, c, align, valign)
}
func (r *recPainter) Measure(s string, f qmFont) float64 {
	if f.Icon {
		return f.Px
	}
	w := 0.0
	for _, ch := range s {
		switch {
		case ch == ' ':
			w += 0.27
		case ch >= '0' && ch <= '9':
			w += 0.58
		case ch >= 'A' && ch <= 'Z' || ch == 'Ó' || ch == 'Í':
			w += 0.68
		case strings.ContainsRune("iljtfí.,:·|!", ch):
			w += 0.3
		case strings.ContainsRune("mwMW", ch):
			w += 0.85
		default:
			w += 0.55
		}
	}
	if f.Weight >= 600 {
		w *= 1.05
	}
	return w * f.Px
}
func (r *recPainter) AppIcon(x, y, s float64) bool { return false }
func (r *recPainter) Image(path string, x, y, s float64) bool {
	return false
}

func previewIcon(s string) string {
	m := map[rune]string{icMouse: "◉", icGame: "◆", icKeyboard: "⌨", icSpeaker: "♪", icMic: "●", icVolDown: "−", icVolUp: "+",
		icMute: "∅", icVolume: "♫", icCamera: "◎", icTaskView: "▣", icHome: "⌂", icClose: "✕", icUndo: "↶", icMoon: "☾",
		icPower: "⏻", icChevron: "›", icMixer: "≡", icSpeed: "◔", 0xE76B: "‹", 0xE70E: "▲", 0xE70D: "▼", icPC: "▭", icTV: "▬", icMulti: "▦", icCheck: "✓", icHeadphone: "Ω"}
	var b strings.Builder
	for _, ch := range s {
		if v, ok := m[ch]; ok {
			b.WriteString(v)
		} else {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func previewView(W, H float64, sub string) *qmView {
	acc := argb(255, 124, 92, 255)
	v := &qmView{W: W, H: H, Accent: acc, Volume: 64, Clock: "20:49", Date: "lunes, 26 de octubre",
		Focus: 0, Hover: -1, Flash: -1, Alpha: 1, Elapsed: 10, MouseOn: true, Sub: sub}
	v.Pills = []qmPill{{"MANDO · BATERÍA LLENA", qcGreen}, {"RATÓN CON MANDO", qcGreen}}
	v.Modes = []qmMode{
		{Name: "Ordenador", Hotkey: "Ctrl+Alt+1", Color: argb(255, 78, 150, 255), Desc: [2]string{"2 pantallas · principal: MAG275C", "Sonido por Altavoces Realtek"}, Active: true},
		{Name: "TV", Hotkey: "Ctrl+Alt+2", Color: argb(255, 64, 214, 136), Desc: [2]string{"1 pantalla · LG TV", "Sonido por LG TV (HDMI)"}},
		{Name: "Completo", Hotkey: "Ctrl+Alt+3", Color: argb(255, 255, 182, 72), Desc: [2]string{"3 pantallas · principal: MAG275C", "Sonido por Auriculares"}},
	}
	v.ActiveName, v.ActiveCol = "Ordenador", v.Modes[0].Color
	if sub == "mix" || sub == "mixempty" {
		v.Modes = nil
		v.Sub = "mix"
		v.OutName = "Altavoces Realtek"
		v.Acts = []qmAct{
			{ID: "mix:master", Label: "Volumen general", Sub: "Altavoces Realtek", Group: "mixg", Icon: icVolume, Slider: true, Level: 64, Verb: "Silenciar"},
			{ID: "mix:out", Label: "Salida", Sub: "Altavoces Realtek", Group: "mixg", Icon: icSpeaker, Chevron: true, SubCol: qcGreen, Verb: "Elegir salida"},
			{ID: "mix:in", Label: "Micrófono", Sub: "Micrófono Arctis", Group: "mixg", Icon: icMic, Chevron: true, Verb: "Elegir micrófono"},
		}
		if sub == "mix" {
			for i, n := range []string{"Cyberpunk 2077", "Google Chrome", "Spotify", "Discord", "VLC media player", "Sonidos del sistema", "Steam", "Microsoft Teams"} {
				a := qmAct{ID: fmt.Sprint("app:", i), Label: n, Group: "mixa", Slider: true, Level: []int{100, 45, 70, 80, 100, 50, 30, 60}[i], Verb: "Silenciar"}
				a.Playing = i == 0 || i == 2
				a.Muted = i == 3
				if i == 4 {
					a.Note = "Windows no deja cambiar su volumen"
				}
				if i == 5 {
					a.Icon = icVolume
				}
				v.Acts = append(v.Acts, a)
			}
		}
		return v
	}
	if sub != "" {
		v.Modes = nil
		for i, n := range []string{"Altavoces Realtek", "LG TV (HDMI)", "Auriculares Arctis", "Monitor MAG275C"} {
			a := qmAct{ID: fmt.Sprint("dev:", i), Label: n, Group: "dev", Icon: icSpeaker, Verb: "Usar este"}
			if i == 0 {
				a.Sub, a.SubCol, a.Toggle, a.On = "En uso", qcGreen, true, true
			}
			v.Acts = append(v.Acts, a)
		}
		return v
	}
	v.Acts = []qmAct{
		{ID: "mouse", Label: "Ratón", Sub: "Con el mando", Group: "ctl", Icon: icMouse, Toggle: true, On: true, Verb: "Desactivar"},
		{ID: "mouseapp", Label: "Ratón en Chrome", Sub: "Automático: activo", Group: "ctl", Icon: icMouse, Verb: "Cambiar regla"},
		{ID: "launcher", Label: "Lanzadera", Sub: "En segundo plano", Group: "ctl", Icon: icGame, Toggle: true, Verb: "Abrir Lanzadera"},
		{ID: "osk", Label: "Teclado", Sub: "Escribe con el mando", Group: "ctl", Icon: icKeyboard, Toggle: true, Verb: "Abrir teclado"},
		{ID: "audioout", Label: "Sonido", Sub: "Altavoces Realtek", Group: "aud", Icon: icSpeaker, Chevron: true, SubCol: qcGreen, Verb: "Elegir salida"},
		{ID: "audioin", Label: "Micrófono", Sub: "Micrófono Arctis", Group: "aud", Icon: icMic, Chevron: true, Verb: "Elegir micrófono"},
		{ID: "voldown", Label: "Bajar", Group: "aud", Icon: icVolDown, Verb: "Bajar volumen"},
		{ID: "volup", Label: "Subir", Group: "aud", Icon: icVolUp, Verb: "Subir volumen"},
		{ID: "mute", Label: "Silenciar", Group: "aud", Icon: icMute, Toggle: true, Verb: "Silenciar"},
		{ID: "mixer", Label: "Mezclador", Group: "aud", Icon: icMixer, Verb: "Abrir mezclador"},
		{ID: "shot", Label: "Captura", Group: "desk", Icon: icCamera, Verb: "Hacer captura"},
		{ID: "nvperf", Label: "FPS NVIDIA", Sub: "Alt + R", Group: "desk", Icon: icSpeed, Verb: "Ver FPS (Alt+R)"},
		{ID: "tasks", Label: "Ventanas", Group: "desk", Icon: icTaskView, Verb: "Ver ventanas"},
		{ID: "desktop", Label: "Escritorio", Group: "desk", Icon: icHome, Verb: "Ir al escritorio"},
		{ID: "undo", Label: "Deshacer", Group: "desk", Icon: icUndo, Verb: "Deshacer pantalla"},
		{ID: "close", Label: "Cerrar app", Sub: "Google Chrome", Group: "sys", Icon: icClose, Danger: true, Verb: "Cerrar la app"},
		{ID: "sleep", Label: "Suspender", Group: "sys", Icon: icMoon, Danger: true, Verb: "Suspender"},
	}
	return v
}

func main() {
	out := "qmpreview"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	os.MkdirAll(out, 0o755)
	type scen struct {
		name  string
		sub   string
		focus string // id de la acción enfocada ("" = primer modo)
		armed bool
		hover string
	}
	scens := []scen{{"a", "", "", false, ""}, {"b", "", "mouse", false, "shot"}, {"c", "", "sleep", true, ""}, {"d", "out", "", false, ""}, {"e", "", "mouse", false, "shot"}, {"f", "mix", "app:1", false, "app:2"}, {"g", "mixempty", "mix:master", false, ""}, {"h", "", "mixer", false, ""}, {"i", "mix", "app:2", false, ""}}
	sizes := [][2]float64{{2560, 1440}, {1920, 1080}, {3840, 2160}, {3440, 1440}, {1280, 720}, {1280, 1024}}
	var list []map[string]any
	for _, sz := range sizes {
		for _, sc := range scens {
			v := previewView(sz[0], sz[1], sc.sub)
			L := qmDoLayout(v)
			for i, t := range L.Tiles {
				if t.Act >= 0 && v.Acts[t.Act].ID == sc.focus {
					v.Focus = i
				}
				if t.Act >= 0 && v.Acts[t.Act].ID == sc.hover {
					v.Hover = i
				}
				if sc.armed && t.Act >= 0 && v.Acts[t.Act].ID == "sleep" {
					v.Acts[t.Act].Armed = true
					v.Acts[t.Act].Sub = "Pulsa A otra vez"
					v.Pulse = 0.8
				}
			}
			p := &recPainter{W: sz[0], H: sz[1], acc: v.Accent}
			v.Edit = sc.name == "i"
			if sc.name == "e" {
				qmDrawLayer(p, v, &L, qlBase)
				qmDrawLayer(p, v, &L, qlDynamic)
			} else {
				qmDraw(p, v, &L)
			}
			name := fmt.Sprintf("%dx%d-%s", int(sz[0]), int(sz[1]), sc.name)
			b, _ := json.Marshal(p.ops)
			os.WriteFile(filepath.Join(out, name+".json"), b, 0o644)
			list = append(list, map[string]any{"name": name, "w": sz[0], "h": sz[1]})
		}
	}
	b, _ := json.Marshal(list)
	os.WriteFile(filepath.Join(out, "list.json"), b, 0o644)
	fmt.Println(len(list), "escenarios")
}
