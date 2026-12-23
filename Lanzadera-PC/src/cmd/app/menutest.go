//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"lanzadera/internal/win"
)

// Prueba del menú rápido (--probar-menu [AnchoxAlto,...]): abre el menú en
// cada tamaño, guarda una captura al abrir y otra tras moverse con el
// «mando», y se cierra. Solo sirve para revisar el diseño.

const navTestMix = 190

// testMixer abre el mezclador, guarda su captura y comprueba con el audio
// real de Windows que cambiar el volumen y el silencio de un programa
// funciona (y lo deja todo como estaba).
func testMixer(tag string) {
	testCapture.Store("menu-" + tag + "-mezclador.png")
	sendNav(navTestMix)
	time.Sleep(2500 * time.Millisecond)
	apps, err := ListMixApps()
	qlog("mezclador: %d programas (error %v)", len(apps), err)
	for _, a := range apps {
		qlog("  · %s [%s] vol %d silencio %v sonando %v activo %v controlable %v", a.Name, a.Key, a.Volume, a.Muted, a.Playing, a.Active, a.Controlled)
	}
	for _, a := range apps {
		if !a.Controlled || a.System {
			continue
		}
		nv := a.Volume - 20
		if nv < 0 {
			nv = a.Volume + 20
		}
		e1 := SetMixApp(a.Key, nv, nil)
		after, _ := ListMixApps()
		got := -1
		for _, b := range after {
			if b.Key == a.Key {
				got = b.Volume
			}
		}
		m := !a.Muted
		e2 := SetMixApp(a.Key, -1, &m)
		after, _ = ListMixApps()
		gotM := false
		for _, b := range after {
			if b.Key == a.Key {
				gotM = b.Muted
			}
		}
		orig := a.Muted
		SetMixApp(a.Key, a.Volume, &orig)
		qlog("prueba real «%s»: volumen %d→%d (leído %d, error %v) · silencio %v→%v (leído %v, error %v) · restaurado", a.Name, a.Volume, nv, got, e1, a.Muted, m, gotM, e2)
		break
	}
	sendNav(navDown)
	time.Sleep(300 * time.Millisecond)
	sendNav(navDown)
	time.Sleep(1200 * time.Millisecond)
	testCapture.Store("menu-" + tag + "-mezclador-b.png")
	sendNav(navUp)
	time.Sleep(1500 * time.Millisecond)
	sendNav(navCancel)
	time.Sleep(800 * time.Millisecond)
}

var (
	testCapture atomic.Value // nombre del PNG que hay que guardar
	testSize    [2]int
)

func runMenuTest(sizes string) {
	list := [][2]int{{0, 0}}
	if sizes != "" {
		list = nil
		for _, s := range strings.Split(sizes, ",") {
			p := strings.SplitN(strings.TrimSpace(s), "x", 2)
			if len(p) != 2 {
				continue
			}
			w, _ := strconv.Atoi(p[0])
			h, _ := strconv.Atoi(p[1])
			if w > 200 && h > 200 {
				list = append(list, [2]int{w, h})
			}
		}
	}
	time.Sleep(1500 * time.Millisecond)
	for i, sz := range list {
		testSize = sz
		tag := fmt.Sprintf("%d", i+1)
		if sz[0] > 0 {
			tag = fmt.Sprintf("%dx%d", sz[0], sz[1])
		}
		testCapture.Store("menu-" + tag + "-a.png")
		toggleSelector()
		time.Sleep(2 * time.Second)
		testCapture.Store("menu-" + tag + "-b.png")
		for _, d := range []int{navDown, navDown, navRight, navDown} {
			sendNav(d)
			time.Sleep(150 * time.Millisecond)
		}
		time.Sleep(1500 * time.Millisecond)
		testCapture.Store("menu-" + tag + "-c.png")
		for _, d := range []int{navDown, navDown, navRight, navRight, navRight} {
			sendNav(d)
			time.Sleep(150 * time.Millisecond)
		}
		time.Sleep(1500 * time.Millisecond)
		if i == 0 {
			testMixer(tag)
		}
		toggleSelector()
		time.Sleep(800 * time.Millisecond)
	}
	win.ProcPostMessageW.Call(mainHwnd, wmQuitApp, 0, 0)
}

// runTestWatcher (--vigilar-pruebas) espera órdenes de prueba en la carpeta
// del ejecutable: cuando aparece «orden.txt» (primera línea: un .exe de esa
// misma carpeta; segunda: los tamaños), lo ejecuta con --probar-menu y
// escribe «hecho.txt» al terminar. Se cierra solo a las 3 horas.
func runTestWatcher() {
	dir := filepath.Dir(exePath)
	order := filepath.Join(dir, "orden.txt")
	end := time.Now().Add(3 * time.Hour)
	for time.Now().Before(end) {
		time.Sleep(time.Second)
		b, err := os.ReadFile(order)
		if err != nil {
			continue
		}
		os.Remove(order)
		lines := strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n")
		name := strings.TrimSpace(lines[0])
		if name == "" || strings.ContainsAny(name, `\/:`) || !strings.HasSuffix(strings.ToLower(name), ".exe") {
			continue
		}
		args := []string{"--probar-menu"}
		if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
			args = append(args, strings.TrimSpace(lines[1]))
		}
		cmd := exec.Command(filepath.Join(dir, name), args...)
		cmd.Dir = dir
		res := "ok"
		if err := cmd.Run(); err != nil {
			res = err.Error()
		}
		os.WriteFile(filepath.Join(dir, "hecho.txt"), []byte(name+" "+res+" "+time.Now().Format("15:04:05")), 0o644)
	}
}
