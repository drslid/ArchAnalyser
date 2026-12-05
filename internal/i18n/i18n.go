// Package i18n holds the server-side texts (e-mails) in the supported languages.
package i18n

import "strings"

// Languages supported by the interface, the reports and the e-mails.
var Languages = []string{"en", "fr", "it", "de", "es", "ar", "ru", "pt", "zh"}

// Supported reports whether a language code is supported.
func Supported(lang string) bool {
	for _, l := range Languages {
		if l == lang {
			return true
		}
	}
	return false
}

// Pick returns a supported language, falling back to English.
func Pick(langs ...string) string {
	for _, l := range langs {
		l = strings.ToLower(strings.TrimSpace(l))
		if len(l) > 2 {
			l = l[:2]
		}
		if Supported(l) {
			return l
		}
	}
	return "en"
}

var texts = map[string]map[string]string{
	"en": {
		"invite.subject": "You are invited to ArchAnalyser",
		"invite.body":    "{inviter} invited you to ArchAnalyser. Choose your password with this link (valid {hours} hours):",
		"reset.subject":  "Reset your ArchAnalyser password",
		"reset.body":     "A password reset was requested for your account. If it was you, use this link (valid {hours} hours). Otherwise, ignore this e-mail.",
		"done.subject":   "Scan finished: {project}",
		"done.body":      "The scan of {project} is finished: {resources} resources, {flows} flows, {findings} findings.",
		"failed.subject": "Scan failed: {project}",
		"failed.body":    "The scan of {project} failed: {error}",
		"test.subject":   "ArchAnalyser test e-mail",
		"test.body":      "E-mail delivery works.",
		"open":           "Open ArchAnalyser",
		"footer":         "Sent by ArchAnalyser. You can change your notifications in your profile.",
	},
	"fr": {
		"invite.subject": "Invitation à ArchAnalyser",
		"invite.body":    "{inviter} vous invite sur ArchAnalyser. Choisissez votre mot de passe avec ce lien (valable {hours} heures) :",
		"reset.subject":  "Réinitialisation de votre mot de passe ArchAnalyser",
		"reset.body":     "Une réinitialisation du mot de passe a été demandée pour votre compte. Si c'est vous, utilisez ce lien (valable {hours} heures). Sinon, ignorez cet e-mail.",
		"done.subject":   "Scan terminé : {project}",
		"done.body":      "Le scan de {project} est terminé : {resources} ressources, {flows} flux, {findings} constats.",
		"failed.subject": "Échec du scan : {project}",
		"failed.body":    "Le scan de {project} a échoué : {error}",
		"test.subject":   "E-mail de test ArchAnalyser",
		"test.body":      "L'envoi d'e-mails fonctionne.",
		"open":           "Ouvrir ArchAnalyser",
		"footer":         "Envoyé par ArchAnalyser. Vous pouvez modifier vos notifications dans votre profil.",
	},
	"it": {
		"invite.subject": "Invito a ArchAnalyser",
		"invite.body":    "{inviter} ti ha invitato su ArchAnalyser. Scegli la tua password con questo link (valido {hours} ore):",
		"reset.subject":  "Reimposta la password di ArchAnalyser",
		"reset.body":     "È stato richiesto il ripristino della password del tuo account. Se sei stato tu, usa questo link (valido {hours} ore). Altrimenti ignora questa e-mail.",
		"done.subject":   "Scansione completata: {project}",
		"done.body":      "La scansione di {project} è completata: {resources} risorse, {flows} flussi, {findings} rilievi.",
		"failed.subject": "Scansione non riuscita: {project}",
		"failed.body":    "La scansione di {project} non è riuscita: {error}",
		"test.subject":   "E-mail di prova ArchAnalyser",
		"test.body":      "L'invio delle e-mail funziona.",
		"open":           "Apri ArchAnalyser",
		"footer":         "Inviato da ArchAnalyser. Puoi modificare le notifiche nel tuo profilo.",
	},
	"de": {
		"invite.subject": "Einladung zu ArchAnalyser",
		"invite.body":    "{inviter} hat Sie zu ArchAnalyser eingeladen. Wählen Sie Ihr Passwort über diesen Link (gültig {hours} Stunden):",
		"reset.subject":  "ArchAnalyser-Passwort zurücksetzen",
		"reset.body":     "Für Ihr Konto wurde das Zurücksetzen des Passworts angefordert. Wenn Sie das waren, verwenden Sie diesen Link (gültig {hours} Stunden). Andernfalls ignorieren Sie diese E-Mail.",
		"done.subject":   "Scan abgeschlossen: {project}",
		"done.body":      "Der Scan von {project} ist abgeschlossen: {resources} Ressourcen, {flows} Flüsse, {findings} Befunde.",
		"failed.subject": "Scan fehlgeschlagen: {project}",
		"failed.body":    "Der Scan von {project} ist fehlgeschlagen: {error}",
		"test.subject":   "ArchAnalyser-Test-E-Mail",
		"test.body":      "Der E-Mail-Versand funktioniert.",
		"open":           "ArchAnalyser öffnen",
		"footer":         "Gesendet von ArchAnalyser. Benachrichtigungen können Sie in Ihrem Profil ändern.",
	},
	"es": {
		"invite.subject": "Invitación a ArchAnalyser",
		"invite.body":    "{inviter} te ha invitado a ArchAnalyser. Elige tu contraseña con este enlace (válido {hours} horas):",
		"reset.subject":  "Restablece tu contraseña de ArchAnalyser",
		"reset.body":     "Se ha solicitado restablecer la contraseña de tu cuenta. Si fuiste tú, usa este enlace (válido {hours} horas). Si no, ignora este correo.",
		"done.subject":   "Análisis terminado: {project}",
		"done.body":      "El análisis de {project} ha terminado: {resources} recursos, {flows} flujos, {findings} hallazgos.",
		"failed.subject": "Error en el análisis: {project}",
		"failed.body":    "El análisis de {project} ha fallado: {error}",
		"test.subject":   "Correo de prueba de ArchAnalyser",
		"test.body":      "El envío de correos funciona.",
		"open":           "Abrir ArchAnalyser",
		"footer":         "Enviado por ArchAnalyser. Puedes cambiar tus notificaciones en tu perfil.",
	},
	"ar": {
		"invite.subject": "دعوة إلى ArchAnalyser",
		"invite.body":    "دعاك {inviter} إلى ArchAnalyser. اختر كلمة المرور عبر هذا الرابط (صالح لمدة {hours} ساعة):",
		"reset.subject":  "إعادة تعيين كلمة مرور ArchAnalyser",
		"reset.body":     "طُلبت إعادة تعيين كلمة مرور حسابك. إذا كنت أنت، فاستخدم هذا الرابط (صالح لمدة {hours} ساعة). وإلا فتجاهل هذه الرسالة.",
		"done.subject":   "اكتمل الفحص: {project}",
		"done.body":      "اكتمل فحص {project}: {resources} موردًا، {flows} تدفقًا، {findings} ملاحظة.",
		"failed.subject": "فشل الفحص: {project}",
		"failed.body":    "فشل فحص {project}: {error}",
		"test.subject":   "رسالة اختبار من ArchAnalyser",
		"test.body":      "إرسال البريد الإلكتروني يعمل.",
		"open":           "فتح ArchAnalyser",
		"footer":         "أُرسلت بواسطة ArchAnalyser. يمكنك تغيير الإشعارات من ملفك الشخصي.",
	},
	"ru": {
		"invite.subject": "Приглашение в ArchAnalyser",
		"invite.body":    "{inviter} приглашает вас в ArchAnalyser. Задайте пароль по этой ссылке (действует {hours} ч):",
		"reset.subject":  "Сброс пароля ArchAnalyser",
		"reset.body":     "Для вашей учётной записи запрошен сброс пароля. Если это были вы, перейдите по ссылке (действует {hours} ч). Иначе просто проигнорируйте это письмо.",
		"done.subject":   "Сканирование завершено: {project}",
		"done.body":      "Сканирование {project} завершено: ресурсов {resources}, потоков {flows}, замечаний {findings}.",
		"failed.subject": "Ошибка сканирования: {project}",
		"failed.body":    "Сканирование {project} завершилось ошибкой: {error}",
		"test.subject":   "Тестовое письмо ArchAnalyser",
		"test.body":      "Отправка почты работает.",
		"open":           "Открыть ArchAnalyser",
		"footer":         "Отправлено ArchAnalyser. Уведомления можно изменить в профиле.",
	},
	"pt": {
		"invite.subject": "Convite para o ArchAnalyser",
		"invite.body":    "{inviter} convidou-o para o ArchAnalyser. Escolha a sua palavra-passe com este link (válido {hours} horas):",
		"reset.subject":  "Redefinir a palavra-passe do ArchAnalyser",
		"reset.body":     "Foi pedida a redefinição da palavra-passe da sua conta. Se foi você, use este link (válido {hours} horas). Caso contrário, ignore este e-mail.",
		"done.subject":   "Análise concluída: {project}",
		"done.body":      "A análise de {project} foi concluída: {resources} recursos, {flows} fluxos, {findings} constatações.",
		"failed.subject": "Falha na análise: {project}",
		"failed.body":    "A análise de {project} falhou: {error}",
		"test.subject":   "E-mail de teste do ArchAnalyser",
		"test.body":      "O envio de e-mails funciona.",
		"open":           "Abrir o ArchAnalyser",
		"footer":         "Enviado pelo ArchAnalyser. Pode alterar as notificações no seu perfil.",
	},
	"zh": {
		"invite.subject": "邀请您加入 ArchAnalyser",
		"invite.body":    "{inviter} 邀请您加入 ArchAnalyser。请通过此链接设置密码（{hours} 小时内有效）：",
		"reset.subject":  "重置 ArchAnalyser 密码",
		"reset.body":     "有人请求重置您账户的密码。如果是您本人，请使用此链接（{hours} 小时内有效）。否则请忽略此邮件。",
		"done.subject":   "扫描完成：{project}",
		"done.body":      "{project} 的扫描已完成：{resources} 个资源，{flows} 条流，{findings} 项发现。",
		"failed.subject": "扫描失败：{project}",
		"failed.body":    "{project} 的扫描失败：{error}",
		"test.subject":   "ArchAnalyser 测试邮件",
		"test.body":      "邮件发送正常。",
		"open":           "打开 ArchAnalyser",
		"footer":         "由 ArchAnalyser 发送。您可以在个人资料中更改通知设置。",
	},
}

// T returns a text with {placeholders} replaced.
func T(lang, key string, vars ...string) string {
	s, ok := texts[Pick(lang)][key]
	if !ok {
		s = texts["en"][key]
	}
	for i := 0; i+1 < len(vars); i += 2 {
		s = strings.ReplaceAll(s, "{"+vars[i]+"}", vars[i+1])
	}
	return s
}

// RTL reports whether a language is written right to left.
func RTL(lang string) bool { return lang == "ar" }
