package tsx

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// TestWebKeyNamesOnlyTheKeysItKnows checks that webKey spells NSGo's names as
// the web does and leaves a name it does not know, as NSGo gives a web key it
// has no name for, as it is.
func TestWebKeyNamesOnlyTheKeysItKnows(t *testing.T) {
	shift := core.Modifiers{Shift: true}
	for _, c := range []struct {
		e    core.KeyEvent
		want string
	}{
		{core.KeyEvent{Key: "space"}, " "},
		{core.KeyEvent{Key: "f"}, "f"},
		{core.KeyEvent{Key: "f", Modifiers: shift}, "F"},
		{core.KeyEvent{Key: "f24"}, "F24"},
		{core.KeyEvent{Key: "fn"}, "fn"},
		{core.KeyEvent{Key: "fnlock"}, "fnlock"},
		{core.KeyEvent{Key: "ñ", Modifiers: shift}, "Ñ"},
		{core.KeyEvent{Key: "1", Modifiers: shift}, "1"},
	} {
		if got := webKey(c.e); got != c.want {
			t.Errorf("webKey(%+v) = %q, want %q", c.e, got, c.want)
		}
	}
}
