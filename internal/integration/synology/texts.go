package synology

// texts are the UI texts of the manifest, in every language NaviDock has.
func texts() map[string]map[string]string {
	return map[string]map[string]string{
		"en": { //nolint:gosec // G101: UI texts, not credentials
			"connection":   "Synology DiskStation",
			"server":       "Synology DiskStation",
			"url":          "Server address",
			"urlHelp":      "The address you open DSM at, e.g. https://192.168.1.20:5001 or http://192.168.1.20:5000. DSM 7 only.",
			"username":     "User name",
			"usernameHelp": "A dedicated DSM account for NaviDock. It must not use two-step verification (2FA): DSM then asks for a code NaviDock cannot give. It needs to be in the administrators group, because DSM only lets administrators read the system and storage information.",
			"password":     "Password",
			"passwordHelp": "The password of that account. NaviDock signs in with it, only reads, and signs out when you change or remove the connection. DSM blocks an address after several wrong passwords (Control Panel → Security → Protection, 10 failures in 5 minutes by default), so NaviDock never retries a refused password by itself and sends at most 4 wrong ones to this server (cards and Test together) in 2 hours. If it is refused, fix the password, check that the account has no 2FA, and press Test.",
			"system":       "Synology: system",
			"systemHelp":   "Two rings with the processor load and the memory in use; the stat is the processor load.",
			"volumes":      "Synology: volumes",
			"volumesHelp":  "Each volume with its state and how full it is; the stat is how many are normal out of the total.",
			"cpu":          "CPU",
			"memory":       "Memory",
		},
		"es": { //nolint:gosec // G101: UI texts, not credentials
			"connection":   "Synology DiskStation",
			"server":       "Synology DiskStation",
			"url":          "Dirección del servidor",
			"urlHelp":      "La dirección con la que abres DSM, p. ej. https://192.168.1.20:5001 o http://192.168.1.20:5000. Solo DSM 7.",
			"username":     "Usuario",
			"usernameHelp": "Una cuenta de DSM solo para NaviDock. No debe usar la verificación en dos pasos (2FA): DSM pediría un código que NaviDock no puede dar. Debe estar en el grupo de administradores, porque DSM solo deja leer la información del sistema y del almacenamiento a los administradores.",
			"password":     "Contraseña",
			"passwordHelp": "La contraseña de esa cuenta. NaviDock inicia sesión con ella, solo lee y cierra la sesión cuando cambias o quitas la conexión. DSM bloquea una dirección tras varias contraseñas erróneas (Panel de control → Seguridad → Protección, 10 fallos en 5 minutos por defecto), así que NaviDock nunca reintenta por sí solo una contraseña rechazada y envía como máximo 4 erróneas a este servidor (tarjetas y Probar juntos) en 2 horas. Si la rechaza, corrige la contraseña, comprueba que la cuenta no tenga 2FA y pulsa Probar.",
			"system":       "Synology: sistema",
			"systemHelp":   "Dos anillos con la carga del procesador y la memoria en uso; la estadística es la carga del procesador.",
			"volumes":      "Synology: volúmenes",
			"volumesHelp":  "Cada volumen con su estado y lo lleno que está; la estadística es cuántos están normales del total.",
			"cpu":          "CPU",
			"memory":       "Memoria",
		},
	}
}
