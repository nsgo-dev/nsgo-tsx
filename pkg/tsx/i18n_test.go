package tsx_test

import (
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// files starts an app whose sources, locales/ files and all are in files.
func files(t *testing.T, files map[string]string, opts ...nsgotest.Option) *nsgotest.App {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return nsgotest.Start(t, compiler.App(fsys, "App.tsx"), opts...)
}

// TestTheAppTextIsItsLocalesFiles checks that nsgo/i18n reads the locales/
// files beside an app's entry, each file a language, and that t, setLocale and
// language follow the app's locale.
func TestTheAppTextIsItsLocalesFiles(t *testing.T) {
	app := files(t, map[string]string{
		"App.tsx": `import { mount, Text, View } from "nsgo";
import { language, setLocale, t } from "nsgo/i18n";
mount(() => <View>
	<Text testID="out">{[language(), t("hello"), t("menu.file"), t("greet", { name: "Jason" })].join(" | ")}</Text>
	<Text testID="fr" onPress={() => setLocale("fr")}>fr</Text>
	<Text testID="none" onPress={() => setLocale(null)}>none</Text>
</View>);`,
		"locales/en.yml":       "hello: Hello\ngreet: Hello, %{name}!\nmenu:\n  file: File\n",
		"locales/zh-Hant.yaml": "hello: 妳好\nmenu:\n  file: 檔案\n",
		"locales/fr.json":      `{"hello": "Bonjour"}`,
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hant-TW"}))
	if got, want := app.Find("id:out").Text, "zh-Hant | 妳好 | 檔案 | Hello, Jason!"; got != want {
		t.Fatalf("in zh-Hant-TW: %q, want %q", got, want)
	}
	app.Press("id:fr")
	if got, want := app.Find("id:out").Text, "fr | Bonjour | File | Hello, Jason!"; got != want {
		t.Errorf("after setLocale(fr): %q, want %q", got, want)
	}
	app.Press("id:none")
	if got, want := app.Find("id:out").Text, "zh-Hant | 妳好 | 檔案 | Hello, Jason!"; got != want {
		t.Errorf("after setLocale(null): %q, want %q", got, want)
	}
}
