### Added

- Add NSH's `backgroundClip: "text"` style key, which fills the glyphs of a `Text` with its background and gradients (#105 by @carvalab).

### Fixed

- Draw no text for a style object's `color: "transparent"`, which drew the inherited text color (#105 by @carvalab).
