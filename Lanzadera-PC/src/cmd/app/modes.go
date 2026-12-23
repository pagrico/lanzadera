//go:build windows

package main

// Modos de pantalla (antes «Configurador de Pantallas»): pantallas, sonido,
// programas, atajos globales, activación automática y selector con el mando.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

// DisplaySetting es lo que un modo hace con una pantalla concreta.
type DisplaySetting struct {
	MonitorID    string `json:"monitorId"`
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	Primary      bool   `json:"primary"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Refresh      int    `json:"refresh"`
	Orientation  int    `json:"orientation"`
	X            int    `json:"x"`
	Y            int    `json:"y"`
	AutoPosition bool   `json:"autoPosition"`
	Scale        int    `json:"scale"`
	HDR          int    `json:"hdr"`
}

// Mode es un perfil de pantallas + sonido.
type Mode struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Hotkey   string           `json:"hotkey"`
	Color    string           `json:"color"`
	Displays []DisplaySetting `json:"displays"`
	AudioOut string           `json:"audioOut"`
	AudioIn  string           `json:"audioIn"`
	Volume   *int             `json:"volume"`
	MicMute  *bool            `json:"micMute"`
	Launch   []LaunchItem     `json:"launch"`

	AutoProcess string `json:"autoProcess"`
	AutoDisplay string `json:"autoDisplay"`
	AutoRevert  bool   `json:"autoRevert"`

	// Integración con Lanzadera
	OpenLauncher       string `json:"openLauncher"`           // "" | "window" | "fullscreen"
	LauncherView       string `json:"launcherView,omitempty"` // "" (no cambiar) | "window" | "fullscreen": cómo queda Lanzadera aunque no se abra
	HideLauncherOnExit bool   `json:"hideLauncherOnExit"`     // al salir del modo, minimizar Lanzadera
}

// LaunchItem es un programa, archivo o enlace que el modo abre o cierra.
type LaunchItem struct {
	Path        string `json:"path"`
	Args        string `json:"args"`
	Action      string `json:"action"`
	CloseOnExit bool   `json:"closeOnExit"`
	ProcessName string `json:"processName"`
}

// Config son los modos y sus ajustes.
type Config struct {
	Version        int    `json:"version"`
	Modes          []Mode `json:"modes"`
	CycleHotkey    string `json:"cycleHotkey"`
	Notifications  bool   `json:"notifications"`
	Feedback       string `json:"feedback"` // osd | notif | none
	UndoHotkey     string `json:"undoHotkey"`
	AutoSwitch     bool   `json:"autoSwitch"`
	GamepadEnabled bool   `json:"gamepadEnabled"` // (antiguo) ahora manda el ajuste de Lanzadera
	GamepadCombo   string `json:"gamepadCombo"`   // combinación del selector de modos
	GamepadVibrate bool   `json:"gamepadVibrate"`
	SelectorHotkey string `json:"selectorHotkey"`
	ShowHotkey     string `json:"showHotkey"` // atajo para abrir Lanzadera
	LastMode       string `json:"lastMode"`
}

var (
	cfgMu    sync.Mutex
	cfg      Config
	applyMu  sync.Mutex
	applying atomic.Bool
	migrated bool
)

func configPath() string { return filepath.Join(dataDir(), "modos.json") }

func oldConfiguradorDir() string { return filepath.Join(os.Getenv("APPDATA"), "ConfiguradorPantallas") }

func newModeID() string {
	return fmt.Sprintf("m%x%04x", time.Now().UnixNano()/1e6, rand.Intn(0xffff))
}

// LoadConfig lee los modos. La primera vez importa los del antiguo
// Configurador de Pantallas si existen; si no, crea uno con el estado actual.
func LoadConfig() {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	os.MkdirAll(dataDir(), 0o755)
	b, err := os.ReadFile(configPath())
	if err != nil {
		if old, err2 := os.ReadFile(filepath.Join(oldConfiguradorDir(), "config.json")); err2 == nil {
			b, err = old, nil
			migrated = true
			if mc, err3 := os.ReadFile(filepath.Join(oldConfiguradorDir(), "pantallas.json")); err3 == nil {
				os.WriteFile(filepath.Join(dataDir(), "monitores.json"), mc, 0o644)
			}
		}
	}
	if err == nil && json.Unmarshal(b, &cfg) == nil && cfg.Version > 0 {
		if cfg.Version < 2 {
			cfg.Feedback = "osd"
			if !cfg.Notifications {
				cfg.Feedback = "none"
			}
			if cfg.UndoHotkey == "" {
				cfg.UndoHotkey = "Ctrl+Alt+Z"
			}
			cfg.AutoSwitch = true
		}
		if cfg.Version < 3 {
			cfg.GamepadCombo, cfg.GamepadVibrate = "guide", true
			if cfg.SelectorHotkey == "" {
				cfg.SelectorHotkey = "Ctrl+Alt+M"
			}
		}
		if cfg.Version < 4 {
			cfg.Version = 4
			if cfg.ShowHotkey == "" {
				cfg.ShowHotkey = "Ctrl+Alt+L"
			}
		}
		if cfg.Feedback == "" {
			cfg.Feedback = "osd"
		}
		saveConfigLocked()
		return
	}
	cfg = Config{Version: 4, Notifications: true, Feedback: "osd", CycleHotkey: "Ctrl+Alt+0", UndoHotkey: "Ctrl+Alt+Z", AutoSwitch: true,
		GamepadCombo: "guide", GamepadVibrate: true, SelectorHotkey: "Ctrl+Alt+M", ShowHotkey: "Ctrl+Alt+L"}
	cfgMu.Unlock()
	m := CaptureCurrent()
	cfgMu.Lock()
	m.Name = "Modo Ordenador"
	m.Hotkey = "Ctrl+Alt+1"
	m.Color = "#4f8cff"
	cfg.Modes = []Mode{m}
	saveConfigLocked()
}

func saveConfigLocked() error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := configPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, configPath())
}

// SaveConfig reemplaza y guarda los modos.
func SaveConfig(c Config) error {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	c.Version = 4
	c.LastMode = cfg.LastMode
	for i := range c.Modes {
		if c.Modes[i].ID == "" {
			c.Modes[i].ID = newModeID()
		}
		if c.Modes[i].Launch == nil {
			c.Modes[i].Launch = []LaunchItem{}
		}
	}
	cfg = c
	return saveConfigLocked()
}

// GetConfig devuelve una copia.
func GetConfig() Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	b, _ := json.Marshal(cfg)
	var c Config
	json.Unmarshal(b, &c)
	if c.Modes == nil {
		c.Modes = []Mode{}
	}
	return c
}

func setLastMode(id string) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	cfg.LastMode = id
	saveConfigLocked()
}

// FindMode busca por ID o por nombre (sin distinguir mayúsculas).
func FindMode(key string) (Mode, bool) {
	c := GetConfig()
	for _, m := range c.Modes {
		if m.ID == key {
			return m, true
		}
	}
	for _, m := range c.Modes {
		if strings.EqualFold(strings.TrimSpace(m.Name), strings.TrimSpace(key)) {
			return m, true
		}
	}
	return Mode{}, false
}

// CaptureCurrent crea un modo con el estado actual de pantallas y sonido.
func CaptureCurrent(full ...bool) Mode {
	m := Mode{ID: newModeID(), Name: "Nuevo modo", Launch: []LaunchItem{}}
	mons, _ := GetMonitors()
	for _, mon := range mons {
		m.Displays = append(m.Displays, DisplaySetting{
			MonitorID: mon.ID, Name: mon.Name, Enabled: mon.Active, Primary: mon.Primary,
			Width: mon.W, Height: mon.H, Refresh: mon.Hz, Orientation: mon.Orientation,
			X: mon.X, Y: mon.Y, Scale: mon.Scale, HDR: hdrValue(mon),
		})
	}
	if outs, err := ListOutputs(); err == nil {
		for _, d := range outs {
			if d.Default {
				m.AudioOut = d.ID
			}
		}
	}
	if len(full) > 0 && full[0] {
		if ins, err := ListInputs(); err == nil {
			for _, d := range ins {
				if d.Default {
					m.AudioIn = d.ID
				}
			}
		}
		if v, err := GetVolume(m.AudioOut); err == nil {
			m.Volume = &v
		}
	}
	return m
}

func hdrValue(m Monitor) int {
	if !m.HDRSupport || !m.Active {
		return 0
	}
	if m.HDROn {
		return 1
	}
	return 2
}

// ---------------------------------------------------------------------------
// Aplicar modos

const (
	srcHotkey   = "atajo"
	srcShortcut = "acceso"
	srcTray     = "bandeja"
	srcUI       = "ventana"
	srcAuto     = "auto"
)

func applyModeByKey(key, src string) {
	m, ok := FindMode(key)
	if !ok {
		notifyUser(AppName, fmt.Sprintf("No existe el modo «%s»", key), true)
		return
	}
	if err := ApplyMode(m); err != nil {
		notifyUser("Error al aplicar "+m.Name, err.Error(), true)
		return
	}
	giveFeedback(m.Name, m.Color, "")
}

// giveFeedback avisa del cambio según la preferencia del usuario.
func giveFeedback(title, color, sub string) {
	switch GetConfig().Feedback {
	case "none":
	case "notif":
		if sub == "" {
			sub = "Modo activado"
		}
		notifyUser(title, sub, false)
	default:
		showOSD(title, color, sub)
	}
}

var (
	undoMu     sync.Mutex
	undoState  *Mode
	undoModeID string
)

// ApplyMode aplica un modo completo. Es seguro llamarlo desde cualquier goroutine.
func ApplyMode(m Mode) error {
	applyMu.Lock()
	defer applyMu.Unlock()
	applying.Store(true)
	defer applying.Store(false)

	before := CaptureCurrent(true)
	before.ID, before.Name = "", "Configuración anterior"
	prevLast := GetConfig().LastMode

	if prevLast != m.ID {
		if prev, ok := FindMode(prevLast); ok {
			exitItems(prev, m)
			if prev.HideLauncherOnExit && m.OpenLauncher == "" {
				minimizeMainWindow()
			}
		}
	}

	errs := applyRaw(m)

	undoMu.Lock()
	undoState, undoModeID = &before, prevLast
	undoMu.Unlock()

	setLastMode(m.ID)
	launchItems(m.Launch)
	switch m.OpenLauncher {
	case "window":
		win.ProcPostMessageW.Call(mainHwnd, wmShow, 2, 0)
	case "fullscreen":
		win.ProcPostMessageW.Call(mainHwnd, wmShow, 1, 0)
	default:
		switch m.LauncherView {
		case "window":
			win.ProcPostMessageW.Call(mainHwnd, wmLauncherView, 0, 0)
		case "fullscreen":
			win.ProcPostMessageW.Call(mainHwnd, wmLauncherView, 1, 0)
		}
	}
	win.ProcPostMessageW.Call(mainHwnd, wmApplied, 0, 0)
	emit("__onModesChanged")
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "\n"))
	}
	return nil
}

func applyRaw(m Mode) []string {
	var errs []string
	if len(m.Displays) > 0 {
		if err := ApplyDisplays(m.Displays); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if m.AudioOut != "" {
		if err := SetDefaultAudio(m.AudioOut); err != nil {
			errs = append(errs, "Sonido: "+err.Error())
		}
	}
	if m.AudioIn != "" {
		if err := SetDefaultAudio(m.AudioIn); err != nil {
			errs = append(errs, "Micrófono: "+err.Error())
		}
	}
	if m.Volume != nil {
		if err := SetVolume(m.AudioOut, *m.Volume); err != nil {
			errs = append(errs, "Volumen: "+err.Error())
		}
	}
	if m.MicMute != nil {
		if err := SetMicMute(m.AudioIn, *m.MicMute); err != nil {
			errs = append(errs, "Micrófono: "+err.Error())
		}
	}
	return errs
}

// undoLast vuelve a la configuración que había antes del último cambio.
func undoLast() {
	undoMu.Lock()
	st, id := undoState, undoModeID
	undoMu.Unlock()
	if st == nil {
		giveFeedback("Nada que deshacer", "#64748b", "")
		return
	}
	applyMu.Lock()
	now := CaptureCurrent(true)
	now.ID, now.Name = "", "Configuración anterior"
	prev := GetConfig().LastMode
	errs := applyRaw(*st)
	undoMu.Lock()
	undoState, undoModeID = &now, prev
	undoMu.Unlock()
	setLastMode(id)
	applyMu.Unlock()
	win.ProcPostMessageW.Call(mainHwnd, wmApplied, 0, 0)
	emit("__onModesChanged")
	if len(errs) > 0 {
		notifyUser("Deshacer", strings.Join(errs, "\n"), true)
		return
	}
	giveFeedback("Cambio deshecho", "#64748b", "Pulsa otra vez para rehacer")
}

// launchItems abre o cierra los programas de un modo.
func launchItems(items []LaunchItem) {
	for _, it := range items {
		p := strings.TrimSpace(it.Path)
		if p == "" {
			continue
		}
		if it.Action == "close" {
			closeItem(it)
			continue
		}
		p = expandEnv(p)
		if err := shellOpen(p, expandEnv(it.Args)); err != nil {
			notifyUser("No se pudo abrir", p+"\n"+err.Error(), true)
		}
	}
}

func cycleMode(src string) {
	c := GetConfig()
	if len(c.Modes) == 0 {
		return
	}
	next := 0
	for i, m := range c.Modes {
		if m.ID == c.LastMode {
			next = (i + 1) % len(c.Modes)
		}
	}
	applyModeByKey(c.Modes[next].ID, src)
}

// ---------------------------------------------------------------------------
// Atajos de teclado globales

const (
	hotkeyCycle = 0xBFFF
	hotkeyUndo  = 0xBFFE
	hotkeySel   = 0xBFFD
	hotkeyShow  = 0xBFFC
)

var (
	procRegisterHotKey   = win.User32.NewProc("RegisterHotKey")
	procUnregisterHotKey = win.User32.NewProc("UnregisterHotKey")
	hotkeyIDs            = map[int]string{}
	hotkeyErrs           = map[string]string{}
	hkMu                 sync.Mutex
)

func unregisterHotkeys() {
	hkMu.Lock()
	defer hkMu.Unlock()
	for id := range hotkeyIDs {
		procUnregisterHotKey.Call(mainHwnd, uintptr(id))
	}
	for _, id := range []int{hotkeyCycle, hotkeyUndo, hotkeySel, hotkeyShow} {
		procUnregisterHotKey.Call(mainHwnd, uintptr(id))
	}
	hotkeyIDs = map[int]string{}
}

// registerHotkeys debe llamarse desde el hilo principal.
func registerHotkeys() {
	unregisterHotkeys()
	c := GetConfig()
	hkMu.Lock()
	defer hkMu.Unlock()
	hotkeyErrs = map[string]string{}
	used := map[string]string{}
	reg := func(id int, key, owner string) {
		if strings.TrimSpace(key) == "" {
			return
		}
		mods, vk, ok := ParseHotkey(key)
		if !ok {
			hotkeyErrs[owner] = "Atajo no válido"
			return
		}
		norm := strings.ToLower(key)
		if prev, dup := used[norm]; dup {
			hotkeyErrs[owner] = "Repetido con " + prev
			return
		}
		r, _, _ := procRegisterHotKey.Call(mainHwnd, uintptr(id), uintptr(mods|0x4000), uintptr(vk))
		if r == 0 {
			hotkeyErrs[owner] = "Otra aplicación ya usa este atajo"
			return
		}
		used[norm] = owner
	}
	for i, m := range c.Modes {
		id := i + 1
		hotkeyIDs[id] = m.ID
		reg(id, m.Hotkey, m.ID)
	}
	reg(hotkeyShow, c.ShowHotkey, "show")
	reg(hotkeyCycle, c.CycleHotkey, "cycle")
	reg(hotkeyUndo, c.UndoHotkey, "undo")
	reg(hotkeySel, c.SelectorHotkey, "selector")
}

// HotkeyErrors devuelve los atajos que no se pudieron registrar.
func HotkeyErrors() map[string]string {
	hkMu.Lock()
	defer hkMu.Unlock()
	out := map[string]string{}
	for k, v := range hotkeyErrs {
		out[k] = v
	}
	return out
}

func onHotkey(id int) {
	switch id {
	case hotkeyCycle:
		go cycleMode(srcHotkey)
	case hotkeyUndo:
		go undoLast()
	case hotkeySel:
		handleSelectorToggle()
	case hotkeyShow:
		if isForeground() {
			minimizeMainWindow()
		} else {
			showMainWindow(false)
		}
	default:
		hkMu.Lock()
		modeID := hotkeyIDs[id]
		hkMu.Unlock()
		if modeID != "" {
			go applyModeByKey(modeID, srcHotkey)
		}
	}
}

// ---------------------------------------------------------------------------
// Accesos directos de modos

var invalidFileChars = strings.NewReplacer(`\`, "", "/", "", ":", "", "*", "", "?", "", `"`, "", "<", "", ">", "", "|", "")

// Iconos de colores incluidos en el ejecutable (índice 1..N, el 0 es Lanzadera).
var modeIconColors = []string{"#4f8cff", "#22c55e", "#f59e0b", "#ef4444", "#a855f7", "#14b8a6", "#ec4899", "#64748b"}

func modeIconIndex(m Mode) int {
	for i, c := range modeIconColors {
		if strings.EqualFold(c, m.Color) {
			return i + 1
		}
	}
	return 0
}

// CreateModeShortcut crea en el escritorio un acceso directo que activa el modo.
func CreateModeShortcut(m Mode) (string, error) {
	desktop := win.KnownFolder(windows.FOLDERID_Desktop)
	if desktop == "" {
		return "", errors.New("no se encontró la carpeta del escritorio")
	}
	name := strings.TrimSpace(invalidFileChars.Replace(m.Name))
	if name == "" {
		name = "Modo"
	}
	path := filepath.Join(desktop, name+".lnk")
	err := withCOM(func() error {
		return win.CreateShortcut(win.Shortcut{
			Path: path, Target: exePath, Args: fmt.Sprintf(`--modo "%s"`, m.ID), WorkDir: filepath.Dir(exePath),
			Description: "Activa " + m.Name + " (Lanzadera)", IconPath: exePath, IconIndex: modeIconIndex(m),
		})
	})
	return path, err
}

// ---------------------------------------------------------------------------
// Datos para la interfaz

type ModesState struct {
	Config       Config            `json:"config"`
	Monitors     []Monitor         `json:"monitors"`
	AudioOut     []AudioDevice     `json:"audioOut"`
	AudioIn      []AudioDevice     `json:"audioIn"`
	HotkeyErrors map[string]string `json:"hotkeyErrors"`
	ModeColors   []string          `json:"modeColors"`
	Migrated     bool              `json:"migrated"`
	OldRunning   bool              `json:"oldRunning"`
	Error        string            `json:"error"`
}

func buildModesState() ModesState {
	s := ModesState{Config: GetConfig(), HotkeyErrors: HotkeyErrors(), ModeColors: modeIconColors, Migrated: migrated, OldRunning: oldConfiguradorRunning()}
	var err error
	if s.Monitors, err = GetMonitors(); err != nil {
		s.Error = err.Error()
	}
	if s.Monitors == nil {
		s.Monitors = []Monitor{}
	}
	s.AudioOut, _ = ListOutputs()
	s.AudioIn, _ = ListInputs()
	if s.AudioOut == nil {
		s.AudioOut = []AudioDevice{}
	}
	if s.AudioIn == nil {
		s.AudioIn = []AudioDevice{}
	}
	return s
}

// runningAppNames lista los programas abiertos (para la activación automática).
func runningAppNames() []string {
	skip := map[string]bool{"svchost.exe": true, "system": true, "[system process]": true, "registry": true, "smss.exe": true, "csrss.exe": true, "wininit.exe": true, "services.exe": true, "lsass.exe": true, "winlogon.exe": true, "fontdrvhost.exe": true, "dwm.exe": true, "conhost.exe": true, "runtimebroker.exe": true, "sihost.exe": true, "taskhostw.exe": true, "ctfmon.exe": true, "dllhost.exe": true, "searchhost.exe": true, "startmenuexperiencehost.exe": true, "textinputhost.exe": true, "msedgewebview2.exe": true, "lanzadera.exe": true, "memory compression": true, "secure system": true, "wudfhost.exe": true, "spoolsv.exe": true, "audiodg.exe": true, "smartscreen.exe": true, "securityhealthservice.exe": true, "wmiprvse.exe": true, "dashost.exe": true, "lsaiso.exe": true}
	var out []string
	for p := range runningProcesses() {
		if !skip[p] && strings.HasSuffix(p, ".exe") && !strings.HasPrefix(p, "lanzadera") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// El antiguo Configurador de Pantallas abierto a la vez duplicaría atajos y mando.
func oldConfiguradorRunning() bool {
	h, _, _ := win.ProcFindWindowW.Call(win.StrP("ConfiguradorPantallas.Msg"), 0)
	return h != 0
}

func closeOldConfigurador() {
	for i := 0; i < 20; i++ {
		h, _, _ := win.ProcFindWindowW.Call(win.StrP("ConfiguradorPantallas.Msg"), 0)
		if h == 0 {
			break
		}
		win.ProcPostMessageW.Call(h, wmQuitApp, 0, 0)
		time.Sleep(250 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	win.ProcSendMessageW.Call(mainHwnd, wmRegHotkeys, 0, 0)
}
