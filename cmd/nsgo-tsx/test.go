package main

import (
	"fmt"
	"go/ast"
	gobuild "go/build"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/project"
	"github.com/nsgo-dev/nsgo/toolplugin"
)

// stepsTest is the Go test running nsgo test <entry>'s steps.
const stepsTest = "TestSteps"

// tests answers the Test hook: the Go test that runs the app's *.test.tsx files (tsxtest.Run), or the steps of nsgo test <entry> (tsxtest.RunSteps). Headless, the test reads the app's files from its directory; built for a target, which runs it where they are not, it carries them.
func tests(req *toolplugin.Request) (*toolplugin.Response, error) {
	if req.Entry != "" && !entryFile(req.Entry) {
		// Another plugin's.
		return nil, nil
	}
	output := "dist"
	if cfg, err := project.Load(req.Dir); err == nil {
		output = cfg.Build.Output
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	var found bool
	files := map[string][]byte{}
	err := filepath.WalkDir(req.Dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != req.Dir && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata" || name == output || ownsTree(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".test.tsx") || strings.HasSuffix(name, ".test.ts") {
			found = true
		}
		if req.TestBinary && !strings.HasSuffix(name, ".go") && appFile(name) {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			r, _ := filepath.Rel(req.Dir, path)
			files[filepath.ToSlash(r)] = b
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !found && req.Entry == "" {
		return nil, nil
	}
	name, hasGo, err := packageName(req.Dir)
	if err != nil {
		return nil, err
	}
	hasMain, err := hasTestMain(req.Dir, req.Env, req.Tags)
	if err != nil {
		return nil, err
	}
	fsys, imports := `os.DirFS(".")`, `"os"`
	if req.TestBinary {
		var b strings.Builder
		b.WriteString("fstest.MapFS{\n")
		for _, k := range slices.Sorted(maps.Keys(files)) {
			fmt.Fprintf(&b, "\t%q: {Data: []byte(%q)},\n", k, files[k])
		}
		b.WriteString("}")
		fsys, imports = b.String(), `"testing/fstest"`
	}
	resp := &toolplugin.Response{}
	test := "func TestTSX(t *testing.T) { tsxtest.Run(t, appFiles) }"
	if req.Entry != "" {
		test = fmt.Sprintf("func %s(t *testing.T) { tsxtest.RunSteps(t, appFiles, %q, %q) }", stepsTest, req.Entry, req.Steps)
		resp.Tests = []string{stepsTest}
	}
	var thirdParty, testMain string
	thirdParty = "\t\"github.com/nsgo-dev/nsgo-tsx/tsxtest\""
	if !hasGo {
		var imports strings.Builder
		imports.WriteString(thirdParty)
		for _, m := range tsxModules {
			imports.WriteString("\n\t_ \"" + tsxPath + "/" + m + "\"")
		}
		thirdParty = imports.String()
	}
	if !hasMain {
		thirdParty += "\n\t\"github.com/nsgo-dev/nsgo/nsgotest\""
		testMain = "func TestMain(m *testing.M) { nsgotest.Main(m) }\n\n"
	}
	resp.Files = []toolplugin.File{{Name: "test_test.go", Content: fmt.Sprintf(`// Written by nsgo-tsx: the app's TSX tests.

package %s

import (
	%s
	"testing"

%s
)

// appFiles are the files the tests compile the app from.
var appFiles = %s

%s%s
`, name, imports, thirdParty, fsys, testMain, test)}}
	return resp, nil
}

// entryFile reports whether nsgo test runs a file of this name as an entry with steps: a TSX module, not a test's.
func entryFile(name string) bool {
	ext := filepath.Ext(name)
	return (ext == ".tsx" || ext == ".ts") && !strings.HasSuffix(name, ".test"+ext)
}

// appFile reports whether a TSX app compiles from a file of this name: its modules, data, configuration and assets.
func appFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".tsx", ".ts", ".jsx", ".js", ".mjs", ".json", ".yaml", ".yml",
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ttf", ".otf", ".woff", ".woff2", ".ttc":
		return true
	}
	return false
}

// packageName is the name of the package in dir and whether dir has non-test Go files.
// A directory of TSX alone (such as a dynamic plugin package with no Go files) uses package main.
func packageName(dir string) (string, bool, error) {
	fset := token.NewFileSet()
	matches, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	var testPkg string
	for _, file := range matches {
		f, err := parser.ParseFile(fset, file, nil, parser.PackageClauseOnly)
		if err != nil {
			return "", false, err
		}
		if strings.HasSuffix(file, "_test.go") {
			if testPkg == "" {
				testPkg = strings.TrimSuffix(f.Name.Name, "_test")
			}
			continue
		}
		return f.Name.Name, true, nil
	}
	if testPkg != "" {
		return testPkg, false, nil
	}
	return "main", false, nil
}

// hasTestMain reports whether any Go file built in dir already declares a top-level TestMain function.
func hasTestMain(dir string, env, tags []string) (bool, error) {
	ctx := gobuild.Default
	ctx.BuildTags = append(slices.Clone(ctx.BuildTags), tags...)
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch k {
		case "GOOS":
			ctx.GOOS = v
		case "GOARCH":
			ctx.GOARCH = v
		case "CGO_ENABLED":
			ctx.CgoEnabled = v == "1"
		}
	}
	fset := token.NewFileSet()
	matches, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, file := range matches {
		base := filepath.Base(file)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			continue
		}
		ok, err := ctx.MatchFile(dir, base)
		if err != nil {
			return false, err
		}
		if !ok {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "TestMain" {
				return true, nil
			}
		}
	}
	return false, nil
}

// ownsTree reports whether dir is an app or a module of its own, whose TSX tests are not its parent's.
func ownsTree(dir string) bool {
	for _, name := range []string{"nsgo.yaml", "go.mod"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}
