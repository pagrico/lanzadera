//go:build windows

package main

// Preferencias de los dispositivos de audio: cuáles se muestran en el menú
// rápido y en el móvil, y con qué nombre. Muchos PCs tienen salidas que no se
// usan nunca (HDMI de cada monitor, altavoces virtuales…).

import (
	"strings"
)

// AudioChoice es un dispositivo tal como lo ven el menú rápido, Ajustes y el móvil.
type AudioChoice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`     // nombre a mostrar (el propio o el que puso el usuario)
	RealName string `json:"realName"` // nombre de Windows
	Default  bool   `json:"default"`
	Hidden   bool   `json:"hidden"`
	Icon     string `json:"icon"` // speaker | headphones | tv | mic | headset
}

// AudioLists son las salidas y entradas.
type AudioLists struct {
	Outputs []AudioChoice `json:"outputs"`
	Inputs  []AudioChoice `json:"inputs"`
}

func audioIcon(name string, input bool) string {
	n := strings.ToLower(name)
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("headset", "cascos", "diadema", "arctis", "hyperx", "kraken", "airpods", "buds"):
		return "headset"
	case input:
		return "mic"
	case has("auricular", "headphone", "earphone", "cascos"):
		return "headphones"
	case has("tv", "hdmi", "displayport", "nvidia", "amd high definition", "intel(r) display", "monitor", "lg ", "samsung", "sony", "philips"):
		return "tv"
	}
	return "speaker"
}

func audioChoices(list []AudioDevice, input bool, onlyVisible bool) []AudioChoice {
	s := GetSettings()
	hidden := map[string]bool{}
	for _, id := range s.AudioHidden {
		hidden[id] = true
	}
	out := []AudioChoice{}
	for _, d := range list {
		c := AudioChoice{ID: d.ID, Name: d.Name, RealName: d.Name, Default: d.Default, Hidden: hidden[d.ID], Icon: audioIcon(d.Name, input)}
		if alias := strings.TrimSpace(s.AudioNames[d.ID]); alias != "" {
			c.Name = alias
		}
		// El que está en uso se enseña siempre, aunque esté oculto.
		if onlyVisible && c.Hidden && !c.Default {
			continue
		}
		out = append(out, c)
	}
	return out
}

// audioLists devuelve los dispositivos (todos, o solo los visibles).
func audioLists(onlyVisible bool) AudioLists {
	o, _ := ListOutputs()
	i, _ := ListInputs()
	return AudioLists{Outputs: audioChoices(o, false, onlyVisible), Inputs: audioChoices(i, true, onlyVisible)}
}

// currentAudioName: nombre (o alias) del dispositivo predeterminado.
func currentAudioName(input bool) string {
	var l []AudioDevice
	if input {
		l, _ = ListInputs()
	} else {
		l, _ = ListOutputs()
	}
	for _, c := range audioChoices(l, input, false) {
		if c.Default {
			return c.Name
		}
	}
	return ""
}

func setAudioHidden(id string, hide bool) {
	s := GetSettings()
	var out []string
	for _, x := range s.AudioHidden {
		if x != id {
			out = append(out, x)
		}
	}
	if hide {
		out = append(out, id)
	}
	s.AudioHidden = out
	SaveSettings(s)
}

func setAudioName(id, name string) {
	s := GetSettings()
	m := map[string]string{}
	for k, v := range s.AudioNames {
		m[k] = v
	}
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	if name == "" {
		delete(m, id)
	} else {
		m[id] = name
	}
	s.AudioNames = m
	SaveSettings(s)
}

// chooseAudio cambia la salida o la entrada predeterminada y lo avisa.
func chooseAudio(id string, announce bool) error {
	if err := SetDefaultAudio(id); err != nil {
		return err
	}
	if announce {
		for _, input := range []bool{false, true} {
			var l []AudioDevice
			if input {
				l, _ = ListInputs()
			} else {
				l, _ = ListOutputs()
			}
			for _, c := range audioChoices(l, input, false) {
				if c.ID == id {
					t := "Sonido por: "
					if input {
						t = "Micrófono: "
					}
					showOSD(t+c.Name, "#4f8cff", "Hasta el próximo cambio de modo de pantalla")
				}
			}
		}
	}
	return nil
}
