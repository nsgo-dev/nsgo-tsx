package tsx

// The nsgo/i18n module, as NSH's nsh/i18n: t, setLocale, availableLocales,
// addTranslations and language, over the text compiler.App read from the app's
// locales/ files and WithTranslations gave it.

func init() { moduleTable["nsgo/i18n"] = translationExports() }
