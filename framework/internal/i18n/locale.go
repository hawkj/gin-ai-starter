package i18n

import (
	"strings"

	"golang.org/x/text/language"
)

// ContextLocaleKey is the gin.Context key for the resolved locale tag ("en" | "zh").
const ContextLocaleKey = "i18n_locale"

var localeMatcher = language.NewMatcher([]language.Tag{
	language.English,
	language.Chinese,
})

// NormalizeLocale returns "en" or "zh" for supported tags; unknown inputs become "en".
func NormalizeLocale(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "zh", "zh-cn", "zh-hans", "zh_cn":
		return "zh"
	case "en", "en-us", "en_us":
		return "en"
	default:
		if strings.HasPrefix(s, "zh") {
			return "zh"
		}
		return "en"
	}
}

// ResolveLocale picks a locale from optional query override (?lang=zh), Accept-Language, then defaultLocale.
func ResolveLocale(acceptLanguage, queryLang, defaultLocale string) string {
	if q := strings.TrimSpace(queryLang); q != "" {
		return NormalizeLocale(q)
	}
	tags, _, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil || len(tags) == 0 {
		return NormalizeLocale(defaultLocale)
	}
	tag, _, _ := localeMatcher.Match(tags...)
	base, _ := tag.Base()
	if base.String() == "zh" {
		return "zh"
	}
	return "en"
}
