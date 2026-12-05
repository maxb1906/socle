//go:build windows

package i18n

import windows "github.com/maxb1906/socle/v2/winlite"

var procGetUserDefaultUILanguage = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// systemLang lit la langue de l'interface utilisateur Windows (LANGID).
func systemLang() string {
	r, _, _ := procGetUserDefaultUILanguage.Call()
	switch r & 0x3ff { // langue primaire
	case 0x0c:
		return "fr"
	case 0x13:
		return "nl"
	case 0x09:
		return "en"
	case 0x07:
		return "de"
	}
	return ""
}
