### Changed

- On native targets `Plugin.Exports` lists nothing once the plugin has stopped (#113 by @oneo-me).

### Fixed

- Read a package's exports, results, errors and props within its time budgets on native targets, and pass `Plugin.Interrupt`'s reason to `done` while an export is looked up (#113 by @oneo-me).
