//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

// Actualizaciones: las versiones se publican en GitHub Releases. Lanzadera
// pregunta por la última, y solo cuando el usuario lo pide la descarga,
// comprueba su SHA-256 y la instala.

const (
	assetInstaller = "Instalar-Lanzadera.exe"
	assetPortable  = "Lanzadera-portable.exe"
	maxUpdateSize  = 200 << 20
)

// Variables para poder probarlo sin GitHub.
var (
	updateAPI       = "https://api.github.com/repos/pagrico/lanzadera/releases/latest"
	updateDownloads = "https://github.com/pagrico/lanzadera/releases/download/"
)

// UpdateInfo es lo que enseña Ajustes › Actualizaciones.
type UpdateInfo struct {
	Latest    string `json:"latest"`
	Newer     bool   `json:"newer"`
	Date      string `json:"date"`
	Notes     string `json:"notes"`
	Size      int64  `json:"size"`
	CheckedAt int64  `json:"checkedAt"`
	Phase     string `json:"phase"` // "" | checking | downloading | installing
	Progress  int    `json:"progress"`
	Error     string `json:"error"`

	url, sha string
}

type ghRelease struct {
	Tag    string `json:"tag_name"`
	Body   string `json:"body"`
	Date   string `json:"published_at"`
	Assets []struct {
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
		URL    string `json:"browser_download_url"`
	} `json:"assets"`
}

var (
	updMu sync.Mutex
	upd   UpdateInfo
)

func updateInfo() UpdateInfo {
	updMu.Lock()
	defer updMu.Unlock()
	return upd
}

// setUpdate cambia el estado y avisa a la interfaz.
func setUpdate(f func(*UpdateInfo)) UpdateInfo {
	updMu.Lock()
	f(&upd)
	u := upd
	updMu.Unlock()
	emit("__onUpdate", u)
	return u
}

// beginUpdate reserva la fase si no hay otra en marcha.
func beginUpdate(phase string) bool {
	ok := false
	setUpdate(func(u *UpdateInfo) {
		if ok = u.Phase == ""; ok {
			u.Phase, u.Progress, u.Error = phase, 0, ""
		}
	})
	return ok
}

// newerVersion: ¿a es posterior a b? Compara "1.2.3" número a número.
func newerVersion(a, b string) bool {
	var x, y [3]int
	fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2])
	fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// readRelease elige el archivo que corresponde a esta Lanzadera.
func readRelease(r ghRelease, asset string) (UpdateInfo, error) {
	u := UpdateInfo{Latest: strings.TrimPrefix(r.Tag, "v"), Date: r.Date, Notes: r.Body}
	if u.Latest == "" {
		return u, errors.New("GitHub no ha devuelto ninguna versión")
	}
	if u.Newer = newerVersion(u.Latest, AppVersion); !u.Newer {
		return u, nil
	}
	for _, a := range r.Assets {
		sha, ok := strings.CutPrefix(a.Digest, "sha256:")
		if a.Name == asset && ok && len(sha) == 64 && a.Size > 0 && a.Size <= maxUpdateSize && strings.HasPrefix(a.URL, updateDownloads) {
			u.url, u.sha, u.Size = a.URL, sha, a.Size
			return u, nil
		}
	}
	return u, fmt.Errorf("la versión %s todavía no tiene su descarga lista", u.Latest)
}

func checkUpdate() UpdateInfo {
	if !beginUpdate("checking") {
		return updateInfo()
	}
	asset := assetInstaller
	if isPortable() {
		asset = assetPortable
	}
	var r ghRelease
	var n UpdateInfo
	err := getJSON(updateAPI, map[string]string{"Accept": "application/vnd.github+json"}, &r)
	if err == nil {
		n, err = readRelease(r, asset)
	}
	return setUpdate(func(u *UpdateInfo) {
		if err != nil {
			u.Phase, u.Error = "", err.Error()
			return
		}
		n.CheckedAt = time.Now().Unix()
		*u = n
	})
}

// installUpdate descarga la versión nueva, la comprueba y la pone en marcha.
func installUpdate() error {
	u := updateInfo()
	if !u.Newer || u.url == "" {
		return errors.New("no hay ninguna versión nueva")
	}
	if !beginUpdate("downloading") {
		return errors.New("ya hay una actualización en marcha")
	}
	go func() {
		if err := runUpdate(u); err != nil {
			setUpdate(func(u *UpdateInfo) { u.Phase, u.Error = "", err.Error() })
		}
	}()
	return nil
}

func runUpdate(u UpdateInfo) error {
	path := exePath + ".nueva"
	if !isPortable() {
		dir, err := os.MkdirTemp("", "Lanzadera-actualizar-")
		if err != nil {
			return err
		}
		path = filepath.Join(dir, assetInstaller)
	}
	f, err := downloadUpdate(u, path)
	if err != nil {
		os.Remove(path)
		return err
	}
	setUpdate(func(u *UpdateInfo) { u.Phase, u.Progress = "installing", 100 })
	s := GetSettings()
	s.PendingUpdate = u.Latest
	if isFullscreen() {
		s.PendingUpdate += "|tv"
	}
	SaveSettings(s)

	if !isPortable() {
		// El instalador cierra Lanzadera, la sustituye y la vuelve a abrir.
		// El archivo sigue bloqueado hasta que arranca: nadie puede cambiarlo.
		h, err := runElevated(path, "/actualizar /silencioso", windows.SW_SHOWNORMAL)
		f.Close()
		if err != nil {
			return err
		}
		if h != 0 {
			defer windows.CloseHandle(h)
			windows.WaitForSingleObject(h, 60000)
		}
		// Si se llega aquí, el instalador terminó sin cerrar Lanzadera.
		return errors.New("no se pudo completar la instalación")
	}

	f.Close()
	if err := swapExe(path, exePath); err != nil {
		return err
	}
	cmd := exec.Command(exePath, strings.Fields(argRestarted+" "+restartViewArgs())...)
	if err := cmd.Start(); err != nil {
		os.Remove(exePath)
		os.Rename(exePath+".anterior", exePath)
		return fmt.Errorf("la versión nueva no se pudo abrir: %v", err)
	}
	win.ProcPostMessageW.Call(mainHwnd, wmQuitApp, 0, 0)
	return nil
}

// swapExe pone el programa nuevo en el sitio del actual, que Windows deja
// renombrar aunque esté abierto. Si algo falla, todo queda como estaba.
func swapExe(newPath, exe string) error {
	old := exe + ".anterior"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(newPath)
		return fmt.Errorf("no se pudo sustituir el programa: %v", err)
	}
	if err := os.Rename(newPath, exe); err != nil {
		os.Rename(old, exe)
		os.Remove(newPath)
		return fmt.Errorf("no se pudo sustituir el programa: %v", err)
	}
	return nil
}

// downloadUpdate guarda el archivo y lo devuelve abierto y bloqueado contra
// cambios, después de comprobar que es exactamente el publicado.
func downloadUpdate(u UpdateInfo, path string) (*os.File, error) {
	resp, err := (&http.Client{Timeout: 15 * time.Minute}).Get(u.url)
	if err != nil {
		return nil, errors.New("sin conexión a internet o el servidor no responde")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("el servidor respondió %d", resp.StatusCode)
	}
	out, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("no se pudo guardar la descarga: %v", err)
	}
	_, err = io.Copy(out, io.TeeReader(io.LimitReader(resp.Body, u.Size+1), &progressWriter{total: u.Size}))
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return nil, errors.New("la descarga se ha cortado; vuelve a intentarlo")
	}

	h, err := windows.CreateFile(win.Str(path), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("no se pudo comprobar la descarga: %v", err)
	}
	f := os.NewFile(uintptr(h), path)
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil || hex.EncodeToString(sum.Sum(nil)) != strings.ToLower(u.sha) {
		f.Close()
		return nil, errors.New("la descarga no coincide con la publicada; no se ha instalado nada")
	}
	return f, nil
}

type progressWriter struct{ done, total int64 }

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if pct := int(p.done * 100 / p.total); pct <= 100 && pct != updateInfo().Progress {
		setUpdate(func(u *UpdateInfo) { u.Progress = pct })
	}
	return len(b), nil
}

// finishedUpdate dice, una sola vez, que se acaba de estrenar esta versión y
// si antes estaba a pantalla completa.
func finishedUpdate() (version string, tv bool) {
	s := GetSettings()
	v, view, _ := strings.Cut(s.PendingUpdate, "|")
	if v != AppVersion {
		return "", false
	}
	s.PendingUpdate = ""
	SaveSettings(s)
	return v, view == "tv"
}

// startUpdateWatcher borra los restos de la actualización anterior y busca
// versiones nuevas al arrancar y dos veces al día.
func startUpdateWatcher() {
	go func() {
		time.Sleep(20 * time.Second)
		os.Remove(exePath + ".anterior")
		os.Remove(exePath + ".nueva")
		old, _ := filepath.Glob(filepath.Join(os.TempDir(), "Lanzadera-actualizar-*"))
		for _, d := range old {
			os.RemoveAll(d)
		}
		for {
			if !GetSettings().NoUpdateCheck {
				checkUpdate()
			}
			time.Sleep(12 * time.Hour)
		}
	}()
}
