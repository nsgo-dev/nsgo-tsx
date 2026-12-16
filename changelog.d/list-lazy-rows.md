### Changed

- A `List` of more than 4,096 rows reads its items and keys only for the rows near its viewport, not every row when it mounts or changes (#74 by @carvalab).
