// Package types embeds the TypeScript declarations for NSGo's built-in TSX modules.
package types

import "embed"

// FS holds the TypeScript declaration files (*.d.ts) for NSGo's modules.
//
//go:embed *.d.ts
var FS embed.FS
