// Package dockerapi reads a Docker Engine `GET /containers/json` answer into
// `status` rows (M14e1). It is a helper, not an integration: Portainer uses it
// today and the Docker socket proxy (M14f) will. It does no HTTP; the caller
// fetches and caps the body.
package dockerapi

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// MaxRows is the most rows Rows returns (the `status` view's own cap).
const MaxRows = 50

// ShowRunning keeps only the containers whose upstream state is `running`.
const ShowRunning = "running"

var idPattern = regexp.MustCompile(`^[0-9A-Fa-f]{12,64}$`)

type container struct {
	ID     string   `json:"Id"`
	Names  []string `json:"Names"`
	State  string   `json:"State"`
	Status string   `json:"Status"`
}

// Rows decodes the container list in body into rows sorted by name (case
// insensitive) and cut to MaxRows. running and total count the valid
// containers before the cut and before show is applied; a container whose
// Id is not 12–64 hex characters is skipped everywhere. Row.ID is the
// container Id, so a caller can build a link from it.
func Rows(body []byte, show string) (rows []integration.StatusRow, running, total int, err error) {
	var list []container
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, 0, 0, err
	}
	if list == nil {
		return nil, 0, 0, errors.New("not an array")
	}
	rows = []integration.StatusRow{}
	for _, c := range list {
		if !idPattern.MatchString(c.ID) {
			continue
		}
		total++
		isRunning := c.State == "running"
		if isRunning {
			running++
		}
		if show == ShowRunning && !isRunning {
			continue
		}
		rows = append(rows, integration.StatusRow{ID: c.ID, Name: name(c), State: state(c)})
	}
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if len(rows) > MaxRows {
		rows = rows[:MaxRows]
	}
	return rows, running, total, nil
}

// name is the first name without its leading slash, or the first 12
// characters of the Id.
func name(c container) string {
	if len(c.Names) > 0 {
		if n := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Names[0]), "/")); n != "" {
			return n
		}
	}
	return c.ID[:12]
}

// state maps the Docker state onto the status vocabulary.
func state(c container) string {
	switch c.State {
	case "running":
		if strings.Contains(c.Status, "(unhealthy)") {
			return "warning"
		}
		return "running"
	case "paused":
		return "paused"
	case "restarting":
		return "warning"
	case "dead":
		return "error"
	case "created", "exited", "removing":
		return "stopped"
	}
	return "unknown"
}
