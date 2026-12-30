package richeditor_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-tsx/pkg/compiler"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/richeditor"
	_ "github.com/nsgo-dev/nsgo-tsx/pkg/ui/richeditor"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func run(t *testing.T, source string) *nsgotest.App {
	t.Helper()
	fsys := fstest.MapFS{"App.tsx": {Data: []byte(source)}}
	return nsgotest.Start(t, compiler.App(fsys, "App.tsx"), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
}

func TestSessionsRunCommandsAsData(t *testing.T) {
	app := run(t, `import { mount, Text } from "nsgo";
import { createRichEditor, StarterKit, TableKit, command, chain, toggleMark, setTextSelection, insertText, selectAll } from "nsgo/base";
const out = [];
const editor = createRichEditor({ extensions: [StarterKit({ levels: [1, 2] })], markdown: "hello" });
out.push(editor.size, editor.revision);
editor.run(setTextSelection(6));
out.push(editor.run(chain(insertText(" world"), selectAll(), toggleMark("bold"))), editor.markdown().trim());
out.push(editor.isActive("bold"), editor.can(command("toggleItalic")), editor.undoDepth());
editor.run(command("undo"));
out.push(editor.markdown().trim(), editor.selection.type);
const fail = (f) => { try { f(); return "no throw"; } catch (e) { return e.constructor.name + ": " + e.message; } };
out.push(fail(() => editor.run(command("nope"))), fail(() => editor.coordsAtPos(99)), String(editor.coordsAtPos(1)));
editor.setContent({ type: "doc", content: [{ type: "heading", attrs: { level: 2 }, content: [{ type: "text", text: "T" }] }] });
const attrs = editor.getAttributes("heading");
out.push(editor.markdown().trim(), attrs.level + "," + attrs.textAlign);
const tables = createRichEditor({ extensions: [StarterKit(), TableKit()] });
out.push(tables.run(command("insertTable", { rows: 2, cols: 3 })), fail(() => tables.run(command("insertTable", { rows: 1e5, cols: 1e5 }))));
mount(() => <Text testID="out">{out.join(" | ")}</Text>);`)
	want := "7 | 0 | true | **hello world** | true | true | 1 | hello | text | " +
		`TypeError: the editor has no command "nope" | RangeError: position 99 outside 0..7 | null | ## T | 2,null | true | TypeError: a table of 100000 by 100000 is larger than 65536 cells`
	if got := app.Find("id:out").Text; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestDefineExtensionAndPlugins(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { createRichEditor, defineExtension, StarterKit, RichEditor, command, wrapIn, insertText } from "nsgo/base";
const Callout = defineExtension({
	name: "callout",
	addOptions: () => ({ tone: "info" }),
	node: { content: "paragraph+", group: "block", defining: true, attrs: { tone: { default: "info" } } },
	addKeyboardShortcuts: () => ({ "Mod-Shift-c": command("setCallout") }),
	addCommands: (options) => ({ setCallout: () => wrapIn("callout", { tone: options.tone }) }),
	addInputRules: () => [{ find: /^!!\s$/, type: "wrapping" }, { find: /->$/, type: "text", replace: "→" }],
});
const keys = [];
const updates = signal(0);
const editor = createRichEditor({
	extensions: [StarterKit({}), Callout.configure({ tone: "warn" })],
	markdown: "one",
	plugins: [{
		key: "spy",
		keys: { "Mod-j": insertText("J") },
		handleKeyDown: (ed, key) => { keys.push(key); return key === "Tab"; },
		decorations: (ed) => [{ from: 1, to: 2, class: "underline" }, { from: 2, to: 2, key: "w", widget: () => <Text testID="widget">*</Text> }],
	}],
});
editor.on("update", () => updates.set(updates() + 1));
const out = [Callout.name, Callout.options.tone, Callout.configure({ tone: "warn" }).options.tone, editor.can(command("setCallout"))];
function App() {
	return <View>
		<RichEditor testID="rich" editor={editor} style={{ width: 400, height: 200 }} classes={{ content: "p-2" }} />
		<Text testID="updates">{() => "updates " + updates()}</Text>
		<Text testID="out">{out.join(" | ")}</Text>
		<View testID="check" onPress={() => result.set(check())} style={{ width: 20, height: 20 }} />
		<Text testID="result">{() => result()}</Text>
	</View>;
}
const result = signal("");
const check = () => {
	editor.run(command("setCallout"));
	return [editor.docJSON().content[0].type, editor.docJSON().content[0].attrs.tone, keys.join(","), editor.text().includes("J")].join(" ");
};
mount(App);`)
	if got := app.Find("id:out").Text; got != "callout | info | warn | true" {
		t.Errorf("out %q", got)
	}
	app.Find("id:widget")
	app.Press("id:rich-editor-content")
	app.Type("role:textbox", " ->")
	if !app.Exists("text:updates 3") {
		t.Errorf("updates after typing: %q", app.Texts())
	}
	if !strings.Contains(strings.Join(app.Texts(), "\n"), "→") {
		t.Errorf("the text rule did not run: %q", app.Texts())
	}
	app.Key("mod+j")
	app.Key("tab")
	app.Press("id:check")
	if got := app.Find("id:result").Text; got != "callout warn Tab true" {
		t.Errorf("check %q", got)
	}
}

// TestMentionKeysReachTheAppsList presses arrows and Enter while a mention is typed: the list takes them while it has rows, and Enter starts a new line once it has none.
func TestMentionKeysReachTheAppsList(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { createRichEditor, StarterKit, Mention } from "nsgo/base";
import { RichEditor } from "nsgo/ui";
const heard = signal("");
const rows = signal(true);
const editor = createRichEditor({ extensions: [StarterKit(), Mention({ onKey: (key) => {
	heard.set(heard() + key + ";");
	return rows() && (key === "ArrowDown" || key === "Enter");
} }).configure({ char: "#" })], markdown: "" });
const state = signal("");
editor.on("transaction", () => { const s = editor.suggestion("mention"); state.set([s?.active, s?.text].join(" ")); });
let wrong = "";
try { createRichEditor({ extensions: [StarterKit(), Mention().configure({ onKey: () => true })] }); } catch (e) { wrong = String(e); }
mount(() => <View>
	<RichEditor testID="editor" editor={editor} style={{ width: 400, height: 200 }} />
	<Text testID="heard">{() => "heard " + heard()}</Text>
	<Text testID="state">{state}</Text>
	<Text testID="wrong">{wrong}</Text>
	<Text testID="empty" onPress={() => rows.set(false)}>Empty</Text>
</View>);`)
	if got := app.Find("id:wrong").Text; !strings.Contains(got, "give onKey to Mention()") {
		t.Errorf("configure({ onKey }) reported %q", got)
	}
	app.Press("id:rich-editor-content")
	app.Key("enter")
	if got := app.Find("id:heard").Text; got != "heard " {
		t.Fatalf("an idle mention heard %q", got)
	}
	app.Type("role:textbox", "#al")
	if got := app.Find("id:state").Text; got != "true #al" {
		t.Fatalf("suggestion is %q", got)
	}
	app.Key("down")
	app.Key("enter")
	if got := app.Find("id:heard").Text; got != "heard ArrowDown;Enter;" {
		t.Fatalf("with rows it heard %q", got)
	}
	if got := app.Find("id:state").Text; got != "true #al" {
		t.Fatalf("a key the list took left the suggestion %q", got)
	}
	app.Press("id:empty")
	app.Press("id:rich-editor-content")
	app.Key("enter")
	if got := app.Find("id:heard").Text; got != "heard ArrowDown;Enter;Enter;" {
		t.Fatalf("without rows it heard %q", got)
	}
	if got := app.Find("id:state").Text; strings.HasPrefix(got, "true") {
		t.Fatalf("Enter on an empty list started no line: %q", got)
	}
}

func TestStyledRichEditor(t *testing.T) {
	app := run(t, `import { mount } from "nsgo";
import { createRichEditor } from "nsgo/base";
import { RichEditor } from "nsgo/ui";
const editor = createRichEditor({ markdown: "# Title\n\nbody", editable: false });
mount(() => <RichEditor editor={editor} style={{ width: 400, height: 200 }} />);`)
	if h := app.Find("text:Title").Frame.Size.Height; h < 30 {
		t.Fatalf("the heading is %v tall, without ui's look", h)
	}
}
