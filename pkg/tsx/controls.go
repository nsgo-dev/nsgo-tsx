package tsx

import (
	"reflect"

	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// The controls of nsgo/base that NSH 0.4.0 added, as Go components, a
// Register per set of events, as each names what its OnChange gives.

var controlEnums = []Option{
	Enum(map[string]base.Axis{"horizontal": base.Horizontal, "vertical": base.Vertical}),
	Enum(map[string]base.LinkOpenWith{"system": base.LinkOpenSystem, "app": base.LinkOpenApp}),
	Enum(map[string]base.SliderScale{"linear": base.SliderLinear, "logarithmic": base.SliderLogarithmic}),
	Enum(map[string]base.AvatarStatus{"idle": base.AvatarIdle, "loading": base.AvatarLoading, "loaded": base.AvatarLoaded,
		"error": base.AvatarError}),
	Enum(map[string]base.PaginationItemKind{"previous": base.PaginationPrevious, "page": base.PaginationPage,
		"ellipsis": base.PaginationEllipsis, "next": base.PaginationNext}),
	Enum(map[string]base.ScrollbarMode{"scrolling": base.ScrollbarScrolling, "hover": base.ScrollbarHover,
		"always": base.ScrollbarAlways}),
	Enum(map[string]base.ScrollbarEntrance{"fade": base.ScrollbarFade, "slideAndFade": base.ScrollbarSlideAndFade}),
	Enum(map[string]base.EmojiCategory{"smileys": base.EmojiSmileys, "people": base.EmojiPeople, "animals": base.EmojiAnimals,
		"food": base.EmojiFood, "travel": base.EmojiTravel, "activities": base.EmojiActivities, "objects": base.EmojiObjects,
		"symbols": base.EmojiSymbols, "flags": base.EmojiFlags, "recent": base.EmojiRecent}),
	Enum(map[string]base.EmojiSkinTone{"default": base.SkinToneDefault, "light": base.SkinToneLight,
		"mediumLight": base.SkinToneMediumLight, "medium": base.SkinToneMedium, "mediumDark": base.SkinToneMediumDark,
		"dark": base.SkinToneDark}),
	Enum(map[string]base.SwipeSide{"closed": base.SwipeClosed, "leading": base.SwipeLeading, "trailing": base.SwipeTrailing}),
	Enum(map[string]base.SwipeActionRole{"default": base.SwipeActionDefault, "destructive": base.SwipeActionDestructive}),
	Enum(map[string]base.Presentation{"popup": base.PresentPopup, "sheet": base.PresentSheet}),
	Enum(map[string]base.OtpInputValidation{"numeric": base.OtpInputNumeric, "alphanumeric": base.OtpInputAlphanumeric}),
	Rename("StartLabel", "startAccessibilityLabel"), Rename("PreviousLabel", "previousAccessibilityLabel"),
	Rename("NextLabel", "nextAccessibilityLabel"), Rename("OverflowLabel", "overflowAccessibilityLabel"),
}

func init() {
	Optional[base.TreeItem]("Children", "Disabled")
	Fields[base.TreeItem](map[string]string{"ID": "id"})
	Fields[base.TreeEntry](map[string]string{"ID": "id"})
	Optional[base.ScrollbarMotion]("Idle", "Enter", "Exit", "Entrance", "ThumbHoverEntrance")
	Optional[base.ScrollbarLook]("Class", "Style", "ThumbClass", "ThumbStyle", "Label")
	Fields[base.ScrollbarLook](map[string]string{"Label": "accessibilityLabel"})
	Optional[base.ScrollbarTheme]("Mode", "Motion", "MinThumbLength", "Vertical", "Horizontal")
	Optional[core.PanActivation]("ActiveOffsetX", "ActiveOffsetY", "FailOffsetX", "FailOffsetY")
	Fields[base.PaginationItem](map[string]string{})
	options := func(extra ...Option) []Option {
		return append(append([]Option{SandboxSafe()}, controlEnums...), extra...)
	}
	Register("nsgo/base", map[string]core.Node{"Toggle": base.Toggle{}}, options(Event("OnChange", "pressed"))...)
	Register("nsgo/base", map[string]core.Node{
		"ToggleGroup":      base.ToggleGroup{},
		"Toolbar":          base.Toolbar{},
		"ToolbarGroup":     base.ToolbarGroup{},
		"ToolbarSeparator": base.ToolbarSeparator{},
		"Link":             base.Link{},
		"AccordionItem":    base.AccordionItem{},
		"AccordionHeader":  base.AccordionHeader{},
		"AccordionTrigger": base.AccordionTrigger{},
		"AccordionPanel":   base.AccordionPanel{},
	}, options(Event("OnOpen", "href"))...)
	Register("nsgo/base", map[string]core.Node{"Accordion": base.Accordion{}}, options(Event("OnChange", "value"))...)
	Register("nsgo/base", map[string]core.Node{"Avatar": base.Avatar{}}, options(Event("OnStatusChange", "status"),
		custom("SrcFunc", func(p *props, v reflect.Value) {
			if p.has("src") {
				v.Set(reflect.ValueOf(func() core.ImageSource { return p.r.imageSource(p.get("src")) }))
			}
		}, "src?: ImageSource"),
		custom("Decorative", func(p *props, v reflect.Value) {
			v.SetBool(p.has("accessibilityLabel") && p.str("accessibilityLabel") == "")
		}))...)
	Register("nsgo/base", map[string]core.Node{"AvatarGroup": base.AvatarGroup{}}, options(
		custom("Children", func(p *props, v reflect.Value) {
			var nodes []core.Node
			for _, item := range p.r.arrayItems(p.get("children")) {
				nodes = append(nodes, lazy{p.r, p.n, func() js.Value { return item }})
			}
			v.Set(reflect.ValueOf(nodes))
		}, "children?: JSX.Element | readonly JSX.Element[]"))...)
	Register("nsgo/base", map[string]core.Node{"Pagination": base.Pagination{}}, options(Event("OnChange", "page"))...)
	Register("nsgo/base", map[string]core.Node{"Slider": base.Slider{}}, options(
		Default("Max", float64(100)), Default("Step", float64(1)),
		typed("Value", custom("Value", func(p *props, v reflect.Value) {
			if p.has("value") {
				v.Set(reflect.ValueOf(func() base.SliderValue { return sliderValue(p.r, p.get("value")) }))
			}
		}, "value?: SliderValue"), reflect.TypeFor[base.SliderValue]()),
		custom("DefaultValue", func(p *props, v reflect.Value) {
			v.Set(reflect.ValueOf(sliderValue(p.r, p.get("defaultValue"))))
		}, "defaultValue?: SliderValue"),
		custom("OnChange", sliderEvent("onChange"), "onChange?: (e: { value: SliderValue }) => void"),
		custom("OnChangeEnd", sliderEvent("onChangeEnd"), "onChangeEnd?: (e: { value: SliderValue }) => void"))...)
	Register("nsgo/base", map[string]core.Node{"Rating": base.Rating{}}, options(Event("OnChange", "value"),
		custom("Star", ratingStar, "star?: (index: number, fill: () => number) => JSX.Element"))...)
	Register("nsgo/base", map[string]core.Node{"NumberInput": base.NumberInput{}}, options(Event("OnChange", "value"), Event("OnSubmit", "value"))...)
	Register("nsgo/base", map[string]core.Node{"OtpInput": base.OtpInput{}}, options(Event("OnChange", "value"), Event("OnComplete", "value"))...)
	Register("nsgo/base", map[string]core.Node{"ShortcutInput": base.ShortcutInput{}}, options(Event("OnChange", "value"))...)
	Register("nsgo/base", map[string]core.Node{"Tree": base.Tree{}}, options(Event("OnExpandedChange", "expanded"),
		Event("OnSelectedChange", "selected"), Event("OnExpand", "id"), Event("OnCollapse", "id"), Event("OnAction", "id"),
		Event("OnItemPress", "id", "press"))...)
	Register("nsgo/base", map[string]core.Node{
		"Carousel":               base.Carousel{},
		"CarouselContent":        base.CarouselContent{},
		"CarouselItem":           base.CarouselItem{},
		"CarouselPrevious":       base.CarouselPrevious{},
		"CarouselNext":           base.CarouselNext{},
		"CarouselPagination":     base.CarouselPagination{},
		"CarouselPaginationItem": base.CarouselPaginationItem{},
	}, options(Event("OnChange", "index"))...)
	Register("nsgo/base", map[string]core.Node{"Scrollbar": base.Scrollbar{}}, options(
		Flag("Horizontal", "axis", "horizontal", `"horizontal" | "vertical"`))...)
	// A theme restyles the whole window's scroll bars, not a sandbox's alone.
	RegisterStatics("nsgo/base", "Scrollbar", map[string]any{"setTheme": base.SetScrollbarTheme})
	Register("nsgo/base", map[string]core.Node{"EmojiPicker": base.EmojiPicker{}}, options(
		Event("OnQueryChange", "query"), Event("OnCategoryChange", "category"), Event("OnSkinToneChange", "tone"),
		Event("OnSelect", "emoji"), Event("OnHighlightChange", "emoji"),
		Rename("NoCategories", "showCategories"), Rename("NoSkinTone", "showSkinTone"),
		// The search field is a core.Input, which JS has no value of.
		Omit("SearchField"))...)
	Register("nsgo/base", map[string]core.Node{"SwipeActions": base.SwipeActions{}}, options(
		Event("OnOpenChange", "side"), Rename("Child", "children"),
		// A group coordinates the rows' state in Go.
		Omit("Group"))...)
	Register("nsgo/base", map[string]core.Node{"FloatingWindow": base.FloatingWindow{}}, options(
		Event("OnDragStart", "offset"), Event("OnDrag", "offset"), Event("OnDragEnd", "offset"),
		// A stack keeps the windows' z-order and offsets in Go; Content takes a handle of Go pan and position callbacks.
		Omit("Stack", "Content"))...)
	Shape("SliderValue", `export type SliderValue = number | [number, number];`, func(base.SliderValue) map[string]any { return nil }, nil)
}

// ratingStar draws each star with the star prop, which reads its fill
// through an accessor that follows the score.
func ratingStar(p *props, v reflect.Value) {
	if !p.has("star") {
		return
	}
	r := p.r
	v.Set(reflect.ValueOf(func(i int, fill func() float64) core.Node {
		render := p.peek("star")
		f := r.accessor(func() js.Value { return r.vm.ToValue(fill()) })
		return r.region(func() js.Value { return r.call(render, r.vm.ToValue(i), f) })
	}))
}

// sliderValue reads a number or [start, end].
func sliderValue(r *runtime, v js.Value) base.SliderValue {
	if items := r.arrayItems(v); len(items) == 2 {
		return base.RangeValue(items[0].ToFloat(), items[1].ToFloat())
	}
	if !defined(v) {
		return base.SingleValue(0)
	}
	return base.SingleValue(v.ToFloat())
}

// sliderEvent gives prop's handler { value }, a number or [start, end].
func sliderEvent(prop string) func(p *props, v reflect.Value) {
	return func(p *props, v reflect.Value) {
		h := p.handler(prop)
		if h == nil {
			return
		}
		r := p.r
		v.Set(reflect.ValueOf(func(value base.SliderValue) {
			o := r.vm.NewObject()
			if value.Range {
				_ = o.Set("value", r.vm.NewArray(value.Start, value.End))
			} else {
				_ = o.Set("value", value.End)
			}
			h(o)
		}))
	}
}

// scrollbarTheme is the ScrollbarTheme a view's scrollbar prop gives, nil
// for true, false and none.
func (r *runtime) scrollbarTheme(v js.Value) core.ScrollbarMaker {
	o, ok := v.(*js.Object)
	if !ok || !defined(v) {
		return nil
	}
	theme := new(base.ScrollbarTheme)
	reflect.ValueOf(theme).Elem().Set(r.decode(o, reflect.TypeFor[base.ScrollbarTheme]()))
	return theme
}

// SettingsDialogOptions are the face of nsgo/ui's SettingsDialog: its content
// gets narrow as a function, as Go's func(narrow func() bool) declares it,
// which reflection cannot write.
func SettingsDialogOptions(openReason Option) []Option {
	return []Option{
		openReason,
		custom("Content", func(p *props, v reflect.Value) {
			r := p.r
			v.Set(reflect.ValueOf(func(narrow func() bool) core.Node {
				render := p.peek("content")
				if !defined(render) {
					// ui's SettingsDialog calls Content without a nil check, so
					// an app that gives none gets a dialog that draws nothing.
					return core.View{}
				}
				n := r.accessor(func() js.Value { return r.vm.ToValue(narrow()) })
				return r.region(func() js.Value { return r.call(render, n) })
			}))
		}, "content: (narrow: () => boolean) => JSX.Element"),
	}
}
