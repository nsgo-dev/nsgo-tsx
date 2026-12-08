### Added

- Expose `nsgo/ui` device adaptation (`setAdapt`, `adaptOf`) and `Dialog`'s `backdropStyle` override (#28 by @oneo-me).
- Expose `scrollBy` on `YNode`, `rowType` and `maxCells` on `List`, `onTextSelection`, `selectionActions` and `onSelectionAction` on `View`, `onTextCommand` on `Input`, `maxPixels` on `Image`, and `focusWithin` on `keymap.bind` (#28 by @oneo-me).
- Expose `Terminal`'s `onOpenLink`, `onDir`, `onOutput`, `onCommandMark`, `noLinkHighlight`, `optionAsMeta`, `passKeys`, `cols`, `rows`, command-mark/scroll actions, and new `TerminalRef` methods (#28 by @oneo-me).

### Changed

- Breaking: `nsgo/ui` controls no longer adapt to touch screens, narrow windows or system controls automatically and removed `Switch`'s `variant` prop and popup `presentation` props; call `setAdapt({ touch, compact, system })` from `nsgo/ui` to opt in (#28 by @oneo-me).
