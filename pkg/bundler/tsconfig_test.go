package bundler

import (
	"strings"
	"testing"
	"testing/fstest"
)

func compileApp(t *testing.T, fsys fstest.MapFS, entry string) string {
	t.Helper()
	code, err := Compile(fsys, entry)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func aliasFS(tsconfig string, files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{"tsconfig.json": {Data: []byte(tsconfig)}}
	for name, src := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(src)}
	}
	return fsys
}

func TestTsconfigPathExactAndWildcard(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{
		"@app/ui":["./src/ui.tsx"],
		"@app/util/*":["./src/util/*"],
		"@app/*/view":["./src/views/*/entry.ts"],
	}}}`, map[string]string{
		"src/ui.tsx":              `export const ui = "ui-marker";`,
		"src/util/u.ts":           `export const u = "util-marker";`,
		"src/views/home/entry.ts": `export const v = "prefix-suffix-marker";`,
		"App.tsx":                 `import { ui } from "@app/ui"; import { u } from "@app/util/u"; import { v } from "@app/home/view"; export const a = ui + u + v;`,
	})
	code := compileApp(t, fsys, "App.tsx")
	contains(t, code, `"ui-marker"`, `"util-marker"`, `"prefix-suffix-marker"`)
	if strings.Contains(code, `require("@app/`) {
		t.Errorf("an alias stayed a require:\n%s", code)
	}
}

func TestTsconfigPathLongestPrefixAndDeclarationTieBreak(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{
		"@app/*":["./wrong/*"],
		"@app/ui/*":["./src/ui/*"],
	}}}`, map[string]string{
		"src/ui/button.ts":   `export const b = "right-marker";`,
		"wrong/ui/button.ts": `export const b = "wrong-marker";`,
		"App.tsx":            `import { b } from "@app/ui/button"; export const a = b;`,
	})
	code := compileApp(t, fsys, "App.tsx")
	contains(t, code, `"right-marker"`)
	if strings.Contains(code, "wrong-marker") {
		t.Errorf("the shorter prefix won:\n%s", code)
	}

	// An exact key beats every *-pattern.
	fsys["tsconfig.json"] = &fstest.MapFile{Data: []byte(`{"compilerOptions":{"paths":{
		"@app/*":["./wrong/*"], "@app/ui":["./src/exact.ts"]}}}`)}
	fsys["src/exact.ts"] = &fstest.MapFile{Data: []byte(`export const ui = "exact-marker";`)}
	fsys["wrong/ui.ts"] = &fstest.MapFile{Data: []byte(`export const ui = "wrong-marker";`)}
	fsys["App.tsx"] = &fstest.MapFile{Data: []byte(`import { ui } from "@app/ui"; export const a = ui;`)}
	code = compileApp(t, fsys, "App.tsx")
	contains(t, code, `"exact-marker"`)

	// Equal-length prefixes tie-break by paths declaration order, as TypeScript does.
	equalFiles := map[string]string{
		"general/foo/index.ts": `export const who = "general-marker";`,
		"specific/foo.ts":      `export const who = "specific-marker";`,
		"App.tsx":              `import { who } from "@app/foo/index"; export const a = who;`,
	}
	firstGeneral := compileApp(t, aliasFS(`{"compilerOptions":{"paths":{
		"@app/*":["./general/*"],
		"@app/*/index":["./specific/*"]}}}`, equalFiles), "App.tsx")
	contains(t, firstGeneral, `"general-marker"`)
	if strings.Contains(firstGeneral, "specific-marker") {
		t.Errorf("later equal-prefix pattern beat earlier one:\n%s", firstGeneral)
	}

	firstSpecific := compileApp(t, aliasFS(`{"compilerOptions":{"paths":{
		"@app/*/index":["./specific/*"],
		"@app/*":["./general/*"]}}}`, equalFiles), "App.tsx")
	contains(t, firstSpecific, `"specific-marker"`)
	if strings.Contains(firstSpecific, "general-marker") {
		t.Errorf("later equal-prefix pattern beat earlier one:\n%s", firstSpecific)
	}
}

func TestTsconfigPathRejectsMultipleStars(t *testing.T) {
	for _, cfg := range []string{
		`{"compilerOptions":{"paths":{"@app/*/*":["./src/*"]}}}`,
		`{"compilerOptions":{"paths":{"@app/*":["./src/*/*"]}}}`,
	} {
		_, err := Compile(aliasFS(cfg, map[string]string{"App.tsx": `export const a = 1;`}), "App.tsx")
		if err == nil || !strings.Contains(err.Error(), "at most one '*'") {
			t.Fatalf("%s errored as %v, want at most one '*'", cfg, err)
		}
	}
}

func TestTsconfigPathCandidateFallback(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{
		"@/*":["./missing/*","./src/*"]}}}`, map[string]string{
		"src/ui.ts": `export const ui = "fallback-marker";`,
		"App.tsx":   `import { ui } from "@/ui"; export const a = ui;`,
	})
	contains(t, compileApp(t, fsys, "App.tsx"), `"fallback-marker"`)
}

func TestTsconfigPathNoMatchStaysExternal(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`, map[string]string{
		"App.tsx": `import { x } from "registered-mod"; export const a = x;`,
	})
	code := compileApp(t, fsys, "App.tsx")
	contains(t, code, `require("registered-mod")`)
}

func TestTsconfigPathSpecificMissErrors(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`, map[string]string{
		"App.tsx": `import { x } from "@app/missing"; export const a = x;`,
	})
	_, err := Compile(fsys, "App.tsx")
	if err == nil || !strings.Contains(err.Error(), `"@app/missing"`) || !strings.Contains(err.Error(), `"@app/*"`) {
		t.Fatalf("a missing alias file errored as %v", err)
	}
}

func TestTsconfigPathExtendsArrayDiamondAndSubdirectoryEntry(t *testing.T) {
	// Subdirectory entry inherits paths declared in ../config/base.json.
	fsys := fstest.MapFS{
		"app/tsconfig.json": {Data: []byte(`{"extends":"../config/base.json"}`)},
		"config/base.json":  {Data: []byte(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`)},
		"config/src/ui.ts":  {Data: []byte(`export const ui = "extended-marker";`)},
		"app/App.tsx":       {Data: []byte(`import { ui } from "@app/ui"; export const a = ui;`)},
	}
	contains(t, compileApp(t, fsys, `app\App.tsx`), `"extended-marker"`)

	// Array extends (later base overrides earlier) and diamond inheritance (A -> [B, C], both -> D).
	diamond := fstest.MapFS{
		"tsconfig.json": {Data: []byte(`{"extends":["./b.json","./c.json"]}`)},
		"b.json":        {Data: []byte(`{"extends":"./d.json","compilerOptions":{"paths":{"@x/*":["./b/*"]}}}`)},
		"c.json":        {Data: []byte(`{"extends":"./d.json","compilerOptions":{"paths":{"@x/*":["./c/*"]}}}`)},
		"d.json":        {Data: []byte(`{"compilerOptions":{"baseUrl":"./root","paths":{"@x/*":["d/*"]}}}`)},
		"root/c/ui.ts":  {Data: []byte(`export const ui = "diamond-c-marker";`)},
		"c/ui.ts":       {Data: []byte(`export const ui = "wrong-no-baseurl";`)},
		"App.tsx":       {Data: []byte(`import { ui } from "@x/ui"; export const a = ui;`)},
	}
	code := compileApp(t, diamond, "App.tsx")
	contains(t, code, `"diamond-c-marker"`)

	// Empty paths {} in child clears inherited paths so bare imports stay external.
	diamond["tsconfig.json"] = &fstest.MapFile{Data: []byte(`{"extends":["./b.json","./c.json"],"compilerOptions":{"paths":{}}}`)}
	cleared := compileApp(t, diamond, "App.tsx")
	contains(t, cleared, `require("@x/ui")`)
}

func TestTsconfigPathBaseURLAndBackslashes(t *testing.T) {
	fsys := fstest.MapFS{
		"app/tsconfig.json":       {Data: []byte(`{"extends":"..\\config\\base","compilerOptions":{"baseUrl":".\\src"}}`)},
		"config/base.json":        {Data: []byte(`{"compilerOptions":{"paths":{"@/*":["ui\\*"]}}}`)},
		"app/src/ui/button.ts":    {Data: []byte(`export const ui = "child-baseurl-marker";`)},
		"config/src/ui/button.ts": {Data: []byte(`export const ui = "wrong-base-dir";`)},
		"app/App.tsx":             {Data: []byte(`import { ui } from "@/button"; export const a = ui;`)},
	}
	contains(t, compileApp(t, fsys, "app/App.tsx"), `"child-baseurl-marker"`)
}

func TestTsconfigJSONCEdgeCases(t *testing.T) {
	// UTF-8 BOM, // and /* */ inside strings, escaped quotes and trailing \\ before //, block comments, trailing commas.
	cfg := "\ufeff" + `{
		// line comment with "quotes"
		"$comment": "https://example.com /* not a comment */ \"quoted\"",
		"compilerOptions": /* multi-line
			block comment */ {
			"paths": {
				"@app//ui": ["./src//ui.ts", /* trailing */],
				"@win/*": [".\\src\\*",], // after escaped backslash
			},
		},
	}`
	fsys := aliasFS(cfg, map[string]string{
		"src/ui.ts":     `export const a = "in-string-comment";`,
		"src/ slash.ts": `export const b = "win-slash";`,
		"App.tsx":       `import { a } from "@app//ui"; import { b } from "@win/ slash"; export const out = a + b;`,
	})
	contains(t, compileApp(t, fsys, "App.tsx"), `"in-string-comment"`, `"win-slash"`)

	// Escaped backslash right at end of string literal before // comment.
	escapedSlash := `{"compilerOptions":{"baseUrl":".\\","paths":{"@app/*":["src/*"]}} // comment after "\\"` + "\n}"
	contains(t, compileApp(t, aliasFS(escapedSlash, map[string]string{
		"src/ok.ts": `export const ok = "escaped-backslash-ok";`,
		"App.tsx":   `import { ok } from "@app/ok"; export const a = ok;`,
	}), "App.tsx"), `"escaped-backslash-ok"`)

	// Malformed JSONC still fails cleanly.
	for _, bad := range []string{
		`{"compilerOptions": {}} /* unclosed`,
		`{"extends": [,]}`,
		`{,}`,
		`{"compilerOptions":{"paths":{"@a/*":["./src/*",,]}}}`,
	} {
		if _, err := Compile(aliasFS(bad, map[string]string{"App.tsx": `export const a = 1;`}), "App.tsx"); err == nil {
			t.Errorf("malformed tsconfig %q unexpectedly compiled", bad)
		}
	}
}

func TestTsconfigPathDoesNotOverrideNativeOrRegistered(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{
		"nsgo":["./src/fake.ts"],
		"nsgo/*":["./src/fake/*"],
		"app/native":["./.nsgo/types/app/native.d.ts"],
		"@host/*":["./types/host/*"],
		"*":["./types/*.d.ts"]}}}`, map[string]string{
		"src/fake.ts":         `export const x = "fake-marker";`,
		"src/fake/base.ts":    `export const x = "fake-base-marker";`,
		"types/editor.d.ts":   `declare const x: string; export = x;`,
		"types/host/api.d.ts": `export declare const call: () => void;`,
		"App.tsx":             `import { Text } from "nsgo"; import { Badge } from "app/native"; import { call } from "@host/api"; import { y } from "editor"; export const a = [Text, Badge, call, y];`,
	})
	code := compileApp(t, fsys, "App.tsx")
	contains(t, code, `require("nsgo")`, `require("app/native")`, `require("@host/api")`, `require("editor")`)
	if strings.Contains(code, "fake-marker") {
		t.Errorf("an alias remapped a module the runtime serves:\n%s", code)
	}
}

func TestTsconfigExtendsCycleErrors(t *testing.T) {
	fsys := fstest.MapFS{
		"tsconfig.json": {Data: []byte(`{"extends":"./b.json"}`)},
		"b.json":        {Data: []byte(`{"extends":"./tsconfig.json"}`)},
		"App.tsx":       {Data: []byte(`export const a = 1;`)},
	}
	_, err := Compile(fsys, "App.tsx")
	if err == nil || !strings.Contains(err.Error(), "circular extends") {
		t.Fatalf("a circular extends errored as %v", err)
	}
	fsys["tsconfig.json"] = &fstest.MapFile{Data: []byte(`{"extends":42}`)}
	if _, err := Compile(fsys, "App.tsx"); err == nil || !strings.Contains(err.Error(), "extends is a string") {
		t.Fatalf("a numeric extends errored as %v", err)
	}
}

func TestTsconfigPathCanonicalIdentityAndSplitSharing(t *testing.T) {
	// Single bundle: relative import and alias import resolve to one module definition.
	single := aliasFS(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`, map[string]string{
		"src/state.ts": `export const marker = "shared-state-once";`,
		"src/other.ts": `import { marker } from "./state"; export const fromRel = marker;`,
		"App.tsx":      `import { marker } from "@app/state"; import { fromRel } from "./src/other"; export const out = [marker, fromRel];`,
	})
	bundled := compileApp(t, single, "App.tsx")
	if got := strings.Count(bundled, `"shared-state-once"`); got != 1 {
		t.Errorf("expected shared module bundled once, got %d copies:\n%s", got, bundled)
	}

	// Split bundle: entry imports ./src/state relatively, chunk imports @app/state by alias,
	// chunk also has its own ./helper which must NOT be hijacked by catch-all "*" -> ./src/helper,
	// and dynamic import("nsgo/base") stays external even if paths lists "nsgo/*".
	splitFS := aliasFS(`{"compilerOptions":{"paths":{
		"nsgo/*":["./src/fake/*"],
		"@app/*":["./src/*"],
		"*":["./src/*"]}}}`, map[string]string{
		"src/state.ts":          `export const state = "entry-shared-state";`,
		"src/helper.ts":         `export const h = "root-src-helper";`,
		"src/screens/helper.ts": `export const h = "chunk-private-helper";`,
		"src/screens/lazy.ts":   `import { state } from "@app/state"; import { h } from "./helper"; export const out = state + h;`,
		"App.tsx":               `import { state } from "./src/state"; import { h } from "./src/helper"; export const a = [state, h, () => import("@app/screens/lazy"), () => import("./src/screens/lazy"), () => import("nsgo/base")];`,
	})
	main, chunks, err := CompileSplit(splitFS, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 deduplicated chunk, got %d: %v", len(chunks), chunks)
	}
	chunk, ok := chunks["app:src/screens/lazy.ts"]
	if !ok {
		t.Fatalf("chunks are %v, want app:src/screens/lazy.ts", chunks)
	}
	if strings.Contains(chunk, `"entry-shared-state"`) {
		t.Errorf("chunk duplicated entry's shared state module:\n%s", chunk)
	}
	contains(t, chunk, `__nsgo_split.require("app:src/state.ts")`, `"chunk-private-helper"`)
	if strings.Contains(chunk, `"root-src-helper"`) {
		t.Errorf("catch-all * alias hijacked chunk's relative ./helper import:\n%s", chunk)
	}
	contains(t, main, `_$load("nsgo/base")`)

	// Specific alias miss in dynamic import() fails at compile time naming the pattern.
	badSplit := aliasFS(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`, map[string]string{
		"App.tsx": `export const load = () => import("@app/missing");`,
	})
	if _, _, err := CompileSplit(badSplit, "App.tsx"); err == nil || !strings.Contains(err.Error(), `"@app/*"`) {
		t.Fatalf("missing dynamic alias import errored as %v", err)
	}
}

func TestJsconfigPathFallback(t *testing.T) {
	fsys := fstest.MapFS{
		"jsconfig.json": {Data: []byte(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`)},
		"src/ui.ts":     {Data: []byte(`export const ui = "jsconfig-marker";`)},
		"App.tsx":       {Data: []byte(`import { ui } from "@app/ui"; export const a = ui;`)},
	}
	contains(t, compileApp(t, fsys, "App.tsx"), `"jsconfig-marker"`)
}
