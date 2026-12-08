// Package templatetest writes this module's templates as nsgo init -template github.com/nsgo-dev/nsgo-tsx#<name> does, and checks and tests the apps they make against this checkout.
package templatetest

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"text/template"

	"go.yaml.in/yaml/v3"
)

// data is what nsgo init renders a template with: its initData.
var data = struct{ Name, ID, Module, Slug string }{"My App", "com.example.myapp", "example.com/myapp", "myapp"}

// serverTemplateFiles are the files template/server-todolist shares byte-for-byte with NSGo's template/server-todolist.
var serverTemplateFiles = []string{
	".dockerignore",
	".gitignore",
	"Dockerfile",
	"api/api.go.tmpl",
	"client.go.tmpl",
	"cmd/server/main.go.tmpl",
	"compose.yaml",
	"server/server.go.tmpl",
	"server/server_test.go.tmpl",
	"server/local/local.go.tmpl",
	"devserver.go.tmpl",
}

func TestTemplates(t *testing.T) {
	if testing.Short() {
		t.Skip("builds an app for each template")
	}
	root := repoRoot()
	for _, name := range []string{"tsx", "mixed", "server-todolist", "notes", "plugin"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, filepath.Join(root, "template", name), dir)
			runEnv := func(extraEnv []string, args ...string) string {
				t.Helper()
				cmd := exec.Command("go", args...)
				cmd.Dir = dir
				// Out of this module and any workspace, and with the module proxy on, as an app nsgo init writes is.
				// GOEXPERIMENT is the app's own: the server template's SQLite uses json/v2.
				cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOEXPERIMENT=")
				cmd.Env = append(cmd.Env, extraEnv...)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
				}
				return string(out)
			}
			run := func(args ...string) {
				t.Helper()
				runEnv(nil, args...)
			}
			run("mod", "init", data.Module)
			run("mod", "edit", "-require=github.com/nsgo-dev/nsgo-tsx@v0.0.0", "-replace=github.com/nsgo-dev/nsgo-tsx="+root,
				"-tool=github.com/nsgo-dev/nsgo/cmd/nsgo", "-tool=github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx")
			// The app takes the NSGo this module pins, as go get of a release of this module gives it.
			run("get", "github.com/nsgo-dev/nsgo@"+nsgoModule(t, root, "{{.Version}}"))
			run("mod", "tidy")
			if name == "server-todolist" {
				checkServerManifest(t, filepath.Join(dir, "nsgo.yaml"))
			}
			run("vet", "./...")
			if _, err := os.Stat(filepath.Join(dir, "devserver.go")); err == nil {
				run("vet", "-tags", "nsgodev", ".")
			}
			run("tool", "nsgo", "check")
			run("tool", "nsgo", "test")
			if name == "plugin" {
				verifyPluginWorkflow(t, dir, runEnv)
			}
			if _, err := os.Stat(filepath.Join(dir, "server")); err == nil {
				run("test", "./server/...")
			}
		})
	}
}

// TestServerTemplateSharesNSGoServer keeps template/server-todolist's server and client byte-for-byte in step with the pinned NSGo's template/server-todolist.
func TestServerTemplateSharesNSGoServer(t *testing.T) {
	root := repoRoot()
	nsgoDir := nsgoModule(t, root, "{{.Dir}}")
	for _, name := range serverTemplateFiles {
		want, err := os.ReadFile(filepath.Join(nsgoDir, "template", "server-todolist", name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(root, "template", "server-todolist", name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("template/server-todolist/%s differs from NSGo's template/server-todolist/%s: sync from the pinned NSGo", name, name)
		}
	}
}

// verifyPluginWorkflow exercises the end-to-end signing, verification, and TSX-only
// plugin package workflow on the rendered #plugin template.
func verifyPluginWorkflow(t *testing.T, dir string, runEnv func(extraEnv []string, args ...string) string) {
	t.Helper()
	parseKey := func(out string) (pub, sec string) {
		for line := range strings.SplitSeq(out, "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "public:"); ok {
				pub = strings.TrimSpace(v)
			}
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "secret:"); ok {
				sec = strings.TrimSpace(v)
			}
		}
		if pub == "" || sec == "" {
			t.Fatalf("keygen output missing keys:\n%s", out)
		}
		return pub, sec
	}

	rootPub, rootSec := parseKey(runEnv(nil, "tool", "nsgo", "tsx", "keygen"))
	relPub, relSec := parseKey(runEnv(nil, "tool", "nsgo", "tsx", "keygen"))

	certPath := filepath.Join(dir, "release.cert")
	runEnv([]string{"NSGO_ROOT_KEY=" + rootSec}, "tool", "nsgo", "tsx", "certify", "-key", relPub, "-apps", "com.example.*", "-out", certPath)
	runEnv([]string{"NSGO_RELEASE_KEY=" + relSec}, "tool", "nsgo", "tsx", "publish", "-cert", certPath)

	pkgPath := filepath.Join(dir, "dist", data.Name+"-0.1.0.nsgopkg")
	if _, err := os.Stat(pkgPath); err != nil {
		t.Fatalf("expected signed package %s: %v", pkgPath, err)
	}
	verifyOut := runEnv(nil, "tool", "nsgo", "tsx", "verify", "-root", rootPub, pkgPath)
	for _, want := range []string{"verified", data.ID, "may reach host: greet"} {
		if !strings.Contains(verifyOut, want) {
			t.Errorf("verify output missing %q:\n%s", want, verifyOut)
		}
	}

	// Also verify a TSX-only plugin directory (no Go files at all) passes check, test, publish, and verify.
	if err := os.Remove(filepath.Join(dir, "main.go")); err != nil {
		t.Fatal(err)
	}
	runEnv(nil, "tool", "nsgo", "check")
	runEnv(nil, "tool", "nsgo", "test")
	purePkg := filepath.Join(dir, "dist", "pure.nsgopkg")
	runEnv([]string{"NSGO_RELEASE_KEY=" + relSec}, "tool", "nsgo", "tsx", "publish", "-cert", certPath, "-out", purePkg)
	pureOut := runEnv(nil, "tool", "nsgo", "tsx", "verify", "-root", rootPub, purePkg)
	if !strings.Contains(pureOut, "verified") || !strings.Contains(pureOut, "may reach host: greet") {
		t.Errorf("pure TSX package verify output unexpected:\n%s", pureOut)
	}
}

// checkServerManifest verifies nsgo.yaml's dev.services and dev.env for #server-todolist.
func checkServerManifest(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Dev struct {
			Services []struct {
				Name string `yaml:"name"`
			} `yaml:"services"`
			Env map[string]string `yaml:"env"`
		} `yaml:"dev"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var names []string
	for _, s := range cfg.Dev.Services {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"db", "server"}) || cfg.Dev.Env["SERVER_URL"] != "http://localhost:8080" {
		t.Errorf("dev.services %q and dev.env %v, want db and server, and SERVER_URL http://localhost:8080", names, cfg.Dev.Env)
	}
}

func repoRoot() string {
	if wd, err := os.Getwd(); err == nil {
		root := filepath.Join(wd, "..", "..")
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			return root
		}
	}
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// write renders the template in src into dir as nsgo init does: main.go, nsgo.yaml and *.tmpl with data, *.tmpl losing the suffix, and the rest copied.
func write(t *testing.T, src, dir string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		target, marked := strings.CutSuffix(rel, ".tmpl")
		if marked || target == "main.go" || target == "nsgo.yaml" {
			tmpl, err := template.New(rel).Parse(string(content))
			if err != nil {
				return err
			}
			var b bytes.Buffer
			if err := tmpl.Execute(&b, data); err != nil {
				return err
			}
			content = b.Bytes()
		}
		out := filepath.Join(dir, target)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, content, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// nsgoModule queries the pinned github.com/nsgo-dev/nsgo module with go list -m -f format.
func nsgoModule(t *testing.T, root, format string) string {
	t.Helper()
	cmd := exec.Command("go", "list", "-m", "-f", format, "github.com/nsgo-dev/nsgo")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}
