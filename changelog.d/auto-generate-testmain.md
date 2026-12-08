### Fixed

- Generate `TestMain` calling `nsgotest.Main` in the TSX test plugin's `test_test.go` when the package does not already declare one, so `nsgo test -target` works without hand-written Go test files (#24 by @oneo-me).
