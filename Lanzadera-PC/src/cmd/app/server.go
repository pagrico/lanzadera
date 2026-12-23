//go:build windows

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"lanzadera/internal/win"
)

//go:embed web/index.html
var indexHTML []byte

var (
	serverURL   string
	serverToken string
	apiFuncs    = map[string]interface{}{}
)

// startServer abre un pequeño servidor en 127.0.0.1 que sirve la interfaz,
// las imágenes de la biblioteca y la API (protegida con un token).
func startServer() error {
	tok := make([]byte, 16)
	rand.Read(tok)
	serverToken = hex.EncodeToString(tok)

	registerAPI()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(indexHTML)
	})
	mux.HandleFunc("/img/", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/img/"))
		if name == "." || name == "/" || strings.ContainsAny(name, `\/:`) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		http.ServeFile(w, r, filepath.Join(imagesDir(), name))
	})
	mux.HandleFunc("/api/", handleAPI)
	mux.HandleFunc("/alexa-callback", alexaCallback)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	serverURL = fmt.Sprintf("http://127.0.0.1:%d/", ln.Addr().(*net.TCPAddr).Port)
	return nil
}

func handleAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-Token") != serverToken {
		http.Error(w, "prohibido", http.StatusForbidden)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/")
	f, ok := apiFuncs[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	var params []json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&params); err != nil {
		params = nil
	}
	res, err := callFunc(f, params)
	w.Header().Set("Content-Type", "application/json")
	out := map[string]interface{}{"ok": err == nil, "result": res}
	if err != nil {
		out["error"] = err.Error()
	}
	json.NewEncoder(w).Encode(out)
}

func callFunc(f interface{}, params []json.RawMessage) (res interface{}, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("error interno: %v", r)
		}
	}()
	v := reflect.ValueOf(f)
	t := v.Type()
	if len(params) < t.NumIn() {
		return nil, errors.New("faltan parámetros")
	}
	args := make([]reflect.Value, t.NumIn())
	for i := 0; i < t.NumIn(); i++ {
		p := reflect.New(t.In(i))
		if err := json.Unmarshal(params[i], p.Interface()); err != nil {
			return nil, fmt.Errorf("parámetro %d: %v", i+1, err)
		}
		args[i] = p.Elem()
	}
	out := v.Call(args)
	errType := reflect.TypeOf((*error)(nil)).Elem()
	switch len(out) {
	case 0:
		return nil, nil
	case 1:
		if out[0].Type().Implements(errType) {
			if !out[0].IsNil() {
				return nil, out[0].Interface().(error)
			}
			return nil, nil
		}
		return out[0].Interface(), nil
	default:
		if !out[1].IsNil() {
			return out[0].Interface(), out[1].Interface().(error)
		}
		return out[0].Interface(), nil
	}
}

func api(name string, f interface{}) { apiFuncs[name] = f }

// State es lo que la interfaz necesita al arrancar.
type State struct {
	Items        []Item        `json:"items"`
	Settings     Settings      `json:"settings"`
	Version      string        `json:"version"`
	Portable     bool          `json:"portable"`
	DataDir      string        `json:"dataDir"`
	Autostart    string        `json:"autostart"`
	Pad          GamepadStatus `json:"pad"`
	MediaPresets []MediaPreset `json:"mediaPresets"`
	Launchers    []Launcher    `json:"launchers"`
	Fullscreen   bool          `json:"fullscreen"`
	EdgeFound    bool          `json:"edgeFound"`
	StartPage    string        `json:"startPage"`
	Elevated     bool          `json:"elevated"`
	AdminTask    bool          `json:"adminTask"`
	GameBarGuide bool          `json:"gameBarGuide"`
	Playing      []NowPlaying  `json:"playing"`
	Update       UpdateInfo    `json:"update"`
	Updated      string        `json:"updated"`   // versión recién estrenada
	UpdatedTV    bool          `json:"updatedTV"` // estaba a pantalla completa
}

func buildState() State {
	syncSteamPlay()
	updated, updatedTV := finishedUpdate()
	dataMu.Lock()
	items := append([]Item(nil), data.Items...)
	s := data.Settings
	dataMu.Unlock()
	return State{
		Items: items, Settings: s, Version: AppVersion, Portable: isPortable(), DataDir: dataDir(),
		Autostart: autostartMode(), Pad: gamepadStatus(), MediaPresets: mediaPresets,
		Launchers: detectLaunchers(), Fullscreen: isFullscreen(), EdgeFound: edgePath() != "", StartPage: takePendingPage(),
		Elevated: selfElevated, AdminTask: adminTaskOn.Load(), GameBarGuide: gameBarUsesGuide(), Playing: nowPlaying(),
		Update: updateInfo(), Updated: updated, UpdatedTV: updatedTV,
	}
}

func registerAPI() {
	registerAlexaAPI()
	api("state", func() State { return buildState() })
	api("saveItem", func(it Item) (Item, error) { return SaveItem(it) })
	api("deleteItem", func(id string) error { return DeleteItem(id) })
	api("reorder", func(ids []string) error { return ReorderItems(ids) })
	api("setFavorite", func(id string, on bool) (Item, error) {
		it, ok := updateItem(id, func(i *Item) { i.Favorite = on })
		if !ok {
			return it, errors.New("no existe")
		}
		return it, nil
	})
	api("setHidden", func(id string, on bool) (Item, error) {
		it, ok := updateItem(id, func(i *Item) { i.Hidden = on })
		if !ok {
			return it, errors.New("no existe")
		}
		return it, nil
	})
	api("resetStats", func(id string) { resetStats(id) })
	api("setTags", func(id string, tags []string) (Item, error) { return setTags(id, tags) })
	api("sessions", func() []Session { return getSessions() })
	api("gameInfo", func(id string) (GameInfo, error) { return gameInfo(id) })
	api("achievements", func(id string) (Achievements, error) { return achievements(id) })
	api("trophies", func() Trophies { return trophies() })
	api("missingGames", func() []string { return missingGames() })
	api("gameFiles", func(id string) GameFiles { return gameFiles(id) })
	api("focusGame", func(id string) error { return focusGame(id) })
	api("pcStats", func() PCStats { return pcStats() })
	api("saveSettings", func(s Settings) error {
		cur := GetSettings()
		s.PadMouse = padMouseOn.Load() // lo manda setPadMouse
		// Estos solo los cambia Lanzadera (no la interfaz).
		s.MouseApps, s.NoAdmin, s.AdminAsked = cur.MouseApps, cur.NoAdmin, cur.AdminAsked
		s.AudioHidden, s.AudioNames, s.PendingUpdate = cur.AudioHidden, cur.AudioNames, cur.PendingUpdate
		return SaveSettings(s)
	})
	api("checkUpdate", func() UpdateInfo { return checkUpdate() })
	api("installUpdate", func() error { return installUpdate() })
	api("restartAsAdmin", func() error { return restartAsAdmin() })
	api("audioLists", func() AudioLists { return audioLists(false) })
	api("setAudioHidden", func(id string, hide bool) AudioLists { setAudioHidden(id, hide); return audioLists(false) })
	api("setAudioName", func(id, name string) AudioLists { setAudioName(id, name); return audioLists(false) })
	api("chooseAudio", func(id string) (AudioLists, error) { err := chooseAudio(id, false); return audioLists(false), err })
	api("restartAsUser", func() error { return restartAsUser() })
	api("setGameBarGuide", func(on bool) bool { setGameBarGuide(on); return gameBarUsesGuide() })
	api("setMouseAppRule", func(exe, rule string) map[string]string {
		setMouseAppRule(strings.ToLower(exe), rule)
		return GetSettings().MouseApps
	})
	api("setPadMouse", func(on bool) bool { setPadMouse(on, false); return on })
	api("setAutostart", func(mode string) (string, error) {
		err := setAutostart(mode)
		return autostartMode(), err
	})
	api("launch", func(id string) error { return Launch(id) })
	api("openTarget", func(it Item) error { return launchItem(it, false) })
	api("openLocation", func(id string) error { return OpenLocation(id) })

	// Carátulas e imágenes
	api("searchImages", func(query string, appID int, section string) ([]ImageCandidate, error) {
		return SearchImages(query, appID, section)
	})
	api("siteImages", func(url string) ([]ImageCandidate, error) { return SiteImages(url) })
	api("downloadImage", func(url, kind string) (string, error) { return DownloadImage(url, kind) })
	api("importImageFile", func(path, kind string) (string, error) { return ImportImageFile(path, kind) })
	api("saveImageData", func(dataURL, kind string) (string, error) { return SaveImageData(dataURL, kind) })
	api("autoArt", func(ids []string) { go AutoArt(ids) })

	// Archivos
	api("listDir", func(path, filter string) (DirListing, error) { return ListDir(path, filter) })
	api("pickNative", func(kind string) string { return PickNative(kind) })
	api("shortcutInfo", func(path string) ShortcutInfo { return ReadShortcut(path) })

	// Importar bibliotecas
	api("scanLibraries", func() []Detected { return ScanLibraries() })
	api("importDetected", func(list []Detected) ([]Item, error) { return ImportDetected(list) })
	api("steamSearch", func(q string) ([]SteamApp, error) { return SteamSearch(q) })

	// Ventana y sistema
	api("toggleFullscreen", func() bool { return toggleFullscreen() })
	api("setFullscreen", func(on bool) bool { setFullscreen(on); return isFullscreen() })
	api("minimize", func() { minimizeMainWindow() })
	api("hideToTray", func() { hideMainWindow() })
	api("quit", func() { go func() { time.Sleep(150 * time.Millisecond); postQuit() }() })
	api("power", func(action string) error { return Power(action) })
	api("vibrate", func(ms int) { go vibrateLast(ms) })
	api("padStatus", func() GamepadStatus { return gamepadStatus() })
	api("openDataDir", func() error { os.MkdirAll(dataDir(), 0o755); return shellOpen(dataDir(), "") })
	api("openURL", func(u string) error {
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return errors.New("dirección no válida")
		}
		return shellOpen(u, "")
	})
	api("exportBackup", func() (string, error) { return ExportBackup() })

	// Modos de pantalla
	api("modesState", func() ModesState { return buildModesState() })
	api("saveModes", func(c Config) (map[string]string, error) {
		if err := SaveConfig(c); err != nil {
			return nil, err
		}
		win.ProcSendMessageW.Call(mainHwnd, wmRegHotkeys, 0, 0)
		updateTrayTip()
		return HotkeyErrors(), nil
	})
	api("applyMode", func(m Mode) {
		go func() {
			msg := ""
			if err := ApplyMode(m); err != nil {
				msg = err.Error()
			} else {
				giveFeedback(m.Name, m.Color, "")
			}
			emit("__onApplied", m.ID, msg)
		}()
	})
	api("captureMode", func() Mode { return CaptureCurrent() })
	api("closeOldConfigurador", func() { closeOldConfigurador() })
	api("modeShortcut", func(m Mode) (string, error) { return CreateModeShortcut(m) })
	api("identify", func() { win.ProcPostMessageW.Call(mainHwnd, wmIdentify, 0, 0) })
	api("undoMode", func() { go undoLast() })
	api("nextMode", func() { go cycleMode(srcUI) })
	api("openSelector", func() { toggleSelector() })
	api("runningApps", func() []string { return runningAppNames() })
	api("openDisplaySettings", func() error { return shellOpen("ms-settings:display", "") })
	api("padRecord", func() {
		go func() {
			mask, err := recordCombo(10 * time.Second)
			if err != nil {
				emit("__onPadRecorded", "", "", err.Error())
				return
			}
			emit("__onPadRecorded", fmt.Sprintf("custom:%d", mask), comboLabel(mask), "")
		}()
	})
	api("comboLabel", func(v string) string { return comboLabel(summonMask(v)) })
	api("importBackup", func(path string) error { return ImportBackup(path) })
}
