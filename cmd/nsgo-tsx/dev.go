package main

import (
	"regexp"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/toolplugin"
)

// sources are the extensions of the files a TSX bundle compiles from, which nsgo dev hands the plugin rather than building Go.
var sources = []string{".tsx", ".ts", ".jsx", ".js", ".mjs", ".json"}

// watch answers the Watch hook: an app with TSX entries or extensions compiled beside it reloads their sources without a Go build; otherwise every file stays a Go build's input, whatever its extension.
func watch(req *toolplugin.Request, s settings) (*toolplugin.Response, error) {
	entries, err := entries(req.Dir)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		if len(s.DevExtensions) == 0 {
			return nil, nil
		}
		// A Go app's JavaScript and JSON may be its own.
		return &toolplugin.Response{Watch: sources[:3]}, nil
	}
	return &toolplugin.Response{Watch: sources}, nil
}

// unreadable matches a compile's failure to open a source, which on Windows a file still held by what writes it gives.
var unreadable = regexp.MustCompile(`: open [^:\n]+: `)

// reload answers the Reload hook: it compiles the app's TSX again, for the running apps to load (compiler.App under nsgodev), which nsgo dev's server serves at /_nsgo/plugin/tsx/<entry> and announces with the event tsx <entry>; or the failure to show over them. The extensions of dev_extensions are served and announced as extension:<id>, for package ota. A source that cannot be opened yet is read again a few times first.
func reload(req *toolplugin.Request, s settings) *toolplugin.Response {
	entries, err := entries(req.Dir)
	var bundles map[string]string
	var extensions []devExtension
	if err == nil {
		all := func() (err error) {
			if bundles, err = compile(req.Dir, entries, true); err == nil {
				extensions, err = compileExtensions(req.Dir, s)
			}
			return err
		}
		err = all()
		for try := 0; err != nil && try < 5 && unreadable.MatchString(err.Error()); try++ {
			time.Sleep(200 * time.Millisecond)
			err = all()
		}
	}
	if err != nil {
		return &toolplugin.Response{Error: strings.TrimSpace(err.Error())}
	}
	resp := &toolplugin.Response{}
	for _, e := range entries {
		resp.Serve = append(resp.Serve, toolplugin.File{Name: e, Content: bundles[e]})
		resp.Events = append(resp.Events, e)
	}
	for _, e := range extensions {
		resp.Serve = append(resp.Serve, toolplugin.File{Name: e.name, Content: e.data})
		resp.Events = append(resp.Events, e.name)
	}
	return resp
}
