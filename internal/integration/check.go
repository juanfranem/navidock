package integration

import (
	"fmt"
	"slices"
	"strings"
)

// Manifest check codes (besides the field codes it shares with config).
const (
	CodeUnsupportedContract = "unsupported_contract"
	CodeUnsupportedView     = "unsupported_view"
	CodeMissingLabel        = "missing_label"
	CodeUnknownType         = "unknown_type"
	CodeInvalidDefault      = "invalid_default"
)

// CheckOptions is what differs between built-in and plugin manifests.
type CheckOptions struct {
	// RequireLocales lists the locales every label key must exist in.
	RequireLocales []string
	// Views lists the views the host renders.
	Views []string
}

// Views returns the views this host renders (ADR 0017).
func Views() []string { return slices.Clone(views) }

// CheckManifest checks a manifest the way NewRegistry does (built-ins) and
// the plugin loader does (external plugins). Paths are relative to the
// manifest object, e.g. "cards[0].fields[1].min". A nil result means valid.
func CheckManifest(m Manifest, o CheckOptions) []Problem {
	var out []Problem
	for _, is := range checkManifest(m, o) {
		out = append(out, is.Problem)
	}
	return out
}

// issue is a Problem plus the message NewRegistry fails with.
type issue struct {
	Problem
	msg string
}

func newIssue(path, code, format string, args ...any) *issue {
	return &issue{Problem{Path: path, Code: code}, fmt.Sprintf(format, args...)}
}

// labelCheck returns an issue when key is missing in a required locale.
type labelCheck func(path, key string) *issue

func checkManifest(m Manifest, o CheckOptions) []issue {
	var out []issue
	add := func(is *issue) {
		if is != nil {
			out = append(out, *is)
		}
	}
	if !manifestIDPattern.MatchString(m.ID) {
		add(newIssue("id", codeInvalidFormat, "id must match %s", manifestIDPattern))
	}
	if m.Contract != ContractVersion {
		add(newIssue("contract", CodeUnsupportedContract, "contract %d, this host implements %d", m.Contract, ContractVersion))
	}
	if m.Category != "" && !slices.Contains(Categories, m.Category) {
		add(newIssue("category", codeInvalidFormat, "category %q is not one of %v", m.Category, Categories))
	}
	label := func(path, key string) *issue {
		for _, loc := range o.RequireLocales {
			if _, ok := m.I18n[loc][key]; !ok {
				return newIssue(path, CodeMissingLabel, "label %q missing in %q", key, loc)
			}
		}
		return nil
	}
	types := map[string]bool{}
	for i, c := range m.Cards {
		p := fmt.Sprintf("cards[%d]", i)
		name, ok := strings.CutPrefix(c.Type, m.ID+".")
		if !ok || !cardNamePattern.MatchString(name) {
			add(newIssue(p+".type", codeInvalidFormat, "card type %q must be %s.<name>", c.Type, m.ID))
			continue
		}
		if types[c.Type] {
			add(newIssue(p+".type", codeDuplicate, "duplicate card type %q", c.Type))
			continue
		}
		types[c.Type] = true
		for _, is := range checkCard(c, p, o.Views, label, m.Connection != nil) {
			is.msg = fmt.Sprintf("card %q: %s", c.Type, is.msg)
			out = append(out, is)
		}
	}
	if m.Connection != nil {
		for _, is := range checkConnection(*m.Connection, label) {
			is.msg = "connection: " + is.msg
			out = append(out, is)
		}
	}
	return out
}

// maxNamedConnections bounds the connection fields of one card that name an
// integration (ADR 0060).
const maxNamedConnections = 5

// checkCard checks a card spec; hasConn says whether the manifest declares
// a connection, which a "connection" field needs.
func checkCard(c CardSpec, p string, views []string, label labelCheck, hasConn bool) []issue {
	var out []issue
	add := func(is *issue) {
		if is != nil {
			out = append(out, *is)
		}
	}
	if !slices.Contains(views, c.View) {
		add(newIssue(p+".view", CodeUnsupportedView, "view %q is not one of %v", c.View, views))
	}
	if c.W < 1 || c.W > 4 {
		add(newIssue(p+".w", codeOutOfRange, "size must be 1–4 grid units"))
	}
	if c.H < 1 || c.H > 4 {
		add(newIssue(p+".h", codeOutOfRange, "size must be 1–4 grid units"))
	}
	add(label(p+".labelKey", c.LabelKey))
	out = append(out, checkFields(c.Fields, p, label)...)
	classic, named := 0, 0
	for j, f := range c.Fields {
		fp := fmt.Sprintf("%s.fields[%d]", p, j)
		if f.Integration != "" && f.Type != FieldConnection {
			add(newIssue(fp+".integration", codeInvalidFormat, "field %q: integration is for connection fields", f.Key))
			continue
		}
		if f.Type != FieldConnection {
			continue
		}
		if f.Integration != "" {
			// A field naming an integration (ADR 0060): 1–5 per card, optional
			// allowed, never together with a classic one.
			named++
			switch {
			case !manifestIDPattern.MatchString(f.Integration):
				add(newIssue(fp+".integration", codeInvalidFormat, "field %q: integration must match %s", f.Key, manifestIDPattern))
			case named > maxNamedConnections:
				add(newIssue(fp+".type", codeTooMany, "field %q: at most %d connection fields per card", f.Key, maxNamedConnections))
			case classic > 0:
				add(newIssue(fp+".integration", codeInvalidFormat, "field %q: cannot mix connection fields with and without integration", f.Key))
			}
			continue
		}
		classic++
		switch {
		case named > 0:
			add(newIssue(fp+".integration", codeInvalidFormat, "field %q: cannot mix connection fields with and without integration", f.Key))
		case !hasConn:
			add(newIssue(fp+".type", CodeUnknownType, "field %q: a connection field needs a manifest connection", f.Key))
		case classic > 1:
			add(newIssue(fp+".type", codeDuplicate, "field %q: at most one connection field per card", f.Key))
		case !f.Required:
			add(newIssue(fp+".required", codeInvalidFormat, "field %q: a connection field is required", f.Key))
		}
	}
	return out
}

// checkFields checks the declarations of a list of fields at p.fields[i].
func checkFields(fields []Field, p string, label labelCheck) []issue {
	var out []issue
	keys := map[string]bool{}
	for j, f := range fields {
		fp := fmt.Sprintf("%s.fields[%d]", p, j)
		if !fieldKeyPattern.MatchString(f.Key) {
			out = append(out, *newIssue(fp+".key", codeInvalidFormat, "field key %q must match %s", f.Key, fieldKeyPattern))
			continue
		}
		if keys[f.Key] {
			out = append(out, *newIssue(fp+".key", codeDuplicate, "duplicate field key %q", f.Key))
			continue
		}
		keys[f.Key] = true
		if is := checkDeclaration(f, fp, label); is != nil {
			is.msg = fmt.Sprintf("field %q: %s", f.Key, is.msg)
			out = append(out, *is)
		}
	}
	return out
}

// checkDeclaration checks how a field is declared (checkField checks a
// value) and returns its first issue.
func checkDeclaration(f Field, p string, label labelCheck) *issue {
	switch f.Type {
	case FieldText, FieldURL, FieldBoolean, FieldConnection:
	case FieldNumber:
		if f.Min == nil || f.Max == nil || *f.Min > *f.Max {
			return newIssue(p+".min", codeOutOfRange, "number needs min ≤ max")
		}
	case FieldSelect:
		if len(f.Choices) < 1 || len(f.Choices) > 50 {
			return newIssue(p+".choices", codeOutOfRange, "select needs 1–50 choices")
		}
		seen := map[string]bool{}
		for k, ch := range f.Choices {
			cp := fmt.Sprintf("%s.choices[%d]", p, k)
			if ch.Value == "" || seen[ch.Value] {
				return newIssue(cp+".value", codeDuplicate, "choices: empty or duplicate value %q", ch.Value)
			}
			seen[ch.Value] = true
			if is := label(cp+".labelKey", ch.LabelKey); is != nil {
				return is
			}
		}
	case FieldList:
		if f.Items != FieldText && f.Items != FieldURL {
			return newIssue(p+".items", CodeUnknownType, "list items %q must be text or url", f.Items)
		}
		if f.MaxItems < 1 || f.MaxItems > 50 {
			return newIssue(p+".maxItems", codeOutOfRange, "list maxItems must be 1–50")
		}
	default:
		return newIssue(p+".type", CodeUnknownType, "unknown type %q", f.Type)
	}
	if f.Import != "" && (f.Import != ImportYouTubeTakeout || f.Type != FieldList || f.Items != FieldText) {
		return newIssue(p+".import", CodeUnknownType, "import %q needs to be %q on a list of text", f.Import, ImportYouTubeTakeout)
	}
	if f.Search != "" && (f.Search != SearchAEMETMunicipality || f.Type != FieldText) {
		return newIssue(p+".search", CodeUnknownType, "search %q needs to be %q on a text field", f.Search, SearchAEMETMunicipality)
	}
	if f.MaxLength < 0 || f.MaxLength > maxURLLength {
		return newIssue(p+".maxLength", codeOutOfRange, "maxLength must be 1–2048")
	}
	if is := label(p+".labelKey", f.LabelKey); is != nil {
		return is
	}
	if f.HelpKey != "" {
		if is := label(p+".helpKey", f.HelpKey); is != nil {
			return is
		}
	}
	if len(f.Default) > 0 {
		lenient := f
		lenient.Required = false
		if _, ps := checkField(lenient, f.Default, "default"); len(ps) > 0 {
			return newIssue(p+".default", CodeInvalidDefault, "default is not a valid value (%s)", ps[0].Code)
		}
	}
	return nil
}
