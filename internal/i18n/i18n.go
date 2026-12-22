// Package i18n translates the texts the backend shows in the UI. English is
// the base language and is written in the code; a translation is looked up
// by that English text, so a missing one simply stays English.
package i18n

import (
	"fmt"
	"sync/atomic"
)

var translations = map[string]map[string]string{"nl": dutch}

var current atomic.Value // string: language code

// SetLanguage selects the language; unknown codes mean English.
func SetLanguage(lang string) { current.Store(lang) }

// Text translates a fixed text.
func Text(english string) string {
	lang, _ := current.Load().(string)
	if s, ok := translations[lang][english]; ok {
		return s
	}
	return english
}

// T translates a format string and fills it in.
func T(english string, args ...any) string {
	return fmt.Sprintf(Text(english), args...)
}

// Errorf is fmt.Errorf with a translated format.
func Errorf(english string, args ...any) error {
	return fmt.Errorf(Text(english), args...)
}
