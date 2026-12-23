//go:build windows

package main

// Mezclador de audio por aplicación (Core Audio): sesiones de audio de todas
// las salidas activas, agrupadas por programa, con su volumen y silencio
// reales (ISimpleAudioVolume) y si están sonando ahora (IAudioMeterInformation).

import (
	"errors"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

var (
	iidIAudioSessionManager2  = win.MustGUID("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	iidIAudioSessionControl2  = win.MustGUID("{BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}")
	iidISimpleAudioVolume     = win.MustGUID("{87CE5498-68D6-44E5-9215-6DA47EF883D8}")
	iidIAudioMeterInformation = win.MustGUID("{C02216F6-8C67-4B5B-9D00-D008E73E0064}")

	procGetFileVersionInfoSizeW = windows.NewLazySystemDLL("version.dll").NewProc("GetFileVersionInfoSizeW")
	procGetFileVersionInfoW     = windows.NewLazySystemDLL("version.dll").NewProc("GetFileVersionInfoW")
	procVerQueryValueW          = windows.NewLazySystemDLL("version.dll").NewProc("VerQueryValueW")
)

// MixApp es un programa con sonido (una o varias sesiones de audio).
type MixApp struct {
	Key        string // ruta del ejecutable en minúsculas, o "system"
	Name       string
	Path       string
	Volume     int // 0-100
	Muted      bool
	Playing    bool // está sonando ahora mismo
	Active     bool // alguna sesión activa
	Controlled bool // Windows deja cambiar su volumen
	System     bool
}

var (
	appNameMu    sync.Mutex
	appNameCache = map[string]string{}
)

func processPath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// friendlyAppName: la descripción del ejecutable («Google Chrome») o, si no
// tiene, su nombre sin «.exe».
func friendlyAppName(path string) string {
	appNameMu.Lock()
	defer appNameMu.Unlock()
	if n, ok := appNameCache[path]; ok {
		return n
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if d := fileDescription(path); d != "" {
		name = d
	}
	if r := []rune(name); len(r) > 0 {
		name = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	appNameCache[path] = name
	return name
}

func fileDescription(path string) string {
	p := win.Str(path)
	size, _, _ := procGetFileVersionInfoSizeW.Call(uintptr(unsafe.Pointer(p)), 0)
	if size == 0 || size > 4<<20 {
		return ""
	}
	data := make([]byte, size)
	if r, _, _ := procGetFileVersionInfoW.Call(uintptr(unsafe.Pointer(p)), 0, size, uintptr(unsafe.Pointer(&data[0]))); r == 0 {
		return ""
	}
	// Idiomas disponibles
	var tp uintptr
	var tl uint32
	sub := win.Str(`\VarFileInfo\Translation`)
	langs := []string{}
	if r, _, _ := procVerQueryValueW.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(sub)), uintptr(unsafe.Pointer(&tp)), uintptr(unsafe.Pointer(&tl))); r != 0 && tl >= 4 {
		for i := uint32(0); i+4 <= tl; i += 4 {
			lang := *(*uint16)(unsafe.Pointer(tp + uintptr(i)))
			cp := *(*uint16)(unsafe.Pointer(tp + uintptr(i) + 2))
			langs = append(langs, hex4(lang)+hex4(cp))
		}
	}
	langs = append(langs, "040904B0", "040904E4", "0C0A04B0")
	for _, l := range langs {
		var vp uintptr
		var vl uint32
		q := win.Str(`\StringFileInfo\` + l + `\FileDescription`)
		if r, _, _ := procVerQueryValueW.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&vp)), uintptr(unsafe.Pointer(&vl))); r != 0 && vl > 1 {
			s := strings.TrimSpace(win.GoStr(vp))
			if s != "" {
				return s
			}
		}
	}
	return ""
}

func hex4(v uint16) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[v>>12&15], d[v>>8&15], d[v>>4&15], d[v&15]})
}

// forEachSession recorre las sesiones de audio de todas las salidas activas.
// f recibe el control de la sesión (IAudioSessionControl2), su volumen
// (ISimpleAudioVolume, 0 si no se puede) y su medidor (0 si no hay).
func forEachSession(f func(ctl2, vol, meter uintptr)) error {
	return withCOM(func() error {
		en, err := win.CoCreate(&clsidMMDeviceEnumerator, &iidIMMDeviceEnumerator)
		if err != nil {
			return err
		}
		defer win.Release(en)
		var coll uintptr
		if hr := win.ComCall(en, 3, eRender, deviceStateActive, uintptr(unsafe.Pointer(&coll))); int32(hr) < 0 {
			return win.HRErr("EnumAudioEndpoints", hr)
		}
		defer win.Release(coll)
		var n uint32
		win.ComCall(coll, 3, uintptr(unsafe.Pointer(&n)))
		for i := uint32(0); i < n; i++ {
			var dev uintptr
			if hr := win.ComCall(coll, 4, uintptr(i), uintptr(unsafe.Pointer(&dev))); int32(hr) < 0 || dev == 0 {
				continue
			}
			var mgr uintptr
			hr := win.ComCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioSessionManager2)), win.CLSCTX_ALL, 0, uintptr(unsafe.Pointer(&mgr)))
			win.Release(dev)
			if int32(hr) < 0 || mgr == 0 {
				continue
			}
			var se uintptr
			if hr := win.ComCall(mgr, 5, uintptr(unsafe.Pointer(&se))); int32(hr) >= 0 && se != 0 {
				var cnt int32
				win.ComCall(se, 3, uintptr(unsafe.Pointer(&cnt)))
				for k := int32(0); k < cnt; k++ {
					var ctl uintptr
					if hr := win.ComCall(se, 4, uintptr(k), uintptr(unsafe.Pointer(&ctl))); int32(hr) < 0 || ctl == 0 {
						continue
					}
					var ctl2, vol, meter uintptr
					win.ComCall(ctl, 0, uintptr(unsafe.Pointer(&iidIAudioSessionControl2)), uintptr(unsafe.Pointer(&ctl2)))
					win.ComCall(ctl, 0, uintptr(unsafe.Pointer(&iidISimpleAudioVolume)), uintptr(unsafe.Pointer(&vol)))
					win.ComCall(ctl, 0, uintptr(unsafe.Pointer(&iidIAudioMeterInformation)), uintptr(unsafe.Pointer(&meter)))
					if ctl2 != 0 {
						f(ctl2, vol, meter)
						win.Release(ctl2)
					}
					if vol != 0 {
						win.Release(vol)
					}
					if meter != 0 {
						win.Release(meter)
					}
					win.Release(ctl)
				}
				win.Release(se)
			}
			win.Release(mgr)
		}
		return nil
	})
}

// sessionKey identifica el programa de una sesión ("" = no se muestra).
func sessionKey(ctl2 uintptr) (key, path string, system bool) {
	if hr := win.ComCall(ctl2, 15); hr == 0 { // IsSystemSoundsSession → S_OK
		return "system", "", true
	}
	var state int32
	win.ComCall(ctl2, 3, uintptr(unsafe.Pointer(&state)))
	if state == 2 { // caducada
		return "", "", false
	}
	var pid uint32
	win.ComCall(ctl2, 14, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return "", "", false
	}
	path = processPath(pid)
	if path == "" {
		return "", "", false
	}
	return strings.ToLower(path), path, false
}

// ListMixApps devuelve los programas con sesión de audio, agrupados.
func ListMixApps() ([]MixApp, error) {
	byKey := map[string]*MixApp{}
	var order []string
	err := forEachSession(func(ctl2, vol, meter uintptr) {
		key, path, system := sessionKey(ctl2)
		if key == "" {
			return
		}
		a := byKey[key]
		if a == nil {
			a = &MixApp{Key: key, Path: path, System: system, Muted: true, Volume: -1}
			if system {
				a.Name = "Sonidos del sistema"
			} else {
				a.Name = friendlyAppName(path)
			}
			byKey[key] = a
			order = append(order, key)
		}
		var state int32
		win.ComCall(ctl2, 3, uintptr(unsafe.Pointer(&state)))
		if state == 1 {
			a.Active = true
		}
		if vol != 0 {
			var lv float32
			var m int32
			if win.ComCall(vol, 4, uintptr(unsafe.Pointer(&lv))) == 0 && win.ComCall(vol, 6, uintptr(unsafe.Pointer(&m))) == 0 {
				a.Controlled = true
				v := int(math.Round(float64(lv) * 100))
				if v > a.Volume {
					a.Volume = v
				}
				if m == 0 {
					a.Muted = false
				}
			}
		}
		if meter != 0 {
			var pk float32
			if win.ComCall(meter, 3, uintptr(unsafe.Pointer(&pk))) == 0 && pk > 0.005 {
				a.Playing = true
			}
		}
	})
	out := make([]MixApp, 0, len(order))
	for _, k := range order {
		a := byKey[k]
		if !a.Controlled {
			a.Muted = false
			if a.Volume < 0 {
				a.Volume = 0
			}
		}
		out = append(out, *a)
	}
	// Orden estable: primero los que suenan/activos, luego por nombre; el
	// sistema al final.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].System != out[j].System {
			return !out[i].System
		}
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, err
}

// SetMixApp cambia el volumen (0-100, o -1 para no tocarlo) y/o el silencio
// (nil para no tocarlo) de todas las sesiones de un programa.
func SetMixApp(key string, volume int, mute *bool) error {
	done, failed := 0, 0
	err := forEachSession(func(ctl2, vol, meter uintptr) {
		k, _, _ := sessionKey(ctl2)
		if k != key {
			return
		}
		if vol == 0 {
			failed++
			return
		}
		ok := true
		if volume >= 0 {
			lv := math.Float32bits(float32(math.Max(0, math.Min(100, float64(volume)))) / 100)
			if win.ComCall(vol, 3, uintptr(lv), 0) != 0 { // SetMasterVolume
				ok = false
			}
		}
		if mute != nil {
			m := uintptr(0)
			if *mute {
				m = 1
			}
			if win.ComCall(vol, 5, m, 0) != 0 { // SetMute
				ok = false
			}
		}
		if ok {
			done++
		} else {
			failed++
		}
	})
	if err != nil {
		return err
	}
	if done == 0 {
		if failed > 0 {
			return errors.New("Windows no deja cambiar el volumen de este programa")
		}
		return errors.New("este programa ya no tiene sonido")
	}
	return nil
}

// SetMasterMute silencia o activa la salida predeterminada.
func SetMasterMute(m bool) error {
	return withEndpointVolume("", eRender, func(vol uintptr) error {
		v := uintptr(0)
		if m {
			v = 1
		}
		return win.HRErr("silencio", win.ComCall(vol, 14, v, 0))
	})
}

// --- Iconos de los programas ---------------------------------------------------

var (
	procPrivateExtractIconsW = win.User32.NewProc("PrivateExtractIconsW")
	procDestroyIcon          = win.User32.NewProc("DestroyIcon")
)

// exeIcon extrae el icono de un ejecutable al tamaño pedido (HICON; 0 si no).
func exeIcon(path string, size int) uintptr {
	if path == "" {
		return 0
	}
	var hi uintptr
	var id uint32
	p := win.Str(path)
	n, _, _ := procPrivateExtractIconsW.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(size), uintptr(size),
		uintptr(unsafe.Pointer(&hi)), uintptr(unsafe.Pointer(&id)), 1, 0)
	if n == 0 || n == 0xFFFFFFFF || hi == 0 {
		return 0
	}
	return hi
}
