package youtube

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// Reading a channel page (M13d2, ADR 0040): the public feeds take only a
// channel id, so an @handle is turned into one by reading the handle's page on
// the fixed origin. The page is a stream that is never stored or shown: only
// a channel id matching a strict pattern is kept.
const (
	maxPageBytes = 3 << 20
	readChunk    = 32 << 10
	// overlap is how much of the previous chunk is searched again, so a match
	// across two reads is found; it exceeds the longest match.
	overlap = 128
)

var (
	canonicalPattern  = regexp.MustCompile(`<link rel="canonical" href="https://www\.youtube\.com/channel/(UC[A-Za-z0-9_-]{22})"`)
	externalIDPattern = regexp.MustCompile(`"externalId":"(UC[A-Za-z0-9_-]{22})"`)

	errNoChannelID = errors.New("no channel id in the page")
	errOffOrigin   = errors.New("redirect to another host")
)

// resolve returns the channel id of an @handle (given without the @): one
// GET of https://www.youtube.com/@<handle>. The handle is checked again
// here, and goes into the path escaped.
func (y YouTube) resolve(ctx context.Context, env integration.Env, handle string) (string, error) {
	h, ok := handleEntry(handle)
	if !ok {
		return "", &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("not a handle")}
	}
	return y.fetchChannelID(ctx, env, h.id)
}

// onOrigin reports whether u is on the scheme and host this integration
// talks to.
func (y YouTube) onOrigin(u *url.URL) bool {
	b, err := url.Parse(y.base)
	return err == nil && u != nil && strings.EqualFold(u.Scheme, b.Scheme) && strings.EqualFold(u.Host, b.Host)
}

// fetchChannelID reads the page of handle (already validated and lower-cased).
func (y YouTube) fetchChannelID(ctx context.Context, env integration.Env, handle string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, y.base+"/@"+url.PathEscape(handle), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html")
	// A copy of the client with one more rule: a redirect that leaves the
	// origin (a consent page) is an error and is never followed. The rest of
	// the host's policy (redirect count, address rules) still applies. No jar
	// is set, so no cookie is sent or kept.
	client := *env.HTTP
	prev := client.CheckRedirect
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if !y.onOrigin(r.URL) {
			return errOffOrigin
		}
		if prev != nil {
			return prev(r, via)
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errOffOrigin) {
			return "", &integration.Error{Code: integration.CodeInvalidResponse, Err: errOffOrigin}
		}
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := integration.StatusError(resp.StatusCode); err != nil {
		return "", err
	}
	if !y.onOrigin(resp.Request.URL) {
		return "", &integration.Error{Code: integration.CodeInvalidResponse, Err: errOffOrigin}
	}
	return findChannelID(resp.Body, readChunk)
}

// findChannelID reads r (at most maxPageBytes, chunk bytes at a time) and
// returns the id of the first canonical channel link; if the page has none,
// the first "externalId". A read error is returned as is; no match is
// invalid_response.
func findChannelID(r io.Reader, chunk int) (string, error) {
	buf := make([]byte, chunk)
	var window []byte
	external := ""
	for read := 0; read < maxPageBytes; {
		n, err := io.ReadFull(r, buf[:min(chunk, maxPageBytes-read)])
		read += n
		window = append(window, buf[:n]...)
		if m := canonicalPattern.FindSubmatch(window); m != nil {
			return string(m[1]), nil
		}
		if m := externalIDPattern.FindSubmatch(window); m != nil && external == "" {
			external = string(m[1])
		}
		if len(window) > overlap {
			window = bytes.Clone(window[len(window)-overlap:])
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return "", err
		}
	}
	if external != "" {
		return external, nil
	}
	return "", &integration.Error{Code: integration.CodeInvalidResponse, Err: errNoChannelID}
}
