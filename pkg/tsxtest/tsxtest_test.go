package tsxtest

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
)

func TestRunsTestFiles(t *testing.T) { Run(t, os.DirFS("testdata/app")) }

func TestRunsSteps(t *testing.T) {
	RunSteps(t, os.DirFS("testdata/app"), "App.tsx", `await app.press("id:count");
expect(app.shows("Pressed 1")).toBe(true);`)
}

func TestTestDeclarationsIncludeCameraPick(t *testing.T) {
	decl := tsx.Declarations()["types/nsgo/test.d.ts"]
	for _, want := range []string{
		"camera?: boolean | null;",
		"camera?: boolean",
		"onPick(handler: ((pick: Pick) => PickFile | PickFile[] | null) | null): void;",
		"updater?: UpdaterTestOptions | null;",
		"onUpdateCheck(handler: ((background: boolean) => UpdateCheckResult | null | undefined) | null): void;",
		"updateChecks(): UpdateCheckRecord[];",
		"restarts(): number;",
	} {
		if !strings.Contains(decl, want) {
			t.Errorf("test.d.ts missing %q", want)
		}
	}
}

// A test file's console writes what a browser's does: each argument as
// the runtime shows it, an object as JSON, and no level fails the test.
func TestConsoleWritesFormattedArguments(t *testing.T) {
	r := start(t, os.DirFS("testdata/app"), "console.test.ts")
	r.runTests(t)
	want := []string{"log", "info", "debug", `warn {"a":1}`, "error [1,2]"}
	if !slices.Equal(r.logs, want) {
		t.Errorf("the console wrote %q, want %q", r.logs, want)
	}
}
