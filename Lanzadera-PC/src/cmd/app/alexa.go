//go:build windows

package main

// Domótica: los dispositivos de la cuenta de Alexa (luces, enchufes,
// persianas, tele…), sus rutinas y «Decir a Alexa».
//
// Amazon no ofrece una API pública para esto, así que Lanzadera se conecta
// igual que la app de Alexa del móvil: el usuario inicia sesión en la página
// de Amazon dentro de la propia ventana, Lanzadera se registra como un
// dispositivo más de la cuenta y usa las cookies de alexa.amazon.es. Las
// credenciales nunca pasan por Lanzadera (se escriben en la página de Amazon)
// y lo que se guarda (token y cookies) va cifrado con DPAPI: solo este
// usuario de Windows puede leerlo.

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	alexaDomain     = "amazon.es"
	alexaDeviceType = "A2IVLV5VM2W81" // app de Alexa para iPhone
	alexaAppVersion = "2.2.556530.0"
	alexaUA         = "Mozilla/5.0 (iPhone; CPU iPhone OS 16_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 PitanguiBridge/2.2.556530.0-[HARDWARE=iPhone14_7][SOFTWARE=16.6][DEVICE=iPhone]"
)

var alexaBase = "https://alexa." + alexaDomain

type alexaStore struct {
	Serial  string            `json:"serial"`
	Refresh string            `json:"refresh"`
	Cookies map[string]string `json:"cookies"`
	Name    string            `json:"name"`
	Echo    string            `json:"echo"`
	ByAppl  bool              `json:"byAppliance,omitempty"` // la cuenta usa applianceId en vez de entityId
}

type alexaPending struct {
	serial, verifier string
	at               time.Time
}

type AlexaDevice struct {
	ID      string   `json:"id"`
	Entity  string   `json:"entity"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"` // light, plug, blind, tv, other
	Actions []string `json:"actions"`
	Maker   string   `json:"maker"`
	Desc    string   `json:"desc"`
}

type AlexaRoutine struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	seq  json.RawMessage
}

type AlexaEcho struct {
	Serial string `json:"serial"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	Family string `json:"family"`
	typ    string
	owner  string
}

type AlexaHome struct {
	Devices  []AlexaDevice  `json:"devices"`
	Routines []AlexaRoutine `json:"routines"`
	Echos    []AlexaEcho    `json:"echos"`
	Echo     string         `json:"echo"`
	Warn     string         `json:"warn,omitempty"`
}

type AlexaState struct {
	On    *bool  `json:"on,omitempty"`
	Bri   int    `json:"bri"` // -1 = sin dato
	Pct   int    `json:"pct"`
	Color string `json:"color,omitempty"`
	Reach bool   `json:"reach"`
}

type AlexaStatus struct {
	Connected bool   `json:"connected"`
	Busy      bool   `json:"busy"`
	Error     string `json:"error,omitempty"`
	Name      string `json:"name,omitempty"`
	Domain    string `json:"domain"`
}

type alexaCli struct {
	mu      sync.Mutex
	st      alexaStore
	loaded  bool
	pending *alexaPending
	busy    bool
	lastErr string
	dirty   bool
	csrfAt  time.Time

	home     *AlexaHome
	homeAt   time.Time
	routines map[string]AlexaRoutine
	echos    []AlexaEcho
}

var alx = &alexaCli{}

var alexaHTTP = &http.Client{
	Timeout:       25 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// --- Guardado cifrado ------------------------------------------------------------

func alexaFile() string { return filepath.Join(dataDir(), "alexa.dat") }

func dpapi(b []byte, protect bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("vacío")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

// load: con a.mu tomado.
func (a *alexaCli) load() {
	if a.loaded {
		return
	}
	a.loaded = true
	b, err := os.ReadFile(alexaFile())
	if err != nil {
		return
	}
	if p, err := dpapi(b, false); err == nil {
		json.Unmarshal(p, &a.st)
	}
	if a.st.Cookies == nil {
		a.st.Cookies = map[string]string{}
	}
}

// save: con a.mu tomado.
func (a *alexaCli) save() {
	a.dirty = false
	if a.st.Refresh == "" && len(a.st.Cookies) == 0 {
		os.Remove(alexaFile())
		return
	}
	b, _ := json.Marshal(a.st)
	enc, err := dpapi(b, true)
	if err != nil {
		return
	}
	tmp := alexaFile() + ".tmp"
	if os.WriteFile(tmp, enc, 0600) == nil {
		os.Rename(tmp, alexaFile())
	}
}

func (a *alexaCli) cookie(name string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.st.Cookies[name]
}

// --- HTTP ---------------------------------------------------------------------------

// do hace una petición con las cookies de Amazon y sigue las redirecciones a
// mano para no perder las cookies que se ponen por el camino.
func (a *alexaCli) do(method, u string, body interface{}, form url.Values, hdr map[string]string) (int, []byte, error) {
	var payload []byte
	ctype := ""
	switch {
	case body != nil:
		payload, _ = json.Marshal(body)
		ctype = "application/json; charset=UTF-8"
	case form != nil:
		payload = []byte(form.Encode())
		ctype = "application/x-www-form-urlencoded"
	}
	for hop := 0; hop < 6; hop++ {
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequest(method, u, rd)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("User-Agent", alexaUA)
		req.Header.Set("Accept", "application/json; charset=utf-8")
		req.Header.Set("Accept-Language", "es-ES,es;q=0.9")
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		host := req.URL.Hostname()
		if strings.HasSuffix(host, "."+alexaDomain) || host == alexaDomain {
			a.mu.Lock()
			var parts []string
			for k, v := range a.st.Cookies {
				parts = append(parts, k+"="+v)
			}
			csrf := a.st.Cookies["csrf"]
			a.mu.Unlock()
			sort.Strings(parts)
			if len(parts) > 0 {
				req.Header.Set("Cookie", strings.Join(parts, "; "))
			}
			if strings.HasPrefix(host, "alexa.") {
				req.Header.Set("Referer", alexaBase+"/spa/index.html")
				req.Header.Set("Origin", alexaBase)
				if csrf != "" {
					req.Header.Set("csrf", csrf)
				}
				req.Header.Set("Routines-Version", "3.0.128540")
			}
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := alexaHTTP.Do(req)
		if err != nil {
			return 0, nil, err
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if strings.HasSuffix(host, alexaDomain) {
			a.mu.Lock()
			for _, c := range resp.Cookies() {
				if c.Name == "" {
					continue
				}
				if c.MaxAge < 0 || c.Value == "" || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
					delete(a.st.Cookies, c.Name)
				} else if a.st.Cookies[c.Name] != c.Value {
					a.st.Cookies[c.Name] = c.Value
					a.dirty = true
				}
			}
			a.mu.Unlock()
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc, err := resp.Location()
			if err != nil {
				return resp.StatusCode, data, nil
			}
			u = loc.String()
			if resp.StatusCode != 307 && resp.StatusCode != 308 {
				method, payload, ctype = "GET", nil, ""
			}
			continue
		}
		return resp.StatusCode, data, nil
	}
	return 0, nil, errors.New("demasiadas redirecciones")
}

var errAlexaAuth = errors.New("La sesión de Alexa ha caducado: vuelve a conectar la cuenta en Domótica")

// api llama a alexa.amazon.es y, si la sesión ha caducado, renueva las
// cookies con el token y lo intenta otra vez.
func (a *alexaCli) api(method, path string, body interface{}) ([]byte, error) {
	a.mu.Lock()
	a.load()
	ok := a.st.Refresh != "" || len(a.st.Cookies) > 0
	a.mu.Unlock()
	if !ok {
		return nil, errors.New("Conecta primero tu cuenta de Alexa")
	}
	for try := 0; try < 2; try++ {
		if a.cookie("csrf") == "" {
			a.ensureCSRF()
		}
		code, data, err := a.do(method, alexaBase+path, body, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("No se pudo hablar con Alexa: %v", err)
		}
		if code == 401 || code == 403 || (code >= 300 && code < 400) || (code == 200 && bytes.HasPrefix(bytes.TrimSpace(data), []byte("<"))) {
			if try == 0 && a.renew() == nil {
				continue
			}
			return nil, errAlexaAuth
		}
		a.mu.Lock()
		if a.dirty {
			a.save()
		}
		a.mu.Unlock()
		if code >= 400 {
			msg := strings.TrimSpace(string(data))
			if len(msg) > 160 {
				msg = msg[:160]
			}
			return nil, fmt.Errorf("Alexa respondió %d %s", code, msg)
		}
		return data, nil
	}
	return nil, errAlexaAuth
}

// renew pide cookies nuevas con el token de la cuenta.
func (a *alexaCli) renew() error {
	a.mu.Lock()
	ref := a.st.Refresh
	a.mu.Unlock()
	if ref == "" {
		return errAlexaAuth
	}
	if err := a.exchangeCookies(ref); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.st.Cookies, "csrf")
	a.csrfAt = time.Time{}
	a.mu.Unlock()
	a.ensureCSRF()
	a.mu.Lock()
	a.save()
	a.mu.Unlock()
	return nil
}

func (a *alexaCli) ensureCSRF() {
	a.mu.Lock()
	if time.Since(a.csrfAt) < time.Minute {
		a.mu.Unlock()
		return
	}
	a.csrfAt = time.Now()
	a.mu.Unlock()
	for _, p := range []string{"/api/language", "/spa/index.html", "/api/devices-v2/device?cached=false", "/templates/oobe/d-device-pick.handlebars", "/api/strings"} {
		a.do("GET", alexaBase+p, nil, nil, nil)
		if a.cookie("csrf") != "" {
			return
		}
	}
}

func (a *alexaCli) exchangeCookies(refresh string) error {
	form := url.Values{
		"app_name":             {"Amazon Alexa"},
		"requested_token_type": {"auth_cookies"},
		"domain":               {"www." + alexaDomain},
		"source_token_type":    {"refresh_token"},
		"source_token":         {refresh},
	}
	code, data, err := a.do("POST", "https://www."+alexaDomain+"/ap/exchangetoken/cookies", nil, form,
		map[string]string{"x-amzn-identity-auth-domain": "api." + alexaDomain})
	if err != nil {
		return err
	}
	var r struct {
		Response struct {
			Tokens struct {
				Cookies map[string][]struct{ Name, Value string } `json:"cookies"`
			} `json:"tokens"`
		} `json:"response"`
	}
	if code != 200 || json.Unmarshal(data, &r) != nil || len(r.Response.Tokens.Cookies) == 0 {
		return fmt.Errorf("Amazon no renovó la sesión (%d)", code)
	}
	a.mu.Lock()
	for _, list := range r.Response.Tokens.Cookies {
		for _, c := range list {
			if c.Name != "" {
				a.st.Cookies[c.Name] = strings.Trim(c.Value, `"`)
			}
		}
	}
	a.dirty = true
	a.mu.Unlock()
	return nil
}

// --- Inicio de sesión -------------------------------------------------------------------

func randBytes(n int) []byte { b := make([]byte, n); rand.Read(b); return b }

// alexaLoginURL prepara el inicio de sesión de Amazon (como la app de Alexa)
// y devuelve la página que tiene que abrir la ventana.
func alexaLoginURL(variant int) string {
	serial := strings.ToUpper(hex.EncodeToString(randBytes(16)))
	verifier := base64.RawURLEncoding.EncodeToString(randBytes(32))
	sum := sha256.Sum256([]byte(verifier))
	alx.mu.Lock()
	alx.load()
	alx.pending = &alexaPending{serial: serial, verifier: verifier, at: time.Now()}
	alx.lastErr = ""
	alx.mu.Unlock()

	handle, ret := "amzn_dp_project_dee_ios_es", "https://www."+alexaDomain+"/ap/maplanding"
	if variant == 1 {
		handle, ret = "amzn_dp_project_dee_ios", "https://www.amazon.com/ap/maplanding"
	}
	q := url.Values{
		"openid.return_to":                 {ret},
		"openid.assoc_handle":              {handle},
		"openid.identity":                  {"http://specs.openid.net/auth/2.0/identifier_select"},
		"openid.claimed_id":                {"http://specs.openid.net/auth/2.0/identifier_select"},
		"openid.mode":                      {"checkid_setup"},
		"openid.ns":                        {"http://specs.openid.net/auth/2.0"},
		"openid.ns.oa2":                    {"http://www.amazon.com/ap/ext/oauth/2"},
		"openid.oa2.client_id":             {"device:" + hex.EncodeToString([]byte(serial+"#"+alexaDeviceType))},
		"openid.oa2.response_type":         {"code"},
		"openid.oa2.code_challenge_method": {"S256"},
		"openid.oa2.code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"openid.oa2.scope":                 {"device_auth_access"},
		"openid.ns.pape":                   {"http://specs.openid.net/extensions/pape/1.0"},
		"openid.pape.max_auth_age":         {"0"},
		"pageId":                           {handle},
		"accountStatusPolicy":              {"P1"},
		"language":                         {"es_ES"},
	}
	return "https://www." + alexaDomain + "/ap/signin?" + q.Encode()
}

// alexaInitScript se carga en todas las páginas de la ventana. En las de
// Amazon pone una barra para volver, deja usar el mando y, al terminar el
// inicio de sesión, devuelve el código a Lanzadera.
func alexaInitScript() string {
	cb, _ := json.Marshal(serverURL + "alexa-callback")
	return `(function(){try{
var h=location.hostname;if(!/(^|\.)amazon\.(es|com|co\.uk|de|fr|it)$/.test(h))return;
var CB=` + string(cb) + `;
if(location.pathname.indexOf('/ap/maplanding')===0){location.replace(CB+location.search);return;}
var cancel=function(){location.replace(CB+'?cancel=1');};
var bar=function(){if(!document.body||document.getElementById('lz-alexa'))return;var b=document.createElement('div');b.id='lz-alexa';
b.style.cssText='position:fixed;left:0;right:0;bottom:0;z-index:2147483647;display:flex;gap:18px;align-items:center;justify-content:center;padding:12px 18px;background:#12151d;color:#eef1f7;font:600 15px "Segoe UI",sans-serif;box-shadow:0 -6px 20px rgba(0,0,0,.45)';
var t=document.createElement('span');t.textContent='Lanzadera · Inicia sesión con tu cuenta de Amazon para conectar Alexa';
var k=document.createElement('button');k.type='button';k.textContent='✕  Volver a Lanzadera (B)';k.style.cssText='border:0;border-radius:22px;padding:9px 18px;background:#7c5cff;color:#fff;font:inherit;cursor:pointer';k.onclick=cancel;
b.appendChild(t);b.appendChild(k);document.body.appendChild(b);document.body.style.paddingBottom='64px';};
if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',bar);else bar();
var fl=function(){return Array.prototype.filter.call(document.querySelectorAll('input:not([type=hidden]),button,a[href],select,textarea'),function(e){return e.offsetParent!==null&&!e.disabled;});};
var mv=function(d){var l=fl();if(!l.length)return;var i=l.indexOf(document.activeElement);i=i<0?0:(i+d+l.length)%l.length;l[i].focus();try{l[i].scrollIntoView({block:'center'});}catch(e){}};
window.__pad=function(b){if(b==='b')cancel();else if(b==='up'||b==='left')mv(-1);else if(b==='down'||b==='right')mv(1);else if(b==='a'){var e=document.activeElement;if(e&&e.click&&!/^(INPUT|TEXTAREA|SELECT)$/.test(e.tagName))e.click();}};
window.__padScroll=function(v){window.scrollBy(0,v*60);};window.__padCancel=function(){};window.__onPadStatus=function(){};
}catch(e){}})();`
}

// alexaCallback recibe la vuelta de la página de Amazon.
func alexaCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back := serverURL + "?t=" + serverToken
	setPendingPage("domotica")
	alx.mu.Lock()
	p := alx.pending
	alx.pending = nil
	alx.mu.Unlock()
	code := q.Get("openid.oa2.authorization_code")
	switch {
	case q.Get("cancel") != "":
	case code == "":
		alx.setErr("Amazon no terminó el inicio de sesión. Vuelve a intentarlo.")
	case p == nil || time.Since(p.at) > 20*time.Minute:
		alx.setErr("El inicio de sesión ha caducado. Vuelve a intentarlo.")
	default:
		alx.mu.Lock()
		alx.busy = true
		alx.mu.Unlock()
		go func() {
			err := alx.finishLogin(code, p)
			alx.mu.Lock()
			alx.busy = false
			if err != nil {
				alx.lastErr = err.Error()
			}
			alx.mu.Unlock()
			emit("__onAlexa", alexaStatusNow())
		}()
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, back, http.StatusFound)
}

func (a *alexaCli) setErr(s string) { a.mu.Lock(); a.lastErr = s; a.mu.Unlock() }

type alexaRegResp struct {
	Response struct {
		Success struct {
			Tokens struct {
				Bearer struct {
					Refresh string `json:"refresh_token"`
				} `json:"bearer"`
				WebsiteCookies []struct{ Name, Value string } `json:"website_cookies"`
			} `json:"tokens"`
			Extensions struct {
				CustomerInfo struct {
					GivenName string `json:"given_name"`
					Name      string `json:"name"`
				} `json:"customer_info"`
			} `json:"extensions"`
		} `json:"success"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"response"`
}

func (a *alexaCli) finishLogin(code string, p *alexaPending) error {
	clientID := hex.EncodeToString([]byte(p.serial + "#" + alexaDeviceType))
	body := map[string]interface{}{
		"requested_extensions": []string{"device_info", "customer_info"},
		"cookies":              map[string]interface{}{"website_cookies": []interface{}{}, "domain": "." + alexaDomain},
		"registration_data": map[string]string{
			"domain": "Device", "app_version": alexaAppVersion, "device_type": alexaDeviceType,
			"device_name": "%FIRST_NAME%'s%DUPE_STRATEGY_1ST%Lanzadera", "os_version": "16.6",
			"device_serial": p.serial, "device_model": "iPhone", "app_name": "Amazon Alexa", "software_version": "1",
		},
		"auth_data": map[string]string{
			"client_id": clientID, "authorization_code": code, "code_verifier": p.verifier,
			"code_algorithm": "SHA-256", "client_domain": "DeviceLegacy",
		},
		"requested_token_type": []string{"bearer", "mac_dms", "website_cookies"},
	}
	var reg alexaRegResp
	var lastMsg string
	for _, host := range []string{"api.amazon.com", "api." + alexaDomain} {
		c, data, err := a.do("POST", "https://"+host+"/auth/register", body, nil, map[string]string{"x-amzn-identity-auth-domain": "api." + alexaDomain})
		if err != nil {
			lastMsg = err.Error()
			continue
		}
		reg = alexaRegResp{}
		json.Unmarshal(data, &reg)
		if reg.Response.Success.Tokens.Bearer.Refresh != "" {
			break
		}
		lastMsg = fmt.Sprintf("%d %s", c, reg.Response.Error.Message)
	}
	tok := reg.Response.Success.Tokens
	if tok.Bearer.Refresh == "" {
		return fmt.Errorf("Amazon no aceptó el registro de Lanzadera (%s)", strings.TrimSpace(lastMsg))
	}
	a.mu.Lock()
	echo := a.st.Echo
	a.st = alexaStore{Serial: p.serial, Refresh: tok.Bearer.Refresh, Cookies: map[string]string{}, Echo: echo}
	for _, c := range tok.WebsiteCookies {
		a.st.Cookies[c.Name] = strings.Trim(c.Value, `"`)
	}
	ci := reg.Response.Success.Extensions.CustomerInfo
	a.st.Name = ci.GivenName
	if a.st.Name == "" {
		a.st.Name = ci.Name
	}
	a.home, a.routines, a.echos = nil, nil, nil
	a.mu.Unlock()

	if err := a.exchangeCookies(tok.Bearer.Refresh); err != nil && len(tok.WebsiteCookies) == 0 {
		return err
	}
	a.mu.Lock()
	a.csrfAt = time.Time{}
	a.mu.Unlock()
	a.ensureCSRF()
	a.mu.Lock()
	a.save()
	a.mu.Unlock()
	// Comprobación: ¿Alexa nos reconoce?
	data, err := a.api("GET", "/api/bootstrap?version=0", nil)
	if err != nil {
		return err
	}
	var bs struct {
		Authentication struct {
			Authenticated bool   `json:"authenticated"`
			CustomerName  string `json:"customerName"`
		} `json:"authentication"`
	}
	json.Unmarshal(data, &bs)
	if !bs.Authentication.Authenticated {
		return errors.New("Amazon ha iniciado sesión pero Alexa no reconoce la cuenta. Prueba el acceso alternativo")
	}
	if bs.Authentication.CustomerName != "" {
		a.mu.Lock()
		a.st.Name = bs.Authentication.CustomerName
		a.save()
		a.mu.Unlock()
	}
	return nil
}

func alexaStatusNow() AlexaStatus {
	alx.mu.Lock()
	defer alx.mu.Unlock()
	alx.load()
	return AlexaStatus{Connected: alx.st.Refresh != "" || len(alx.st.Cookies) > 0, Busy: alx.busy, Error: alx.lastErr, Name: alx.st.Name, Domain: alexaDomain}
}

func alexaLogout() {
	alx.mu.Lock()
	alx.load()
	alx.st = alexaStore{Cookies: map[string]string{}}
	alx.home, alx.routines, alx.echos = nil, nil, nil
	alx.lastErr = ""
	alx.save()
	alx.mu.Unlock()
}

// --- Dispositivos -----------------------------------------------------------------------

func alexaWalk(v interface{}, fn func(map[string]interface{})) {
	switch x := v.(type) {
	case map[string]interface{}:
		fn(x)
		for k, c := range x {
			if s, ok := c.(string); ok && k == "networkDetail" {
				var y interface{}
				if json.Unmarshal([]byte(s), &y) == nil {
					alexaWalk(y, fn)
				}
				continue
			}
			alexaWalk(c, fn)
		}
	case []interface{}:
		for _, c := range x {
			alexaWalk(c, fn)
		}
	}
}

func jstr(m map[string]interface{}, k string) string { s, _ := m[k].(string); return s }

func jstrs(v interface{}) []string {
	var out []string
	switch x := v.(type) {
	case []interface{}:
		for _, e := range x {
			switch y := e.(type) {
			case string:
				out = append(out, y)
			case map[string]interface{}:
				if n := jstr(y, "interfaceName"); n != "" {
					out = append(out, n)
				}
			}
		}
	case string: // a veces llega como JSON dentro de un texto
		var y interface{}
		if json.Unmarshal([]byte(x), &y) == nil {
			return jstrs(y)
		}
	}
	return out
}

const alexaGQL = `query { endpoints { items { endpointId friendlyName legacyAppliance { applianceId applianceTypes endpointTypeId friendlyName friendlyDescription manufacturerName connectedVia modelName entityId actions mergedApplianceIds capabilities applianceNetworkState isEnabled customerDefinedDeviceType } } } }`
const alexaGQLMin = `query { endpoints { items { friendlyName legacyAppliance { applianceId applianceTypes friendlyName friendlyDescription manufacturerName entityId actions capabilities isEnabled } } } }`

func (a *alexaCli) fetchDevices() ([]AlexaDevice, error) {
	var raw []interface{}
	var firstErr error
	for _, q := range []string{alexaGQL, alexaGQLMin} {
		data, err := a.api("POST", "/nexus/v1/graphql", map[string]string{"query": q})
		if err != nil {
			if err == errAlexaAuth {
				return nil, err
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		var v interface{}
		if json.Unmarshal(data, &v) == nil {
			raw = append(raw, v)
			if bytes.Contains(data, []byte("applianceId")) {
				break
			}
		}
	}
	if len(raw) == 0 || !alexaHasAppliances(raw) {
		if data, err := a.api("GET", "/api/phoenix", nil); err == nil {
			var v interface{}
			if json.Unmarshal(data, &v) == nil {
				raw = append(raw, v)
			}
		} else if firstErr == nil {
			firstErr = err
		}
	}
	seen := map[string]bool{}
	var out []AlexaDevice
	for _, v := range raw {
		alexaWalk(v, func(m map[string]interface{}) {
			id, name := jstr(m, "applianceId"), jstr(m, "friendlyName")
			if id == "" || name == "" || seen[id] {
				return
			}
			if en, ok := m["isEnabled"].(bool); ok && !en {
				return
			}
			types := jstrs(m["applianceTypes"])
			if t := jstr(m, "customerDefinedDeviceType"); t != "" {
				types = append([]string{t}, types...)
			}
			acts := jstrs(m["actions"])
			caps := jstrs(m["capabilities"])
			acts = alexaActionsFrom(acts, caps)
			kind := alexaKind(types)
			maker := jstr(m, "manufacturerName")
			if kind == "" { // altavoces Echo y similares: aquí no pintan nada
				return
			}
			if kind == "other" && len(acts) == 0 && strings.Contains(strings.ToLower(maker), "amazon") {
				return
			}
			seen[id] = true
			out = append(out, AlexaDevice{ID: id, Entity: jstr(m, "entityId"), Name: name, Kind: kind, Actions: acts, Maker: maker, Desc: jstr(m, "friendlyDescription")})
		})
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func alexaHasAppliances(raw []interface{}) bool {
	found := false
	for _, v := range raw {
		alexaWalk(v, func(m map[string]interface{}) {
			if jstr(m, "applianceId") != "" {
				found = true
			}
		})
	}
	return found
}

func alexaActionsFrom(acts, caps []string) []string {
	set := map[string]bool{}
	for _, a := range acts {
		set[a] = true
	}
	for _, c := range caps {
		switch c {
		case "Alexa.PowerController":
			set["turnOn"], set["turnOff"] = true, true
		case "Alexa.BrightnessController":
			set["setBrightness"] = true
		case "Alexa.ColorController":
			set["setColor"] = true
		case "Alexa.ColorTemperatureController":
			set["setColorTemperature"] = true
		case "Alexa.PercentageController":
			set["setPercentage"] = true
		}
	}
	var out []string
	for _, k := range []string{"turnOn", "turnOff", "setBrightness", "setColor", "setColorTemperature", "setPercentage"} {
		if set[k] {
			out = append(out, k)
		}
	}
	return out
}

func alexaKind(types []string) string {
	has := func(names ...string) bool {
		for _, t := range types {
			for _, n := range names {
				if strings.EqualFold(t, n) {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("LIGHT"):
		return "light"
	case has("SMARTPLUG", "SWITCH"):
		return "plug"
	case has("EXTERIOR_BLIND", "INTERIOR_BLIND", "BLINDS", "CURTAIN", "AWNING", "SHUTTER", "GARAGE_DOOR"):
		return "blind"
	case has("TV", "STREAMING_DEVICE", "SET_TOP_BOX", "GAME_CONSOLE", "SPEAKER_TV"):
		return "tv"
	case has("ALEXA_VOICE_ENABLED", "SPEAKERS", "HUB", "AMAZON_ECHO"):
		return ""
	}
	return "other"
}

func (a *alexaCli) fetchEchos() ([]AlexaEcho, error) {
	data, err := a.api("GET", "/api/devices-v2/device?cached=true", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Devices []struct {
			AccountName  string   `json:"accountName"`
			SerialNumber string   `json:"serialNumber"`
			DeviceType   string   `json:"deviceType"`
			DeviceFamily string   `json:"deviceFamily"`
			Online       bool     `json:"online"`
			Owner        string   `json:"deviceOwnerCustomerId"`
			Capabilities []string `json:"capabilities"`
		} `json:"devices"`
	}
	json.Unmarshal(data, &r)
	var out []AlexaEcho
	for _, d := range r.Devices {
		speaks := false
		for _, c := range d.Capabilities {
			if c == "VOLUME_SETTING" || c == "MICROPHONE" {
				speaks = true
			}
		}
		switch d.DeviceFamily {
		case "ECHO", "KNIGHT", "ROOK", "TABLET":
			speaks = true
		}
		if !speaks || d.SerialNumber == "" {
			continue
		}
		out = append(out, AlexaEcho{Serial: d.SerialNumber, Name: d.AccountName, Online: d.Online, Family: d.DeviceFamily, typ: d.DeviceType, owner: d.Owner})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Online && !out[j].Online })
	return out, nil
}

func (a *alexaCli) fetchRoutines() ([]AlexaRoutine, error) {
	data, err := a.api("GET", "/api/behaviors/v2/automations?limit=2000", nil)
	if err != nil {
		return nil, err
	}
	var list []struct {
		AutomationID string          `json:"automationId"`
		Name         *string         `json:"name"`
		Status       string          `json:"status"`
		Sequence     json.RawMessage `json:"sequence"`
		Triggers     []struct {
			Payload struct {
				Utterance  string   `json:"utterance"`
				Utterances []string `json:"utterances"`
			} `json:"payload"`
		} `json:"triggers"`
	}
	json.Unmarshal(data, &list)
	var out []AlexaRoutine
	for _, r := range list {
		if r.AutomationID == "" || len(r.Sequence) == 0 || r.Status == "DISABLED" {
			continue
		}
		name := ""
		if r.Name != nil {
			name = strings.TrimSpace(*r.Name)
		}
		for _, t := range r.Triggers {
			if name != "" {
				break
			}
			if t.Payload.Utterance != "" {
				name = t.Payload.Utterance
			} else if len(t.Payload.Utterances) > 0 {
				name = t.Payload.Utterances[0]
			}
		}
		if name == "" {
			name = "Rutina sin nombre"
		}
		out = append(out, AlexaRoutine{ID: r.AutomationID, Name: strings.ToUpper(name[:1]) + name[1:], seq: r.Sequence})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func alexaGetHome(refresh bool) (*AlexaHome, error) {
	alx.mu.Lock()
	if !refresh && alx.home != nil && time.Since(alx.homeAt) < 2*time.Minute {
		h := *alx.home
		h.Echo = alx.st.Echo
		alx.mu.Unlock()
		return &h, nil
	}
	alx.mu.Unlock()
	devs, err := alx.fetchDevices()
	if err == errAlexaAuth {
		return nil, err
	}
	h := &AlexaHome{Devices: devs}
	var warn []string
	if err != nil {
		warn = append(warn, "Dispositivos: "+err.Error())
	}
	echos, eerr := alx.fetchEchos()
	if eerr != nil {
		warn = append(warn, "Altavoces: "+eerr.Error())
	}
	rts, rerr := alx.fetchRoutines()
	if rerr != nil {
		warn = append(warn, "Rutinas: "+rerr.Error())
	}
	h.Echos, h.Routines = echos, rts
	if h.Devices == nil {
		h.Devices = []AlexaDevice{}
	}
	if h.Routines == nil {
		h.Routines = []AlexaRoutine{}
	}
	if h.Echos == nil {
		h.Echos = []AlexaEcho{}
	}
	h.Warn = strings.Join(warn, " · ")
	alx.mu.Lock()
	alx.routines = map[string]AlexaRoutine{}
	for _, r := range rts {
		alx.routines[r.ID] = r
	}
	alx.echos = echos
	alx.home, alx.homeAt = h, time.Now()
	h2 := *h
	h2.Echo = alx.st.Echo
	alx.mu.Unlock()
	return &h2, nil
}

func (a *alexaCli) device(id string) (AlexaDevice, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.home != nil {
		for _, d := range a.home.Devices {
			if d.ID == id {
				return d, true
			}
		}
	}
	return AlexaDevice{}, false
}

// entityFor: qué identificador usar con /api/phoenix/state.
func (a *alexaCli) entityFor(d AlexaDevice, alt bool) string {
	a.mu.Lock()
	byAppl := a.st.ByAppl
	a.mu.Unlock()
	if alt {
		byAppl = !byAppl
	}
	if byAppl || d.Entity == "" {
		return d.ID
	}
	return d.Entity
}

// --- Estados --------------------------------------------------------------------------

func alexaStates(ids []string) (map[string]AlexaState, error) {
	var devs []AlexaDevice
	for _, id := range ids {
		if d, ok := alx.device(id); ok {
			devs = append(devs, d)
		}
	}
	out := map[string]AlexaState{}
	if len(devs) == 0 {
		return out, nil
	}
	for alt := 0; alt < 2; alt++ {
		byEnt := map[string]string{}
		var reqs []map[string]string
		for _, d := range devs {
			e := alx.entityFor(d, alt == 1)
			byEnt[e] = d.ID
			reqs = append(reqs, map[string]string{"entityId": e, "entityType": "APPLIANCE"})
		}
		got := 0
		for i := 0; i < len(reqs); i += 50 {
			j := i + 50
			if j > len(reqs) {
				j = len(reqs)
			}
			data, err := alx.api("POST", "/api/phoenix/state", map[string]interface{}{"stateRequests": reqs[i:j]})
			if err != nil {
				return out, err
			}
			var r struct {
				DeviceStates []struct {
					Entity struct {
						EntityID string `json:"entityId"`
					} `json:"entity"`
					CapabilityStates []string `json:"capabilityStates"`
				} `json:"deviceStates"`
			}
			json.Unmarshal(data, &r)
			for _, ds := range r.DeviceStates {
				id := byEnt[ds.Entity.EntityID]
				if id == "" {
					continue
				}
				got++
				out[id] = alexaParseState(ds.CapabilityStates)
			}
		}
		if got > 0 {
			if alt == 1 {
				alx.mu.Lock()
				alx.st.ByAppl = !alx.st.ByAppl
				alx.save()
				alx.mu.Unlock()
			}
			break
		}
	}
	return out, nil
}

func alexaParseState(caps []string) AlexaState {
	st := AlexaState{Bri: -1, Pct: -1, Reach: true}
	for _, s := range caps {
		var c struct {
			Namespace string          `json:"namespace"`
			Name      string          `json:"name"`
			Value     json.RawMessage `json:"value"`
		}
		if json.Unmarshal([]byte(s), &c) != nil {
			continue
		}
		switch c.Namespace + "." + c.Name {
		case "Alexa.PowerController.powerState":
			var v string
			json.Unmarshal(c.Value, &v)
			on := v == "ON"
			st.On = &on
		case "Alexa.BrightnessController.brightness":
			json.Unmarshal(c.Value, &st.Bri)
		case "Alexa.PercentageController.percentage":
			json.Unmarshal(c.Value, &st.Pct)
		case "Alexa.RangeController.rangeValue":
			if st.Pct < 0 {
				var f float64
				if json.Unmarshal(c.Value, &f) == nil {
					st.Pct = int(f)
				}
			}
		case "Alexa.ColorController.color":
			var v struct{ Hue, Saturation, Brightness float64 }
			if json.Unmarshal(c.Value, &v) == nil {
				st.Color = hsvHex(v.Hue, v.Saturation, 1)
			}
		case "Alexa.EndpointHealth.connectivity":
			var v struct {
				Value string `json:"value"`
			}
			json.Unmarshal(c.Value, &v)
			st.Reach = v.Value != "UNREACHABLE"
		}
	}
	return st
}

func hsvHex(h, s, v float64) string {
	c := v * s
	hp := h / 60
	x := c * (1 - abs(mod2(hp)-1))
	var r, g, b float64
	switch {
	case hp < 1:
		r, g = c, x
	case hp < 2:
		r, g = x, c
	case hp < 3:
		g, b = c, x
	case hp < 4:
		g, b = x, c
	case hp < 5:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	return fmt.Sprintf("#%02x%02x%02x", int((r+m)*255), int((g+m)*255), int((b+m)*255))
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
func mod2(f float64) float64 {
	for f >= 2 {
		f -= 2
	}
	return f
}

// --- Control -----------------------------------------------------------------------------

var alexaAllowed = map[string]bool{"turnOn": true, "turnOff": true, "setBrightness": true, "setColor": true, "setColorTemperature": true, "setPercentage": true}

func alexaControl(id, action string, params map[string]interface{}) error {
	if !alexaAllowed[action] {
		return errors.New("acción no válida")
	}
	d, ok := alx.device(id)
	if !ok {
		if _, err := alexaGetHome(true); err != nil {
			return err
		}
		if d, ok = alx.device(id); !ok {
			return errors.New("ese dispositivo ya no está en tu cuenta de Alexa")
		}
	}
	p := map[string]interface{}{"action": action}
	for k, v := range params {
		p[k] = v
	}
	var lastErr error
	for alt := 0; alt < 2; alt++ {
		body := map[string]interface{}{"controlRequests": []map[string]interface{}{{"entityId": alx.entityFor(d, alt == 1), "entityType": "APPLIANCE", "parameters": p}}}
		data, err := alx.api("PUT", "/api/phoenix/state", body)
		if err != nil {
			return err
		}
		var r struct {
			ControlResponses []json.RawMessage `json:"controlResponses"`
			Errors           []struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"errors"`
		}
		json.Unmarshal(data, &r)
		if len(r.Errors) == 0 {
			if alt == 1 {
				alx.mu.Lock()
				alx.st.ByAppl = !alx.st.ByAppl
				alx.save()
				alx.mu.Unlock()
			}
			return nil
		}
		e := r.Errors[0]
		switch e.Code {
		case "ENDPOINT_UNREACHABLE", "TARGET_ENDPOINT_UNREACHABLE":
			return fmt.Errorf("%s no responde (¿está desenchufado o sin wifi?)", d.Name)
		}
		lastErr = fmt.Errorf("Alexa no pudo hacerlo: %s", strings.TrimSpace(e.Code+" "+e.Message))
	}
	return lastErr
}

// --- Rutinas y «Decir a Alexa» ----------------------------------------------------------------

func (a *alexaCli) pickEcho() (AlexaEcho, error) {
	a.mu.Lock()
	echos, want := a.echos, a.st.Echo
	a.mu.Unlock()
	if echos == nil {
		var err error
		if echos, err = a.fetchEchos(); err != nil {
			return AlexaEcho{}, err
		}
		a.mu.Lock()
		a.echos = echos
		a.mu.Unlock()
	}
	for _, e := range echos {
		if e.Serial == want {
			return e, nil
		}
	}
	for _, e := range echos {
		if e.Online {
			return e, nil
		}
	}
	if len(echos) > 0 {
		return echos[0], nil
	}
	return AlexaEcho{}, errors.New("No hay ningún altavoz Echo en tu cuenta para ejecutar esto")
}

func (a *alexaCli) runSequence(behavior, seq string, e AlexaEcho) error {
	r := strings.NewReplacer(
		`"ALEXA_CURRENT_DEVICE_TYPE"`, `"`+e.typ+`"`,
		`"ALEXA_CURRENT_DSN"`, `"`+e.Serial+`"`,
		`"ALEXA_CUSTOMER_ID"`, `"`+e.owner+`"`,
		`"ALEXA_CURRENT_LOCALE"`, `"es-ES"`,
	)
	_, err := a.api("POST", "/api/behaviors/preview", map[string]string{"behaviorId": behavior, "sequenceJson": r.Replace(seq), "status": "ENABLED"})
	return err
}

func alexaRoutine(id string) error {
	alx.mu.Lock()
	rt, ok := alx.routines[id]
	alx.mu.Unlock()
	if !ok {
		if _, err := alexaGetHome(true); err != nil {
			return err
		}
		alx.mu.Lock()
		rt, ok = alx.routines[id]
		alx.mu.Unlock()
		if !ok {
			return errors.New("esa rutina ya no existe")
		}
	}
	e, err := alx.pickEcho()
	if err != nil {
		return err
	}
	return alx.runSequence(rt.ID, string(rt.seq), e)
}

func alexaSay(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("escribe qué quieres decirle a Alexa")
	}
	if len([]rune(text)) > 300 {
		return errors.New("el texto es demasiado largo")
	}
	e, err := alx.pickEcho()
	if err != nil {
		return err
	}
	seq := map[string]interface{}{
		"@type": "com.amazon.alexa.behaviors.model.Sequence",
		"startNode": map[string]interface{}{
			"@type":   "com.amazon.alexa.behaviors.model.OpaquePayloadOperationNode",
			"type":    "Alexa.TextCommand",
			"skillId": "amzn1.ask.1p.tellalexa",
			"operationPayload": map[string]string{
				"deviceType": e.typ, "deviceSerialNumber": e.Serial, "locale": "es-ES",
				"customerId": e.owner, "text": strings.ToLower(text),
			},
		},
	}
	b, _ := json.Marshal(seq)
	return alx.runSequence("PREVIEW", string(b), e)
}

func alexaSetEcho(serial string) {
	alx.mu.Lock()
	alx.load()
	alx.st.Echo = serial
	alx.save()
	alx.mu.Unlock()
}

func registerAlexaAPI() {
	api("alexaStatus", func() AlexaStatus { return alexaStatusNow() })
	api("alexaLogin", func(variant int) string { return alexaLoginURL(variant) })
	api("alexaLogout", func() { alexaLogout() })
	api("alexaClearError", func() { alx.setErr("") })
	api("alexaHome", func(refresh bool) (*AlexaHome, error) { return alexaGetHome(refresh) })
	api("alexaStates", func(ids []string) (map[string]AlexaState, error) { return alexaStates(ids) })
	api("alexaControl", func(id, action string, params map[string]interface{}) error { return alexaControl(id, action, params) })
	api("alexaRoutine", func(id string) error { return alexaRoutine(id) })
	api("alexaSay", func(text string) error { return alexaSay(text) })
	api("alexaSetEcho", func(serial string) { alexaSetEcho(serial) })
}
