package config

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

// basicConn is an integration whose connection signs in with HTTP Basic, the
// user name being its "user" field (ADR 0062).
type basicConn struct{ integrationtest.Counter }

func (basicConn) Manifest() integration.Manifest {
	texts := map[string]string{"card": "Card", "conn": "Conn", "connection": "Connection", "url": "URL", "user": "User", "pw": "Password"}
	return integration.Manifest{
		ID: "basicdemo", Version: "1.0.0", Contract: integration.ContractVersion,
		Cards: []integration.CardSpec{{Type: "basicdemo.card", LabelKey: "card", View: "list", W: 1, H: 1,
			Fields: []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true}}}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
		Connection: &integration.ConnectionSpec{
			LabelKey: "conn", URLField: "url",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", Required: true},
				{Key: "user", Type: integration.FieldText, LabelKey: "user", MaxLength: 100},
			},
			Secret: &integration.SecretSpec{LabelKey: "pw", In: integration.SecretInBasic, UserField: "user", Optional: true},
		},
	}
}

// M14a2 AC8: a user name Basic cannot carry is refused when the connection is
// saved.
func TestBasicUserNameIsCheckedOnSave(t *testing.T) {
	reg, err := integration.NewRegistry(basicConn{})
	if err != nil {
		t.Fatal(err)
	}
	conn := func(user string) string {
		return `{"id":"k1","integration":"basicdemo","name":"A","options":{"url":"http://nas.lan","user":` + mustQuote(user) + `}}`
	}
	for _, tt := range []struct {
		name, user string
		want       []Problem
	}{
		{"fine", "ana", nil},
		{"empty", "", nil},
		{"colon", "a:b", []Problem{{"connections[0].options.user", CodeInvalidFormat}}},
		{"newline", "a\nb", []Problem{{"connections[0].options.user", CodeInvalidFormat}}},
		{"NUL", "a\x00b", []Problem{{"connections[0].options.user", CodeInvalidFormat}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateWith(connDoc(t, conn(tt.user), ""), reg)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func mustQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
