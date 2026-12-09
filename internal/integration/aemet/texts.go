package aemet

// texts returns the manifest's English and Spanish texts.
func texts() (en, es map[string]string) {
	en = map[string]string{
		"connection":       "AEMET OpenData account",
		"key":              "API key",
		"keyHelp":          "Request a free key at https://opendata.aemet.es/centrodedescargas/altaUsuario. Keys expire after 3 months.",
		"card":             "AEMET forecast",
		"hourlyCard":       "AEMET hourly forecast",
		"warningsCard":     "AEMET weather warnings",
		"account":          "AEMET account",
		"municipality":     "Municipality",
		"municipalityHelp": "Type the name of the town and pick it from the list. You can also type the 5-digit INE municipality code, e.g. 28079 for Madrid.",
		"hours":            "Hours to show",
		"hoursHelp":        "How many of the next hours to list, from 12 to 48. Each row shows the temperature and the chance of rain in %.",
		"empty":            "No active warnings",
		"area":             "Area",
		"areaHelp":         "The region whose active warnings are listed. Warning texts come from AEMET in Spanish.",

		"cond.clear":         "Clear",
		"cond.partly-cloudy": "Partly cloudy",
		"cond.cloudy":        "Cloudy",
		"cond.overcast":      "Overcast",
		"cond.rain":          "Rain",
		"cond.drizzle":       "Drizzle",
		"cond.snow":          "Snow",
		"cond.thunderstorm":  "Thunderstorm",
		"cond.fog":           "Fog",
		"cond.unknown":       "No data",
	}
	es = map[string]string{
		"connection":       "Cuenta de AEMET OpenData",
		"key":              "Clave de la API",
		"keyHelp":          "Pide una clave gratuita en https://opendata.aemet.es/centrodedescargas/altaUsuario. Las claves caducan a los 3 meses.",
		"card":             "Previsión de AEMET",
		"hourlyCard":       "Previsión horaria de AEMET",
		"warningsCard":     "Avisos meteorológicos de AEMET",
		"account":          "Cuenta de AEMET",
		"municipality":     "Municipio",
		"municipalityHelp": "Escribe el nombre del municipio y elígelo de la lista. También puedes escribir el código INE de 5 cifras, p. ej. 28079 para Madrid.",
		"hours":            "Horas a mostrar",
		"hoursHelp":        "Cuántas de las próximas horas se listan, de 12 a 48. Cada fila muestra la temperatura y la probabilidad de lluvia en %.",
		"empty":            "Sin avisos activos",
		"area":             "Zona",
		"areaHelp":         "La comunidad cuyos avisos activos se listan. Los textos de los avisos los envía AEMET en español.",

		"cond.clear":         "Despejado",
		"cond.partly-cloudy": "Poco nuboso",
		"cond.cloudy":        "Nuboso",
		"cond.overcast":      "Cubierto",
		"cond.rain":          "Lluvia",
		"cond.drizzle":       "Llovizna",
		"cond.snow":          "Nieve",
		"cond.thunderstorm":  "Tormenta",
		"cond.fog":           "Niebla",
		"cond.unknown":       "Sin datos",
	}
	for _, a := range warningsAreas {
		en["area."+a.Code], es["area."+a.Code] = a.En, a.Es
	}
	return en, es
}
