// Package docscheck_test checks the repository's Markdown offline: links,
// anchors, image alt text and coverage of the code's public surface (ADR
// "Documentation: Markdown in the repository, checked by tests"). It has
// only test files, so nothing of it is compiled into NaviDock.
package docscheck_test

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// slugger computes GitHub heading anchors, numbering duplicates the way
// github-slugger does.
type slugger struct{ seen map[string]int }

func newSlugger() *slugger { return &slugger{seen: map[string]int{}} }

var (
	mdLinkInText = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	htmlTag      = regexp.MustCompile(`<[^>]+>`)
)

func (s *slugger) slug(heading string) string {
	text := mdLinkInText.ReplaceAllString(heading, "$1")
	text = htmlTag.ReplaceAllString(text, "")
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(r)
		}
	}
	base := b.String()
	result := base
	for {
		if _, taken := s.seen[result]; !taken {
			break
		}
		s.seen[base]++
		result = base + "-" + strconv.Itoa(s.seen[base])
	}
	s.seen[result] = 0
	return result
}

// mdLink is one link or image found in a Markdown file.
type mdLink struct {
	line   int
	target string
	image  bool
	alt    string
}

// mdDoc is what the checks need from one Markdown file.
type mdDoc struct {
	anchors    []string // heading slugs, in order
	links      []mdLink // inline links and images, HTML links and videos, reference definitions, in place
	htmlImages []mdLink // <img> tags
	refUses    []string // labels of [text][label] and [label][] links
	refDefs    map[string]bool
}

var (
	fenceOpen   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	atxHeading  = regexp.MustCompile(`^ {0,3}#{1,6}(?:\s+(.*?))?\s*$`)
	closingHash = regexp.MustCompile(`\s+#+$`)
	refDef      = regexp.MustCompile(`^ {0,3}\[([^\]]+)\]:\s*<?(\S+?)>?(?:\s+.*)?$`)
	// inlineLink matches [text](target "title") and ![alt](target); the text
	// may hold one level of brackets, as in [![badge](img)](link).
	inlineLink = regexp.MustCompile(`(!?)\[((?:[^\[\]]|\[[^\]]*\])*)\]\(\s*<?([^)\s>]*)>?(?:\s+"[^"]*")?\s*\)`)
	refLink    = regexp.MustCompile(`(!?)\[((?:[^\[\]]|\[[^\]]*\])*)\]\[([^\]]*)\]`)
	imgTag     = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	// Other HTML that points at a file: links, and the video of the landing
	// page with its poster and fallback link (ADR 0056).
	linkTag  = regexp.MustCompile(`(?i)<(?:a|video|source)\b[^>]*>`)
	attrLink = regexp.MustCompile(`(?i)\b(?:href|src|poster)\s*=\s*"([^"]*)"`)
	attrSrc  = regexp.MustCompile(`(?i)\bsrc\s*=\s*"([^"]*)"`)
	attrAlt  = regexp.MustCompile(`(?i)\balt\s*=\s*"([^"]*)"`)
)

// scanMarkdown reads the headings and links of a Markdown file, skipping
// fenced code blocks and inline code spans. It is a small scanner, enough
// for this repository's docs, not a CommonMark parser.
func scanMarkdown(src string) mdDoc {
	doc := mdDoc{refDefs: map[string]bool{}}
	slugs := newSlugger()
	var fence string
	for i, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		n := i + 1
		if fence != "" {
			if m := fenceOpen.FindStringSubmatch(line); m != nil && m[1][0] == fence[0] && len(m[1]) >= len(fence) &&
				strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), m[1][:1])) == "" {
				fence = ""
			}
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil {
			fence = m[1]
			continue
		}
		if m := refDef.FindStringSubmatch(line); m != nil {
			doc.refDefs[strings.ToLower(m[1])] = true
			doc.links = append(doc.links, mdLink{line: n, target: m[2]})
			continue
		}
		code := stripInlineCode(line)
		if m := atxHeading.FindStringSubmatch(line); m != nil {
			text := closingHash.ReplaceAllString(m[1], "")
			if text == strings.Repeat("#", len(text)) {
				text = ""
			}
			doc.anchors = append(doc.anchors, slugs.slug(strings.ReplaceAll(text, "`", "")))
		}
		for _, m := range inlineLink.FindAllStringSubmatch(code, -1) {
			text := m[2]
			// An image inside a link's text ([![alt](img)](url)) is a link too.
			for _, inner := range inlineLink.FindAllStringSubmatch(text, -1) {
				doc.links = append(doc.links, mdLink{line: n, target: inner[3], image: inner[1] == "!", alt: strings.TrimSpace(inner[2])})
			}
			doc.links = append(doc.links, mdLink{line: n, target: m[3], image: m[1] == "!", alt: strings.TrimSpace(text)})
		}
		for _, m := range refLink.FindAllStringSubmatch(inlineLink.ReplaceAllString(code, ""), -1) {
			label := m[3]
			if label == "" {
				label = m[2]
			}
			doc.refUses = append(doc.refUses, strings.ToLower(label))
			if m[1] == "!" && strings.TrimSpace(m[2]) == "" {
				doc.links = append(doc.links, mdLink{line: n, image: true})
			}
		}
		for _, tag := range imgTag.FindAllString(code, -1) {
			l := mdLink{line: n, image: true}
			if s := attrSrc.FindStringSubmatch(tag); s != nil {
				l.target = s[1]
			}
			if a := attrAlt.FindStringSubmatch(tag); a != nil {
				l.alt = strings.TrimSpace(a[1])
			}
			doc.htmlImages = append(doc.htmlImages, l)
		}
		for _, tag := range linkTag.FindAllString(code, -1) {
			for _, m := range attrLink.FindAllStringSubmatch(tag, -1) {
				doc.links = append(doc.links, mdLink{line: n, target: m[1]})
			}
		}
	}
	return doc
}

// stripInlineCode blanks out `code spans` (any run length of backticks).
func stripInlineCode(line string) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		run := 1
		for i+run < len(line) && line[i+run] == '`' {
			run++
		}
		ticks := line[i : i+run]
		end := -1
		for j := i + run; j < len(line); {
			k := strings.Index(line[j:], ticks)
			if k < 0 {
				break
			}
			k += j
			if (k+run == len(line) || line[k+run] != '`') && (k == 0 || line[k-1] != '`') {
				end = k
				break
			}
			j = k + 1
		}
		if end < 0 {
			b.WriteString(ticks)
			i += run
			continue
		}
		b.WriteString(strings.Repeat(" ", end+run-i))
		i = end + run
	}
	return b.String()
}
