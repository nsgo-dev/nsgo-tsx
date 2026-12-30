package tsx_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// holey makes an array that says it is long enough for Go's slice of its elements to take 512 MB.
const holey = `const holey = () => { const a: any[] = [1]; a.length = 1 << 25; return a; };
`

// allocates fails the test when fn has Go allocate more than limit bytes.
func allocates(t *testing.T, limit uint64, fn func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	if n := after.TotalAlloc - before.TotalAlloc; n > limit {
		t.Errorf("allocated %d MB, want %d at most", n>>20, limit>>20)
	}
}

// TestPluginResultsLackingTheirElements fails a call whose result has far more length than elements, and goes on with the next.
func TestPluginResultsLackingTheirElements(t *testing.T) {
	p := verified(t, holey+`module.exports.list = () => holey();
module.exports.nested = () => ({ rows: [{ list: holey() }] });
module.exports.promised = async () => holey();
module.exports.dense = () => Array.from({ length: 100000 }, (_, i) => i);`, nsgopkg.Capabilities{})
	limits := tsx.DefaultLimits
	limits.CallTotal = 30 * time.Second
	for _, unisolated := range []bool{true, false} {
		if !unisolated && runtime.GOOS != "js" {
			continue
		}
		t.Run(fmt.Sprintf("WebUnisolated=%t", unisolated), func(t *testing.T) {
			var plugin *tsx.Plugin
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				var err error
				if plugin, err = tsx.Load(cx, p, tsx.Sandbox{WebUnisolated: unisolated, Limits: &limits}); err != nil {
					t.Fatal(err)
				}
				return core.View{}
			})
			for _, name := range []string{"list", "nested", "promised"} {
				allocates(t, 200<<20, func() {
					if got, err := callPlugin(t, app, plugin, name); err == nil || !strings.Contains(err.Error(), "lacks too many") {
						t.Errorf("%s = %T, %v, want it refused", name, got, err)
					}
				})
			}
			got, err := callPlugin(t, app, plugin, "dense")
			if list, _ := got.([]any); err != nil || len(list) != 100000 || number(list[99999]) != 99999 {
				t.Errorf("dense = %d elements, %v", len(list), err)
			}
		})
	}
}

// TestViewsTakeOnlyWhatTheirSandboxHasRoomFor refuses lists and counts far past the sandbox's limits with an error a boundary catches.
func TestViewsTakeOnlyWhatTheirSandboxHasRoomFor(t *testing.T) {
	limits := tsx.DefaultLimits
	limits.Nodes, limits.Memory = 1000, 16<<20
	for name, test := range map[string]struct{ element, want string }{
		"children":        {`<View>{holey()}</View>`, "lacks too many"},
		"function child":  {`<View>{() => holey()}</View>`, "lacks too many"},
		"each":            {`<List each={holey()} style={{ height: 40 }}>{(x: any) => <Text>{x}</Text>}</List>`, "lacks too many"},
		"style":           {`<View style={holey()} />`, "lacks too many"},
		"data":            {`<Table columns={[{ key: "a" }]} data={holey()} style={{ height: 40 }} />`, "lacks too many"},
		"rowCount":        {`<Table columns={[{ key: "a" }]} rowCount={1 << 28} style={{ height: 40 }} />`, "rowCount"},
		"dataStart":       {`<Table columns={[{ key: "a" }]} data={[]} dataStart={1 << 28} style={{ height: 40 }} />`, "dataStart"},
		"Rating":          {`<Rating max={1 << 20} />`, "max"},
		"OtpInput":        {`<OtpInput length={1 << 20} />`, "length"},
		"Calendar":        {`<Calendar numberOfMonths={1 << 20} />`, "numberOfMonths"},
		"Pagination":      {`<Pagination page={1} totalPages={1 << 20} visiblePages={1 << 20} />`, "visiblePages"},
		"Masonry":         {`<Masonry count={1 << 20} />`, "count"},
		"Carousel":        {`<Carousel count={1 << 20} />`, "count"},
		"EmojiPicker":     {`<EmojiPicker columns={1 << 20} />`, "columns"},
		"Axis":            {`<Plot data={[{ x: "a", y: 1 }]} x="x" y="y"><PlotAxis placement="left" ticks={1 << 25} /></Plot>`, "ticks"},
		"bandCount":       {`<Plot data={[{ x: "a", y: 1 }]} x="x" y="y" xScale={{ type: "band", bandCount: 1 << 25 }}><PlotAxis placement="bottom" /></Plot>`, "bandCount"},
		"within":          {`<View>{Array.from({ length: 300 }, (_, i) => i + " ")}<Rating max={7} /><Text>shown</Text></View>`, ""},
		"missing element": {`<View>{[1, , "a"]}<Text>shown</Text></View>`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			source := `import { mount, View, Text, List } from "nsgo";
import { DataTable as Table } from "nsgo/base";
import { Plot, PlotAxis } from "nsgo/base/plot";
import { Rating, OtpInput, Calendar, Pagination, Masonry, Carousel, EmojiPicker } from "nsgo/ui";
` + holey + `mount(() => ` + test.element + `);`
			code, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(source)}}, "App.tsx")
			if err != nil {
				t.Fatal(err)
			}
			var failed error
			allocates(t, 400<<20, func() {
				nsgotest.Start(t, func(cx *core.Scope) core.Node {
					return core.Catch{Try: tsx.Sandboxed("App.tsx", code, tsx.Sandbox{Limits: &limits}),
						Fallback: func(_ *core.Scope, err error, _ func()) core.Node { failed = err; return core.Text{Content: "cut"} }}
				})
			})
			if test.want == "" {
				if failed != nil {
					t.Fatalf("failed with %v", failed)
				}
				return
			}
			if failed == nil || !strings.Contains(failed.Error(), test.want) {
				t.Errorf("failed with %v, want %q", failed, test.want)
			}
		})
	}
}
