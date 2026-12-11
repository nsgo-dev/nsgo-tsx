package tsx

import (
	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// nsgo/desktop's parts that need more than a mapping (NSH's desktop.rs and
// nsh-base's title_bar.rs): the tray icon, the application's events, the
// displays and TitleBar.

func init() {
	moduleTable["nsgo/base"] = append(moduleTable["nsgo/base"], faceExport("TitleBar", titleBarFace))
}

// tray is Tray: the icon it added, and the options it last heard, which the
// icon's drawing, its menu and its click read.
type tray struct {
	icon *core.Tray
	opts *core.Signal[js.Value]
}

// trayModule is Tray, an object of its functions.
func (r *runtime) trayModule() js.Value {
	o := r.vm.NewObject()
	t := &tray{opts: core.NewSignalFunc[js.Value](r.cx, js.Undefined(), strictEquals)}
	_ = o.Set("set", r.function(func(call js.FunctionCall) js.Value {
		t.set(r, arg(call, 0))
		return js.Undefined()
	}))
	return o
}

// set shows the app's tray icon as options say, follows them when it shows
// already, and takes it away when they are null.
func (t *tray) set(r *runtime, options js.Value) {
	if !defined(options) {
		t.opts.Set(js.Undefined())
		t.icon.Remove()
		t.icon = nil
		return
	}
	t.opts.Set(options)
	p := r.options(options)
	if t.icon != nil {
		t.icon.SetTitle(p.str("title", ""))
		t.icon.SetTooltip(p.str("tooltip", ""))
		return
	}
	t.icon = desktop.NewTray(r.cx, desktop.TrayOptions{
		Title:   p.str("title", ""),
		Tooltip: p.str("tooltip", ""),
		View:    func(*core.Scope) core.Node { return r.trayIcon(r.options(t.opts.Get())) },
		OnClick: func() {
			if h := r.options(t.opts.Get()).get("onClick"); isFunction(h) {
				r.call(h)
			}
		},
		Menu: func() []core.MenuItem { return r.menuItems(r.options(t.opts.Get()).get("menu")) },
	})
}

// trayIcon draws the icon the tray's options name: an image, or an SVG
// document.
func (r *runtime) trayIcon(p opts) core.Node {
	icon := r.menuIcon(p.get("icon"))
	if icon.SVG != nil {
		return core.Icon{SVG: icon.SVG, Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}
	}
	return core.Image{Source: icon.Source, ResizeMode: core.Contain}
}

// applicationModule is Application: the app's events and its end.
func (r *runtime) applicationModule() js.Value {
	o := r.vm.NewObject()
	_ = o.Set("on", r.function(func(call js.FunctionCall) js.Value {
		return r.applicationOn(stringOf(arg(call, 0)), arg(call, 1))
	}))
	if !r.withholds("nsgo/desktop", "Application.quit") {
		_ = o.Set("quit", r.function(func(js.FunctionCall) js.Value {
			r.cx.Quit()
			return js.Undefined()
		}))
	}
	return o
}

// applicationOn adds a listener of event, which runs while the owner it was
// added under lives, and returns the function that stops listening.
func (r *runtime) applicationOn(event string, listener js.Value) js.Value {
	if event != "reopen" {
		panic(r.vm.NewTypeError("nsgo/desktop: Application.on takes \"reopen\""))
	}
	if !isFunction(listener) {
		panic(r.vm.NewTypeError("nsgo/desktop: Application.on takes a function"))
	}
	owner := r.cx.Child()
	owner.Run(func() { owner.OnReopen(func() { r.call(listener) }) })
	return r.function(func(js.FunctionCall) js.Value {
		owner.Dispose()
		return js.Undefined()
	})
}

// displayValue is a display the platform reports: { id, bounds,
// visibleBounds, scale, main, refreshRate }.
func (r *runtime) displayValue(d core.DisplayInfo) *js.Object {
	o := r.vm.NewObject()
	_ = o.Set("id", d.ID)
	_ = o.Set("bounds", r.bounds(d.Frame))
	_ = o.Set("visibleBounds", r.bounds(d.VisibleFrame))
	_ = o.Set("scale", js32(d.Scale))
	_ = o.Set("main", d.Main)
	_ = o.Set("refreshRate", d.RefreshRate)
	return o
}

// titleBarFace is <TitleBar>: the row an app draws as its window's title bar
// while the system's is hidden. A drag on it moves the window, and its
// content keeps clear of the system's window controls where the bar meets
// them, as in a split whose bar starts past the traffic lights. It reads the
// window it draws in.
func titleBarFace(p *props) core.Node {
	place := core.NewSignal(p.cx, core.Bounds{})
	return core.View{
		Class:    p.class(),
		Children: p.children(),
		TestID:   p.str("testID"),
		Ref:      p.n.ref,
		Desktop:  core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		OnLayout: func(core.Bounds) {
			// Where the bar is in the window, which its frame in its parent
			// does not say.
			if b, ok := p.n.ref.Bounds(); ok {
				place.Set(b)
			}
		},
		StyleFunc: func() core.Style {
			s := p.style()
			s.Direction, s.AlignItems, s.FlexShrink = core.Row, core.AlignCenter, core.NoShrink
			area := desktop.TitleBar(p.cx)
			if s.MinHeight == (core.Length{}) {
				s.MinHeight = core.Pt(area.Top)
			}
			left, right := titleBarInsets(area, place.Get(), p.cx.Env().Window().Width)
			if left > 0 || right > 0 {
				// The window controls sit at the window's physical edges.
				s.PhysicalEdges.Padding |= core.SidesHorizontal
			}
			s.Padding.Left += left
			s.Padding.Right += right
			return s
		},
	}
}

// titleBarInsets are the insets that keep a bar's content clear of the
// system's window controls, only where the bar overlaps them: area is the
// window's title bar area, which the controls take from the window's top,
// place where the bar is in the window and window the window's content width.
func titleBarInsets(area core.Edges, place core.Bounds, window core.Points) (left, right core.Points) {
	if place.Origin.Y >= area.Top || place.Origin.Y+place.Size.Height <= 0 {
		return 0, 0
	}
	rightGap := window - (place.Origin.X + place.Size.Width)
	return max(area.Left-place.Origin.X, 0), max(area.Right-rightGap, 0)
}
