package tsx_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/tsx"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// base's and ui's emoji pickers and swipe rows mount, and their events and
// enums are declared cleanly.
func TestEmojiPickersAndSwipeActionsFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { EmojiPicker, SwipeActions } from "nsgo/base";
import { EmojiPicker as UIEmojiPicker, SwipeActions as UISwipeActions } from "nsgo/ui";
function App() {
	const query = signal(""), picked = signal("none");
	return <View>
		<EmojiPicker testID="base-picker" skinTone="default" categories={["smileys", "people"]} onQueryChange={({ query }) => query && picked.set(query)} onSelect={({ emoji }) => picked.set(emoji.emoji + " " + emoji.name)} />
		<UIEmojiPicker testID="ui-picker" skinTone="default" showCategories={false} showSkinTone={false} onSelect={({ emoji }) => picked.set(emoji.name)} />
		<SwipeActions testID="base-swipe" open="closed" trailing={[{ label: "Delete", role: "destructive" }]}><Text>base row</Text></SwipeActions>
		<UISwipeActions testID="ui-swipe" open="closed" trailing={[{ label: "Delete", variant: "danger" }]}><Text>ui row</Text></UISwipeActions>
		<Text>{() => query() + " " + picked()}</Text>
	</View>;
}
mount(App);`)
	for _, id := range []string{"base-picker", "ui-picker"} {
		if !app.Exists("id:" + id) {
			t.Errorf("no %s among the app's nodes", id)
		}
	}
	// The row shows its children, and the actions it reveals.
	for _, want := range []string{"base row", "ui row", "Delete"} {
		if !app.Exists("text:" + want) {
			t.Errorf("no %q among %q", want, app.Texts())
		}
	}
	// Pressing an emoji reports it as { emoji }: the field's name is NSH's
	// (website/elements/emoji-picker.md), the value is Go's Emoji, not the
	// { emoji, base, skinTone, label } object NSH passes.
	app.Press("id:base-picker >> text:😀 >> nth=1")
	if !slices.Contains(app.Texts(), " 😀 grinning face") {
		t.Errorf("after the press %q", app.Texts())
	}
	decls := tsx.Declarations()
	baseDecls := decls["types/nsgo/base.d.ts"]
	for _, want := range []string{
		"export type EmojiCategory =",
		"export type EmojiSkinTone =",
		"export type SwipeSide =",
		"export type SwipeActionRole =",
		"export type Presentation =",
		"onQueryChange?: (e: { query: string }) => void",
		"onCategoryChange?: (e: { category: EmojiCategory }) => void",
		"onSkinToneChange?: (e: { tone: EmojiSkinTone }) => void",
		"onSelect?: (e: { emoji: Emoji }) => void",
		"onHighlightChange?: (e: { emoji: Emoji | null }) => void",
		"onOpenChange?: (e: { side: SwipeSide }) => void",
		"showCategories?: boolean",
		"showSkinTone?: boolean",
		"role?: SwipeActionRole",
		"menuPresentation?: Presentation",
	} {
		if !strings.Contains(baseDecls, want) {
			t.Errorf("no %q in nsgo/base's declarations", want)
		}
	}
	uiDecls := decls["types/nsgo/ui.d.ts"]
	for _, want := range []string{
		"export type SwipeActionVariant =",
		"export type FormRowVariant =",
		"export type SidebarButtonVariant =",
		"variant?: SwipeActionVariant",
		"variant?: FormRowVariant",
		"variant?: SidebarButtonVariant",
		"showCategories?: boolean",
		"showSkinTone?: boolean",
		"onCategoryChange?: (e: { category: EmojiCategory }) => void",
		"onSkinToneChange?: (e: { tone: EmojiSkinTone }) => void",
		"onOpenChange?: (e: { side: SwipeSide }) => void",
	} {
		if !strings.Contains(uiDecls, want) {
			t.Errorf("no %q in nsgo/ui's declarations", want)
		}
	}
}

// The skin tones carry names, as NSH's prop does, so an app writes one string
// and not a number.
func TestEmojiSkinTonesAreNamed(t *testing.T) {
	decls := tsx.Declarations()["types/nsgo/base.d.ts"]
	_, union, ok := strings.Cut(decls, "export type EmojiSkinTone = ")
	if !ok {
		t.Fatal("no EmojiSkinTone in nsgo/base's declarations")
	}
	union, _, _ = strings.Cut(union, "\n")
	for _, name := range []string{"default", "light", "mediumLight", "medium", "mediumDark", "dark"} {
		if !strings.Contains(union, `"`+name+`"`) {
			t.Errorf("EmojiSkinTone has no %q: %s", name, union)
		}
	}
}

// A SettingsDialog without content draws nothing: ui's SettingsDialog calls
// its Content field without a nil check.
func TestSettingsDialogWithoutContent(t *testing.T) {
	app := run(t, `import { mount } from "nsgo";
import { SettingsDialog } from "nsgo/ui";
function App() {
	return <SettingsDialog testID="empty" open={true} content={undefined} />;
}
mount(App);`)
	if !app.Exists("id:empty") {
		t.Errorf("no dialog among %q", app.Texts())
	}
}

// ui's forms, its sidebar button and its stacking views mount, and presses and
// input reach Go.
func TestFormControlsFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { FormSection, FormRow, FormField, HStack, Wrap, SidebarButton, SettingsDialog } from "nsgo/ui";
function App() {
	const rows = signal(0), buttons = signal(0), open = signal(true), name = signal("");
	return <View>
		<HStack gap={4}>
			<Wrap><Text>wrapped</Text></Wrap>
		</HStack>
		<FormSection title="General">
			<FormRow testID="row" title="Volume" detail="Loud" variant="accent" onPress={() => rows.set(rows() + 1)} />
			<FormRow testID="row-check" title="On" role="checkbox" checked={false} />
			<FormField testID="field" title="Name" placeholder="Alice" value={name()} onChange={({ value }) => name.set(value)} />
		</FormSection>
		<SidebarButton testID="side" text="Search" variant="field" onPress={() => buttons.set(buttons() + 1)} />
		<SettingsDialog testID="settings" open={open()} onOpenChange={({ open: o }) => open.set(o)} content={() => <Text>settings body</Text>} />
		<Text>{() => rows() + " " + buttons() + " " + name()}</Text>
	</View>;
}
mount(App);`)
	if !app.Exists("text:wrapped") || !app.Exists("text:settings body") {
		t.Fatalf("texts %q", app.Texts())
	}
	app.Press("id:row")
	app.Press("id:side")
	app.Type("label:Name", "Bob")
	if !app.Exists("text:1 1 Bob") {
		t.Errorf("after the presses and input %q", app.Texts())
	}
	uiDecls := tsx.Declarations()["types/nsgo/ui.d.ts"]
	if strings.Contains(uiDecls, "export interface CoreInput") {
		t.Error("nsgo/ui declarations leaked CoreInput")
	}
}

// A FloatingWindow mounts with its header and children, without exposing the
// Go-only FloatingWindowHandle.
func TestFloatingWindowFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Text } from "nsgo";
import { FloatingWindow } from "nsgo/base";
function App() {
	const drag = signal("");
	return <FloatingWindow testID="window" panActivation={{ activeOffsetX: 4 }} header={<Text testID="bar">title</Text>}
		onDragStart={({ offset }) => drag.set(drag() + " start " + offset.x + "," + offset.y)}
		onDrag={({ offset }) => drag.set(drag() + " move " + offset.x + "," + offset.y)}
		onDragEnd={({ offset }) => drag.set(drag() + " end " + offset.x + "," + offset.y)}>
		<Text>{() => "inside" + drag()}</Text>
	</FloatingWindow>;
}
mount(App);`)
	if !app.Exists("id:window") || !app.Exists("text:title") {
		t.Fatalf("texts %q", app.Texts())
	}
	app.Drag("id:bar", core.Point{X: 30, Y: 0}, core.Point{X: 60, Y: 10})
	if !slices.ContainsFunc(app.Texts(), func(text string) bool {
		return strings.HasPrefix(text, "inside start ") && strings.Contains(text, " move ") && strings.Contains(text, " end ")
	}) {
		t.Errorf("the drag reported %q", app.Texts())
	}
	baseDecls := tsx.Declarations()["types/nsgo/base.d.ts"]
	for _, unwanted := range []string{"FloatingWindowHandle", "CorePanEvent"} {
		if strings.Contains(baseDecls, unwanted) {
			t.Errorf("nsgo/base declarations leaked %s", unwanted)
		}
	}
	if !strings.Contains(baseDecls, "activeOffsetX?: number") {
		t.Error("PanActivation.activeOffsetX should be optional in nsgo/base declarations")
	}
}

// ui's and base's Scrollbar bind to a Scroll node's ref through their scroll
// prop along both axes, and both declare scroll?: YNode | null.
func TestScrollbarFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Scroll, View, type YNode } from "nsgo";
import { Scrollbar as BaseScrollbar } from "nsgo/base";
import { Scrollbar } from "nsgo/ui";
function App() {
	const vtarget = signal<YNode | null>(null), htarget = signal<YNode | null>(null), btarget = signal<YNode | null>(null);
	return <View style={{ width: 400, height: 520 }}>
		<View style={{ width: 400, height: 180 }}>
			<Scroll testID="vscroll" ref={(el) => vtarget.set(el)} scrollbar={false} style={{ flexGrow: 1 }}>
				<View style={{ height: 1200 }} />
			</Scroll>
			<Scrollbar testID="vbar" scroll={vtarget()} mode="always" accessibilityLabel="Vertical scrollbar" style={{ width: 20 }} />
		</View>
		<View style={{ width: 400, height: 160 }}>
			<Scroll testID="hscroll" ref={(el) => htarget.set(el)} horizontal={true} scrollbar={false} style={{ flexGrow: 1 }}>
				<View style={{ width: 1800, height: 160 }} />
			</Scroll>
			<Scrollbar testID="hbar" scroll={htarget()} axis="horizontal" mode="always" accessibilityLabel="Horizontal scrollbar" style={{ height: 20 }} />
		</View>
		<View style={{ width: 400, height: 180 }}>
			<Scroll testID="bscroll" ref={(el) => btarget.set(el)} scrollbar={false} style={{ flexGrow: 1 }}>
				<View style={{ height: 1200 }} />
			</Scroll>
			<BaseScrollbar testID="bbar" scroll={btarget()} mode="always" style={{ position: "absolute", top: 0, bottom: 0, right: 0, width: 20 }} />
		</View>
	</View>;
}
mount(App);`, nsgotest.Size(400, 520))

	vf := app.Touch("id:vbar", core.Point{X: 10, Y: 10})
	vf.Move(core.Point{X: 10, Y: 110})
	vf.Lift()
	if got := app.Find("id:vscroll").Offset.Y; got <= 300 {
		t.Errorf("vertical ui.Scrollbar drag offset = %v, want > 300", got)
	}

	hf := app.Touch("id:hbar", core.Point{X: 10, Y: 10})
	hf.Move(core.Point{X: 190, Y: 10})
	hf.Lift()
	if got := app.Find("id:hscroll").Offset.X; got <= 500 {
		t.Errorf("horizontal ui.Scrollbar drag offset = %v, want > 500", got)
	}

	bf := app.Touch("id:bbar", core.Point{X: 10, Y: 10})
	bf.Move(core.Point{X: 10, Y: 110})
	bf.Lift()
	if got := app.Find("id:bscroll").Offset.Y; got <= 300 {
		t.Errorf("vertical base.Scrollbar drag offset = %v, want > 300", got)
	}

	decls := tsx.Declarations()
	baseDecls, uiDecls := decls["types/nsgo/base.d.ts"], decls["types/nsgo/ui.d.ts"]
	if strings.Contains(baseDecls, "scroll?: ViewRef") || strings.Contains(uiDecls, "scroll?: ViewRef") {
		t.Error("Scrollbar declarations should use YNode, not undeclared ViewRef")
	}
	for _, want := range []string{
		"export type ScrollbarMode =",
		"export interface ScrollbarProps",
		"scroll?: YNode | null;",
		`axis?: "horizontal" | "vertical";`,
		"mode?: ScrollbarMode;",
		"accessibilityLabel?: string;",
	} {
		if !strings.Contains(uiDecls, want) {
			t.Errorf("no %q in nsgo/ui's declarations", want)
		}
	}
	if !strings.Contains(baseDecls, "scroll?: YNode | null;") {
		t.Error("nsgo/base Scrollbar should declare scroll?: YNode | null;")
	}
}

// ui's Scrollbar.setDefaultTheme draws ui's bars over every scroll view in place of the platform's, called as the bundle loads or later, and base's setTheme(null) gives the platform's back.
func TestScrollbarDefaultThemeFromTSX(t *testing.T) {
	source := func(load string) string {
		return `import { mount, Scroll, Text, View } from "nsgo";
import { Scrollbar as BaseScrollbar } from "nsgo/base";
import { Scrollbar } from "nsgo/ui";
` + load + `
mount(() => <View style={{ width: 390, height: 400 }}>
	<Scroll testID="scroll" style={{ height: 200 }}><View style={{ height: 1200 }} /></Scroll>
	<Text testID="default" onPress={() => Scrollbar.setDefaultTheme()}>Default</Text>
	<Text testID="platform" onPress={() => BaseScrollbar.setTheme(null)}>Platform</Text>
</View>);`
	}
	phone := nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone})
	platformBar := func(app *nsgotest.App) bool {
		return !app.Find("id:scroll").Scroll.HideIndicator
	}
	app := run(t, source(""), phone, nsgotest.Size(390, 400))
	if !platformBar(app) {
		t.Fatal("without a theme the platform's bar is gone")
	}
	app.Press("id:default")
	if platformBar(app) {
		t.Error("setDefaultTheme left the platform's bar")
	}
	app.Press("id:platform")
	if !platformBar(app) {
		t.Error("setTheme(null) did not give the platform's bar back")
	}
	if platformBar(run(t, source("Scrollbar.setDefaultTheme();"), phone, nsgotest.Size(390, 400))) {
		t.Error("setDefaultTheme before mount left the platform's bar")
	}
	if decls := tsx.Declarations()["types/nsgo/ui.d.ts"]; !strings.Contains(decls, "setDefaultTheme(): void") {
		t.Error("nsgo/ui does not declare Scrollbar.setDefaultTheme(): void")
	}
}

// ui's Settings decodes nested JSX controls inside its categories, syncs
// category and query props/events, searches across categories, and adapts to
// narrow layout inside SettingsDialog.
func TestSettingsFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { Button, Settings, Switch } from "nsgo/ui";
function App() {
	const category = signal("general");
	const query = signal("");
	const autosave = signal(false);
	const theme = signal("Light");
	const resets = signal(0), defaults = signal(0), closed = signal(0);
	return <View style={{ width: 900, height: 600 }}>
		<Settings
			testID="settings"
			title="Preferences"
			searchAccessibilityLabel="Search preferences"
			searchPlaceholder="Search..."
			resultsTitle="Matches"
			emptyText="Nothing matches"
			closeAccessibilityLabel="Close settings"
			category={category()}
			onCategoryChange={({ category: c }) => category.set(c)}
			query={query()}
			onQueryChange={({ query: q }) => query.set(q)}
			onClose={() => closed.set(closed() + 1)}
			headerActions={<Button testID="header-act" text="Reset" onPress={() => resets.set(resets() + 1)} />}
			sectionActions={(section) => section === "Workspace" ? <Text testID="sec-act">Manage</Text> : null}
			categories={[
				{
					id: "general",
					title: "General",
					section: "Workspace",
					icon: '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="8"/></svg>',
					groups: [
						{
							id: "startup",
							title: "Startup",
							actions: [<Button testID="group-act" text="Defaults" onPress={() => defaults.set(defaults() + 1)} />],
							items: [
								{
									id: "autosave",
									title: "Auto Save",
									description: "Save changes automatically",
									keywords: ["disk", "persist"],
									leading: <Text testID="leading-badge">AS</Text>,
									control: <Switch testID="autosave-switch" checked={autosave()} onChange={({ checked }) => autosave.set(checked)} />,
								},
								{
									id: "custom",
									title: "Custom Banner",
									content: <Text testID="custom-content">Banner body</Text>,
								},
							],
						},
					],
				},
				{
					id: "appearance",
					title: "Appearance",
					section: "Workspace",
					groups: [
						{
							id: "display",
							title: "Display",
							items: [
								{
									id: "theme",
									title: "Theme",
									keywords: ["dark", "palette"],
									control: <Button testID="theme-btn" text={theme()} onPress={() => theme.set("Dark")} />,
								},
							],
						},
					],
				},
				{
					id: "plugins",
					section: "Plugins",
					placeholder: <Text testID="placeholder-note">No plugins installed</Text>,
				},
			]}
		/>
		<Text testID="state">{() => category() + "|" + query() + "|" + autosave() + "|" + theme() + "|" + resets() + "|" + defaults() + "|" + closed()}</Text>
	</View>;
}
mount(App);`, nsgotest.Size(900, 600))

	for _, id := range []string{"settings-general-autosave", "autosave-switch", "leading-badge", "custom-content", "header-act", "group-act", "sec-act", "placeholder-note"} {
		if !app.Exists("id:" + id) {
			t.Fatalf("missing %s on initial render; texts %q", id, app.Texts())
		}
	}
	if app.Exists("id:settings-appearance-theme") {
		t.Fatal("unselected category item should not be visible initially")
	}

	app.Press("id:autosave-switch")
	app.Press("id:header-act")
	app.Press("id:group-act")
	app.Press("id:settings-close")
	if got := app.Find("id:state").Text; got != "general||true|Light|1|1|1" {
		t.Fatalf("state after initial actions = %q", got)
	}

	// Switch to Appearance category and interact with its control.
	app.Press("id:settings-nav-appearance")
	if !app.Exists("id:settings-appearance-theme") || app.Exists("id:settings-general-autosave") {
		t.Fatalf("category switch failed; texts %q", app.Texts())
	}
	app.Press("id:theme-btn")
	if got := app.Find("id:state").Text; got != "appearance||true|Dark|1|1|1" {
		t.Fatalf("state after category switch = %q", got)
	}

	// Search by keyword across categories and toggle the decoded Switch inside search results.
	app.Type("id:settings-search", "persist")
	if !app.Exists("id:settings-general-autosave") || app.Exists("id:settings-appearance-theme") {
		t.Fatalf("keyword search failed; texts %q", app.Texts())
	}
	app.Press("id:autosave-switch")
	if got := app.Find("id:state").Text; got != "appearance|persist|false|Dark|1|1|1" {
		t.Fatalf("state after search and toggle = %q", got)
	}

	// Empty search result shows emptyText.
	app.Type("id:settings-search", "zznomatch")
	if !app.Exists("text:Nothing matches") {
		t.Fatalf("emptyText not shown; texts %q", app.Texts())
	}

	// Selecting a category clears the search query and restores General with its working control.
	app.Press("id:settings-nav-general")
	if !app.Exists("id:settings-general-autosave") || !app.Exists("id:autosave-switch") {
		t.Fatalf("returning to general failed; texts %q", app.Texts())
	}
	if got := app.Find("id:state").Text; got != "general||false|Dark|1|1|1" {
		t.Fatalf("state after returning to general = %q", got)
	}

	// Narrow mode inside SettingsDialog swaps the sidebar for category chips.
	narrow := run(t, `import { mount, Text } from "nsgo";
import { Settings, SettingsDialog } from "nsgo/ui";
function App() {
	return <SettingsDialog
		open={true}
		content={(isNarrow) => <Settings
			testID="narrow-settings"
			narrow={isNarrow()}
			title="Settings"
			categories={[
				{ id: "a", title: "Alpha", groups: [{ items: [{ id: "one", title: "First", control: <Text>Ctrl</Text> }] }] },
				{ id: "b", title: "Beta", groups: [{ items: [{ id: "two", title: "Second" }] }] },
			]}
		/>}
	/>;
}
mount(App);`, nsgotest.Size(420, 600))
	if narrow.Exists("id:settings-sidebar") {
		t.Error("narrow Settings should hide sidebar")
	}
	if !narrow.Exists("id:settings-a-one") || !narrow.Exists("text:Ctrl") {
		t.Fatalf("narrow Settings did not render item control; texts %q", narrow.Texts())
	}
	narrow.Press("id:settings-nav-b")
	if !narrow.Exists("id:settings-b-two") {
		t.Fatalf("narrow Settings chip press did not switch category; texts %q", narrow.Texts())
	}

	uiDecls := tsx.Declarations()["types/nsgo/ui.d.ts"]
	for _, want := range []string{
		"export interface SettingsCategory",
		"export interface SettingsGroup",
		"export interface SettingsItem",
		"export interface SettingsProps",
		"onCategoryChange?: (e: { category: string }) => void",
		"onQueryChange?: (e: { query: string }) => void",
		"headerActions?: JSX.Element;",
		"sectionActions?: (a0: string) => JSX.Element;",
	} {
		if !strings.Contains(uiDecls, want) {
			t.Errorf("no %q in nsgo/ui's declarations", want)
		}
	}
	for _, unwanted := range []string{"Value0", "CoreSignal"} {
		if strings.Contains(uiDecls, unwanted) {
			t.Errorf("nsgo/ui declarations leaked %s", unwanted)
		}
	}
}

func TestPinBumpBaseAndUIBindings(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View, type YNode } from "nsgo";
import { Calendar, OtpInput, Select } from "nsgo/base";
import { Input as UIInput, OtpInput as UIOtpInput, Select as UISelect } from "nsgo/ui";
function App() {
	let uiField: YNode | null = null;
	const otp = signal("");
	const uiVal = signal("");
	const q = signal("");
	return <View>
		<OtpInput testID="otp" accessibilityLabel="Base OTP" style={{ width: 160, height: 36 }} length={4} validation="alphanumeric" onChange={({ value }) => otp.set(value)} />
		<UIOtpInput testID="ui-otp" length={4} validation="alphanumeric" />
		<Select testID="sel" searchable={true} items={[{ value: "a", label: "Alpha" }]} onQueryChange={({ query }) => q.set(query)} />
		<UISelect testID="ui-sel" searchable={true} searchPlaceholder="Find item" options={[{ value: "a", label: "Alpha" }]} onQueryChange={({ query }) => q.set(query)} />
		<Calendar testID="cal" defaultMonth="2028-07-01" />
		<UIInput testID="ui-in" ref={(n: YNode) => { uiField = n; }} value={uiVal()} onChange={({ value }) => uiVal.set(value)} />
		<Text testID="ui-send" onPress={() => { uiField?.commitComposition(); uiVal.set(""); }}>Send</Text>
		<Text testID="out">{() => otp() + "|" + q() + "|" + uiVal()}</Text>
	</View>;
}
mount(App);`)
	app.Type("label:Base OTP", "a1b2")
	if !app.Exists("text:2028") && !slices.ContainsFunc(app.Texts(), func(s string) bool { return strings.Contains(s, "2028") }) {
		t.Errorf("Calendar defaultMonth 2028-07-01 not shown among %q", app.Texts())
	}
	app.Type("id:ui-in", "hi ")
	app.Compose("id:ui-in", "ni")
	app.Settle()
	app.Press("id:ui-send")
	app.Settle()
	if v := app.Find("id:ui-in"); v.Composing != "" || v.Text != "" {
		t.Fatalf("after ui.Input commitComposition+clear: text=%q composing=%q", v.Text, v.Composing)
	}
	app.Press("id:ui-sel")
	app.Type("label:Find item", "alp")
	if got := app.Find("id:out").Text; got != "A1B2|alp|" {
		t.Fatalf("out = %q, want %q", got, "A1B2|alp|")
	}

	decls := tsx.Declarations()
	for mod, d := range map[string]string{"nsgo/base": decls["types/nsgo/base.d.ts"], "nsgo/ui": decls["types/nsgo/ui.d.ts"]} {
		for _, want := range []string{
			`export type OtpInputValidation = "alphanumeric" | "numeric";`,
			`validation?: OtpInputValidation;`,
			`onQueryChange?: (e: { query: string }) => void;`,
			`export type DateText = string | Date;`,
			`defaultMonth?: DateText;`,
		} {
			if !strings.Contains(d, want) {
				t.Errorf("%s declarations missing %q", mod, want)
			}
		}
		for _, unwanted := range []string{"export interface Time {", "export interface SheetDetent {", "onQueryChange?: (e: { value: string })"} {
			if strings.Contains(d, unwanted) {
				t.Errorf("%s declarations leaked %q", mod, unwanted)
			}
		}
	}
}

func TestShortcutInputAndTreeItemPressFromTSX(t *testing.T) {
	app := run(t, `import { mount, signal, Text, View } from "nsgo";
import { ShortcutInput, Tree } from "nsgo/base";
import { ShortcutInput as UIShortcutInput } from "nsgo/ui";
function App() {
	const baseKey = signal(""), uiKey = signal(""), pressed = signal("");
	return <View>
		<ShortcutInput testID="base-sc" placeholder="Record" onChange={({ value }) => baseKey.set(value)} style={{ width: 160, height: 32 }} />
		<UIShortcutInput testID="ui-sc" placeholder="Record UI" onChange={({ value }) => uiKey.set(value)} />
		<Tree testID="tree" items={[{ id: "a", label: "Alpha" }]} onItemPress={({ id, press }) => pressed.set(id + ":" + press.clickCount)} style={{ width: 200, height: 120 }} />
		<Text testID="out">{() => baseKey() + "|" + uiKey() + "|" + pressed()}</Text>
	</View>;
}
mount(App);`, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	app.Focus("id:base-sc")
	app.Key("ctrl+shift+k")
	app.Focus("id:ui-sc")
	app.Key("alt+p")
	app.Press("text:Alpha")
	if got := app.Find("id:out").Text; got != "ctrl+shift+k|alt+p|a:1" {
		t.Fatalf("out = %q, want %q", got, "ctrl+shift+k|alt+p|a:1")
	}
	decls := tsx.Declarations()
	for mod, want := range map[string]string{
		"types/nsgo/base.d.ts": "onItemPress?: (e: { id: string; press: PressEvent }) => void;",
		"types/nsgo/ui.d.ts":   "export interface ShortcutInputProps",
	} {
		if !strings.Contains(decls[mod], want) {
			t.Errorf("%s missing %q", mod, want)
		}
	}
}
