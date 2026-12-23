//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Detected es un juego encontrado en las bibliotecas instaladas.
type Detected struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	Args       string `json:"args"`
	WorkDir    string `json:"workDir"`
	Platform   string `json:"platform"`
	SteamAppID int    `json:"steamAppId"`
	InLibrary  bool   `json:"inLibrary"`
}

// Launcher es una plataforma de juegos que se puede añadir con un clic.
type Launcher struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Platform string `json:"platform"`
	Color    string `json:"color"`
	Detected bool   `json:"detected"`
	Desc     string `json:"desc"`
}

func regString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		k, err = registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_32KEY)
		if err != nil {
			return ""
		}
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ---------------------------------------------------------------------------
// Steam

func steamDir() string {
	for _, c := range []string{
		regString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"),
		regString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"),
		regString(registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam"),
	} {
		if c != "" {
			c = filepath.Clean(strings.ReplaceAll(c, "/", `\`))
			if fileExists(filepath.Join(c, "steam.exe")) {
				return c
			}
		}
	}
	return ""
}

func steamInstalled() bool { return steamDir() != "" }

var (
	reVdfPath  = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	reAcfAppID = regexp.MustCompile(`"appid"\s+"(\d+)"`)
	reAcfName  = regexp.MustCompile(`"name"\s+"([^"]+)"`)
	reAcfFlags = regexp.MustCompile(`"StateFlags"\s+"(\d+)"`)
)

func steamLibraries() []string {
	base := steamDir()
	if base == "" {
		return nil
	}
	libs := []string{base}
	seen := map[string]bool{strings.ToLower(base): true}
	b, err := os.ReadFile(filepath.Join(base, "steamapps", "libraryfolders.vdf"))
	if err == nil {
		for _, m := range reVdfPath.FindAllStringSubmatch(string(b), -1) {
			p := filepath.Clean(strings.ReplaceAll(m[1], `\\`, `\`))
			if !seen[strings.ToLower(p)] && fileExists(p) {
				seen[strings.ToLower(p)] = true
				libs = append(libs, p)
			}
		}
	}
	return libs
}

// Herramientas de Steam que no son juegos.
var steamSkipIDs = map[int]bool{228980: true, 1070560: true, 1391110: true, 1628350: true, 1493710: true, 2180100: true, 1826330: true}
var steamSkipWords = []string{"proton ", "steamworks common", "steam linux runtime", "redistributable", "steamvr", "dedicated server", "soundtrack"}

func scanSteam() []Detected {
	var out []Detected
	for _, lib := range steamLibraries() {
		files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			s := string(b)
			idm, nm := reAcfAppID.FindStringSubmatch(s), reAcfName.FindStringSubmatch(s)
			if idm == nil || nm == nil {
				continue
			}
			id, _ := strconv.Atoi(idm[1])
			name := nm[1]
			if steamSkipIDs[id] {
				continue
			}
			low := strings.ToLower(name)
			skip := strings.HasPrefix(low, "proton")
			for _, w := range steamSkipWords {
				if strings.Contains(low, w) {
					skip = true
				}
			}
			if skip {
				continue
			}
			out = append(out, Detected{Key: fmt.Sprintf("steam:%d", id), Name: name, Kind: "steam", Platform: "Steam", SteamAppID: id})
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Epic Games

func scanEpic() []Detected {
	dir := filepath.Join(os.Getenv("ProgramData"), "Epic", "EpicGamesLauncher", "Data", "Manifests")
	files, _ := filepath.Glob(filepath.Join(dir, "*.item"))
	var out []Detected
	seen := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m struct {
			DisplayName      string   `json:"DisplayName"`
			AppName          string   `json:"AppName"`
			CatalogNamespace string   `json:"CatalogNamespace"`
			CatalogItemID    string   `json:"CatalogItemId"`
			AppCategories    []string `json:"AppCategories"`
			InstallLocation  string   `json:"InstallLocation"`
			LaunchExecutable string   `json:"LaunchExecutable"`
			Incomplete       bool     `json:"bIsIncompleteInstall"`
			MainGameAppName  string   `json:"MainGameAppName"`
		}
		if json.Unmarshal(b, &m) != nil || m.Incomplete || m.AppName == "" {
			continue
		}
		isGame, isAddon := false, false
		for _, c := range m.AppCategories {
			switch strings.ToLower(c) {
			case "games":
				isGame = true
			case "addons", "addons/launchable", "digitalextras", "plugins":
				isAddon = true
			}
		}
		if !isGame || isAddon || (m.MainGameAppName != "" && m.MainGameAppName != m.AppName) || seen[m.AppName] {
			continue
		}
		seen[m.AppName] = true
		uri := fmt.Sprintf("com.epicgames.launcher://apps/%s%%3A%s%%3A%s?action=launch&silent=true", m.CatalogNamespace, m.CatalogItemID, m.AppName)
		out = append(out, Detected{Key: "epic:" + m.AppName, Name: m.DisplayName, Kind: "epic", Target: uri, Platform: "Epic"})
	}
	return out
}

// ---------------------------------------------------------------------------
// GOG Galaxy y Ubisoft Connect (registro)

func subkeys(root registry.Key, path string) []string {
	k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.WOW64_32KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	return names
}

func scanGOG() []Detected {
	var out []Detected
	base := `SOFTWARE\GOG.com\Games`
	for _, id := range subkeys(registry.LOCAL_MACHINE, base) {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, base+`\`+id, registry.QUERY_VALUE|registry.WOW64_32KEY)
		if err != nil {
			continue
		}
		name, _, _ := k.GetStringValue("gameName")
		exe, _, _ := k.GetStringValue("exe")
		wd, _, _ := k.GetStringValue("workingDir")
		args, _, _ := k.GetStringValue("launchParam")
		dep, _, _ := k.GetStringValue("dependsOn")
		k.Close()
		if name == "" || exe == "" || dep != "" || !fileExists(exe) {
			continue
		}
		out = append(out, Detected{Key: "gog:" + id, Name: name, Kind: "exe", Target: exe, Args: args, WorkDir: wd, Platform: "GOG"})
	}
	return out
}

func scanUbisoft() []Detected {
	var out []Detected
	base := `SOFTWARE\Ubisoft\Launcher\Installs`
	for _, id := range subkeys(registry.LOCAL_MACHINE, base) {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, base+`\`+id, registry.QUERY_VALUE|registry.WOW64_32KEY)
		if err != nil {
			continue
		}
		dir, _, _ := k.GetStringValue("InstallDir")
		k.Close()
		dir = filepath.Clean(strings.ReplaceAll(dir, "/", `\`))
		if dir == "" || dir == "." || !fileExists(dir) {
			continue
		}
		out = append(out, Detected{Key: "ubi:" + id, Name: filepath.Base(dir), Kind: "uri", Target: fmt.Sprintf("uplay://launch/%s/0", id), Platform: "Ubisoft"})
	}
	return out
}

// ScanLibraries busca juegos instalados en Steam, Epic, GOG y Ubisoft.
func ScanLibraries() []Detected {
	var all []Detected
	all = append(all, scanSteam()...)
	all = append(all, scanEpic()...)
	all = append(all, scanGOG()...)
	all = append(all, scanUbisoft()...)

	items := GetItems()
	have := map[string]bool{}
	for _, it := range items {
		if it.Kind == "steam" {
			have[fmt.Sprintf("steam:%d", it.SteamAppID)] = true
		}
		have[strings.ToLower(it.Target)] = true
		have["name:"+normName(it.Name)] = true
	}
	for i := range all {
		d := &all[i]
		d.InLibrary = have[d.Key] || (d.Target != "" && have[strings.ToLower(d.Target)]) || have["name:"+normName(d.Name)]
	}
	sort.SliceStable(all, func(a, b int) bool { return strings.ToLower(all[a].Name) < strings.ToLower(all[b].Name) })
	if all == nil {
		all = []Detected{}
	}
	return all
}

// ImportDetected añade a la biblioteca los juegos elegidos y busca sus
// carátulas en segundo plano.
func ImportDetected(list []Detected) ([]Item, error) {
	var added []Item
	var ids []string
	for _, d := range list {
		it := Item{Section: "games", Name: d.Name, Kind: d.Kind, Target: d.Target, Args: d.Args, WorkDir: d.WorkDir, Platform: d.Platform, SteamAppID: d.SteamAppID}
		saved, err := SaveItem(it)
		if err != nil {
			continue
		}
		added = append(added, saved)
		ids = append(ids, saved.ID)
	}
	if len(ids) > 0 {
		go func() {
			time.Sleep(300 * time.Millisecond)
			AutoArt(ids)
		}()
	}
	if added == nil {
		added = []Item{}
	}
	return added, nil
}

// detectLaunchers ofrece las plataformas de juego como accesos rápidos.
func detectLaunchers() []Launcher {
	steam := steamInstalled()
	epic := fileExists(filepath.Join(os.Getenv("ProgramData"), "Epic", "EpicGamesLauncher")) ||
		regString(registry.CLASSES_ROOT, `com.epicgames.launcher\shell\open\command`, "") != ""
	gogExe := ""
	if p := regString(registry.LOCAL_MACHINE, `SOFTWARE\GOG.com\GalaxyClient\paths`, "client"); p != "" {
		if c := filepath.Join(p, "GalaxyClient.exe"); fileExists(c) {
			gogExe = c
		}
	}
	ubi := regString(registry.CLASSES_ROOT, `uplay\shell\open\command`, "") != ""
	bnet := regString(registry.CLASSES_ROOT, `battlenet\shell\open\command`, "") != ""
	eaExe := ""
	for _, c := range []string{
		filepath.Join(os.Getenv("ProgramW6432"), "Electronic Arts", "EA Desktop", "EA Desktop", "EALauncher.exe"),
		filepath.Join(os.Getenv("ProgramW6432"), "Electronic Arts", "EA Desktop", "EA Desktop", "EADesktop.exe"),
	} {
		if fileExists(c) {
			eaExe = c
			break
		}
	}
	xbox := len(subkeysWild(os.Getenv("LOCALAPPDATA")+`\Packages`, "Microsoft.GamingApp_")) > 0

	l := []Launcher{
		{Name: "Steam Big Picture", Kind: "uri", Target: "steam://open/bigpicture", Platform: "Steam", Color: "#1b2838", Detected: steam, Desc: "Steam en modo televisión, ideal para el mando"},
		{Name: "Steam", Kind: "uri", Target: "steam://open/main", Platform: "Steam", Color: "#171a21", Detected: steam, Desc: "Biblioteca y tienda de Steam"},
		{Name: "Epic Games", Kind: "uri", Target: "com.epicgames.launcher://store", Platform: "Epic", Color: "#2a2a2a", Detected: epic, Desc: "Epic Games Launcher"},
		{Name: "Xbox", Kind: "uri", Target: `shell:AppsFolder\Microsoft.GamingApp_8wekyb3d8bbwe!Microsoft.Xbox.App`, Platform: "Xbox", Color: "#107c10", Detected: xbox, Desc: "App Xbox de Windows (Game Pass)"},
		{Name: "Ubisoft Connect", Kind: "uri", Target: "uplay://", Platform: "Ubisoft", Color: "#0070ff", Detected: ubi, Desc: "Lanzador de Ubisoft"},
		{Name: "Battle.net", Kind: "uri", Target: "battlenet://", Platform: "Battle.net", Color: "#148eff", Detected: bnet, Desc: "Lanzador de Blizzard"},
	}
	if gogExe != "" {
		l = append(l, Launcher{Name: "GOG Galaxy", Kind: "exe", Target: gogExe, Platform: "GOG", Color: "#86328a", Detected: true, Desc: "Lanzador de GOG"})
	}
	if eaExe != "" {
		l = append(l, Launcher{Name: "EA app", Kind: "exe", Target: eaExe, Platform: "EA", Color: "#ff4747", Detected: true, Desc: "Lanzador de Electronic Arts"})
	}
	return l
}

func subkeysWild(dir, prefix string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, prefix+"*"))
	return m
}
