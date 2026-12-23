//go:build windows

package main

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// Mandos XInput (Xbox y compatibles). Se leen desde Go (no desde la web) para
// que funcionen siempre, para poder leer el botón Guía (XInputGetStateEx,
// ordinal 100), la batería y hacer vibrar el mando.

const (
	padUp    = 0x0001
	padDown  = 0x0002
	padLeft  = 0x0004
	padRight = 0x0008
	padStart = 0x0010
	padBack  = 0x0020
	padL3    = 0x0040
	padR3    = 0x0080
	padLB    = 0x0100
	padRB    = 0x0200
	padGuide = 0x0400
	padA     = 0x1000
	padB     = 0x2000
	padX     = 0x4000
	padY     = 0x8000
	padLT    = 0x10000
	padRT    = 0x20000

	stickDead = 15000
)

type xinputGamepad struct {
	Buttons      uint16
	LeftTrigger  byte
	RightTrigger byte
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type xinputState struct {
	Packet  uint32
	Gamepad xinputGamepad
}

type xinputVibration struct{ Left, Right uint16 }

type xinputBattery struct{ Type, Level byte }

var (
	xinputOnce       sync.Once
	xinputGetState   uintptr
	xinputSetState   uintptr
	xinputGetBattery uintptr
	xinputHasGuide   bool

	padMu        sync.Mutex
	padConnected [4]bool
	padBattery   [4]xinputBattery
	lastPadUsed  = 0
)

func loadXInput() {
	xinputOnce.Do(func() {
		for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
			h, err := windows.LoadLibraryEx(name, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
			if err != nil {
				continue
			}
			if p, err := windows.GetProcAddressByOrdinal(h, 100); err == nil && name != "xinput9_1_0.dll" {
				xinputGetState, xinputHasGuide = p, true
			} else if p, err := windows.GetProcAddress(h, "XInputGetState"); err == nil {
				xinputGetState = p
			}
			if p, err := windows.GetProcAddress(h, "XInputSetState"); err == nil {
				xinputSetState = p
			}
			if p, err := windows.GetProcAddress(h, "XInputGetBatteryInformation"); err == nil {
				xinputGetBattery = p
			}
			if xinputGetState != 0 {
				return
			}
		}
	})
}

func readPad(i int) (xinputGamepad, bool) {
	if xinputGetState != 0 {
		var st xinputState
		if r, _, _ := syscall.SyscallN(xinputGetState, uintptr(i), uintptr(unsafe.Pointer(&st))); r == 0 {
			return st.Gamepad, true
		}
	}
	// Si en ese hueco no hay un mando de Xbox, puede haber uno de PlayStation.
	return psRead(i)
}

func readBattery(i int) xinputBattery {
	if b, ok := psBattery(i); ok {
		if xinputGetState == 0 {
			return b
		}
		var st xinputState
		if r, _, _ := syscall.SyscallN(xinputGetState, uintptr(i), uintptr(unsafe.Pointer(&st))); r != 0 {
			return b
		}
	}
	var b xinputBattery
	if xinputGetBattery != 0 {
		syscall.SyscallN(xinputGetBattery, uintptr(i), 0, uintptr(unsafe.Pointer(&b)))
	}
	return b
}

func vibrate(i int, ms int, strength uint16) {
	if xinputSetState == 0 || i < 0 || !GetSettings().Vibration {
		return
	}
	v := xinputVibration{strength, strength}
	syscall.SyscallN(xinputSetState, uintptr(i), uintptr(unsafe.Pointer(&v)))
	time.Sleep(time.Duration(ms) * time.Millisecond)
	v = xinputVibration{}
	syscall.SyscallN(xinputSetState, uintptr(i), uintptr(unsafe.Pointer(&v)))
}

func vibrateLast(ms int) {
	if ms <= 0 || ms > 1000 {
		ms = 120
	}
	vibrate(lastPadUsed, ms, 28000)
}

// GamepadStatus se muestra en la barra superior y en Ajustes.
type GamepadStatus struct {
	Available bool   `json:"available"`
	Guide     bool   `json:"guide"`
	Connected []int  `json:"connected"`
	Battery   int    `json:"battery"` // -1 desconocida, 0..3
	Wired     bool   `json:"wired"`
	Summon    string `json:"summon"`
}

func gamepadStatus() GamepadStatus {
	loadXInput()
	psStart()
	s := GamepadStatus{Available: true, Guide: xinputHasGuide || psCount() > 0, Connected: []int{}, Battery: -1, Summon: GetSettings().SummonCombo}
	padMu.Lock()
	defer padMu.Unlock()
	for i, c := range padConnected {
		if c {
			s.Connected = append(s.Connected, i+1)
		}
	}
	if len(s.Connected) > 0 {
		b := padBattery[s.Connected[0]-1]
		switch b.Type {
		case 1:
			s.Wired = true
		case 2, 3:
			s.Battery = int(b.Level)
		}
	}
	return s
}

// Acciones de navegación que se envían al selector de modos.
const (
	navLeft = iota + 1
	navRight
	navUp
	navDown
	navAccept
	navCancel
	navLauncher
)

// Grabación de una combinación personalizada.
var (
	padRecMu sync.Mutex
	padRecCh chan uint32
)

func recordCombo(timeout time.Duration) (uint32, error) {
	loadXInput()
	psStart()
	if !GetSettings().GamepadEnabled {
		return 0, errors.New("activa primero «Usar el mando»")
	}
	if len(gamepadStatus().Connected) == 0 {
		return 0, errors.New("no hay ningún mando conectado")
	}
	ch := make(chan uint32, 1)
	padRecMu.Lock()
	padRecCh = ch
	padRecMu.Unlock()
	defer func() {
		padRecMu.Lock()
		padRecCh = nil
		padRecMu.Unlock()
	}()
	select {
	case m := <-ch:
		return m, nil
	case <-time.After(timeout):
		return 0, errors.New("no se pulsó ningún botón")
	}
}

var padNames = []struct {
	bit  uint32
	name string
}{
	{padLB, "LB"}, {padRB, "RB"}, {padLT, "LT"}, {padRT, "RT"},
	{padBack, "View"}, {padStart, "Menú"}, {padGuide, "Xbox"},
	{padA, "A"}, {padB, "B"}, {padX, "X"}, {padY, "Y"},
	{padL3, "L3"}, {padR3, "R3"},
	{padUp, "Arriba"}, {padDown, "Abajo"}, {padLeft, "Izquierda"}, {padRight, "Derecha"},
}

func comboLabel(mask uint32) string {
	var parts []string
	for _, p := range padNames {
		if mask&p.bit != 0 {
			parts = append(parts, p.name)
		}
	}
	return strings.Join(parts, " + ")
}

func summonMask(name string) uint32 {
	if strings.HasPrefix(name, "custom:") {
		if v, err := strconv.ParseUint(strings.TrimPrefix(name, "custom:"), 10, 32); err == nil && v != 0 {
			return uint32(v)
		}
		return 0
	}
	switch name {
	case "guide":
		if xinputHasGuide {
			return padGuide
		}
		return padBack | padStart
	case "back+start":
		return padBack | padStart
	case "lb+rb+start":
		return padLB | padRB | padStart
	case "lb+rb+back":
		return padLB | padRB | padBack
	case "l3+r3":
		return padL3 | padR3
	case "lb+rb+y":
		return padLB | padRB | padY
	case "back+x":
		return padBack | padX
	}
	return 0
}

var padButtonNames = []struct {
	bit  uint32
	name string
}{
	{padA, "a"}, {padB, "b"}, {padX, "x"}, {padY, "y"},
	{padLB, "lb"}, {padRB, "rb"}, {padLT, "lt"}, {padRT, "rt"},
	{padStart, "start"}, {padBack, "back"}, {padL3, "l3"}, {padR3, "r3"}, {padGuide, "guide"},
}

// startGamepadWatcher sondea los mandos y envía a la interfaz las pulsaciones
// solo cuando Lanzadera está en primer plano. Con Lanzadera en segundo plano
// únicamente vigila la combinación que la trae al frente.
func startGamepadWatcher() {
	loadXInput()
	psStart()
	go func() {
		var prev [4]uint32
		var prevB [4]uint32
		var mouseBlockUntil time.Time
		var nextCheck [4]time.Time
		var repeatAt [4]time.Time
		var heldDir [4]string
		var lastStatus string
		var nextBattery time.Time
		var summonBlockUntil time.Time
		var recUnion [4]uint32
		for {
			s := GetSettings()
			if !s.GamepadEnabled {
				padMu.Lock()
				padConnected = [4]bool{}
				padMu.Unlock()
				time.Sleep(time.Second)
				continue
			}
			fg := isForeground()
			anyConnected := false
			now := time.Now()
			combo := summonMask(s.SummonCombo)
			selCombo := summonMask(GetConfig().GamepadCombo)
			if selCombo == combo {
				combo = 0 // la misma combinación: manda el selector de modos
			}
			mouseCombo := summonMask(mouseComboName(s.MouseCombo))
			if mouseCombo == combo || mouseCombo == selCombo {
				mouseCombo = 0
			}
			selOpen := selectorOpen()
			pm := padMouseActive(fg)
			padRecMu.Lock()
			rec := padRecCh
			padRecMu.Unlock()
			checkBattery := now.After(nextBattery)
			if checkBattery {
				nextBattery = now.Add(15 * time.Second)
			}
			for i := 0; i < 4; i++ {
				padMu.Lock()
				conn := padConnected[i]
				padMu.Unlock()
				if !conn && now.Before(nextCheck[i]) {
					continue
				}
				g, ok := readPad(i)
				padMu.Lock()
				padConnected[i] = ok
				padMu.Unlock()
				if !ok {
					nextCheck[i] = now.Add(2 * time.Second)
					prev[i] = 0
					prevB[i] = 0
					continue
				}
				anyConnected = true
				if checkBattery || !conn {
					bat := readBattery(i)
					padMu.Lock()
					padBattery[i] = bat
					padMu.Unlock()
				}

				b := uint32(g.Buttons)
				if g.LeftTrigger > 120 {
					b |= padLT
				}
				if g.RightTrigger > 120 {
					b |= padRT
				}
				stick := uint32(0)
				if g.ThumbLX < -stickDead {
					stick |= padLeft
				} else if g.ThumbLX > stickDead {
					stick |= padRight
				}
				if g.ThumbLY > stickDead {
					stick |= padUp
				} else if g.ThumbLY < -stickDead {
					stick |= padDown
				}
				// Con el stick en diagonal manda el eje dominante.
				if stick&(padLeft|padRight) != 0 && stick&(padUp|padDown) != 0 {
					if math.Abs(float64(g.ThumbLX)) > math.Abs(float64(g.ThumbLY)) {
						stick &^= padUp | padDown
					} else {
						stick &^= padLeft | padRight
					}
				}
				all := b | stick
				pressed := b &^ prev[i]
				pb := prevB[i]
				prevB[i] = b

				// Grabando una combinación: se acumula hasta soltarlo todo.
				if rec != nil {
					recUnion[i] |= b
					if b == 0 && recUnion[i] != 0 {
						select {
						case rec <- recUnion[i]:
						default:
						}
						recUnion[i] = 0
					}
					prev[i] = all
					continue
				}
				recUnion[i] = 0

				// Selector de modos (combinación propia, funciona siempre).
				if selCombo != 0 && all&selCombo == selCombo && prev[i]&selCombo != selCombo {
					lastPadUsed = i
					if !selectorOpen() {
						selByPad.Store(true)
					}
					toggleSelector()
					padMouseSwallow(i, all)
					prev[i] = all
					continue
				}
				// Activar / desactivar el ratón con el mando (funciona siempre).
				if mouseCombo != 0 && b&mouseCombo == mouseCombo && pb&mouseCombo != mouseCombo && now.After(mouseBlockUntil) {
					lastPadUsed = i
					mouseBlockUntil = now.Add(600 * time.Millisecond)
					padMouseSwallow(i, all)
					toggleMouseCombo()
					prev[i] = all
					continue
				}
				if selOpen {
					switch {
					case pressed&padA != 0:
						lastPadUsed = i
						sendNav(navAccept)
					case pressed&padB != 0:
						sendNav(navCancel)
					case pressed&padY != 0:
						sendNav(navLauncher)
					case pressed&padX != 0:
						lastPadUsed = i
						sendNav(navMouse)
					}
					dir := 0
					switch {
					case all&padLeft != 0:
						dir = navLeft
					case all&padRight != 0:
						dir = navRight
					case all&padUp != 0:
						dir = navUp
					case all&padDown != 0:
						dir = navDown
					}
					ds := map[int]string{navLeft: "l", navRight: "r", navUp: "u", navDown: "d"}[dir]
					if dir != 0 && ds != heldDir[i] {
						sendNav(dir)
						repeatAt[i] = now.Add(380 * time.Millisecond)
					} else if dir != 0 && now.After(repeatAt[i]) {
						sendNav(dir)
						repeatAt[i] = now.Add(140 * time.Millisecond)
					}
					heldDir[i] = ds
					prev[i] = all
					continue
				}

				// Combinación para traer Lanzadera al frente… o, si ya está
				// delante, minimizarla y volver al juego.
				if combo != 0 && all&combo == combo && prev[i]&combo != combo && now.After(summonBlockUntil) {
					lastPadUsed = i
					summonBlockUntil = now.Add(700 * time.Millisecond)
					if !fg || !isVisible() {
						postShow()
						go vibrate(i, 90, 26000)
					} else {
						emit("__padCancel")
						minimizeMainWindow()
						go vibrate(i, 60, 18000)
					}
					padMouseSwallow(i, all)
					kbdPads[i].tapDirty = true
					if kbdOpen() {
						toggleOnScreenKeyboard()
					}
					prev[i] = all
					continue
				}

				// Teclado en pantalla de Lanzadera abierto: el mando escribe.
				if kbdOpen() && !fg {
					handlePadKbd(i, g, b, pb, now)
					prev[i] = all
					continue
				}

				// Ratón con el mando: fuera de Lanzadera y sin juego delante.
				if pm {
					handlePadMouse(i, g, b, pb, now)
					prev[i] = all
					continue
				}

				if fg {
					for _, p := range padButtonNames {
						if pressed&p.bit != 0 {
							lastPadUsed = i
							emit("__pad", p.name, false)
						}
					}
					dir := ""
					switch {
					case all&padUp != 0:
						dir = "up"
					case all&padDown != 0:
						dir = "down"
					case all&padLeft != 0:
						dir = "left"
					case all&padRight != 0:
						dir = "right"
					}
					if dir != "" && dir != heldDir[i] {
						lastPadUsed = i
						emit("__pad", dir, false)
						repeatAt[i] = now.Add(400 * time.Millisecond)
					} else if dir != "" && now.After(repeatAt[i]) {
						emit("__pad", dir, true)
						repeatAt[i] = now.Add(110 * time.Millisecond)
					}
					heldDir[i] = dir
					// Stick derecho: desplazamiento suave.
					if ry := int(g.ThumbRY); ry > stickDead || ry < -stickDead {
						emit("__padScroll", -float64(ry)/32768.0)
					}
				}
				prev[i] = all
			}

			if st := gamepadStatusKey(); st != lastStatus {
				lastStatus = st
				emit("__onPadStatus", gamepadStatus())
			}
			switch {
			case anyConnected && (pm || kbdOpen()):
				time.Sleep(8 * time.Millisecond)
			case anyConnected && (fg || selOpen):
				time.Sleep(16 * time.Millisecond)
			case anyConnected:
				time.Sleep(40 * time.Millisecond)
			default:
				time.Sleep(400 * time.Millisecond)
			}
		}
	}()
}

func gamepadStatusKey() string {
	padMu.Lock()
	defer padMu.Unlock()
	k := ""
	for i, c := range padConnected {
		if c {
			k += string(rune('1'+i)) + string(rune('a'+padBattery[i].Type%16)) + string(rune('0'+padBattery[i].Level%10))
		}
	}
	return k
}
