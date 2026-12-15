### Changed

- A `List` reads its items array as its rows show, not all at once, and reads a key only where the core compares or shows a row: a list of 1,000,000 rows with a `keyExtractor` reads its live cells' keys at mount, not every row's.
