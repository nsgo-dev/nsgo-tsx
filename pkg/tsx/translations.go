package tsx

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
)

// An app's text, as rust-i18n's catalogs have it: keys and their text by
// language ({"en": {"hello": "Hello"}}), from its locales/ files or from Go
// (tsx.WithTranslations). t shows it in the language the app shows
// (runtime.shown), which setLocale and addTranslations change.

// Translations is an app's text: keys and their text by language.
type Translations map[string]map[string]string

// languages returns the languages, sorted, empty for an app without text.
func languages(t Translations) []string {
	langs := slices.Sorted(maps.Keys(t))
	if langs == nil { // an empty list for JS, not null
		langs = []string{}
	}
	return langs
}

// translate returns the text of key in locale, whose %{name}s args fill in.
// Where no language has the key, it is "<locale>.<key>", as rust-i18n shows
// it (docs/public/en/localization.md#fallbacks).
func translate(t Translations, locale, key string, args map[string]string) string {
	for _, lang := range fallbacks(locale) {
		if text, ok := t[lang][key]; ok {
			return fill(text, args)
		}
	}
	return locale + "." + key
}

// fallbacks returns locale, then each of its CLDR parents (i18n.Parent), then
// English.
func fallbacks(locale string) []string {
	locale = strings.ReplaceAll(locale, "_", "-")
	tags := []string{}
	for tag := locale; tag != ""; tag = i18n.Parent(tag) {
		tags = append(tags, tag)
	}
	if !slices.Contains(tags, "en") {
		tags = append(tags, "en")
	}
	return tags
}

// marker is a %{name} in an app's text.
var marker = regexp.MustCompile(`%\{([^}]*)\}`)

// fill returns text with each %{name} as args has it, and a marker without an
// argument as it is written.
func fill(text string, args map[string]string) string {
	if len(args) == 0 {
		return text
	}
	return marker.ReplaceAllStringFunc(text, func(m string) string {
		if v, ok := args[m[2:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// catalogsKey holds the app's text, which WithTranslations gives.
var catalogsKey = core.NewKey[Translations]("tsx.catalogs", nil)

// WithTranslations returns app, its text the catalogs by language: what t
// shows, what setLocale changes, and of which its language shows the one that
// suits the locale best. compiler.App passes the app's locales/ files. Call it
// as the program initializes, as NSGo sets the language its own text shows.
func WithTranslations(app func(cx *core.Scope) core.Node, catalogs Translations) func(cx *core.Scope) core.Node {
	setCatalog(catalogs)
	return func(cx *core.Scope) core.Node {
		if len(catalogs) > 0 {
			catalogsKey.Provide(cx, catalogs)
		}
		return app(cx)
	}
}

// setCatalog makes the language the app shows the one of catalogs' languages
// that suits its locale best, as NSGo's own text follows (i18n.SetApp).
func setCatalog(catalogs Translations) {
	if c := catalogOf(catalogs); c != nil {
		i18n.SetApp(c)
	}
}

// catalogOf returns the languages of t, as NSGo matches a locale to them: its
// source English where it has it, else its first.
func catalogOf(t Translations) *i18n.Catalog {
	langs := languages(t)
	if len(langs) == 0 {
		return nil
	}
	source := "en"
	if !slices.Contains(langs, source) {
		source = langs[0]
	}
	others := slices.DeleteFunc(langs, func(lang string) bool { return lang == source })
	return i18n.NewCatalog(source, others...)
}

// translationExports are the text's exports, as NSH's nsh/i18n has them.
func translationExports() []export {
	return []export{
		fn("t", func(r *runtime, call js.FunctionCall) js.Value {
			locale, args := tOptions(arg(call, 1))
			if locale == "" {
				locale = r.shown()
			}
			return r.vm.ToValue(translate(r.translations(), locale, stringOf(arg(call, 0)), args))
		}),
		fn("setLocale", func(r *runtime, call js.FunctionCall) js.Value {
			locale := ""
			if v := arg(call, 0); defined(v) {
				locale = v.String()
			}
			r.cx.SetLocale(locale)
			return js.Undefined()
		}),
		fn("availableLocales", func(r *runtime, _ js.FunctionCall) js.Value {
			return r.vm.ToValue(languages(r.translations()))
		}),
		fn("addTranslations", func(r *runtime, call js.FunctionCall) js.Value {
			next := maps.Clone(r.translations())
			if next == nil {
				next = Translations{}
			}
			for lang, texts := range catalogsOf(arg(call, 0)) {
				merged := map[string]string{}
				maps.Copy(merged, next[lang])
				maps.Copy(merged, texts)
				next[lang] = merged
			}
			r.text.Set(next)
			r.catalog = catalogOf(next)
			return js.Undefined()
		}),
		fn("language", func(r *runtime, _ js.FunctionCall) js.Value {
			return r.vm.ToValue(r.shown())
		}),
	}
}

// translations is the app's text, read so that what reads it follows
// addTranslations.
func (r *runtime) translations() Translations { return r.text.Get() }

// shown is the language the app shows: of its text's languages, the one that
// suits its locale best, else NSGo's (i18n.Language, English without one). The
// catalog is the app's own, and reads the locale, so setLocale and
// addTranslations change the language, which i18n.Language's memo does not.
func (r *runtime) shown() string {
	if r.catalog != nil {
		return r.catalog.Match(r.cx.Env().Locale())
	}
	return i18n.Language(r.cx)
}

// tOptions reads t's options: its locale, and the text of each other key.
func tOptions(v js.Value) (string, map[string]string) {
	texts := textsOf(v)
	locale := texts["locale"]
	delete(texts, "locale")
	return locale, texts
}

// catalogsOf reads translations from JS: keys and their text by language.
func catalogsOf(v js.Value) Translations {
	o, ok := v.(*js.Object)
	if !ok {
		return nil
	}
	catalogs := Translations{}
	for _, lang := range o.Keys() {
		catalogs[lang] = textsOf(o.Get(lang))
	}
	return catalogs
}

// textsOf reads a JS object's keys as their text.
func textsOf(v js.Value) map[string]string {
	o, ok := v.(*js.Object)
	if !ok {
		return nil
	}
	texts := map[string]string{}
	for _, name := range o.Keys() {
		if value := o.Get(name); defined(value) {
			texts[name] = value.String()
		}
	}
	return texts
}
