//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"3.1.0", "3.0.9", true}, {"3.10.0", "3.9.0", true}, {"3.1.0", "3.1.0", false}, {"3.0.9", "3.1.0", false}, {"4.0", "3.9.9", true}, {"", "3.1.0", false}} {
		if newerVersion(c.a, c.b) != c.want {
			t.Errorf("newerVersion(%q, %q) != %v", c.a, c.b, c.want)
		}
	}
}

func TestReadRelease(t *testing.T) {
	r := ghRelease{Tag: "v99.0.0"}
	add := func(name, digest, url string) {
		r.Assets = append(r.Assets, struct {
			Name   string `json:"name"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
			URL    string `json:"browser_download_url"`
		}{name, 10, digest, url})
	}
	sha := hex.EncodeToString(make([]byte, 32))
	add(assetPortable, "", updateDownloads+"v99.0.0/a.exe")                 // sin huella
	add(assetPortable, "sha256:"+sha, "https://example.com/"+assetPortable) // otro servidor
	if _, err := readRelease(r, assetPortable); err == nil {
		t.Fatal("aceptó una descarga sin huella o de otro servidor")
	}
	add(assetPortable, "sha256:"+sha, updateDownloads+"v99.0.0/"+assetPortable)
	u, err := readRelease(r, assetPortable)
	if err != nil || !u.Newer || u.Latest != "99.0.0" || u.sha != sha {
		t.Fatalf("%+v %v", u, err)
	}
	if u, err = readRelease(ghRelease{Tag: "v" + AppVersion}, assetPortable); err != nil || u.Newer {
		t.Fatalf("la misma versión no es nueva: %+v %v", u, err)
	}
}

func TestDownloadAndSwap(t *testing.T) {
	body := []byte("programa nuevo")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	dir := t.TempDir()
	exe, fresh := filepath.Join(dir, "L.exe"), filepath.Join(dir, "L.exe.nueva")
	os.WriteFile(exe, []byte("viejo"), 0o755)
	sum := sha256.Sum256(body)
	u := UpdateInfo{url: srv.URL, Size: int64(len(body)), sha: hex.EncodeToString(make([]byte, 32))}
	if _, err := downloadUpdate(u, fresh); err == nil {
		t.Fatal("aceptó una descarga alterada")
	}
	u.sha = hex.EncodeToString(sum[:])
	f, err := downloadUpdate(u, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(fresh, []byte("x"), 0o755) == nil {
		t.Fatal("el archivo comprobado se puede cambiar")
	}
	f.Close()
	if err := swapExe(fresh, exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(body) {
		t.Fatalf("no se sustituyó: %q", b)
	}
	if swapExe(filepath.Join(dir, "no-existe"), exe) == nil {
		t.Fatal("debía fallar")
	}
	if b, _ := os.ReadFile(exe); string(b) != string(body) {
		t.Fatal("al fallar no dejó el programa como estaba")
	}
}
