package aemet

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration/textenc"
)

const (
	warningsPath = "/api/avisos_cap/ultimoelaborado/area/"
	// The tar of warnings is read in memory and never written anywhere. These
	// bound what a (compromised or buggy) upstream can make NaviDock hold:
	// the archive as sent, the files in it, each file and all of them once
	// unpacked (also the limit for a gzip-compressed archive).
	maxArchiveBytes = 4 << 20
	maxEntries      = 400
	maxEntryBytes   = 256 << 10
	maxUnpackedSize = 4 << 20
	// maxWarnings keeps the value well under the host's 64 KiB limit.
	maxWarnings = 50
)

// warningsAreas are the areas the AEMET API takes, with the English names of
// the card's select (the Spanish ones are in the manifest's texts).
var warningsAreas = []struct{ Code, En, Es string }{
	{"esp", "All of Spain", "Toda España"},
	{"61", "Andalusia", "Andalucía"},
	{"62", "Aragon", "Aragón"},
	{"63", "Asturias", "Asturias"},
	{"64", "Balearic Islands", "Illes Balears"},
	{"78", "Ceuta", "Ceuta"},
	{"65", "Canary Islands", "Canarias"},
	{"66", "Cantabria", "Cantabria"},
	{"67", "Castile and León", "Castilla y León"},
	{"68", "Castilla-La Mancha", "Castilla-La Mancha"},
	{"69", "Catalonia", "Cataluña"},
	{"77", "Valencian Community", "Comunitat Valenciana"},
	{"70", "Extremadura", "Extremadura"},
	{"71", "Galicia", "Galicia"},
	{"72", "Community of Madrid", "Comunidad de Madrid"},
	{"79", "Melilla", "Melilla"},
	{"73", "Region of Murcia", "Región de Murcia"},
	{"74", "Navarre", "Navarra"},
	{"75", "Basque Country", "País Vasco"},
	{"76", "La Rioja", "La Rioja"},
}

// unpack returns the XML files of a tar (optionally gzip-compressed), read
// in memory within the limits above; anything beyond them is an error.
func unpack(body []byte) ([][]byte, error) {
	var src io.Reader = bytes.NewReader(body)
	if len(body) > 2 && body[0] == 0x1f && body[1] == 0x8b {
		gz, err := gzip.NewReader(src)
		if err != nil {
			return nil, invalid(err)
		}
		defer func() { _ = gz.Close() }()
		src = gz
	}
	// One byte more than allowed, so a stream that is too large is seen.
	counted := &io.LimitedReader{R: src, N: maxUnpackedSize + 1}
	tr := tar.NewReader(counted)
	var files [][]byte
	kept := 0
	for n := 0; ; n++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalid(err)
		}
		if n == maxEntries {
			return nil, invalid(errors.New("too many files in the archive"))
		}
		if sparse(h) {
			// Sparse entries unpack into zeros the stream limit never sees.
			return nil, invalid(errors.New("sparse file in the archive"))
		}
		if h.Typeflag != tar.TypeReg || !strings.HasSuffix(strings.ToLower(h.Name), ".xml") {
			continue
		}
		if h.Size > maxEntryBytes {
			return nil, invalid(errors.New("file too large in the archive"))
		}
		b, err := io.ReadAll(io.LimitReader(tr, maxEntryBytes+1))
		if err != nil {
			return nil, invalid(err)
		}
		if len(b) > maxEntryBytes {
			return nil, invalid(errors.New("file too large in the archive"))
		}
		if kept += len(b); kept > maxUnpackedSize {
			return nil, invalid(errors.New("archive too large once unpacked"))
		}
		files = append(files, b)
	}
	if counted.N <= 0 {
		return nil, invalid(errors.New("archive too large once unpacked"))
	}
	return files, nil
}

// sparse reports whether the entry is a sparse file, GNU style or PAX.
func sparse(h *tar.Header) bool {
	if h.Typeflag == tar.TypeGNUSparse {
		return true
	}
	for k := range h.PAXRecords {
		if strings.HasPrefix(k, "GNU.sparse.") {
			return true
		}
	}
	return false
}

// The fields of a CAP 1.2 alert this card uses (namespaces are ignored).
type capAlert struct {
	Status  string    `xml:"status"`
	MsgType string    `xml:"msgType"`
	Info    []capInfo `xml:"info"`
}

type capInfo struct {
	Language  string `xml:"language"`
	Event     string `xml:"event"`
	Severity  string `xml:"severity"`
	Onset     string `xml:"onset"`
	Effective string `xml:"effective"`
	Expires   string `xml:"expires"`
	Parameter []struct {
		Name  string `xml:"valueName"`
		Value string `xml:"value"`
	} `xml:"parameter"`
	Area []struct {
		Desc string `xml:"areaDesc"`
	} `xml:"area"`
}

func (i capInfo) param(name string) string {
	for _, p := range i.Parameter {
		if p.Name == name {
			return strings.TrimSpace(p.Value)
		}
	}
	return ""
}

// warning is one active warning, before the areas of equal ones are merged.
type warning struct {
	phenomenon string
	level      string
	onset      time.Time
	expires    time.Time
	areas      []string
	span       string
}

var levelRank = map[string]int{"info": 1, "warning": 2, "error": 3}

// levelOf maps AEMET's level (yellow, orange, red) onto the list levels; the
// green "no risk" level is no warning. The severity is the fallback.
func levelOf(i capInfo) (string, bool) {
	nivel := strings.ToLower(i.param("AEMET-Meteoalerta nivel"))
	if _, name, ok := strings.Cut(nivel, ";"); ok {
		nivel = strings.TrimSpace(name)
	}
	switch nivel {
	case "amarillo", "yellow":
		return "info", true
	case "naranja", "orange":
		return "warning", true
	case "rojo", "red":
		return "error", true
	case "verde", "green":
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(i.Severity)) {
	case "moderate":
		return "info", true
	case "severe":
		return "warning", true
	case "extreme":
		return "error", true
	}
	return "", false
}

// pickInfo prefers the Spanish text of an alert, else the first one.
func pickInfo(infos []capInfo) (capInfo, bool) {
	for _, i := range infos {
		if strings.HasPrefix(strings.ToLower(i.Language), "es") {
			return i, true
		}
	}
	if len(infos) > 0 {
		return infos[0], true
	}
	return capInfo{}, false
}

// phenomenonOf is the name AEMET gives the phenomenon (the part after the
// ";" of its "fenomeno" parameter), else the event text.
func phenomenonOf(i capInfo) string {
	p := i.param("AEMET-Meteoalerta fenomeno")
	if _, name, ok := strings.Cut(p, ";"); ok {
		p = strings.TrimSpace(name)
	}
	if p == "" {
		p = strings.TrimSpace(i.Event)
	}
	return p
}

func parseCAP(file []byte) (capAlert, error) {
	d := xml.NewDecoder(bytes.NewReader(file))
	d.Strict = true
	d.CharsetReader = textenc.Reader
	var a capAlert
	if err := d.Decode(&a); err != nil {
		return capAlert{}, err
	}
	return a, nil
}

// wall formats an RFC 3339 time as the date and time AEMET wrote, in its own
// offset ("2026-12-08 14:00"), and parses it.
func wall(s string) (string, time.Time, bool) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return "", time.Time{}, false
	}
	return t.Format("2006-01-02 15:04"), t, true
}

// parseWarnings reads the CAP files of a tar and returns the warnings that
// have not expired at now, merged by phenomenon, level and period, the most
// severe and earliest first, at most maxWarnings of them, and how many there
// are. An archive without alert files is no warnings; one whose alert files
// all fail to parse is an invalid answer.
func parseWarnings(body []byte, now time.Time) ([]warningItem, int, error) {
	files, err := unpack(body)
	if err != nil {
		return nil, 0, err
	}
	if len(files) == 0 {
		return nil, 0, nil
	}
	merged := map[string]*warning{}
	var order []string
	parsed := 0
	for _, f := range files {
		a, err := parseCAP(f)
		if err != nil {
			continue // one unreadable file does not hide the others
		}
		parsed++
		if strings.EqualFold(a.MsgType, "Cancel") || (a.Status != "" && !strings.EqualFold(a.Status, "Actual")) {
			continue
		}
		info, ok := pickInfo(a.Info)
		if !ok {
			continue
		}
		level, ok := levelOf(info)
		if !ok {
			continue
		}
		startText := info.Onset
		if startText == "" {
			startText = info.Effective
		}
		fromText, from, okFrom := wall(startText)
		toText, to, okTo := wall(info.Expires)
		if okTo && !to.After(now) {
			continue // expired
		}
		w := &warning{phenomenon: phenomenonOf(info), level: level}
		if w.phenomenon == "" {
			continue
		}
		if okFrom {
			w.onset = from
		}
		if okTo {
			w.expires = to
		}
		if okFrom && okTo {
			w.span = fromText + " → " + toText
		}
		key := w.phenomenon + "|" + level + "|" + w.span
		m, seen := merged[key]
		if !seen {
			m = w
			merged[key] = m
			order = append(order, key)
		}
		for _, ar := range info.Area {
			if d := strings.TrimSpace(ar.Desc); d != "" && !contains(m.areas, d) {
				m.areas = append(m.areas, d)
			}
		}
	}
	if parsed == 0 {
		return nil, 0, invalid(errors.New("no readable alert in the archive"))
	}
	list := make([]*warning, 0, len(order))
	for _, k := range order {
		list = append(list, merged[k])
	}
	sort.SliceStable(list, func(i, j int) bool {
		if levelRank[list[i].level] != levelRank[list[j].level] {
			return levelRank[list[i].level] > levelRank[list[j].level]
		}
		return list[i].onset.Before(list[j].onset)
	})
	total := len(list)
	if len(list) > maxWarnings {
		list = list[:maxWarnings]
	}
	out := make([]warningItem, 0, len(list))
	for _, w := range list {
		it := warningItem{Title: w.phenomenon, Level: w.level, Summary: w.span}
		if len(w.areas) > 0 {
			it.Source = w.areas[0]
			if len(w.areas) > 1 {
				it.Source += " +" + strconv.Itoa(len(w.areas)-1)
			}
		}
		if !w.onset.IsZero() {
			it.Time = w.onset.UTC().Format(time.RFC3339)
		}
		out = append(out, it)
	}
	return out, total, nil
}

// warningItem is one item of the warnings `list`.
type warningItem struct {
	Title   string `json:"title"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Level   string `json:"level"`
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
