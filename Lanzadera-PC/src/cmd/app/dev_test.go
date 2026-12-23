//go:build windows

package main

import (
	"os"
	"testing"
	"time"
)

// TestInterfaz no comprueba nada: sirve la interfaz con el motor real para
// verla en un navegador, sin ventana, bandeja, mando ni atajos. Usa los datos
// de LANZADERA_DEV\Lanzadera-datos y recarga web/index.html al cambiar.
//
//	LANZADERA_DEV=C:\prueba go test ./cmd/app -run TestInterfaz -timeout 0 -ldflags "-X lanzadera/cmd/app.portableBuild=1"
func TestInterfaz(t *testing.T) {
	dir := os.Getenv("LANZADERA_DEV")
	if dir == "" {
		t.Skip("solo con LANZADERA_DEV")
	}
	if !isPortable() {
		t.Fatal("compílalo con -X lanzadera/cmd/app.portableBuild=1 para no tocar los datos instalados")
	}
	exePath = dir + `\Lanzadera.exe`
	LoadData()
	loadSessions()
	LoadConfig()
	if err := startServer(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(dir+`\url.txt`, []byte(serverURL+"?t="+serverToken), 0o644)
	for {
		if b, err := os.ReadFile("web/index.html"); err == nil && len(b) > 0 {
			indexHTML = b
		}
		time.Sleep(300 * time.Millisecond)
	}
}
