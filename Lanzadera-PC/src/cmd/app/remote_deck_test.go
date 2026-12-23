//go:build windows

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHotkeyKeys(t *testing.T) {
	for s, want := range map[string][]uint16{
		"Ctrl+Shift+M": {vkControl, vkShift, 'M'},
		"Win+Alt+R":    {vkMenu, vkLWin, 'R'},
		"F13":          {0x7C},
		"m":            {'M'},
		"Espacio":      {0x20},
		"+":            {0xBB},
	} {
		if got, err := hotkeyKeys(s); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v, quería %v", s, got, err, want)
		}
	}
	for _, s := range []string{"", "Ctrl+", "Ctrl", "A+B", "Ctrl+Nada", "hola"} {
		if got, err := hotkeyKeys(s); err == nil {
			t.Errorf("%q no debería valer: %v", s, got)
		}
	}
}

func TestDeckLimits(t *testing.T) {
	wait := func(ms string) deckStep { return deckStep{Do: "wait", Value: json.RawMessage(ms)} }
	if checkDeckSteps(nil) == nil || checkDeckSteps(make([]deckStep, deckMaxSteps+1)) == nil {
		t.Error("vacío o demasiado largo debería fallar")
	}
	if checkDeckSteps([]deckStep{wait("30001")}) == nil || checkDeckSteps([]deckStep{wait("-1")}) == nil {
		t.Error("espera fuera de rango")
	}
	if err := checkDeckSteps([]deckStep{wait("30000")}); err != nil {
		t.Error(err)
	}
	for _, u := range []string{"file:///C:/Windows/System32/calc.exe", "calc.exe", "javascript:alert(1)", "https://"} {
		if remoteOpenURL(u) == nil {
			t.Errorf("%s no debería abrirse", u)
		}
	}
	if _, err := setPowerTimer("restart", 5); err == nil {
		t.Error("solo apagar o suspender")
	}
}

// TestRemoteDeckHTTP recorre lo que usa la app 3.2 como lo haría un móvil:
// emparejar, datos en vivo, guardar el Deck, un botón y el temporizador.
func TestRemoteDeckHTTP(t *testing.T) {
	if !isPortable() {
		t.Skip("solo con -X lanzadera/cmd/app.portableBuild=1, para no tocar los datos instalados")
	}
	old := exePath
	defer func() { exePath = old }()
	exePath = filepath.Join(t.TempDir(), "Lanzadera.exe")
	os.MkdirAll(dataDir(), 0o755)
	LoadConfig()
	srv := httptest.NewServer(remoteMux())
	defer srv.Close()

	token := ""
	call := func(path, body string) (int, string) {
		method := http.MethodGet
		if body != "" {
			method = http.MethodPost
		}
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Lanzadera-Token", token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	want := func(path, body, part string) {
		t.Helper()
		if code, got := call(path, body); code != 200 || !strings.Contains(got, part) {
			t.Fatalf("%s %s: %d %s", path, body, code, got)
		}
	}
	for path, body := range map[string]string{"/r/live": "", "/r/deck": "", "/r/run": `{"steps":[{"do":"wait","value":1}]}`} {
		if code, got := call(path, body); code == 200 && strings.Contains(got, `"ok":true`) {
			t.Fatalf("%s responde sin emparejar: %s", path, got)
		}
	}
	remoteMu.Lock()
	remotePin, remotePinT, remotePinN = "123456", time.Now(), 0
	remoteMu.Unlock()
	_, got := call("/r/pair", `{"pin":"123456","device":"prueba"}`)
	var p struct{ Result struct{ Token string } }
	if json.Unmarshal([]byte(got), &p); len(p.Result.Token) < 32 {
		t.Fatal(got)
	}
	token = p.Result.Token

	want("/r/state", "", `"deck":true`)
	want("/r/live", "", `"micMuted":`)
	want("/r/deck", "", `"ok":true`)
	want("/r/deck", `{"v":1,"pages":[{"name":"Año"}]}`, `"ok":true`)
	want("/r/deck", "", `"name":"Año"`)
	want("/r/deck", `[1]`, `"ok":false`)
	want("/r/deck", "", `"name":"Año"`) // un Deck no válido no pisa el bueno
	want("/r/run", `{"steps":[]}`, `"ok":false`)
	want("/r/run", `{"steps":[{"do":"hotkey","value":"F24"}]}`, `"ok":true`)
	want("/r/run", `{"steps":[{"do":"mixer"}]}`, `"ok":true`)
	want("/r/run", `{"steps":[{"do":"wait","value":300},{"do":"wait","value":1}]}`, `"ok":true`)
	want("/r/run", `{"steps":[{"do":"wait","value":1},{"do":"wait","value":1}]}`, "en marcha")
	want("/r/action", `{"action":"powerTimer","value":{"action":"shutdown","minutes":600}}`, `"at":`)
	want("/r/live", "", `"action":"shutdown"`)
	want("/r/action", `{"action":"powerTimer","value":{"action":"shutdown","minutes":0}}`, `"ok":true`)
	want("/r/live", "", `"timer":null`)
	_, live := call("/r/live", "")
	t.Log(live)
}
