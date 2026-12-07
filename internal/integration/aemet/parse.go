package aemet

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration/textenc"
)

const maxDays = 7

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

// The fields of AEMET's daily forecast this card uses; others are ignored.
type daily struct {
	Nombre     string `json:"nombre"`
	Prediccion struct {
		Dia []struct {
			Fecha             string   `json:"fecha"`
			EstadoCielo       []period `json:"estadoCielo"`
			ProbPrecipitacion []period `json:"probPrecipitacion"`
			Temperatura       struct {
				Maxima json.RawMessage `json:"maxima"`
				Minima json.RawMessage `json:"minima"`
			} `json:"temperatura"`
		} `json:"dia"`
	} `json:"prediccion"`
}

// period is one value of a day: a string (sky code) or a number (chance of
// rain), for a period such as "00-24".
type period struct {
	Value   json.RawMessage `json:"value"`
	Periodo string          `json:"periodo"`
}

// text is a period's value as a string: a JSON string or number.
func (p period) text() string {
	var s string
	if json.Unmarshal(p.Value, &s) == nil {
		return strings.TrimSpace(s)
	}
	var n json.Number
	if json.Unmarshal(p.Value, &n) == nil {
		return n.String()
	}
	return ""
}

// pick returns the value for the whole day: "00-24", else the afternoon,
// else the morning, else the first period with a value.
func pick(ps []period) string {
	for _, want := range []string{"00-24", "12-24", "00-12"} {
		for _, p := range ps {
			if p.Periodo == want {
				if v := p.text(); v != "" {
					return v
				}
			}
		}
	}
	for _, p := range ps {
		if v := p.text(); v != "" {
			return v
		}
	}
	return ""
}

// whole reads a whole number from a JSON number or numeric string.
func whole(raw json.RawMessage) (int, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return number(s)
	}
	return number(string(raw))
}

// number reads a whole number from text such as "12" or "12.6".
func number(s string) (int, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > 1000 {
		return 0, false
	}
	return int(math.Round(f)), true
}

// charsetOf returns the charset parameter of a Content-Type, "" if none.
func charsetOf(contentType string) string {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	return params["charset"]
}

// decode returns body as UTF-8: by its charset when given, else as is when it
// is valid UTF-8, else as ISO-8859-15 (what AEMET sends).
func decode(body []byte, charset string) ([]byte, error) {
	if charset == "" {
		if utf8.Valid(body) {
			return body, nil
		}
		charset = "iso-8859-15"
	}
	r, err := textenc.Reader(charset, bytes.NewReader(body))
	if err != nil {
		return nil, invalid(err)
	}
	return io.ReadAll(r)
}

// parseDaily maps AEMET's daily forecast to the forecast view.
func parseDaily(body []byte, charset string) (forecast, error) {
	text, err := decode(body, charset)
	if err != nil {
		return forecast{}, err
	}
	var all []daily
	if err := json.Unmarshal(text, &all); err != nil {
		return forecast{}, invalid(err)
	}
	if len(all) == 0 {
		return forecast{}, invalid(errors.New("no forecast"))
	}
	d := all[0]
	f := forecast{Place: strings.TrimSpace(d.Nombre)}
	for _, x := range d.Prediccion.Dia {
		if len(f.Days) == maxDays {
			break
		}
		lo, okLo := whole(x.Temperatura.Minima)
		hi, okHi := whole(x.Temperatura.Maxima)
		if !okLo || !okHi || len(x.Fecha) < 10 {
			continue
		}
		out := day{Date: x.Fecha[:10], Condition: condition(pick(x.EstadoCielo)), Min: lo, Max: hi}
		if p, ok := number(pick(x.ProbPrecipitacion)); ok && p >= 0 && p <= 100 {
			out.PrecipProb = &p
		}
		f.Days = append(f.Days, out)
	}
	if len(f.Days) == 0 {
		return forecast{}, invalid(errors.New("no day with temperatures"))
	}
	return f, nil
}

// condition maps an estadoCielo code to the UI's vocabulary; a trailing "n"
// (night) is ignored. The codes are those of the descriptions AEMET sends.
func condition(code string) string {
	n, err := strconv.Atoi(strings.TrimSuffix(code, "n"))
	if err != nil {
		return "unknown"
	}
	switch {
	case n == 11:
		return "clear"
	case n == 12, n == 13, n == 17:
		return "partly-cloudy"
	case n == 14, n == 15:
		return "cloudy"
	case n == 16:
		return "overcast"
	case n >= 23 && n <= 26:
		return "rain"
	case n >= 43 && n <= 46:
		return "drizzle"
	case n >= 33 && n <= 36, n >= 71 && n <= 74:
		return "snow"
	case n >= 51 && n <= 54, n >= 61 && n <= 64:
		return "thunderstorm"
	case n >= 81 && n <= 83:
		return "fog"
	}
	return "unknown"
}
