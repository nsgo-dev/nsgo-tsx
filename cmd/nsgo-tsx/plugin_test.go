package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/toolplugin"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// tsxApp writes a TSX app whose main package runs App.tsx, and a test that names another entry.
func tsxApp(t *testing.T) string {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.go": `package main

import (
	"embed"

	"github.com/nsgo-dev/nsgo"
	tsxc "github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
)

//go:embed *.tsx
var src embed.FS

func main() { nsgo.Run(tsxc.App(src, "App.tsx")) }
`,
		"main_test.go": "package main\n\nvar _ = tsxc.App(src, \"Test.tsx\")\n",
		"App.tsx":      "import { mount, Text } from \"nsgo\";\nmount(() => <Text>Hi</Text>);\n",
	})
	return dir
}

func TestTSXAppsAreCompiledAhead(t *testing.T) {
	dir := tsxApp(t)
	got, err := entries(dir)
	if err != nil || !slices.Equal(got, []string{"App.tsx"}) {
		t.Fatalf("entries %q, %v", got, err)
	}
	resp, err := build(t.Context(), &toolplugin.Request{Hook: toolplugin.Build, Dir: dir, Dev: true, DevServer: "http://dev"}, settings{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 1 || !strings.Contains(resp.Files[0].Content, `compiler.Bundled("App.tsx", `) || !strings.Contains(resp.Files[0].Content, "Hi") {
		t.Errorf("the bundle file %+v", resp.Files)
	}
	if !slices.Equal(resp.Tags, []string{"nsgo_bundled"}) || !slices.Contains(resp.LDFlags, "-X '"+devPath+".Server=http://dev'") {
		t.Errorf("tags %q, linker flags %q", resp.Tags, resp.LDFlags)
	}
	// A test binary links the compiler for its own files.
	resp, err = build(t.Context(), &toolplugin.Request{Hook: toolplugin.Build, Dir: dir, Dev: true, TestBinary: true}, settings{})
	if err != nil || len(resp.Files) != 1 || len(resp.Tags) != 0 {
		t.Errorf("a test binary's build: %+v, %v", resp, err)
	}
	if resp, err := build(t.Context(), &toolplugin.Request{Hook: toolplugin.Build, Dir: t.TempDir(), Dev: true}, settings{}); err != nil || len(resp.Files)+len(resp.Tags) != 0 {
		t.Errorf("an app without TSX has a bundle: %+v, %v", resp, err)
	}
}

func TestReleaseTagsSelectTSXEntries(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":      "module releasefixture\n\ngo 1.26\n",
		"local.go":    "//go:build !release\n\npackage main\ninvalid syntax that a release build should never parse\n",
		"release.go":  "//go:build release\n\npackage main\nimport \"" + compilerPath + "\"\nvar _ = compiler.App(src, \"Release.tsx\")\n",
		"Release.tsx": "import { mount, Text } from 'nsgo'; mount(() => <Text>Release</Text>);\n",
	})
	resp, err := build(t.Context(), &toolplugin.Request{Hook: toolplugin.Build, Dir: dir, Release: true, Tags: []string{"release"}}, settings{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Files) != 1 || !strings.Contains(resp.Files[0].Content, `compiler.Bundled("Release.tsx", `) {
		t.Fatalf("the bundle file %+v", resp.Files)
	}
}

// A web release's site serves the runtime and the app's split bundles, which its realm runs, named by their content; the app links none of them.
func TestWebReleasesShipTheirScripts(t *testing.T) {
	dir := tsxApp(t)
	writeFiles(t, dir, map[string]string{
		"App.tsx":  "import { mount, Text } from \"nsgo\";\nmount(() => <Text>{import(\"./lazy\").then(() => \"\")}</Text>);\n",
		"lazy.tsx": "export const x = 1;\n",
		"go.mod":   "module webfixture\n\ngo 1.26\n",
	})
	resp, err := build(t.Context(), &toolplugin.Request{Hook: toolplugin.Build, Dir: dir, Release: true, Site: true}, settings{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Web == nil || len(resp.Web.Realm) != 2 || !strings.HasPrefix(resp.Web.Realm[0], "nsgo-runtime.") || !strings.HasPrefix(resp.Web.Realm[1], "App.") {
		t.Fatalf("the site %+v", resp.Web)
	}
	var chunks int
	for _, f := range resp.Web.Files {
		if f.Name != toolplugin.HashedName(strings.Join(strings.Split(f.Name, ".")[:1], ".")+filepath.Ext(f.Name), []byte(f.Content)) {
			t.Errorf("%s is not named by its content", f.Name)
		}
		if strings.HasPrefix(f.Name, "chunks/") {
			chunks++
		}
	}
	if chunks == 0 {
		t.Error("no chunk for the import()")
	}
	if len(resp.Files) != 1 || !strings.Contains(resp.Files[0].Content, `compiler.Bundled("App.tsx", "")`) || !strings.Contains(resp.Files[0].Content, "compiler.BundledChunks") {
		t.Errorf("the bundle file %+v", resp.Files)
	}
}

func TestDevLimits(t *testing.T) {
	for _, c := range []struct {
		settings, want, err string
	}{
		{`{"limits": true}`, "default", ""},
		{`{"limits": false}`, "", ""},
		{`{"limits": "nodes=1000,call=500ms"}`, "nodes=1000,call=500ms", ""},
		{`{"limits": "frames=3"}`, "", `no limit "frames"`},
		{`{"limit": true}`, "", "unknown field"},
		{`{"theme": "theme.yaml", "tailwind": {"spacing": 5}, "status_bar": {"hidden": true}}`, "", ""},
	} {
		var s settings
		err := (&toolplugin.Request{Name: "tsx", Settings: json.RawMessage(c.settings)}).Decode(&s)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v, want %q", c.settings, err, c.err)
			}
			continue
		}
		if err != nil || string(s.Limits) != c.want {
			t.Errorf("%s: %q, %v; want %q", c.settings, s.Limits, err, c.want)
		}
	}
	dir := tsxApp(t)
	var s settings
	if err := (&toolplugin.Request{Name: "tsx", Settings: json.RawMessage(`{"limits": true, "capabilities": {"clipboard": true}}`)}).Decode(&s); err != nil {
		t.Fatal(err)
	}
	resp, err := build(t.Context(), &toolplugin.Request{Hook: toolplugin.Build, Dir: dir, Dev: true}, s)
	if err != nil {
		t.Fatal(err)
	}
	flags := strings.Join(resp.LDFlags, " ")
	if !strings.Contains(flags, compilerPath+".devLimits=default") || !strings.Contains(flags, compilerPath+".devCapabilities=") {
		t.Errorf("linker flags %q", flags)
	}
}

func TestTSXTestsSkipOwnTrees(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"app/nsgo.yaml": "", "app/app.test.tsx": "", "lib/go.mod": "", "lib/lib.test.tsx": "", "testdata/x.test.tsx": ""})
	if resp, err := tests(&toolplugin.Request{Hook: toolplugin.Test, Dir: dir}); err != nil || resp != nil {
		t.Fatalf("tests = %+v, %v, want none", resp, err)
	}
}

func TestTSXTestsAndSteps(t *testing.T) {
	dir := tsxApp(t)
	writeFiles(t, dir, map[string]string{"app.test.tsx": "", "logo.png": "png"})
	resp, err := tests(&toolplugin.Request{Hook: toolplugin.Test, Dir: dir})
	if err != nil || len(resp.Files) != 1 || len(resp.Tests) != 0 || !strings.Contains(resp.Files[0].Content, "tsxtest.Run(t, appFiles)") || !strings.Contains(resp.Files[0].Content, `os.DirFS(".")`) {
		t.Fatalf("tests = %+v, %v", resp, err)
	}
	resp, err = tests(&toolplugin.Request{Hook: toolplugin.Test, Dir: dir, TestBinary: true, Entry: "App.tsx", Steps: "press role:button"})
	if err != nil || !slices.Equal(resp.Tests, []string{stepsTest}) {
		t.Fatalf("steps = %+v, %v", resp, err)
	}
	if file := resp.Files[0].Content; !strings.Contains(file, `tsxtest.RunSteps(t, appFiles, "App.tsx", "press role:button")`) ||
		!strings.Contains(file, `"logo.png": {Data: []byte("png")}`) || strings.Contains(file, "main.go") {
		t.Errorf("a target's steps carry the app's files:\n%s", file)
	}
	if resp, err := tests(&toolplugin.Request{Hook: toolplugin.Test, Dir: dir, Entry: "notes.txt"}); err != nil || resp != nil {
		t.Errorf("another plugin's entry: %+v, %v", resp, err)
	}
}

func TestTSXTestsGenerateTestMain(t *testing.T) {
	const (
		mainDecl = "func TestMain(m *testing.M) { nsgotest.Main(m) }"
		mainImp  = `"github.com/nsgo-dev/nsgo/nsgotest"`
	)
	check := func(t *testing.T, dir string, req toolplugin.Request, wantMain bool) {
		t.Helper()
		req.Hook, req.Dir = toolplugin.Test, dir
		resp, err := tests(&req)
		if err != nil || len(resp.Files) != 1 {
			t.Fatalf("tests = %+v, %v", resp, err)
		}
		got := resp.Files[0].Content
		if strings.Contains(got, mainDecl) != wantMain || strings.Contains(got, mainImp) != wantMain {
			t.Errorf("want TestMain=%v, got:\n%s", wantMain, got)
		}
	}

	t.Run("generated when absent", func(t *testing.T) {
		dir := tsxApp(t)
		writeFiles(t, dir, map[string]string{"app.test.tsx": ""})
		check(t, dir, toolplugin.Request{}, true)
		check(t, dir, toolplugin.Request{TestBinary: true}, true)
	})

	t.Run("skipped when declared in package test", func(t *testing.T) {
		dir := tsxApp(t)
		writeFiles(t, dir, map[string]string{
			"app.test.tsx": "",
			"app_test.go":  "package main\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n",
		})
		check(t, dir, toolplugin.Request{}, false)
	})

	t.Run("skipped when declared in external test package", func(t *testing.T) {
		dir := tsxApp(t)
		writeFiles(t, dir, map[string]string{
			"app.test.tsx": "",
			"ext_test.go":  "package main_test\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n",
		})
		check(t, dir, toolplugin.Request{}, false)
	})

	t.Run("method named TestMain does not suppress generation", func(t *testing.T) {
		dir := tsxApp(t)
		writeFiles(t, dir, map[string]string{
			"app.test.tsx": "",
			"app_test.go":  "package main\n\nimport \"testing\"\n\ntype helper struct{}\n\nfunc (helper) TestMain(m *testing.M) {}\n",
		})
		check(t, dir, toolplugin.Request{}, true)
	})

	t.Run("respects build tags", func(t *testing.T) {
		dir := tsxApp(t)
		writeFiles(t, dir, map[string]string{
			"app.test.tsx":   "",
			"tagged_test.go": "//go:build custom\n\npackage main\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { m.Run() }\n",
		})
		check(t, dir, toolplugin.Request{}, true)
		check(t, dir, toolplugin.Request{Tags: []string{"custom"}}, false)
	})
}

func TestTSXTestsWithoutGoFiles(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"App.tsx":      `import { mount, Text } from "nsgo"; mount(() => <Text>Hi</Text>);`,
		"app.test.tsx": "",
	})
	resp, err := tests(&toolplugin.Request{Hook: toolplugin.Test, Dir: dir})
	if err != nil || len(resp.Files) != 1 {
		t.Fatalf("tests = %+v, %v", resp, err)
	}
	got := resp.Files[0].Content
	for _, want := range []string{
		"package main",
		`_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"`,
		"func TestMain(m *testing.M) { nsgotest.Main(m) }",
		"tsxtest.Run(t, appFiles)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("generated test missing %q:\n%s", want, got)
		}
	}
}

func TestDevReloadsTSX(t *testing.T) {
	if resp, err := watch(&toolplugin.Request{Dir: t.TempDir()}, settings{}); err != nil || resp != nil {
		t.Errorf("an app without TSX entries watches %+v, %v", resp, err)
	}
	dir := tsxApp(t)
	resp, err := watch(&toolplugin.Request{Dir: dir}, settings{})
	if err != nil || !slices.Contains(resp.Watch, ".tsx") || !slices.Contains(resp.Watch, ".json") {
		t.Fatalf("watch = %+v, %v", resp, err)
	}
	resp = reload(&toolplugin.Request{Dir: dir}, settings{})
	if resp.Error != "" || !slices.Equal(resp.Events, []string{"App.tsx"}) || len(resp.Serve) != 1 || resp.Serve[0].Name != "App.tsx" ||
		!strings.Contains(resp.Serve[0].Content[:64], "__nsgo_hot") {
		t.Fatalf("reload = %+v", resp)
	}
	writeFiles(t, dir, map[string]string{"App.tsx": "mount(() => <Text>"})
	if resp := reload(&toolplugin.Request{Dir: dir}, settings{}); resp.Error == "" || len(resp.Events) != 0 {
		t.Errorf("a broken reload = %+v", resp)
	}
}
