package config

import (
	"errors"
	"reflect"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/calendar"
)

// AC19 (M11e4): the calendar card names up to five connections of one
// integration; options saved with the single field are valid unchanged, the
// same connection twice is refused at the second field, and a connection named
// by any field cannot be removed.
func TestCalendarCardNamesSeveralConnections(t *testing.T) {
	reg, err := integration.NewRegistry(calendar.New())
	if err != nil {
		t.Fatal(err)
	}
	conn := func(id string) string {
		return `{"id":"` + id + `","integration":"calendar","name":"Cal ` + id + `","options":{}}`
	}
	conns := conn("c1") + "," + conn("c2") + "," + conn("c3") + "," + conn("c4") + "," + conn("c5")
	card := func(opts string) string {
		return `{"id":"c","type":"calendar.events","w":2,"h":3,"options":` + opts + `}`
	}
	tests := []struct {
		name, card string
		want       []Problem
	}{
		{"saved by M11e2: the single field", card(`{"calendar":"c1","days":7,"limit":8,"timeZone":"Europe/Madrid"}`), nil},
		{"five calendars", card(`{"calendar":"c1","calendar2":"c2","calendar3":"c3","calendar4":"c4","calendar5":"c5"}`), nil},
		{"the same one twice", card(`{"calendar":"c1","calendar2":"c1"}`), []Problem{{cp + ".options.calendar2", "duplicate"}}},
		{"an unknown connection", card(`{"calendar":"c1","calendar3":"zz"}`), []Problem{{cp + ".options.calendar3", "unknown_connection"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateWith(connDoc(t, conns, tt.card), reg); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}

	s, err := Load(t.TempDir(), WithIntegrations(integration.NewCatalog(reg)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	all := card(`{"calendar":"c1","calendar2":"c2","calendar5":"c5"}`)
	if _, etag, err = s.Replace(etag, connDoc(t, conns, all)); err != nil {
		t.Fatal(err)
	}
	_, _, err = s.Replace(etag, connDoc(t, conn("c1")+","+conn("c2"), all))
	var ve *ValidationError
	if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Problems, []Problem{{cp + ".options.calendar5", "unknown_connection"}}) {
		t.Fatalf("removing a used connection: %v", err)
	}
}
