package integration

import (
	"encoding/json"
	"slices"
)

// The `entities` view (ADR 0031): rows of named things with a state, such
// as Home Assistant entities. Integrations map their upstream values onto
// these closed vocabularies; the UI translates and draws them.
var (
	EntityStatuses = []string{"ok", "unavailable", "not_found"}
	EntityKinds    = []string{"sensor", "binary", "toggle"}
	EntityStates   = []string{
		"on", "off", "open", "closed", "opening", "closing", "detected", "clear", "wet", "dry",
		"connected", "disconnected", "low", "normal", "problem", "ok", "locked", "unlocked", "jammed",
		"home", "away", "unknown",
	}
	EntityIcons = []string{
		"generic", "temperature", "humidity", "power", "battery", "door", "window", "motion",
		"light", "switch", "lock", "person", "fan", "cover", "thermostat", "camera",
	}
	// EntityActivities is what a thermostat is doing (ADR 0068).
	EntityActivities = []string{"heating", "cooling", "idle", "drying", "fan", "preheating", "defrosting", "off"}
)

// Limits of the `entities` view (ADR 0031).
const (
	maxEntityID    = 255
	maxEntityName  = 100
	maxEntityState = 64
	maxEntityUnit  = 16
)

// Entity is one row of the `entities` view.
type Entity struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Kind      string `json:"kind"`
	On        *bool  `json:"on,omitempty"`
	State     string `json:"state,omitempty"`
	StateKey  string `json:"stateKey,omitempty"`
	Unit      string `json:"unit,omitempty"`
	Icon      string `json:"icon"`
	ChangedAt string `json:"changedAt,omitempty"`
	// Target, Activity and Position (ADR 0068): a thermostat's target
	// temperature and what it is doing, a cover's opening 0-100.
	Target   *float64 `json:"target,omitempty"`
	Activity string   `json:"activity,omitempty"`
	Position *int64   `json:"position,omitempty"`
}

// entityIn is a row as it arrives: the new fields stay raw so a bad one is
// dropped instead of spoiling the value.
type entityIn struct {
	Entity
	Target   json.RawMessage `json:"target"`
	Activity json.RawMessage `json:"activity"`
	Position json.RawMessage `json:"position"`
}

// EntitiesData is the data of the `entities` view.
type EntitiesData struct {
	Items []Entity `json:"items"`
}

// checkEntities: 1–50 rows (more are cut), each with an id, a name, a known
// status and kind; optional fields that do not apply are dropped.
func checkEntities(raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Items *[]entityIn `json:"items"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil || len(*in.Items) == 0 {
		return nil, invalidValue("entities: no items")
	}
	out := EntitiesData{Items: make([]Entity, 0, min(len(*in.Items), maxListItems))}
	for i, row := range *in.Items {
		if i == maxListItems {
			break
		}
		e := row.Entity
		e.ID = cleanText(e.ID, maxEntityID)
		e.Name = cleanText(e.Name, maxEntityName)
		if e.ID == "" || e.Name == "" {
			return nil, invalidValue("entities item %d: no id or name", i)
		}
		if !slices.Contains(EntityStatuses, e.Status) || !slices.Contains(EntityKinds, e.Kind) {
			return nil, invalidValue("entities item %d: status %q kind %q", i, e.Status, e.Kind)
		}
		if !slices.Contains(EntityIcons, e.Icon) {
			e.Icon = "generic"
		}
		e.ChangedAt = cleanTime(e.ChangedAt)
		if e.Status != "ok" {
			e.State, e.StateKey, e.Unit, e.On = "", "", "", nil
		} else {
			if v, ok := finiteNumber(row.Target); ok {
				e.Target = &v
			}
			var act string
			if json.Unmarshal(row.Activity, &act) == nil && slices.Contains(EntityActivities, act) {
				e.Activity = act
			}
			if n, ok := boundedInt(row.Position, 0, 100); ok {
				e.Position = &n
			}
		}
		if e.Kind == "sensor" {
			e.On = nil
		}
		e.State = cleanText(e.State, maxEntityState)
		e.Unit = cleanText(e.Unit, maxEntityUnit)
		if !slices.Contains(EntityStates, e.StateKey) {
			e.StateKey = ""
		}
		out.Items = append(out.Items, e)
	}
	return json.Marshal(out)
}
