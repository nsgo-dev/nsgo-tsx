package tsx_test

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type nestedBox struct {
	Children []core.Node
	Slot     core.Node
	RenderFn func() core.Node
	TestID   string
}

func (b nestedBox) Render(*core.Scope) core.Node {
	var children []core.Node
	if b.Slot != nil {
		children = append(children, b.Slot)
	}
	if b.RenderFn != nil {
		children = append(children, b.RenderFn())
	}
	children = append(children, b.Children...)
	return core.View{TestID: b.TestID, Children: children}
}

func init() {
	tsx.Register("app/nested-box", map[string]core.Node{"Box": nestedBox{}})
}

// TestEachInsideGoComponentReusesKeyedRows checks that placing <Each>
// directly inside a Go component's children, slot, or render prop does not
// subscribe the component's lazy getter to the inner list signal and remount
// rows on every update.
func TestEachInsideGoComponentReusesKeyedRows(t *testing.T) {
	const src = `import { mount, signal, Text, View } from "nsgo";
import { Box } from "app/nested-box";

function App() {
	let childBuilds = 0;
	let slotBuilds = 0;
	let fnBuilds = 0;
	const items = signal([
		{ id: "a", label: "a-0" },
		{ id: "b", label: "b-0" },
	]);
	const tick = signal(0);
	const report = signal("");

	function ChildRow(props: { item: () => { id: string; label: string } }) {
		childBuilds++;
		return <Text testID={"child-" + props.item().id}>{props.item().label}</Text>;
	}
	function SlotRow(props: { item: () => { id: string; label: string } }) {
		slotBuilds++;
		return <Text testID={"slot-" + props.item().id}>{props.item().label}</Text>;
	}
	function FnRow(props: { item: () => { id: string; label: string } }) {
		fnBuilds++;
		return <Text testID={"fn-" + props.item().id}>{props.item().label}</Text>;
	}

	return <View>
		<View testID="bump" onPress={() => {
			const n = tick() + 1;
			tick.set(n);
			items.set([
				{ id: "a", label: "a-" + n },
				{ id: "b", label: "b-" + n },
			]);
		}}><Text>bump</Text></View>
		<View testID="append" onPress={() => {
			const n = tick() + 1;
			tick.set(n);
			items.set([
				{ id: "a", label: "a-" + n },
				{ id: "b", label: "b-" + n },
				{ id: "c", label: "c-" + n },
			]);
		}}><Text>append</Text></View>
		<View testID="snap" onPress={() => {
			report.set(childBuilds + "," + slotBuilds + "," + fnBuilds);
		}}><Text>snap</Text></View>
		<Text testID="report">{report}</Text>
		<Box
			testID="box"
			slot={<Each of={items()} key={(it) => it.id}>{(it) => <SlotRow item={it} />}</Each>}
			renderFn={() => <Each of={items()} key={(it) => it.id}>{(it) => <FnRow item={it} />}</Each>}
		>
			<Each of={items()} key={(it) => it.id}>{(it) => <ChildRow item={it} />}</Each>
		</Box>
	</View>;
}
mount(App);`

	app := run(t, src, nsgotest.Size(400, 300))
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "2,2,2" {
		t.Fatalf("initial builds = %q, want 2,2,2", got)
	}

	app.Press("id:bump")
	app.Press("id:bump")
	app.Press("id:bump")
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "2,2,2" {
		t.Fatalf("builds after 3 keyed updates = %q, want 2,2,2", got)
	}
	for _, id := range []string{"id:child-a", "id:slot-a", "id:fn-a"} {
		if got := app.Find(id).Text; got != "a-3" {
			t.Errorf("%s = %q, want a-3", id, got)
		}
	}

	app.Press("id:append")
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "3,3,3" {
		t.Fatalf("builds after appending 1 keyed row = %q, want 3,3,3", got)
	}
	if got := app.Find("id:child-c").Text; got != "c-4" {
		t.Errorf("child-c = %q, want c-4", got)
	}
}

// TestNestedFunctionChildrenSwitchAndDispose checks that isolating returned
// functions preserves row reuse across wrapper components, <If>, and outer
// ternaries, while still disposing and replacing old nodes when the outer
// branch changes.
func TestNestedFunctionChildrenSwitchAndDispose(t *testing.T) {
	const src = `import { mount, signal, Text, View } from "nsgo";
import { Box } from "app/nested-box";

function Wrap(props: { children?: any }) {
	return <View testID="wrap">{props.children}</View>;
}

function App() {
	let builds = 0;
	let outerRuns = 0;
	const show = signal(true);
	const items = signal([
		{ id: "a", label: "a-0" },
		{ id: "b", label: "b-0" },
	]);
	const tick = signal(0);
	const report = signal("");

	function Row(props: { item: () => { id: string; label: string } }) {
		builds++;
		return <Text testID={"row-" + props.item().id}>{props.item().label}</Text>;
	}

	return <View>
		<View testID="bump" onPress={() => {
			const n = tick() + 1;
			tick.set(n);
			items.set([
				{ id: "a", label: "a-" + n },
				{ id: "b", label: "b-" + n },
			]);
		}}><Text>bump</Text></View>
		<View testID="toggle" onPress={() => show.set(!show())}><Text>toggle</Text></View>
		<View testID="snap" onPress={() => report.set(outerRuns + "," + builds)}><Text>snap</Text></View>
		<Text testID="report">{report}</Text>
		<Box testID="box">
			<Wrap>
				{() => {
					outerRuns++;
					return show()
						? <Each of={items()} key={(it) => it.id}>{(it) => <Row item={it} />}</Each>
						: <Text testID="empty">empty</Text>;
				}}
			</Wrap>
		</Box>
	</View>;
}
mount(App);`

	app := run(t, src, nsgotest.Size(400, 300))
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "1,2" {
		t.Fatalf("initial outerRuns,builds = %q, want 1,2", got)
	}

	app.Press("id:bump")
	app.Press("id:bump")
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "1,2" {
		t.Fatalf("after 2 list updates: outerRuns,builds = %q, want 1,2", got)
	}
	if got := app.Find("id:row-a").Text; got != "a-2" {
		t.Fatalf("row-a = %q, want a-2", got)
	}

	// Switching outer branch removes all <Each> rows and renders fallback.
	app.Press("id:toggle")
	if got := len(app.QueryMounted("id:row-a")); got != 0 {
		t.Fatalf("row-a still mounted after hiding: %d", got)
	}
	if got := app.Find("id:empty").Text; got != "empty" {
		t.Fatalf("empty = %q, want empty", got)
	}

	// Switching back mounts fresh rows and removes fallback.
	app.Press("id:toggle")
	if got := len(app.QueryMounted("id:empty")); got != 0 {
		t.Fatalf("empty still mounted after showing again: %d", got)
	}
	if got := app.Find("id:row-a").Text; got != "a-2" {
		t.Fatalf("row-a after re-show = %q, want a-2", got)
	}
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "3,4" {
		t.Fatalf("after hide+show: outerRuns,builds = %q, want 3,4", got)
	}
}

// TestIfAndSingleItemFunctionArrayIsolateInnerEach checks both <If> inside a
// Go component and a single-element dynamic array wrapping a function
// returning <Each>.
func TestIfAndSingleItemFunctionArrayIsolateInnerEach(t *testing.T) {
	const src = `import { mount, signal, Text, View } from "nsgo";
import { Box } from "app/nested-box";

function App() {
	let ifBuilds = 0;
	let arrBuilds = 0;
	const items = signal([
		{ id: "x", label: "x-0" },
		{ id: "y", label: "y-0" },
	]);
	const tick = signal(0);
	const report = signal("");

	function IfRow(props: { item: () => { id: string; label: string } }) {
		ifBuilds++;
		return <Text testID={"if-" + props.item().id}>{props.item().label}</Text>;
	}
	function ArrRow(props: { item: () => { id: string; label: string } }) {
		arrBuilds++;
		return <Text testID={"arr-" + props.item().id}>{props.item().label}</Text>;
	}

	return <View>
		<View testID="bump" onPress={() => {
			const n = tick() + 1;
			tick.set(n);
			items.set([
				{ id: "x", label: "x-" + n },
				{ id: "y", label: "y-" + n },
			]);
		}}><Text>bump</Text></View>
		<View testID="snap" onPress={() => report.set(ifBuilds + "," + arrBuilds)}><Text>snap</Text></View>
		<Text testID="report">{report}</Text>
		<Box testID="box">
			<If when={items().length > 0}>
				<Each of={items()} key={(it) => it.id}>{(it) => <IfRow item={it} />}</Each>
			</If>
		</Box>
		<View testID="arr">
			{[() => <Each of={items()} key={(it) => it.id}>{(it) => <ArrRow item={it} />}</Each>]}
		</View>
	</View>;
}
mount(App);`

	app := run(t, src, nsgotest.Size(400, 300))
	app.Press("id:bump")
	app.Press("id:bump")
	app.Press("id:snap")
	if got := app.Find("id:report").Text; got != "2,2" {
		t.Fatalf("builds after 2 keyed updates = %q, want 2,2", got)
	}
	if got := app.Find("id:if-x").Text; got != "x-2" {
		t.Errorf("if-x = %q, want x-2", got)
	}
	if got := app.Find("id:arr-x").Text; got != "x-2" {
		t.Errorf("arr-x = %q, want x-2", got)
	}
}

// TestDeeplyNestedFunctionChildrenStillErrors checks that splitting nested
// function returns into child render effects preserves the maxDepth guard.
func TestDeeplyNestedFunctionChildrenStillErrors(t *testing.T) {
	const src = `import { ErrorBoundary, mount, Text, View } from "nsgo";
function loop(): any { return loop; }
function App() {
	return <ErrorBoundary fallback={(err: any) => <Text testID="err">{String(err)}</Text>}>
		<View>{loop}</View>
	</ErrorBoundary>;
}
mount(App);`

	app := run(t, src, nsgotest.Size(400, 300))
	if got := app.Find("id:err").Text; !strings.Contains(got, "children nested too deeply") {
		t.Fatalf("error = %q, want substring %q", got, "children nested too deeply")
	}
}
