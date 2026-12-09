package config

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// integrationIDPattern is the manifest id pattern (ADR 0014).
var integrationIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// connectionSpec returns the connection spec of a built-in integration; ok
// is false for external integrations (not built in). A built-in without a
// spec returns nil, true.
func (it integrationTypes) connectionSpec(id string) (spec *integration.ConnectionSpec, builtin bool) {
	if !it.builtin[id] {
		return nil, false
	}
	m, _, ok := it.reg.Integration(id)
	if !ok {
		return nil, true
	}
	return m.Connection, true
}

// connections checks the document's connections (ADR 0023) and records
// their ids for the cards' connection fields.
func (v *validator) connections(conns []Connection, types integrationTypes) {
	v.conns = map[string]string{}
	if len(conns) > MaxConnections {
		v.add("connections", CodeTooMany)
	}
	for i, c := range conns {
		p := fmt.Sprintf("connections[%d]", i)
		_, seen := v.conns[c.ID]
		switch {
		case !idPattern.MatchString(c.ID):
			v.add(p+".id", CodeInvalidFormat)
		case seen:
			v.add(p+".id", CodeDuplicate)
		default:
			v.conns[c.ID] = c.Integration
		}
		v.text(p+".name", c.Name, true, 100)
		if !integrationIDPattern.MatchString(c.Integration) {
			v.add(p+".integration", CodeInvalidFormat)
			continue
		}
		spec, builtin := types.connectionSpec(c.Integration)
		switch {
		case !builtin:
			// Kept like an external card (ADR 0021 Decision 5): checked at
			// fetch time by the plugin installed then.
			switch opts, err := canonicalExternal(c.Options); {
			case err != nil:
				v.add(p+".options", CodeInvalidFormat)
			case len(opts) > MaxExternalOptions:
				v.add(p+".options", CodeTooLong)
			}
			// Only built-ins can offer the switch (ADR 0073 Decision 1).
			if c.AllowActions {
				v.add(p+".allowActions", CodeInvalidFormat)
			}
		case spec == nil:
			v.add(p+".integration", CodeUnknownType)
		default:
			problems := integration.ValidateOptions(spec.Fields, c.Options, p+".options")
			if len(problems) == 0 {
				problems = integration.CheckConnectionUser(spec, c.Options, p+".options")
			}
			for _, pr := range problems {
				v.add(pr.Path, pr.Code)
			}
			if c.InsecureTLS && !spec.InsecureTLS {
				v.add(p+".insecureTls", CodeInvalidFormat)
			}
			if c.AllowActions && !spec.ActionSwitch {
				v.add(p+".allowActions", CodeInvalidFormat)
			}
		}
	}
}

// connectionRefs checks that the connection fields of a built-in card's
// valid options name a connection of the card's integration, or of the
// integration the field names (ADR 0060).
func (v *validator) connectionRefs(path string, spec integration.CardSpec, raw json.RawMessage) {
	id, _, _ := strings.Cut(spec.Type, ".")
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	for _, f := range spec.Fields {
		if f.Type != integration.FieldConnection {
			continue
		}
		var ref string
		if json.Unmarshal(values[f.Key], &ref) != nil || strings.TrimSpace(ref) == "" {
			continue // absent or empty: only an optional field can be
		}
		// A field naming an integration accepts that integration's
		// connections (ADR 0060), else the card's own.
		want := f.Integration
		if want == "" {
			want = id
		}
		if integ, ok := v.conns[ref]; !ok || integ != want {
			v.add(path+"."+f.Key, CodeUnknownConnection)
		}
	}
}

// canonicalConnection re-encodes a valid connection's options: by the
// spec's fields for a built-in integration, as external options otherwise.
func canonicalConnection(c Connection, types integrationTypes) (json.RawMessage, error) {
	spec, builtin := types.connectionSpec(c.Integration)
	if !builtin {
		return canonicalExternal(c.Options)
	}
	if spec == nil {
		return nil, fmt.Errorf("connection %s: integration %s has no connection", c.ID, c.Integration)
	}
	return integration.CanonicalOptions(spec.Fields, c.Options)
}
