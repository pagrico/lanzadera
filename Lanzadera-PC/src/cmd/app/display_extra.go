//go:build windows

package main

import (
	"fmt"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Escala (DPI) por pantalla. Windows no lo documenta; es la misma llamada que
// usa Configuración > Pantalla > Escala. Los valores son relativos a la escala
// recomendada de cada monitor.

var dpiValues = []int{100, 125, 150, 175, 200, 225, 250, 300, 350, 400, 450, 500}

const (
	devInfoGetDPIScale = 0xFFFFFFFD // -3
	devInfoSetDPIScale = 0xFFFFFFFC // -4
	devInfoGetAdvColor = 9
	devInfoSetAdvColor = 10
)

type dpiScaleGet struct {
	Header deviceInfoHeader
	MinRel int32
	CurRel int32
	MaxRel int32
}

type dpiScaleSet struct {
	Header deviceInfoHeader
	Rel    int32
}

func getScale(adapter luid, src uint32) (int, []int) {
	var g dpiScaleGet
	g.Header.Type = devInfoGetDPIScale
	g.Header.Size = uint32(unsafe.Sizeof(g))
	g.Header.AdapterID = adapter
	g.Header.ID = src
	r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&g)))
	if r != 0 {
		return 0, nil
	}
	rec := int(-g.MinRel) // índice de la escala recomendada
	cur := int(g.CurRel)
	if cur < int(g.MinRel) {
		cur = int(g.MinRel)
	}
	if cur > int(g.MaxRel) {
		cur = int(g.MaxRel)
	}
	idx := func(rel int) int {
		i := rec + rel
		if i < 0 {
			i = 0
		}
		if i >= len(dpiValues) {
			i = len(dpiValues) - 1
		}
		return i
	}
	var opts []int
	for rel := int(g.MinRel); rel <= int(g.MaxRel); rel++ {
		opts = append(opts, dpiValues[idx(rel)])
	}
	return dpiValues[idx(cur)], opts
}

func setScale(adapter luid, src uint32, percent int) error {
	var g dpiScaleGet
	g.Header.Type = devInfoGetDPIScale
	g.Header.Size = uint32(unsafe.Sizeof(g))
	g.Header.AdapterID = adapter
	g.Header.ID = src
	if r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&g))); r != 0 {
		return fmt.Errorf("no disponible (%d)", r)
	}
	target := -1
	for i, v := range dpiValues {
		if v == percent {
			target = i
		}
	}
	if target < 0 {
		return fmt.Errorf("valor %d%% no válido", percent)
	}
	rel := int32(target) + g.MinRel // target - recomendado
	if rel < g.MinRel || rel > g.MaxRel {
		return fmt.Errorf("%d%% no está permitido en esta pantalla", percent)
	}
	var s dpiScaleSet
	s.Header.Type = devInfoSetDPIScale
	s.Header.Size = uint32(unsafe.Sizeof(s))
	s.Header.AdapterID = adapter
	s.Header.ID = src
	s.Rel = rel
	if r, _, _ := procDisplayConfigSetDevInfo.Call(uintptr(unsafe.Pointer(&s))); r != 0 {
		return fmt.Errorf("Windows lo rechazó (%d)", r)
	}
	return nil
}

// ---------------------------------------------------------------------------
// HDR ("color avanzado")

type advColorGet struct {
	Header        deviceInfoHeader
	Value         uint32
	ColorEncoding uint32
	BitsPerColor  uint32
}

type advColorSet struct {
	Header deviceInfoHeader
	Value  uint32
}

func getHDR(adapter luid, target uint32) (supported, enabled bool) {
	var g advColorGet
	g.Header.Type = devInfoGetAdvColor
	g.Header.Size = uint32(unsafe.Sizeof(g))
	g.Header.AdapterID = adapter
	g.Header.ID = target
	if r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&g))); r != 0 {
		return false, false
	}
	supported = g.Value&0x1 != 0 && g.Value&0x8 == 0 // admitido y no forzado a desactivado
	enabled = g.Value&0x2 != 0
	return
}

func setHDR(adapter luid, target uint32, on bool) error {
	var s advColorSet
	s.Header.Type = devInfoSetAdvColor
	s.Header.Size = uint32(unsafe.Sizeof(s))
	s.Header.AdapterID = adapter
	s.Header.ID = target
	if on {
		s.Value = 1
	}
	if r, _, _ := procDisplayConfigSetDevInfo.Call(uintptr(unsafe.Pointer(&s))); r != 0 {
		return fmt.Errorf("Windows lo rechazó (%d)", r)
	}
	return nil
}
