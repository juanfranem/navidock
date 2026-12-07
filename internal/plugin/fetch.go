package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

// Manifest implements integration.Integration.
func (d *declarative) Manifest() integration.Manifest { return d.manifest }

// Fetch implements integration.Integration: one GET built from the card's
// options, sent through env.HTTP behind the destination guard, and the JSON
// response mapped onto the card's view. The fetcher cleans the result with
// integration.CheckValue.
func (d *declarative) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	c, ok := d.cards[card.Type]
	if !ok {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
	}
	opts, ok := optionValues(card.Options)
	if !ok {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidOptions}
	}
	req, err := c.request(ctx, opts)
	if err != nil {
		return integration.Value{}, err
	}
	if env.HTTP == nil || env.HTTP.Transport == nil {
		return integration.Value{}, errors.New("plugin: no host HTTP client")
	}
	client := *env.HTTP
	client.Transport = guard{base: env.HTTP.Transport, hosts: d.hosts, origins: c.origins(opts)}
	resp, err := client.Do(req)
	if err != nil {
		return integration.Value{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := statusError(resp.StatusCode); err != nil {
		return integration.Value{}, err
	}
	body, err := integration.ReadBody(resp, c.maxBytes)
	if err != nil {
		return integration.Value{}, err
	}
	doc, err := decodeJSON(body)
	if err != nil {
		return integration.Value{}, err
	}
	return c.mapValue(doc)
}

// request builds the card's GET request from its canonical options.
func (c *cardFetch) request(ctx context.Context, opts map[string]string) (*http.Request, error) {
	invalid := &integration.Error{Code: integration.CodeInvalidOptions}
	s, _ := c.url.render(opts, url.PathEscape)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid
	}
	if len(c.query) > 0 {
		q := u.Query()
		for _, p := range c.query {
			// Values are query-escaped by Encode.
			if v, complete := p.t.render(opts, raw); complete {
				q.Set(p.name, v)
			}
		}
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, invalid
	}
	for _, h := range c.headers {
		if v, complete := h.t.render(opts, raw); complete {
			req.Header.Set(h.name, v)
		}
	}
	return req, nil
}

// origins are the origins of the card's url options, which the guard
// allows besides permissions.hosts (Q5 = A).
func (c *cardFetch) origins(opts map[string]string) []string {
	var out []string
	for _, f := range c.spec.Fields {
		if f.Type != integration.FieldURL || opts[f.Key] == "" {
			continue
		}
		if u, err := url.Parse(opts[f.Key]); err == nil && u.Host != "" {
			out = append(out, origin(u))
		}
	}
	return out
}

// statusError maps an upstream status to its fetch error (ADR 0022).
func statusError(status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &integration.Error{Code: integration.CodeUpstreamUnauthorized, Status: status}
	case status == http.StatusTooManyRequests:
		return &integration.Error{Code: integration.CodeUpstreamRateLimited, Status: status}
	}
	return &integration.Error{Code: integration.CodeUpstreamStatus, Status: status}
}

// decodeJSON decodes one JSON value, numbers kept as written.
func decodeJSON(body []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, &integration.Error{Code: integration.CodeInvalidResponse, Err: errors.New("data after the JSON value")}
	}
	return doc, nil
}

// guard wraps the host's transport: every request, the first and each
// redirect hop, must go to a permitted destination (ADR 0021 Q5 = A), or it
// fails as blocked before any connection is made.
type guard struct {
	base    http.RoundTripper
	hosts   []hostPattern
	origins []string
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !permitted(r.URL, g.hosts, g.origins) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fmt.Errorf("plugin request to %s: %w", r.URL.Host, outbound.ErrBlocked)
	}
	return g.base.RoundTrip(r)
}
