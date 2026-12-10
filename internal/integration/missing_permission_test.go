package integration

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
)

// ADR 0066: the fetcher copies the permission name of a missing_permission
// error when it is a plausible name, and only for that code.
func TestFetcherMissingPermission(t *testing.T) {
	long := "A" + strings.Repeat("B", 63)
	for _, tt := range []struct {
		name string
		err  *Error
		code string
		perm string
	}{
		{"named", &Error{Code: CodeMissingPermission, Permission: "SHARE:READ_ANY"}, CodeMissingPermission, "SHARE:READ_ANY"},
		{"privilege", &Error{Code: CodeMissingPermission, Permission: "Sys.Audit"}, CodeMissingPermission, "Sys.Audit"},
		{"with spaces", &Error{Code: CodeMissingPermission, Permission: "Dashboard: View"}, CodeMissingPermission, "Dashboard: View"},
		{"no name", &Error{Code: CodeMissingPermission}, CodeMissingPermission, ""},
		{"bad characters", &Error{Code: CodeMissingPermission, Permission: "<b>x</b>"}, CodeMissingPermission, ""},
		{"starts with digit", &Error{Code: CodeMissingPermission, Permission: "1ABC"}, CodeMissingPermission, ""},
		{"too long", &Error{Code: CodeMissingPermission, Permission: long + "C"}, CodeMissingPermission, ""},
		{"longest", &Error{Code: CodeMissingPermission, Permission: long}, CodeMissingPermission, long},
		{"other code drops the name", &Error{Code: CodeUpstreamUnauthorized, Permission: "SHARE:READ_ANY"}, CodeUpstreamUnauthorized, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fake{fetch: func(context.Context, Card, Env) (Value, error) { return Value{}, tt.err }}
			fr, _ := newTestFetcher(t, f)
			res := wait(t, fr.Start(card))
			if res.Error == nil || res.Error.Code != tt.code || res.Error.Permission != tt.perm {
				t.Fatalf("error %+v, want %s %q", res.Error, tt.code, tt.perm)
			}
		})
	}
}

func TestMissingPermissionIsCachedAndSerialised(t *testing.T) {
	var calls atomic.Int32
	f := &fake{fetch: func(context.Context, Card, Env) (Value, error) {
		calls.Add(1)
		return Value{}, &Error{Code: CodeMissingPermission, Permission: "SHARE:READ_ANY"}
	}}
	fr, _ := newTestFetcher(t, f)
	wait(t, fr.Start(card))
	wait(t, fr.Start(card))
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d fetches, want 1 (the error is backed off)", n)
	}
	b, _ := json.Marshal(ErrorInfo{Code: CodeMissingPermission, Permission: "A:B"})
	if !strings.Contains(string(b), `"permission":"A:B"`) {
		t.Fatalf("json %s", b)
	}
	b, _ = json.Marshal(ErrorInfo{Code: CodeUpstreamUnauthorized})
	if strings.Contains(string(b), "permission") {
		t.Fatalf("json %s", b)
	}
}
