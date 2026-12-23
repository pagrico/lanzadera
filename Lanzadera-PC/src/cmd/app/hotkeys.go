//go:build windows

package main

import (
	"strconv"
	"strings"
)

const (
	modAlt   = 0x1
	modCtrl  = 0x2
	modShift = 0x4
	modWin   = 0x8
)

var namedKeys = map[string]uint32{
	"espacio": 0x20, "space": 0x20,
	"enter": 0x0D, "intro": 0x0D,
	"tab": 0x09, "esc": 0x1B, "escape": 0x1B,
	"retroceso": 0x08, "backspace": 0x08,
	"insert": 0x2D, "insertar": 0x2D, "supr": 0x2E, "delete": 0x2E,
	"inicio": 0x24, "home": 0x24, "fin": 0x23, "end": 0x23,
	"repág": 0x21, "pageup": 0x21, "avpág": 0x22, "pagedown": 0x22,
	"izquierda": 0x25, "left": 0x25, "arriba": 0x26, "up": 0x26,
	"derecha": 0x27, "right": 0x27, "abajo": 0x28, "down": 0x28,
	"pausa": 0x13, "pause": 0x13, "imppant": 0x2C, "printscreen": 0x2C,
	"bloqdespl": 0x91, "scrolllock": 0x91,
	"num*": 0x6A, "num+": 0x6B, "num-": 0x6D, "num.": 0x6E, "num/": 0x6F,
	",": 0xBC, ".": 0xBE, "-": 0xBD, "+": 0xBB,
}

// ParseHotkey convierte "Ctrl+Alt+T" en modificadores + tecla virtual.
func ParseHotkey(s string) (mods uint32, vk uint32, ok bool) {
	parts := strings.Split(s, "+")
	// "Ctrl+Alt++" → la última tecla es '+'
	if strings.HasSuffix(s, "++") {
		parts = append(strings.Split(strings.TrimSuffix(s, "++"), "+"), "+")
	}
	for i, p := range parts {
		k := strings.ToLower(strings.TrimSpace(p))
		last := i == len(parts)-1
		switch k {
		case "ctrl", "control":
			mods |= modCtrl
			continue
		case "alt":
			mods |= modAlt
			continue
		case "shift", "mayús", "mayus":
			mods |= modShift
			continue
		case "win", "windows":
			mods |= modWin
			continue
		}
		if !last || vk != 0 {
			return 0, 0, false
		}
		switch {
		case len(k) == 1 && k[0] >= 'a' && k[0] <= 'z':
			vk = uint32(k[0]-'a') + 'A'
		case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
			vk = uint32(k[0])
		case strings.HasPrefix(k, "f") && len(k) > 1:
			n, err := strconv.Atoi(k[1:])
			if err != nil || n < 1 || n > 24 {
				return 0, 0, false
			}
			vk = 0x70 + uint32(n-1)
		case strings.HasPrefix(k, "num") && len(k) == 4 && k[3] >= '0' && k[3] <= '9':
			vk = 0x60 + uint32(k[3]-'0')
		default:
			v, found := namedKeys[k]
			if !found {
				return 0, 0, false
			}
			vk = v
		}
	}
	// Sin modificadores solo se permiten F1-F24 o Pausa, para no secuestrar letras.
	if vk == 0 || (mods == 0 && !(vk >= 0x70 && vk <= 0x87) && vk != 0x13) {
		return 0, 0, false
	}
	return mods, vk, true
}
