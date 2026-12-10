package truenas

func texts() map[string]map[string]string { //nolint:gosec // G101: UI texts, not credentials
	return map[string]map[string]string{
		"en": { //nolint:gosec // G101: UI texts, not credentials
			"connection":   "TrueNAS server",
			"server":       "TrueNAS server",
			"serverHelp":   "The TrueNAS connection to read.",
			"url":          "Server address",
			"urlHelp":      "The https address you open TrueNAS at, e.g. https://nas.local. TrueNAS 25.04 or later. NaviDock needs https: it signs in with the API key, and TrueNAS closes keys that travel over plain http. NaviDock adds /api/current itself.",
			"username":     "User name",
			"usernameHelp": "The TrueNAS user the API key belongs to. Make a dedicated user with the Readonly Admin role (READONLY_ADMIN).",
			"apiKey":       "API key",
			"apiKeyHelp":   "Create it in TrueNAS under Credentials > Users > API Keys, for a user with the READONLY_ADMIN role. NaviDock signs in with it at each refresh over a secure socket to this address only, and only reads. After a refusal nothing more is sent until you fix the key and press Test.",
			"pools":        "TrueNAS: pools",
			"disks":        "TrueNAS: disks",
			"alerts":       "TrueNAS: alerts",
			"limit":        "Alerts shown",
			"limitHelp":    "How many alerts to list, the newest first (1 to 20).",
			"poolsHealthy": "Healthy pools",
		},
		"es": { //nolint:gosec // G101: UI texts, not credentials
			"connection":   "Servidor TrueNAS",
			"server":       "Servidor TrueNAS",
			"serverHelp":   "La conexión de TrueNAS que se lee.",
			"url":          "Dirección del servidor",
			"urlHelp":      "La dirección https con la que abres TrueNAS, p. ej. https://nas.local. TrueNAS 25.04 o posterior. NaviDock necesita https: inicia sesión con la clave de API y TrueNAS cierra las claves que viajan por http sin cifrar. NaviDock añade /api/current por su cuenta.",
			"username":     "Usuario",
			"usernameHelp": "El usuario de TrueNAS al que pertenece la clave de API. Crea un usuario dedicado con el rol Administrador de solo lectura (READONLY_ADMIN).",
			"apiKey":       "Clave de API",
			"apiKeyHelp":   "Créala en TrueNAS en Credenciales > Usuarios > Claves de API, para un usuario con el rol READONLY_ADMIN. NaviDock inicia sesión con ella en cada actualización, por un socket seguro y solo hacia esta dirección, y solo lee. Tras un rechazo no se envía nada más hasta que corrijas la clave y pulses Probar.",
			"pools":        "TrueNAS: pools",
			"disks":        "TrueNAS: discos",
			"alerts":       "TrueNAS: alertas",
			"limit":        "Alertas mostradas",
			"limitHelp":    "Cuántas alertas listar, las más recientes primero (de 1 a 20).",
			"poolsHealthy": "Pools sanos",
		},
	}
}
