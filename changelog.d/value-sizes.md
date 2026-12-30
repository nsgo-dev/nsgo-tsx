### Fixed

- Refuse a bundle's array whose `length` is far past the elements it has, and values larger than `Limits.Memory`, with a `RangeError` before the host makes room for them (#113 by @oneo-me).
- Hold a sandboxed component's counts, such as `Rating`'s `max` or a table's `rowCount`, to `Limits.Nodes` and `Limits.Memory` (#113 by @oneo-me).
- Refuse a rich editor's `insertTable` of more than 65,536 cells (#113 by @oneo-me).
