package tsx_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLinkedSignal(t *testing.T) {
	app := run(t, `import { batch, effect, linkedSignal, mount, signal, Text, untracked, View } from "nsgo";
function App() {
	const items = signal("a,b");
	const selected = linkedSignal(() => items().split(",")[0]);
	const seen = signal<string[]>([]);
	effect(() => { const v = selected(); seen.set([...untracked(seen), v]); });

	// equals: false notifies on every write of the same value.
	const src = signal(1);
	const always = linkedSignal(() => src(), { equals: false });
	const alwaysRuns = signal(0);
	effect(() => { always(); alwaysRuns.set(untracked(alwaysRuns) + 1); });

	// custom equals suppresses equivalent values.
	const customSrc = signal("hello");
	const ci = linkedSignal(() => customSrc(), { equals: (a, b) => a.toLowerCase() === b.toLowerCase() });
	const ciRuns = signal(0);
	effect(() => { ci(); ciRuns.set(untracked(ciRuns) + 1); });

	const log = signal("");

	return <View>
		<Text testID="val">{selected}</Text>
		<Text testID="seen">{() => seen().join(",")}</Text>
		<Text testID="eqStats">{() => alwaysRuns() + "|" + ciRuns() + "|" + ci()}</Text>
		<Text testID="log">{log}</Text>
		<View testID="setB" style={{ height: 20 }} onPress={() => {
			const r1 = selected.set("b");
			const r2 = selected.update((s) => s + "!");
			log.set(r1 + "|" + r2 + "|" + selected());
		}} />
		<View testID="resetSame" style={{ height: 20 }} onPress={() => {
			// Source changes, fn returns "a" again — must replace local "b!".
			items.set("a,c");
			log.set(selected());
		}} />
		<View testID="handler" style={{ height: 20 }} onPress={() => {
			const steps: string[] = [];
			selected.set("gopher");
			steps.push(selected());
			items.set("rust,zig");
			steps.push(selected());
			selected.set("ferris");
			steps.push(selected());
			log.set(steps.join("|"));
		}} />
		<View testID="equals1" style={{ height: 20 }} onPress={() => {
			always.set(1);
			ci.set("HELLO");
		}} />
		<View testID="equals2" style={{ height: 20 }} onPress={() => {
			always.set(1);
			ci.set("world");
		}} />
		<View testID="batched" style={{ height: 20 }} onPress={() => {
			batch(() => {
				items.set("go,ts");
				selected.set("override");
			});
			log.set(selected());
		}} />
	</View>;
}
mount(App);`)

	if got := app.Find("id:val").Text; got != "a" {
		t.Fatalf("initial value = %q, want %q", got, "a")
	}

	app.Press("id:setB")
	if got := app.Find("id:log").Text; got != "b|b!|b!" {
		t.Fatalf("after set/update: log = %q, want %q", got, "b|b!|b!")
	}
	if got := app.Find("id:val").Text; got != "b!" {
		t.Fatalf("val after update = %q, want %q", got, "b!")
	}

	app.Press("id:resetSame")
	if got := app.Find("id:val").Text; got != "a" {
		t.Fatalf("val after source changed (same computed value) = %q, want %q", got, "a")
	}
	if got := app.Find("id:seen").Text; got != "a,b!,a" {
		t.Fatalf("seen after resetSame = %q, want %q", got, "a,b!,a")
	}

	app.Press("id:handler")
	if got := app.Find("id:log").Text; got != "gopher|rust|ferris" {
		t.Fatalf("handler steps = %q, want %q", got, "gopher|rust|ferris")
	}
	if got := app.Find("id:val").Text; got != "ferris" {
		t.Fatalf("val after handler = %q, want %q", got, "ferris")
	}

	app.Press("id:equals1")
	app.Press("id:equals2")
	if got := app.Find("id:eqStats").Text; got != "3|2|world" {
		t.Fatalf("eqStats = %q, want %q", got, "3|2|world")
	}

	app.Press("id:batched")
	if got := app.Find("id:log").Text; got != "override" {
		t.Fatalf("batched log = %q, want %q", got, "override")
	}
}

func TestAsyncComputed(t *testing.T) {
	app := run(t, `import { computed, mount, signal, Text, untracked, View } from "nsgo";
function App() {
	const id = signal(1);
	const afterRead = signal("ignored");
	const aborted = signal<number[]>([]);
	const refetchFlags = signal<boolean[]>([]);

	// Async arrow function: tracked before first await, not after.
	const user = computed(async (info) => {
		const cur = id();
		untracked(() => refetchFlags.set([...refetchFlags(), info.refetching]));
		info.signal.addEventListener("abort", () => {
			aborted.set([...untracked(aborted), cur]);
		});
		await new Promise((resolve) => setTimeout(resolve, cur === 2 ? 40 : 10));
		const tail = afterRead();
		if (cur === 99) throw new Error("boom-99");
		return "user-" + cur + "-" + tail;
	});

	// Async function declaration with initialValue.
	async function loadBadge() {
		await new Promise((resolve) => setTimeout(resolve, 10));
		return "gold";
	}
	const badge = computed(loadBadge, { initialValue: "silver" });

	// Plain sync function returning a Promise must stay a synchronous computed memo.
	const syncPromise = computed(() => Promise.resolve("sync-p"));
	const isPlainMemo = typeof (syncPromise as any).loading === "undefined" && typeof syncPromise().then === "function";

	// Child component to test abort on owner cleanup.
	const showChild = signal(true);
	const childAborted = signal(false);
	function Child() {
		const slow = computed(async (info) => {
			info.signal.addEventListener("abort", () => childAborted.set(true));
			await new Promise((resolve) => setTimeout(resolve, 5000));
			return "never";
		});
		return <Text testID="child">{() => slow() ?? "waiting"}</Text>;
	}

	return <View>
		<Text testID="plain">{String(isPlainMemo)}</Text>
		<Text testID="badge">{() => badge.state() + "|" + badge.loading() + "|" + badge()}</Text>
		<Text testID="user">{() => user.state() + "|" + user.loading() + "|" + String(user()) + "|" + String((user.error() as any)?.message ?? "")}</Text>
		<Text testID="meta">{() => "aborted:" + aborted().join(",") + "|refetch:" + refetchFlags().join(",") + "|childAborted:" + childAborted()}</Text>
		<If when={showChild()}><Child /></If>
		<View testID="set2" style={{ height: 20 }} onPress={() => id.set(2)} />
		<View testID="set3" style={{ height: 20 }} onPress={() => id.set(3)} />
		<View testID="bumpAfter" style={{ height: 20 }} onPress={() => afterRead.set("changed")} />
		<View testID="refetch" style={{ height: 20 }} onPress={() => user.refetch()} />
		<View testID="fail" style={{ height: 20 }} onPress={() => id.set(99)} />
		<View testID="mutate" style={{ height: 20 }} onPress={() => user.mutate("manual")} />
		<View testID="unmount" style={{ height: 20 }} onPress={() => showChild.set(false)} />
	</View>;
}
mount(App);`)

	if got := app.Find("id:plain").Text; got != "true" {
		t.Fatalf("sync Promise-returning function should stay a plain memo, got %q", got)
	}
	if got := app.Find("id:badge").Text; got != "refreshing|true|silver" {
		t.Fatalf("initial badge = %q, want %q", got, "refreshing|true|silver")
	}
	if got := app.Find("id:user").Text; got != "pending|true|undefined|" {
		t.Fatalf("initial user = %q, want %q", got, "pending|true|undefined|")
	}

	// Wait for initial loads to settle.
	app.FastForward(20 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:user").Text == "ready|false|user-1-ignored|" &&
			app.Find("id:badge").Text == "ready|false|gold"
	})

	// Signal read after await must NOT re-trigger load.
	app.Press("id:bumpAfter")
	if got := app.Find("id:user").Text; got != "ready|false|user-1-ignored|" {
		t.Fatalf("after bumpAfter: user = %q, want unchanged", got)
	}

	// Start id=2 (40ms) then supersede with id=3 (10ms): id=2 aborts, id=3 wins, previous value stays during refreshing.
	app.Press("id:set2")
	app.Press("id:set3")
	if got := app.Find("id:user").Text; got != "refreshing|true|user-1-ignored|" {
		t.Fatalf("during refresh: user = %q, want %q", got, "refreshing|true|user-1-ignored|")
	}
	app.FastForward(50 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:user").Text == "ready|false|user-3-changed|"
	})
	if meta := app.Find("id:meta").Text; !strings.Contains(meta, "aborted:2|") {
		t.Fatalf("expected run 2 to be aborted, meta = %q", meta)
	}

	// refetch() passes info.refetching === true and keeps previous value while refreshing.
	app.Press("id:refetch")
	if got := app.Find("id:user").Text; got != "refreshing|true|user-3-changed|" {
		t.Fatalf("during refetch: user = %q", got)
	}
	app.FastForward(20 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:user").Text == "ready|false|user-3-changed|"
	})
	if meta := app.Find("id:meta").Text; !strings.Contains(meta, "refetch:false,false,false,true|") {
		t.Fatalf("unexpected refetchFlags: %q", meta)
	}

	// Error handling: rejects -> state is errored, error is set, previous value stays available.
	app.Press("id:fail")
	app.FastForward(20 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:user").Text == "errored|false|user-3-changed|boom-99"
	})

	// mutate() clears error and sets ready immediately.
	app.Press("id:mutate")
	if got := app.Find("id:user").Text; got != "ready|false|manual|" {
		t.Fatalf("after mutate: user = %q, want %q", got, "ready|false|manual|")
	}

	// Owner cleanup aborts in-flight load.
	app.Press("id:unmount")
	app.WaitUntil(time.Second, func() bool {
		return strings.Contains(app.Find("id:meta").Text, "childAborted:true")
	})
}

func TestLoadingBoundary(t *testing.T) {
	app := run(t, `import { computed, Loading, mount, resource, signal, Text, View } from "nsgo";
function App() {
	let fallbackBuilds = 0;
	const query = signal("first");
	const refreshRef = { refetch: () => {} };

	function FallbackView() {
		fallbackBuilds++;
		return <Text testID="fb">{"loading-" + fallbackBuilds}</Text>;
	}

	function TwoResources() {
		const fast = computed(async () => {
			const q = query();
			await new Promise((resolve) => setTimeout(resolve, 10));
			return "fast:" + q;
		});
		const slow = resource(async () => {
			await new Promise((resolve) => setTimeout(resolve, 30));
			return "slow";
		});
		refreshRef.refetch = () => fast.refetch();
		return <View testID="twoContent">
			<Text testID="fast">{() => fast() + (fast.loading() ? "*" : "")}</Text>
			<Text testID="slow">{() => slow()}</Text>
		</View>;
	}

	function WithInitial() {
		const res = computed(async () => {
			await new Promise((resolve) => setTimeout(resolve, 50));
			return "loaded-init";
		}, { initialValue: "seed" });
		return <Text testID="withInit">{res}</Text>;
	}

	let emptyFallbackBuilt = false;
	function EmptyFallback() {
		emptyFallbackBuilt = true;
		return <Text testID="emptyFb">should-not-show</Text>;
	}

	function NestedOuter() {
		const outer = computed(async () => {
			await new Promise((resolve) => setTimeout(resolve, 10));
			return "outer-ok";
		});
		return <View>
			<Text testID="outerVal">{outer}</Text>
			<Loading fallback={<Text testID="innerFb">inner-loading</Text>}>
				<NestedInner />
			</Loading>
		</View>;
	}

	function NestedInner() {
		const inner = computed(async () => {
			await new Promise((resolve) => setTimeout(resolve, 40));
			return "inner-ok";
		});
		return <Text testID="innerVal">{inner}</Text>;
	}

	function FailingChild() {
		const bad = computed(async () => {
			await new Promise((resolve) => setTimeout(resolve, 15));
			throw new Error("load-failed");
		});
		return <Text testID="errVal">{() => (bad.error() ? "err:" + (bad.error() as Error).message : "ok")}</Text>;
	}

	const showAbortChild = signal(true);
	function AbortableChild() {
		const r = computed(async () => {
			await new Promise((resolve) => setTimeout(resolve, 5000));
			return "late";
		});
		return <Text>{r}</Text>;
	}

	return <View>
		<Loading fallback={<FallbackView />}>
			<TwoResources />
		</Loading>
		<Loading fallback={<Text testID="initFb">init-loading</Text>}>
			<WithInitial />
		</Loading>
		<Loading fallback={<EmptyFallback />}>
			<Text testID="noRes">{"no-res:" + emptyFallbackBuilt}</Text>
		</Loading>
		<Loading fallback={<Text testID="outerFb">outer-loading</Text>}>
			<NestedOuter />
		</Loading>
		<Loading fallback={<Text testID="errFb">err-loading</Text>}>
			<FailingChild />
		</Loading>
		<Loading fallback={<Text testID="cleanupFb">cleanup-loading</Text>}>
			<If when={showAbortChild()}><AbortableChild /></If>
			<Text testID="cleanupDone">cleanup-revealed</Text>
		</Loading>
		<View testID="changeQuery" style={{ height: 20 }} onPress={() => query.set("second")} />
		<View testID="doRefetch" style={{ height: 20 }} onPress={() => refreshRef.refetch()} />
		<View testID="dropAbortChild" style={{ height: 20 }} onPress={() => showAbortChild.set(false)} />
	</View>;
}
mount(App);`)

	// Initially:
	// - TwoResources shows fallback ("loading-1"), content is hidden/not visible.
	// - WithInitial reveals immediately ("seed"), no fallback.
	// - No-resource boundary reveals immediately and never builds fallback.
	// - Nested outer shows outer-loading; inner-loading is hidden inside outer's detached content.
	// - FailingChild shows err-loading.
	// - Cleanup boundary shows cleanup-loading.
	if !app.Exists("id:fb") || app.Find("id:fb").Text != "loading-1" {
		t.Fatalf("expected fallback loading-1, texts: %q", app.Texts())
	}
	if app.Exists("id:twoContent") {
		t.Fatalf("twoContent should be hidden while loading, texts: %q", app.Texts())
	}
	if app.Exists("id:initFb") || app.Find("id:withInit").Text != "seed" {
		t.Fatalf("resource with initialValue should not trigger Loading, texts: %q", app.Texts())
	}
	if app.Exists("id:emptyFb") || app.Find("id:noRes").Text != "no-res:false" {
		t.Fatalf("empty Loading should reveal immediately without building fallback, texts: %q", app.Texts())
	}
	if !app.Exists("id:outerFb") || app.Exists("id:outerVal") || app.Exists("id:innerFb") {
		t.Fatalf("nested outer should show outer-loading, texts: %q", app.Texts())
	}
	if !app.Exists("id:errFb") || app.Exists("id:errVal") {
		t.Fatalf("erroring resource should show err-loading initially, texts: %q", app.Texts())
	}
	if !app.Exists("id:cleanupFb") || app.Exists("id:cleanupDone") {
		t.Fatalf("cleanup boundary should show cleanup-loading initially, texts: %q", app.Texts())
	}

	// At 15ms:
	// - fast settled (TwoResources count: 2 -> 1), fallback MUST NOT rebuild ("loading-1" still).
	// - outer settled -> outer reveals showing outer-ok AND inner-loading!
	// - FailingChild errored -> err-loading settles and reveals err:load-failed!
	app.FastForward(15 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Exists("id:outerVal") && app.Exists("id:errVal")
	})
	if !app.Exists("id:fb") || app.Find("id:fb").Text != "loading-1" {
		t.Fatalf("fallback rebuilt on 2 -> 1 transition: texts %q", app.Texts())
	}
	if app.Find("id:outerVal").Text != "outer-ok" || !app.Exists("id:innerFb") || app.Exists("id:innerVal") {
		t.Fatalf("nested boundary state after outer settled: texts %q", app.Texts())
	}
	if got := app.Find("id:errVal").Text; got != "err:load-failed" {
		t.Fatalf("erroring first load did not reveal error UI: %q", got)
	}

	// Unmounting the pending resource inside cleanup boundary reveals it.
	app.Press("id:dropAbortChild")
	app.WaitUntil(time.Second, func() bool {
		return !app.Exists("id:cleanupFb") && app.Exists("id:cleanupDone")
	})

	// At 45ms total: slow (30ms) and inner (40ms) both settle.
	app.FastForward(35 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Exists("id:fast") && app.Exists("id:innerVal")
	})
	if app.Exists("id:fb") || app.Find("id:fast").Text != "fast:first" || app.Find("id:slow").Text != "slow" {
		t.Fatalf("twoContent after settle: texts %q", app.Texts())
	}
	if app.Exists("id:innerFb") || app.Find("id:innerVal").Text != "inner-ok" {
		t.Fatalf("nested inner after settle: texts %q", app.Texts())
	}

	// Source change (refreshing) keeps children visible and NEVER switches back to fallback!
	app.Press("id:changeQuery")
	if app.Exists("id:fb") || !app.Exists("id:fast") || app.Find("id:fast").Text != "fast:first*" {
		t.Fatalf("source change should keep children visible while refreshing, texts: %q", app.Texts())
	}
	app.FastForward(15 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:fast").Text == "fast:second"
	})
	if app.Exists("id:fb") {
		t.Fatalf("fallback reappeared after refresh")
	}

	// Refetch also keeps children visible and never switches back to fallback!
	app.Press("id:doRefetch")
	if app.Exists("id:fb") || app.Find("id:fast").Text != "fast:second*" {
		t.Fatalf("refetch should keep children visible while refreshing, texts: %q", app.Texts())
	}
	app.FastForward(15 * time.Millisecond)
	app.WaitUntil(time.Second, func() bool {
		return app.Find("id:fast").Text == "fast:second"
	})
}

// TestCoreLoadingFlow exercises the NSH core-loading.tsx flow: async computed
// under <Loading> showing fallback on first load, revealing on settle, and
// staying revealed with a refreshing indicator on subsequent reloads.
func TestCoreLoadingFlow(t *testing.T) {
	app := run(t, `import { computed, Loading, mount, signal, Text, View } from "nsgo";
function App() {
	const page = signal(1);
	function Content() {
		const data = computed(async (info) => {
			const p = page();
			await new Promise((resolve) => setTimeout(resolve, 20));
			return "page-" + p + (info.refetching ? "-refetched" : "");
		});
		return <View>
			<Text testID="status">{() => data.loading() ? "refreshing" : "idle"}</Text>
			<Text testID="value">{() => data() ?? ""}</Text>
			<View testID="next" style={{ height: 20 }} onPress={() => page.update((n) => n + 1)} />
			<View testID="reload" style={{ height: 20 }} onPress={() => data.refetch()} />
		</View>;
	}
	return <Loading fallback={<Text testID="fallback">Loading...</Text>}>
		<Content />
	</Loading>;
}
mount(App);`)

	if texts := app.Texts(); !slices.Equal(texts, []string{"Loading..."}) {
		t.Fatalf("initial texts = %q, want [Loading...]", texts)
	}

	app.FastForward(25 * time.Millisecond)
	app.WaitFor("text:page-1", time.Second)
	if app.Exists("id:fallback") || app.Find("id:status").Text != "idle" {
		t.Fatalf("after first load: texts = %q", app.Texts())
	}

	app.Press("id:next")
	if app.Exists("id:fallback") || app.Find("id:status").Text != "refreshing" || app.Find("id:value").Text != "page-1" {
		t.Fatalf("while changing page: texts = %q", app.Texts())
	}
	app.FastForward(25 * time.Millisecond)
	app.WaitFor("text:page-2", time.Second)

	app.Press("id:reload")
	if app.Exists("id:fallback") || app.Find("id:status").Text != "refreshing" || app.Find("id:value").Text != "page-2" {
		t.Fatalf("while refetching: texts = %q", app.Texts())
	}
	app.FastForward(25 * time.Millisecond)
	app.WaitFor("text:page-2-refetched", time.Second)
}

// TestSandboxedReactivity verifies linkedSignal, async computed, and <Loading>
// inside a default sandbox (moejs on native, opaque-origin isolated iframe on web).
func TestSandboxedReactivity(t *testing.T) {
	p := verified(t, `import { computed, linkedSignal, Loading, mount, signal, Text, View } from "nsgo";
function App() {
	const items = signal("alpha,beta");
	const pick = linkedSignal(() => items().split(",")[0]);

	function Panel() {
		const fetched = computed(async (info) => {
			const cur = pick();
			await new Promise((resolve) => setTimeout(resolve, 20));
			return cur + (info.refetching ? "!" : "");
		});
		return <View>
			<Text testID="pick">{pick}</Text>
			<Text testID="fetched">{() => fetched() + "|" + fetched.state()}</Text>
			<View testID="edit" style={{ height: 20 }} onPress={() => pick.set("custom")} />
			<View testID="changeSrc" style={{ height: 20 }} onPress={() => items.set("alpha,gamma")} />
			<View testID="refetch" style={{ height: 20 }} onPress={() => fetched.refetch()} />
		</View>;
	}

	return <Loading fallback={<Text testID="fb">sandbox-loading</Text>}>
		<Panel />
	</Loading>;
}
mount(App);`, nsgopkg.Capabilities{})

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tsx.View{Package: p}
	})

	app.WaitFor("id:fb", 5*time.Second)
	if app.Exists("id:pick") {
		t.Fatalf("sandbox content should be hidden during first load: %q", app.Texts())
	}

	app.FastForward(30 * time.Millisecond)
	app.WaitFor("text:alpha|ready", 5*time.Second)
	if app.Exists("id:fb") || app.Find("id:pick").Text != "alpha" {
		t.Fatalf("after sandbox first load: %q", app.Texts())
	}

	// Local override via linkedSignal triggers async computed refresh while staying revealed.
	app.Press("id:edit")
	app.WaitFor("text:custom", 5*time.Second)
	if app.Exists("id:fb") {
		t.Fatalf("fallback reappeared during sandbox refresh")
	}
	app.FastForward(30 * time.Millisecond)
	app.WaitFor("text:custom|ready", 5*time.Second)

	// Changing source resets linkedSignal even though fn returns "alpha" again.
	app.Press("id:changeSrc")
	app.WaitFor("text:alpha", 5*time.Second)
	app.FastForward(30 * time.Millisecond)
	app.WaitFor("text:alpha|ready", 5*time.Second)

	// Refetch passes info.refetching === true.
	app.Press("id:refetch")
	app.FastForward(30 * time.Millisecond)
	app.WaitFor("text:alpha!|ready", 5*time.Second)
}
