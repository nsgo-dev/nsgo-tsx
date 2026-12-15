package tsx_test

import (
	"fmt"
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
	var mountCalls int
	fmt.Sscanf(app.Find("id:calls").Text, "%d", &mountCalls)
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
	var total int
	fmt.Sscanf(app.Find("id:calls").Text, "%d", &total)
	if total-mountCalls >= 1000 {
		t.Fatalf("reversing read %d keys", total-mountCalls)
	}
}
