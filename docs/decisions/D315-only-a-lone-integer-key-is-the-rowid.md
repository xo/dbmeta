# D315. Only a lone INTEGER key is the rowid

Status: Decided.

The `dbtpl` maintainers reported on 2026-12-12 that the SQLite model gave the identity `rowid` to the first column of a key of several columns. The statement tested only that the column had a `pk` of 1 and the type `INTEGER`. In a key of several columns, the first column has a `pk` of 1 too.

Only a primary key of one INTEGER column is an alias for the rowid. A key declared `DESC`, and the key of a `WITHOUT ROWID` table, are not. In each of those cases, and in a key of several columns, SQLite makes an index whose origin is `pk`, and `pragma_index_list` shows it. When the key is the alias, there is no such index.

So the identity is `rowid` when the column has a `pk` of 1, its type is INTEGER and the table has no index of origin `pk`. The check is one `pragma_index_list` call for each table that has a column of that kind, and it adds no statement.

The fixture has the three cases, as `grid`, `stack` and `slot`, and `TestSQLiteColumns` reads them.
