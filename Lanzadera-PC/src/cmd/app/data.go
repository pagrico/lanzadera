//go:build windows

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Item es un juego, una aplicación o un servicio multimedia.
type Item struct {
	ID          string   `json:"id"`
	Section     string   `json:"section"` // "games" | "media"
	Name        string   `json:"name"`
	Kind        string   `json:"kind"` // exe | steam | epic | uri | url | lnk
	Target      string   `json:"target"`
	Args        string   `json:"args,omitempty"`
	WorkDir     string   `json:"workDir,omitempty"`
	Platform    string   `json:"platform,omitempty"` // Steam, Epic, GOG, PC…
	SteamAppID  int      `json:"steamAppId,omitempty"`
	Cover       string   `json:"cover,omitempty"` // archivo en imagenes/ (vertical 2:3 en juegos, 16:9 en multimedia)
	Hero        string   `json:"hero,omitempty"`  // fondo panorámico
	Logo        string   `json:"logo,omitempty"`  // logotipo con transparencia
	Color       string   `json:"color,omitempty"`
	Favorite    bool     `json:"favorite,omitempty"`
	Hidden      bool     `json:"hidden,omitempty"`
	OpenMode    string   `json:"openMode,omitempty"` // web: "" (navegador) | app | kiosk
	Notes       string   `json:"notes,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	AddedAt     int64    `json:"addedAt"`
	LastPlayed  int64    `json:"lastPlayed,omitempty"`
	PlayCount   int      `json:"playCount,omitempty"`
	PlaySeconds int64    `json:"playSeconds,omitempty"`
	SteamBase   int64    `json:"steamBase,omitempty"` // segundos de Steam que no cuentan (estadísticas borradas)
	Order       int      `json:"order,omitempty"`
	DisplayMode string   `json:"displayMode,omitempty"` // modo de pantalla que se aplica al abrirlo
}

// Settings son las preferencias del usuario.
type Settings struct {
	StartFullscreen   bool   `json:"startFullscreen"`
	CloseToTray       bool   `json:"closeToTray"`
	MinimizeOnLaunch  bool   `json:"minimizeOnLaunch"`
	RestoreAfterGame  bool   `json:"restoreAfterGame"`
	Sounds            bool   `json:"sounds"`
	GamepadEnabled    bool   `json:"gamepadEnabled"`
	Vibration         bool   `json:"vibration"`
	SummonCombo       string `json:"summonCombo"` // off | back+start | guide | lb+rb+start
	SteamGridDBKey    string `json:"steamGridDbKey"`
	Accent            string `json:"accent"`
	CardSize          string `json:"cardSize"`   // s | m | l
	Background        string `json:"background"` // hero | plain
	Clock24           bool   `json:"clock24"`
	StartSection      string `json:"startSection"`
	ShowHidden        bool   `json:"showHidden"`
	HideDomotica      bool   `json:"hideDomotica,omitempty"`
	GamesSort         string `json:"gamesSort"`
	MediaSort         string `json:"mediaSort"`
	UserName          string `json:"userName"`
	Welcomed          bool   `json:"welcomed"`
	NoTopmost         bool   `json:"noTopmost"` // no mantenerla encima en pantalla completa
	ModesMigratedSeen bool   `json:"modesMigratedSeen"`
	PadMouse          bool   `json:"padMouse"`     // usar el mando como ratón fuera de Lanzadera
	MouseSpeed        string `json:"mouseSpeed"`   // slow | normal | fast | vfast
	MouseInGames      bool   `json:"mouseInGames"` // no pausarlo en juegos a pantalla completa
	MouseCombo        string `json:"mouseCombo"`   // "" (= l3+r3) | off | l3+r3 | lb+rb+y | back+x
	// MouseApps: reglas por programa («juego.exe» → "on" siempre / "off" nunca).
	MouseApps  map[string]string `json:"mouseApps,omitempty"`
	NoAdmin    bool              `json:"noAdmin"`    // no ejecutarse como administrador
	AdminAsked bool              `json:"adminAsked"` // ya se pidió permiso una vez
	// Sonido: dispositivos ocultos en el menú rápido y el móvil, y nombres propios
	AudioHidden []string          `json:"audioHidden,omitempty"`
	AudioNames  map[string]string `json:"audioNames,omitempty"`
	MixStep     string            `json:"mixStep,omitempty"` // mezclador: cuánto cambia cada pulsación ("2", "5", "10")
	Ambient     string            `json:"ambient,omitempty"` // salvapantallas con tus juegos: "" (= 5 min) | off | 2 | 5 | 10 | 20
	LessMotion  bool              `json:"lessMotion,omitempty"`
	NoTrailers  bool              `json:"noTrailers,omitempty"` // no poner el tráiler de fondo en la ficha
	// Actualizaciones
	NoUpdateCheck bool   `json:"noUpdateCheck,omitempty"` // no buscarlas solas
	PendingUpdate string `json:"pendingUpdate,omitempty"` // versión que se está instalando ("3.2.0" o "3.2.0|tv")
}

// mouseComboName devuelve la combinación efectiva para el ratón con el mando.
func mouseComboName(v string) string {
	if v == "" {
		return "l3+r3"
	}
	return v
}

type Data struct {
	Version  int      `json:"version"`
	Items    []Item   `json:"items"`
	Settings Settings `json:"settings"`
}

var (
	dataMu sync.Mutex
	data   Data
)

func defaultSettings() Settings {
	return Settings{
		CloseToTray:      true,
		MinimizeOnLaunch: true,
		RestoreAfterGame: true,
		Sounds:           true,
		GamepadEnabled:   true,
		Vibration:        true,
		SummonCombo:      "back+start",
		Accent:           "#7c5cff",
		CardSize:         "m",
		Background:       "hero",
		Clock24:          true,
		StartSection:     "home",
		GamesSort:        "recent",
		MediaSort:        "manual",
	}
}

func dataFile() string { return filepath.Join(dataDir(), "biblioteca.json") }

// LoadData lee la biblioteca o crea una nueva con los servicios habituales.
func LoadData() {
	dataMu.Lock()
	defer dataMu.Unlock()
	os.MkdirAll(imagesDir(), 0o755)
	b, err := os.ReadFile(dataFile())
	d := Data{Version: 1, Settings: defaultSettings()}
	if err == nil {
		if json.Unmarshal(b, &d) != nil {
			// Archivo dañado: se guarda una copia y se empieza de cero.
			os.WriteFile(dataFile()+".danado", b, 0o644)
			d = Data{Version: 1, Settings: defaultSettings()}
			d.Items = firstRunItems()
		}
	} else {
		d.Items = firstRunItems()
	}
	if d.Settings.SummonCombo == "" {
		d.Settings.SummonCombo = "back+start"
	}
	if d.Settings.Accent == "" {
		d.Settings.Accent = "#7c5cff"
	}
	if d.Items == nil {
		d.Items = []Item{}
	}
	data = d
	saveLocked()
}

func saveLocked() error {
	os.MkdirAll(dataDir(), 0o755)
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	tmp := dataFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, dataFile())
}

func GetSettings() Settings {
	dataMu.Lock()
	defer dataMu.Unlock()
	return data.Settings
}

func SaveSettings(s Settings) error {
	dataMu.Lock()
	defer dataMu.Unlock()
	data.Settings = s
	return saveLocked()
}

func GetItems() []Item {
	dataMu.Lock()
	defer dataMu.Unlock()
	return append([]Item(nil), data.Items...)
}

func FindItem(id string) (Item, bool) {
	dataMu.Lock()
	defer dataMu.Unlock()
	for _, it := range data.Items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// SaveItem crea o actualiza un elemento.
func SaveItem(it Item) (Item, error) {
	it.Name = strings.TrimSpace(it.Name)
	it.Target = strings.TrimSpace(it.Target)
	if it.Name == "" {
		return it, errors.New("ponle un nombre")
	}
	if it.Target == "" && it.Kind != "steam" {
		return it, errors.New("indica qué hay que abrir")
	}
	if it.Kind == "steam" && it.SteamAppID == 0 {
		return it, errors.New("falta el número (AppID) del juego de Steam")
	}
	if it.Section != "media" {
		it.Section = "games"
	}
	dataMu.Lock()
	defer dataMu.Unlock()
	if it.ID == "" {
		it.ID = newID()
		it.AddedAt = time.Now().Unix()
		it.Order = len(data.Items)
		data.Items = append(data.Items, it)
	} else {
		found := false
		for i := range data.Items {
			if data.Items[i].ID == it.ID {
				// Las estadísticas las lleva la app, no la ventana de edición.
				it.LastPlayed = data.Items[i].LastPlayed
				it.PlayCount = data.Items[i].PlayCount
				it.PlaySeconds = data.Items[i].PlaySeconds
				it.SteamBase = data.Items[i].SteamBase
				it.AddedAt = data.Items[i].AddedAt
				data.Items[i] = it
				found = true
				break
			}
		}
		if !found {
			data.Items = append(data.Items, it)
		}
	}
	cleanupImagesLocked()
	return it, saveLocked()
}

func updateItem(id string, f func(*Item)) (Item, bool) {
	dataMu.Lock()
	defer dataMu.Unlock()
	for i := range data.Items {
		if data.Items[i].ID == id {
			f(&data.Items[i])
			saveLocked()
			return data.Items[i], true
		}
	}
	return Item{}, false
}

func DeleteItem(id string) error {
	dataMu.Lock()
	defer dataMu.Unlock()
	for i := range data.Items {
		if data.Items[i].ID == id {
			data.Items = append(data.Items[:i], data.Items[i+1:]...)
			cleanupImagesLocked()
			return saveLocked()
		}
	}
	return nil
}

// ReorderItems guarda el orden manual de una sección.
func ReorderItems(ids []string) error {
	dataMu.Lock()
	defer dataMu.Unlock()
	pos := map[string]int{}
	for i, id := range ids {
		pos[id] = i
	}
	for i := range data.Items {
		if p, ok := pos[data.Items[i].ID]; ok {
			data.Items[i].Order = p
		}
	}
	sort.SliceStable(data.Items, func(a, b int) bool { return data.Items[a].Order < data.Items[b].Order })
	return saveLocked()
}

// cleanupImagesLocked borra las imágenes que ya no usa ningún elemento (solo
// las que tienen más de una hora, por si hay una edición a medias).
func cleanupImagesLocked() {
	used := map[string]bool{}
	for _, it := range data.Items {
		used[it.Cover], used[it.Hero], used[it.Logo] = true, true, true
	}
	files, _ := os.ReadDir(imagesDir())
	for _, f := range files {
		if f.IsDir() || used[f.Name()] {
			continue
		}
		if info, err := f.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(filepath.Join(imagesDir(), f.Name()))
		}
	}
}

// ---------------------------------------------------------------------------
// Primer arranque

func firstRunItems() []Item {
	now := time.Now().Unix()
	var out []Item
	add := func(it Item) {
		it.ID = newID()
		it.AddedAt = now
		it.Order = len(out)
		out = append(out, it)
	}
	if steamInstalled() {
		add(Item{Section: "games", Name: "Steam Big Picture", Kind: "uri", Target: "steam://open/bigpicture", Platform: "Steam", Color: "#1b2838", Favorite: true})
	}
	for _, p := range mediaPresets {
		if p.Default {
			add(Item{Section: "media", Name: p.Name, Kind: "url", Target: p.URL, Color: p.Color})
		}
	}
	return out
}

// Catálogo de servicios para «Añadir › Multimedia».
type MediaPreset struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Color   string `json:"color"`
	Default bool   `json:"-"`
}

var mediaPresets = []MediaPreset{
	{"YouTube", "https://www.youtube.com", "#ff0033", true},
	{"Netflix", "https://www.netflix.com", "#e50914", true},
	{"HBO Max", "https://www.hbomax.com", "#5b2bd1", true},
	{"Disney+", "https://www.disneyplus.com", "#0b3d91", true},
	{"Prime Video", "https://www.primevideo.com", "#00a8e1", true},
	{"Twitch", "https://www.twitch.tv", "#9146ff", true},
	{"Spotify", "https://open.spotify.com", "#1db954", true},
	{"Crunchyroll", "https://www.crunchyroll.com", "#f47521", false},
	{"Movistar Plus+", "https://ver.movistarplus.es", "#00a9e0", false},
	{"DAZN", "https://www.dazn.com", "#2b2b2b", false},
	{"Filmin", "https://www.filmin.es", "#e6007e", false},
	{"Apple TV+", "https://tv.apple.com", "#1d1d1f", false},
	{"SkyShowtime", "https://www.skyshowtime.com", "#2a1a8c", false},
	{"Atresplayer", "https://www.atresplayer.com", "#ff6a00", false},
	{"RTVE Play", "https://www.rtve.es/play/", "#d4002b", false},
	{"Pluto TV", "https://pluto.tv", "#2d2a7c", false},
	{"YouTube Music", "https://music.youtube.com", "#c4302b", false},
	{"Kick", "https://kick.com", "#28a745", false},
	{"Plex", "https://app.plex.tv", "#e5a00d", false},
}
