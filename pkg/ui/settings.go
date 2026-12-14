package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// syncString keeps s and what JS holds alike: value, when set, initializes s
// and updates it as the prop changes, and onChange hears updates made inside
// the control.
func syncString(cx *core.Scope, s *core.Signal[string], value func() string, onChange func(string)) {
	if value != nil {
		if initial := core.Untracked(cx, value); initial != "" {
			s.Set(initial)
		}
	}
	last := core.Untracked(cx, s.Get)
	if value != nil {
		cx.Effect(func() {
			want := value()
			last = want
			if core.Untracked(cx, s.Get) == want {
				return
			}
			core.Untracked(cx, func() bool { s.Set(want); return true })
		})
	}
	if onChange != nil {
		cx.Effect(func() {
			now := s.Get()
			if now == last {
				return
			}
			last = now
			core.Untracked(cx, func() bool { onChange(now); return true })
		})
	}
}

// Settings is ui.Settings with Category and Query as reactive string props and
// change events instead of Go signals, and HeaderActions as a node slot.
type Settings struct {
	Categories              []ui.SettingsCategory
	Category                func() string
	OnCategoryChange        func(category string)
	Query                   func() string
	OnQueryChange           func(query string)
	Narrow                  func() bool
	Title, SearchLabel      string
	SearchPlaceholder       string
	ResultsTitle, EmptyText string
	OnClose                 func()
	CloseLabel              string
	HideSearch, HideSidebar bool
	HideHeading             bool
	HeaderActions           core.Node
	SectionActions          func(cx *core.Scope, section string) core.Node
	TestID                  string
}

// Render implements core.Node.
func (s Settings) Render(cx *core.Scope) core.Node {
	category := core.NewSignal(cx, "")
	query := core.NewSignal(cx, "")
	syncString(cx, category, s.Category, s.OnCategoryChange)
	syncString(cx, query, s.Query, s.OnQueryChange)
	out := ui.Settings{
		Categories:        s.Categories,
		Category:          category,
		Query:             query,
		Narrow:            s.Narrow,
		Title:             s.Title,
		SearchLabel:       s.SearchLabel,
		SearchPlaceholder: s.SearchPlaceholder,
		ResultsTitle:      s.ResultsTitle,
		EmptyText:         s.EmptyText,
		OnClose:           s.OnClose,
		CloseLabel:        s.CloseLabel,
		HideSearch:        s.HideSearch,
		HideSidebar:       s.HideSidebar,
		HideHeading:       s.HideHeading,
		SectionActions:    s.SectionActions,
		TestID:            s.TestID,
	}
	if s.HeaderActions != nil {
		out.HeaderActions = func(*core.Scope) core.Node { return s.HeaderActions }
	}
	return out
}
