package i18n

import "testing"

func TestResolveLocale_queryOverridesAccept(t *testing.T) {
	got := ResolveLocale("en-US,en;q=0.9", "zh", "en")
	if got != "zh" {
		t.Fatalf("got %q want zh", got)
	}
}

func TestResolveLocale_acceptChinese(t *testing.T) {
	got := ResolveLocale("zh-CN,zh;q=0.9,en;q=0.8", "", "en")
	if got != "zh" {
		t.Fatalf("got %q want zh", got)
	}
}

func TestResolveLocale_default(t *testing.T) {
	got := ResolveLocale("", "", "zh")
	if got != "zh" {
		t.Fatalf("got %q want zh", got)
	}
}
