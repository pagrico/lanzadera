//go:build windows

package main

import (
	"errors"
	"math"
	"runtime"
	"unsafe"

	"lanzadera/internal/win"

	"golang.org/x/sys/windows"
)

var (
	clsidMMDeviceEnumerator = win.MustGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnumerator  = win.MustGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	clsidPolicyConfig       = win.MustGUID("{870AF99C-171D-4F9E-AF0D-E63DF40C2BC9}")
	iidIPolicyConfig        = win.MustGUID("{F8679F50-850A-41CF-9C72-430F290290C8}")
	iidIPolicyConfigVista   = win.MustGUID("{568B9108-44BF-40B4-9006-86AFE5B5A620}")

	pkeyDeviceFriendlyName = propertyKey{win.MustGUID("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14}

	procPropVariantClear = win.Ole32.NewProc("PropVariantClear")
)

type propertyKey struct {
	Fmtid windows.GUID
	Pid   uint32
}

type propVariant struct {
	Vt   uint16
	R1   uint16
	R2   uint16
	R3   uint16
	Val  uintptr
	Val2 uintptr
}

const (
	eRender           = 0
	eCapture          = 1
	deviceStateActive = 1
	vtLPWSTR          = 31
)

// AudioDevice es un dispositivo de audio de Windows.
type AudioDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// withCOM ejecuta f en un hilo con COM inicializado.
func withCOM(f func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		win.CoInit(win.COINIT_MULTITHREADED)
		done <- f()
	}()
	return <-done
}

func listAudio(flow uintptr) ([]AudioDevice, error) {
	var out []AudioDevice
	err := withCOM(func() error {
		en, err := win.CoCreate(&clsidMMDeviceEnumerator, &iidIMMDeviceEnumerator)
		if err != nil {
			return err
		}
		defer win.Release(en)

		defID := ""
		var def uintptr
		if hr := win.ComCall(en, 4, flow, 0, uintptr(unsafe.Pointer(&def))); int32(hr) >= 0 && def != 0 {
			defID = deviceID(def)
			win.Release(def)
		}

		var coll uintptr
		hr := win.ComCall(en, 3, flow, deviceStateActive, uintptr(unsafe.Pointer(&coll)))
		if err := win.HRErr("EnumAudioEndpoints", hr); err != nil {
			return err
		}
		defer win.Release(coll)
		var n uint32
		win.ComCall(coll, 3, uintptr(unsafe.Pointer(&n)))
		for i := uint32(0); i < n; i++ {
			var dev uintptr
			if hr := win.ComCall(coll, 4, uintptr(i), uintptr(unsafe.Pointer(&dev))); int32(hr) < 0 {
				continue
			}
			id := deviceID(dev)
			name := deviceName(dev)
			win.Release(dev)
			if name == "" {
				name = "Dispositivo de audio"
			}
			out = append(out, AudioDevice{ID: id, Name: name, Default: id == defID})
		}
		return nil
	})
	return out, err
}

func deviceID(dev uintptr) string {
	var p uintptr
	if hr := win.ComCall(dev, 5, uintptr(unsafe.Pointer(&p))); int32(hr) < 0 || p == 0 {
		return ""
	}
	s := win.GoStr(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

func deviceName(dev uintptr) string {
	var store uintptr
	if hr := win.ComCall(dev, 4, 0 /*STGM_READ*/, uintptr(unsafe.Pointer(&store))); int32(hr) < 0 || store == 0 {
		return ""
	}
	defer win.Release(store)
	var pv propVariant
	if hr := win.ComCall(store, 5, uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)), uintptr(unsafe.Pointer(&pv))); int32(hr) < 0 {
		return ""
	}
	defer procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	if pv.Vt != vtLPWSTR {
		return ""
	}
	return win.GoStr(pv.Val)
}

// ListOutputs devuelve altavoces, auriculares, TV (HDMI)...
func ListOutputs() ([]AudioDevice, error) { return listAudio(eRender) }

// ListInputs devuelve micrófonos.
func ListInputs() ([]AudioDevice, error) { return listAudio(eCapture) }

// SetDefaultAudio establece el dispositivo predeterminado para todos los usos
// (multimedia, consola y comunicaciones).
func SetDefaultAudio(id string) error {
	if id == "" {
		return nil
	}
	return withCOM(func() error {
		pc, err := win.CoCreate(&clsidPolicyConfig, &iidIPolicyConfig)
		idx := 13
		if err != nil {
			pc, err = win.CoCreate(&clsidPolicyConfig, &iidIPolicyConfigVista)
			idx = 12
			if err != nil {
				return errors.New("no se pudo acceder a la configuración de audio de Windows")
			}
		}
		defer win.Release(pc)
		for role := uintptr(0); role < 3; role++ {
			hr := win.ComCall(pc, idx, win.StrP(id), role)
			if int32(hr) < 0 {
				return win.HRErr("no se pudo cambiar el audio", hr)
			}
		}
		return nil
	})
}

var (
	iidIAudioEndpointVolume = win.MustGUID("{5CDF2C82-841E-4546-9722-0CF74078229A}")
)

// withEndpointVolume abre el control de volumen de un dispositivo (o del
// predeterminado de ese tipo si id está vacío).
func withEndpointVolume(id string, flow uintptr, f func(vol uintptr) error) error {
	return withCOM(func() error {
		en, err := win.CoCreate(&clsidMMDeviceEnumerator, &iidIMMDeviceEnumerator)
		if err != nil {
			return err
		}
		defer win.Release(en)
		var dev uintptr
		var hr uintptr
		if id != "" {
			hr = win.ComCall(en, 5, win.StrP(id), uintptr(unsafe.Pointer(&dev))) // GetDevice
		} else {
			hr = win.ComCall(en, 4, flow, 0, uintptr(unsafe.Pointer(&dev))) // GetDefaultAudioEndpoint
		}
		if int32(hr) < 0 || dev == 0 {
			return errors.New("dispositivo no encontrado")
		}
		defer win.Release(dev)
		var vol uintptr
		hr = win.ComCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), win.CLSCTX_ALL, 0, uintptr(unsafe.Pointer(&vol))) // Activate
		if int32(hr) < 0 || vol == 0 {
			return errors.New("sin control de volumen")
		}
		defer win.Release(vol)
		return f(vol)
	})
}

// SetVolume pone el volumen maestro (0-100) de una salida.
func SetVolume(id string, percent int) error {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	return withEndpointVolume(id, eRender, func(vol uintptr) error {
		// El float32 viaja en XMM1; Go copia los argumentos también a los registros XMM.
		level := math.Float32bits(float32(percent) / 100)
		if hr := win.ComCall(vol, 7, uintptr(level), 0); int32(hr) < 0 { // SetMasterVolumeLevelScalar
			return win.HRErr("volumen", hr)
		}
		if percent > 0 {
			win.ComCall(vol, 14, 0, 0) // SetMute(FALSE)
		}
		return nil
	})
}

// SetMicMute silencia o activa un micrófono (o el predeterminado).
func SetMicMute(id string, mute bool) error {
	return withEndpointVolume(id, eCapture, func(vol uintptr) error {
		v := uintptr(0)
		if mute {
			v = 1
		}
		return win.HRErr("micrófono", win.ComCall(vol, 14, v, 0))
	})
}

// GetVolume lee el volumen maestro (0-100) de una salida.
func GetVolume(id string) (int, error) {
	var out int
	err := withEndpointVolume(id, eRender, func(vol uintptr) error {
		var f float32
		if hr := win.ComCall(vol, 9, uintptr(unsafe.Pointer(&f))); int32(hr) < 0 { // GetMasterVolumeLevelScalar
			return win.HRErr("volumen", hr)
		}
		out = int(f*100 + 0.5)
		return nil
	})
	return out, err
}
