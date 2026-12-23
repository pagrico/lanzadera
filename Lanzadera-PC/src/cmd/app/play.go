//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// ---------------------------------------------------------------------------
// Sesiones de juego: cuánto se juega a cada cosa y cuándo.
//
// Muchos juegos se abren a través de otro programa (Steam, Epic, Ubisoft o el
// lanzador del propio juego), así que no basta con esperar a que se cierre el
// proceso que abre Lanzadera: se vigila la carpeta donde está instalado.

// Session es un rato seguido jugando a algo.
type Session struct {
	ID    string `json:"id"`
	Start int64  `json:"start"`
	Secs  int64  `json:"secs"`
}

const maxSessions = 5000

var (
	sessMu   sync.Mutex
	sessions []Session
	playing  = map[string]*playState{} // juegos abiertos ahora mismo, por ID
)

type playState struct {
	item    Item
	root    string
	start   int64 // 0 mientras se espera a que aparezca el juego
	restore bool
}

func sessionsFile() string { return filepath.Join(dataDir(), "sesiones.json") }

func loadSessions() {
	sessMu.Lock()
	defer sessMu.Unlock()
	sessions = nil
	b, err := os.ReadFile(sessionsFile())
	if err != nil {
		return
	}
	if json.Unmarshal(b, &sessions) != nil {
		os.WriteFile(sessionsFile()+".danado", b, 0o644)
		sessions = nil
	}
}

func saveSessionsLocked() {
	if len(sessions) > maxSessions {
		sessions = sessions[len(sessions)-maxSessions:]
	}
	if b, err := json.Marshal(sessions); err == nil {
		tmp := sessionsFile() + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			os.Rename(tmp, sessionsFile())
		}
	}
}

func getSessions() []Session {
	sessMu.Lock()
	defer sessMu.Unlock()
	return append([]Session{}, sessions...)
}

// addPlay suma segundos a la sesión que empezó en start (la crea si es nueva).
func addPlay(id string, start, secs int64) {
	if secs <= 0 {
		return
	}
	sessMu.Lock()
	found := false
	for i := len(sessions) - 1; i >= 0; i-- {
		if sessions[i].ID == id && sessions[i].Start == start {
			sessions[i].Secs += secs
			found = true
			break
		}
	}
	if !found {
		sessions = append(sessions, Session{ID: id, Start: start, Secs: secs})
	}
	saveSessionsLocked()
	sessMu.Unlock()
	if it, ok := updateItem(id, func(i *Item) { i.PlaySeconds += secs; i.LastPlayed = time.Now().Unix() }); ok {
		emit("__onItemUpdated", it)
	}
}

func resetStats(id string) {
	sessMu.Lock()
	kept := sessions[:0]
	for _, s := range sessions {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	sessions = kept
	saveSessionsLocked()
	sessMu.Unlock()
	steam := steamPlay()
	updateItem(id, func(i *Item) {
		i.PlayCount, i.PlaySeconds, i.LastPlayed = 0, 0, 0
		// Lo que ya llevaba contado Steam no debe volver al sincronizar.
		if p, ok := steam[i.SteamAppID]; ok && i.Kind == "steam" {
			i.SteamBase = p.secs
		}
	})
}

// NowPlaying es el juego abierto que se muestra en la interfaz.
type NowPlaying struct {
	ID    string `json:"id"`
	Start int64  `json:"start"`
}

func nowPlaying() []NowPlaying {
	sessMu.Lock()
	defer sessMu.Unlock()
	out := []NowPlaying{}
	for id, p := range playing {
		if p.start > 0 {
			out = append(out, NowPlaying{id, p.start})
		}
	}
	return out
}

const (
	playPoll  = 3 * time.Second
	playWait  = 10 * time.Minute // Steam puede actualizar el juego antes de abrirlo
	playGone  = 4                // comprobaciones seguidas sin verlo = cerrado
	playSave  = 60               // segundos entre guardados, por si se apaga el PC
	playShort = 20               // menos que esto no cuenta como haber jugado
)

// trackGame vigila un juego hasta que se cierra. running dice si sigue abierto.
func trackGame(it Item, restore bool, running func() bool, root string) {
	sessMu.Lock()
	if p := playing[it.ID]; p != nil {
		p.restore = p.restore || restore
		sessMu.Unlock()
		return // ya se está vigilando
	}
	st := &playState{item: it, root: root, restore: restore}
	playing[it.ID] = st
	sessMu.Unlock()

	go func() {
		defer func() {
			sessMu.Lock()
			delete(playing, it.ID)
			sessMu.Unlock()
		}()
		for t := time.Now(); !running(); time.Sleep(playPoll) {
			if time.Since(t) > playWait {
				return
			}
		}
		sessMu.Lock()
		st.start = time.Now().Unix()
		start := st.start
		sessMu.Unlock()
		emit("__onPlaying", nowPlaying())

		var total, pending float64
		for last, gone := time.Now(), 0; gone < playGone; {
			time.Sleep(playPoll)
			d := time.Since(last).Seconds()
			last = time.Now()
			if !running() {
				gone++
				continue
			}
			gone = 0
			if d > 30 {
				d = playPoll.Seconds() // el PC estuvo suspendido
			}
			total += d
			pending += d
			if total >= playShort && pending >= playSave {
				addPlay(it.ID, start, int64(pending))
				pending -= float64(int64(pending))
			}
		}
		if total >= playShort {
			addPlay(it.ID, start, int64(pending+0.5))
		}
		sessMu.Lock()
		back := st.restore
		delete(playing, it.ID)
		sessMu.Unlock()
		emit("__onPlaying", nowPlaying())
		if total >= playShort {
			emit("__onPlayed", it.ID, int64(total))
			if back && !isForeground() {
				postShow()
			}
		}
	}()
}

// trackLaunched empieza a vigilar un elemento recién abierto. Devuelve false
// si no hay forma de saber dónde está el juego.
func trackLaunched(it Item, restore bool) bool {
	if it.Kind == "steam" {
		id := it.SteamAppID
		trackGame(it, restore, func() bool { return steamRunningApp() == id }, gameRoot(it))
		return true
	}
	root := gameRoot(it)
	if root == "" {
		return false
	}
	trackGame(it, restore, func() bool { return anyProcessUnder(root) }, root)
	return true
}

// startPlayWatcher cuenta también los juegos de Steam que se abren desde el
// propio Steam.
func startPlayWatcher() {
	go func() {
		for {
			time.Sleep(5 * time.Second)
			app := steamRunningApp()
			if app == 0 {
				continue
			}
			for _, it := range GetItems() {
				if it.Kind == "steam" && it.SteamAppID == app {
					trackLaunched(it, false)
					break
				}
			}
		}
	}()
}

// ---------------------------------------------------------------------------
// Dónde está instalado cada juego

var (
	reEpicApp = regexp.MustCompile(`(?i)^com\.epicgames\.launcher://apps/([^?]+)`)
	reUplay   = regexp.MustCompile(`(?i)^uplay://launch/(\d+)`)
	reInstall = regexp.MustCompile(`"installdir"\s+"([^"]+)"`)
)

// gameRoot devuelve, en minúsculas, la carpeta del juego terminada en «\» (o
// la ruta exacta del .exe si está en una carpeta compartida, como el
// Escritorio) y "" si no se sabe.
func gameRoot(it Item) string {
	target := strings.Trim(strings.TrimSpace(expandEnv(it.Target)), `"`)
	dir := ""
	switch it.Kind {
	case "steam":
		for _, lib := range steamLibraries() {
			b, err := os.ReadFile(filepath.Join(lib, "steamapps", "appmanifest_"+strconv.Itoa(it.SteamAppID)+".acf"))
			if err != nil {
				continue
			}
			if m := reInstall.FindStringSubmatch(string(b)); m != nil {
				dir = filepath.Join(lib, "steamapps", "common", m[1])
			}
		}
	case "exe", "lnk":
		if strings.EqualFold(filepath.Ext(target), ".lnk") {
			lnk := target
			target = ""
			withCOM(func() error { target = win.ShortcutTarget(lnk); return nil })
		}
		if target == "" {
			return ""
		}
		dir = filepath.Dir(target)
		if sharedDir(dir) {
			if strings.EqualFold(filepath.Ext(target), ".exe") {
				return strings.ToLower(target)
			}
			return ""
		}
	default:
		if m := reEpicApp.FindStringSubmatch(target); m != nil {
			p, _ := url.PathUnescape(m[1])
			dir = epicInstallDir(p[strings.LastIndex(p, ":")+1:])
		} else if m := reUplay.FindStringSubmatch(target); m != nil {
			dir = regString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs\`+m[1], "InstallDir")
		}
	}
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(strings.ReplaceAll(dir, "/", `\`))
	if sharedDir(dir) {
		return ""
	}
	return strings.ToLower(dir) + `\`
}

func epicInstallDir(app string) string {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramData"), "Epic", "EpicGamesLauncher", "Data", "Manifests", "*.item"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m struct{ AppName, InstallLocation string }
		if json.Unmarshal(b, &m) == nil && m.AppName == app {
			return m.InstallLocation
		}
	}
	return ""
}

// sharedDir: carpetas donde vive más de un programa. Vigilarlas enteras haría
// creer que el juego sigue abierto.
func sharedDir(dir string) bool {
	dir = strings.ToLower(filepath.Clean(dir))
	if dir == "." || strings.TrimRight(dir, `\`) == strings.ToLower(filepath.VolumeName(dir)) {
		return true
	}
	winDir := strings.ToLower(os.Getenv("WINDIR"))
	if winDir != "" && (dir == winDir || strings.HasPrefix(dir, winDir+`\`)) {
		return true
	}
	home := os.Getenv("USERPROFILE")
	for _, d := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432"),
		os.Getenv("PUBLIC"), home, os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"),
		filepath.Join(home, "Desktop"), filepath.Join(home, "Downloads"), filepath.Join(home, "Documents"),
		win.KnownFolder(windows.FOLDERID_Desktop), win.KnownFolder(windows.FOLDERID_Downloads)} {
		if d != "" && dir == strings.ToLower(filepath.Clean(d)) {
			return true
		}
	}
	return false
}

func anyProcessUnder(root string) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if strings.HasPrefix(strings.ToLower(processPath(e.ProcessID)), root) {
			return true
		}
	}
	return false
}

var (
	focusMu   sync.Mutex
	focusRoot string
	focusBest uintptr
	focusArea int64
	focusCB   = syscall.NewCallback(func(h, _ uintptr) uintptr {
		v, _, _ := procIsWindowVisible.Call(h)
		if v == 0 || winTitle(h) == "" {
			return 1
		}
		var pid uint32
		procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
		if !strings.HasPrefix(strings.ToLower(processPath(pid)), focusRoot) {
			return 1
		}
		// Un juego minimizado mide casi nada: se cuenta igualmente.
		var r win.Rect
		procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		if a := int64(r.Right-r.Left)*int64(r.Bottom-r.Top) + 1; a > focusArea {
			focusBest, focusArea = h, a
		}
		return 1
	})
)

// focusGame vuelve al juego que está abierto.
func focusGame(id string) error {
	sessMu.Lock()
	p := playing[id]
	sessMu.Unlock()
	if p == nil || p.root == "" {
		return errors.New("ese juego ya no está abierto")
	}
	focusMu.Lock()
	focusRoot, focusBest, focusArea = p.root, 0, 0
	procEnumWindows.Call(focusCB, 0)
	h := focusBest
	focusMu.Unlock()
	if h == 0 {
		return errors.New("no se encuentra la ventana del juego")
	}
	releaseTopmost()
	if ic, _, _ := procIsIconic.Call(h); ic != 0 {
		win.ProcShowWindow.Call(h, win.SW_RESTORE)
	}
	focusWindow(h)
	return nil
}

// ---------------------------------------------------------------------------
// Horas que ya lleva contadas Steam (en este PC, sin cuenta ni clave)

type steamTime struct{ secs, last int64 }

func steamRunningApp() int {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	v, _, _ := k.GetIntegerValue("RunningAppID")
	return int(v)
}

// steamUserDir es la carpeta de la última cuenta de Steam que se ha usado.
func steamUserDir() string {
	base := steamDir()
	if base == "" {
		return ""
	}
	files, _ := filepath.Glob(filepath.Join(base, "userdata", "*", "config", "localconfig.vdf"))
	best, when := "", time.Time{}
	for _, f := range files {
		if i, err := os.Stat(f); err == nil && i.ModTime().After(when) {
			best, when = filepath.Dir(f), i.ModTime()
		}
	}
	return best
}

func steamPlay() map[int]steamTime {
	dir := steamUserDir()
	if dir == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, "localconfig.vdf"))
	if err != nil {
		return nil
	}
	return parseSteamPlay(string(b))
}

func parseSteamPlay(s string) map[int]steamTime {
	node := parseVDF(s)
	for _, k := range []string{"userlocalconfigstore", "software", "valve", "steam", "apps"} {
		node, _ = node[k].(map[string]interface{})
	}
	out := map[int]steamTime{}
	for id, v := range node {
		app, ok := v.(map[string]interface{})
		n, err := strconv.Atoi(id)
		if !ok || err != nil {
			continue
		}
		num := func(k string) int64 { s, _ := app[k].(string); v, _ := strconv.ParseInt(s, 10, 64); return v }
		if t := (steamTime{num("playtime") * 60, num("lastplayed")}); t.secs > 0 || t.last > 0 {
			out[n] = t
		}
	}
	return out
}

var reVDF = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|[{}]`)

// parseVDF lee el formato de texto de Valve («"clave" "valor"» y bloques entre
// llaves). Las claves se devuelven en minúsculas.
func parseVDF(s string) map[string]interface{} {
	root := map[string]interface{}{}
	stack := []map[string]interface{}{root}
	key, hasKey := "", false
	for _, m := range reVDF.FindAllStringSubmatch(s, -1) {
		top := stack[len(stack)-1]
		switch {
		case m[0] == "{":
			child := map[string]interface{}{}
			top[key] = child
			stack = append(stack, child)
			hasKey = false
		case m[0] == "}":
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			hasKey = false
		case hasKey:
			top[key] = m[1]
			hasKey = false
		default:
			key, hasKey = strings.ToLower(m[1]), true
		}
	}
	return root
}

// syncSteamPlay pone en la biblioteca las horas que ha contado Steam.
func syncSteamPlay() {
	play := steamPlay()
	if len(play) == 0 {
		return
	}
	dataMu.Lock()
	defer dataMu.Unlock()
	changed := false
	for i := range data.Items {
		it := &data.Items[i]
		p, ok := play[it.SteamAppID]
		if !ok || it.Kind != "steam" || p.secs < it.SteamBase {
			continue
		}
		if s := p.secs - it.SteamBase; s > it.PlaySeconds {
			it.PlaySeconds, changed = s, true
		}
		if p.secs > it.SteamBase && p.last > it.LastPlayed {
			it.LastPlayed, changed = p.last, true
		}
	}
	if changed {
		saveLocked()
	}
}
