//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ImageCandidate es una imagen propuesta para un elemento.
type ImageCandidate struct {
	URL    string `json:"url"`
	Thumb  string `json:"thumb"`
	Kind   string `json:"kind"` // cover | hero | logo | wide | icon
	Source string `json:"source"`
	Title  string `json:"title"`
}

type SteamApp struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36 Lanzadera/1.0"

func httpGet(u string, headers map[string]string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept-Language", "es-ES,es;q=0.9,en;q=0.8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, "", errors.New("sin conexión a internet o el servidor no responde")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("el servidor respondió %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	return b, resp.Request.URL.String(), err
}

func getJSON(u string, headers map[string]string, v interface{}) error {
	b, _, err := httpGet(u, headers, 8<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// urlExists comprueba con una petición ligera si una imagen existe.
func urlExists(u string) bool {
	req, _ := http.NewRequest("HEAD", u, nil)
	req.Header.Set("User-Agent", browserUA)
	c := &http.Client{Timeout: 8 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200 && !strings.Contains(resp.Header.Get("Content-Type"), "html")
}

// ---------------------------------------------------------------------------
// Steam

// SteamSearch busca en la tienda de Steam (sin necesidad de clave).
func SteamSearch(q string) ([]SteamApp, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, errors.New("escribe un nombre")
	}
	var res struct {
		Items []struct {
			ID        int    `json:"id"`
			Name      string `json:"name"`
			TinyImage string `json:"tiny_image"`
		} `json:"items"`
	}
	u := "https://store.steampowered.com/api/storesearch/?l=spanish&cc=ES&term=" + url.QueryEscape(q)
	if err := getJSON(u, nil, &res); err != nil {
		return nil, err
	}
	out := []SteamApp{}
	for _, it := range res.Items {
		out = append(out, SteamApp{ID: it.ID, Name: it.Name, Image: it.TinyImage})
	}
	return out, nil
}

var steamHosts = []string{
	"https://shared.akamai.steamstatic.com/store_item_assets/steam/apps/%d/%s",
	"https://cdn.cloudflare.steamstatic.com/steam/apps/%d/%s",
	"https://steamcdn-a.akamaihd.net/steam/apps/%d/%s",
}

// steamAssets pide a la tienda de Steam las rutas reales de las imágenes de
// biblioteca (los juegos recientes las guardan con un código en la ruta).
func steamAssets(appID int) map[string]string {
	in := fmt.Sprintf(`{"ids":[{"appid":%d}],"context":{"language":"spanish","country_code":"ES"},"data_request":{"include_assets":true}}`, appID)
	var res struct {
		Response struct {
			StoreItems []struct {
				Assets map[string]interface{} `json:"assets"`
			} `json:"store_items"`
		} `json:"response"`
	}
	if getJSON("https://api.steampowered.com/IStoreBrowseService/GetItems/v1/?input_json="+url.QueryEscape(in), nil, &res) != nil || len(res.Response.StoreItems) == 0 {
		return nil
	}
	a := map[string]string{}
	for k, v := range res.Response.StoreItems[0].Assets {
		if str, ok := v.(string); ok {
			a[k] = str
		}
	}
	format := a["asset_url_format"]
	if format == "" {
		return nil
	}
	out := map[string]string{}
	pick := func(kind string, keys ...string) {
		for _, k := range keys {
			if f := a[k]; f != "" {
				out[kind] = "https://shared.akamai.steamstatic.com/store_item_assets/" + strings.Replace(format, "${FILENAME}", f, 1)
				return
			}
		}
	}
	pick("cover", "library_capsule_2x", "library_capsule")
	pick("hero", "library_hero_2x", "library_hero")
	pick("logo", "library_logo_2x", "library_logo")
	pick("wide", "header_2x", "header", "main_capsule")
	return out
}

// steamCandidates devuelve las imágenes oficiales de un juego de Steam.
func steamCandidates(appID int, title string) []ImageCandidate {
	if assets := steamAssets(appID); len(assets) > 0 {
		var res []ImageCandidate
		for _, k := range []string{"cover", "hero", "logo", "wide"} {
			if u := assets[k]; u != "" {
				res = append(res, ImageCandidate{URL: u, Thumb: u, Kind: k, Source: "Steam", Title: title})
			}
		}
		if hasKind(res, "cover") {
			if !hasKind(res, "logo") {
				for _, h := range steamHosts {
					if u := fmt.Sprintf(h, appID, "logo.png"); urlExists(u) {
						res = append(res, ImageCandidate{URL: u, Thumb: u, Kind: "logo", Source: "Steam", Title: title})
						break
					}
				}
			}
			// Capturas como fondos alternativos.
			for _, c := range steamCandidatesGuess(appID, title, true) {
				res = append(res, c)
			}
			return res
		}
	}
	return steamCandidatesGuess(appID, title, false)
}

// steamCandidatesGuess prueba las rutas clásicas del CDN de Steam.
func steamCandidatesGuess(appID int, title string, onlyExtra bool) []ImageCandidate {
	type want struct {
		kind  string
		files []string
	}
	wants := []want{
		{"cover", []string{"library_600x900_2x.jpg", "library_600x900.jpg"}},
		{"hero", []string{"library_hero.jpg"}},
		{"logo", []string{"logo.png"}},
		{"wide", []string{"header.jpg"}},
	}
	if onlyExtra {
		wants = nil
	}
	out := make([]*ImageCandidate, len(wants))
	var wg sync.WaitGroup
	for wi, w := range wants {
		wg.Add(1)
		go func(wi int, w want) {
			defer wg.Done()
			for _, f := range w.files {
				for _, h := range steamHosts {
					u := fmt.Sprintf(h, appID, f)
					if urlExists(u) {
						out[wi] = &ImageCandidate{URL: u, Thumb: u, Kind: w.kind, Source: "Steam", Title: title}
						return
					}
				}
			}
		}(wi, w)
	}
	// Detalles de la tienda: cabecera y capturas (sirven de fondo).
	var extra []ImageCandidate
	wg.Add(1)
	go func() {
		defer wg.Done()
		var det map[string]struct {
			Success bool `json:"success"`
			Data    struct {
				Name        string `json:"name"`
				HeaderImage string `json:"header_image"`
				Background  string `json:"background_raw"`
				Screenshots []struct {
					Thumb string `json:"path_thumbnail"`
					Full  string `json:"path_full"`
				} `json:"screenshots"`
			} `json:"data"`
		}
		if getJSON(fmt.Sprintf("https://store.steampowered.com/api/appdetails?l=spanish&appids=%d", appID), nil, &det) != nil {
			return
		}
		d, ok := det[fmt.Sprint(appID)]
		if !ok || !d.Success {
			return
		}
		if title == "" {
			title = d.Data.Name
		}
		if d.Data.HeaderImage != "" && !onlyExtra {
			extra = append(extra, ImageCandidate{URL: d.Data.HeaderImage, Thumb: d.Data.HeaderImage, Kind: "wide", Source: "Steam", Title: title})
		}
		for i, s := range d.Data.Screenshots {
			if i >= 4 {
				break
			}
			extra = append(extra, ImageCandidate{URL: s.Full, Thumb: s.Thumb, Kind: "hero", Source: "Steam (captura)", Title: title})
		}
	}()
	wg.Wait()
	var res []ImageCandidate
	seen := map[string]bool{}
	for _, c := range out {
		if c != nil {
			c.Title = title
			res = append(res, *c)
			seen[c.URL] = true
		}
	}
	for _, c := range extra {
		if !seen[c.URL] {
			c.Title = title
			res = append(res, c)
		}
	}
	return res
}

// ---------------------------------------------------------------------------
// SteamGridDB (opcional, con clave gratuita del usuario)

const sgdbAPI = "https://www.steamgriddb.com/api/v2"

func sgdbGet(key, path string, v interface{}) error {
	return getJSON(sgdbAPI+path, map[string]string{"Authorization": "Bearer " + key}, v)
}

type sgdbImages struct {
	Success bool `json:"success"`
	Data    []struct {
		URL   string `json:"url"`
		Thumb string `json:"thumb"`
	} `json:"data"`
}

func sgdbCandidates(key, query string, appID int, section string) []ImageCandidate {
	var gameIDs []struct {
		id   int
		name string
	}
	if appID > 0 {
		var g struct {
			Success bool `json:"success"`
			Data    struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
		}
		if sgdbGet(key, fmt.Sprintf("/games/steam/%d", appID), &g) == nil && g.Success {
			gameIDs = append(gameIDs, struct {
				id   int
				name string
			}{g.Data.ID, g.Data.Name})
		}
	}
	if len(gameIDs) == 0 && strings.TrimSpace(query) != "" {
		var s struct {
			Success bool `json:"success"`
			Data    []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
		}
		if sgdbGet(key, "/search/autocomplete/"+url.PathEscape(query), &s) == nil {
			for i, d := range s.Data {
				if i >= 2 {
					break
				}
				gameIDs = append(gameIDs, struct {
					id   int
					name string
				}{d.ID, d.Name})
			}
		}
	}
	var mu sync.Mutex
	var out []ImageCandidate
	var wg sync.WaitGroup
	for _, g := range gameIDs {
		reqs := []struct{ path, kind string }{
			{fmt.Sprintf("/grids/game/%d?dimensions=600x900,342x482,660x930&types=static", g.id), "cover"},
			{fmt.Sprintf("/heroes/game/%d?types=static", g.id), "hero"},
			{fmt.Sprintf("/logos/game/%d?types=static", g.id), "logo"},
			{fmt.Sprintf("/grids/game/%d?dimensions=460x215,920x430&types=static", g.id), "wide"},
		}
		for _, r := range reqs {
			wg.Add(1)
			go func(path, kind, name string) {
				defer wg.Done()
				var im sgdbImages
				if sgdbGet(key, path, &im) != nil {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				for i, d := range im.Data {
					if i >= 10 {
						break
					}
					out = append(out, ImageCandidate{URL: d.URL, Thumb: d.Thumb, Kind: kind, Source: "SteamGridDB", Title: name})
				}
			}(r.path, r.kind, g.name)
		}
	}
	wg.Wait()
	return out
}

// SearchImages reúne carátulas, fondos y logotipos de internet.
func SearchImages(query string, appID int, section string) ([]ImageCandidate, error) {
	query = strings.TrimSpace(query)
	var out []ImageCandidate
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error

	addAll := func(c []ImageCandidate) {
		mu.Lock()
		out = append(out, c...)
		mu.Unlock()
	}
	if appID > 0 {
		wg.Add(1)
		go func() { defer wg.Done(); addAll(steamCandidates(appID, query)) }()
	} else if query != "" {
		apps, err := SteamSearch(query)
		if err != nil {
			firstErr = err
		}
		for i, a := range apps {
			if i >= 4 {
				break
			}
			wg.Add(1)
			go func(a SteamApp) { defer wg.Done(); addAll(steamCandidates(a.ID, a.Name)) }(a)
		}
	}
	if key := strings.TrimSpace(GetSettings().SteamGridDBKey); key != "" {
		wg.Add(1)
		go func() { defer wg.Done(); addAll(sgdbCandidates(key, query, appID, section)) }()
	}
	wg.Wait()
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	if out == nil {
		out = []ImageCandidate{}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Imágenes de una web (para Multimedia)

var (
	reMetaImage = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)\s*=\s*["'](?:og:image|twitter:image)(?::src)?["'][^>]*>`)
	reLinkIcon  = regexp.MustCompile(`(?is)<link[^>]+rel\s*=\s*["'][^"']*(?:apple-touch-icon|icon)[^"']*["'][^>]*>`)
	reContent   = regexp.MustCompile(`(?is)content\s*=\s*["']([^"']+)["']`)
	reHref      = regexp.MustCompile(`(?is)href\s*=\s*["']([^"']+)["']`)
)

// SiteImages propone el icono y la imagen de portada de una web.
func SiteImages(raw string) ([]ImageCandidate, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, errors.New("dirección no válida")
	}
	out := []ImageCandidate{}
	seen := map[string]bool{}
	add := func(link, kind, src string) {
		ref, err := url.Parse(strings.TrimSpace(link))
		if err != nil {
			return
		}
		abs := u.ResolveReference(ref).String()
		if seen[abs] || strings.HasPrefix(abs, "data:") {
			return
		}
		seen[abs] = true
		out = append(out, ImageCandidate{URL: abs, Thumb: abs, Kind: kind, Source: src, Title: u.Host})
	}
	if b, final, err := httpGet(u.String(), nil, 3<<20); err == nil {
		if fu, err := url.Parse(final); err == nil {
			u = fu
		}
		html := string(b)
		for _, m := range reLinkIcon.FindAllString(html, -1) {
			if h := reHref.FindStringSubmatch(m); h != nil {
				add(h[1], "icon", "Web")
			}
		}
		for _, m := range reMetaImage.FindAllString(html, -1) {
			if c := reContent.FindStringSubmatch(m); c != nil {
				add(c[1], "wide", "Web")
			}
		}
	}
	add("https://www.google.com/s2/favicons?sz=256&domain="+url.QueryEscape(u.Hostname()), "icon", "Google")
	return out, nil
}

// ---------------------------------------------------------------------------
// Guardar imágenes

var reSafeKind = regexp.MustCompile(`^[a-z]{2,8}$`)

func imageExt(b []byte) (string, error) {
	ct := http.DetectContentType(b)
	switch {
	case strings.Contains(ct, "jpeg"):
		return ".jpg", nil
	case strings.Contains(ct, "png"):
		return ".png", nil
	case strings.Contains(ct, "webp"):
		return ".webp", nil
	case strings.Contains(ct, "gif"):
		return ".gif", nil
	case strings.Contains(ct, "x-icon") || strings.Contains(ct, "vnd.microsoft.icon"):
		return ".ico", nil
	case len(b) > 4 && b[0] == 0 && b[1] == 0 && b[2] == 1 && b[3] == 0:
		return ".ico", nil
	}
	head := strings.ToLower(string(b[:min(len(b), 1024)]))
	if strings.Contains(head, "<svg") {
		return ".svg", nil
	}
	if len(b) > 12 && string(b[4:8]) == "ftyp" && (string(b[8:12]) == "avif" || string(b[8:12]) == "avis") {
		return ".avif", nil
	}
	return "", errors.New("el archivo no es una imagen compatible")
}

func storeImage(b []byte, kind string) (string, error) {
	if len(b) < 32 {
		return "", errors.New("la imagen está vacía")
	}
	ext, err := imageExt(b)
	if err != nil {
		return "", err
	}
	if !reSafeKind.MatchString(kind) {
		kind = "img"
	}
	os.MkdirAll(imagesDir(), 0o755)
	name := kind + "-" + newID() + ext
	if err := os.WriteFile(filepath.Join(imagesDir(), name), b, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func DownloadImage(u, kind string) (string, error) {
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return "", errors.New("la dirección debe empezar por http:// o https://")
	}
	b, _, err := httpGet(u, nil, 30<<20)
	if err != nil {
		return "", err
	}
	return storeImage(b, kind)
}

func ImportImageFile(path, kind string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("no se pudo abrir el archivo")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 40<<20))
	if err != nil {
		return "", err
	}
	return storeImage(b, kind)
}

func SaveImageData(dataURL, kind string) (string, error) {
	i := strings.Index(dataURL, ";base64,")
	if !strings.HasPrefix(dataURL, "data:") || i < 0 {
		return "", errors.New("datos de imagen no válidos")
	}
	b, err := base64.StdEncoding.DecodeString(dataURL[i+8:])
	if err != nil {
		return "", err
	}
	return storeImage(b, kind)
}

// ---------------------------------------------------------------------------
// Carátulas automáticas

func normName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bestSteamMatch elige el resultado de la tienda que mejor encaja con el nombre.
func bestSteamMatch(name string) int {
	apps, err := SteamSearch(name)
	if err != nil || len(apps) == 0 {
		return 0
	}
	n := normName(name)
	for _, a := range apps {
		if normName(a.Name) == n {
			return a.ID
		}
	}
	for _, a := range apps {
		an := normName(a.Name)
		if an != "" && (strings.Contains(an, n) || strings.Contains(n, an)) {
			return a.ID
		}
	}
	return 0
}

// AutoArt busca y descarga carátula, fondo y logotipo de los elementos que no
// los tengan. Informa del progreso a la interfaz.
func AutoArt(ids []string) {
	total := len(ids)
	for i, id := range ids {
		it, ok := FindItem(id)
		if !ok {
			continue
		}
		emit("__onAutoArt", map[string]interface{}{"done": i, "total": total, "name": it.Name})
		if it.Section == "media" {
			if it.Logo == "" && it.Kind == "url" {
				if cands, err := SiteImages(it.Target); err == nil {
					for _, c := range cands {
						if c.Kind == "icon" && !strings.Contains(c.URL, "favicon.ico") {
							if name, err := DownloadImage(c.URL, "logo"); err == nil {
								it, _ = updateItem(id, func(x *Item) { x.Logo = name })
								break
							}
						}
					}
				}
			}
			emit("__onItemUpdated", it)
			continue
		}
		appID := it.SteamAppID
		if appID == 0 {
			appID = bestSteamMatch(it.Name)
		}
		var cands []ImageCandidate
		if appID > 0 {
			cands = steamCandidates(appID, it.Name)
		}
		if key := strings.TrimSpace(GetSettings().SteamGridDBKey); key != "" && !hasKind(cands, "cover") {
			cands = append(cands, sgdbCandidates(key, it.Name, appID, "games")...)
		}
		got := map[string]string{}
		for _, kind := range []string{"cover", "hero", "logo"} {
			cur := map[string]string{"cover": it.Cover, "hero": it.Hero, "logo": it.Logo}[kind]
			if cur != "" {
				continue
			}
			for _, c := range cands {
				if c.Kind == kind {
					if name, err := DownloadImage(c.URL, kind); err == nil {
						got[kind] = name
						break
					}
				}
			}
		}
		if len(got) > 0 {
			it, _ = updateItem(id, func(x *Item) {
				if v := got["cover"]; v != "" && x.Cover == "" {
					x.Cover = v
				}
				if v := got["hero"]; v != "" && x.Hero == "" {
					x.Hero = v
				}
				if v := got["logo"]; v != "" && x.Logo == "" {
					x.Logo = v
				}
			})
			emit("__onItemUpdated", it)
		}
	}
	emit("__onAutoArt", map[string]interface{}{"done": total, "total": total, "name": ""})
}

func hasKind(c []ImageCandidate, k string) bool {
	for _, x := range c {
		if x.Kind == k {
			return true
		}
	}
	return false
}

var _ = bytes.MinRead
