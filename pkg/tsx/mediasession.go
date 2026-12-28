package tsx

import (
	"slices"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
)

// nsgo's MediaSession (NSH's media_session.rs) on core's Now Playing and
// media commands: what the app plays, shown by the system's media controls,
// and the play, pause and stop they send back. It acts on the whole app, so
// sandboxed bundles get it only as Sandbox.Modules names it (appWide), and
// its writes are held to the mediaSession capability.

// accessMediaSession is nsgopkg.Capabilities' mediaSession.
const accessMediaSession = "mediaSession"

// mediaActions are setActionHandler's actions.
var mediaActions = map[string]core.MediaCommandKind{"play": core.MediaPlay, "pause": core.MediaPause, "stop": core.MediaStop}

type mediaMetadata struct {
	title         string
	artist, album *string
}

// mediaSession is what one runtime last set.
type mediaSession struct {
	r        *runtime
	metadata *mediaMetadata
	state    string
	handlers map[core.MediaCommandKind]js.Value
	// scope is the runtime's own, not the component's that sets something:
	// what is set stays until set again or the runtime closes. listening is
	// its child holding core's command handler while any action has one.
	scope, listening *core.Scope
	published        bool
	// closed is set as the scope goes, before cleanups of the bundle's that
	// may still write.
	closed bool
}

func (r *runtime) mediaSession() js.Value {
	s := &mediaSession{r: r, state: "none", handlers: map[core.MediaCommandKind]js.Value{}}
	o := r.vm.NewObject()
	property := func(name string, get func() js.Value, set func(js.Value)) {
		_ = o.DefineAccessorProperty(name, r.function(func(js.FunctionCall) js.Value { return get() }),
			r.function(func(call js.FunctionCall) js.Value {
				s.allow()
				set(arg(call, 0))
				s.publish()
				return js.Undefined()
			}), js.FLAG_FALSE, js.FLAG_TRUE)
	}
	property("metadata", s.metadataValue, func(v js.Value) { s.metadata = s.readMetadata(v) })
	property("playbackState", func() js.Value { return r.vm.ToValue(s.state) }, func(v js.Value) {
		state, _ := v.Export().(string)
		if state != "none" && state != "playing" && state != "paused" {
			s.typeError(`playbackState must be "none", "playing" or "paused"`)
		}
		s.state = state
	})
	_ = o.Set("setActionHandler", r.function(func(call js.FunctionCall) js.Value {
		s.allow()
		kind, ok := mediaActions[arg(call, 0).String()]
		if !ok {
			s.typeError(`setActionHandler's action must be "play", "pause" or "stop"`)
		}
		switch fn := arg(call, 1); {
		case isFunction(fn):
			s.handlers[kind] = fn
		case js.IsNull(fn):
			delete(s.handlers, kind)
		default:
			s.typeError("setActionHandler's handler must be a function or null")
		}
		s.listen()
		s.publish()
		return js.Undefined()
	}))
	return o
}

// allow throws unless the mediaSession capability is granted.
func (s *mediaSession) allow() {
	if err := s.r.checkAccess(core.AccessRequest{Permission: accessMediaSession}); err != nil {
		panic(s.r.goError(err))
	}
}

func (s *mediaSession) typeError(message string) {
	panic(s.r.goError(&JSError{Name: "TypeError", Message: "MediaSession: " + message}))
}

func (s *mediaSession) metadataValue() js.Value {
	m := s.metadata
	if m == nil {
		return js.Null()
	}
	o := s.r.vm.NewObject()
	_ = o.Set("title", m.title)
	if m.artist != nil {
		_ = o.Set("artist", *m.artist)
	}
	if m.album != nil {
		_ = o.Set("album", *m.album)
	}
	return o
}

// readMetadata reads { title, artist?, album? }, nil for null or undefined,
// refusing other keys as NSH does, so artwork is not silently dropped.
func (s *mediaSession) readMetadata(v js.Value) *mediaMetadata {
	if !defined(v) {
		return nil
	}
	o, ok := v.(*js.Object)
	if !ok {
		s.typeError("metadata must be an object or null")
	}
	for _, k := range o.Keys() {
		if !slices.Contains([]string{"title", "artist", "album"}, k) {
			s.typeError("metadata has no " + k)
		}
	}
	optional := func(k string) *string {
		x := o.Get(k)
		if !defined(x) {
			return nil
		}
		text, ok := x.Export().(string)
		if !ok {
			s.typeError("metadata's " + k + " must be a string")
		}
		return &text
	}
	title := optional("title")
	if title == nil {
		s.typeError("metadata's title must be a string")
	}
	return &mediaMetadata{title: *title, artist: optional("artist"), album: optional("album")}
}

func (s *mediaSession) root() *core.Scope {
	if s.scope == nil {
		s.r.cx.Run(func() { s.scope = s.r.cx.Child() })
		s.scope.Run(func() { s.scope.Cleanup(s.close) })
	}
	return s.scope
}

// listen holds core's command handler while an action has one, so another
// handler of the app's takes the commands once all are cleared.
func (s *mediaSession) listen() {
	switch {
	case len(s.handlers) == 0:
		if s.listening != nil {
			s.listening.Dispose()
			s.listening = nil
		}
	case s.listening == nil:
		root := s.root()
		root.Run(func() { s.listening = root.Child() })
		s.listening.Run(func() { s.listening.OnMediaCommand(s.command) })
	}
}

// publish shows the metadata and state, and takes them away once there is
// neither: handlers alone would show a blank card, so they wait for one.
func (s *mediaSession) publish() {
	// A cleanup or late continuation of a closed view publishes nothing.
	root := s.root()
	if s.closed {
		return
	}
	if s.metadata == nil && s.state == "none" {
		s.clear()
		return
	}
	var info core.NowPlaying
	if m := s.metadata; m != nil {
		info.Title = m.title
		if m.artist != nil {
			info.Artist = *m.artist
		}
		if m.album != nil {
			info.Album = *m.album
		}
	}
	if s.state == "playing" {
		info.Rate = 1
	}
	for _, kind := range []core.MediaCommandKind{core.MediaPlay, core.MediaPause, core.MediaStop} {
		if _, ok := s.handlers[kind]; ok {
			info.Commands = append(info.Commands, kind)
		}
	}
	// A headset's single button, which Apple platforms send only as a toggle.
	if len(info.Commands) >= 2 && info.Commands[0] == core.MediaPlay && info.Commands[1] == core.MediaPause {
		info.Commands = append(info.Commands, core.MediaTogglePlayPause)
	}
	root.SetNowPlaying(info)
	s.published = true
}

func (s *mediaSession) close() {
	s.clear()
	s.closed = true
}

// clear removes what this runtime published.
func (s *mediaSession) clear() {
	if s.published {
		s.published = false
		s.scope.ClearNowPlaying()
	}
}

func (s *mediaSession) command(c core.MediaCommand) {
	kind := c.Kind
	if kind == core.MediaTogglePlayPause {
		kind = core.MediaPlay
		if s.state == "playing" {
			kind = core.MediaPause
		}
	}
	if fn, ok := s.handlers[kind]; ok {
		s.r.call(fn)
	}
}
