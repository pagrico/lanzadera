//go:build windows

package main

// Lo que añade la app del móvil 3.2: el Deck (botones con varias acciones
// encadenadas), datos en vivo, mezclador, micrófono y temporizador de apagado.

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"lanzadera/internal/win"
)

// --- Botones del Deck --------------------------------------------------------

// deckStep es una acción de un botón: las de runRemoteAction y además
// «launch», «mode», «text» y «wait» (milisegundos).
type deckStep struct {
	Do    string          `json:"do"`
	Value json.RawMessage `json:"value"`
}

const (
	deckMaxSteps = 20
	deckMaxWait  = 30 * time.Second // por paso
)

var deckRunning sync.Mutex

func (s deckStep) wait() time.Duration {
	return time.Duration(remoteAction{Value: s.Value}.num()) * time.Millisecond
}

func checkDeckSteps(steps []deckStep) error {
	if len(steps) == 0 {
		return errors.New("este botón no hace nada todavía")
	}
	if len(steps) > deckMaxSteps {
		return errors.New("este botón tiene demasiadas acciones")
	}
	for _, s := range steps {
		if s.Do == "wait" && (s.wait() < 0 || s.wait() > deckMaxWait) {
			return errors.New("la espera puede ser de 30 segundos como mucho")
		}
	}
	return nil
}

func runDeckStep(s deckStep) (interface{}, error) {
	a := remoteAction{Action: s.Do, Value: s.Value}
	switch s.Do {
	case "launch":
		return nil, Launch(a.str())
	case "mode":
		return nil, remoteApplyMode(a.str())
	case "text":
		return nil, remoteText(a.str())
	case "wait":
		time.Sleep(s.wait())
		return nil, nil
	}
	return runRemoteAction(a)
}

// runDeck ejecuta un botón. Con una sola acción espera y devuelve el
// resultado; una cadena sigue por su cuenta y, si algo falla, lo dice el PC.
func runDeck(steps []deckStep) (interface{}, error) {
	if err := checkDeckSteps(steps); err != nil {
		return nil, err
	}
	if len(steps) == 1 {
		return runDeckStep(steps[0])
	}
	if !deckRunning.TryLock() {
		return nil, errors.New("el botón anterior todavía está en marcha")
	}
	go func() {
		defer deckRunning.Unlock()
		for _, s := range steps {
			if _, err := runDeckStep(s); err != nil {
				showOSD("El botón se ha parado", "#ff6270", err.Error())
				return
			}
		}
	}()
	return nil, nil
}

func remoteApplyMode(id string) error {
	m, ok := FindMode(id)
	if !ok {
		return errors.New("ese modo ya no existe")
	}
	if err := ApplyMode(m); err != nil {
		return err
	}
	giveFeedback(m.Name, m.Color, "")
	return nil
}

func remoteText(s string) error {
	if len([]rune(s)) > 2000 {
		return errors.New("texto demasiado largo")
	}
	typeText(s)
	return nil
}

// El diseño del Deck se guarda en el PC para que lo compartan todos los
// móviles. Solo lo entiende la app: aquí es un JSON sin más.
var deckMu sync.Mutex

func deckFile() string { return filepath.Join(dataDir(), "deck.json") }

func loadDeck() (json.RawMessage, error) {
	deckMu.Lock()
	defer deckMu.Unlock()
	b, err := os.ReadFile(deckFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err == nil && !json.Valid(b) {
		return nil, errors.New("el Deck guardado en el PC está dañado")
	}
	return b, err
}

func saveDeck(b json.RawMessage) error {
	if t := strings.TrimSpace(string(b)); !strings.HasPrefix(t, "{") {
		return errors.New("Deck no válido")
	}
	deckMu.Lock()
	defer deckMu.Unlock()
	tmp := deckFile() + ".tmp"
	if err := writeFileSync(tmp, b); err != nil {
		return err
	}
	return os.Rename(tmp, deckFile())
}

// --- Teclas y webs ------------------------------------------------------------

// hotkeyKeys convierte «Ctrl+Shift+M» en teclas para pulsar. A diferencia de
// ParseHotkey (atajos globales), admite también teclas sueltas.
func hotkeyKeys(s string) ([]uint16, error) {
	mods, vk, ok := ParseHotkey(s)
	if !ok {
		// Con un modificador de relleno valida las teclas sueltas.
		if _, vk, ok = ParseHotkey("Ctrl+" + s); !ok || strings.Contains(strings.TrimSuffix(s, "+"), "+") {
			return nil, errors.New("no entiendo el atajo «" + s + "»")
		}
		mods = 0
	}
	var out []uint16
	for _, m := range []struct {
		bit uint32
		vk  uint16
	}{{modCtrl, vkControl}, {modShift, vkShift}, {modAlt, vkMenu}, {modWin, vkLWin}} {
		if mods&m.bit != 0 {
			out = append(out, m.vk)
		}
	}
	return append(out, uint16(vk)), nil
}

func remoteOpenURL(s string) error {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("la dirección tiene que empezar por http:// o https://")
	}
	return openWeb(u.String(), "")
}

// --- Micrófono y mezclador ------------------------------------------------------

func isMicMuted() bool {
	muted := false
	withEndpointVolume("", eCapture, func(vol uintptr) error {
		var m int32
		win.ComCall(vol, 15, uintptr(unsafe.Pointer(&m))) // GetMute
		muted = m != 0
		return nil
	})
	return muted
}

func toggleMicMute() (bool, error) {
	m := !isMicMuted()
	if err := SetMicMute("", m); err != nil {
		return !m, err
	}
	if m {
		showOSD("Micrófono silenciado", "#ff6270", "")
	} else {
		showOSD("Micrófono activado", "#40d688", "")
	}
	return m, nil
}

type remoteMix struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Volume  int    `json:"volume"`
	Muted   bool   `json:"muted"`
	Playing bool   `json:"playing"`
}

func remoteMixer() ([]remoteMix, error) {
	apps, err := ListMixApps()
	out := []remoteMix{}
	for _, a := range apps {
		if a.Controlled {
			out = append(out, remoteMix{a.Key, a.Name, a.Volume, a.Muted, a.Playing})
		}
	}
	return out, err
}

// --- Temporizador de apagado ------------------------------------------------------

type PowerTimer struct {
	Action string `json:"action"`
	At     int64  `json:"at"`
}

var (
	timerMu  sync.Mutex
	timerNow *PowerTimer
)

// setPowerTimer apaga (o suspende) el PC dentro de unos minutos; 0 lo cancela.
func setPowerTimer(action string, minutes int) (*PowerTimer, error) {
	if minutes != 0 && action != "shutdown" && action != "sleep" {
		return nil, errors.New("acción desconocida")
	}
	if minutes < 0 || minutes > 24*60 {
		return nil, errors.New("el temporizador puede ser de 24 horas como mucho")
	}
	timerMu.Lock()
	defer timerMu.Unlock()
	timerNow = nil
	if minutes == 0 {
		showOSD("Temporizador cancelado", "#4f8cff", "")
		return nil, nil
	}
	d := time.Duration(minutes) * time.Minute
	t := &PowerTimer{Action: action, At: time.Now().Add(d).Unix()}
	timerNow = t
	verb := map[string]string{"shutdown": "apagará", "sleep": "suspenderá"}[action]
	showOSD("El PC se "+verb+" a las "+time.Unix(t.At, 0).Format("15:04"), "#ffb648", "Se puede cancelar desde el móvil")
	go func() {
		time.Sleep(d - time.Minute)
		if timerIs(t) {
			showOSD("El PC se "+verb+" en 1 minuto", "#ff6270", "Se puede cancelar desde el móvil")
			time.Sleep(time.Minute)
		}
		timerMu.Lock()
		mine := timerNow == t
		if mine {
			timerNow = nil
		}
		timerMu.Unlock()
		// Si el PC ha estado suspendido, la hora ya pasó: no se apaga al volver.
		if mine && time.Now().Unix()-t.At < 60 {
			Power(action)
		}
	}()
	return t, nil
}

func timerIs(t *PowerTimer) bool {
	timerMu.Lock()
	defer timerMu.Unlock()
	return timerNow == t
}

func currentTimer() *PowerTimer {
	timerMu.Lock()
	defer timerMu.Unlock()
	return timerNow
}

// --- Datos en vivo ------------------------------------------------------------

// RemoteLive es lo que cambia a menudo; la app lo pide cada pocos segundos.
type RemoteLive struct {
	Stats    PCStats      `json:"stats"`
	Volume   int          `json:"volume"`
	Muted    bool         `json:"muted"`
	MicMuted bool         `json:"micMuted"`
	PadMouse bool         `json:"padMouse"`
	LastMode string       `json:"lastMode"`
	Playing  []NowPlaying `json:"playing"`
	Timer    *PowerTimer  `json:"timer"`
}

func buildRemoteLive() RemoteLive {
	l := RemoteLive{Stats: pcStats(), Volume: -1, Muted: isMuted(), MicMuted: isMicMuted(),
		PadMouse: padMouseOn.Load(), LastMode: GetConfig().LastMode, Playing: nowPlaying(), Timer: currentTimer()}
	if v, err := GetVolume(""); err == nil {
		l.Volume = v
	}
	return l
}

// homeMACs son las direcciones físicas de la red de casa, para que el móvil
// pueda encender el PC (Wake-on-LAN).
func homeMACs() []string {
	home := map[string]bool{}
	for _, ip := range localIPs() {
		home[ip] = true
	}
	out := []string{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && home[n.IP.String()] && len(i.HardwareAddr) == 6 {
				out = append(out, i.HardwareAddr.String())
				break
			}
		}
	}
	return out
}
