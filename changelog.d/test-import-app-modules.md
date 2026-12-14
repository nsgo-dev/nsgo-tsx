### Fixed

- Run TSX test files inside a TSX runtime so tests can import the app's own modules, NSGo modules (`nsgo`, `nsgo/base`, `nsgo/ui`), registered Go modules and bundled assets directly alongside `open()` (#47).
