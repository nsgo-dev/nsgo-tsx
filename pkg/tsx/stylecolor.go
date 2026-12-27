package tsx

import (
	"github.com/nsgo-dev/nsgo-tsx/internal/js"

	"github.com/nsgo-dev/nsgo/core"
)

// A style's colors: literal ones, and currentColor and color-mix() of it,
// which core.Color carries directly as deferred color expressions.

func (r *runtime) color(key string, v js.Value) core.Color {
	c, err := core.ParseColor(v.String())
	if err != nil {
		r.warn("style key %q: %v", key, err)
	}
	return c
}

// setColor reads a color where transparent is set apart from an unset
// color (0), such as text color (inherited when unset) and border color
// (draws in the text color when unset); a value that does not read stays
// unset.
func (r *runtime) setColor(key string, v js.Value) core.Color {
	c, err := core.ParseColor(v.String())
	if err != nil {
		r.warn("style key %q: %v", key, err)
		return 0
	}
	return core.SetColor(c)
}

// setBorderColors sets borderColor: every side and BorderColor itself.
func setBorderColors(s *core.Style, c core.Color) {
	s.BorderColor = c
	s.BorderColors = core.AllColors(c)
}

// fadeShadow applies shadowOpacity to s's shadow color, black when it is
// unset.
func fadeShadow(s *core.Style, alpha float32) {
	if s.ShadowColor == 0 {
		s.ShadowColor = core.RGB(0)
	}
	s.ShadowColor = s.ShadowColor.Faded(alpha)
}

// textShadow reads textShadow: of several layers, the widest draws.
func (r *runtime) textShadow(s *core.Style, key string, v js.Value) {
	s.TextShadowColor, s.TextShadowOffset, s.TextShadowRadius = 0, core.Point{}, 0
	for i, sh := range r.shadows(key, v) {
		if i == 0 || sh.Blur >= s.TextShadowRadius {
			s.TextShadowColor, s.TextShadowOffset, s.TextShadowRadius = sh.Color, sh.Offset, sh.Blur
		}
	}
}

// paint reads none, currentColor or a color.
func (r *runtime) paint(key string, v js.Value) core.Paint {
	if v.String() == "none" {
		return core.PaintNone
	}
	return core.PaintColor(r.color(key, v))
}

// shadows reads a CSS list of shadows or a list of layers, { x, y, blur,
// spread, color, inset }.
func (r *runtime) shadows(key string, v js.Value) []core.BoxShadow {
	items := r.arrayItems(v)
	if items == nil {
		sh, ok := cssShadows(v.String())
		r.check(key, v, ok)
		return sh
	}
	out := make([]core.BoxShadow, 0, len(items))
	for _, it := range items {
		o := r.options(it)
		sh := core.BoxShadow{Color: core.CurrentColor, Inset: o.bool("inset", false), Spread: core.Points(o.float("spread", 0)),
			Blur: core.Points(o.float("blur", 0)), Offset: core.Point{X: core.Points(o.float("x", 0)), Y: core.Points(o.float("y", 0))}}
		if c := o.get("color"); defined(c) {
			sh.Color = r.color(key, c)
		}
		out = append(out, sh)
	}
	return out
}
