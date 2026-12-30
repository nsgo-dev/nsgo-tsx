package js

import (
	"reflect"
	"runtime"
	"strconv"
	"testing"
)

// holey is how many elements the arrays below lack: enough that Go's slice of them would take 512 MB.
const holey = 1 << 25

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

// caught is what converting value throws in JavaScript, by name.
func caught(t *testing.T, r *Runtime, convert func(v Value)) string {
	t.Helper()
	if err := r.Set("convert", func(call FunctionCall) Value { convert(call.Arguments[0]); return Undefined() }); err != nil {
		t.Fatal(err)
	}
	return run(t, r, `(() => { try { convert(value); return "converted"; } catch (e) { return e.name; } })()`).String()
}

func TestConvertingRefusesArraysOfMissingElements(t *testing.T) {
	conversions := map[string]func(r *Runtime, v Value){
		"Export": func(_ *Runtime, v Value) { v.Export() },
		"ExportTo": func(r *Runtime, v Value) {
			if err := r.ExportTo(v, new([]float64)); err != nil {
				panic(err)
			}
		},
		"Items": func(_ *Runtime, v Value) { v.(*Object).Items() },
	}
	for _, test := range []struct{ name, source string }{
		{"length", `globalThis.value = []; value.length = ` + strconv.Itoa(holey)},
		{"last element", `globalThis.value = [1, 2]; value[` + strconv.Itoa(holey) + `] = 3`},
		{"grown", `globalThis.value = [1, 2, 3]; value.length = ` + strconv.Itoa(holey)},
	} {
		for name, convert := range conversions {
			t.Run(test.name+" "+name, func(t *testing.T) {
				r := newRuntime(t)
				run(t, r, test.source)
				allocates(t, 100<<20, func() {
					if got := caught(t, r, func(v Value) { convert(r, v) }); got != "RangeError" {
						t.Errorf("got %s, want RangeError", got)
					}
				})
			})
		}
	}
	for _, test := range []struct{ name, source string }{
		{"nested", `const a = []; a.length = 1 << 19; globalThis.value = { list: [a, a.slice(), a.slice(), a.slice(), a.slice()] }`},
		{"nested values", `globalThis.value = Array.from({ length: 64 }, () => { const a = []; a.length = 1 << 19; return a; })`},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRuntime(t)
			run(t, r, test.source)
			allocates(t, 200<<20, func() {
				if got := caught(t, r, func(v Value) { v.Export() }); got != "RangeError" {
					t.Errorf("got %s, want RangeError", got)
				}
			})
		})
	}
	t.Run("array-like", func(t *testing.T) {
		r := newRuntime(t)
		run(t, r, `globalThis.value = { length: 2 ** 40, 0: 1 }`)
		allocates(t, 200<<20, func() {
			if got := caught(t, r, func(v Value) { conversions["ExportTo"](r, v) }); got != "RangeError" {
				t.Errorf("got %s, want RangeError", got)
			}
		})
	})
}

func TestConvertingKeepsArraysThatFit(t *testing.T) {
	r := newRuntime(t)
	v := run(t, r, `const sparse = [1, , 3]; sparse.length = 5;
const shared = [1]; ({ sparse, empty: [], dense: Array.from({ length: 100000 }, (_, i) => i), nested: [[1, [2]], shared, shared], wide: Object.assign([], { length: 1000 }) })`)
	got := v.Export().(map[string]any)
	if want := []any{int64(1), nil, int64(3), nil, nil}; !reflect.DeepEqual(got["sparse"], want) {
		t.Errorf("sparse = %#v, want %#v", got["sparse"], want)
	}
	if e, ok := got["empty"].([]any); !ok || e == nil || len(e) != 0 {
		t.Errorf("empty = %#v", got["empty"])
	}
	dense := got["dense"].([]any)
	if len(dense) != 100000 || dense[99999] != int64(99999) {
		t.Errorf("dense has %d elements, the last %v", len(dense), dense[len(dense)-1])
	}
	if want := []any{[]any{int64(1), []any{int64(2)}}, []any{int64(1)}, []any{int64(1)}}; !reflect.DeepEqual(got["nested"], want) {
		t.Errorf("nested = %#v", got["nested"])
	}
	if n := len(got["wide"].([]any)); n != 1000 {
		t.Errorf("wide has %d elements", n)
	}
	var floats []float64
	if err := r.ExportTo(run(t, r, `[1, 2.5, 3]`), &floats); err != nil || !reflect.DeepEqual(floats, []float64{1, 2.5, 3}) {
		t.Errorf("floats = %v, %v", floats, err)
	}
	floats = nil
	if err := r.ExportTo(run(t, r, `({ length: 2, 0: 4, 1: 5 })`), &floats); err != nil || !reflect.DeepEqual(floats, []float64{4, 5}) {
		t.Errorf("array-like = %v, %v", floats, err)
	}
	items := run(t, r, `[7, , undefined]`).(*Object).Items()
	if len(items) != 3 || items[0].ToInteger() != 7 || items[1] != nil || !IsUndefined(items[2]) {
		t.Errorf("items = %v", items)
	}
	if items := run(t, r, `[]`).(*Object).Items(); items == nil || len(items) != 0 {
		t.Errorf("items of an empty array = %#v", items)
	}
}
