package openmeteo

import (
	"encoding/json"
	"errors"
	"math"
	"time"
)

// forecast is the data of the "forecast" view (ADR 0017).
type forecast struct {
	Place string `json:"place"`
	Days  []day  `json:"days"`
}

type day struct {
	Date       string `json:"date"`
	Condition  string `json:"condition"`
	Min        int    `json:"min"`
	Max        int    `json:"max"`
	PrecipProb *int   `json:"precipProb,omitempty"`
}

// The fields of Open-Meteo's daily answer this card uses: parallel arrays,
// any value of which may be null.
type dailyAnswer struct {
	Daily *struct {
		Time        []string   `json:"time"`
		WeatherCode []*float64 `json:"weather_code"`
		Max         []*float64 `json:"temperature_2m_max"`
		Min         []*float64 `json:"temperature_2m_min"`
		Precip      []*float64 `json:"precipitation_probability_max"`
	} `json:"daily"`
}

// at returns the i-th value of a parallel array, nil when absent or null.
func at(a []*float64, i int) *float64 {
	if i < len(a) {
		return a[i]
	}
	return nil
}

// degrees rounds a temperature to whole degrees; ok is false for a missing,
// non-finite or absurd value.
func degrees(v *float64) (int, bool) {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || math.Abs(*v) > 1000 {
		return 0, false
	}
	return int(math.Round(*v)), true
}

// parseDaily maps Open-Meteo's answer to the forecast view, at most limit
// days; a day without both temperatures is skipped.
func parseDaily(body []byte, limit int) (forecast, error) {
	var a dailyAnswer
	if err := json.Unmarshal(body, &a); err != nil {
		return forecast{}, invalid(err)
	}
	if a.Daily == nil || len(a.Daily.Time) == 0 {
		return forecast{}, invalid(errors.New("no daily forecast"))
	}
	var f forecast
	for i, date := range a.Daily.Time {
		if len(f.Days) == limit {
			break
		}
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return forecast{}, invalid(errors.New("bad date"))
		}
		lo, okLo := degrees(at(a.Daily.Min, i))
		hi, okHi := degrees(at(a.Daily.Max, i))
		if !okLo || !okHi {
			continue
		}
		d := day{Date: date, Min: lo, Max: hi}
		var code *int
		if c, ok := degrees(at(a.Daily.WeatherCode, i)); ok {
			code = &c
		}
		d.Condition = condition(code)
		if p, ok := degrees(at(a.Daily.Precip, i)); ok && p >= 0 && p <= 100 {
			d.PrecipProb = &p
		}
		f.Days = append(f.Days, d)
	}
	if len(f.Days) == 0 {
		return forecast{}, invalid(errNoDays)
	}
	return f, nil
}

// condition maps a WMO weather code, as listed in the Open-Meteo docs, to the
// UI's vocabulary; anything else is "unknown".
func condition(code *int) string {
	if code == nil {
		return "unknown"
	}
	switch c := *code; {
	case c == 0, c == 1:
		return "clear"
	case c == 2:
		return "partly-cloudy"
	case c == 3:
		return "overcast"
	case c == 45, c == 48:
		return "fog"
	case c == 51, c == 53, c == 55:
		return "drizzle"
	case c == 56, c == 57, c == 66, c == 67:
		return "sleet"
	case c == 61, c == 63, c == 65:
		return "rain"
	case c == 71, c == 73, c == 75, c == 77, c == 85, c == 86:
		return "snow"
	case c >= 80 && c <= 82:
		return "showers"
	case c == 95, c == 96, c == 97, c == 99:
		return "thunderstorm"
	}
	return "unknown"
}
