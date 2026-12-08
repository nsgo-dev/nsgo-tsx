### Added

- Expose `nsgo/ui` device adaptation (`setAdapt`, `adaptOf`) and `Dialog`'s `backdropStyle` override (#28 by @oneo-me).
- Expose `YNode.scrollBy`, `List` `rowType`/`maxCells`, `View` text selection actions, `Input.onTextCommand`, `Image.maxPixels`, and `keymap.bind` `focusWithin` (#28 by @oneo-me).
- Expose new `Terminal` props, command-mark/scroll actions, and `TerminalRef` methods (#28 by @oneo-me).

### Changed

- Breaking: Remove automatic device adaptation, `Switch.variant`, and popup `presentation` in `nsgo/ui` in favor of `setAdapt` (#28 by @oneo-me).
