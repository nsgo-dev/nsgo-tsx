//go:build !js

package js

import (
	"errors"
	"testing"
)

func TestSetMemoryLimitBuiltinGuards(t *testing.T) {
	errQuota := errors.New("memory quota exceeded")

	t.Run("ordinary runtime does not install memory wrappers", func(t *testing.T) {
		r := New()
		if r.memBuiltins.installed {
			t.Fatal("memBuiltins should not be installed without SetMemoryLimit")
		}
	})

	t.Run("uncatchable interrupt on built-ins past limit", func(t *testing.T) {
		for _, src := range []string{
			`try { new ArrayBuffer(2 * 1024 * 1024); } catch (_) {}`,
			`try { new Uint8Array(2 * 1024 * 1024); } catch (_) {}`,
			`try { new Array(200_000); } catch (_) {}`,
			`try { "x".repeat(2 * 1024 * 1024); } catch (_) {}`,
			`try { "x".padStart(2 * 1024 * 1024); } catch (_) {}`,
			`try { new Array(1000).fill(new Array(1000).fill(0)).flat(); } catch (_) {}`,
		} {
			r := New()
			SetMemoryLimit(r, 1<<20, func() error { return errQuota })
			_, err := r.RunString(src)
			var ie *InterruptedError
			if !errors.As(err, &ie) || !errors.Is(err, errQuota) {
				t.Errorf("%s: got %v, want InterruptedError(%v)", src, err, errQuota)
			}
		}
	})

	t.Run("standard RangeErrors remain catchable", func(t *testing.T) {
		r := New()
		SetMemoryLimit(r, 1<<20, func() error { return errQuota })
		v, err := r.RunString(`[
			(() => { try { new ArrayBuffer(-1); } catch (e) { return e.name; } })(),
			(() => { try { new Uint8Array(-1); } catch (e) { return e.name; } })(),
			(() => { try { new Array(-1); } catch (e) { return e.name; } })(),
			(() => { try { new Array(2 ** 32); } catch (e) { return e.name; } })(),
			(() => { try { "x".repeat(-1); } catch (e) { return e.name; } })(),
			(() => { try { "x".repeat(Infinity); } catch (e) { return e.name; } })(),
		].join(",")`)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		const want = "RangeError,RangeError,RangeError,RangeError,RangeError,RangeError"
		if got := v.String(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("garbage loop within budget succeeds in one call", func(t *testing.T) {
		r := New()
		SetMemoryLimit(r, 16<<20, func() error { return errQuota })
		v, err := r.RunString(`let sum = 0; for (let i = 0; i < 64; i++) { const b = new Uint8Array(512 * 1024); b[0] = i; sum += b[0]; } sum`)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := v.ToInteger(); got != 63*64/2 {
			t.Fatalf("got %d, want %d", got, 63*64/2)
		}
	})

	t.Run("removing memory limit restores unlimited built-ins", func(t *testing.T) {
		r := New()
		SetMemoryLimit(r, 1<<20, func() error { return errQuota })
		SetMemoryLimit(r, 0, nil)
		v, err := r.RunString(`new ArrayBuffer(2 * 1024 * 1024).byteLength`)
		if err != nil {
			t.Fatalf("unexpected error after removing limit: %v", err)
		}
		if got := v.ToInteger(); got != 2*1024*1024 {
			t.Fatalf("got %d, want %d", got, 2*1024*1024)
		}
	})
}

func TestConvertingHoldsToTheMemoryLimit(t *testing.T) {
	for _, test := range []struct{ name, source, want string }{
		{"dense", `globalThis.value = Array.from({ length: 1 << 18 }, (_, i) => i)`, "converted"},
		{"one array held many times", `const a = Array.from({ length: 1 << 18 }, (_, i) => i); globalThis.value = Array(64).fill(a)`, "converted"},
		{"one text held many times", `const s = "x".repeat(1 << 20); globalThis.value = Array(1000).fill(s)`, "converted"},
		{"arrays that lack a few", `globalThis.value = Array.from({ length: 32 }, () => { const a = []; a.length = 1 << 14; return a; })`, "converted"},
		{"objects made as they are read", `globalThis.value = Object.defineProperty({}, "list", { enumerable: true, get() {
			return Array.from({ length: 64 }, () => ({ get inner() { return Array.from({ length: 1 << 17 }, (_, i) => i); } })); } })`, "RangeError"},
		{"texts made as they are read", `globalThis.value = Array.from({ length: 64 }, (_, i) => ({ get text() { return String(i).repeat(1 << 19); } }))`, "RangeError"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := New()
			SetMemoryLimit(r, 16<<20, func() error { return errors.New("memory quota exceeded") })
			run(t, r, test.source)
			allocates(t, 400<<20, func() {
				if got := caught(t, r, func(v Value) { v.Export() }); got != test.want {
					t.Errorf("got %s, want %s", got, test.want)
				}
			})
			// What one conversion counted is not held against the next.
			if got := caught(t, r, func(Value) { run(t, r, `[1, 2, 3]`).Export() }); got != "converted" {
				t.Errorf("the next conversion: %s", got)
			}
		})
	}
}
