// An app's text, as rust-i18n's catalogs have it: the `locales/` files the app
// ships, or the catalogs Go gives (`tsx.WithTranslations`). Keys are flat, a nested key joined with
// dots (`messages.hello`).

/** What `t` takes: the language to show a key in, and the text of its `%{name}`s. */
export interface TranslateOptions {
  /** A BCP 47 tag to show the key in, whatever the user's language. */
  locale?: string;
  /** The text of each `%{name}` in the message. */
  [name: string]: unknown;
}

/**
 * The text of `key` in the language the app shows, `options` filling its
 * `%{name}`s. A key that language lacks comes from its CLDR parents, then from
 * English; where none has it, the text is `<locale>.<key>`. The localization
 * guide has the chain. Reading it follows the language and the translations,
 * so what shows it changes with `setLocale` and `addTranslations`.
 */
export declare function t(key: string, options?: TranslateOptions): string;

/**
 * Shows the app in `locale`, a BCP 47 tag, whatever the user's language:
 * `locale()` and `t` follow it, and `null` follows the user's again. The app
 * keeps the choice for later launches itself, as in its storage.
 */
export declare function setLocale(locale: string | null): void;

/** The languages the app has text in, sorted. Reading it follows the translations. */
export declare function availableLocales(): string[];

/**
 * Adds `translations`, keys and their text by language, at run time: the keys
 * of a language it has overwrite those and leave the rest, and new languages
 * are added. What reads `t` or `availableLocales` changes in place.
 */
export declare function addTranslations(translations: Record<string, Record<string, string>>): void;

/**
 * The language the app shows: of the app's languages, the one that suits
 * `locale()` best, as `locale()` is the locale itself.
 */
export declare function language(): string;
