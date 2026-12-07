### Fixed

- Run a registered Go function taking a leading `*core.Scope` under the bundle's scope, so its `Key.Use` finds the bundle's values while a host renders the JS calling it (#21 by @oneo-me).
