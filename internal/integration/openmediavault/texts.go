package openmediavault

// texts are the UI texts of the manifest, in every language NaviDock has.
func texts() map[string]map[string]string {
	return map[string]map[string]string{
		"en": { //nolint:gosec // G101: UI texts, not credentials
			"connection":      "OpenMediaVault server",
			"server":          "OpenMediaVault server",
			"url":             "Server address",
			"urlHelp":         "The address you open the OpenMediaVault web interface at, e.g. http://192.168.1.30 or https://omv.example.com. OpenMediaVault 6 and 7.",
			"username":        "User name",
			"usernameHelp":    "A dedicated OpenMediaVault web interface user for NaviDock, with the administrator role (the web interface only lets administrators read the system and file system information). It only reads.",
			"password":        "Password",
			"passwordHelp":    "The password of that user. NaviDock signs in with it, only reads, and signs out when you change or remove the connection. NaviDock never retries a refused password by itself and sends at most 4 wrong ones to this server (cards and Test together) in 2 hours. If it is refused, fix the password and press Test.",
			"system":          "OpenMediaVault: system",
			"systemHelp":      "Two rings with the processor load and the memory in use, and how long the server has been up; the stat is the processor load.",
			"filesystems":     "OpenMediaVault: file systems",
			"filesystemsHelp": "Each mounted file system with its state and how full it is; the stat is how many are mounted out of the total.",
			"cpu":             "CPU",
			"memory":          "Memory",
		},
		"es": { //nolint:gosec // G101: UI texts, not credentials
			"connection":      "Servidor OpenMediaVault",
			"server":          "Servidor OpenMediaVault",
			"url":             "Dirección del servidor",
			"urlHelp":         "La dirección con la que abres la interfaz web de OpenMediaVault, p. ej. http://192.168.1.30 o https://omv.example.com. OpenMediaVault 6 y 7.",
			"username":        "Usuario",
			"usernameHelp":    "Un usuario de la interfaz web de OpenMediaVault solo para NaviDock, con el rol de administrador (la interfaz web solo deja leer la información del sistema y de los sistemas de archivos a los administradores). Solo lee.",
			"password":        "Contraseña",
			"passwordHelp":    "La contraseña de ese usuario. NaviDock inicia sesión con ella, solo lee y cierra la sesión cuando cambias o quitas la conexión. NaviDock nunca reintenta por sí solo una contraseña rechazada y envía como máximo 4 erróneas a este servidor (tarjetas y Probar juntos) en 2 horas. Si la rechaza, corrige la contraseña y pulsa Probar.",
			"system":          "OpenMediaVault: sistema",
			"systemHelp":      "Dos anillos con la carga del procesador y la memoria en uso, y cuánto tiempo lleva encendido el servidor; la estadística es la carga del procesador.",
			"filesystems":     "OpenMediaVault: sistemas de archivos",
			"filesystemsHelp": "Cada sistema de archivos montado con su estado y lo lleno que está; la estadística es cuántos están montados del total.",
			"cpu":             "CPU",
			"memory":          "Memoria",
		},
	}
}
