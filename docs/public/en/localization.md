---
title: Localization
description: Ship an app's text in locales files and show it with t, in the language the user reads, falling back through CLDR parents to English.
group: Building apps
order: 28
---

`nsgo/i18n` shows an app's text in the language it runs in. The text lives in `locales/` files beside the entry, in [rust-i18n](https://github.com/longbridge/rust-i18n)'s format, and the app embeds them.

## Write the text

One file per language, named as the language is: `locales/en.yml`, `locales/zh-Hant.yaml` or `locales/fr.json`. A nested key is joined with dots, and `%{name}` is filled with an argument:

```yaml
# locales/en.yml
hello: Hello
greet: Hello, %{name}!
menu:
  file: File
```

```json
{ "hello": "Bonjour", "greet": "Bonjour, %{name} !" }
```

Embed the folder with the sources:

```go
//go:embed *.tsx nsgo.yaml locales
var src embed.FS

var Root = compiler.App(src, "App.tsx")
```

## Show it

```tsx
import { mount, Text } from "nsgo";
import { availableLocales, language, setLocale, t } from "nsgo/i18n";

mount(() => (
  <Text>
    {t("hello")} {t("menu.file")} {t("greet", { name: "Jason" })}
  </Text>
));
```

- `t(key, options?)` is the text of `key` in the language the app shows. `options` fills the message's `%{name}`s, and `options.locale` asks for another language.
- `setLocale(tag)` shows the app in a BCP 47 tag whatever the user's language, and `setLocale(null)` follows the user's again. `locale()` of `nsgo` is the locale, and `language()` is the language of the text that suits it best.
- `availableLocales()` lists the languages, sorted.
- `addTranslations({ fr: { hello: "Salut" } })` adds text at run time.

Reading `t`, `language()` or `availableLocales()` inside a render or an effect follows changes: `setLocale` and `addTranslations` re-render what shows them.

## Fallbacks

This is the one place the fallbacks are written: the other pages and the types point here.

A key a language lacks comes from the language's parents as CLDR has them, then from English: `zh-Hant-TW` asks `zh-Hant` and then `en`, `zh-CN` asks `zh-Hans`, `zh` and then `en`, and `en-AU` asks `en-001` and then `en`. Where no language has the key, the text is `<locale>.<key>`, so a missing translation shows as `fr.hello`, and an app without any text shows `en.hello`. There is no warning.

The app shows the language of its files that suits the locale best: `zh-TW` shows `zh-Hant`, `de-CH` shows `de`, and a locale no file matches shows English, or the app's first language when it has no English.

## Text from Go

Where `compiler.App` does not read the `locales/` files, `tsx.WithTranslations(app, catalogs)` gives the program its text: `catalogs` is `map[string]map[string]string`, keys and their text by language.
