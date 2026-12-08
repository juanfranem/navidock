package aemet

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	hourlyPath   = "/api/prediccion/especifica/municipio/horaria/"
	defaultHours = 24
	minHours     = 12
	maxHours     = 48
)

// hourlyData is the `list` data of aemet.hourly: one item per hour. The hour
// is the item's source ("14:00", with the month and day after the first
// day); the sky is its title (a titleKey of the manifest's texts); the
// summary is "15 °C · 40 %": temperature and chance of rain.
type hourlyData struct {
	Items []hourItem `json:"items"`
}

type hourItem struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey"`
	Source   string `json:"source"`
	Summary  string `json:"summary"`
}

// The fields of AEMET's hourly forecast this card uses. Within a day every
// period is an hour "00".."23"; chances of rain come in ranges such as
// "0107" (from 01 to 07) or "1901" (through midnight).
type hourly struct {
	Nombre     string `json:"nombre"`
	Prediccion struct {
		Dia []struct {
			Fecha             string   `json:"fecha"`
			EstadoCielo       []period `json:"estadoCielo"`
			Temperatura       []period `json:"temperatura"`
			ProbPrecipitacion []period `json:"probPrecipitacion"`
		} `json:"dia"`
	} `json:"prediccion"`
}

// hourOf reads an hour from a period such as "07".
func hourOf(periodo string) (int, bool) {
	h, err := strconv.Atoi(periodo)
	if err != nil || len(periodo) != 2 || h < 0 || h > 23 {
		return 0, false
	}
	return h, true
}

// chanceAt returns the chance of rain of hour h from the ranges of a day:
// a range covers its first hour up to, not including, its last one.
func chanceAt(ps []period, h int) (int, bool) {
	for _, p := range ps {
		if len(p.Periodo) != 4 {
			continue
		}
		from, err1 := strconv.Atoi(p.Periodo[:2])
		to, err2 := strconv.Atoi(p.Periodo[2:])
		if err1 != nil || err2 != nil || from < 0 || from > 23 || to < 0 || to > 24 {
			continue
		}
		in := h >= from && h < to
		if from >= to { // through midnight
			in = h >= from || h < to
		}
		if !in {
			continue
		}
		if n, ok := number(p.text()); ok && n >= 0 && n <= 100 {
			return n, true
		}
	}
	return 0, false
}

// parseHourly maps AEMET's hourly forecast to the next `hours` hours.
func parseHourly(body []byte, charset string, hours int) (hourlyData, *integration.Stat, error) {
	text, err := decode(body, charset)
	if err != nil {
		return hourlyData{}, nil, err
	}
	var all []hourly
	if err := json.Unmarshal(text, &all); err != nil {
		return hourlyData{}, nil, invalid(err)
	}
	if len(all) == 0 {
		return hourlyData{}, nil, invalid(errors.New("no forecast"))
	}
	f := all[0]
	out := hourlyData{Items: []hourItem{}}
	var stat *integration.Stat
	firstDay := ""
days:
	for _, d := range f.Prediccion.Dia {
		if len(d.Fecha) < 10 {
			continue
		}
		date := d.Fecha[:10]
		sky := map[string]string{}
		for _, p := range d.EstadoCielo {
			sky[p.Periodo] = p.text()
		}
		for _, p := range d.Temperatura {
			h, ok := hourOf(p.Periodo)
			temp, okT := number(p.text())
			if !ok || !okT {
				continue
			}
			if len(out.Items) == hours {
				break days
			}
			if firstDay == "" {
				firstDay = date
			}
			cond := condition(sky[p.Periodo])
			source := p.Periodo + ":00"
			if date != firstDay && len(date) == 10 {
				source = date[5:] + " " + source
			}
			summary := strconv.Itoa(temp) + " °C"
			if c, ok := chanceAt(d.ProbPrecipitacion, h); ok {
				summary += " · " + strconv.Itoa(c) + " %"
			}
			out.Items = append(out.Items, hourItem{
				Title: conditionNames[cond], TitleKey: "cond." + cond, Source: source, Summary: summary,
			})
			if stat == nil {
				stat = &integration.Stat{Value: strconv.Itoa(temp), Unit: "°C", Label: strings.TrimSpace(f.Nombre), Condition: cond}
			}
		}
	}
	if len(out.Items) == 0 {
		return hourlyData{}, nil, invalid(errors.New("no hour with a temperature"))
	}
	return out, stat, nil
}

// conditionNames are the English fallbacks of the "cond.*" texts.
var conditionNames = map[string]string{
	"clear": "Clear", "partly-cloudy": "Partly cloudy", "cloudy": "Cloudy", "overcast": "Overcast",
	"rain": "Rain", "drizzle": "Drizzle", "snow": "Snow", "thunderstorm": "Thunderstorm",
	"fog": "Fog", "unknown": "No data",
}
