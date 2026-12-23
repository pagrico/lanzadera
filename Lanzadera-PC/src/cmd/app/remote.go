//go:build windows

package main

// Control desde el móvil: un segundo servidor, este sí abierto a la red de
// casa, para la app «Lanzadera» del móvil. Solo hace lo que se puede hacer
// desde el menú rápido o la biblioteca (abrir juegos, modos de pantalla,
// volumen, mando virtual…), nunca editar ni borrar nada.
//
// Seguridad: está apagado hasta que se activa desde la bandeja. Para
// emparejar un móvil hace falta un PIN de 6 cifras que se muestra en el PC
// y caduca a los 10 minutos (o tras 5 intentos fallidos). El móvil recibe un
// token propio; aquí solo se guarda su huella SHA-256 (movil.json).
//
// Descubrimiento: el móvil envía «LANZADERA?» por UDP (difusión) al puerto
// remoteDiscoveryPort y cada PC con el control activado responde con su
// nombre y su puerto.

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

const (
	remotePort          = 47800
	remoteDiscoveryPort = 47801
	remoteFirewallRule  = "Lanzadera (control desde el móvil)"
	remotePinTTL        = 10 * time.Minute
	remotePinTries      = 5
)

// RemoteDevice es un móvil emparejado.
type RemoteDevice struct {
	Name     string `json:"name"`
	Hash     string `json:"hash"` // SHA-256 del token
	Added    int64  `json:"added"`
	LastSeen int64  `json:"lastSeen,omitempty"`
}

// RemoteConfig se guarda en movil.json.
type RemoteConfig struct {
	Enabled bool           `json:"enabled"`
	ID      string         `json:"id"` // identifica este PC aunque cambie de IP o de nombre
	Devices []RemoteDevice `json:"devices"`
}

var (
	remoteMu   sync.Mutex
	remoteCfg  RemoteConfig
	remoteSrv  *http.Server
	remoteUDP  net.PacketConn
	remotePin  string
	remotePinT time.Time
	remotePinN int
)

// installedRemotePath: el emparejamiento de la Lanzadera instalada.
func installedRemotePath() string {
	return filepath.Join(roamingAppData(), "Lanzadera", "movil.json")
}

// remoteConfigPath: la versión portable usa el mismo emparejamiento que la
// instalada (si existe). Así el móvil reconoce el PC sea cual sea la que
// arranque con Windows, en vez de recibir un «no te conozco» y olvidarlo.
func remoteConfigPath() string {
	if isPortable() {
		if _, err := os.Stat(installedRemotePath()); err == nil {
			return installedRemotePath()
		}
	}
	return filepath.Join(dataDir(), "movil.json")
}

func readRemoteFile(path string) (RemoteConfig, bool) {
	var c RemoteConfig
	b, err := os.ReadFile(path)
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		return c, false
	}
	return c, json.Unmarshal(b, &c) == nil
}

// remoteBroken: movil.json existe pero no se ha podido leer (ni su copia).
// Mientras tanto el PC no contesta «no te conozco» a nadie, para que ningún
// móvil borre el emparejamiento por un archivo dañado.
var (
	remoteBroken  bool
	remoteRemoved = map[string]bool{} // huellas quitadas a propósito en esta sesión
	remoteFileMod time.Time
)

// readRemoteDisk lee movil.json o, si está dañado, su copia de seguridad.
func readRemoteDisk() (RemoteConfig, bool, bool) {
	path := remoteConfigPath()
	if c, ok := readRemoteFile(path); ok {
		return c, true, true
	}
	if c, ok := readRemoteFile(path + ".bak"); ok {
		return c, true, true
	}
	_, err := os.Stat(path)
	return RemoteConfig{}, false, err == nil // existe pero no se entiende
}

func remoteFileTime() time.Time {
	if st, err := os.Stat(remoteConfigPath()); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

func mergeDevices(dst []RemoteDevice, src []RemoteDevice) []RemoteDevice {
	for _, d := range src {
		if remoteRemoved[d.Hash] {
			continue
		}
		dup := false
		for i := range dst {
			if dst[i].Hash == d.Hash {
				dup = true
				if d.LastSeen > dst[i].LastSeen {
					dst[i].LastSeen = d.LastSeen
				}
			}
		}
		if !dup {
			dst = append(dst, d)
		}
	}
	return dst
}

func loadRemoteConfig() {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	remoteCfg = RemoteConfig{}
	c, ok, exists := readRemoteDisk()
	if exists && !ok {
		// No se pisa el archivo: se deja como está para poder recuperarlo.
		remoteBroken = true
		go notifyUser("Control desde el móvil", "No se ha podido leer la lista de móviles emparejados (movil.json). Los móviles no se desemparejan: reinicia Lanzadera y, si sigue, avisa.", true)
		return
	}
	remoteBroken = false
	remoteCfg = c
	remoteFileMod = remoteFileTime()
	// Portable con emparejamientos propios de antes: se suman a los de la
	// instalada (una sola vez) para que ningún móvil pierda la conexión.
	if own := filepath.Join(dataDir(), "movil.json"); isPortable() && remoteConfigPath() != own {
		if oc, ok := readRemoteFile(own); ok {
			remoteCfg.Devices = mergeDevices(remoteCfg.Devices, oc.Devices)
			remoteCfg.Enabled = remoteCfg.Enabled || oc.Enabled
			if remoteCfg.ID == "" {
				remoteCfg.ID = oc.ID
			}
			if saveRemoteLocked() == nil {
				os.Rename(own, own+".unido")
			}
		}
	}
	if remoteCfg.ID == "" {
		b := make([]byte, 8)
		rand.Read(b)
		remoteCfg.ID = hex.EncodeToString(b)
		saveRemoteLocked()
	}
}

// reloadRemoteIfChanged: otra Lanzadera (instalada o portable) puede haber
// emparejado un móvil; se suma lo que haya en disco. Con remoteMu tomado.
func reloadRemoteIfChanged() {
	if remoteBroken {
		return
	}
	mt := remoteFileTime()
	if mt.IsZero() || mt.Equal(remoteFileMod) {
		return
	}
	if c, ok, _ := readRemoteDisk(); ok {
		remoteCfg.Devices = mergeDevices(remoteCfg.Devices, c.Devices)
		if remoteCfg.ID == "" {
			remoteCfg.ID = c.ID
		}
	}
	remoteFileMod = mt
}

func remotePCID() string {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	return remoteCfg.ID
}

// saveRemoteLocked guarda movil.json sin perder nada: suma lo que otra
// Lanzadera haya guardado mientras tanto, escribe a disco de verdad (por si
// se apaga el PC justo entonces) y deja una copia de seguridad.
func saveRemoteLocked() error {
	if remoteBroken {
		return errors.New("movil.json dañado: no se sobrescribe")
	}
	path := remoteConfigPath()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if c, ok, _ := readRemoteDisk(); ok {
		remoteCfg.Devices = mergeDevices(remoteCfg.Devices, c.Devices)
		if remoteCfg.ID == "" {
			remoteCfg.ID = c.ID
		}
	}
	if remoteCfg.Devices == nil {
		remoteCfg.Devices = []RemoteDevice{}
	}
	b, err := json.MarshalIndent(remoteCfg, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileSync(path+".tmp", b); err != nil {
		return err
	}
	if old, err := os.ReadFile(path); err == nil && json.Valid(old) {
		writeFileSync(path+".bak", old)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	remoteFileMod = remoteFileTime()
	return nil
}

func writeFileSync(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func remoteEnabled() bool {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	return remoteCfg.Enabled
}

func remoteDeviceCount() int {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	return len(remoteCfg.Devices)
}

// initRemote se llama al arrancar: abre el servidor si estaba activado.
func initRemote() {
	remoteStart = time.Now()
	loadRemoteConfig()
	remoteMu.Lock()
	n, id, broken := len(remoteCfg.Devices), remoteCfg.ID, remoteBroken
	remoteMu.Unlock()
	remoteLog("Arranca Lanzadera %s (%s) · lista: %s · %d móviles · id %s%s", AppVersion, exePath, remoteConfigPath(), n, id, map[bool]string{true: " · ARCHIVO DAÑADO"}[broken])
	if remoteEnabled() {
		err := startRemote()
		if err != nil {
			remoteLog("No se pudo abrir el puerto %d: %v", remotePort, err)
		}
		if err != nil && !otherLanzaderaRunning() {
			notifyUser("Control desde el móvil", "No se pudo activar:\n"+err.Error(), true)
		}
	}
}

var remoteStart time.Time

// remoteLog deja un registro (movil-registro.txt, junto a movil.json) de los
// arranques y de cada vez que el PC no reconoce a un móvil.
func remoteLog(format string, a ...interface{}) {
	path := filepath.Join(filepath.Dir(remoteConfigPath()), "movil-registro.txt")
	if st, err := os.Stat(path); err == nil && st.Size() > 256<<10 {
		os.Rename(path, path+".anterior")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s  %s\r\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, a...))
	f.Close()
}

// setRemoteEnabled activa o desactiva el control desde el móvil.
func setRemoteEnabled(on bool) error {
	remoteMu.Lock()
	remoteCfg.Enabled = on
	saveRemoteLocked()
	remoteMu.Unlock()
	if on {
		return startRemote()
	}
	stopRemote()
	return nil
}

func startRemote() error {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	if remoteSrv != nil {
		return nil
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", remotePort))
	if err != nil {
		return fmt.Errorf("el puerto %d está ocupado (%v)", remotePort, err)
	}
	go ensureFirewallRule()
	srv := &http.Server{Handler: remoteMux(), ReadHeaderTimeout: 10 * time.Second}
	remoteSrv = srv
	go srv.Serve(ln)
	if pc, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", remoteDiscoveryPort)); err == nil {
		remoteUDP = pc
		go serveDiscovery(pc)
	}
	return nil
}

func stopRemote() {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	if remoteSrv != nil {
		remoteSrv.Close()
		remoteSrv = nil
	}
	if remoteUDP != nil {
		remoteUDP.Close()
		remoteUDP = nil
	}
	remotePin = ""
}

// ensureFirewallRule deja pasar las conexiones de la red de casa. Solo se
// puede como administrador; si no, Windows pregunta él mismo la primera vez.
//
// Vale para cualquier tipo de red (algunas VPN, como FortiClient, hacen que
// Windows marque la red de casa como «Pública») pero solo para equipos de la
// propia red local (remoteip=localsubnet), nunca desde internet.
func ensureFirewallRule() {
	if !selfElevated {
		return
	}
	netsh := filepath.Join(os.Getenv("WINDIR"), "System32", "netsh.exe")
	run := func(args ...string) {
		cmd := exec.Command(netsh, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		cmd.Run()
	}
	run("advfirewall", "firewall", "delete", "rule", "name="+remoteFirewallRule)
	run("advfirewall", "firewall", "add", "rule", "name="+remoteFirewallRule, "dir=in", "action=allow",
		"program="+exePath, "enable=yes", "profile=any", "remoteip=localsubnet")
}

func serveDiscovery(pc net.PacketConn) {
	buf := make([]byte, 256)
	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if strings.TrimSpace(string(buf[:n])) != "LANZADERA?" {
			continue
		}
		b, _ := json.Marshal(remoteHello())
		pc.WriteTo(b, addr)
	}
}

func pcName() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "PC"
}

func remoteHello() map[string]interface{} {
	return map[string]interface{}{"app": "lanzadera", "id": remotePCID(), "name": pcName(), "port": remotePort, "version": AppVersion}
}

// Adaptadores que no son la red de casa: VPN, máquinas virtuales…
var virtualAdapterWords = []string{"vpn", "virtual", "tap-", "tap ", "tunnel", "wireguard", "wintun", "fortinet",
	"anyconnect", "globalprotect", "pangp", "zscaler", "openvpn", "hyper-v", "vmware", "virtualbox", "tailscale",
	"zerotier", "hamachi", "nordlynx", "pulse secure", "juniper", "sonicwall", "checkpoint", "f5 "}

// localIPs devuelve las direcciones IPv4 de la red de casa: solo adaptadores
// con puerta de enlace que no sean de una VPN ni virtuales. Si no queda
// ninguno (redes raras), devuelve todas las privadas.
func localIPs() []string {
	var home, all []string
	size := uint32(16 << 10)
	var buf []byte
	for i := 0; i < 3; i++ {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS,
			0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return nil
		}
	}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		desc := strings.ToLower(windows.UTF16PtrToString(a.Description) + " " + windows.UTF16PtrToString(a.FriendlyName))
		virtual := a.IfType == 23 || a.IfType == 53 || a.IfType == 131 // PPP, virtual, túnel
		for _, w := range virtualAdapterWords {
			if strings.Contains(desc, w) {
				virtual = true
			}
		}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			ip := u.Address.IP().To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			all = append(all, ip.String())
			if !virtual && a.FirstGatewayAddress != nil {
				home = append(home, ip.String())
			}
		}
	}
	if len(home) > 0 {
		return home
	}
	return all
}

// newPairingPin genera un PIN nuevo (y activa el control si estaba apagado).
func newPairingPin() (string, error) {
	if !remoteEnabled() {
		if err := setRemoteEnabled(true); err != nil {
			return "", err
		}
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	pin := fmt.Sprintf("%06d", n.Int64())
	remoteMu.Lock()
	remotePin, remotePinT, remotePinN = pin, time.Now(), 0
	remoteMu.Unlock()
	return pin, nil
}

// showPairingDialog muestra el PIN en el PC (bandeja › Conectar un móvil).
func showPairingDialog() {
	pin, err := newPairingPin()
	if err != nil {
		win.MsgBox(0, "Conectar un móvil", "No se pudo activar el control desde el móvil:\n"+err.Error(), win.MB_ICONERROR|win.MB_TOPMOST)
		return
	}
	ips := localIPs()
	addr := "(no se encontró ninguna red)"
	if len(ips) > 0 {
		addr = strings.Join(ips, "  o  ")
	}
	msg := fmt.Sprintf("Abre la app Lanzadera en el móvil (conectado a la misma wifi) y elige este PC: «%s».\n\n"+
		"PIN:   %s %s\n\n"+
		"Si no aparece, escribe a mano la dirección:\n%s   (puerto %d)\n\n"+
		"El PIN sirve durante 10 minutos. Si Windows pregunta por el firewall, permite el acceso en redes privadas.",
		pcName(), pin[:3], pin[3:], addr, remotePort)
	win.MsgBox(0, "Conectar un móvil", msg, win.MB_ICONINFORMATION|win.MB_TOPMOST)
}

func forgetRemoteDevices() {
	remoteMu.Lock()
	for _, d := range remoteCfg.Devices {
		remoteRemoved[d.Hash] = true
	}
	if c, ok, _ := readRemoteDisk(); ok {
		for _, d := range c.Devices {
			remoteRemoved[d.Hash] = true
		}
	}
	remoteCfg.Devices = nil
	saveRemoteLocked()
	remoteMu.Unlock()
	remoteLog("Olvidados todos los móviles desde el PC")
	showOSD("Móviles olvidados", "#64748b", "Hay que volver a emparejarlos con un PIN")
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// remoteAuth comprueba el token del móvil.
func remoteAuth(r *http.Request) bool {
	tok := r.Header.Get("X-Lanzadera-Token")
	if len(tok) < 32 {
		return false
	}
	h := hashToken(tok)
	remoteMu.Lock()
	defer remoteMu.Unlock()
	for pass := 0; pass < 2; pass++ {
		for i := range remoteCfg.Devices {
			if subtle.ConstantTimeCompare([]byte(remoteCfg.Devices[i].Hash), []byte(h)) == 1 {
				now := time.Now().Unix()
				if now-remoteCfg.Devices[i].LastSeen > 3600 {
					remoteCfg.Devices[i].LastSeen = now
					saveRemoteLocked()
				}
				return true
			}
		}
		if pass == 0 {
			reloadRemoteIfChanged()
		}
	}
	return false
}

func remotePair(pin, device string) (string, error) {
	remoteMu.Lock()
	defer remoteMu.Unlock()
	if remotePin == "" || time.Since(remotePinT) > remotePinTTL {
		remotePin = ""
		return "", errors.New("no hay ningún PIN activo: en el PC, pulsa con el botón derecho el icono de Lanzadera › Conectar un móvil")
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(pin)), []byte(remotePin)) != 1 {
		remotePinN++
		if remotePinN >= remotePinTries {
			remotePin = ""
			return "", errors.New("demasiados intentos: pide un PIN nuevo en el PC")
		}
		return "", errors.New("PIN incorrecto")
	}
	remotePin = ""
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	device = strings.TrimSpace(device)
	if device == "" {
		device = "Móvil"
	}
	remoteCfg.Devices = append(remoteCfg.Devices, RemoteDevice{Name: truncate(device, 40), Hash: hashToken(tok), Added: time.Now().Unix()})
	if err := saveRemoteLocked(); err != nil {
		return "", err
	}
	go remoteLog("Emparejado «%s» (token %s) · ahora %d móviles", device, hashToken(tok)[:8], len(remoteCfg.Devices))
	go showOSD("Móvil conectado", "#22c55e", device)
	return tok, nil
}

func remoteUnpair(r *http.Request) {
	h := hashToken(r.Header.Get("X-Lanzadera-Token"))
	remoteMu.Lock()
	defer remoteMu.Unlock()
	remoteRemoved[h] = true
	go remoteLog("El móvil (token %s) se ha desconectado desde el propio móvil", h[:8])
	out := remoteCfg.Devices[:0]
	for _, d := range remoteCfg.Devices {
		if d.Hash != h {
			out = append(out, d)
		}
	}
	remoteCfg.Devices = out
	saveRemoteLocked()
}

// ---------------------------------------------------------------------------
// Estado que ve el móvil

type RemoteItem struct {
	ID          string `json:"id"`
	Section     string `json:"section"`
	Name        string `json:"name"`
	Platform    string `json:"platform,omitempty"`
	Cover       string `json:"cover,omitempty"`
	Hero        string `json:"hero,omitempty"`
	Logo        string `json:"logo,omitempty"`
	Color       string `json:"color,omitempty"`
	Favorite    bool   `json:"favorite,omitempty"`
	AddedAt     int64  `json:"addedAt"`
	LastPlayed  int64  `json:"lastPlayed,omitempty"`
	PlayCount   int    `json:"playCount,omitempty"`
	PlaySeconds int64  `json:"playSeconds,omitempty"`
	Order       int    `json:"order"`
}

type RemoteMode struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Hotkey string `json:"hotkey,omitempty"`
}

type RemoteState struct {
	PC         string       `json:"pc"`
	Version    string       `json:"version"`
	Accent     string       `json:"accent"`
	Items      []RemoteItem `json:"items"`
	Modes      []RemoteMode `json:"modes"`
	LastMode   string       `json:"lastMode"`
	PadMouse   bool         `json:"padMouse"`
	Volume     int          `json:"volume"`
	Muted      bool         `json:"muted"`
	Fullscreen bool         `json:"fullscreen"`
	Window     bool         `json:"window"`   // la ventana de Lanzadera está abierta
	AudioOut   string       `json:"audioOut"` // salida de sonido en uso
	AudioIn    string       `json:"audioIn"`  // micrófono en uso
	MACs       []string     `json:"macs"`     // para encender el PC desde el móvil
	Deck       bool         `json:"deck"`     // este PC entiende /r/deck, /r/run y /r/live
}

func buildRemoteState() RemoteState {
	s := GetSettings()
	st := RemoteState{PC: pcName(), Version: AppVersion, Accent: s.Accent, Items: []RemoteItem{}, Modes: []RemoteMode{},
		PadMouse: padMouseOn.Load(), Volume: -1, Fullscreen: isFullscreen(), Window: mainWindow() != 0,
		MACs: homeMACs(), Deck: true}
	for _, it := range GetItems() {
		if it.Hidden {
			continue
		}
		st.Items = append(st.Items, RemoteItem{ID: it.ID, Section: it.Section, Name: it.Name, Platform: it.Platform,
			Cover: it.Cover, Hero: it.Hero, Logo: it.Logo, Color: it.Color, Favorite: it.Favorite, AddedAt: it.AddedAt,
			LastPlayed: it.LastPlayed, PlayCount: it.PlayCount, PlaySeconds: it.PlaySeconds, Order: it.Order})
	}
	c := GetConfig()
	st.LastMode = c.LastMode
	for _, m := range c.Modes {
		st.Modes = append(st.Modes, RemoteMode{ID: m.ID, Name: m.Name, Color: m.Color, Hotkey: m.Hotkey})
	}
	if v, err := GetVolume(""); err == nil {
		st.Volume = v
	}
	st.Muted = isMuted()
	st.AudioOut, st.AudioIn = currentAudioName(false), currentAudioName(true)
	return st
}

// ---------------------------------------------------------------------------
// Acciones

var remoteKeys = map[string]uint16{
	"up": vkUpArrow, "down": vkDownArrow, "left": vkLeftArrow, "right": vkRightArrow,
	"enter": vkEnter, "esc": vkEsc, "back": vkBack, "tab": vkTab, "space": vkSpace,
}

var remotePadButtons = map[string]bool{
	"a": true, "b": true, "x": true, "y": true, "lb": true, "rb": true, "lt": true, "rt": true,
	"start": true, "back": true, "guide": true, "r3": true, "up": true, "down": true, "left": true, "right": true,
}

type remoteAction struct {
	Action string          `json:"action"`
	Value  json.RawMessage `json:"value"`
}

func (a remoteAction) str() string {
	var s string
	json.Unmarshal(a.Value, &s)
	return s
}

func (a remoteAction) num() int {
	var n float64
	json.Unmarshal(a.Value, &n)
	return int(n)
}

func runRemoteAction(a remoteAction) (interface{}, error) {
	switch a.Action {
	case "show":
		win.ProcPostMessageW.Call(mainHwnd, wmShow, 0, 0)
	case "tv":
		win.ProcPostMessageW.Call(mainHwnd, wmShow, 1, 0)
	case "fullscreen":
		return toggleFullscreen(), nil
	case "minimize":
		minimizeMainWindow()
	case "hide":
		hideMainWindow()
	case "quick":
		if !selectorOpen() {
			selByPad.Store(true)
		}
		toggleSelector()
	case "osk":
		toggleOnScreenKeyboard()
	case "nextMode":
		go cycleMode(srcRemote)
	case "undo":
		go undoLast()
	case "volup", "voldown":
		d := 5
		if a.Action == "voldown" {
			d = -5
		}
		changeVolume(d)
		v, _ := GetVolume("")
		return v, nil
	case "volume":
		v := a.num()
		if v < 0 || v > 100 {
			return nil, errors.New("volumen fuera de rango")
		}
		return v, SetVolume("", v)
	case "mute":
		return toggleMute(), nil
	case "micMute":
		return toggleMicMute()
	case "mixer": // volumen de cada programa
		return remoteMixer()
	case "setMix":
		var m struct {
			Key    string
			Volume *int
			Mute   *bool
		}
		if json.Unmarshal(a.Value, &m) != nil || m.Key == "" {
			return nil, errors.New("falta el programa")
		}
		v := -1
		if m.Volume != nil {
			v = *m.Volume
		}
		return nil, SetMixApp(m.Key, v, m.Mute)
	case "hotkey":
		ks, err := hotkeyKeys(a.str())
		if err != nil {
			return nil, err
		}
		keyCombo(ks...)
	case "openUrl":
		return nil, remoteOpenURL(a.str())
	case "powerTimer":
		var t struct {
			Action  string
			Minutes int
		}
		if json.Unmarshal(a.Value, &t) != nil {
			return nil, errors.New("temporizador no válido")
		}
		return setPowerTimer(t.Action, t.Minutes)
	case "play":
		keyCombo(vkMediaPlay)
	case "next":
		keyCombo(vkMediaNext)
	case "prev":
		keyCombo(vkMediaPrev)
	case "shot":
		keyCombo(vkLWin, vkSnapshot)
		showOSD("Captura guardada", "#4f8cff", "Imágenes › Capturas de pantalla")
	case "tasks":
		keyCombo(vkLWin, vkTab)
	case "desktop":
		keyCombo(vkLWin, 'D')
	case "closeApp":
		keyCombo(vkMenu, 0x73) // Alt+F4
	case "audioDevices": // salidas y micrófonos visibles
		return audioLists(true), nil
	case "setAudio": // cambiar la salida o el micrófono
		id := a.str()
		if id == "" {
			return nil, errors.New("falta el dispositivo")
		}
		if err := chooseAudio(id, true); err != nil {
			return nil, err
		}
		return audioLists(true), nil
	case "padMouse":
		var on bool
		json.Unmarshal(a.Value, &on)
		setPadMouse(on, true)
		return on, nil
	case "pad":
		b := a.str()
		if !remotePadButtons[b] {
			return nil, errors.New("botón desconocido")
		}
		emit("__pad", b, false)
	case "key":
		vk, ok := remoteKeys[a.str()]
		if !ok {
			return nil, errors.New("tecla desconocida")
		}
		keyCombo(vk)
	case "power":
		switch p := a.str(); p {
		case "sleep", "lock", "restart", "shutdown", "signout":
			return nil, Power(p)
		}
		return nil, errors.New("acción desconocida")
	default:
		return nil, errors.New("acción desconocida")
	}
	return nil, nil
}

const srcRemote = "móvil"

// typeText escribe un texto en la ventana que tenga el foco.
func typeText(s string) {
	var in []rawInput
	for _, r := range s {
		if r == '\n' {
			in = append(in, keyEvt(vkEnter, false), keyEvt(vkEnter, true))
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			for _, up := range []bool{false, true} {
				ev := rawInput{Type: inputKeyboard}
				k := (*keybdInput)(unsafe.Pointer(&ev.Data[0]))
				k.Scan, k.Flags = u, keyUnicode
				if up {
					k.Flags |= keyUp
				}
				in = append(in, ev)
			}
		}
	}
	sendInputs(in)
}

type remoteMouse struct {
	Dx     float64 `json:"dx"`
	Dy     float64 `json:"dy"`
	Scroll float64 `json:"scroll"`
	Click  string  `json:"click"` // left | right | middle | down | up
}

func runRemoteMouse(m remoteMouse) {
	var in []rawInput
	if m.Dx != 0 || m.Dy != 0 {
		in = append(in, mouseEvt(mouseMove, int32(m.Dx), int32(m.Dy), 0))
	}
	if m.Scroll != 0 {
		in = append(in, mouseEvt(mouseWheel, 0, 0, int32(m.Scroll)))
	}
	switch m.Click {
	case "left":
		in = append(in, mouseEvt(mouseLeftDown, 0, 0, 0), mouseEvt(mouseLeftUp, 0, 0, 0))
	case "right":
		in = append(in, mouseEvt(mouseRightDown, 0, 0, 0), mouseEvt(mouseRightUp, 0, 0, 0))
	case "middle":
		in = append(in, mouseEvt(mouseMiddleDown, 0, 0, 0), mouseEvt(mouseMiddleUp, 0, 0, 0))
	case "down":
		in = append(in, mouseEvt(mouseLeftDown, 0, 0, 0))
	case "up":
		in = append(in, mouseEvt(mouseLeftUp, 0, 0, 0))
	}
	sendInputs(in)
}

// ---------------------------------------------------------------------------
// HTTP

func remoteReply(w http.ResponseWriter, res interface{}, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	out := map[string]interface{}{"ok": err == nil, "result": res}
	if err != nil {
		out["error"] = err.Error()
	}
	json.NewEncoder(w).Encode(out)
}

// remoteHandler protege una ruta: método, token y cuerpo JSON pequeño.
func remoteHandler(method string, auth bool, body interface{}, f func(r *http.Request) (interface{}, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}
		if auth {
			remoteMu.Lock()
			broken := remoteBroken
			remoteMu.Unlock()
			if broken {
				w.WriteHeader(http.StatusServiceUnavailable)
				remoteReply(w, nil, errors.New("Lanzadera no ha podido leer la lista de móviles; reinicia Lanzadera en el PC"))
				return
			}
			if !remoteAuth(r) {
				remoteMu.Lock()
				n := len(remoteCfg.Devices)
				remoteMu.Unlock()
				tok := r.Header.Get("X-Lanzadera-Token")
				who := "sin token"
				if tok != "" {
					who = "token " + hashToken(tok)[:8]
				}
				// «No te conozco» hace que el móvil se desempareje: solo se dice
				// cuando es seguro. Si la lista está vacía o Lanzadera acaba de
				// arrancar, se contesta «inténtalo luego» (503).
				if n == 0 || time.Since(remoteStart) < 2*time.Minute {
					remoteLog("Móvil %s (%s) no reconocido en %s, pero NO se le desempareja (lista con %d móviles, %s desde el arranque)", r.RemoteAddr, who, r.URL.Path, n, time.Since(remoteStart).Round(time.Second))
					w.Header().Set("Retry-After", "10")
					w.WriteHeader(http.StatusServiceUnavailable)
					remoteReply(w, nil, errors.New("Lanzadera está arrancando; vuelve a intentarlo en unos segundos"))
					return
				}
				remoteLog("Móvil %s (%s) no reconocido en %s: se le pide emparejar de nuevo (lista con %d móviles)", r.RemoteAddr, who, r.URL.Path, n)
				w.Header().Set("X-Lanzadera-Id", remotePCID())
				w.WriteHeader(http.StatusUnauthorized)
				remoteReply(w, nil, errors.New("este móvil no está emparejado"))
				return
			}
		}
		if body != nil {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				remoteReply(w, nil, errors.New("petición no válida"))
				return
			}
		}
		res, err := f(r)
		remoteReply(w, res, err)
	}
}

func remoteMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/r/hello", remoteHandler(http.MethodGet, false, nil, func(*http.Request) (interface{}, error) {
		return remoteHello(), nil
	}))
	mux.HandleFunc("/r/pair", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Pin, Device string }
		remoteHandler(http.MethodPost, false, &p, func(*http.Request) (interface{}, error) {
			tok, err := remotePair(p.Pin, p.Device)
			if err != nil {
				return nil, err
			}
			return map[string]string{"token": tok, "name": pcName(), "id": remotePCID()}, nil
		})(w, r)
	})
	mux.HandleFunc("/r/unpair", remoteHandler(http.MethodPost, true, nil, func(r *http.Request) (interface{}, error) {
		remoteUnpair(r)
		return nil, nil
	}))
	mux.HandleFunc("/r/state", remoteHandler(http.MethodGet, true, nil, func(*http.Request) (interface{}, error) {
		return buildRemoteState(), nil
	}))
	mux.HandleFunc("/r/launch", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ ID string }
		remoteHandler(http.MethodPost, true, &p, func(*http.Request) (interface{}, error) {
			return nil, Launch(p.ID)
		})(w, r)
	})
	mux.HandleFunc("/r/mode", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ ID string }
		remoteHandler(http.MethodPost, true, &p, func(*http.Request) (interface{}, error) {
			return nil, remoteApplyMode(p.ID)
		})(w, r)
	})
	mux.HandleFunc("/r/action", func(w http.ResponseWriter, r *http.Request) {
		var a remoteAction
		remoteHandler(http.MethodPost, true, &a, func(*http.Request) (interface{}, error) {
			return runRemoteAction(a)
		})(w, r)
	})
	mux.HandleFunc("/r/live", remoteHandler(http.MethodGet, true, nil, func(*http.Request) (interface{}, error) {
		return buildRemoteLive(), nil
	}))
	mux.HandleFunc("/r/run", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Steps []deckStep }
		remoteHandler(http.MethodPost, true, &p, func(*http.Request) (interface{}, error) {
			return runDeck(p.Steps)
		})(w, r)
	})
	mux.HandleFunc("/r/deck", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			remoteHandler(http.MethodGet, true, nil, func(*http.Request) (interface{}, error) { return loadDeck() })(w, r)
			return
		}
		var d json.RawMessage
		remoteHandler(http.MethodPost, true, &d, func(*http.Request) (interface{}, error) { return nil, saveDeck(d) })(w, r)
	})
	mux.HandleFunc("/r/mouse", func(w http.ResponseWriter, r *http.Request) {
		var m remoteMouse
		remoteHandler(http.MethodPost, true, &m, func(*http.Request) (interface{}, error) {
			runRemoteMouse(m)
			return nil, nil
		})(w, r)
	})
	mux.HandleFunc("/r/text", func(w http.ResponseWriter, r *http.Request) {
		var p struct{ Text string }
		remoteHandler(http.MethodPost, true, &p, func(*http.Request) (interface{}, error) {
			return nil, remoteText(p.Text)
		})(w, r)
	})
	mux.HandleFunc("/r/img/", func(w http.ResponseWriter, r *http.Request) {
		if !remoteAuth(r) {
			http.Error(w, "prohibido", http.StatusUnauthorized)
			return
		}
		name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/r/img/"))
		if name == "." || name == "/" || strings.ContainsAny(name, `\/:`) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		http.ServeFile(w, r, filepath.Join(imagesDir(), name))
	})
	return mux
}

// otherLanzaderaRunning: la otra Lanzadera (instalada o portable) está
// abierta; si ella ya atiende al móvil, no hace falta avisar del puerto.
func otherLanzaderaRunning() bool {
	other := msgClass
	if !isPortable() {
		other += ".Portable"
	}
	h, _, _ := win.ProcFindWindowW.Call(win.StrP(other), 0)
	return h != 0
}
