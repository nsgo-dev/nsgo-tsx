//go:build nsgodev

package nsgopkg

// Unsigned returns what c holds as a verified package, for the extensions nsgo dev serves beside the app. Only development builds have it, which run what the dev server compiles unsigned.
func Unsigned(c Contents) *Package {
	return &Package{Info: Info{App: c.App, MinRuntime: RuntimeVersion, Capabilities: c.Capabilities, Extension: c.Extension, CreatedAt: now()}, source: c.Source}
}
