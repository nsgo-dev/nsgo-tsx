package tsx_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestBackHandlerIgnoreEscapeForwardAndSwipeNav(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { BackHandler } from "nsgo/mobile";
function App() {
	const log = signal("");
	const append = (s: string) => log.set(log() + s + ";");

	// History-style back listener: ignores Escape, handles Back().
	const stopHistoryBack = BackHandler.onBackPress(() => {
		append("hist-back");
		return true;
	}, { ignoreEscape: true });

	// Modal-style back listener (newest first): returns false once closed.
	const modalOpen = signal(true);
	BackHandler.onBackPress(() => {
		if (!modalOpen()) return false;
		modalOpen.set(false);
		append("modal-close");
		return true;
	});

	// Forward listeners: newest first, falling through when false.
	const stopRootFwd = BackHandler.onForwardPress(() => {
		append("root-fwd");
		return true;
	});
	const childFwdActive = signal(true);
	const stopChildFwd = BackHandler.onForwardPress(() => {
		if (!childFwdActive()) return false;
		append("child-fwd");
		return true;
	});

	// Live swipe nav listener: registers and returns an unsubscribe function.
	const stopSwipe = BackHandler.onSwipeNav(() => {
		append("swipe");
	});
	if (typeof stopSwipe !== "function") {
		throw new Error("onSwipeNav did not return an unsubscribe function");
	}

	return <View style={{ flex: 1 }}>
		<Text testID="log">{log}</Text>
		<Text testID="disable-child-fwd" onPress={() => childFwdActive.set(false)}>DisableChild</Text>
		<Text testID="unsub-all" onPress={() => {
			stopHistoryBack();
			stopChildFwd();
			stopRootFwd();
			stopSwipe();
			append("unsub");
		}}>Unsub</Text>
	</View>;
}
mount(App);`)

	// Escape closes the modal (normal back handler), does NOT hit ignoreEscape handler.
	app.Key("escape")
	if got := app.Find("id:log").Text; got != "modal-close;" {
		t.Fatalf("after first escape: log = %q, want %q", got, "modal-close;")
	}

	// Second Escape must NOT trigger hist-back because ignoreEscape is true.
	app.Key("escape")
	if got := app.Find("id:log").Text; got != "modal-close;" {
		t.Fatalf("after second escape: log = %q, want %q", got, "modal-close;")
	}

	// Non-escape Back() triggers hist-back.
	app.Back()
	if got := app.Find("id:log").Text; got != "modal-close;hist-back;" {
		t.Fatalf("after back: log = %q, want %q", got, "modal-close;hist-back;")
	}

	// Forward() hits newest listener (child-fwd) first.
	app.Forward()
	if got := app.Find("id:log").Text; got != "modal-close;hist-back;child-fwd;" {
		t.Fatalf("after first forward: log = %q, want %q", got, "modal-close;hist-back;child-fwd;")
	}

	// When child-fwd returns false, Forward() falls through to root-fwd.
	app.Press("id:disable-child-fwd")
	app.Forward()
	if got := app.Find("id:log").Text; got != "modal-close;hist-back;child-fwd;root-fwd;" {
		t.Fatalf("after second forward: log = %q, want %q", got, "modal-close;hist-back;child-fwd;root-fwd;")
	}

	// Unsubscribing stops both back and forward listeners cleanly.
	app.Press("id:unsub-all")
	app.Back()
	app.Forward()
	if got := app.Find("id:log").Text; got != "modal-close;hist-back;child-fwd;root-fwd;unsub;" {
		t.Fatalf("after unsub: log = %q, want %q", got, "modal-close;hist-back;child-fwd;root-fwd;unsub;")
	}
}

func TestSandboxForwardAndIgnoreEscapeStayInItsView(t *testing.T) {
	p := verified(t, `import { mount, signal, View, Text } from "nsgo";
import { Input } from "nsgo/base";
import { BackHandler } from "nsgo/mobile";
const log = signal("");
BackHandler.onBackPress(() => { log.set(log() + "back;"); return true; }, { ignoreEscape: true });
BackHandler.onForwardPress(() => { log.set(log() + "fwd;"); return true; });
BackHandler.onSwipeNav(() => { log.set(log() + "swipe;"); });
mount(() => <View><Input testID="plugin-field" /><Text testID="plugin-log">{() => "plugin " + log()}</Text></View>);`, nsgopkg.Capabilities{})
	var host []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.OnBackPressWith(func() bool { host = append(host, "back"); return true }, core.BackOptions{IgnoreEscape: true})
		cx.OnForwardPress(func() bool { host = append(host, "fwd"); return true })
		return core.View{Children: []core.Node{core.Input{TestID: "host-field"}, tsx.View{Package: p}}}
	})

	app.Focus("id:host-field")
	app.Key("escape")
	app.Back()
	app.Forward()
	if got := app.Find("id:plugin-log").Text; got != "plugin " || !slices.Equal(host, []string{"back", "fwd"}) {
		t.Fatalf("focused in host field: plugin=%q host=%v", got, host)
	}

	app.Focus("id:plugin-field")
	app.Key("escape")
	app.Back()
	app.Forward()
	if got := app.Find("id:plugin-log").Text; got != "plugin back;fwd;" || len(host) != 2 {
		t.Fatalf("focused in plugin field: plugin=%q host=%v", got, host)
	}
}
