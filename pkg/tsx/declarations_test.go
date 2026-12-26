//go:build !js

package tsx_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
)

const tsgoPkg = "github.com/microsoft/typescript-go/cmd/tsgo@v0.0.0-20260820064610-89d5d5b2849a"

func TestReactivityTypeDeclarations(t *testing.T) {
	dir := t.TempDir()
	if err := tsx.WriteDeclarations(filepath.Join(dir, ".nsgo")); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tsconfig.json": `{"extends": "./.nsgo/tsconfig.json"}`,
		"App.tsx": `import {
  computed,
  linkedSignal,
  Loading,
  mount,
  resource,
  signal,
  Text,
  View,
  type Accessor,
  type InitializedResource,
  type Resource,
  type ResourceInfo,
  type ResourceState,
  type Signal,
} from "nsgo";
import { Scrollbar as BaseScrollbar, TextView } from "nsgo/base";
import { Scrollbar } from "nsgo/ui";

// statics of components
Scrollbar.setDefaultTheme();
BaseScrollbar.setTheme(null);
const plain = (doc: Parameters<typeof TextView.plainText>[0]): string => TextView.plainText(doc);

function App() {
  const count = signal(1);

  // linkedSignal
  const draft: Signal<number> = linkedSignal(() => count() * 2);
  const draft2: Signal<number> = linkedSignal(() => count(), { equals: false });
  const draft3: Signal<number> = linkedSignal(() => count(), { equals: (a, b) => a === b });
  const setRes: number = draft.set(5);
  const updRes: number = draft2.update((n) => n + 1);

  // sync computed
  const doubled: Accessor<number> = computed(() => count() * 2);
  const acc: Accessor<number> = computed((prev) => (prev ?? 0) + count());
  const typedSync: Accessor<string> = computed<string>(() => "hi");
  const withEq: Accessor<number> = computed(() => count(), { equals: (a, b) => a === b });

  // async computed overloads
  const asyncInfo: Resource<number> = computed(async (info) => {
    const sig: AbortSignal = info.signal;
    const ref: boolean = info.refetching;
    return sig.aborted || ref ? 1 : count();
  });
  const asyncTyped: Resource<string> = computed<string>(async () => "ok");
  const asyncTypedInfo: Resource<string> = computed<string>(async (info: ResourceInfo) =>
    info.refetching ? "re" : "init"
  );
  const asyncInitTyped: InitializedResource<string> = computed<string>(async () => "ok", {
    initialValue: "...",
  });
  const asyncInitInferred: InitializedResource<string> = computed(async () => "ok", {
    initialValue: "...",
  });

  // Resource controls
  const st: ResourceState = asyncInfo.state();
  const ld: boolean = asyncInfo.loading();
  const err: unknown = asyncInfo.error();
  const vMaybe: number | undefined = asyncInfo();
  const vAlways: string = asyncInitTyped();
  const vAlways2: string = asyncInitInferred();
  asyncTyped.refetch();
  const mutated: string = asyncTypedInfo.mutate("x");

  // resource controls
  const res = resource(async (info) => (info.refetching ? 2 : 1));
  const resState: ResourceState = res.state();
  const resLoading: boolean = res.loading();

  return (
    <View>
      <Loading fallback={<Text>Loading...</Text>}>
        <Text>
          {setRes} {updRes} {draft3()} {doubled()} {acc()} {typedSync()} {withEq()}
          {st} {String(ld)} {String(err)} {String(vMaybe)} {vAlways} {vAlways2} {mutated}
          {resState} {String(resLoading)}
        </Text>
      </Loading>
      <Loading>
        <Text>No fallback</Text>
      </Loading>
    </View>
  );
}

mount(App);
`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "run", tsgoPkg, "-p", filepath.Join(dir, "tsconfig.json"), "--pretty", "false")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tsgo type-checking failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
}
