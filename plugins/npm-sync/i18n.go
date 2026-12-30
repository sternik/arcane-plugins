package main

import (
	"strings"
	"sync/atomic"
)

// activeLang is set by the plugin page ("pl" or "en") so backend messages
// follow Arcane's interface language. Unset API calls default to English.
var activeLang atomic.Value

func language() string {
	if value, ok := activeLang.Load().(string); ok && value != "" {
		return value
	}
	return "en"
}

func setLanguage(value string) {
	value = strings.ToLower(strings.TrimSpace(value))
	if strings.HasPrefix(value, "pl") {
		activeLang.Store("pl")
		return
	}
	if value != "" {
		activeLang.Store("en")
	}
}

// tr returns the English or Polish message for the current language.
func tr(english, polish string) string {
	if language() == "pl" {
		return polish
	}
	return english
}

func setLanguageParam(params map[string]any) {
	if value, ok := params["lang"].(string); ok && strings.TrimSpace(value) != "" {
		setLanguage(value)
	}
}
