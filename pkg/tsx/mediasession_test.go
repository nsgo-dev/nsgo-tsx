package tsx_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var withNowPlaying = nsgotest.Environment(core.Environment{NowPlaying: true})

// published is the system's media publication as "title|artist|album|rate|commands".
func published(app *nsgotest.App) string {
	p := app.NowPlaying()
	if p == nil {
		return "none"
	}
	names := map[core.MediaCommandKind]string{core.MediaPlay: "play", core.MediaPause: "pause",
		core.MediaTogglePlayPause: "toggle", core.MediaStop: "stop"}
	var commands []string
	for _, c := range p.Commands {
		commands = append(commands, names[c])
	}
	rate := "paused"
	if p.Rate != 0 {
		rate = "playing"
	}
	return strings.Join([]string{p.Title, p.Artist, p.Album, rate, strings.Join(commands, ",")}, "|")
}

func TestMediaSession(t *testing.T) {
	app := run(t, `import { mount, signal, effect, MediaSession, Text, View } from "nsgo";
const log = signal([]);
const say = (line) => log.set([...log(), line]);
const state = signal("none");
effect(() => { MediaSession.playbackState = state(); });
function App() {
	return <View>
		<Text testID="log">{() => log().join(" ")}</Text>
		<View testID="handlers" onPress={() => {
			MediaSession.setActionHandler("play", () => { say("play"); state.set("playing"); });
			MediaSession.setActionHandler("pause", () => { say("pause"); state.set("paused"); });
			MediaSession.setActionHandler("stop", () => {
				say("stop");
				state.set("none");
				MediaSession.metadata = null;
			});
		}}><Text>handlers</Text></View>
		<View testID="track" onPress={() => {
			MediaSession.metadata = { title: "Song", artist: "Ada", album: undefined };
			const m = MediaSession.metadata;
			say([m.title, m.artist, "album" in m, MediaSession.playbackState].join(","));
		}}><Text>track</Text></View>
		<View testID="play" onPress={() => state.set("playing")}><Text>play</Text></View>
		<View testID="nopause" onPress={() => MediaSession.setActionHandler("pause", null)}><Text>nopause</Text></View>
		<View testID="none" onPress={() => {
			for (const a of ["play", "pause", "stop"]) MediaSession.setActionHandler(a, null);
		}}><Text>none</Text></View>
	</View>;
}
mount(App);`, withNowPlaying)
	want := func(w string) {
		t.Helper()
		if got := published(app); got != w {
			t.Fatalf("published %q, want %q; log %q", got, w, app.Find("id:log").Text)
		}
	}
	want("none")
	// Handlers alone show nothing.
	app.Press("id:handlers")
	want("none")
	app.Press("id:track")
	want("Song|Ada||paused|play,pause,stop,toggle")
	app.Press("id:play")
	want("Song|Ada||playing|play,pause,stop,toggle")

	app.MediaCommand(core.MediaCommand{Kind: core.MediaPause})
	want("Song|Ada||paused|play,pause,stop,toggle")
	app.MediaCommand(core.MediaCommand{Kind: core.MediaTogglePlayPause})
	want("Song|Ada||playing|play,pause,stop,toggle")
	app.MediaCommand(core.MediaCommand{Kind: core.MediaTogglePlayPause})
	want("Song|Ada||paused|play,pause,stop,toggle")
	app.MediaCommand(core.MediaCommand{Kind: core.MediaPlay})
	want("Song|Ada||playing|play,pause,stop,toggle")

	app.Press("id:nopause")
	want("Song|Ada||playing|play,stop")
	app.Press("id:none")
	want("Song|Ada||playing|")
	app.MediaCommand(core.MediaCommand{Kind: core.MediaPlay})

	app.Press("id:handlers")
	app.MediaCommand(core.MediaCommand{Kind: core.MediaStop})
	want("none")

	if got, w := app.Find("id:log").Text, "Song,Ada,false,none pause play pause play stop"; got != w {
		t.Fatalf("log %q, want %q", got, w)
	}
}

func TestMediaSessionRefusesWrongValues(t *testing.T) {
	app := run(t, `import { mount, MediaSession, Text } from "nsgo";
const tries = [
	() => { MediaSession.metadata = { artist: "Ada" }; },
	() => { MediaSession.metadata = { title: 1 }; },
	() => { MediaSession.metadata = { title: "Song", artwork: [] }; },
	() => { MediaSession.metadata = "Song"; },
	() => { MediaSession.playbackState = "stopped"; },
	() => { MediaSession.setActionHandler("seekto", () => {}); },
	() => { MediaSession.setActionHandler("play"); },
];
const got = tries.map((f) => { try { f(); return "ok"; } catch (e) { return e.name; } });
got.push(String(MediaSession.metadata), MediaSession.playbackState);
mount(() => <Text testID="got">{got.join(" ")}</Text>);`, withNowPlaying)
	want := strings.Repeat("TypeError ", 7) + "null none"
	if got := app.Find("id:got").Text; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := published(app); got != "none" {
		t.Fatalf("published %q", got)
	}
}

// Without Now Playing the writes do nothing but read back, as NSH's on a terminal.
func TestMediaSessionUnsupported(t *testing.T) {
	app := run(t, `import { mount, MediaSession, Text } from "nsgo";
MediaSession.setActionHandler("play", () => {});
MediaSession.metadata = { title: "Song" };
MediaSession.playbackState = "playing";
mount(() => <Text testID="got">{MediaSession.metadata.title + " " + MediaSession.playbackState}</Text>);`)
	if got := app.Find("id:got").Text; got != "Song playing" {
		t.Fatalf("got %q", got)
	}
	if got := published(app); got != "none" {
		t.Fatalf("published %q", got)
	}
}

func TestSandboxedMediaSession(t *testing.T) {
	const code = `import * as nsgo from "nsgo";
const { mount, Text } = nsgo;
function write() {
	if (!nsgo.MediaSession) return "withheld";
	const out = [];
	for (const f of [
		() => { nsgo.MediaSession.metadata = { title: "Plugin" }; },
		() => { nsgo.MediaSession.playbackState = "playing"; },
		() => { nsgo.MediaSession.setActionHandler("play", () => {}); },
	]) {
		try { f(); out.push("ok"); } catch (e) { out.push(e.code + "/" + e.permission); }
	}
	out.push(String(nsgo.MediaSession.metadata?.title ?? null), nsgo.MediaSession.playbackState);
	return out.join(" ");
}
mount(() => <Text testID="got">{write()}</Text>);`
	denied := strings.Repeat("ERR_ACCESS_DENIED/mediaSession ", 3) + "null none"
	for _, tc := range []struct {
		name      string
		caps      nsgopkg.Capabilities
		modules   []string
		got       string
		published string
	}{
		{"not named", nsgopkg.Capabilities{MediaSession: true}, nil, "withheld", "none"},
		{"no capability", nsgopkg.Capabilities{}, []string{"nsgo.MediaSession"}, denied, "none"},
		{"granted", nsgopkg.Capabilities{MediaSession: true}, []string{"nsgo.MediaSession"},
			"ok ok ok Plugin playing", "Plugin|||playing|play"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := verified(t, code, tc.caps)
			var shown *core.Signal[bool]
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				shown = core.NewSignal(cx, true)
				// The page's engine would isolate the bundle in a frame, which has no MediaSession.
				return core.Show{When: shown.Get, Then: tsx.View{Package: p,
					Sandbox: tsx.Sandbox{Modules: tc.modules, WebUnisolated: true}}.Render}
			}, withNowPlaying)
			if got := app.Find("id:got").Text; got != tc.got {
				t.Fatalf("got %q, want %q", got, tc.got)
			}
			if got := published(app); got != tc.published {
				t.Fatalf("published %q, want %q", got, tc.published)
			}
			// What a view published leaves with it.
			app.Post(func() { shown.Set(false) })
			app.WaitUntil(5*time.Second, func() bool { return published(app) == "none" })
		})
	}
}

// A cleanup that pauses the player as its view goes, after what the runtime
// published was cleared, publishes nothing again.
func TestMediaSessionWriteWhileClosing(t *testing.T) {
	p := verified(t, `import { mount, cleanup, MediaSession, Text } from "nsgo";
mount(() => {
	MediaSession.metadata = { title: "Song" };
	MediaSession.playbackState = "playing";
	MediaSession.setActionHandler("play", () => {});
	cleanup(() => {
		MediaSession.playbackState = "paused";
		MediaSession.setActionHandler("play", () => {});
	});
	return <Text>player</Text>;
});`, nsgopkg.Capabilities{MediaSession: true})
	var shown *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shown = core.NewSignal(cx, true)
		return core.Show{When: shown.Get, Then: tsx.View{Package: p,
			Sandbox: tsx.Sandbox{Modules: []string{"nsgo.MediaSession"}, WebUnisolated: true}}.Render}
	}, withNowPlaying)
	app.WaitUntil(5*time.Second, func() bool { return published(app) == "Song|||playing|play" })
	app.Post(func() { shown.Set(false) })
	app.WaitUntil(5*time.Second, func() bool { return !app.Exists("text:player") })
	if got := published(app); got != "none" {
		t.Fatalf("published %q after the view left", got)
	}
}
