package unraid

import (
	"errors"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// permissions maps a root field of the GraphQL schema to the permission that
// guards it (`@UsePermissions` in the Unraid API source; ADR 0066). The
// names a card reports come from here, never from the upstream's text.
var permissions = map[string]string{
	"array":         "ARRAY:READ_ANY",
	"info":          "INFO:READ_ANY",
	"metrics":       "INFO:READ_ANY",
	"docker":        "DOCKER:READ_ANY",
	"vms":           "VMS:READ_ANY",
	"shares":        "SHARE:READ_ANY",
	"upsDevices":    "CONFIG:READ_ANY",
	"notifications": "NOTIFICATIONS:READ_ANY",
}

// The permission of each card's own query (its first root field): what a
// FORBIDDEN answer without a known field is blamed on.
const (
	permArray  = "ARRAY:READ_ANY"
	permInfo   = "INFO:READ_ANY"
	permDocker = "DOCKER:READ_ANY"
	permVMs    = "VMS:READ_ANY"
	permShares = "SHARE:READ_ANY"
	// permConfig guards upsDevices; CONFIG read also covers other server
	// settings, so the docs say to give it only for the UPS card.
	permConfig        = "CONFIG:READ_ANY"
	permNotifications = "NOTIFICATIONS:READ_ANY"
)

type gqlError struct {
	Message    string `json:"message"`
	Path       []any  `json:"path"`
	Extensions struct {
		Code string `json:"code"`
	} `json:"extensions"`
}

// unauthenticated reports a GraphQL error that means the key was refused as
// a whole: wrong or unknown.
func (e gqlError) unauthenticated() bool {
	if e.Extensions.Code == "UNAUTHENTICATED" {
		return true
	}
	return e.Extensions.Code != "FORBIDDEN" && strings.Contains(strings.ToLower(e.Message), "unauthorized")
}

// forbidden reports a GraphQL error that means the key lacks a permission.
func (e gqlError) forbidden() bool {
	if e.Extensions.Code == "FORBIDDEN" {
		return true
	}
	return e.Extensions.Code != "UNAUTHENTICATED" && strings.Contains(strings.ToLower(e.Message), "forbidden")
}

// permission is the permission of the root field the error refused, or "".
func (e gqlError) permission() string {
	if len(e.Path) == 0 {
		return ""
	}
	root, ok := e.Path[0].(string)
	if !ok {
		return ""
	}
	return permissions[root]
}

// keyRefused is upstream_unauthorized when an error says the key was
// refused, else nil. Actions use it: a refused mutation keeps this one code
// (ADR 0043).
func keyRefused(errs []gqlError) error {
	for _, e := range errs {
		if e.unauthenticated() || e.forbidden() {
			return &integration.Error{Code: integration.CodeUpstreamUnauthorized, Err: errors.New(e.Message)}
		}
	}
	return nil
}

// readRefused is the error of a read that got no usable data when the key
// was refused: upstream_unauthorized for an unknown key, missing_permission
// naming the refused root field's permission (own, the card's, when the field
// is not in the table) for a key without the right; else nil (ADR 0066).
func readRefused(errs []gqlError, own string) error {
	for _, e := range errs {
		switch {
		case e.unauthenticated():
			return &integration.Error{Code: integration.CodeUpstreamUnauthorized, Err: errors.New(e.Message)}
		case e.forbidden():
			p := e.permission()
			if p == "" {
				p = own
			}
			return &integration.Error{Code: integration.CodeMissingPermission, Permission: p, Err: errors.New(e.Message)}
		}
	}
	return nil
}
