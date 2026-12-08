# Compiling and the tool plugin

How TSX becomes a bundle, ahead of time or as an app starts, and how the `nsgo` tool builds, reloads, checks and tests it through the plugin `cmd/nsgo-tsx`.

## Compiling

`bundler` compiles with esbuild's Go API, so no Node is needed, and imports no runtime, so the TSX plugin that links it builds again only when `core` or the bundler changes:

- Each module goes through esbuild's transform: TypeScript stripped, syntax lowered to ES2020 and `import()` to `require`, JSX in its classic form (`__jsx(tag, props, ...children)`, with React's whitespace rules), as CommonJS, and `import.meta.url` its file's `file:` URL.
- `jsx.go`, a port of `jsx.rs`, reads that with moejs's parser (`syntax`) and writes each call as NSH's compiler does: host elements made in place (`element`, `prop`, `bindProp`, `append`, `insert`), components called with getters for what changes, `If` and `Each` as `cond` and `each`.

  Its source map is composed with esbuild's.
- Tags and refs resolve through the module's scopes (`scope.go`), TypeScript's `declare`d names among them, as Oxc's scopes resolve them for NSH.
- esbuild bundles the modules from an `fs.FS` into one script with its source map inline.

  A bare import is a module the runtime serves (NSGo's, or one an app registered) and stays a `require`; an app imports its own files by relative paths, a directory's (`".."`) its index, and JSON.
- An imported image is an `ImageAsset` (`{ url, size }`): its size in points read as it compiles (an `@2x` file at half its pixels), its bytes inlined as a `data:` URL the runtime keeps under the `url` it answers with, `asset:/` and its path, so it ships on every target, and images and `fetch` read it by that URL. Density variants beside it (`logo@2x.png`) add their `scales` and `variants`, `data:` URLs too, of which the core mounts the one for the screen's pixel ratio (`ImageSource.Variants`).

  An imported font is its family name, its bytes inlined and registered as its module runs, before the app mounts (`Scope.RegisterFont`). A WOFF or WOFF2 file is unpacked as it compiles (`internal/woff`, which only the bundler links), so no text engine meets one, though a font's bytes then ship uncompressed in the bundle; NSH unpacks them as it registers them, which would link Brotli into every app. WOFF2 collections are refused.
- The TSX plugin's settings in the `nsgo.yaml` beside the entry name the app's `theme` ([themes](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/themes.md#theme-files)), extend Tailwind's under `tailwind` ([themes](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/themes.md#tailwind)) and set the default `status_bar`; the bundle's first line hands them to the runtime (`nsgo:rt`'s `setup`). They are the plugin's, not `nsgo.yaml`'s top level, so NSGo knows nothing of TSX; the bundler finds the plugin by its name, `tsx`, as `nsgo` names plugins, and refuses the old top-level keys.

  The tool reads both from the app's directory; compiled as it starts, the app embeds them too.
- NSH's compiler tests are its tests (`jsx_test.go`), with its errors: lowercase tags, unknown tags with the import to write, text outside `<Text>`.

### Split bundles

`bundler.CompileSplit` (`split.go`, NSH's `split.rs`) makes each app module an `import()` names a chunk of its own, with the modules it imports that the entry's script does not, and the TSX plugin splits a web release so: its page loads a chunk's script as the import first runs, and every other package holds the whole app, `import()` resolving at once. The transform writes each `import()` as `_$load(spec, key)`, the same length, so the source map holds; a module's key is esbuild's name for it (`app:screen.tsx`).

The modules of the entry's script and the chunks are defined once in the VM by key (`__nsgo_split`), so a chunk shares the entry's modules and their state, and a chunk imports them from the VM rather than holding them again. `tsx.SplitApp` takes the function that loads a chunk's script, which `compiler.App` loads into the app's realm from its URL relative to the page (`compiler.BundledChunks`).

`compiler.App` runs the bundle the TSX plugin compiled ahead when the build has one ([tool](compiling.md#the-tool-plugin)), else compiles the embedded sources as it starts. The plugin's builds take the `nsgo_bundled` tag, under which the compiler's esbuild part is left out, so packages ship no compiler.

## Types and checking

`tsx.Declarations` gives the TypeScript declarations of the modules TSX imports: NSGo's own, written in `types/`, and every module registered, declared from the components' and functions' types as their faces read them, under NSH's names: a ref after its component (`EditorRef`), the types of a component's package after it where its registration gives `TypePrefix` (`EditorPosition`, `DiffHunk`), as `editor`'s, `diff`'s and `textview`'s do and a module of another's may, core's after `Core`, enums and named string types as unions and aliases.

A struct's numbers and structs are required and its other fields optional, but for the events and requests Go hands JS, whose fields are all there; `Required` and `Optional` mark the fields that differ. `assets.d.ts` declares asset imports, and `tokens.d.ts` the names `token` reads, from the app's theme. NSH's gallery checks against them with only the errors it has against NSH's own. `nsgo dev` and `nsgo check` write them to `.nsgo/types` with a `tsconfig.json` an app's extends, and `check` then runs TypeScript 7's checker, built from its Go sources with `go run` and cached ([tool](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/tool.md#checking)).

The web APIs' types are TypeScript's DOM library's.

## Developing

Under `nsgo dev` the TSX plugin compiles TSX ahead for hot updates (`bundler.CompileHot`), and a save that changes only the bundle's files has it compile again once they stop changing, reading again a file its writer still holds, as Windows refuses, and the tool sends the bundle's entry over `/_nsgo/events` and serves it at `/_nsgo/plugin/tsx/<entry>`, with no Go build, on every target. `compiler.App`, built with the dev client, follows the server and runs the new bundle in the same VM (`tsx.Hot`).

The hot transform and registry (`hot.go`) port NSH's (`tooling.md`, "Hot module replacement"), and `hot_test.go` ports `nsh-engine/tests/engine/hot.rs`:

- A hot bundle's modules go through a registry, which esbuild's module wrapper calls: a newer bundle runs again the modules whose code changed, and the importers of those that do not take their own updates, up to the entry. A module takes its own when all it exports are components.

  Importers keep a facade of a module's current exports.
- Top-level components, capitalized functions whose code has JSX, render through proxies that stay the same across updates, each a memo of its component's newest code.

  Its signature is its code and its module's code outside components, so an edit renders again the instances whose signature changed, and those of the modules run again because a module they import changed; their own state starts afresh, everything else keeps its.
- Top-level `context()` results keep their identity, taking the new default (`keepContext`), and top-level `const`s made by `signal()` or `createNavStack()` keep their value while their initializer's code is the same.

  A `mount` call made again with the same component and no props keeps what it mounted; from the first that differs, the module's earlier mounts are undone and made anew.
- A component that throws reports the error (`reportError`) and renders nothing until the fix; a failed compile shows over the running app.

## The tool plugin

TSX joins the `nsgo` tool as a plugin, `cmd/nsgo-tsx`, through NSGo's plugin contract (package `toolplugin`, [NSGo's tool](https://github.com/nsgo-dev/nsgo/blob/main/docs/architecture/tool.md#plugins)): an app's `go.mod` declares it as a tool beside `nsgo`, and its `nsgo.yaml` enables it under `plugins`, as the templates and examples do. NSGo's tool knows nothing of TSX. The plugin's name makes it the extension `nsgo tsx` too, whose commands sign packages ([commands](packages.md#commands)). It reads two settings, decoded strictly: `limits` and `capabilities`.

The plugin finds a package's TSX entries in its `compiler.App(src, "App.tsx")` calls, among the files `go list` gives a release's tags, compiles each with `bundler` from the app's directory, and adds the bundles to the package with a file calling `compiler.Bundled`, built with the `nsgo_bundled` tag, which leaves the compiler out; a test binary keeps the compiler for its own files.

A web release's bundles are split ([split bundles](#split-bundles)): the plugin names each chunk `chunks/<module>.<10 hex>.js` and gives the site the runtime's programs and each entry's bundle as the realm's scripts, so a Content-Security-Policy needs no `'unsafe-eval'`, and the file it adds gives `compiler.BundledChunks` their URLs. It refuses mini program and mini game builds of an app linking `tsx`, which their 2 MB package cannot hold and whose runtime runs no code it did not ship.

`nsgo dev` builds hot bundles ([developing](#developing)). An app with an entry has the plugin reload `.tsx`, `.ts`, `.jsx`, `.js`, `.mjs` and `.json` files: a change to them alone compiles the TSX again, with no Go build, and sends `tsx <entry>` over `/_nsgo/events`, whose bundle `/_nsgo/plugin/tsx/<entry>` serves; a failed compile shows as a failed build does. Without an entry those files stay Go build inputs. The plugin's `limits` setting runs the app sandboxed within the limits it gives and its `capabilities` setting, which it passes the compiler with `-X`.

After each dev build, and in `nsgo check`, an app with a `tsconfig.json` gets the declarations of the modules its TSX imports in `.nsgo/types`, with `.nsgo/tsconfig.json`, which its `tsconfig.json` extends. They come from the app's own program: the plugin builds its main package with a file, added through the overlay, whose `init` runs after the package's others, so after every `tsx.Register`, writes them and exits before `main`, checking with `go list` that the file is in the package first, so the app itself never runs.

A directory with `nsgo.yaml` but no Go, such as the TSX app a package holds, gets every module NSGo gives, from a main package in `.nsgo/typesmain` importing them all, since the host decides which its packages may import. `nsgo check` then runs TypeScript 7's checker (`tsgo`, a pinned `github.com/microsoft/typescript-go` that `go run` builds and caches) on the app's `tsconfig.json`.

`nsgo test` gets a test running the package's `*.test.tsx` files (`tsxtest.Run`), and given an entry with steps, `TestSteps` (`tsxtest.RunSteps`), along with a `TestMain` calling `nsgotest.Main` unless the package already declares one; a TSX-only directory with no Go files uses `package main` and imports every module NSGo gives, as `check` does; a target's test binary carries the app's TSX, data and assets, since it runs where its sources are not.

## Templates

This module holds the TSX templates, `template/tsx`, `template/mixed`, `template/notes`, `template/server-todolist` and `template/plugin`, which `nsgo init -template github.com/nsgo-dev/nsgo-tsx#<name>` downloads and renders as NSGo's tool renders any module's template: a main package embedding the sources, `App.tsx`, `app.test.tsx`, `tsconfig.json` and an `nsgo.yaml` enabling the TSX plugin, whose tool `nsgo init` then adds to `go.mod`; `mixed`'s `App.tsx` imports a Go component, function and class `native.go` registers under `<slug>/native`, `notes` lists and edits notes on a `nsgo/base` navigation stack with `nsgo/ui`'s controls and keeps them in `Storage`, `server-todolist` pairs a TSX to-do list with NSGo's `template/server-todolist` gin, GORM and Postgres server, started by `dev.services` under `nsgo dev` or in-process on SQLite through `devserver.go` under `-services=false`, and `plugin` scaffolds a dynamic TSX plugin package declaring `limits: default` and `capabilities` in `nsgo.yaml`, previewable locally with `nsgo dev` and packaged into a signed `.nsgopkg` with `nsgo tsx publish`.

Their Go files end in `.tmpl`, so neither Go nor the tool takes them for this module's own packages. `internal/templatetest` writes each as `nsgo init` would, against this checkout and the NSGo it pins, checks and tests the app, and keeps `template/server-todolist`'s server and client files byte-for-byte in step with the pinned NSGo's `template/server-todolist`.
