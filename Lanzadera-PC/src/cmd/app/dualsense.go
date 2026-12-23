//go:build windows

package main

// Mandos de PlayStation (DualSense, DualSense Edge y DualShock 4) leídos
// directamente por HID, sin programas extra. Se presentan al resto de
// Lanzadera como si fueran mandos XInput: Cruz = A, Círculo = B, Cuadrado = X,
// Triángulo = Y, L1/R1 = LB/RB, Crear = View, Options = Menú, PS = Guía y el
// panel táctil = View.

import (
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var hidGUID = windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF, Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}

type psPad struct {
	path     string
	h        windows.Handle
	ds4      bool // DualShock 4 (otro formato de informe)
	wireless bool
	mu       sync.Mutex
	state    xinputGamepad
	battery  xinputBattery
	ok       bool
}

var (
	psMu    sync.Mutex
	psPads  []*psPad
	psOnce  sync.Once
	psKnown = map[string]bool{}
)

// psStart busca mandos de PlayStation cada pocos segundos.
func psStart() {
	psOnce.Do(func() {
		go func() {
			for {
				psScan()
				time.Sleep(3 * time.Second)
			}
		}()
	})
}

func psScan() {
	list, err := windows.CM_Get_Device_Interface_List("", &hidGUID, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return
	}
	for _, p := range list {
		lp := strings.ToLower(p)
		// USB: «vid_054c&pid_0ce6»; Bluetooth: «vid&0002054c_pid&0ce6».
		if !strings.Contains(lp, "vid_054c") && !strings.Contains(lp, "vid&0002054c") {
			continue
		}
		pid := func(id string) bool { return strings.Contains(lp, "pid_"+id) || strings.Contains(lp, "pid&"+id) }
		ds4 := false
		switch {
		case pid("0ce6"), pid("0df2"): // DualSense / Edge
		case pid("05c4"), pid("09cc"), pid("0ba0"): // DualShock 4
			ds4 = true
		default:
			continue
		}
		// Un mismo mando puede publicar varias interfaces (col01, col02…):
		// solo sirve la del informe de entrada principal.
		if strings.Contains(lp, "&col") && !strings.Contains(lp, "&col01") {
			continue
		}
		psMu.Lock()
		known := psKnown[lp]
		psMu.Unlock()
		if known {
			continue
		}
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(p), windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			h, err = windows.CreateFile(windows.StringToUTF16Ptr(p), windows.GENERIC_READ,
				windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
			if err != nil {
				continue
			}
		}
		pad := &psPad{path: lp, h: h, ds4: ds4, wireless: strings.Contains(lp, "00001124-0000-1000-8000-00805f9b34fb") || strings.Contains(lp, "bth")}
		psMu.Lock()
		psKnown[lp] = true
		psPads = append(psPads, pad)
		psMu.Unlock()
		if !ds4 && pad.wireless {
			// Por Bluetooth el DualSense empieza en modo simple; leer el
			// informe de características 0x05 lo pasa al informe completo.
			buf := make([]byte, 41)
			buf[0] = 0x05
			procHidDGetFeature.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		}
		go pad.loop()
	}
}

var procHidDGetFeature = windows.NewLazySystemDLL("hid.dll").NewProc("HidD_GetFeature")

func (p *psPad) loop() {
	buf := make([]byte, 128)
	for {
		var n uint32
		if err := windows.ReadFile(p.h, buf, &n, nil); err != nil || n == 0 {
			break
		}
		p.parse(buf[:n])
	}
	windows.CloseHandle(p.h)
	psMu.Lock()
	delete(psKnown, p.path)
	for i, x := range psPads {
		if x == p {
			psPads = append(psPads[:i], psPads[i+1:]...)
			break
		}
	}
	psMu.Unlock()
}

func (p *psPad) parse(r []byte) {
	if len(r) < 10 {
		return
	}
	dsLayout := false
	o := 1
	switch {
	case p.ds4 && r[0] == 0x01:
	case p.ds4 && r[0] == 0x11 && len(r) >= 12:
		o = 3
	case !p.ds4 && r[0] == 0x01 && len(r) >= 40:
		dsLayout = true
	case !p.ds4 && r[0] == 0x31 && len(r) >= 40:
		dsLayout, o = true, 2
	case !p.ds4 && r[0] == 0x01:
		// DualSense por Bluetooth en modo simple: mismo orden que el DS4
	default:
		return
	}
	lx, ly, rx, ry := r[o], r[o+1], r[o+2], r[o+3]
	var b0, b1, b2, l2, r2 byte
	if dsLayout {
		l2, r2 = r[o+4], r[o+5]
		b0, b1, b2 = r[o+7], r[o+8], r[o+9]
	} else {
		b0, b1, b2 = r[o+4], r[o+5], r[o+6]
		if len(r) > o+8 {
			l2, r2 = r[o+7], r[o+8]
		}
	}
	var btn uint16
	switch b0 & 0x0F { // cruceta
	case 0:
		btn |= padUp
	case 1:
		btn |= padUp | padRight
	case 2:
		btn |= padRight
	case 3:
		btn |= padDown | padRight
	case 4:
		btn |= padDown
	case 5:
		btn |= padDown | padLeft
	case 6:
		btn |= padLeft
	case 7:
		btn |= padUp | padLeft
	}
	set := func(on bool, bit uint16) {
		if on {
			btn |= bit
		}
	}
	set(b0&0x10 != 0, padX) // cuadrado
	set(b0&0x20 != 0, padA) // cruz
	set(b0&0x40 != 0, padB) // círculo
	set(b0&0x80 != 0, padY) // triángulo
	set(b1&0x01 != 0, padLB)
	set(b1&0x02 != 0, padRB)
	set(b1&0x10 != 0, padBack)  // Crear / Share
	set(b1&0x20 != 0, padStart) // Options
	set(b1&0x40 != 0, padL3)
	set(b1&0x80 != 0, padR3)
	set(b2&0x01 != 0, padGuide) // PS
	set(b2&0x02 != 0, padBack)  // panel táctil
	axis := func(v byte, invert bool) int16 {
		x := (int(v) - 128) * 257
		if invert {
			x = -x - 1
		}
		if x > 32767 {
			x = 32767
		}
		if x < -32768 {
			x = -32768
		}
		return int16(x)
	}
	g := xinputGamepad{Buttons: btn, LeftTrigger: l2, RightTrigger: r2,
		ThumbLX: axis(lx, false), ThumbLY: axis(ly, true), ThumbRX: axis(rx, false), ThumbRY: axis(ry, true)}
	bat := xinputBattery{Type: 1}
	if p.wireless {
		bat = xinputBattery{Type: 2, Level: 255}
	}
	if dsLayout && len(r) > o+52 { // estado de la batería del DualSense
		st := r[o+52]
		lvl := int(st & 0x0F) // 0..10
		charging := st&0xF0 == 0x10
		if p.wireless && !charging {
			bat.Level = byte(min(3, lvl*4/11))
		}
	}
	p.mu.Lock()
	p.state, p.ok = g, true
	p.battery = bat
	p.mu.Unlock()
}

// psRead: el mando de PlayStation número j ocupa el hueco 3-j (los de Xbox
// empiezan por el 0).
func psRead(slot int) (xinputGamepad, bool) {
	psMu.Lock()
	j := 3 - slot
	var p *psPad
	if j >= 0 && j < len(psPads) {
		p = psPads[j]
	}
	psMu.Unlock()
	if p == nil {
		return xinputGamepad{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state, p.ok
}

func psBattery(slot int) (xinputBattery, bool) {
	psMu.Lock()
	j := 3 - slot
	var p *psPad
	if j >= 0 && j < len(psPads) {
		p = psPads[j]
	}
	psMu.Unlock()
	if p == nil {
		return xinputBattery{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.battery
	if b.Level == 255 {
		b.Level = 0
		b.Type = 0 // sin dato todavía
	}
	return b, true
}

// psCount: cuántos mandos de PlayStation hay conectados.
func psCount() int {
	psMu.Lock()
	defer psMu.Unlock()
	return len(psPads)
}
