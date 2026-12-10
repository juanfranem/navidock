// Package peanut is the built-in "NUT (PeaNUT)" integration (M19d1): the state
// of a UPS served by Network UPS Tools, read through the HTTP API of the
// PeaNUT web front end (https://github.com/Brandawg93/PeaNUT, ADR 0076).
//
// PeaNUT signs in with HTTP Basic when its authentication is on. The user name
// is an ordinary field, the password the secret the host builds the header
// from (ADR 0062): this package never sees either. Only GET requests are sent.
package peanut

import (
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// PeaNUT implements integration.Integration and ConnectionTester.
type PeaNUT struct{}

// New returns the PeaNUT integration.
func New() PeaNUT { return PeaNUT{} }

// Manifest implements integration.Integration.
func (PeaNUT) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "peanut", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: connection(),
		Cards: []integration.CardSpec{{
			// Public, like unraid.ups: no names or addresses in the value.
			Type: "peanut.ups", LabelKey: "ups", View: "gauge", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "upsHelp", Required: true},
				{Key: "ups", Type: integration.FieldText, LabelKey: "upsName", HelpKey: "upsNameHelp", MaxLength: 64},
			},
		}},
		I18n: texts(),
	}
}

// connection is the address, the user name and the password the host sends as
// HTTP Basic (ADR 0062).
func connection() *integration.ConnectionSpec {
	return &integration.ConnectionSpec{
		LabelKey: "connection",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", MaxLength: 100},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret: &integration.SecretSpec{
			LabelKey: "password", HelpKey: "passwordHelp",
			In: integration.SecretInBasic, UserField: "username", Optional: true,
		},
	}
}

func texts() map[string]map[string]string { //nolint:gosec // G101: UI texts, not credentials
	return map[string]map[string]string{
		"en": {
			"connection":   "PeaNUT server",
			"server":       "PeaNUT server",
			"url":          "Server address",
			"urlHelp":      "The address you open PeaNUT's web interface at, e.g. http://192.168.1.10:8080, including the sub-path if it sits behind a reverse proxy. NaviDock adds /api/v1 itself.",
			"username":     "User name",
			"usernameHelp": "Only if you turned on authentication in PeaNUT. Leave it empty otherwise.",
			"password":     "Password",
			"passwordHelp": "Only if you turned on authentication in PeaNUT. NaviDock sends it as HTTP Basic to this address only, and only reads. After a refusal nothing more is sent until you fix the password and press Test. Leave it empty if PeaNUT lets this address in without a password.",
			"ups":          "NUT (PeaNUT): UPS",
			"upsHelp":      "Shows the battery charge and the load of a UPS as round meters; the stat is the runtime left, with the UPS status.",
			"upsName":      "UPS name",
			"upsNameHelp":  "The name of the UPS in NUT (the one before @ in ups@host), e.g. ups. Leave it empty to show the first UPS PeaNUT knows.",
			"battery":      "Battery",
			"upsLoad":      "Load",
			"statusOL":     "Online", "statusOB": "On battery", "statusLB": "Low battery", "statusCHRG": "Charging",
			"statusDISCHRG": "Discharging", "statusRB": "Replace battery", "statusOVER": "Overload",
			"statusBYPASS": "Bypass", "statusOFF": "Off", "statusFSD": "Shutting down",
		},
		"es": { //nolint:gosec // G101: UI texts, not credentials
			"connection":   "Servidor PeaNUT",
			"server":       "Servidor PeaNUT",
			"url":          "Dirección del servidor",
			"urlHelp":      "La dirección con la que abres la interfaz web de PeaNUT, p. ej. http://192.168.1.10:8080, con su subruta si está detrás de un proxy inverso. NaviDock añade /api/v1 por su cuenta.",
			"username":     "Usuario",
			"usernameHelp": "Solo si tienes la autenticación de PeaNUT activada. Déjalo vacío en caso contrario.",
			"password":     "Contraseña",
			"passwordHelp": "Solo si tienes la autenticación de PeaNUT activada. NaviDock la envía como HTTP Basic solo a esta dirección, y solo lee. Tras un rechazo no se envía nada más hasta que corrijas la contraseña y pulses Probar. Déjala vacía si PeaNUT deja entrar a esta dirección sin contraseña.",
			"ups":          "NUT (PeaNUT): SAI",
			"upsHelp":      "Muestra la carga de la batería y la carga eléctrica de un SAI como medidores redondos; la estadística es la autonomía restante, con el estado del SAI.",
			"upsName":      "Nombre del SAI",
			"upsNameHelp":  "El nombre del SAI en NUT (el que va antes de @ en ups@host), p. ej. ups. Déjalo vacío para mostrar el primer SAI que conozca PeaNUT.",
			"battery":      "Batería",
			"upsLoad":      "Carga",
			"statusOL":     "En línea", "statusOB": "Con batería", "statusLB": "Batería baja", "statusCHRG": "Cargando",
			"statusDISCHRG": "Descargando", "statusRB": "Cambiar batería", "statusOVER": "Sobrecarga",
			"statusBYPASS": "Bypass", "statusOFF": "Apagado", "statusFSD": "Apagando",
		},
	}
}
