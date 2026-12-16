package tsx

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"
	"github.com/nsgo-dev/nsgo-tsx/internal/woff"
)

// registerFont is `registerFont(source)`: a font the app registers while
// it runs, from its TrueType, OpenType, WOFF or WOFF2 data, or the URL of
// a file (asset:/..., or one on the network, read as fetch reads it),
// resolving with { family }, the family name text is laid out with.
func (r *runtime) registerFont(call js.FunctionCall) js.Value {
	p, resolve, reject := r.newPromise()
	source := arg(call, 0)
	if target, ok := source.Export().(string); ok {
		// The font registers under the deadline of what called registerFont, and not at all once that passed, as fetch's answer does (deadline.go): registering changes how the whole process draws text.
		resume := r.resumer()
		r.fetchFont(target, func(data []byte, err error) {
			resume(func() { r.settleFont(resolve, reject, data, err) })
		})
		return r.vm.ToValue(p)
	}
	data := bytesOf(source)
	if data == nil {
		_ = reject(r.goError(&JSError{Name: "TypeError", Message: "registerFont: the source must be a URL string or a Uint8Array"}))
		return r.vm.ToValue(p)
	}
	r.settleFont(resolve, reject, data, nil)
	return r.vm.ToValue(p)
}

// fetchFont reads target as fetch reads it, counting it against the
// sandbox's limits, and gives the bytes it held.
func (r *runtime) fetchFont(target string, done func([]byte, error)) {
	if r.sandbox != nil {
		if err := r.fetchAllowed(target, "GET", 0); err != nil {
			done(nil, err)
			return
		}
		r.sandbox.requests++
	}
	opts := fetchOptions{redirect: "follow", fetcher: fetcherKey.Use(r.cx), body: r.limits.Body}
	if r.sandbox == nil {
		opts.body = 0
	}
	var ctx context.Context
	var cancel context.CancelFunc
	r.cx.Run(func() { ctx, cancel = context.WithCancel(r.cx.Context()) })
	opts.check = r.fetchCheck(ctx)
	asset, shipped := r.assets[target]
	finished := false
	go func() {
		var res *fetched
		var err error
		if strings.HasPrefix(target, "asset:") {
			res, err = fetchAsset(target, asset, shipped)
		} else {
			res, err = doFetch(ctx, target, "GET", nil, nil, opts)
		}
		cancel()
		if err == nil && (res.status < 200 || res.status >= 300) {
			err = fmt.Errorf("%s: status %d", target, res.status)
		}
		var data []byte
		if err == nil {
			data = res.body
		}
		r.cx.Post(func() {
			r.fetchDone(&finished)
			done(data, err)
		})
	}()
}

// settleFont registers the font data and settles the promise, on the
// engine's goroutine, as RegisterFont invalidates views. A stopped plugin
// registers nothing.
func (r *runtime) settleFont(resolve, reject func(any) error, data []byte, err error) {
	if err == nil {
		err = r.stoppedErr()
	}
	family := ""
	if err == nil {
		family, err = r.registerFontData(data)
	}
	if err != nil {
		_ = reject(r.fontError(err))
		return
	}
	_ = resolve(r.fontValue(family))
}

// registerFontData unpacks the font data, registers it with the platform
// and returns the family name to lay text out with.
func (r *runtime) registerFontData(data []byte) (string, error) {
	data, err := woff.Unpack(data)
	if err != nil {
		return "", err
	}
	families, err := r.cx.RegisterFont(data)
	if err != nil {
		return "", err
	}
	if len(families) == 0 {
		return "", errors.New("the font names no family")
	}
	return families[0], nil
}

func (r *runtime) fontValue(family string) js.Value {
	o := r.vm.NewObject()
	_ = o.Set("family", family)
	return o
}

func (r *runtime) fontError(err error) *js.Object {
	return r.goError(fmt.Errorf("registerFont: %w", err))
}
