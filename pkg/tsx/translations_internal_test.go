package tsx

import (
	"slices"
	"testing"
)

// catalogs is an app's text in three languages.
var catalogs = Translations{
	"en":      {"hello": "Hello", "greet": "Hello, %{name}!", "only.en": "English"},
	"zh":      {"hello": "你好"},
	"zh-Hant": {"hello": "妳好"},
}

// TestKeysFallBackAsRustI18nDoes checks that a key a language lacks comes from
// its CLDR parents, then from English, and that a key no language has shows as
// <locale>.<key>.
func TestKeysFallBackAsRustI18nDoes(t *testing.T) {
	for _, c := range []struct{ locale, key, want string }{
		{"zh-Hant-TW", "hello", "妳好"},
		{"zh-CN", "hello", "你好"},
		{"zh-CN", "only.en", "English"},
		{"fr", "missing", "fr.missing"},
	} {
		if got := translate(catalogs, c.locale, c.key, nil); got != c.want {
			t.Errorf("%s.%s is %q, want %q", c.locale, c.key, got, c.want)
		}
	}
	if langs := languages(catalogs); !slices.Equal(langs, []string{"en", "zh", "zh-Hant"}) {
		t.Errorf("the languages are %v", langs)
	}
}

// TestFallbacksAreTheCldrParents checks the chain of a locale: itself, each of
// its parents, then English.
func TestFallbacksAreTheCldrParents(t *testing.T) {
	for _, c := range []struct {
		locale string
		want   []string
	}{
		{"zh-Hant-TW", []string{"zh-Hant-TW", "zh-Hant", "en"}},
		{"zh-CN", []string{"zh-CN", "zh-Hans", "zh", "en"}},
		{"en-AU", []string{"en-AU", "en-001", "en"}},
		{"pt_AO", []string{"pt-AO", "pt-PT", "pt", "en"}},
		{"en", []string{"en"}},
	} {
		if got := fallbacks(c.locale); !slices.Equal(got, c.want) {
			t.Errorf("the fallbacks of %s are %v, want %v", c.locale, got, c.want)
		}
	}
}

// TestArgumentsFillTheirPatterns checks that %{name} takes an argument, and a
// marker without one stays as it is written.
func TestArgumentsFillTheirPatterns(t *testing.T) {
	args := map[string]string{"name": "Jason"}
	if got := translate(catalogs, "en", "greet", args); got != "Hello, Jason!" {
		t.Errorf("greet is %q", got)
	}
	if got := translate(catalogs, "en", "hi", args); got != "en.hi" {
		t.Errorf("a missing key is %q", got)
	}
	text := Translations{"en": {"both": "%{unknown} %{name} %{unfinished"}}
	if got := translate(text, "en", "both", args); got != "%{unknown} Jason %{unfinished" {
		t.Errorf("the markers are %q", got)
	}
}

// TestCatalogOfAnAppWithoutEnglish checks that an app whose files have no
// English shows its first language where no other suits the locale.
func TestCatalogOfAnAppWithoutEnglish(t *testing.T) {
	c := catalogOf(Translations{"fr": {"hello": "Bonjour"}, "de": {"hello": "Hallo"}, "de-CH": {"hello": "Grüezi"}})
	if got := c.Source(); got != "de" {
		t.Errorf("the source is %q, want de", got)
	}
	if got := c.Match("de-CH"); got != "de-CH" {
		t.Errorf("de-CH shows %q", got)
	}
	if got := c.Match("de-AT"); got != "de" {
		t.Errorf("de-AT shows %q", got)
	}
	if got := c.Match("it"); got != "de" {
		t.Errorf("a locale no file matches shows %q, want de", got)
	}
	if catalogOf(nil) != nil {
		t.Error("an app without text has no catalog")
	}
}
