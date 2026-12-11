package tsx

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// titleBarInsets keeps a bar's content clear of the window controls only
// where the bar overlaps them.
func TestTitleBarInsetsCoverOnlyTheOverlapWithTheControls(t *testing.T) {
	window := core.Points(800)
	area := func(left, right core.Points) core.Edges {
		return core.Edges{Top: 28, Left: left, Right: right}
	}
	bar := func(y, left, width core.Points) core.Bounds {
		return core.Bounds{Size: core.Size{Width: width, Height: 28}, Origin: core.Point{X: left, Y: y}}
	}
	cases := []struct {
		name        string
		area        core.Edges
		place       core.Bounds
		left, right core.Points
	}{
		{"full width, controls at the left", area(78, 0), bar(0, 0, window), 78, 0},
		{"full width, controls at the right", area(0, 138), bar(0, 0, window), 0, 138},
		{"a pane past the controls", area(78, 0), bar(0, 240, 560), 0, 0},
		{"a pane narrower than the controls", area(78, 0), bar(0, 50, 750), 28, 0},
		{"a pane before controls at the right", area(0, 138), bar(0, 0, 240), 0, 0},
		{"a bar starting inside the area", area(78, 0), bar(20, 0, window), 78, 0},
		{"a bar below the controls", area(78, 0), bar(28, 0, window), 0, 0},
		{"the lower group of a split", area(0, 138), bar(400, 0, window), 0, 0},
		{"no title bar area", core.Edges{}, bar(0, 0, window), 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			left, right := titleBarInsets(c.area, c.place, window)
			if left != c.left || right != c.right {
				t.Errorf("insets are %v and %v, want %v and %v", left, right, c.left, c.right)
			}
		})
	}
}
