package tsx_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-tsx/pkg/bundler"
	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPermissionsAPI(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("synthetic permission fixtures run headless only")
	}
	app := run(t, `import { Permissions, View, Text, mount, signal } from "nsgo";
function App() {
  const out = signal("idle");
  return <View>
    <View testID="run" style={{height: 20}} onPress={async () => {
      const s1 = await Permissions.status("camera");
      const r1 = await Permissions.request("camera");
      const r2 = await Permissions.request("microphone");
      const s2 = await Permissions.status("microphone");
      const opened = await Permissions.openSettings("microphone");
      const unknown = await Permissions.status("nope");
      const auto = await Permissions.status("automation:com.apple.finder");
      out.set([s1, r1, r2, s2, opened, unknown, auto].join(","));
    }} />
    <Text testID="out">{out}</Text>
  </View>;
}
mount(App);`)
	app.PermissionAnswers[core.PermissionMicrophone] = core.PermissionDenied
	app.Press("id:run")
	app.WaitFor("text:prompt,granted,denied,denied,true,unavailable,prompt", time.Second)
	if !slices.Equal(app.PermissionSettings, []core.Permission{core.PermissionMicrophone}) {
		t.Fatalf("PermissionSettings = %v, want [microphone]", app.PermissionSettings)
	}
}

func TestDesktopGuidePermission(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("synthetic permission guide fixtures run headless only")
	}
	app := run(t, `import { View, Text, mount, signal } from "nsgo";
import { guide } from "nsgo/desktop";
function App() {
  const out = signal("idle");
  let active = null;
  return <View>
    <View testID="startGrant" style={{height: 20}} onPress={() => {
      active = guide("accessibility");
      active.result.then(s => out.set("grant:" + s));
    }} />
    <View testID="startStop" style={{height: 20}} onPress={() => {
      active = guide("screen-recording", { name: "Demo" });
      active.result.then(s => out.set("stop:" + s));
    }} />
    <View testID="stop" style={{height: 20}} onPress={() => active && active.stop()} />
    <Text testID="out">{out}</Text>
  </View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Press("id:startGrant")
	app.Settle()
	if app.Guide != core.PermissionAccessibility {
		t.Fatalf("Guide = %q, want %q", app.Guide, core.PermissionAccessibility)
	}
	app.GrantPermission(core.PermissionAccessibility)
	app.WaitFor("text:grant:granted", time.Second)

	app.Press("id:startStop")
	app.Settle()
	if app.Guide != core.PermissionScreenRecording {
		t.Fatalf("Guide = %q, want %q", app.Guide, core.PermissionScreenRecording)
	}
	app.Press("id:stop")
	app.WaitFor("text:stop:prompt", time.Second)
}

func TestPermissionsSandboxAccess(t *testing.T) {
	bundle, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(`import { Permissions, View, Text, mount, signal } from "nsgo";
import { guide } from "nsgo/desktop";
function App() {
  const out = signal("idle");
  return <View>
    <View testID="check" style={{height: 20}} onPress={async () => {
      const camStatus = await Permissions.status("camera");
      const micStatus = await Permissions.status("microphone");
      const micReq = await Permissions.request("microphone");
      const micOpen = await Permissions.openSettings("microphone");
      const photosStatus = await Permissions.status("photos");
      const photosOpen = await Permissions.openSettings("photos");
      const deniedGuide = await guide("microphone").result;
      const otherAppGuide = await guide("accessibility", { app: "/Applications/Other.app" }).result;
      out.set([camStatus, micStatus, micReq, micOpen, photosStatus, photosOpen, deniedGuide, otherAppGuide].join(","));
    }} />
    <View testID="cam" style={{height: 20}} onPress={async () => {
      const req = await Permissions.request("camera");
      const opened = await Permissions.openSettings("camera");
      out.set("cam:" + req + "," + opened);
    }} />
    <View testID="guideAllowed" style={{height: 20}} onPress={() => {
      guide("accessibility").result.then(s => out.set("guide:" + s));
    }} />
    <Text testID="out">{out}</Text>
  </View>;
}
mount(App);`)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	// Declared camera, microphone, accessibility; host Grant narrows to camera and accessibility.
	sandbox := tsx.Sandbox{
		Capabilities: &nsgopkg.Capabilities{Permissions: []string{"camera", "microphone", "accessibility"}},
		Grant:        &nsgopkg.Capabilities{Permissions: []string{"camera", "accessibility"}},
		Modules:      []string{"nsgo/desktop.guide"},
	}
	app := nsgotest.Start(t, tsx.Sandboxed("App.tsx", bundle, sandbox), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Press("id:check")
	var got string
	app.WaitUntil(5*time.Second, func() bool {
		if n := app.Find("id:out"); n != nil && n.Text != "idle" {
			got = n.Text
			return true
		}
		return false
	})
	parts := strings.Split(got, ",")
	if len(parts) != 8 {
		t.Fatalf("unexpected result %q", got)
	}
	// Camera is allowed: headless reports "prompt"; web reports a valid platform status.
	validStatuses := []string{"prompt", "granted", "limited", "denied", "unknown", "not-gated", "unavailable"}
	if !slices.Contains(validStatuses, parts[0]) {
		t.Errorf("allowed camera status = %q, want valid PermissionStatus", parts[0])
	}
	if nsgotest.Target() == "" && parts[0] != "prompt" {
		t.Errorf("headless allowed camera status = %q, want prompt", parts[0])
	}
	// Microphone (withheld by Grant), photos (undeclared), denied guide, and guide with non-empty app must all be refused.
	wantTail := []string{"unavailable", "unavailable", "false", "unavailable", "false", "unavailable", "unavailable"}
	if !slices.Equal(parts[1:], wantTail) {
		t.Errorf("refused checks = %v, want %v (full: %q)", parts[1:], wantTail, got)
	}

	if nsgotest.Target() == "" {
		app.Press("id:cam")
		app.WaitFor("text:cam:granted,true", time.Second)
		if !slices.Equal(app.PermissionSettings, []core.Permission{core.PermissionCamera}) {
			t.Fatalf("PermissionSettings = %v, want [camera]", app.PermissionSettings)
		}
		app.Press("id:guideAllowed")
		app.Settle()
		if app.Guide != core.PermissionAccessibility {
			t.Fatalf("Guide = %q, want %q", app.Guide, core.PermissionAccessibility)
		}
		app.GrantPermission(core.PermissionAccessibility)
		app.WaitFor("text:guide:granted", time.Second)
	}
}

func TestPermissionsSandboxWithoutCapabilityRefusesAll(t *testing.T) {
	bundle, err := bundler.Compile(fstest.MapFS{"App.tsx": {Data: []byte(`import { Permissions, View, Text, mount, signal } from "nsgo";
function App() {
  const out = signal("idle");
  return <View>
    <View testID="go" style={{height: 20}} onPress={async () => {
      const a = await Permissions.status("camera");
      const b = await Permissions.request("camera");
      const c = await Permissions.openSettings("camera");
      out.set([a, b, c].join(","));
    }} />
    <Text testID="out">{out}</Text>
  </View>;
}
mount(App);`)}}, "App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	app := nsgotest.Start(t, tsx.Sandboxed("App.tsx", bundle, tsx.Sandbox{
		Capabilities: &nsgopkg.Capabilities{},
	}))
	app.Press("id:go")
	app.WaitFor("text:unavailable,unavailable,false", 5*time.Second)
}
