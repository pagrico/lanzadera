//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// Ficha de un juego: descripción, capturas, tráiler y logros

// Shot es una captura de la tienda.
type Shot struct {
	Thumb string `json:"thumb"`
	Full  string `json:"full"`
}

// GameInfo es lo que cuenta la tienda de Steam del juego.
type GameInfo struct {
	AppID      int      `json:"appId"`
	Name       string   `json:"name"`
	About      string   `json:"about"`
	Genres     []string `json:"genres"`
	Features   []string `json:"features"`
	Developer  string   `json:"developer"`
	Publisher  string   `json:"publisher"`
	Release    string   `json:"release"`
	Metacritic int      `json:"metacritic"`
	Controller string   `json:"controller"` // "" | partial | full
	Shots      []Shot   `json:"shots"`
	Trailer    string   `json:"trailer"` // HLS; solo se ofrece si el motor web sabe abrirlo
	Poster     string   `json:"poster"`
	FetchedAt  int64    `json:"fetchedAt"`
}

// Achievement es un logro de Steam.
type Achievement struct {
	Name    string  `json:"name"`
	Desc    string  `json:"desc"`
	Icon    string  `json:"icon"`
	Done    bool    `json:"done"`
	When    int64   `json:"when"`
	Percent float64 `json:"percent"` // cuántos jugadores lo tienen
}

type Achievements struct {
	Total int           `json:"total"`
	Done  int           `json:"done"`
	List  []Achievement `json:"list"`
}

const infoMaxAge = 30 * 24 * time.Hour

func infoDir() string { return filepath.Join(dataDir(), "fichas") }

var (
	matchMu   sync.Mutex
	matchName = map[string]int{} // nombre → AppID encontrado en la tienda
)

// gameInfo devuelve la ficha del juego. Se guarda en el disco para que se abra
// al instante y funcione sin conexión.
func gameInfo(id string) (GameInfo, error) {
	it, ok := FindItem(id)
	if !ok || it.Section != "games" {
		return GameInfo{}, errors.New("ese juego ya no existe")
	}
	app := it.SteamAppID
	// Sin AppID se busca por el nombre, una sola vez por juego y nombre.
	byName := filepath.Join(infoDir(), "nombre-"+safeFile(normName(it.Name))+".txt")
	if app == 0 {
		matchMu.Lock()
		app = matchName[it.Name]
		matchMu.Unlock()
	}
	if app == 0 {
		if b, err := os.ReadFile(byName); err == nil {
			app, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
	}
	if app == 0 {
		if app = bestSteamMatch(it.Name); app == 0 {
			return GameInfo{}, errors.New("no se ha encontrado información de este juego")
		}
		os.MkdirAll(infoDir(), 0o755)
		os.WriteFile(byName, []byte(strconv.Itoa(app)), 0o644)
	}
	matchMu.Lock()
	matchName[it.Name] = app
	matchMu.Unlock()

	file := filepath.Join(infoDir(), strconv.Itoa(app)+".json")
	var g GameInfo
	cached := false
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &g) == nil && g.AppID == app {
		cached = true
		if time.Since(time.Unix(g.FetchedAt, 0)) < infoMaxAge {
			return g, nil
		}
	}
	fresh, err := fetchGameInfo(app)
	if err != nil {
		if cached {
			return g, nil
		}
		return GameInfo{}, err
	}
	os.MkdirAll(infoDir(), 0o755)
	if b, err := json.Marshal(fresh); err == nil {
		os.WriteFile(file, b, 0o644)
	}
	return fresh, nil
}

func safeFile(s string) string {
	r := []rune(s)
	if len(r) > 60 {
		r = r[:60]
	}
	return string(r)
}

func fetchGameInfo(app int) (GameInfo, error) {
	b, _, err := httpGet(fmt.Sprintf("https://store.steampowered.com/api/appdetails?l=spanish&appids=%d", app), nil, 8<<20)
	if err != nil {
		return GameInfo{}, err
	}
	return parseGameInfo(app, b)
}

func parseGameInfo(app int, b []byte) (GameInfo, error) {
	var det map[string]struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &det) != nil || !det[strconv.Itoa(app)].Success {
		return GameInfo{}, errors.New("la tienda no tiene la ficha de este juego")
	}
	var d struct {
		Name       string   `json:"name"`
		About      string   `json:"short_description"`
		Developers []string `json:"developers"`
		Publishers []string `json:"publishers"`
		Controller string   `json:"controller_support"`
		Genres     []struct {
			Description string `json:"description"`
		} `json:"genres"`
		Categories []struct {
			ID          int    `json:"id"`
			Description string `json:"description"`
		} `json:"categories"`
		Release struct {
			Date string `json:"date"`
		} `json:"release_date"`
		Metacritic struct {
			Score int `json:"score"`
		} `json:"metacritic"`
		Screenshots []struct {
			Thumb string `json:"path_thumbnail"`
			Full  string `json:"path_full"`
		} `json:"screenshots"`
		Movies []struct {
			Thumb string `json:"thumbnail"`
			HLS   string `json:"hls_h264"`
		} `json:"movies"`
	}
	if err := json.Unmarshal(det[strconv.Itoa(app)].Data, &d); err != nil {
		return GameInfo{}, errors.New("la ficha de la tienda no se entiende")
	}
	g := GameInfo{AppID: app, Name: d.Name, About: html.UnescapeString(d.About), Controller: d.Controller,
		Developer: strings.Join(d.Developers, ", "), Publisher: strings.Join(d.Publishers, ", "),
		Release: d.Release.Date, Metacritic: d.Metacritic.Score, Genres: []string{}, Features: []string{}, Shots: []Shot{},
		FetchedAt: time.Now().Unix()}
	for _, x := range d.Genres {
		g.Genres = append(g.Genres, x.Description)
	}
	for _, c := range d.Categories {
		switch c.ID {
		case 1, 2, 9, 24, 27, 36, 37, 38, 39, 49: // un jugador, multijugador, cooperativo, pantalla dividida…
			g.Features = append(g.Features, c.Description)
		}
	}
	for i, s := range d.Screenshots {
		if i == 10 {
			break
		}
		if strings.HasPrefix(s.Full, "https://") && strings.HasPrefix(s.Thumb, "https://") {
			g.Shots = append(g.Shots, Shot{s.Thumb, s.Full})
		}
	}
	for _, m := range d.Movies {
		if strings.HasPrefix(m.HLS, "https://") {
			g.Trailer, g.Poster = m.HLS, m.Thumb
			break
		}
	}
	return g, nil
}

// achievements lee los logros que el cliente de Steam guarda en este PC: no
// hace falta clave ni que el perfil sea público.
func achievements(id string) (Achievements, error) {
	it, ok := FindItem(id)
	if !ok || it.Kind != "steam" {
		return Achievements{List: []Achievement{}}, nil
	}
	b, err := os.ReadFile(filepath.Join(steamUserDir(), "librarycache", strconv.Itoa(it.SteamAppID)+".json"))
	if err != nil {
		return Achievements{List: []Achievement{}}, nil
	}
	return parseAchievements(b)
}

func parseAchievements(b []byte) (Achievements, error) {
	out := Achievements{List: []Achievement{}}
	var parts [][]json.RawMessage // [["achievements", {"data": …}], …]
	if err := json.Unmarshal(b, &parts); err != nil {
		return out, errors.New("Steam ha cambiado el formato de los logros")
	}
	type raw struct {
		ID      string  `json:"strID"`
		Name    string  `json:"strName"`
		Desc    string  `json:"strDescription"`
		Image   string  `json:"strImage"`
		Done    bool    `json:"bAchieved"`
		When    int64   `json:"rtUnlocked"`
		Percent float64 `json:"flAchieved"`
	}
	for _, p := range parts {
		var name string
		if len(p) < 2 || json.Unmarshal(p[0], &name) != nil || name != "achievements" {
			continue
		}
		var v struct {
			Data struct {
				Highlight  []raw `json:"vecHighlight"`
				Hidden     []raw `json:"vecAchievedHidden"`
				Unachieved []raw `json:"vecUnachieved"`
				Total      int   `json:"nTotal"`
				Done       int   `json:"nAchieved"`
			} `json:"data"`
		}
		if json.Unmarshal(p[1], &v) != nil {
			continue
		}
		out.Total, out.Done = v.Data.Total, v.Data.Done
		seen := map[string]bool{}
		for _, l := range [][]raw{v.Data.Highlight, v.Data.Hidden, v.Data.Unachieved} {
			for _, a := range l {
				if seen[a.ID] || a.Name == "" {
					continue
				}
				seen[a.ID] = true
				if !strings.HasPrefix(a.Image, "https://") {
					a.Image = ""
				}
				out.List = append(out.List, Achievement{a.Name, a.Desc, a.Image, a.Done, a.When, a.Percent})
			}
		}
	}
	// Primero los conseguidos (el último, delante) y luego los más fáciles.
	sort.SliceStable(out.List, func(a, b int) bool {
		x, y := out.List[a], out.List[b]
		if x.Done != y.Done {
			return x.Done
		}
		if x.Done {
			return x.When > y.When
		}
		return x.Percent > y.Percent
	})
	return out, nil
}

// GameAchievement es un logro con el juego al que pertenece.
type GameAchievement struct {
	Achievement
	Item string `json:"item"`
}

// Trophies resume los logros de toda la biblioteca de Steam.
type Trophies struct {
	Games  map[string][2]int `json:"games"`  // ID → conseguidos y totales
	Recent []GameAchievement `json:"recent"` // los últimos conseguidos
}

func trophies() Trophies {
	out := Trophies{Games: map[string][2]int{}, Recent: []GameAchievement{}}
	for _, it := range GetItems() {
		if it.Kind != "steam" || it.Hidden {
			continue
		}
		a, err := achievements(it.ID)
		if err != nil || a.Total == 0 {
			continue
		}
		out.Games[it.ID] = [2]int{a.Done, a.Total}
		for _, x := range a.List {
			if x.Done && x.When > 0 {
				out.Recent = append(out.Recent, GameAchievement{x, it.ID})
			}
		}
	}
	sort.SliceStable(out.Recent, func(a, b int) bool { return out.Recent[a].When > out.Recent[b].When })
	if len(out.Recent) > 24 {
		out.Recent = out.Recent[:24]
	}
	return out
}

// missingGames devuelve los juegos que ya no están en este PC (o cuyo disco
// no está conectado). Si no se puede saber, no se incluyen.
func missingGames() []string {
	out := []string{}
	for _, it := range GetItems() {
		if it.Section != "games" {
			continue
		}
		gone := false
		target := strings.Trim(strings.TrimSpace(expandEnv(it.Target)), `"`)
		switch {
		case it.Kind == "exe" || it.Kind == "lnk":
			gone = !fileExists(target)
		case it.Kind == "steam":
			root := gameRoot(it)
			gone = steamInstalled() && (root == "" || !fileExists(root))
		case reUplay.MatchString(target):
			root := gameRoot(it)
			gone = root == "" || !fileExists(root)
		}
		if gone {
			out = append(out, it.ID)
		}
	}
	return out
}

// GameFiles dice dónde está instalado el juego y cuánto ocupa.
type GameFiles struct {
	Dir   string `json:"dir"`
	Bytes int64  `json:"bytes"`
}

func gameFiles(id string) GameFiles {
	it, ok := FindItem(id)
	if !ok {
		return GameFiles{}
	}
	root := gameRoot(it)
	if !strings.HasSuffix(root, `\`) {
		return GameFiles{}
	}
	g := GameFiles{Dir: root}
	filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, e := d.Info(); e == nil {
				g.Bytes += i.Size()
			}
		}
		return nil
	})
	return g
}

var reTag = regexp.MustCompile(`\s+`)

// setTags cambia las colecciones de un elemento.
func setTags(id string, tags []string) (Item, error) {
	clean, seen := []string{}, map[string]bool{}
	for _, t := range tags {
		t = strings.TrimSpace(reTag.ReplaceAllString(t, " "))
		if r := []rune(t); len(r) > 40 {
			t = string(r[:40])
		}
		if k := strings.ToLower(t); t != "" && !seen[k] {
			seen[k] = true
			clean = append(clean, t)
		}
	}
	it, ok := updateItem(id, func(i *Item) { i.Tags = clean })
	if !ok {
		return it, errors.New("no existe")
	}
	return it, nil
}

// ---------------------------------------------------------------------------
// Estado del PC

// PCStats: los valores negativos son «no se sabe».
type PCStats struct {
	CPU     float64 `json:"cpu"`
	RAMUsed uint64  `json:"ramUsed"`
	RAMAll  uint64  `json:"ramAll"`
	GPU     int     `json:"gpu"`
	GPUTemp int     `json:"gpuTemp"`
	GPUName string  `json:"gpuName"`
	VRAM    uint64  `json:"vram"`
	VRAMAll uint64  `json:"vramAll"`
}

var (
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes  = kernel32.NewProc("GetSystemTimes")
	procGlobalMemStatus = kernel32.NewProc("GlobalMemoryStatusEx")

	nvml     = windows.NewLazySystemDLL("nvml.dll")
	nvmlOnce sync.Once
	nvmlDev  uintptr
	gpuName  string

	statsMu            sync.Mutex
	lastIdle, lastBusy uint64
)

func nvmlOpen() {
	if nvml.Load() != nil {
		return // sin tarjeta NVIDIA
	}
	for _, p := range []string{"nvmlInit_v2", "nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetName",
		"nvmlDeviceGetUtilizationRates", "nvmlDeviceGetTemperature", "nvmlDeviceGetMemoryInfo"} {
		if nvml.NewProc(p).Find() != nil {
			return
		}
	}
	if r, _, _ := nvml.NewProc("nvmlInit_v2").Call(); r != 0 {
		return
	}
	var dev uintptr
	if r, _, _ := nvml.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, uintptr(unsafe.Pointer(&dev))); r != 0 {
		return
	}
	nvmlDev = dev
	name := make([]byte, 96)
	if r, _, _ := nvml.NewProc("nvmlDeviceGetName").Call(dev, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name))); r == 0 {
		gpuName = windows.ByteSliceToString(name)
	}
}

func pcStats() PCStats {
	statsMu.Lock()
	defer statsMu.Unlock()
	st := PCStats{CPU: -1, GPU: -1, GPUTemp: -1}
	var idle, kern, user windows.Filetime
	if r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user))); r != 0 {
		v := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
		i, all := v(idle), v(kern)+v(user) // «kern» ya incluye el tiempo libre
		if lastBusy != 0 && all > lastBusy {
			st.CPU = 100 * (1 - float64(i-lastIdle)/float64(all-lastBusy))
		}
		lastIdle, lastBusy = i, all
	}
	mem := struct {
		Len, Load                                                uint32
		Total, Avail, PageAll, PageFree, VirtAll, VirtFree, Extd uint64
	}{}
	mem.Len = uint32(unsafe.Sizeof(mem))
	if r, _, _ := procGlobalMemStatus.Call(uintptr(unsafe.Pointer(&mem))); r != 0 {
		st.RAMAll, st.RAMUsed = mem.Total, mem.Total-mem.Avail
	}
	nvmlOnce.Do(nvmlOpen)
	if nvmlDev != 0 {
		st.GPUName = gpuName
		var util struct{ GPU, Mem uint32 }
		if r, _, _ := nvml.NewProc("nvmlDeviceGetUtilizationRates").Call(nvmlDev, uintptr(unsafe.Pointer(&util))); r == 0 {
			st.GPU = int(util.GPU)
		}
		var t uint32
		if r, _, _ := nvml.NewProc("nvmlDeviceGetTemperature").Call(nvmlDev, 0, uintptr(unsafe.Pointer(&t))); r == 0 {
			st.GPUTemp = int(t)
		}
		var m struct{ Total, Free, Used uint64 }
		if r, _, _ := nvml.NewProc("nvmlDeviceGetMemoryInfo").Call(nvmlDev, uintptr(unsafe.Pointer(&m))); r == 0 {
			st.VRAM, st.VRAMAll = m.Used, m.Total
		}
	}
	return st
}
