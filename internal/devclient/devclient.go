//go:build nsgodev

package devclient

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Server is nsgo dev's server, set with -ldflags -X for targets that pass the app no environment, as nsgo's own; NSGO_DEV_SERVER overrides it, and on the web the page's origin is it.
var Server = ""

// Address is the server's address, empty when no server runs the app.
func Address() string {
	if s := os.Getenv("NSGO_DEV_SERVER"); s != "" {
		return s
	}
	if Server != "" {
		return Server
	}
	return pageOrigin()
}

// Follow reads the server's events, reconnecting until ctx is done, and gives update each new content of the file name the plugin serves, off the engine's goroutine.
func Follow(ctx context.Context, server, name string, update func(string)) {
	for ctx.Err() == nil {
		_, events, err := core.DevFetch(http.MethodGet, server+"/_nsgo/events", "", nil)
		if err == nil {
			stop := context.AfterFunc(ctx, func() { events.Close() })
			sc := bufio.NewScanner(events)
			sc.Buffer(make([]byte, 1<<16), 16<<20)
			for sc.Scan() {
				data, ok := strings.CutPrefix(sc.Text(), "data: ")
				// The TSX plugin's event and file (nsgo-tsx/cmd/nsgo-tsx).
				if !ok || data != "tsx "+name {
					continue
				}
				if status, b, err := core.DevFetch(http.MethodGet, server+"/_nsgo/plugin/tsx/"+url.PathEscape(name), "", nil); err == nil {
					content, err := io.ReadAll(b)
					b.Close()
					if err == nil && status == http.StatusOK && ctx.Err() == nil {
						update(string(content))
					}
				}
			}
			if stop() {
				events.Close()
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}
