package news

import (
	"html"
	"strings"
)

// breakTags are the elements that separate words, so "a<br>b" reads "a b".
var breakTags = map[string]bool{
	"br": true, "p": true, "div": true, "li": true, "ul": true, "ol": true,
	"tr": true, "td": true, "th": true, "blockquote": true, "pre": true, "hr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
}

// htmlToText reduces an HTML fragment to one line of text: tags and comments
// removed, <script> and <style> contents dropped, block elements turned into
// spaces, entities decoded and whitespace collapsed. The UI shows the result
// as text, so imperfect stripping only looks odd; it is never markup.
func htmlToText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '<' || !startsTag(s[i+1:]) {
			j := strings.IndexByte(s[i+1:], '<')
			if j < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString(s[i : i+1+j])
			i += 1 + j
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		end := tagEnd(s, i)
		if end < 0 {
			break // an unterminated tag hides the rest
		}
		name, closing := tagName(s[i+1 : end-1])
		i = end
		if !closing && (name == "script" || name == "style") {
			i = skipPast(s, i, "</"+name)
			continue
		}
		if breakTags[name] {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(html.UnescapeString(b.String())), " ")
}

// startsTag reports whether the text after a '<' begins a tag, a closing tag,
// a comment or a declaration; "a < b" is text.
func startsTag(rest string) bool {
	if rest == "" {
		return false
	}
	c := rest[0]
	return c == '/' || c == '!' || c == '?' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// tagEnd returns the index just past the '>' closing the tag at start,
// skipping quoted attribute values, or -1.
func tagEnd(s string, start int) int {
	var quote byte
	for i := start + 1; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i + 1
		}
	}
	return -1
}

// tagName returns the lower-case element name of a tag's inside ("p class=x",
// "/p", "br/") and whether it closes an element.
func tagName(inside string) (string, bool) {
	closing := strings.HasPrefix(inside, "/")
	inside = strings.TrimPrefix(inside, "/")
	end := strings.IndexFunc(inside, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '/' || r == '>'
	})
	if end >= 0 {
		inside = inside[:end]
	}
	return strings.ToLower(inside), closing
}

// skipPast returns the index after the tag that starts with prefix (matched
// case-insensitively) at or after i, or len(s) if there is none.
func skipPast(s string, i int, prefix string) int {
	// Byte by byte: lower-casing the whole string could change its length.
	for at := i; at+len(prefix) <= len(s); at++ {
		if strings.EqualFold(s[at:at+len(prefix)], prefix) {
			if end := tagEnd(s, at); end >= 0 {
				return end
			}
			return len(s)
		}
	}
	return len(s)
}
