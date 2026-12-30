//go:build !js

package tsx

import (
	"errors"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// eachDoc is one runtime with a view holding an Each over a signal list, so a
// test can leave rows waiting, ask for them and change the list by hand:
// nsgotest makes every view at once, so here only the test's own asks build a
// row.
type eachDoc struct {
	t      *testing.T
	r      *runtime
	parent *node
	extras *js.Object
}

// eachPrelude is the list and the row builder the tests below share: 100 text
// rows keyed by their number, each with a signal of its own that its text
// shows.
const eachPrelude = `
	const { signal } = require("nsgo");
	const { each, element, text, append } = require("nsgo:rt");
	let built = 0;
	const items = signal(Array.from({ length: 100 }, (_, i) => i));
	const on = signal(true);
	const states = [];
	const out = each(() => items(), (i) => {
		built++;
		const n = i();
		const on = signal(false);
		states[n] = on;
		const row = element("text");
		append(row, () => "row " + n + (on() ? " on" : " off"));
		return row;
	}, (i) => i);
`

// newEachDoc runs source in a fresh runtime, puts what its Each shows in a
// view, and returns the runtime with that view.
func newEachDoc(t *testing.T, source string) *eachDoc {
	t.Helper()
	return newEachDocWithLimit(t, source, 0)
}

// newEachDocWithLimit is newEachDoc with the runtime's node quota set to nodes
// when nodes is more than 0.
func newEachDocWithLimit(t *testing.T, source string, nodes int) *eachDoc {
	t.Helper()
	d := &eachDoc{t: t}
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		r.sandbox = &sandboxed{}
		r.limits.Nodes = nodes
		r.vm.Set("capture", r.function(func(call js.FunctionCall) js.Value {
			d.r, d.extras = r, arg(call, 0).(*js.Object)
			return js.Undefined()
		}))
		if _, err := r.vm.RunString(source + "\ncapture({ items, out, built, rowsBuilt: () => built, states, on });"); err != nil {
			t.Fatalf("each app: %v", err)
		}
		d.parent = r.newElement("view")
		r.insertValue(d.parent, d.extras.Get("out"), nil)
		// Mount in a short Scroll with ViewPacing so core keeps distant rows
		// past eagerRows waiting as placeholders until the test builds them.
		return core.Scroll{
			Style:    core.Style{Height: core.Pt(100)},
			Children: []core.Node{d.parent.elem},
		}
	}, nsgotest.ViewPacing())
	return d
}

// nodes is the each's array as nodes now.
func (d *eachDoc) nodes() []*node {
	t := d.r.arrayItems(d.r.call(d.extras.Get("out")))
	out := make([]*node, len(t))
	for i, v := range t {
		out[i] = d.r.nodeOf(v)
	}
	return out
}

// build asks for row i, as culling does when it comes near the viewport.
func (d *eachDoc) build(i int) {
	w, _ := d.nodes()[i].props.(*row)
	if w == nil || w.waiting == nil {
		d.t.Fatalf("row %d is not waiting", i)
	}
	d.r.buildRow(w)
}

// setItems sets the list to n items, key i from f(i).
func (d *eachDoc) setItems(f func(i int) int, n int) {
	vals := make([]any, n)
	for i := range vals {
		vals[i] = d.r.vm.ToValue(f(i))
	}
	d.r.call(d.extras.Get("items").(*js.Object).Get("set"), d.r.vm.NewArray(vals...))
}

// setList sets the list to the first n rows.
func (d *eachDoc) setList(n int) { d.setItems(func(i int) int { return i }, n) }

// moveToFront sets the list to row key first, then the rest in order.
func (d *eachDoc) moveToFront(first int) {
	d.setItems(func(i int) int {
		if i == 0 {
			return first
		}
		if i <= first {
			return i - 1
		}
		return i
	}, 100)
}

// rowsBuilt is how many times the each ran its render, counted now.
func (d *eachDoc) rowsBuilt() int {
	return int(d.r.call(d.extras.Get("rowsBuilt")).ToInteger())
}

// count is how many of parent's children are n.
func (d *eachDoc) count(n *node) int {
	c := 0
	for _, x := range d.parent.children {
		if x == n {
			c++
		}
	}
	return c
}

// index is where n sits among parent's children, or -1.
func (d *eachDoc) index(n *node) int {
	for i, x := range d.parent.children {
		if x == n {
			return i
		}
	}
	return -1
}

// duplicates is how many children appear more than once.
func (d *eachDoc) duplicates() int {
	seen := map[*node]bool{}
	n := 0
	for _, c := range d.parent.children {
		if seen[c] {
			n++
		}
		seen[c] = true
	}
	return n
}

// textOf is the raw text under n.
func textOf(n *node) string {
	var b strings.Builder
	var walk func(*node)
	walk = func(n *node) {
		if raw, ok := n.props.(*rawText); ok {
			b.WriteString(raw.text)
			return
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// TestEachShrinksAfterARowBuildsLate holds the parent's children to the list
// when rows were built late and the list then drops them, grows and shrinks
// again: the reconcile after a late build must leave no stale row behind.
func TestEachShrinksAfterARowBuildsLate(t *testing.T) {
	d := newEachDoc(t, eachPrelude)
	for _, i := range []int{40, 41, 42} {
		d.build(i)
	}
	for _, n := range []int{40, 50, 60, 10} {
		d.setList(n)
		if got := len(d.parent.children); got != n {
			t.Fatalf("after the list became %d rows the parent has %d children, want %d", n, got, n)
		}
		if got := d.duplicates(); got != 0 {
			t.Fatalf("after the list became %d rows, %d children appear twice", n, got)
		}
		if got := len(d.nodes()); got != n {
			t.Fatalf("the each shows %d rows, want %d", got, n)
		}
	}
}

// TestEachMovesABuiltLateRow checks a row built late that the list then moves
// to the front: it comes once, at its new place, and the each's array agrees.
func TestEachMovesABuiltLateRow(t *testing.T) {
	d := newEachDoc(t, eachPrelude)
	late := d.nodes()[40]
	d.build(40)
	built := d.nodes()[40]
	if built == late {
		t.Fatal("row 40 is still its placeholder after it was built")
	}
	if got := d.parent.children[40]; got != built {
		t.Fatal("row 40 is not the row built late after it was built")
	}
	if got := textOf(built); got != "row 40 off" {
		t.Errorf("row 40 shows %q, want \"row 40 off\"", got)
	}
	if got := d.count(built); got != 1 {
		t.Fatalf("the row built late appears %d times after it was built, want 1", got)
	}
	d.moveToFront(40)
	if got := len(d.parent.children); got != 100 {
		t.Fatalf("after the move the parent has %d children, want 100", got)
	}
	if got := d.duplicates(); got != 0 {
		t.Fatalf("%d children appear twice after the move", got)
	}
	if got := d.count(built); got != 1 {
		t.Fatalf("the row built late appears %d times after the move, want 1", got)
	}
	if got := d.index(built); got != 0 {
		t.Errorf("the row built late is at %d after the move, want 0", got)
	}
	if got := d.nodes()[0]; got != built {
		t.Error("the each has another node for the row built late")
	}
}

// TestEachTogglesAnIfRowBuiltLate checks a row whose root is an <If> that
// culling builds after the others: switching its branch keeps it in its place
// and not at the end of the list.
func TestEachTogglesAnIfRowBuiltLate(t *testing.T) {
	d := newEachDoc(t, `
	const { signal } = require("nsgo");
	const { each, cond, element, text, append } = require("nsgo:rt");
	let built = 0;
	const items = signal(Array.from({ length: 100 }, (_, i) => i));
	const on = signal(true);
	const states = [];
	const out = each(() => items(), (i) => {
		built++;
		return cond(() => on(),
			() => { const v = element("text"); append(v, text("on " + i())); return v; },
			() => { const v = element("text"); append(v, text("off " + i())); return v; });
	}, (i) => i);
`)
	d.build(40)
	if got := len(d.parent.children); got != 100 {
		t.Fatalf("after the row built late the parent has %d children, want 100", got)
	}
	on := d.parent.children[40]
	if got := textOf(on); got != "on 40" {
		t.Fatalf("row 40 shows %q before the toggle, want \"on 40\"", got)
	}
	d.r.call(d.extras.Get("on").(*js.Object).Get("set"), d.r.vm.ToValue(false))
	if got := len(d.parent.children); got != 100 {
		t.Fatalf("after the toggle the parent has %d children, want 100", got)
	}
	off := d.parent.children[40]
	if off == on {
		t.Fatal("the row kept its branch after the toggle")
	}
	if got := textOf(off); got != "off 40" {
		t.Errorf("after the toggle row 40 shows %q, want \"off 40\"", got)
	}
	if got := d.count(on); got != 0 {
		t.Errorf("the old branch appears %d times after the toggle, want 0", got)
	}
}

// TestEachMovesAWaitingRow checks a row left waiting: the list moves it above
// row 32, and a waiting row the list drops leaves the parent through
// disposeRow.
func TestEachMovesAWaitingRow(t *testing.T) {
	d := newEachDoc(t, eachPrelude)
	waiting := d.nodes()[80]
	if _, ok := waiting.props.(*row); !ok {
		t.Fatal("row 80 is not waiting")
	}
	d.moveToFront(80)
	if got := len(d.parent.children); got != 100 {
		t.Fatalf("after the move the parent has %d children, want 100", got)
	}
	if got := d.count(waiting); got != 1 {
		t.Fatalf("the waiting row appears %d times after the move, want 1", got)
	}
	if got := d.index(waiting); got != 0 {
		t.Errorf("the waiting row is at %d after the move, want 0", got)
	}
	d.setList(50)
	if got := len(d.parent.children); got != 50 {
		t.Fatalf("after the list became 50 rows the parent has %d children, want 50", got)
	}
	if got := d.count(waiting); got != 0 {
		t.Errorf("the dropped waiting row still appears %d times", got)
	}
}

// TestEachClearsAndRestoresTheList checks a list the app empties and fills
// again, as a search that matches nothing and is then cleared does.
func TestEachClearsAndRestoresTheList(t *testing.T) {
	d := newEachDoc(t, eachPrelude)
	d.setList(0)
	if got := len(d.parent.children); got != 0 {
		t.Fatalf("after the list emptied the parent has %d children, want 0", got)
	}
	if got := len(d.nodes()); got != 0 {
		t.Fatalf("the emptied each shows %d rows, want 0", got)
	}
	before := d.rowsBuilt()
	d.setList(100)
	if got := len(d.parent.children); got != 100 {
		t.Fatalf("after the list came back the parent has %d children, want 100", got)
	}
	if got := d.duplicates(); got != 0 {
		t.Fatalf("%d children appear twice after the list came back", got)
	}
	if got := d.rowsBuilt() - before; got != eagerRows {
		t.Errorf("the each rendered %d rows when the list came back, want its first %d", got, eagerRows)
	}
}

// TestEachKeepsABuiltRowsState checks a row that keeps state of its own: the
// list moving it away and back neither builds it again nor loses what it
// shows.
func TestEachKeepsABuiltRowsState(t *testing.T) {
	d := newEachDoc(t, eachPrelude)
	d.build(40)
	row := d.parent.children[40]
	if got := textOf(row); got != "row 40 off" {
		t.Fatalf("row 40 shows %q, want \"row 40 off\"", got)
	}
	state, ok := d.extras.Get("states").(*js.Object).Get("40").(*js.Object)
	if !ok {
		t.Fatal("row 40 has no state")
	}
	d.r.call(state.Get("set"), d.r.vm.ToValue(true))
	if got := textOf(row); got != "row 40 on" {
		t.Fatalf("row 40 shows %q after its state changed, want \"row 40 on\"", got)
	}
	before := d.rowsBuilt()
	d.moveToFront(40)
	d.setList(100)
	if after := d.rowsBuilt(); after != before {
		t.Errorf("the each rendered %d more rows when the list moved, want none", after-before)
	}
	if got := d.count(row); got != 1 {
		t.Fatalf("the row appears %d times after the list moved, want 1", got)
	}
	if got := textOf(row); got != "row 40 on" {
		t.Errorf("row 40 shows %q after the list moved, want \"row 40 on\"", got)
	}
}

// TestEachCountsPlaceholdersInTheNodeQuota checks a sandboxed app: a row's
// placeholder counts against Limits.Nodes as its element would, so an Each of
// 100 rows stops at a quota of 50.
func TestEachCountsPlaceholdersInTheNodeQuota(t *testing.T) {
	var nodes int
	var stopped error
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		r := newRuntime(cx)
		r.sandbox = &sandboxed{}
		r.limits.Nodes = 50
		func() {
			defer func() { _ = recover() }()
			_, _ = r.vm.RunString(eachPrelude)
		}()
		nodes, stopped = r.sandbox.nodes, r.stoppedErr()
		return core.View{}
	})
	if stopped == nil {
		t.Fatalf("the runtime was not stopped with %d nodes counted, want a node quota error", nodes)
	}
	var quota *core.Error
	if !errors.As(stopped, &quota) || quota.Code != core.CodeQuotaExceeded || quota.Resource != "nodes" {
		t.Fatalf("the runtime stopped with %v, want a node quota error", stopped)
	}
	if nodes < 50 {
		t.Errorf("the runtime counted %d nodes, want at least 50", nodes)
	}
}

// TestEachCountsLateBuiltRowsOnce checks the node quota of rows built late:
// each placeholder's count goes when the placeholder does, so the runtime's
// count is the number of live nodes, and a quota just over 100 nodes holds.
func TestEachCountsLateBuiltRowsOnce(t *testing.T) {
	d := newEachDocWithLimit(t, eachPrelude, 105)
	for i := 40; i < 45; i++ {
		d.build(i)
	}
	d.r.newCoreElement(d.r.cx, core.View{})
	if err := d.r.stoppedErr(); err != nil {
		t.Fatalf("the runtime stopped at %d counted nodes, want no stop with a quota of 105: %v", d.r.sandbox.nodes, err)
	}
	// The view holding the each, 100 rows (32 built, 68 placeholders) and the one view left over.
	if got := d.r.sandbox.nodes; got != 102 {
		t.Errorf("the runtime counted %d nodes, want 102", got)
	}
}

// TestEachBuildsALateRowAtAFullQuota checks a row built late under a quota its live nodes fill exactly: the placeholder's count goes before the row's comes, so building the row does not pass the quota.
func TestEachBuildsALateRowAtAFullQuota(t *testing.T) {
	// The view holding the each and 100 rows (32 built, 68 placeholders).
	d := newEachDocWithLimit(t, eachPrelude, 101)
	d.build(40)
	if err := d.r.stoppedErr(); err != nil {
		t.Fatalf("the runtime stopped building a row at a full quota of 101: %v", err)
	}
	if got := d.r.sandbox.nodes; got != 101 {
		t.Errorf("the runtime counted %d nodes, want 101", got)
	}
}

// TestEachCountsWaitingRowsOutOfTheListOnce checks the node quota of waiting
// rows the list drops: disposeRow takes each placeholder's count back once,
// through the row's own scope.
func TestEachCountsWaitingRowsOutOfTheListOnce(t *testing.T) {
	d := newEachDocWithLimit(t, eachPrelude, 200)
	d.setList(40)
	if err := d.r.stoppedErr(); err != nil {
		t.Fatalf("the runtime stopped at %d counted nodes, want no stop: %v", d.r.sandbox.nodes, err)
	}
	// The view holding the each, 32 rows built and 8 placeholders.
	if got, want := d.r.sandbox.nodes, 1+40; got != want {
		t.Errorf("the runtime counted %d nodes, want %d", got, want)
	}
}

// TestEachSurvivesARowRenderThatDropsItsOwnRow checks a row whose render sets
// the list and drops the row itself: its placeholder leaves with the row, and
// the row the render built goes on without a parent to remove it from.
func TestEachSurvivesARowRenderThatDropsItsOwnRow(t *testing.T) {
	d := newEachDoc(t, `
	const { signal } = require("nsgo");
	const { each, element, text, append } = require("nsgo:rt");
	let built = 0;
	const items = signal(Array.from({ length: 100 }, (_, i) => i));
	const states = [];
	const on = signal(true);
	const out = each(() => items(), (i) => {
		built++;
		const n = i();
		const row = element("text");
		append(row, text("row " + n));
		if (n === 40) {
			items.set(Array.from({ length: 40 }, (_, k) => k));
		}
		return row;
	}, (i) => i);
`)
	d.build(40)
	if got := len(d.parent.children); got != 40 {
		t.Fatalf("after the row dropped its own row the parent has %d children, want 40", got)
	}
	if got := len(d.nodes()); got != 40 {
		t.Fatalf("the each shows %d rows, want 40", got)
	}
}
