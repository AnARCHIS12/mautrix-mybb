// Package i18n holds every sentence the bridge shows to people.
package i18n

import "fmt"

var messages = map[string]map[string]string{
	"eo": {
		"root":            "Forumo",
		"via":             "%s, per Matrix",
		"help":            "Komandoj: !mybb login <uzantnomo> <pasvorto> ; !mybb logout ; !mybb help. En salono de forumo: !topic <titolo>, poste la teksto sur la sekva linio.",
		"private":         "Sendu tiun komandon nur en privata konversacio kun la roboto. Se ĝi enhavis pasvorton, ŝanĝu ĝin.",
		"linked":          "Konto ligita: viaj mesaĝoj aperos sub via foruma nomo. Forigu vian ensalutan mesaĝon se ĝi ankoraŭ videblas.",
		"linked_personal": "Konto ligita. Via privata spaco de la forumo estas kreata: vi ricevos invitojn.",
		"unsure":          "Nekonata rezulto: kontrolu sur la forumo antaŭ ol resendi.",
		"merged":          "Tiu foruma mesaĝo kunigas plurajn mesaĝojn: ŝanĝu aŭ forigu ĝin sur la forumo.",
		"unlinked":        "Konto malligita.",
		"login_error":     "Ensaluto malsukcesis: %s",
		"refused":         "La forumo ne akceptis la mesaĝon: %s",
		"held":            "Via mesaĝo atendas la aprobon de moderiganto.",
		"expired":         "Via foruma seanco finiĝis: la mesaĝo ne estis sendita. Ensalutu denove.",
		"unchanged":       "La forumo ne estis ŝanĝita: ligu denove la konton kiu skribis tiun mesaĝon.",
		"not_redacted":    "Mi ne povis forigi vian ensalutan mesaĝon: forigu ĝin mem.",
		"no_encryption":   "Ĉifritaj konversacioj ne estas subtenataj: malfermu neĉifritan konversacion.",
		"no_topic":        "Por krei temon: !topic <titolo>, poste la teksto sur la sekva linio. Por respondi, skribu en la fadeno de la temo.",
		"no_media":        "Dosieroj ankoraŭ ne estas transdonataj al la forumo.",
		"keep_first":      "La unua mesaĝo de temo kun respondoj ne estas forigita sur la forumo.",
	},
	"fr": {
		"root":            "Forum",
		"via":             "%s, via Matrix",
		"help":            "Commandes : !mybb login <pseudo> <mot de passe> ; !mybb logout ; !mybb help. Dans un salon du forum : !topic <titre>, puis le texte à la ligne.",
		"private":         "N'envoyez cette commande que dans une conversation privée avec le robot. Si elle contenait un mot de passe, changez-le.",
		"linked":          "Compte relié : vos messages paraîtront sous votre nom du forum. Supprimez votre message de connexion s'il est encore visible.",
		"linked_personal": "Compte relié. Votre espace privé du forum se crée : vous allez recevoir des invitations.",
		"unsure":          "Résultat inconnu : vérifiez sur le forum avant de renvoyer.",
		"merged":          "Ce message du forum en réunit plusieurs : modifiez-le ou supprimez-le sur le forum.",
		"unlinked":        "Compte délié.",
		"login_error":     "Connexion refusée : %s",
		"refused":         "Le forum n'a pas accepté le message : %s",
		"held":            "Votre message attend l'approbation de la modération.",
		"expired":         "Votre session sur le forum a expiré : le message n'est pas parti. Reconnectez-vous.",
		"unchanged":       "Le forum n'a pas été modifié : reliez à nouveau le compte qui a écrit ce message.",
		"not_redacted":    "Je n'ai pas pu effacer votre message de connexion : supprimez-le.",
		"no_encryption":   "Les conversations chiffrées ne sont pas prises en charge : ouvrez une conversation non chiffrée.",
		"no_topic":        "Pour ouvrir un sujet : !topic <titre>, puis le texte à la ligne. Pour répondre, écrivez dans le fil du sujet.",
		"no_media":        "Les fichiers ne sont pas encore transmis au forum.",
		"keep_first":      "Le premier message d'un sujet qui a des réponses n'est pas supprimé sur le forum.",
	},
	"en": {
		"root":            "Forum",
		"via":             "%s, via Matrix",
		"help":            "Commands: !mybb login <username> <password> ; !mybb logout ; !mybb help. In a forum room: !topic <title>, then the text on the next line.",
		"private":         "Only send this command in a private chat with the bot. If it contained a password, change it.",
		"linked":          "Account linked: your messages will appear under your forum name. Remove your login message if it is still visible.",
		"linked_personal": "Account linked. Your private forum space is being created: you will receive invitations.",
		"unsure":          "Unknown outcome: check on the forum before sending again.",
		"merged":          "This forum post holds several messages: edit or delete it on the forum.",
		"unlinked":        "Account unlinked.",
		"login_error":     "Login failed: %s",
		"refused":         "The forum did not accept the message: %s",
		"held":            "Your message is waiting for a moderator's approval.",
		"expired":         "Your forum session has expired: the message was not sent. Please log in again.",
		"unchanged":       "The forum was not changed: link the account that wrote this message again.",
		"not_redacted":    "I could not remove your login message: delete it yourself.",
		"no_encryption":   "Encrypted chats are not supported: open an unencrypted one.",
		"no_topic":        "To open a topic: !topic <title>, then the text on the next line. To reply, write in the topic's thread.",
		"no_media":        "Files are not carried to the forum yet.",
		"keep_first":      "The first message of a topic that has replies is not deleted on the forum.",
	},
	"es": {
		"root":            "Foro",
		"via":             "%s, desde Matrix",
		"help":            "Órdenes: !mybb login <usuario> <contraseña> ; !mybb logout ; !mybb help. En una sala del foro: !topic <título> y el texto en la línea siguiente.",
		"private":         "Envíe esta orden solo en una conversación privada con el robot. Si contenía una contraseña, cámbiela.",
		"linked":          "Cuenta vinculada: sus mensajes aparecerán con su nombre del foro. Borre su mensaje de conexión si sigue visible.",
		"linked_personal": "Cuenta vinculada. Se está creando su espacio privado del foro: recibirá invitaciones.",
		"unsure":          "Resultado desconocido: compruebe en el foro antes de reenviar.",
		"merged":          "Este mensaje del foro reúne varios: modifíquelo o bórrelo en el foro.",
		"unlinked":        "Cuenta desvinculada.",
		"login_error":     "Conexión rechazada: %s",
		"refused":         "El foro no aceptó el mensaje: %s",
		"held":            "Su mensaje espera la aprobación de la moderación.",
		"expired":         "Su sesión en el foro ha caducado: el mensaje no se envió. Vuelva a conectarse.",
		"unchanged":       "El foro no se ha modificado: vincule de nuevo la cuenta que escribió este mensaje.",
		"not_redacted":    "No pude borrar su mensaje de conexión: bórrelo.",
		"no_encryption":   "Las conversaciones cifradas no se admiten: abra una sin cifrar.",
		"no_topic":        "Para abrir un tema: !topic <título> y el texto en la línea siguiente. Para responder, escriba en el hilo del tema.",
		"no_media":        "Los archivos todavía no se transmiten al foro.",
		"keep_first":      "El primer mensaje de un tema con respuestas no se borra en el foro.",
	},
}

// Printer translates into one language, Esperanto by default.
type Printer struct{ lang string }

func New(lang string) Printer {
	if _, ok := messages[lang]; !ok {
		lang = "eo"
	}
	return Printer{lang: lang}
}

func (p Printer) T(key string, args ...any) string {
	return fmt.Sprintf(messages[p.lang][key], args...)
}
