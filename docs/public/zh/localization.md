---
title: 本地化
description: 用 locales 文件保存应用文案，通过 t 按用户语言显示，缺失的文案按 CLDR 父语言回退，最后回退到英语。
group: 编写应用
order: 28
---

`nsgo/i18n` 按应用运行时的语言显示文案。文案放在入口文件旁的 `locales/` 目录中，格式与 [rust-i18n](https://github.com/longbridge/rust-i18n) 一致，并由应用内嵌。

## 编写文案

每种语言一个文件，文件名即语言名：`locales/en.yml`、`locales/zh-Hant.yaml` 或 `locales/fr.json`。嵌套的键用点连接，`%{name}` 由参数填充：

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

将目录与源码一起内嵌：

```go
//go:embed *.tsx nsgo.yaml locales
var src embed.FS

var Root = compiler.App(src, "App.tsx")
```

## 显示文案

```tsx
import { mount, Text } from "nsgo";
import { availableLocales, language, setLocale, t } from "nsgo/i18n";

mount(() => (
  <Text>
    {t("hello")} {t("menu.file")} {t("greet", { name: "Jason" })}
  </Text>
));
```

- `t(key, options?)` 返回 `key` 在应用当前语言下的文案。`options` 填充消息中的 `%{name}`，`options.locale` 指定另一种语言。
- `setLocale(tag)` 让应用以某个 BCP 47 标签运行，忽略用户语言；`setLocale(null)` 重新跟随用户语言。`nsgo` 的 `locale()` 是区域设置，`language()` 是最匹配该区域设置的文案语言。
- `availableLocales()` 返回排序后的语言列表。
- `addTranslations({ fr: { hello: "Salut" } })` 在运行时追加文案。

在渲染或副作用中读取 `t`、`language()` 或 `availableLocales()` 会跟随变化：`setLocale` 与 `addTranslations` 会重新渲染读取它们的视图。

## 回退规则

回退规则只在这里说明，其他页面与类型声明都指向这里。

某个语言缺少的键，先取 CLDR 定义的其父语言，再取英文：`zh-Hant-TW` 依次询问 `zh-Hant` 与 `en`，`zh-CN` 依次询问 `zh-Hans`、`zh` 与 `en`，`en-AU` 依次询问 `en-001` 与 `en`。所有语言都没有该键时，文案为 `<locale>.<key>`，因此缺失的翻译显示为 `fr.hello`，完全没有文案的应用显示 `en.hello`，且不会有警告。

应用显示其文件中与该区域设置最匹配的语言：`zh-TW` 显示 `zh-Hant`，`de-CH` 显示 `de`；没有文件匹配时显示英文，应用没有英文时显示它的第一种语言。

## 来自 Go 的文案

`compiler.App` 不读取 `locales/` 文件时，由 `tsx.WithTranslations(app, catalogs)` 提供文案：`catalogs` 是 `map[string]map[string]string`，即按键与语言组织的文案。
