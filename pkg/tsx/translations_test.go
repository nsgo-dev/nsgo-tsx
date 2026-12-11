package tsx_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// text is an app's text in three languages.
var text = tsx.Translations{
	"en":      {"hello": "Hello", "greet": "Hello, %{name}!", "only.en": "English"},
	"zh":      {"hello": "你好"},
	"zh-Hant": {"hello": "妳好"},
}

// withText starts an app of source whose text is the catalogs by language.
func withText(t *testing.T, source string, catalogs tsx.Translations, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	t.Cleanup(func() { i18n.SetApp(nil) })
	fsys := fstest.MapFS{"App.tsx": {Data: []byte(source)}}
	return nsgotest.Start(t, tsx.WithTranslations(compiler.App(fsys, "App.tsx"), catalogs), opts...)
}

// TestTranslationsFollowTheLanguage checks that the app shows a key in the
// language of its text that suits its locale, and that setLocale and
// addTranslations change what it shows.
func TestTranslationsFollowTheLanguage(t *testing.T) {
	app := withText(t, `import { mount, Text, View } from "nsgo";
import { addTranslations, availableLocales, language, setLocale, t } from "nsgo/i18n";
function shown() {
	return [t("hello"), t("greet", { name: "Jason" }), t("only.en"), t("missing", { locale: "fr" }), language(), availableLocales().join(",")].join(" | ");
}
mount(() => <View>
	<Text testID="out">{shown()}</Text>
	<Text testID="en" onPress={() => setLocale("en")}>en</Text>
	<Text testID="more" onPress={() => addTranslations({ en: { hello: "Hi" }, fr: { hello: "Bonjour" } })}>more</Text>
</View>);`, text, nsgotest.Environment(core.Environment{Locale: "zh-Hant-TW"}))
	if got, want := app.Find("id:out").Text, "妳好 | Hello, Jason! | English | fr.missing | zh-Hant | en,zh,zh-Hant"; got != want {
		t.Fatalf("in zh-Hant-TW: %q, want %q", got, want)
	}
	app.Press("id:en")
	if got, want := app.Find("id:out").Text, "Hello | Hello, Jason! | English | fr.missing | en | en,zh,zh-Hant"; got != want {
		t.Errorf("after setLocale: %q, want %q", got, want)
	}
	app.Press("id:more")
	if got, want := app.Find("id:out").Text, "Hi | Hello, Jason! | English | fr.missing | en | en,fr,zh,zh-Hant"; got != want {
		t.Errorf("after addTranslations: %q, want %q", got, want)
	}
}

// TestAddTranslationsFollowsTheLanguage checks that language() follows the
// language addTranslations adds where it is the one the locale suits.
func TestAddTranslationsFollowsTheLanguage(t *testing.T) {
	app := withText(t, `import { mount, Text, View } from "nsgo";
import { addTranslations, language, t } from "nsgo/i18n";
mount(() => <View>
	<Text testID="out">{[language(), t("hello")].join(" | ")}</Text>
	<Text testID="de" onPress={() => addTranslations({ de: { hello: "Hallo" } })}>de</Text>
</View>);`, tsx.Translations{"en": {"hello": "Hello"}, "fr": {"hello": "Bonjour"}},
		nsgotest.Environment(core.Environment{Locale: "de-DE"}))
	if got, want := app.Find("id:out").Text, "en | Hello"; got != want {
		t.Fatalf("before addTranslations: %q, want %q", got, want)
	}
	app.Press("id:de")
	if got, want := app.Find("id:out").Text, "de | Hallo"; got != want {
		t.Errorf("after addTranslations: %q, want %q", got, want)
	}
}

// TestAnAppWithoutText checks that an app without catalogs shows a key as
// <language>.<key>, as rust-i18n does, and has no language to list.
func TestAnAppWithoutText(t *testing.T) {
	app := run(t, `import { mount, Text } from "nsgo";
import { availableLocales, language, t } from "nsgo/i18n";
mount(() => <Text testID="out">{[language(), t("hello"), availableLocales().join(",")].join(" | ")}</Text>);`)
	if got, want := app.Find("id:out").Text, "en | en.hello | "; got != want {
		t.Errorf("an app without text shows %q, want %q", got, want)
	}
}

// TestTheTextIsDeclared checks that nsgo/i18n's declaration ships with the
// types.
func TestTheTextIsDeclared(t *testing.T) {
	decl := tsx.Declarations()["types/nsgo/i18n.d.ts"]
	for _, want := range []string{"export declare function t(key: string, options?: TranslateOptions): string;", "export declare function setLocale(locale: string | null): void;", "export declare function language(): string;"} {
		if !strings.Contains(decl, want) {
			t.Errorf("nsgo/i18n's declaration lacks %q:\n%s", want, decl)
		}
	}
}
