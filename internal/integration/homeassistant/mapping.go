package homeassistant

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// stateObject is the part of a Home Assistant state object NaviDock reads
// (GET /api/states/<entity_id>); everything else is ignored.
type stateObject struct {
	EntityID    string
	State       string
	LastChanged string
	Name        string
	Unit        string
	DeviceClass string
	// Climate and cover attributes (M13a2); absent when missing or not a number.
	CurrentTemp, Target *float64
	HVACAction          string
	Position            *int64
}

// attrNumber reads a finite JSON number attribute; text, null and anything
// else is absent.
func attrNumber(raw json.RawMessage) *float64 {
	if len(raw) == 0 || raw[0] != '-' && (raw[0] < '0' || raw[0] > '9') {
		return nil
	}
	f, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

// attrPosition reads a cover position: a whole number from 0 to 100.
func attrPosition(raw json.RawMessage) *int64 {
	f := attrNumber(raw)
	if f == nil || *f != math.Trunc(*f) || *f < 0 || *f > 100 {
		return nil
	}
	n := int64(*f)
	return &n
}

// parseState reads a state object; one without entity_id or state is not one.
func parseState(body []byte) (stateObject, error) {
	var raw struct {
		EntityID    *string                    `json:"entity_id"`
		State       *string                    `json:"state"`
		LastChanged string                     `json:"last_changed"`
		Attributes  map[string]json.RawMessage `json:"attributes"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return stateObject{}, invalid(err)
	}
	if raw.EntityID == nil || raw.State == nil {
		return stateObject{}, invalid(errors.New("state object without entity_id or state"))
	}
	attr := func(k string) string {
		var s string
		_ = json.Unmarshal(raw.Attributes[k], &s) // not a string: left out
		return strings.TrimSpace(s)
	}
	return stateObject{
		EntityID: *raw.EntityID, State: *raw.State, LastChanged: raw.LastChanged,
		Name: attr("friendly_name"), Unit: attr("unit_of_measurement"), DeviceClass: attr("device_class"),
		CurrentTemp: attrNumber(raw.Attributes["current_temperature"]), Target: attrNumber(raw.Attributes["temperature"]),
		HVACAction: attr("hvac_action"), Position: attrPosition(raw.Attributes["current_position"]),
	}, nil
}

// binaryWords are the words of a binary sensor's on and off states by
// device class, as Home Assistant shows them.
var binaryWords = map[string][2]string{
	"door": {"open", "closed"}, "garage_door": {"open", "closed"}, "opening": {"open", "closed"}, "window": {"open", "closed"},
	"motion": {"detected", "clear"}, "occupancy": {"detected", "clear"}, "presence": {"detected", "clear"},
	"moving": {"detected", "clear"}, "sound": {"detected", "clear"}, "vibration": {"detected", "clear"},
	"smoke": {"detected", "clear"}, "gas": {"detected", "clear"}, "carbon_monoxide": {"detected", "clear"},
	"tamper":       {"detected", "clear"},
	"moisture":     {"wet", "dry"},
	"connectivity": {"connected", "disconnected"},
	"battery":      {"low", "normal"},
	"problem":      {"problem", "ok"},
	"lock":         {"unlocked", "locked"}, // HA: on means unlocked
}

var sensorIcons = map[string]string{
	"temperature": "temperature", "humidity": "humidity", "moisture": "humidity",
	"power": "power", "energy": "power", "voltage": "power", "current": "power", "apparent_power": "power",
	"battery": "battery",
}

var binaryIcons = map[string]string{
	"door": "door", "garage_door": "door", "opening": "door", "window": "window",
	"motion": "motion", "occupancy": "motion", "presence": "motion",
	"moisture": "humidity", "battery": "battery", "lock": "lock",
}

// Raw states that are words of the view's vocabulary, per domain.
var (
	lockStates  = []string{"locked", "unlocked", "jammed", "open", "opening"}
	coverStates = []string{"open", "closed", "opening", "closing"}
)

// toEntity maps a state object onto an `entities` row (ADR 0031; the table
// is in the M6a spec).
//
// climateUnit is the instance's temperature unit, which climate rows use
// (their state objects carry none).
func toEntity(id string, so stateObject, climateUnit string) integration.Entity {
	e := integration.Entity{ID: id, Name: so.Name, Status: "ok", Kind: "sensor", Icon: "generic"}
	if e.Name == "" {
		e.Name = id
	}
	if t, err := time.Parse(time.RFC3339Nano, so.LastChanged); err == nil {
		e.ChangedAt = t.UTC().Format(time.RFC3339)
	}
	domain, _, _ := strings.Cut(id, ".")
	var words [2]string // on and off words of a binary or toggle entity
	switch domain {
	case "sensor":
		e.Icon = iconOr(sensorIcons[so.DeviceClass])
	case "binary_sensor":
		e.Kind, e.Icon = "binary", iconOr(binaryIcons[so.DeviceClass])
		words = [2]string{"on", "off"}
		if w, ok := binaryWords[so.DeviceClass]; ok {
			words = w
		}
	case "switch", "input_boolean":
		e.Kind, e.Icon, words = "toggle", "switch", [2]string{"on", "off"}
	case "light":
		e.Kind, e.Icon, words = "toggle", "light", [2]string{"on", "off"}
	case "fan":
		e.Kind, e.Icon, words = "toggle", "fan", [2]string{"on", "off"}
	case "lock":
		e.Icon = "lock"
	case "cover":
		e.Icon = "cover"
	case "climate":
		e.Icon = "thermostat"
	case "person", "device_tracker":
		e.Icon = "person"
	}
	switch so.State {
	case "unavailable":
		e.Status = "unavailable"
		return e
	case "unknown":
		e.StateKey = "unknown"
		return e
	}
	e.Unit = so.Unit
	switch {
	case domain == "climate":
		climateRow(&e, so, climateUnit)
	case words[0] != "":
		on := so.State == "on"
		e.On = &on
		switch so.State {
		case "on":
			e.StateKey = words[0]
		case "off":
			e.StateKey = words[1]
		default:
			e.State = so.State
		}
	case domain == "lock" && slices.Contains(lockStates, so.State),
		domain == "cover" && slices.Contains(coverStates, so.State):
		e.StateKey = so.State
		if domain == "cover" {
			e.Position = so.Position
		}
	case (domain == "person" || domain == "device_tracker") && so.State == "home":
		e.StateKey = "home"
	case (domain == "person" || domain == "device_tracker") && so.State == "not_home":
		e.StateKey = "away"
	default:
		e.State = so.State
	}
	return e
}

// climateRow fills a thermostat row (M13a2): the measured temperature as the
// state, the target, and what it is doing.
func climateRow(e *integration.Entity, so stateObject, unit string) {
	e.Unit = unit
	if so.CurrentTemp != nil {
		e.State = strconv.FormatFloat(*so.CurrentTemp, 'f', -1, 64)
	}
	if so.Target != nil && math.Abs(*so.Target) <= 1e15 { // what the view keeps
		e.Target = so.Target
	}
	switch {
	case slices.Contains(integration.EntityActivities, so.HVACAction):
		e.Activity = so.HVACAction
	case so.State == "off":
		e.Activity = "off"
	}
}

func iconOr(icon string) string {
	if icon == "" {
		return "generic"
	}
	return icon
}

var number = regexp.MustCompile(`^-?\d+(\.\d+)?([eE][+-]?\d+)?$`)

// maxStatValue is the longest stat value the view keeps.
const maxStatValue = 16

// stat is the first available row with a numeric state that fits the stat,
// e.g. a temperature. A longer state is written shorter ("1.5e+20") rather
// than cut, which would change its value; one that still does not fit is
// skipped.
func stat(rows []integration.Entity) *integration.Stat {
	for _, r := range rows {
		if r.Status != "ok" || r.StateKey != "" || strings.HasPrefix(r.ID, "climate.") || !number.MatchString(r.State) {
			continue
		}
		f, err := strconv.ParseFloat(r.State, 64) // refuses numbers out of range
		if err != nil {
			continue
		}
		v := r.State
		if len(v) > maxStatValue {
			v = strconv.FormatFloat(f, 'g', -1, 64)
		}
		if len(v) <= maxStatValue {
			return &integration.Stat{Value: v, Unit: r.Unit, Label: r.Name}
		}
	}
	return nil
}
