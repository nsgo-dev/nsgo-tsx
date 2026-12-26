package tsx_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"

	// The packages that register into NSGo's modules, for their exports.
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/diff"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/editor"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/terminal"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/textview"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/chat"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"
)

// parityModules are the modules TSX declares and a bundle imports.
var parityModules = []string{"nsgo/base", "nsgo/ui", "nsgo/mobile", "nsgo/desktop", "nsgo/web", "nsgo/audio",
	"nsgo/gamepad", "nsgo/i18n", "nsgo/updater"}

var exportedValue = regexp.MustCompile(`(?m)^export declare (?:const|function|class) (\w+)`)

// exportedValues are the names a module's declarations export as values,
// as NSH's exported_values reads them: not its types.
func exportedValues(decls string) []string {
	var out []string
	for _, m := range exportedValue.FindAllStringSubmatch(decls, -1) {
		out = append(out, m[1])
	}
	return out
}

// declaredNames are the values module's declarations export, by name.
func declaredNames(module string) map[string]bool {
	out := map[string]bool{}
	for _, name := range exportedValues(tsx.Declarations()["types/"+module+".d.ts"]) {
		out[name] = true
	}
	return out
}

// What each module exports at run time is what its declarations say, both
// ways, as NSH's declarations_match_the_modules does. The generated .d.ts come
// from the same registry, so what this guards is the hand-written
// pkg/types/*.d.ts; a control kept from the registry is
// TestEveryBaseAndUIControlIsRegisteredOrExcluded's to catch.
func TestDeclarationsMatchTheModules(t *testing.T) {
	app := run(t, `import { mount, Text } from "nsgo";
import * as a from "nsgo/base";
import * as b from "nsgo/ui";
import * as c from "nsgo/mobile";
import * as d from "nsgo/desktop";
import * as e from "nsgo/web";
import * as f from "nsgo/audio";
import * as g from "nsgo/gamepad";
import * as h from "nsgo/i18n";
import * as i from "nsgo/updater";
function App() {
	const mods = { "nsgo/base": a, "nsgo/ui": b, "nsgo/mobile": c, "nsgo/desktop": d, "nsgo/web": e,
		"nsgo/audio": f, "nsgo/gamepad": g, "nsgo/i18n": h, "nsgo/updater": i };
	const out = Object.entries(mods).flatMap(([name, m]) => Object.keys(m).map((k) => name + "." + k));
	return <Text>{out.join("\n")}</Text>;
}
mount(App);`)
	exported := map[string]bool{}
	for _, text := range app.Texts() {
		for _, line := range strings.Split(text, "\n") {
			exported[line] = true
		}
	}
	for _, module := range parityModules {
		declared := declaredNames(module)
		for name := range declared {
			if !exported[module+"."+name] {
				t.Errorf("%s.%s is declared but the module does not export it", module, name)
			}
		}
		for name := range exported {
			short, ok := strings.CutPrefix(name, module+".")
			if !ok || declared[short] {
				continue
			}
			// A namespace's default export declares nothing, and neither
			// does HiddenPart, the part registry_test.go registers.
			if short == "default" || short == "HiddenPart" {
				continue
			}
			t.Errorf("%s.%s is exported but not declared", module, short)
		}
	}
}

// moduleOf is the TSX module each NSGo package's controls appear in.
var moduleOf = map[string]string{"github.com/nsgo-dev/nsgo/base": "nsgo/base",
	"github.com/nsgo-dev/nsgo/ui": "nsgo/ui"}

// excludedControls are the controls of nsgo/base and nsgo/ui that TSX does
// not register, by package and name, each with why: a part of another
// component, or a value JS has no way to give.
var excludedControls = map[string]map[string]string{
	"github.com/nsgo-dev/nsgo/base": {
		"ColorChannels":     "a part of ColorPicker: it reads the picker's state from the scope (colorStateOf), so it shows nowhere else, and NSH exports no such part (website/modules/nsh-base.md:30, the nsh/base imports)",
		"ColorCopyMenu":     "a part of ColorPicker, as ColorChannels is: it copies the picker's color, and NSH exports no such part (website/modules/nsh-base.md:30)",
		"ColorNotationMenu": "a part of ColorPicker, as ColorChannels is: it chooses the notation the picker's fields spell the color in, and NSH exports no such part (website/modules/nsh-base.md:30)",
		"MenuButton":        "not registered in nsgo/base yet (#92): its Items prop returns []core.MenuItem, which needs a menuItems prop binding and MenuItem declarations in nsgo/base",
		"ResizeHandle":      "a part of ResizablePanelGroup, which places and drags it; NSH keeps resize_handle in Rust (crates/nsh-base/src/lib.rs:224) and exports none from nsh/base (website/modules/nsh-base.md:30)",
		"SplitView":         "not registered in nsgo/base yet (#92): needs ColumnVisibility enum and SplitColumnWidth optional-field registration with slot and layout tests",
		"SuggestList":       "it shows a core.Suggest, the query a Go text field owns, which JS cannot make yet; NSH has no SuggestList (no suggest module in crates/nsh-base/src, and none in website/modules/nsh-base.md:30)",
		"TokenInput":        "it edits a base.TokenDraft and takes a base.TokenInputState, Go values JS cannot make yet; ui/chat's Composer holds one in Go",
	},
	"github.com/nsgo-dev/nsgo/ui": {
		"Cell":         "a layout part ui's own rows and lists build their cells with, not a component an app places",
		"CheckMark":    "a glyph part ui's checked Checkbox draws inside its box, not a standalone component an app places",
		"LinkHint":     "a tooltip part ui.Link renders as the pointer rests on it, not a component an app places",
		"Press":        "the press behavior ui's buttons and rows are built on: it draws the app's children, and NSH's pressable is core's, not a component (crates/nsh-core/src, no Press in website/modules/nsh-base.md:30)",
		"ResizeHandle": "a part of ResizablePanelGroup, as base.ResizeHandle is; NSH exports none from nsh/base (website/modules/nsh-base.md:30)",
		"SplitView":    "not registered in nsgo/ui yet (#92): styled wrapper over base.SplitView, awaiting base.SplitView registration",
		"SuggestList":  "it shows a core.Suggest, the query a Go text field owns, which JS cannot make yet; NSH has no SuggestList (no suggest module in crates/nsh-base/src, and none in website/modules/nsh-base.md:30)",
	},
}

// TestEveryBaseAndUIControlIsRegisteredOrExcluded holds nsgo/base and nsgo/ui to TSX:
// each exported control that implements core.Node is registered for TSX or
// listed in excludedControls with why. It reads the packages' source, as Go
// cannot list a package's types at run time.
func TestEveryBaseAndUIControlIsRegisteredOrExcluded(t *testing.T) {
	for pkg, exclusions := range excludedControls {
		module := moduleOf[pkg]
		declared := declaredNames(module)
		used := map[string]bool{}
		for _, name := range renderTypes(t, pkg) {
			switch {
			case declared[name]:
			case exclusions[name] != "":
				used[name] = true
			default:
				t.Errorf("%s.%s implements core.Node but TSX neither registers it nor excludes it with a reason", module, name)
			}
		}
		for name, reason := range exclusions {
			if !used[name] {
				t.Errorf("%s.%s is excluded (%q) but is registered or no control any more", module, name, reason)
			}
		}
	}
}

// renderTypes are the names of pkg's exported types that implement core.Node
// with a Render of their own.
func renderTypes(t *testing.T, pkg string) []string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		// The web target runs this package's tests without the toolchain.
		t.Skip("no go command to read the package's source")
	}
	out, err := exec.Command("go", "list", "-f", "{{.Dir}}", pkg).Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pkg, err)
	}
	dir := strings.TrimSpace(string(out))
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}
	var names []string
	for _, file := range pkgs {
		for _, f := range file.Files {
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Name.Name != "Render" {
					continue
				}
				// A pointer's Render is not a component: Register takes values.
				recv, ok := fn.Recv.List[0].Type.(*ast.Ident)
				if !ok || !recv.IsExported() || !returnsNode(fn) {
					continue
				}
				names = append(names, recv.Name)
			}
		}
	}
	if len(names) == 0 {
		t.Fatalf("no core.Node types in %s", dir)
	}
	slices.Sort(names)
	return names
}

// returnsNode reports whether fn returns core.Node.
func returnsNode(fn *ast.FuncDecl) bool {
	results := fn.Type.Results
	if results == nil || len(results.List) == 0 {
		return false
	}
	sel, ok := results.List[0].Type.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Node"
}
