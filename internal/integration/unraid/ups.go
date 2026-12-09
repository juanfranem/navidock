package unraid

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// upsQuery is the constant read query of the UPS card (M13b2).
const upsQuery = `query { upsDevices { name model status battery { chargeLevel estimatedRuntime health } power { loadPercentage currentPower } } }`

// noUPSMarker is in the message Unraid throws when apcaccess answers nothing
// ("Failed to get UPS data: ..."): no UPS, not a failure. The message is only
// matched, never shown.
const noUPSMarker = "UPS data"

// Alarm levels of the UPS meters (percent).
const (
	upsBatteryError, upsBatteryWarning = 20, 50
	upsLoadWarning                     = 80
	maxUPSStatus                       = 100
)

// upsData is the part of the answer this file reads (schema: UPSDevice,
// UPSBattery, UPSPower). Numbers are pointers so an absent or null one is told
// from zero.
type upsData struct {
	UPSDevices *[]struct {
		Status  string `json:"status"`
		Battery *struct {
			ChargeLevel      *float64 `json:"chargeLevel"`
			EstimatedRuntime *float64 `json:"estimatedRuntime"`
			Health           string   `json:"health"`
		} `json:"battery"`
		Power *struct {
			LoadPercentage *float64 `json:"loadPercentage"`
			CurrentPower   *float64 `json:"currentPower"`
		} `json:"power"`
	} `json:"upsDevices"`
}

// fetchUPS is the `unraid.ups` card: battery and load as two round meters,
// the estimated runtime as the stat. The first device is used.
func fetchUPS(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	var data upsData
	errs, err := post(ctx, env, base, upsQuery, &data)
	if err != nil {
		return integration.Value{}, err
	}
	if data.UPSDevices == nil {
		if err := readRefused(errs, permConfig); err != nil {
			return integration.Value{}, err
		}
		for _, e := range errs {
			if strings.Contains(e.Message, noUPSMarker) {
				return upsValue(integration.GaugeData{Items: []integration.GaugeItem{}}, nil)
			}
		}
		return integration.Value{}, noData(errs)
	}
	g := integration.GaugeData{Items: []integration.GaugeItem{}}
	if len(*data.UPSDevices) == 0 {
		return upsValue(g, nil)
	}
	dev := (*data.UPSDevices)[0]
	status := plain(dev.Status, maxUPSStatus)
	var stat *integration.Stat
	if b := dev.Battery; b != nil {
		if b.ChargeLevel != nil {
			g.Items = append(g.Items, integration.GaugeItem{
				LabelKey: "battery", Percent: clampPercent(*b.ChargeLevel),
				Level: batteryLevel(*b.ChargeLevel, dev.Status, b.Health),
			})
		}
		if r := b.EstimatedRuntime; r != nil && *r >= 0 && *r <= 1e9 {
			stat = &integration.Stat{Value: strconv.FormatInt(int64(math.Round(*r/60)), 10), Unit: "min", Label: status}
		}
	}
	if p := dev.Power; p != nil && p.LoadPercentage != nil {
		pct := clampPercent(*p.LoadPercentage)
		item := integration.GaugeItem{LabelKey: "upsLoad", Percent: pct, Level: level(pct, upsLoadWarning)}
		if w := p.CurrentPower; w != nil && *w >= 0 && *w <= 1e9 {
			watts := math.Round(*w)
			item.Value, item.Unit = &watts, "W"
		}
		g.Items = append(g.Items, item)
	}
	return upsValue(g, stat)
}

func upsValue(g integration.GaugeData, stat *integration.Stat) (integration.Value, error) {
	out, err := json.Marshal(g)
	return integration.Value{Data: out, Stat: stat}, err
}

// batteryLevel: error when low or to be replaced, warning when running on
// battery or at half charge.
func batteryLevel(charge float64, status, health string) string {
	switch {
	case charge <= upsBatteryError || strings.Contains(status, "Low Battery") || health == "Replace":
		return "error"
	case charge <= upsBatteryWarning || strings.Contains(status, "On Battery"):
		return "warning"
	}
	return ""
}
