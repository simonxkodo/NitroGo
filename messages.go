package main

import "fmt"

// messages are the texts shown by the Go side of the app (the frontend has
// its own in frontend/i18n.js).
var messages = map[string]map[string]string{
	"en": {
		"warn.cannotReceive": "Cannot receive files: %s",
		"warn.portBusy":      "Port %d is in use (is NitroShare open on this computer?). Receiving on port %d instead.",
		"warn.noDiscovery":   "Device discovery is not available: %s",
		"warn.noListen":      "Other devices will not be found automatically: %s",
		"dlg.chooseFolders":  "Choose the folders to send",
		"dlg.chooseFiles":    "Choose the files to send",
		"dlg.downloadDir":    "Folder for received files",
		"err.badAddress":     "Invalid address: use an IP address such as 192.168.1.20, or a device name",
		"err.nothingToSend":  "Nothing to send",
		"notify.text":        "Text from %s",
		"notify.textCopied":  "Text from %s, copied to the clipboard",
		"notify.file":        "File received from %s",
		"notify.files":       "%d items received from %s",
		"notify.more":        " and %d more",
		"err.noText":         "The text is empty",
		"err.textTooLong":    "The text is too long (at most 1 MB)",
		"err.badLink":        "Only web links (http, https) can be opened",
		"err.cannotConnect":  "%s does not answer. Check that NitroGo is open there and that both devices are on the same network, then try again",
		"err.peerGone":       "The device is no longer available",
		"err.peerTLS":        "%s uses TLS, which NitroGo does not support yet: turn it off in NitroShare's settings",
		"err.emptyName":      "The name cannot be empty",
		"err.refusedByPeer":  "The recipient refused the files",
		"err.canceledByPeer": "Canceled by the other device",
		"tray.open":          "Open NitroGo",
		"tray.openDir":       "Open the received files folder",
		"tray.quit":          "Quit NitroGo",
		"warn.autostart":     "Cannot set up start at login: %s",
	},
	"it": {
		"warn.cannotReceive": "Impossibile ricevere file: %s",
		"warn.portBusy":      "La porta %d è occupata (NitroShare è aperto su questo computer?). Ricevo sulla porta %d.",
		"warn.noDiscovery":   "Ricerca dei dispositivi non disponibile: %s",
		"warn.noListen":      "Gli altri dispositivi non verranno trovati automaticamente: %s",
		"dlg.chooseFolders":  "Scegli le cartelle da inviare",
		"dlg.chooseFiles":    "Scegli i file da inviare",
		"dlg.downloadDir":    "Cartella per i file ricevuti",
		"err.badAddress":     "Indirizzo non valido: usa un indirizzo IP come 192.168.1.20 oppure il nome del dispositivo",
		"err.nothingToSend":  "Nessun file da inviare",
		"notify.text":        "Testo da %s",
		"notify.textCopied":  "Testo da %s, copiato negli appunti",
		"notify.file":        "File ricevuto da %s",
		"notify.files":       "%d elementi ricevuti da %s",
		"notify.more":        " e altri %d",
		"err.noText":         "Il testo è vuoto",
		"err.textTooLong":    "Il testo è troppo lungo (al massimo 1 MB)",
		"err.badLink":        "Si possono aprire solo link web (http, https)",
		"err.cannotConnect":  "%s non risponde. Controlla che NitroGo sia aperto e che i due dispositivi siano sulla stessa rete, poi riprova",
		"err.peerGone":       "Il dispositivo non è più disponibile",
		"err.peerTLS":        "%s usa TLS, che NitroGo non supporta ancora: disattivalo nelle impostazioni di NitroShare",
		"err.emptyName":      "Il nome non può essere vuoto",
		"err.refusedByPeer":  "Il destinatario ha rifiutato i file",
		"err.canceledByPeer": "Annullato dall'altro dispositivo",
		"tray.open":          "Apri NitroGo",
		"tray.openDir":       "Apri la cartella dei file ricevuti",
		"tray.quit":          "Esci da NitroGo",
		"warn.autostart":     "Impossibile impostare l'avvio automatico: %s",
	},
	"es": {
		"warn.cannotReceive": "No se pueden recibir archivos: %s",
		"warn.portBusy":      "El puerto %d está ocupado (¿NitroShare está abierto en este ordenador?). Recibiendo en el puerto %d.",
		"warn.noDiscovery":   "La búsqueda de dispositivos no está disponible: %s",
		"warn.noListen":      "Los demás dispositivos no se encontrarán automáticamente: %s",
		"dlg.chooseFolders":  "Elige las carpetas que quieres enviar",
		"dlg.chooseFiles":    "Elige los archivos que quieres enviar",
		"dlg.downloadDir":    "Carpeta para los archivos recibidos",
		"err.badAddress":     "Dirección no válida: usa una dirección IP como 192.168.1.20 o el nombre del dispositivo",
		"err.nothingToSend":  "No hay nada que enviar",
		"notify.text":        "Texto de %s",
		"notify.textCopied":  "Texto de %s, copiado al portapapeles",
		"notify.file":        "Archivo recibido de %s",
		"notify.files":       "%d elementos recibidos de %s",
		"notify.more":        " y %d más",
		"err.noText":         "El texto está vacío",
		"err.textTooLong":    "El texto es demasiado largo (como máximo 1 MB)",
		"err.badLink":        "Solo se pueden abrir enlaces web (http, https)",
		"err.cannotConnect":  "%s no responde. Comprueba que NitroGo esté abierto y que los dos dispositivos estén en la misma red, e inténtalo de nuevo",
		"err.peerGone":       "El dispositivo ya no está disponible",
		"err.peerTLS":        "%s usa TLS, que NitroGo aún no admite: desactívalo en la configuración de NitroShare",
		"err.emptyName":      "El nombre no puede estar vacío",
		"err.refusedByPeer":  "El destinatario rechazó los archivos",
		"err.canceledByPeer": "Cancelado por el otro dispositivo",
		"tray.open":          "Abrir NitroGo",
		"tray.openDir":       "Abrir la carpeta de archivos recibidos",
		"tray.quit":          "Salir de NitroGo",
		"warn.autostart":     "No se puede configurar el inicio automático: %s",
	},
	"pt": {
		"warn.cannotReceive": "Não é possível receber arquivos: %s",
		"warn.portBusy":      "A porta %d está em uso (o NitroShare está aberto neste computador?). Recebendo na porta %d.",
		"warn.noDiscovery":   "A busca de dispositivos não está disponível: %s",
		"warn.noListen":      "Os outros dispositivos não serão encontrados automaticamente: %s",
		"dlg.chooseFolders":  "Escolha as pastas para enviar",
		"dlg.chooseFiles":    "Escolha os arquivos para enviar",
		"dlg.downloadDir":    "Pasta para os arquivos recebidos",
		"err.badAddress":     "Endereço inválido: use um endereço IP como 192.168.1.20 ou o nome do dispositivo",
		"err.nothingToSend":  "Nada para enviar",
		"notify.text":        "Texto de %s",
		"notify.textCopied":  "Texto de %s, copiado para a área de transferência",
		"notify.file":        "Arquivo recebido de %s",
		"notify.files":       "%d itens recebidos de %s",
		"notify.more":        " e mais %d",
		"err.noText":         "O texto está vazio",
		"err.textTooLong":    "O texto é longo demais (no máximo 1 MB)",
		"err.badLink":        "Só é possível abrir links da web (http, https)",
		"err.cannotConnect":  "%s não responde. Verifique se o NitroGo está aberto e se os dois dispositivos estão na mesma rede e tente novamente",
		"err.peerGone":       "O dispositivo não está mais disponível",
		"err.peerTLS":        "%s usa TLS, que o NitroGo ainda não suporta: desative-o nas configurações do NitroShare",
		"err.emptyName":      "O nome não pode ficar vazio",
		"err.refusedByPeer":  "O destinatário recusou os arquivos",
		"err.canceledByPeer": "Cancelado pelo outro dispositivo",
		"tray.open":          "Abrir o NitroGo",
		"tray.openDir":       "Abrir a pasta de arquivos recebidos",
		"tray.quit":          "Sair do NitroGo",
		"warn.autostart":     "Não é possível configurar a inicialização automática: %s",
	},
}

// message formats a text in the given language, falling back to English.
func message(lang, key string, args ...any) string {
	s := messages[lang][key]
	if s == "" {
		s = messages["en"][key]
	}
	if s == "" {
		s = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}
