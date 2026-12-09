package frigate

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// event is the part of Frigate's EventResponse the card shows. sub_label (a
// recognised face or plate) and inline thumbnails are never read (ADR 0045);
// the id names the event's thumbnail (ADR 0047).
type event struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Camera    string   `json:"camera"`
	Zones     []string `json:"zones"`
	StartTime *float64 `json:"start_time"`
}

func parseEvents(body []byte) ([]event, error) {
	var events []event
	if err := json.Unmarshal(body, &events); err != nil {
		return nil, &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
	}
	if events == nil {
		return nil, &integration.Error{Code: integration.CodeInvalidResponse, Err: errNotArray}
	}
	return events, nil
}

var errNotArray = errors.New("events: not an array")

// listItem is one row of the `list` view.
type listItem struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey,omitempty"`
	Source   string `json:"source,omitempty"`
	Time     string `json:"time,omitempty"`
	// Image references the event's thumbnail, served by the host's image
	// route for this card (ADR 0047).
	Image string `json:"image,omitempty"`
}

// listData builds the list of the newest limit usable events, in Frigate's
// order (newest first).
func listData(events []event, limit int) map[string][]listItem {
	items := []listItem{}
	for _, e := range events {
		if len(items) == limit {
			break
		}
		label, camera := strings.TrimSpace(e.Label), strings.TrimSpace(e.Camera)
		if label == "" || camera == "" || e.StartTime == nil || math.IsNaN(*e.StartTime) || math.IsInf(*e.StartTime, 0) || *e.StartTime <= 0 {
			continue
		}
		it := listItem{Title: label, Source: camera}
		if integration.ImageTargetPattern.MatchString(e.ID) {
			it.Image = imageRef + e.ID
		}
		if knownLabels[label] {
			it.TitleKey = "label." + label
		}
		var zones []string
		for _, z := range e.Zones {
			if z = strings.TrimSpace(z); z != "" {
				zones = append(zones, z)
			}
		}
		if len(zones) > 0 {
			it.Source += " · " + strings.Join(zones, ", ")
		}
		sec, frac := math.Modf(*e.StartTime)
		it.Time = time.Unix(int64(sec), int64(frac*1e9)).UTC().Format(time.RFC3339)
		items = append(items, it)
	}
	return map[string][]listItem{"items": items}
}

// labelTexts are the labels Frigate's default model and Frigate+ commonly
// report, in English and Spanish (ADR 0045); others are shown as given.
var labelTexts = map[string][2]string{
	"person":        {"Person", "Persona"},
	"car":           {"Car", "Coche"},
	"motorcycle":    {"Motorcycle", "Moto"},
	"bicycle":       {"Bicycle", "Bicicleta"},
	"bus":           {"Bus", "Autobús"},
	"truck":         {"Truck", "Camión"},
	"boat":          {"Boat", "Barco"},
	"dog":           {"Dog", "Perro"},
	"cat":           {"Cat", "Gato"},
	"bird":          {"Bird", "Pájaro"},
	"horse":         {"Horse", "Caballo"},
	"deer":          {"Deer", "Ciervo"},
	"bear":          {"Bear", "Oso"},
	"fox":           {"Fox", "Zorro"},
	"raccoon":       {"Raccoon", "Mapache"},
	"squirrel":      {"Squirrel", "Ardilla"},
	"rabbit":        {"Rabbit", "Conejo"},
	"package":       {"Package", "Paquete"},
	"face":          {"Face", "Cara"},
	"license_plate": {"License plate", "Matrícula"},
}

var knownLabels = func() map[string]bool {
	m := map[string]bool{}
	for k := range labelTexts {
		m[k] = true
	}
	return m
}()

// texts are the manifest's texts: fields, help and label names.
func texts() map[string]map[string]string {
	en := map[string]string{
		"connection":  "Frigate",
		"url":         "Address",
		"urlHelp":     "Address of Frigate, e.g. http://frigate.local:5000. Port 5000 needs no login and gives full access to Frigate: use it only inside your home network. Port 8971 (https://frigate.local:8971) asks for a login: then also fill in the token below.",
		"access":      "Bearer token (optional)",
		"accessHelp":  "Leave empty for port 5000. For port 8971 or a proxy that checks a token, paste a token of a Frigate user with the viewer role. A Frigate login token expires after its session length (24 hours by default): raise auth.session_length in Frigate or use a proxy token.",
		"events":      "Frigate events",
		"instance":    "Frigate",
		"cameras":     "Cameras",
		"camerasHelp": "Camera names as in Frigate's config, e.g. front_door. Empty: all cameras.",
		"labels":      "Objects",
		"labelsHelp":  "Labels to show, e.g. person or car. Empty: all objects.",
		"limit":       "Events shown",
		"cameraCard":  "Frigate camera",
		"camera":      "Camera",
		"cameraHelp":  "Camera name as in Frigate's config, e.g. front_door. The card shows its latest snapshot.",
		"statsCard":   "Frigate stats",
	}
	es := map[string]string{
		"connection":  "Frigate",
		"url":         "Dirección",
		"urlHelp":     "Dirección de Frigate, p. ej. http://frigate.local:5000. El puerto 5000 no pide inicio de sesión y da acceso completo a Frigate: úsalo solo dentro de tu red de casa. El puerto 8971 (https://frigate.local:8971) pide inicio de sesión: entonces rellena también el token de abajo.",
		"access":      "Token bearer (opcional)",
		"accessHelp":  "Déjalo vacío para el puerto 5000. Para el puerto 8971 o un proxy que comprueba un token, pega un token de un usuario de Frigate con el rol viewer. Un token de inicio de sesión de Frigate caduca tras la duración de la sesión (24 horas por defecto): súbela con auth.session_length en Frigate o usa un token del proxy.",
		"events":      "Eventos de Frigate",
		"instance":    "Frigate",
		"cameras":     "Cámaras",
		"camerasHelp": "Nombres de cámara como en la configuración de Frigate, p. ej. front_door. Vacío: todas las cámaras.",
		"labels":      "Objetos",
		"labelsHelp":  "Etiquetas que mostrar, p. ej. person o car. Vacío: todos los objetos.",
		"limit":       "Eventos mostrados",
		"cameraCard":  "Cámara de Frigate",
		"camera":      "Cámara",
		"cameraHelp":  "Nombre de la cámara como en la configuración de Frigate, p. ej. front_door. La tarjeta muestra su última imagen.",
		"statsCard":   "Estadísticas de Frigate",
	}
	for k, v := range labelTexts {
		en["label."+k], es["label."+k] = v[0], v[1]
	}
	return map[string]map[string]string{"en": en, "es": es}
}
