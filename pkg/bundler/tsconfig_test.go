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
	}}}`, map[string]string{
		"src/ui.tsx":    `export const ui = "ui-marker";`,
		"src/util/u.ts": `export const u = "util-marker";`,
	})
	fsys["App.tsx"] = &fstest.MapFile{Data: []byte(
		`import { ui } from "@app/ui"; import { u } from "@app/util/u"; export const a = ui + u;`)}
	code := compileApp(t, fsys, "App.tsx")
	contains(t, code, `"ui-marker"`, `"util-marker"`)
	if strings.Contains(code, `require("@app/`) {
		t.Errorf("an alias stayed a require:\n%s", code)
	}
}

func TestTsconfigPathLongestPrefixWins(t *testing.T) {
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
		"@app/ui":["./src/exact.ts"], "@app/*":["./wrong/*"]}}}`)}
	fsys["src/exact.ts"] = &fstest.MapFile{Data: []byte(`export const ui = "exact-marker";`)}
	fsys["wrong/ui.ts"] = &fstest.MapFile{Data: []byte(`export const ui = "wrong-marker";`)}
	fsys["App.tsx"] = &fstest.MapFile{Data: []byte(`import { ui } from "@app/ui"; export const a = ui;`)}
	code = compileApp(t, fsys, "App.tsx")
	contains(t, code, `"exact-marker"`)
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

func TestTsconfigPathExtendsAndSubdirectoryEntry(t *testing.T) {
	fsys := fstest.MapFS{
		"app/tsconfig.json": {Data: []byte(`{"extends":"../config/base.json"}`)},
		// paths are relative to the config that declares them.
		"config/base.json": {Data: []byte(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`)},
		"config/src/ui.ts": {Data: []byte(`export const ui = "extended-marker";`)},
		"app/App.tsx":      {Data: []byte(`import { ui } from "@app/ui"; export const a = ui;`)},
	}
	contains(t, compileApp(t, fsys, "app/App.tsx"), `"extended-marker"`)
}

func TestTsconfigPathBaseURL(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"baseUrl":"./src","paths":{"@/*":["ui/*"]}}}`, map[string]string{
		"src/ui/button.ts": `export const ui = "baseurl-marker";`,
		"App.tsx":          `import { ui } from "@/button"; export const a = ui;`,
	})
	contains(t, compileApp(t, fsys, "App.tsx"), `"baseurl-marker"`)
}

func TestTsconfigJSONCCommentsAndTrailingCommas(t *testing.T) {
	fsys := aliasFS(`{
		// the app's aliases
		"compilerOptions": {
			/* block */ "paths": { "@app/*": ["./src/*",], },
		},
	}`, map[string]string{
		"src/ui.ts": `export const ui = "jsonc-marker";`,
		"App.tsx":   `import { ui } from "@app/ui"; export const a = ui;`,
	})
	contains(t, compileApp(t, fsys, "App.tsx"), `"jsonc-marker"`)
}

func TestTsconfigPathDoesNotOverrideNativeOrRegistered(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{
		"nsgo":["./src/fake.ts"], "nsgo/*":["./src/fake/*"],
		"*":["./types/*.d.ts"]}}}`, map[string]string{
		"src/fake.ts":       `export const x = "fake-marker";`,
		"types/editor.d.ts": `declare const x: string; export = x;`,
		"App.tsx":           `import { Text } from "nsgo"; import { y } from "editor"; export const a = Text; export const b = y;`,
	})
	code := compileApp(t, fsys, "App.tsx")
	contains(t, code, `require("nsgo")`, `require("editor")`)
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

func TestTsconfigPathSplitDynamicImport(t *testing.T) {
	fsys := aliasFS(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`, map[string]string{
		"src/lazy.ts": `export const lazy = "lazy-marker";`,
		"App.tsx":     `export const load = () => import("@app/lazy");`,
	})
	_, chunks, err := CompileSplit(fsys, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	code, ok := chunks["app:src/lazy.ts"]
	if !ok {
		t.Fatalf("chunks are %v, want app:src/lazy.ts", chunks)
	}
	contains(t, code, `"lazy-marker"`)
}

func TestJsconfigPathFallback(t *testing.T) {
	fsys := fstest.MapFS{
		"jsconfig.json": {Data: []byte(`{"compilerOptions":{"paths":{"@app/*":["./src/*"]}}}`)},
		"src/ui.ts":     {Data: []byte(`export const ui = "jsconfig-marker";`)},
		"App.tsx":       {Data: []byte(`import { ui } from "@app/ui"; export const a = ui;`)},
	}
	contains(t, compileApp(t, fsys, "App.tsx"), `"jsconfig-marker"`)
}
