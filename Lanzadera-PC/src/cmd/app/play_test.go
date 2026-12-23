//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSteamPlay(t *testing.T) {
	got := parseSteamPlay(`"UserLocalConfigStore"
{
	"apps" { "99" { "Playtime" "7" } }
	"Software" { "Valve" { "Steam" {
		"nota" "una llave { y comillas \" dentro"
		"apps" {
			"620" { "LastPlayed" "1700000000" "Playtime" "90" "cloud" { "last_sync_state" "synchronized" } }
			"730" { "LastPlayed" "0" }
		}
	} } }
}`)
	if len(got) != 1 || got[620] != (steamTime{5400, 1700000000}) {
		t.Fatalf("horas mal leídas: %v", got)
	}
}

func TestParseAchievements(t *testing.T) {
	a, err := parseAchievements([]byte(`[["badge",null],["achievements",{"version":2,"data":{
		"vecHighlight":[{"strID":"a","strName":"A","bAchieved":true,"rtUnlocked":5,"strImage":"javascript:x"},{"strID":"b","strName":"B","bAchieved":true,"rtUnlocked":9}],
		"vecAchievedHidden":[{"strID":"a","strName":"A","bAchieved":true}],
		"vecUnachieved":[{"strID":"c","strName":"C","flAchieved":1},{"strID":"d","strName":"D","flAchieved":50}],"nTotal":4,"nAchieved":2}}]]`))
	order := ""
	for _, x := range a.List {
		order += x.Name
	}
	if err != nil || a.Total != 4 || a.Done != 2 || order != "BADC" || a.List[1].Icon != "" {
		t.Fatalf("%v %+v", err, a)
	}
	if _, err := parseAchievements([]byte("{}")); err == nil {
		t.Fatal("debe avisar de un formato desconocido")
	}
}

func TestSharedDir(t *testing.T) {
	for d, want := range map[string]bool{`C:\`: true, `D:\`: true, os.Getenv("WINDIR") + `\System32`: true,
		os.Getenv("ProgramFiles"): true, os.Getenv("USERPROFILE") + `\Desktop`: true, `D:\Hitman 3`: false} {
		if sharedDir(d) != want {
			t.Errorf("%s: %v", d, !want)
		}
	}
}

// TestSesiones: borrar las estadísticas de un juego no toca las de otro y lo
// que ya contaba Steam no vuelve a aparecer.
func TestSesiones(t *testing.T) {
	if !isPortable() {
		t.Skip("solo con -X lanzadera/cmd/app.portableBuild=1, para no tocar los datos instalados")
	}
	old := exePath
	defer func() { exePath = old }()
	exePath = filepath.Join(t.TempDir(), "Lanzadera.exe")
	os.MkdirAll(dataDir(), 0o755)
	data = Data{Items: []Item{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}}
	loadSessions()
	addPlay("a", 100, 60)
	addPlay("a", 100, 30)
	addPlay("b", 200, 40)
	if s := getSessions(); len(s) != 2 || s[0].Secs != 90 {
		t.Fatalf("%+v", s)
	}
	resetStats("a")
	loadSessions()
	a, _ := FindItem("a")
	b, _ := FindItem("b")
	if s := getSessions(); len(s) != 1 || s[0].ID != "b" || a.PlaySeconds != 0 || b.PlaySeconds != 40 {
		t.Fatalf("%+v %+v %+v", s, a, b)
	}
	if raw, _ := json.Marshal(getSessions()); string(raw) == "null" {
		t.Fatal("la interfaz espera una lista")
	}
}

// TestVigilarCarpeta: el propio ejecutable de la prueba vive en su carpeta.
func TestVigilarCarpeta(t *testing.T) {
	exe, _ := os.Executable()
	if !anyProcessUnder(strings.ToLower(filepath.Dir(exe)) + `\`) {
		t.Fatal("no encuentra un proceso que está en marcha")
	}
	if anyProcessUnder(strings.ToLower(t.TempDir()) + `\`) {
		t.Fatal("encuentra procesos en una carpeta vacía")
	}
	if r := gameRoot(Item{Kind: "exe", Target: exe}); !strings.HasPrefix(strings.ToLower(exe), r) || r == "" {
		t.Fatalf("carpeta del juego: %q", r)
	}
}

func TestParseGameInfo(t *testing.T) {
	b := []byte(`{"7":{"success":true,"data":{"name":"Juego","short_description":"T&uacute; y yo","developers":["A","B"],
		"genres":[{"description":"Indie"}],"release_date":{"date":"1 ENE 2026"},"screenshots":[{"path_thumbnail":"http://x","path_full":"http://x"},{"path_thumbnail":"https://m","path_full":"https://g"}],
		"movies":[{"thumbnail":"p","hls_h264":"https://v.m3u8"}]}}}`)
	g, err := parseGameInfo(7, b)
	if err != nil || g.About != "Tú y yo" || g.Developer != "A, B" || g.Trailer != "https://v.m3u8" || len(g.Shots) != 1 || g.Shots[0].Full != "https://g" {
		t.Fatalf("ficha mal leída: %+v %v", g, err)
	}
	for _, malo := range []string{`{"7":{"success":false}}`, `null`, `<html>`, `{"8":{"success":true,"data":{}}}`} {
		if _, err := parseGameInfo(7, []byte(malo)); err == nil {
			t.Errorf("%s debería fallar", malo)
		}
	}
}
