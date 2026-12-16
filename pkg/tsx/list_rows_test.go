package tsx_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"
)

// A list of rows rebuilt as copies with the same keys keeps every cell it
// made: the live cells' keys match the new rows' keys, and keyExtractor is
// read for the live rows only, never for all 10,000.
func TestListKeyExtractorKeepsRowsWhenItemsAreCopies(t *testing.T) {
	app := run(t, `import { computed, mount, signal, List, Text, View } from "nsgo";
let calls = 0;
const items = signal(Array.from({ length: 10000 }, (_, i) => ({ id: i, label: "row " + i })));
const version = signal(0), shown = signal("");
function App() {
	const rows = computed(() => items().map((it) => ({ id: it.id, label: it.label + "#" + version() })));
	return <View style={{ width: 400, height: 400 }}>
		<List each={rows()} keyExtractor={(it) => { calls += 1; return String(it.id); }} estimatedItemSize={20} style={{ height: 300 }}>
			{(item) => <View testID={"row-" + item().id}><Text>{() => item().label}</Text></View>}
		</List>
		<Text testID="bump" onPress={() => version.update((v) => v + 1)}>bump</Text>
		<Text testID="show" onPress={() => shown.set(String(calls))}>show</Text>
		<Text testID="calls">{() => shown()}</Text>
	</View>;
}
mount(App);`)
	before := map[string]uint32{}
	for i := range 10 {
		id := fmt.Sprintf("row-%d", i)
		before[id] = uint32(app.Find("id:" + id).ID)
	}
	app.Press("show")
	app.Settle()
	mountCalls := app.Find("id:calls").Text
	if n := atoi(t, mountCalls); n >= 100 {
		t.Fatalf("mount read %d keys for 10,000 rows", n)
	}
	app.Press("bump")
	app.WaitFor("text:row 0#1", time.Second)
	for id, want := range before {
		if got := uint32(app.Find("id:" + id).ID); got != want {
			t.Fatalf("%s was built again: view %d -> %d", id, want, got)
		}
	}
	app.Press("show")
	app.Settle()
	if got := app.Find("id:calls").Text; got == mountCalls {
		t.Fatalf("the update read no key (still %s)", got)
	}
}

// A list of a million rows reversed splices its rows by position: the
// probe reads the window around the live cells, not the million.
func TestListKeyExtractorSplicesAMillionRowsByPosition(t *testing.T) {
	app := run(t, `import { computed, mount, signal, List, Text, View } from "nsgo";
let calls = 0;
const reversed = signal(false), shown = signal("");
const order = computed(() => {
	const n = 1000000;
	return reversed() ? Array.from({ length: n }, (_, i) => n - 1 - i) : Array.from({ length: n }, (_, i) => i);
});
function App() {
	return <View style={{ width: 400, height: 400 }}>
		<List each={order()} keyExtractor={(it) => { calls += 1; return String(it); }} estimatedItemSize={20} style={{ height: 300 }}>
			{(item) => <Text>{() => "row " + item()}</Text>}
		</List>
		<Text testID="reverse" onPress={() => reversed.set(true)}>reverse</Text>
		<Text testID="show" onPress={() => shown.set(String(calls))}>show</Text>
		<Text testID="calls">{() => shown()}</Text>
	</View>;
}
mount(App);`)
	if !app.Exists("text:row 0") {
		t.Fatalf("rows at mount: %q", app.Texts())
	}
	app.Press("show")
	app.Settle()
	mountCalls := atoi(t, app.Find("id:calls").Text)
	if mountCalls >= 100 {
		t.Fatalf("mount read %d keys for 1,000,000 rows", mountCalls)
	}
	app.Press("reverse")
	app.WaitFor("text:row 999999", time.Second)
	if app.Exists("text:row 0") {
		t.Fatalf("an old row still shows: %q", app.Texts())
	}
	app.Press("show")
	app.Settle()
	total := atoi(t, app.Find("id:calls").Text)
	if total-mountCalls >= 1000 {
		t.Fatalf("reversing read %d keys", total-mountCalls)
	}
}

// A list reads its items array as its rows show: of 10,000 elements behind
// getters, mounting reads only those of the rows it shows, and a row whose
// array shrank in place keeps its last item.
func TestListReadsItemsAsRowsShow(t *testing.T) {
	app := run(t, `import { mount, signal, List, Text, View } from "nsgo";
let reads = 0;
const items = [];
for (let i = 0; i < 10000; i++) Object.defineProperty(items, i, { get() { reads += 1; return { id: i }; }, configurable: true, enumerable: true });
const tick = signal(0), shown = signal("");
function App() {
	return <View style={{ width: 400, height: 400 }}>
		<List each={items} estimatedItemSize={20} style={{ height: 100 }}>
			{(item) => <Text>{() => "row " + item().id + (tick() ? "!" : "")}</Text>}
		</List>
		<Text testID="shrink" onPress={() => { items.length = 0; tick.set(1); }}>shrink</Text>
		<Text testID="show" onPress={() => shown.set(String(reads))}>show</Text>
		<Text testID="reads">{() => shown()}</Text>
	</View>;
}
mount(App);`)
	if !app.Exists("text:row 0") {
		t.Fatalf("rows at mount: %q", app.Texts())
	}
	app.Press("show")
	app.Settle()
	if n := atoi(t, app.Find("id:reads").Text); n >= 1000 {
		t.Fatalf("mount read %d of 10,000 items", n)
	}
	app.Press("shrink")
	app.WaitFor("text:row 0!", time.Second)
}

// A base list of objects without keyExtractor keys each row by its item, so
// the row a tap chose stays chosen: reading a row's item twice gives the
// same item while the array is the same.
func TestBaseListKeepsATappedRowOfObjectsChosen(t *testing.T) {
	app := run(t, `import { mount, Text } from "nsgo";
import { List } from "nsgo/base";
const fruits = [{ name: "Apple" }, { name: "Banana" }, { name: "Cherry" }];
function App() {
	return <List each={fruits} tapSelects defaultSelected={[]} rowLabel={(f) => f.name} estimatedItemSize={30} style={{ height: 300 }}>
		{(f) => <Text>{() => f().name}</Text>}
	</List>;
}
mount(App);`)
	app.Press("label:Banana")
	app.Settle()
	if !app.Find("label:Banana").Props.Selected {
		t.Fatal("the tapped row is not chosen")
	}
	if app.Find("label:Apple").Props.Selected {
		t.Fatal("a row the tap left is chosen")
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatalf("not a number: %q", s)
	}
	return n
}
