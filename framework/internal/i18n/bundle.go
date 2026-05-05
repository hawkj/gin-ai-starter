package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed locales/*.json
var localeFS embed.FS

// Bundle holds loaded messages per locale (e.g. en, zh).
type Bundle struct {
	byLocale map[string]map[string]string
}

// Load reads embedded locale/*.json files. Each file must be a flat JSON object of key → message.
func Load() (*Bundle, error) {
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		return nil, fmt.Errorf("i18n read locales: %w", err)
	}
	out := make(map[string]map[string]string)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		loc := strings.TrimSuffix(e.Name(), ".json")
		if loc == "" {
			continue
		}
		raw, err := localeFS.ReadFile("locales/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("i18n read %s: %w", e.Name(), err)
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("i18n parse %s: %w", e.Name(), err)
		}
		out[strings.ToLower(loc)] = m
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("i18n: no locale files loaded")
	}
	return &Bundle{byLocale: out}, nil
}

// Lookup returns the message for key in locale, falling back to English, then to key.
func (b *Bundle) Lookup(locale, key string) string {
	if b == nil {
		return key
	}
	loc := NormalizeLocale(locale)
	if msg, ok := b.byLocale[loc][key]; ok && msg != "" {
		return msg
	}
	if loc != "en" {
		if msg, ok := b.byLocale["en"][key]; ok && msg != "" {
			return msg
		}
	}
	return key
}
