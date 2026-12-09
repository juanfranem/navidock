package arr

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// lowSpaceDiv: a folder with less than 1/10 of its total free is a warning.
const lowSpaceDiv = 10

// rootFolder holds the RootFolderResource fields the card uses (Sonarr v3,
// Radarr v3 and Lidarr v1 OpenAPI). Radarr has no totalSpace; Lidarr has a
// name.
type rootFolder struct {
	Name       string          `json:"name"`
	Path       string          `json:"path"`
	Accessible *bool           `json:"accessible"`
	FreeSpace  json.RawMessage `json:"freeSpace"`
	TotalSpace json.RawMessage `json:"totalSpace"`
}

// diskSpace holds the DiskSpaceResource fields the card uses: every mount of
// the host, Docker's own included.
type diskSpace struct {
	Path       string          `json:"path"`
	TotalSpace json.RawMessage `json:"totalSpace"`
}

// DiskSpace reads <api>/rootfolder as a `status` value: one row per root
// folder with the space used (ADR 0064 Decision 8). A folder whose answer has
// no total (Radarr) takes it from the mount with the longest path prefix of
// <api>/diskspace, which is read once and only when some folder needs it.
func (c Client) DiskSpace(ctx context.Context) (integration.StatusData, error) {
	body, err := c.Get(ctx, "rootfolder", nil)
	if err != nil {
		return integration.StatusData{}, err
	}
	var folders *[]rootFolder
	if err := json.Unmarshal(body, &folders); err != nil || folders == nil {
		return integration.StatusData{}, Invalid(errors.Join(err, errors.New("no rootfolder array")))
	}
	var mounts []mount
	if slices.ContainsFunc(*folders, func(f rootFolder) bool { return f.Path != "" && total(f.TotalSpace) == 0 }) {
		if mounts, err = c.mounts(ctx); err != nil {
			return integration.StatusData{}, err
		}
	}
	out := integration.StatusData{Items: make([]integration.StatusRow, 0, min(len(*folders), maxItems))}
	for _, f := range *folders {
		if len(out.Items) == maxItems {
			break
		}
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = strings.TrimSpace(f.Path)
		}
		if name == "" {
			continue
		}
		t := total(f.TotalSpace)
		if t == 0 {
			if m, ok := mountFor(f.Path, mounts); ok {
				t = m.total
			}
		}
		out.Items = append(out.Items, folderRow(name, f, t))
	}
	return out, nil
}

// folderRow is the row of one root folder whose usable total is t (0: none).
func folderRow(name string, f rootFolder, t int64) integration.StatusRow {
	row := integration.StatusRow{Name: name, State: "ok"}
	free, okFree := whole(f.FreeSpace)
	if t > 0 && okFree && free <= t {
		row.Usage = &integration.Usage{Used: t - free, Total: t}
		if free*lowSpaceDiv < t {
			row.State = "warning"
		}
	}
	if f.Accessible != nil && !*f.Accessible {
		row.State = "error"
	}
	return row
}

// mount is one entry of <api>/diskspace with a usable total.
type mount struct {
	path  string
	total int64
}

func (c Client) mounts(ctx context.Context) ([]mount, error) {
	body, err := c.Get(ctx, "diskspace", nil)
	if err != nil {
		return nil, err
	}
	var disks *[]diskSpace
	if err := json.Unmarshal(body, &disks); err != nil || disks == nil {
		return nil, Invalid(errors.Join(err, errors.New("no diskspace array")))
	}
	var out []mount
	for _, d := range *disks {
		if t := total(d.TotalSpace); t > 0 && d.Path != "" {
			out = append(out, mount{path: d.Path, total: t})
		}
	}
	return out, nil
}

// mountFor is the mount whose path is the longest prefix of path, comparing
// whole path segments (so /data is not a parent of /database), with `/` and
// `\` alike and drive letters in either case.
func mountFor(path string, mounts []mount) (mount, bool) {
	if strings.TrimSpace(path) == "" {
		return mount{}, false
	}
	p := normalizePath(path)
	best, found, bestLen := mount{}, false, -1
	for _, m := range mounts {
		mp := normalizePath(m.path)
		if len(mp) > bestLen && under(p, mp) {
			best, found, bestLen = m, true, len(mp)
		}
	}
	return best, found
}

// normalizePath turns `\` into `/`, lower-cases a drive letter and drops
// trailing slashes: "D:\" is "d:", "/" is "".
func normalizePath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	if len(p) >= 2 && p[1] == ':' && (p[0] >= 'A' && p[0] <= 'Z') {
		p = string(p[0]+'a'-'A') + p[1:]
	}
	return strings.TrimRight(p, "/")
}

// under reports whether path is mount or inside it; the root mount ("")
// holds every absolute path.
func under(path, mount string) bool {
	if mount == "" {
		return path == "" || strings.HasPrefix(path, "/")
	}
	return path == mount || strings.HasPrefix(path, mount+"/")
}

// whole reads a whole, non-negative number of bytes up to 2^53.
func whole(raw json.RawMessage) (int64, bool) {
	n, err := strconv.ParseInt(string(raw), 10, 64)
	return n, err == nil && n >= 0 && n <= 1<<53
}

// total is a usable total of bytes (> 0), or 0.
func total(raw json.RawMessage) int64 {
	if n, ok := whole(raw); ok {
		return n
	}
	return 0
}
