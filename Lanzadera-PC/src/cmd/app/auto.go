//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// Activación automática: cambia de modo al abrir un programa o al conectar
// (o encender) una pantalla, y opcionalmente vuelve al modo anterior después.

type autoState struct {
	modeID   string
	prevMode string
	kind     string // "proc" o "disp"
	names    []string
	display  string
	revert   bool
}

func splitNames(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		p = strings.ToLower(strings.TrimSpace(filepath.Base(strings.TrimSpace(p))))
		if p == "" || p == "." {
			continue
		}
		if filepath.Ext(p) == "" {
			p += ".exe"
		}
		out = append(out, p)
	}
	return out
}

func runningProcesses() map[string]bool {
	out := map[string]bool{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		out[strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))] = true
	}
	return out
}

// availableDisplays devuelve los IDs de las pantallas conectadas (activas o no).
func availableDisplays() map[string]bool {
	out := map[string]bool{}
	paths, _, err := queryConfig(qdcAllPaths)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, p := range paths {
		if p.Target.TargetAvailable == 0 {
			continue
		}
		k := monitorKey(p.Target.AdapterID, p.Target.ID)
		if seen[k] {
			continue
		}
		seen[k] = true
		_, dp, _ := targetName(p.Target.AdapterID, p.Target.ID)
		if dp == "" {
			dp = k
		}
		out[strings.ToLower(dp)] = true
	}
	return out
}

func anyRunning(procs map[string]bool, names []string) bool {
	for _, n := range names {
		if procs[n] {
			return true
		}
	}
	return false
}

func startAutoWatcher() {
	go func() {
		var prevProcs, prevDisps map[string]bool
		var active autoState
		for {
			time.Sleep(2 * time.Second)
			c := GetConfig()
			if !c.AutoSwitch || applying.Load() {
				if !c.AutoSwitch {
					prevProcs, prevDisps, active = nil, nil, autoState{}
				}
				continue
			}
			needProcs, needDisps := active.kind == "proc", active.kind == "disp"
			for _, m := range c.Modes {
				if m.AutoProcess != "" {
					needProcs = true
				}
				if m.AutoDisplay != "" {
					needDisps = true
				}
			}
			var procs, disps map[string]bool
			if needProcs {
				procs = runningProcesses()
			}
			if needDisps {
				disps = availableDisplays()
				if disps == nil { // error puntual: no sacar conclusiones
					continue
				}
			}

			// ¿Terminó lo que activó el modo automático?
			if active.modeID != "" {
				if c.LastMode != active.modeID {
					active = autoState{} // el usuario cambió de modo a mano
				} else if (active.kind == "proc" && procs != nil && !anyRunning(procs, active.names)) ||
					(active.kind == "disp" && disps != nil && !disps[active.display]) {
					prev := active.prevMode
					revert := active.revert
					active = autoState{}
					if revert && prev != "" {
						applyModeByKey(prev, srcAuto)
						c = GetConfig()
					}
				}
			}

			// ¿Hay que activar algún modo?
			if prevProcs != nil || prevDisps != nil {
			outer:
				for _, m := range c.Modes {
					if m.ID == c.LastMode {
						continue
					}
					if names := splitNames(m.AutoProcess); len(names) > 0 && procs != nil && prevProcs != nil {
						for _, n := range names {
							if procs[n] && !prevProcs[n] {
								active = autoState{modeID: m.ID, prevMode: c.LastMode, kind: "proc", names: names, revert: m.AutoRevert}
								applyModeByKey(m.ID, srcAuto)
								break outer
							}
						}
					}
					if m.AutoDisplay != "" && disps != nil && prevDisps != nil && disps[m.AutoDisplay] && !prevDisps[m.AutoDisplay] {
						// Dar un momento a Windows para que termine de detectar la pantalla.
						time.Sleep(1500 * time.Millisecond)
						active = autoState{modeID: m.ID, prevMode: c.LastMode, kind: "disp", display: m.AutoDisplay, revert: m.AutoRevert}
						applyModeByKey(m.ID, srcAuto)
						break outer
					}
				}
			}
			if procs != nil {
				prevProcs = procs
			}
			if disps != nil {
				prevDisps = disps
			}
		}
	}()
}
