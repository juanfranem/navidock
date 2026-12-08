package docscheck_test

import (
	"reflect"
	"testing"
)

func TestSlugger(t *testing.T) {
	cases := []struct {
		headings []string
		want     []string
	}{
		{[]string{"Sign-in through your reverse proxy"}, []string{"sign-in-through-your-reverse-proxy"}},
		{[]string{"Single sign-on (OIDC)"}, []string{"single-sign-on-oidc"}},
		{[]string{"Data & permissions"}, []string{"data--permissions"}},
		{[]string{"`-reset-auth` and `?safe`"}, []string{"-reset-auth-and-safe"}},
		{[]string{"Snake_case stays"}, []string{"snake_case-stays"}},
		{[]string{"M7d Unraid start/stop 🔒"}, []string{"m7d-unraid-startstop-"}},
		{[]string{"Año 2026"}, []string{"año-2026"}},
		{[]string{"[Linked](other.md) title"}, []string{"linked-title"}},
		{[]string{"Notes", "Notes", "Notes"}, []string{"notes", "notes-1", "notes-2"}},
		{[]string{"Notes 1", "Notes", "Notes"}, []string{"notes-1", "notes", "notes-2"}},
	}
	for _, c := range cases {
		s := newSlugger()
		var got []string
		for _, h := range c.headings {
			got = append(got, s.slug(h))
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("slugs of %q = %q, want %q", c.headings, got, c.want)
		}
	}
}

func TestScanMarkdown(t *testing.T) {
	src := "# Title\n" +
		"See [install](install.md#docker) and [here](#title).\n" +
		"Not a link: `[x](missing.md)` nor ``a `[y](z.md)` b``.\n" +
		"```sh\n[fenced](nope.md)\n# not a heading\n```\n" +
		"~~~\n[tilde](nope.md)\n~~~\n" +
		"![Logo](img/logo.png) ![](img/no-alt.png)\n" +
		"[ref link][guide] and [collapsed][] and - [ ] task [IP]\n" +
		"<img src=\"a.png\"> <img alt=\"Hi\" src=\"b.png\">\n" +
		"[external](https://example.com) <https://example.com>\n" +
		"<video poster=\"p.png\" controls><source src=\"v.mp4\" type=\"video/mp4\"><a href=\"v.mp4#t=2\">Watch</a></video>\n" +
		"<a href=\"https://example.com/x\">out</a> <video src=\"w.webm\"></video> `<a href=\"code.md\">`\n" +
		"## Second `code` heading ##\n" +
		"[guide]: docs/guide.md#start\n" +
		"[collapsed]: other.md\n"
	doc := scanMarkdown(src)

	wantHeadings := []string{"title", "second-code-heading"}
	if !reflect.DeepEqual(doc.anchors, wantHeadings) {
		t.Errorf("anchors = %q, want %q", doc.anchors, wantHeadings)
	}
	var targets []string
	for _, l := range doc.links {
		targets = append(targets, l.target)
	}
	wantTargets := []string{"install.md#docker", "#title", "img/logo.png", "img/no-alt.png",
		"https://example.com", "p.png", "v.mp4", "v.mp4#t=2", "https://example.com/x", "w.webm",
		"docs/guide.md#start", "other.md"}
	if !reflect.DeepEqual(targets, wantTargets) {
		t.Errorf("targets = %q, want %q", targets, wantTargets)
	}
	var images []string
	for _, l := range doc.links {
		if l.image {
			images = append(images, l.target+"|"+l.alt)
		}
	}
	wantImages := []string{"img/logo.png|Logo", "img/no-alt.png|"}
	if !reflect.DeepEqual(images, wantImages) {
		t.Errorf("images = %q, want %q", images, wantImages)
	}
	wantHTML := []string{"a.png|", "b.png|Hi"}
	var html []string
	for _, l := range doc.htmlImages {
		html = append(html, l.target+"|"+l.alt)
	}
	if !reflect.DeepEqual(html, wantHTML) {
		t.Errorf("html images = %q, want %q", html, wantHTML)
	}
	if want := []string{"guide", "collapsed"}; !reflect.DeepEqual(doc.refUses, want) {
		t.Errorf("reference uses = %q, want %q", doc.refUses, want)
	}
}
