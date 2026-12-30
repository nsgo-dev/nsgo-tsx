# Changelog

## [0.3.0] - 2026-12-30

NSGo TSX 0.3.0 aligns with NSGo 0.8.0 and adds extension packages, desktop file dialogs, `SplitView`, `MenuButton`, sheet detents, and async signals; rich-editor `Mention` needs a small update.

### Highlights

- **Extension packages.** Run signed extensions in isolated sandboxes with versioned host APIs, per-extension OTA updates, and `nsgo dev` live reload. (#87, #102 by @houko)
- **Desktop file dialogs.** Open native file/folder pickers, save dialogs, `openPath`, and `revealPath` in `nsgo/desktop` on macOS, Windows, and Linux. (#88, #104 by @carvalab)
- **SplitView, MenuButton, and sheet detents.** Build resizable multi-column layouts, open system menus, and snap bottom sheets and phone dialogs to detents. (#92, #103 by @houko)
- **Async reactive primitives.** Add `linkedSignal`, async `computed`, and `<Loading>` to `nsgo` for writable derived state and async loading boundaries. (#82, #85 by @oneo-me)

### Changes

- Breaking: Replace `Mention` `captureKeys`, `lastKey`, and `keyCount` with `Mention({ onKey })` in `nsgo/richeditor`. (#99 by @rxliuli, @houko)
- Expose `BackHandler` `ignoreEscape`, `onForwardPress`, and `onSwipeNav` in `nsgo/mobile`. (#99 by @rxliuli)
- Expose `text` on a rich editor's `suggestion(key)`. (#99 by @rxliuli)
- Resolve `tsconfig.json` `compilerOptions.paths` aliases when bundling. (#90 by @QuentinHsu)
- Add `Scrollbar.setDefaultTheme()` to `nsgo/ui` for overlay scroll bars from TSX. (#98, #100 by @houko)
- Expose `onPanelDropOutside` on `DockArea` in `nsgo/base` and `nsgo/ui`. (#93 by @houko)
- Expose `commitComposition()` on `YNode` to end active IME composition on `<Input>`. (#89, #91 by @rxliuli)
- Require NSGo 0.8.0. (#93, #107 by @houko, @oneo-me)
- Declare static component functions in generated TypeScript types. (#98, #100 by @houko)
- Enforce a sandboxed bundle's capabilities when the host invokes callbacks it exported. (#104 by @houko)

### Migrating from 0.2

```diff
- Mention({ char: "@", captureKeys: ["ArrowDown", "Enter"] })
+ Mention({ char: "@", onKey: (key) => handleKey(key) })
```
