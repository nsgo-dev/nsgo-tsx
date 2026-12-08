package tsx

import (
	"regexp"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-tsx/pkg/nsgopkg"
	"github.com/nsgo-dev/nsgo/core"
)

// TestMenuRolesMatchTheTypes holds the menu roles TSX reads to the MenuRole type desktop.d.ts declares, and to every role core has.
func TestMenuRolesMatchTheTypes(t *testing.T) {
	src, err := typesFS.ReadFile("desktop.d.ts")
	if err != nil {
		t.Fatal(err)
	}
	decl := regexp.MustCompile(`export type MenuRole = ([^;]+);`).FindSubmatch(src)
	if decl == nil {
		t.Fatal("desktop.d.ts declares no MenuRole")
	}
	var typed []string
	for _, m := range regexp.MustCompile(`"(\w+)"`).FindAllSubmatch(decl[1], -1) {
		typed = append(typed, string(m[1]))
	}
	var read []string
	roles := map[core.MenuRole]bool{}
	for name, r := range menuRoles {
		read = append(read, name)
		roles[r] = true
	}
	slices.Sort(typed)
	slices.Sort(read)
	if !slices.Equal(typed, read) {
		t.Errorf("desktop.d.ts has roles %q, TSX reads %q", typed, read)
	}
	for r := core.MenuAbout; r.Label() != ""; r++ {
		if !roles[r] {
			t.Errorf("TSX has no name for the role %q", r.Label())
		}
	}
}

// TestPermissionKeysMatchCoreAndTypes holds types/index.d.ts's Permission union
// and nsgopkg.Capabilities's permissions validation to core.Permissions().
func TestPermissionKeysMatchCoreAndTypes(t *testing.T) {
	src, err := typesFS.ReadFile("index.d.ts")
	if err != nil {
		t.Fatal(err)
	}
	decl := regexp.MustCompile(`export type Permission =([^;]+);`).FindSubmatch(src)
	if decl == nil {
		t.Fatal("index.d.ts declares no Permission")
	}
	var typed []string
	for _, m := range regexp.MustCompile(`"([a-z-]+)"`).FindAllSubmatch(decl[1], -1) {
		typed = append(typed, string(m[1]))
	}
	var coreKeys []string
	for _, p := range core.Permissions() {
		coreKeys = append(coreKeys, string(p))
		c := nsgopkg.Capabilities{Permissions: []string{string(p)}}
		if !c.Allows(core.AccessPermissions, string(p), "") {
			t.Errorf("nsgopkg.Capabilities refuses core permission %q", p)
		}
	}
	slices.Sort(typed)
	slices.Sort(coreKeys)
	if !slices.Equal(typed, coreKeys) {
		t.Errorf("index.d.ts Permission keys %q != core.Permissions() %q", typed, coreKeys)
	}
}
