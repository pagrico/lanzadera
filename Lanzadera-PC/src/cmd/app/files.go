//go:build windows

package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

type Place struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Icon string `json:"icon"`
}

type DirListing struct {
	Path    string     `json:"path"`
	Parent  string     `json:"parent"`
	Entries []DirEntry `json:"entries"`
	Places  []Place    `json:"places"`
}

var filterExts = map[string][]string{
	"exe":   {".exe", ".lnk", ".url", ".bat", ".cmd"},
	"image": {".jpg", ".jpeg", ".png", ".webp", ".gif", ".ico", ".bmp", ".avif", ".svg"},
	"zip":   {".zip"},
}

func places() []Place {
	var out []Place
	add := func(name, path, icon string) {
		if path == "" {
			return
		}
		if fi, err := os.Stat(path); err == nil && fi.IsDir() {
			out = append(out, Place{name, path, icon})
		}
	}
	add("Escritorio", win.KnownFolder(windows.FOLDERID_Desktop), "desktop")
	add("Descargas", win.KnownFolder(windows.FOLDERID_Downloads), "download")
	add("Imágenes", win.KnownFolder(windows.FOLDERID_Pictures), "image")
	add("Documentos", win.KnownFolder(windows.FOLDERID_Documents), "doc")
	add("Menú Inicio", win.KnownFolder(windows.FOLDERID_CommonPrograms), "menu")
	add("Mi menú Inicio", win.KnownFolder(windows.FOLDERID_Programs), "menu")
	add("Archivos de programa", os.Getenv("ProgramW6432"), "folder")
	add("Archivos de programa (x86)", os.Getenv("ProgramFiles(x86)"), "folder")
	for _, lib := range steamLibraries() {
		add("Steam · "+lib, filepath.Join(lib, "steamapps", "common"), "steam")
	}
	add("Epic Games", filepath.Join(os.Getenv("ProgramW6432"), "Epic Games"), "epic")
	return out
}

func drives() []DirEntry {
	var out []DirEntry
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		t := windows.GetDriveType(win.Str(root))
		if t == windows.DRIVE_NO_ROOT_DIR || t == windows.DRIVE_CDROM {
			continue
		}
		label := "Disco local"
		if t == windows.DRIVE_REMOVABLE {
			label = "Unidad extraíble"
		} else if t == windows.DRIVE_REMOTE {
			label = "Unidad de red"
		}
		vol := make([]uint16, 261)
		if windows.GetVolumeInformation(win.Str(root), &vol[0], uint32(len(vol)), nil, nil, nil, nil, 0) == nil {
			if v := windows.UTF16ToString(vol); v != "" {
				label = v
			}
		}
		out = append(out, DirEntry{Name: fmt.Sprintf("%s (%s)", label, root[:2]), Path: root, IsDir: true})
	}
	return out
}

// ListDir lista una carpeta para el explorador integrado (manejable con mando).
func ListDir(path, filter string) (DirListing, error) {
	l := DirListing{Path: path, Entries: []DirEntry{}}
	if path == "" {
		l.Entries = drives()
		l.Places = places()
		return l, nil
	}
	path = filepath.Clean(path)
	l.Path = path
	parent := filepath.Dir(path)
	if parent == path {
		parent = "" // raíz de la unidad: volver a «Este equipo»
	}
	l.Parent = parent
	ents, err := os.ReadDir(path)
	if err != nil {
		return l, errors.New("no se puede abrir esta carpeta")
	}
	exts := filterExts[filter]
	for _, e := range ents {
		name := e.Name()
		info, err := e.Info()
		if err != nil {
			continue
		}
		if st, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && st.FileAttributes&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0 {
			continue
		}
		if strings.EqualFold(name, "desktop.ini") {
			continue
		}
		if e.IsDir() {
			l.Entries = append(l.Entries, DirEntry{Name: name, Path: filepath.Join(path, name), IsDir: true})
			continue
		}
		if len(exts) > 0 {
			ok := false
			ext := strings.ToLower(filepath.Ext(name))
			for _, x := range exts {
				if ext == x {
					ok = true
					break
				}
			}
			if !ok {
				continue
			}
		}
		l.Entries = append(l.Entries, DirEntry{Name: name, Path: filepath.Join(path, name), Size: info.Size()})
	}
	sort.SliceStable(l.Entries, func(a, b int) bool {
		ea, eb := l.Entries[a], l.Entries[b]
		if ea.IsDir != eb.IsDir {
			return ea.IsDir
		}
		return strings.ToLower(ea.Name) < strings.ToLower(eb.Name)
	})
	return l, nil
}

// PickNative abre el selector de archivos de Windows (para ratón).
func PickNative(kind string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	win.CoInit(win.COINIT_APARTMENTTHREADED)
	owner := mainWindow()
	switch kind {
	case "image":
		return win.PickFile(owner, "Elige una imagen", "Imágenes", "*.jpg;*.jpeg;*.png;*.webp;*.gif;*.ico;*.bmp;*.avif;*.svg", "Todos los archivos", "*.*")
	case "zip":
		return win.PickFile(owner, "Elige la copia de seguridad", "Copia de Lanzadera", "*.zip")
	case "folder":
		return win.PickFolder(owner, "Elige una carpeta", "")
	}
	return win.PickFile(owner, "Elige el juego o programa", "Programas y accesos directos", "*.exe;*.lnk;*.url;*.bat;*.cmd", "Todos los archivos", "*.*")
}

// ShortcutInfo describe lo que hay dentro de un .lnk o .url.
type ShortcutInfo struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	Args       string `json:"args"`
	WorkDir    string `json:"workDir"`
	SteamAppID int    `json:"steamAppId"`
	Platform   string `json:"platform"`
}

var reSteamRun = regexp.MustCompile(`(?i)^steam://(?:rungameid|run)/(\d+)`)

// ReadShortcut interpreta un archivo elegido por el usuario: un .exe, un
// acceso directo .lnk o un acceso a internet .url (Steam, Epic…).
func ReadShortcut(path string) ShortcutInfo {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	info := ShortcutInfo{Name: name, Kind: "exe", Target: path, Platform: "PC"}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".url":
		b, _ := os.ReadFile(path)
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(strings.ToUpper(line), "URL=") {
				u := strings.TrimSpace(line[4:])
				return classifyURI(name, u)
			}
		}
		info.Kind = "lnk"
	case ".lnk":
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		win.CoInit(win.COINIT_APARTMENTTHREADED)
		t, a, d := readLnk(path)
		if t == "" {
			info.Kind = "lnk" // accesos de la Tienda de Windows y similares
			return info
		}
		if !strings.EqualFold(filepath.Ext(t), ".exe") {
			info.Kind = "lnk"
			return info
		}
		info.Target, info.Args, info.WorkDir = t, a, d
	case ".bat", ".cmd":
		info.Kind = "lnk"
	}
	return info
}

func classifyURI(name, u string) ShortcutInfo {
	info := ShortcutInfo{Name: name, Kind: "uri", Target: u}
	low := strings.ToLower(u)
	switch {
	case reSteamRun.MatchString(u):
		id, _ := strconv.Atoi(reSteamRun.FindStringSubmatch(u)[1])
		info.Kind, info.SteamAppID, info.Platform, info.Target = "steam", id, "Steam", ""
	case strings.HasPrefix(low, "com.epicgames.launcher://"):
		info.Kind, info.Platform = "epic", "Epic"
	case strings.HasPrefix(low, "uplay://"):
		info.Platform = "Ubisoft"
	case strings.HasPrefix(low, "http://"), strings.HasPrefix(low, "https://"):
		info.Kind = "url"
	}
	return info
}

func readLnk(lnk string) (target, args, dir string) {
	clsid := win.MustGUID("{00021401-0000-0000-C000-000000000046}")
	iidLink := win.MustGUID("{000214F9-0000-0000-C000-000000000046}")
	iidPF := win.MustGUID("{0000010B-0000-0000-C000-000000000046}")
	link, err := win.CoCreate(&clsid, &iidLink)
	if err != nil {
		return
	}
	defer win.Release(link)
	var pf uintptr
	if hr := win.ComCall(link, 0, uintptr(unsafe.Pointer(&iidPF)), uintptr(unsafe.Pointer(&pf))); int32(hr) < 0 {
		return
	}
	defer win.Release(pf)
	if hr := win.ComCall(pf, 5, win.StrP(lnk), 0); int32(hr) < 0 {
		return
	}
	buf := make([]uint16, 2048)
	if hr := win.ComCall(link, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0); int32(hr) >= 0 {
		target = windows.UTF16ToString(buf)
	}
	buf = make([]uint16, 4096)
	if hr := win.ComCall(link, 10, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); int32(hr) >= 0 {
		args = windows.UTF16ToString(buf)
	}
	buf = make([]uint16, 2048)
	if hr := win.ComCall(link, 8, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); int32(hr) >= 0 {
		dir = windows.UTF16ToString(buf)
	}
	return
}

// ---------------------------------------------------------------------------
// Copias de seguridad

// ExportBackup guarda biblioteca e imágenes en un .zip en Documentos.
func ExportBackup() (string, error) {
	dataMu.Lock()
	b, _ := json.MarshalIndent(data, "", "  ")
	dataMu.Unlock()
	dir := win.KnownFolder(windows.FOLDERID_Documents)
	if dir == "" {
		dir = dataDir()
	}
	path := filepath.Join(dir, "Lanzadera-copia-"+time.Now().Format("2006-01-02_1504")+".zip")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	w, _ := z.Create("biblioteca.json")
	w.Write(b)
	if s, err := json.Marshal(getSessions()); err == nil {
		w, _ := z.Create("sesiones.json")
		w.Write(s)
	}
	files, _ := os.ReadDir(imagesDir())
	for _, fi := range files {
		if fi.IsDir() {
			continue
		}
		src, err := os.Open(filepath.Join(imagesDir(), fi.Name()))
		if err != nil {
			continue
		}
		w, _ := z.Create("imagenes/" + fi.Name())
		io.Copy(w, src)
		src.Close()
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	return path, nil
}

// ImportBackup sustituye la biblioteca por la de una copia.
func ImportBackup(path string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return errors.New("no es una copia válida de Lanzadera")
	}
	defer z.Close()
	var d Data
	found := false
	var sess []Session
	for _, f := range z.File {
		if f.Name == "sesiones.json" {
			if r, err := f.Open(); err == nil {
				if json.NewDecoder(io.LimitReader(r, 16<<20)).Decode(&sess) != nil {
					sess = nil
				}
				r.Close()
			}
		}
		if f.Name == "biblioteca.json" {
			r, _ := f.Open()
			err := json.NewDecoder(r).Decode(&d)
			r.Close()
			if err != nil {
				return errors.New("la copia está dañada")
			}
			found = true
		}
	}
	if !found {
		return errors.New("la copia no contiene biblioteca.json")
	}
	os.MkdirAll(imagesDir(), 0o755)
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "imagenes/") || f.FileInfo().IsDir() {
			continue
		}
		name := filepath.Base(f.Name)
		if name == "." || strings.ContainsAny(name, `\/:`) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			continue
		}
		out, err := os.Create(filepath.Join(imagesDir(), name))
		if err == nil {
			io.Copy(out, io.LimitReader(r, 64<<20))
			out.Close()
		}
		r.Close()
	}
	if sess != nil { // las copias antiguas no lo traen: se conserva lo que hay
		sessMu.Lock()
		sessions = sess
		saveSessionsLocked()
		sessMu.Unlock()
	}
	dataMu.Lock()
	defer dataMu.Unlock()
	if d.Items == nil {
		d.Items = []Item{}
	}
	d.Settings.Welcomed = true
	data = d
	return saveLocked()
}
