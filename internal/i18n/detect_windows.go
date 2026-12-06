//go:build windows

package i18n

import (
	"strings"

	"golang.org/x/sys/windows"
)

// Detect uses the Windows UI language list first: Chinese Windows normally
// has no LC_ALL / LANG, so the POSIX-only detection always picked English.
func Detect() string {
	if langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil {
		for _, l := range langs {
			s := strings.ToLower(l)
			if strings.HasPrefix(s, "zh") {
				return ZhCN
			}
			if strings.HasPrefix(s, "en") {
				return En
			}
		}
	}
	return detectEnv()
}
