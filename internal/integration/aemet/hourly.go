package aemet

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	hourlyPath   = "/api/prediccion/especifica/municipio/horaria/"
	defaultHours = 24
	minHours     = 12
	maxHours     = 48
)

// hourlyData is the `list` data of aemet.hourly: one item per hour. The sky
// is its title (a titleKey of the manifest's texts); the source is the hour,
// the temperature and the chance of rain, "14:00 · 15 °C · 40 %" (the hour
// has the month and day before it after the first day).
type hourlyData struct {
	Items []hourItem `json:"items"`
}

type hourItem struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey"`
	Source   string `json:"source"`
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

// localOffsetHours is the offset from UTC, in whole hours, of the municipality
// at the given instant: Spain's mainland, Balearic Islands, Ceuta and Melilla
// follow Central European Time (+1, +2 in summer), the Canary Islands
// (provinces 35 and 38) Western European Time (+0, +1). European summer time
// runs from 01:00 UTC on the last Sunday of March to 01:00 UTC on the last
// Sunday of October. It is computed here because the time zone database is
// not always on the machine (Windows, the scratch image) and is not worth
// embedding for two rules.
func localOffsetHours(at time.Time, municipality string) int {
	base := 1
	if strings.HasPrefix(municipality, "35") || strings.HasPrefix(municipality, "38") {
		base = 0
	}
	at = at.UTC()
	if at.Before(lastSundayUTC(at.Year(), time.March)) || !at.Before(lastSundayUTC(at.Year(), time.October)) {
		return base
	}
	return base + 1
}

// lastSundayUTC is 01:00 UTC on the last Sunday of the month.
func lastSundayUTC(year int, month time.Month) time.Time {
	last := time.Date(year, month+1, 0, 1, 0, 0, 0, time.UTC)
	return last.AddDate(0, 0, -int(last.Weekday()))
}

// parseHourly maps AEMET's hourly forecast to the next `hours` hours: the
// hours before the current one (as the municipality's clock says at now) are
// left out, and the stat is the first hour that remains.
func parseHourly(body []byte, charset string, hours int, now time.Time, municipality string) (hourlyData, *integration.Stat, error) {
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
	local := now.UTC().Add(time.Duration(localOffsetHours(now, municipality)) * time.Hour)
	today, thisHour := local.Format("2006-01-02"), local.Hour()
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
			if date < today || (date == today && h < thisHour) {
				continue // an hour that is over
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
				Title: conditionNames[cond], TitleKey: "cond." + cond, Source: source + " · " + summary,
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
