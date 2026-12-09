package unraid

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// Constant read queries of the containers and VMs cards (M7c, ADR 0041).
const (
	dockerQuery = `query { docker { containers { id names state webUiUrl } } info { os { hostname } } }`
	vmsQuery    = `query { vms { domains { id name state } } info { os { hostname } } }`
)

// maxLinkLength is the longest container web UI link kept, as for `list`.
const maxLinkLength = 2048

type hostInfo struct {
	OS *struct {
		Hostname string `json:"hostname"`
	} `json:"os"`
}

type dockerData struct {
	Docker *struct {
		Containers *[]struct {
			ID       string   `json:"id"`
			Names    []string `json:"names"`
			State    string   `json:"state"`
			WebUIURL string   `json:"webUiUrl"`
		} `json:"containers"`
	} `json:"docker"`
	Info *hostInfo `json:"info"`
}

type vmsData struct {
	VMs *struct {
		Domains *[]struct {
			ID    string  `json:"id"`
			Name  *string `json:"name"`
			State string  `json:"state"`
		} `json:"domains"`
	} `json:"vms"`
	Info *hostInfo `json:"info"`
}

// containerStates maps ContainerState onto the status vocabulary.
var containerStates = map[string]string{
	"RUNNING": "running",
	"PAUSED":  "paused",
	"EXITED":  "stopped",
}

// vmStates maps VmState (libvirt domain states).
var vmStates = map[string]string{
	"RUNNING":     "running",
	"IDLE":        "running",
	"PAUSED":      "paused",
	"PMSUSPENDED": "paused",
	"SHUTOFF":     "stopped",
	"SHUTDOWN":    "stopped",
	"CRASHED":     "error",
}

// targetID is a row's action target (M7d): Unraid's PrefixedID when it
// has the form of a status item id, else "" (the row then offers nothing).
func targetID(id string) string {
	if integration.StatusIDPattern.MatchString(id) {
		return id
	}
	return ""
}

// hostname is the server's name, or the connection URL's host.
func hostname(info *hostInfo, base *url.URL) string {
	if info != nil && info.OS != nil && strings.TrimSpace(info.OS.Hostname) != "" {
		return info.OS.Hostname
	}
	return base.Hostname()
}

// fetchDocker is the `unraid.docker` card.
func fetchDocker(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	var data dockerData
	errs, err := post(ctx, env, base, dockerQuery, &data)
	if err != nil {
		return integration.Value{}, err
	}
	host := hostname(data.Info, base)
	if data.Docker == nil || data.Docker.Containers == nil {
		return serviceOff(errs, data.Info != nil, host, permDocker)
	}
	rows := []integration.StatusRow{}
	for _, c := range *data.Docker.Containers {
		if len(c.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSpace(c.Names[0]), "/")
		if name == "" {
			continue
		}
		rows = append(rows, integration.StatusRow{
			ID:    targetID(c.ID),
			Name:  name,
			State: mapState(containerStates, c.State),
			URL:   webUILink(c.WebUIURL, base),
		})
	}
	return listValue(host, rows)
}

// fetchVMs is the `unraid.vms` card.
func fetchVMs(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	var data vmsData
	errs, err := post(ctx, env, base, vmsQuery, &data)
	if err != nil {
		return integration.Value{}, err
	}
	host := hostname(data.Info, base)
	if data.VMs == nil || data.VMs.Domains == nil {
		return serviceOff(errs, data.Info != nil, host, permVMs)
	}
	rows := []integration.StatusRow{}
	for _, d := range *data.VMs.Domains {
		if d.Name == nil || strings.TrimSpace(*d.Name) == "" {
			continue
		}
		rows = append(rows, integration.StatusRow{ID: targetID(d.ID), Name: strings.TrimSpace(*d.Name), State: mapState(vmStates, d.State)})
	}
	return listValue(host, rows)
}

// serviceOff handles an answer without containers or VMs: a refused key is
// an error; a server that answered (info came back) has the service turned
// off, shown as a stopped summary with no rows; anything else is the M7b
// error mapping.
func serviceOff(errs []gqlError, answered bool, host, own string) (integration.Value, error) {
	if err := readRefused(errs, own); err != nil {
		return integration.Value{}, err
	}
	if !answered {
		return integration.Value{}, noData(errs)
	}
	return statusValue(integration.StatusData{
		Summary: &integration.StatusRow{Name: host, State: "stopped"},
		Items:   []integration.StatusRow{},
	}, nil)
}

// listValue sorts the rows by name and adds the running/total stat.
func listValue(host string, rows []integration.StatusRow) (integration.Value, error) {
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	running := 0
	for _, r := range rows {
		if r.State == "running" {
			running++
		}
	}
	stat := &integration.Stat{Value: strconv.Itoa(running) + "/" + strconv.Itoa(len(rows)), Label: host}
	return statusValue(integration.StatusData{Summary: &integration.StatusRow{Name: host, State: "ok"}, Items: rows}, stat)
}

func statusValue(d integration.StatusData, stat *integration.Stat) (integration.Value, error) {
	data, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: stat}, nil
}

var portPlaceholder = regexp.MustCompile(`\[PORT:(\d{1,5})\]`)

var errBadPort = errors.New("bad port")

// webUILink is a container's web UI link (M7c spec, AC4): Unraid template
// placeholders [IP] and [PORT:n] are resolved only to the connection's host
// and n; the result must be an absolute http(s) URL with a host, no
// userinfo and no bracket left outside an IPv6 host, otherwise "".
func webUILink(raw string, base *url.URL) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	host := base.Hostname()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	s = strings.ReplaceAll(s, "[IP]", host)
	var bad error
	s = portPlaceholder.ReplaceAllStringFunc(s, func(m string) string {
		n, err := strconv.Atoi(portPlaceholder.FindStringSubmatch(m)[1])
		if err != nil || n < 1 || n > 65535 {
			bad = errBadPort
		}
		return strconv.Itoa(n)
	})
	if bad != nil || len(s) > maxLinkLength {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if strings.HasPrefix(u.Host, "[") {
		if ip := net.ParseIP(u.Hostname()); ip == nil || ip.To4() != nil {
			return ""
		}
	} else if strings.ContainsAny(u.Host, "[]") {
		return ""
	}
	if strings.ContainsAny(u.Path+u.RawPath+u.RawQuery+u.Fragment, "[]") {
		return ""
	}
	return s
}
