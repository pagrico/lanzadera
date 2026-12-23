//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"lanzadera/internal/win"
)

// ---------------------------------------------------------------------------
// Estructuras de la API CCD (QueryDisplayConfig / SetDisplayConfig)

type luid struct {
	Low  uint32
	High int32
}

type pathSourceInfo struct {
	AdapterID   luid
	ID          uint32
	ModeInfoIdx uint32
	StatusFlags uint32
}

type rational struct{ Num, Den uint32 }

type pathTargetInfo struct {
	AdapterID        luid
	ID               uint32
	ModeInfoIdx      uint32
	OutputTechnology uint32
	Rotation         uint32
	Scaling          uint32
	RefreshRate      rational
	ScanLineOrdering uint32
	TargetAvailable  int32
	StatusFlags      uint32
}

type pathInfo struct {
	Source pathSourceInfo
	Target pathTargetInfo
	Flags  uint32
}

type modeInfo struct {
	InfoType  uint32
	ID        uint32
	AdapterID luid
	Data      [6]uint64
}

type deviceInfoHeader struct {
	Type      uint32
	Size      uint32
	AdapterID luid
	ID        uint32
}

type targetDeviceName struct {
	Header                    deviceInfoHeader
	Flags                     uint32
	OutputTechnology          uint32
	EdidManufactureID         uint16
	EdidProductCodeID         uint16
	ConnectorInstance         uint32
	MonitorFriendlyDeviceName [64]uint16
	MonitorDevicePath         [128]uint16
}

type sourceDeviceName struct {
	Header            deviceInfoHeader
	ViewGdiDeviceName [32]uint16
}

const (
	qdcAllPaths        = 0x1
	qdcOnlyActivePaths = 0x2

	sdcTopologySupplied       = 0x10
	sdcUseSuppliedDisplayConf = 0x20
	sdcApply                  = 0x80
	sdcSaveToDatabase         = 0x200
	sdcAllowChanges           = 0x400
	sdcAllowPathOrderChanges  = 0x2000
	pathActive                = 0x1
	modeIdxInvalid            = 0xFFFFFFFF
	devInfoGetSourceName      = 1
	devInfoGetTargetName      = 2
	errInsufficientBuffer     = 122
	outputTechInternal        = 0x80000000
	enumCurrentSettings       = 0xFFFFFFFF
	dmPosition                = 0x00000020
	dmDisplayOrientation      = 0x00000080
	dmPelsWidth               = 0x00080000
	dmPelsHeight              = 0x00100000
	dmDisplayFrequency        = 0x00400000
	cdsUpdateRegistry         = 0x00000001
	cdsSetPrimary             = 0x00000010
	cdsNoReset                = 0x10000000
	dispChangeSuccessful      = 0
	dispChangeRestart         = 1
)

var (
	procGetDisplayConfigBufferSizes = win.User32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig          = win.User32.NewProc("QueryDisplayConfig")
	procSetDisplayConfig            = win.User32.NewProc("SetDisplayConfig")
	procDisplayConfigGetDeviceInfo  = win.User32.NewProc("DisplayConfigGetDeviceInfo")
	procDisplayConfigSetDevInfo     = win.User32.NewProc("DisplayConfigSetDeviceInfo")
	procEnumDisplaySettingsExW      = win.User32.NewProc("EnumDisplaySettingsExW")
	procChangeDisplaySettingsExW    = win.User32.NewProc("ChangeDisplaySettingsExW")
)

// devMode es DEVMODEW con la parte de pantallas de la unión.
type devMode struct {
	DeviceName         [32]uint16
	SpecVersion        uint16
	DriverVersion      uint16
	Size               uint16
	DriverExtra        uint16
	Fields             uint32
	PositionX          int32
	PositionY          int32
	DisplayOrientation uint32
	DisplayFixedOutput uint32
	Color              int16
	Duplex             int16
	YResolution        int16
	TTOption           int16
	Collate            int16
	FormName           [32]uint16
	LogPixels          uint16
	BitsPerPel         uint32
	PelsWidth          uint32
	PelsHeight         uint32
	DisplayFlags       uint32
	DisplayFrequency   uint32
	ICMMethod          uint32
	ICMIntent          uint32
	MediaType          uint32
	DitherType         uint32
	Reserved1          uint32
	Reserved2          uint32
	PanningWidth       uint32
	PanningHeight      uint32
}

func newDevMode() devMode {
	var dm devMode
	dm.Size = uint16(unsafe.Sizeof(dm))
	return dm
}

// ---------------------------------------------------------------------------
// Modelo que se envía a la interfaz

// VideoMode es una resolución nativa (sin rotar) con su frecuencia.
type VideoMode struct {
	W  int `json:"w"`
	H  int `json:"h"`
	Hz int `json:"hz"`
}

// Monitor describe una pantalla conectada (activa o no).
type Monitor struct {
	ID          string      `json:"id"`   // ruta del dispositivo, estable
	Name        string      `json:"name"` // nombre amigable
	Connector   string      `json:"connector"`
	Active      bool        `json:"active"`
	Primary     bool        `json:"primary"`
	GdiName     string      `json:"gdiName"`
	W           int         `json:"w"` // resolución nativa (sin rotar)
	H           int         `json:"h"`
	Hz          int         `json:"hz"`
	X           int         `json:"x"`
	Y           int         `json:"y"`
	Orientation int         `json:"orientation"` // 0,1,2,3 = 0º,90º,180º,270º
	Modes       []VideoMode `json:"modes"`
	Scale       int         `json:"scale"`      // escala actual en % (0 = desconocida)
	Scales      []int       `json:"scales"`     // escalas permitidas
	HDRSupport  bool        `json:"hdrSupport"` // admite HDR / color avanzado
	HDROn       bool        `json:"hdrOn"`

	adapter    luid
	target     uint32
	srcAdapter luid
	srcID      uint32
}

func connectorName(t uint32) string {
	switch t {
	case 0:
		return "VGA"
	case 4:
		return "DVI"
	case 5:
		return "HDMI"
	case 6:
		return "LVDS"
	case 10:
		return "DisplayPort"
	case 11:
		return "DisplayPort interno"
	case 15:
		return "Miracast"
	case outputTechInternal:
		return "Interna"
	}
	return "Otro"
}

func queryConfig(flags uint32) ([]pathInfo, []modeInfo, error) {
	for attempt := 0; attempt < 5; attempt++ {
		var np, nm uint32
		r, _, _ := procGetDisplayConfigBufferSizes.Call(uintptr(flags), uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&nm)))
		if r != 0 {
			return nil, nil, fmt.Errorf("GetDisplayConfigBufferSizes: %d", r)
		}
		paths := make([]pathInfo, np+1)
		modes := make([]modeInfo, nm+1)
		r, _, _ = procQueryDisplayConfig.Call(uintptr(flags),
			uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&paths[0])),
			uintptr(unsafe.Pointer(&nm)), uintptr(unsafe.Pointer(&modes[0])), 0)
		if r == errInsufficientBuffer {
			continue
		}
		if r != 0 {
			return nil, nil, fmt.Errorf("QueryDisplayConfig: %d", r)
		}
		return paths[:np], modes[:nm], nil
	}
	return nil, nil, errors.New("QueryDisplayConfig: la configuración cambiaba continuamente")
}

func targetName(adapter luid, id uint32) (friendly, path string, tech uint32) {
	var t targetDeviceName
	t.Header.Type = devInfoGetTargetName
	t.Header.Size = uint32(unsafe.Sizeof(t))
	t.Header.AdapterID = adapter
	t.Header.ID = id
	r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&t)))
	if r != 0 {
		return "", "", 0
	}
	return utf16ToString(t.MonitorFriendlyDeviceName[:]), utf16ToString(t.MonitorDevicePath[:]), t.OutputTechnology
}

func sourceGdiName(adapter luid, id uint32) string {
	var s sourceDeviceName
	s.Header.Type = devInfoGetSourceName
	s.Header.Size = uint32(unsafe.Sizeof(s))
	s.Header.AdapterID = adapter
	s.Header.ID = id
	r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&s)))
	if r != 0 {
		return ""
	}
	return utf16ToString(s.ViewGdiDeviceName[:])
}

func utf16ToString(b []uint16) string {
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	r := make([]rune, 0, n)
	for i := 0; i < n; i++ {
		c := rune(b[i])
		if c >= 0xD800 && c < 0xDC00 && i+1 < n {
			c = (c-0xD800)<<10 + (rune(b[i+1]) - 0xDC00) + 0x10000
			i++
		}
		r = append(r, c)
	}
	return string(r)
}

func monitorKey(adapter luid, target uint32) string {
	return fmt.Sprintf("%d:%d:%d", adapter.High, adapter.Low, target)
}

// currentSettings lee la configuración actual de un dispositivo GDI.
func currentSettings(gdi string) (devMode, bool) {
	dm := newDevMode()
	r, _, _ := procEnumDisplaySettingsExW.Call(win.StrP(gdi), enumCurrentSettings, uintptr(unsafe.Pointer(&dm)), 0)
	return dm, r != 0
}

// listModes enumera las resoluciones/frecuencias admitidas (nativas, sin rotar).
func listModes(gdi string) []VideoMode {
	seen := map[VideoMode]bool{}
	var out []VideoMode
	for i := 0; ; i++ {
		dm := newDevMode()
		r, _, _ := procEnumDisplaySettingsExW.Call(win.StrP(gdi), uintptr(i), uintptr(unsafe.Pointer(&dm)), 0)
		if r == 0 {
			break
		}
		if dm.BitsPerPel != 32 && dm.BitsPerPel != 0 {
			continue
		}
		w, h := int(dm.PelsWidth), int(dm.PelsHeight)
		if dm.DisplayOrientation == 1 || dm.DisplayOrientation == 3 {
			w, h = h, w
		}
		m := VideoMode{w, h, int(dm.DisplayFrequency)}
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.W*a.H != b.W*b.H {
			return a.W*a.H > b.W*b.H
		}
		if a.W != b.W {
			return a.W > b.W
		}
		return a.Hz > b.Hz
	})
	return out
}

// GetMonitors devuelve todas las pantallas conectadas.
func GetMonitors() ([]Monitor, error) {
	paths, _, err := queryConfig(qdcAllPaths)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*Monitor{}
	var order []string
	for _, p := range paths {
		if p.Target.TargetAvailable == 0 {
			continue
		}
		key := monitorKey(p.Target.AdapterID, p.Target.ID)
		m, ok := byKey[key]
		if !ok {
			friendly, devPath, tech := targetName(p.Target.AdapterID, p.Target.ID)
			if devPath == "" {
				devPath = key
			}
			if friendly == "" {
				if tech == outputTechInternal || tech == 6 || tech == 11 {
					friendly = "Pantalla integrada"
				} else {
					friendly = "Pantalla genérica"
				}
			}
			m = &Monitor{ID: strings.ToLower(devPath), Name: friendly, Connector: connectorName(tech), adapter: p.Target.AdapterID, target: p.Target.ID}
			byKey[key] = m
			order = append(order, key)
		}
		if p.Flags&pathActive != 0 && !m.Active {
			m.Active = true
			m.GdiName = sourceGdiName(p.Source.AdapterID, p.Source.ID)
			m.srcAdapter, m.srcID = p.Source.AdapterID, p.Source.ID
		}
	}
	out := make([]Monitor, 0, len(order))
	for _, k := range order {
		m := byKey[k]
		if m.Active && m.GdiName != "" {
			if dm, ok := currentSettings(m.GdiName); ok {
				m.Orientation = int(dm.DisplayOrientation)
				m.W, m.H = int(dm.PelsWidth), int(dm.PelsHeight)
				if m.Orientation == 1 || m.Orientation == 3 {
					m.W, m.H = m.H, m.W
				}
				m.Hz = int(dm.DisplayFrequency)
				m.X, m.Y = int(dm.PositionX), int(dm.PositionY)
				m.Primary = m.X == 0 && m.Y == 0
			}
			m.Modes = listModes(m.GdiName)
			m.Scale, m.Scales = getScale(m.srcAdapter, m.srcID)
			m.HDRSupport, m.HDROn = getHDR(m.adapter, m.target)
		}
		out = append(out, *m)
	}
	rememberMonitors(out)
	// Nombres repetidos (dos monitores iguales): numerarlos.
	count := map[string]int{}
	for _, m := range out {
		count[m.Name]++
	}
	seen := map[string]int{}
	for i := range out {
		if count[out[i].Name] > 1 {
			seen[out[i].Name]++
			out[i].Name = fmt.Sprintf("%s (%d)", out[i].Name, seen[out[i].Name])
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Aplicar una configuración

// setTopology activa exactamente las pantallas indicadas (por ID).
func setTopology(wanted map[string]bool) error {
	paths, modes, err := queryConfig(qdcAllPaths)
	if err != nil {
		return err
	}
	type tgt struct {
		adapter luid
		id      uint32
	}
	idOf := map[tgt]string{}
	getID := func(a luid, id uint32) string {
		k := tgt{a, id}
		if v, ok := idOf[k]; ok {
			return v
		}
		_, dp, _ := targetName(a, id)
		if dp == "" {
			dp = monitorKey(a, id)
		}
		dp = strings.ToLower(dp)
		idOf[k] = dp
		return dp
	}

	// ¿Ya coincide la topología actual?
	activeNow := map[string]bool{}
	for _, p := range paths {
		if p.Flags&pathActive != 0 {
			activeNow[getID(p.Target.AdapterID, p.Target.ID)] = true
		}
	}
	same := len(activeNow) == len(wanted)
	for id := range wanted {
		if !activeNow[id] {
			same = false
		}
	}
	if same {
		return nil
	}

	type srcKey struct {
		adapter luid
		id      uint32
	}
	usedSrc := map[srcKey]bool{}
	chosen := map[int]bool{}
	doneTarget := map[string]bool{}

	// 1) Mantener las rutas activas de pantallas que siguen encendidas.
	for i, p := range paths {
		if p.Flags&pathActive == 0 {
			continue
		}
		id := getID(p.Target.AdapterID, p.Target.ID)
		sk := srcKey{p.Source.AdapterID, p.Source.ID}
		if wanted[id] && !doneTarget[id] && !usedSrc[sk] {
			chosen[i] = true
			usedSrc[sk] = true
			doneTarget[id] = true
		}
	}
	// 2) Buscar una ruta libre para las pantallas que hay que encender.
	for i, p := range paths {
		if p.Target.TargetAvailable == 0 {
			continue
		}
		id := getID(p.Target.AdapterID, p.Target.ID)
		sk := srcKey{p.Source.AdapterID, p.Source.ID}
		if wanted[id] && !doneTarget[id] && !usedSrc[sk] {
			chosen[i] = true
			usedSrc[sk] = true
			doneTarget[id] = true
		}
	}
	for id := range wanted {
		if !doneTarget[id] {
			return fmt.Errorf("no se encontró una salida libre para la pantalla %s", id)
		}
	}

	for i := range paths {
		if chosen[i] {
			wasActive := paths[i].Flags&pathActive != 0
			paths[i].Flags |= pathActive
			if !wasActive {
				paths[i].Source.ModeInfoIdx = modeIdxInvalid
				paths[i].Target.ModeInfoIdx = modeIdxInvalid
			}
		} else {
			paths[i].Flags &^= pathActive
		}
	}
	// Solo se pasan las rutas activas.
	var act []pathInfo
	for i := range paths {
		if chosen[i] {
			act = append(act, paths[i])
		}
	}
	// Solo se pasan los modos que usan esas rutas (reindexados).
	var used []modeInfo
	remap := map[uint32]uint32{}
	ref := func(idx *uint32) {
		if *idx == modeIdxInvalid || int(*idx) >= len(modes) {
			*idx = modeIdxInvalid
			return
		}
		n, ok := remap[*idx]
		if !ok {
			n = uint32(len(used))
			used = append(used, modes[*idx])
			remap[*idx] = n
		}
		*idx = n
	}
	for i := range act {
		ref(&act[i].Source.ModeInfoIdx)
		ref(&act[i].Target.ModeInfoIdx)
	}
	var modesPtr uintptr
	if len(used) > 0 {
		modesPtr = uintptr(unsafe.Pointer(&used[0]))
	}
	r, _, _ := procSetDisplayConfig.Call(uintptr(len(act)), uintptr(unsafe.Pointer(&act[0])),
		uintptr(len(used)), modesPtr,
		sdcApply|sdcUseSuppliedDisplayConf|sdcAllowChanges|sdcSaveToDatabase)
	if r == 0 {
		return nil
	}
	// Plan B: dejar que Windows elija los modos de su base de datos.
	for i := range act {
		act[i].Source.ModeInfoIdx = modeIdxInvalid
		act[i].Target.ModeInfoIdx = modeIdxInvalid
	}
	r2, _, _ := procSetDisplayConfig.Call(uintptr(len(act)), uintptr(unsafe.Pointer(&act[0])), 0, 0,
		sdcApply|sdcTopologySupplied|sdcAllowPathOrderChanges)
	if r2 == 0 {
		return nil
	}
	r3, _, _ := procSetDisplayConfig.Call(uintptr(len(act)), uintptr(unsafe.Pointer(&act[0])), 0, 0,
		sdcApply|sdcUseSuppliedDisplayConf|sdcAllowChanges|sdcSaveToDatabase)
	if r3 == 0 {
		return nil
	}
	return fmt.Errorf("Windows rechazó la combinación de pantallas (códigos %d/%d/%d)", r, r2, r3)
}

// ApplyDisplays aplica la parte de pantallas de un modo.
func ApplyDisplays(settings []DisplaySetting) error {
	monitors, err := GetMonitors()
	if err != nil {
		return err
	}
	connected := map[string]Monitor{}
	for _, m := range monitors {
		connected[m.ID] = m
	}
	cfg := map[string]DisplaySetting{}
	for _, s := range settings {
		cfg[s.MonitorID] = s
	}

	// Pantallas que deben quedar encendidas.
	wanted := map[string]bool{}
	for _, m := range monitors {
		if s, ok := cfg[m.ID]; ok {
			if s.Enabled {
				wanted[m.ID] = true
			}
		} else if m.Active {
			wanted[m.ID] = true // no la gestiona este modo: se deja como está
		}
	}
	if len(wanted) == 0 {
		return errors.New("este modo apagaría todas las pantallas conectadas; revisa su configuración")
	}
	if err := setTopology(wanted); err != nil {
		return err
	}

	// Esperar a que Windows termine de encender las pantallas.
	var mons []Monitor
	for i := 0; i < 20; i++ {
		mons, err = GetMonitors()
		if err == nil {
			ok := true
			for id := range wanted {
				found := false
				for _, m := range mons {
					if m.ID == id && m.Active && m.GdiName != "" {
						found = true
					}
				}
				if !found {
					ok = false
				}
			}
			if ok {
				break
			}
		}
		time.Sleep(150 * time.Millisecond)
	}

	// Resolución, frecuencia, orientación, posición y principal.
	type plan struct {
		m       Monitor
		s       DisplaySetting
		managed bool
		w, h    int // tamaño final (rotado)
		hz      int
		orient  int
		x, y    int
	}
	var plans []*plan
	var primary *plan
	for _, m := range mons {
		if !m.Active || m.GdiName == "" {
			continue
		}
		p := &plan{m: m, orient: m.Orientation, hz: m.Hz, x: m.X, y: m.Y}
		nw, nh := m.W, m.H
		if s, ok := cfg[m.ID]; ok && s.Enabled {
			p.s, p.managed = s, true
			if s.Width > 0 && s.Height > 0 && modeSupported(m.Modes, s.Width, s.Height, 0) {
				nw, nh = s.Width, s.Height
				if s.Refresh > 0 && modeSupported(m.Modes, s.Width, s.Height, s.Refresh) {
					p.hz = s.Refresh
				} else {
					p.hz = bestHz(m.Modes, s.Width, s.Height)
				}
			}
			p.orient = s.Orientation & 3
			if s.Primary {
				primary = p
			}
		}
		if p.orient == 1 || p.orient == 3 {
			p.w, p.h = nh, nw
		} else {
			p.w, p.h = nw, nh
		}
		plans = append(plans, p)
	}
	if len(plans) == 0 {
		return errors.New("no hay pantallas activas tras el cambio")
	}
	if primary == nil {
		for _, p := range plans {
			if p.m.Primary {
				primary = p
			}
		}
		if primary == nil {
			primary = plans[0]
		}
	}

	// Posiciones: si todas las pantallas gestionadas tienen posición manual se
	// respetan; si no, se colocan en fila a la derecha de la principal.
	manual := true
	for _, p := range plans {
		if !p.managed || p.s.AutoPosition {
			manual = false
		}
	}
	if manual {
		for _, p := range plans {
			p.x, p.y = p.s.X, p.s.Y
		}
	} else {
		sort.SliceStable(plans, func(i, j int) bool {
			if plans[i] == primary {
				return true
			}
			if plans[j] == primary {
				return false
			}
			return plans[i].m.X < plans[j].m.X
		})
		x := 0
		for _, p := range plans {
			p.x, p.y = x, 0
			x += p.w
		}
	}
	dx, dy := primary.x, primary.y
	for _, p := range plans {
		p.x -= dx
		p.y -= dy
	}

	var errs []string
	for _, p := range plans {
		dm, ok := currentSettings(p.m.GdiName)
		if !ok {
			continue
		}
		dm.PelsWidth, dm.PelsHeight = uint32(p.w), uint32(p.h)
		dm.DisplayFrequency = uint32(p.hz)
		dm.DisplayOrientation = uint32(p.orient)
		dm.PositionX, dm.PositionY = int32(p.x), int32(p.y)
		dm.Fields = dmPelsWidth | dmPelsHeight | dmDisplayFrequency | dmDisplayOrientation | dmPosition
		flags := uintptr(cdsUpdateRegistry | cdsNoReset)
		if p == primary {
			flags |= cdsSetPrimary
		}
		r, _, _ := procChangeDisplaySettingsExW.Call(win.StrP(p.m.GdiName), uintptr(unsafe.Pointer(&dm)), 0, flags, 0)
		if int32(r) != dispChangeSuccessful && int32(r) != dispChangeRestart {
			errs = append(errs, fmt.Sprintf("%s (código %d)", p.m.Name, int32(r)))
		}
	}
	procChangeDisplaySettingsExW.Call(0, 0, 0, 0, 0)

	// Comprobar que la principal es la que pide el modo. Al pasar de una sola
	// pantalla a varias, Windows a veces ignora CDS_SET_PRIMARY: en ese caso se
	// colocan las pantallas directamente con la API moderna (la principal es la
	// que queda en 0,0).
	want := map[string][2]int{}
	for _, p := range plans {
		want[p.m.ID] = [2]int{p.x, p.y}
	}
	for attempt := 0; attempt < 3; attempt++ {
		time.Sleep(250 * time.Millisecond)
		if primaryIs(primary.m.ID) {
			break
		}
		if err := ccdSetPositions(want); err != nil && attempt == 2 {
			errs = append(errs, "pantalla principal: "+err.Error())
		}
	}

	// Escala y HDR (después de la resolución: la escala recomendada depende de ella).
	needExtra := false
	for _, p := range plans {
		if p.managed && (p.s.Scale > 0 || p.s.HDR != 0) {
			needExtra = true
		}
	}
	if needExtra {
		time.Sleep(300 * time.Millisecond)
		if fresh, err := GetMonitors(); err == nil {
			for _, p := range plans {
				if !p.managed {
					continue
				}
				for _, m := range fresh {
					if m.ID != p.m.ID || !m.Active {
						continue
					}
					if p.s.Scale > 0 && p.s.Scale != m.Scale {
						if err := setScale(m.srcAdapter, m.srcID, p.s.Scale); err != nil {
							errs = append(errs, m.Name+": escala "+err.Error())
						}
					}
					if p.s.HDR != 0 && m.HDRSupport && (p.s.HDR == 1) != m.HDROn {
						if err := setHDR(m.adapter, m.target, p.s.HDR == 1); err != nil {
							errs = append(errs, m.Name+": HDR "+err.Error())
						}
					}
				}
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("no se pudo ajustar: %s", strings.Join(errs, ", "))
	}
	return nil
}

func modeSupported(modes []VideoMode, w, h, hz int) bool {
	for _, m := range modes {
		if m.W == w && m.H == h && (hz == 0 || m.Hz == hz) {
			return true
		}
	}
	return false
}

func bestHz(modes []VideoMode, w, h int) int {
	best := 60
	found := false
	for _, m := range modes {
		if m.W == w && m.H == h && (!found || m.Hz > best) {
			best, found = m.Hz, true
		}
	}
	return best
}

// ---------------------------------------------------------------------------
// Caché de resoluciones: una pantalla apagada no informa de sus modos, así que
// se recuerdan los de la última vez que estuvo encendida.

type cachedMonitor struct {
	W     int         `json:"w"`
	H     int         `json:"h"`
	Hz    int         `json:"hz"`
	Modes []VideoMode `json:"modes"`
}

var (
	monCacheMu     sync.Mutex
	monCache       map[string]cachedMonitor
	monCacheLoaded bool
)

func monCachePath() string { return filepath.Join(dataDir(), "monitores.json") }

func rememberMonitors(mons []Monitor) {
	monCacheMu.Lock()
	defer monCacheMu.Unlock()
	if !monCacheLoaded {
		monCache = map[string]cachedMonitor{}
		if b, err := os.ReadFile(monCachePath()); err == nil {
			json.Unmarshal(b, &monCache)
		}
		monCacheLoaded = true
	}
	changed := false
	for i := range mons {
		m := &mons[i]
		if m.Active && len(m.Modes) > 0 {
			c := cachedMonitor{W: m.W, H: m.H, Hz: m.Hz, Modes: m.Modes}
			old, ok := monCache[m.ID]
			if !ok || old.W != c.W || old.H != c.H || old.Hz != c.Hz || len(old.Modes) != len(c.Modes) {
				monCache[m.ID] = c
				changed = true
			}
		} else if c, ok := monCache[m.ID]; ok {
			m.Modes = c.Modes
			if m.W == 0 {
				m.W, m.H, m.Hz = c.W, c.H, c.Hz
			}
		}
	}
	if changed {
		if b, err := json.Marshal(monCache); err == nil {
			os.WriteFile(monCachePath(), b, 0o644)
		}
	}
}

// primaryIs indica si la pantalla principal actual es la del ID dado.
func primaryIs(id string) bool {
	mons, err := GetMonitors()
	if err != nil {
		return true
	}
	for _, m := range mons {
		if m.Active && m.Primary {
			return m.ID == id
		}
	}
	return false
}

// ccdSetPositions coloca las pantallas activas en las posiciones dadas (la
// que queda en 0,0 pasa a ser la principal) usando SetDisplayConfig.
func ccdSetPositions(pos map[string][2]int) error {
	paths, modes, err := queryConfig(qdcOnlyActivePaths)
	if err != nil {
		return err
	}
	changed := false
	for _, p := range paths {
		if p.Flags&pathActive == 0 {
			continue
		}
		_, dp, _ := targetName(p.Target.AdapterID, p.Target.ID)
		if dp == "" {
			dp = monitorKey(p.Target.AdapterID, p.Target.ID)
		}
		xy, ok := pos[strings.ToLower(dp)]
		idx := p.Source.ModeInfoIdx
		if !ok || idx == modeIdxInvalid || int(idx) >= len(modes) || modes[idx].InfoType != 1 {
			continue
		}
		// DISPLAYCONFIG_SOURCE_MODE: width, height, pixelFormat, position.x, position.y
		b := (*[48]byte)(unsafe.Pointer(&modes[idx].Data[0]))
		*(*int32)(unsafe.Pointer(&b[12])) = int32(xy[0])
		*(*int32)(unsafe.Pointer(&b[16])) = int32(xy[1])
		changed = true
	}
	if !changed || len(paths) == 0 {
		return errors.New("no se encontraron las pantallas")
	}
	var mp uintptr
	if len(modes) > 0 {
		mp = uintptr(unsafe.Pointer(&modes[0]))
	}
	r, _, _ := procSetDisplayConfig.Call(uintptr(len(paths)), uintptr(unsafe.Pointer(&paths[0])), uintptr(len(modes)), mp,
		sdcApply|sdcUseSuppliedDisplayConf|sdcAllowChanges|sdcSaveToDatabase)
	if r != 0 {
		return fmt.Errorf("Windows rechazó el cambio (código %d)", r)
	}
	return nil
}
