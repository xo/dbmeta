# D326. rqlite and libSQL read main only, and a pragma join has a fixed order

Status: Decided. Amends D325.

D325 made the SQLite statements read the temp schema and every attached database. The two servers that share those statements, rqlite and libSQL, were measured afterward on rqlite 10.8.0, which runs SQLite 3.54.1, and on libSQL 0.24.33, which runs SQLite 3.45.1.

## What each server answers

Without a schema, both servers answer `main` and nothing else, as D325 requires. The test `TestSQLiteTempAndAttached` checks that for every kind on both servers.

Neither server can show a temp object or an attached database. rqlite answers `ATTACH` with the error "too many attached databases - max 0". It accepts `CREATE TEMP TABLE`, but the HTTP API runs each statement on a connection of its own, so the table is gone at the next statement and `pragma_table_list` never shows it. libSQL refuses both: sqld parses each statement itself and answers "unsupported statement" for `CREATE TEMP TABLE` and for `ATTACH DATABASE`. The test skips the rest of its checks on these two servers and says why. Nothing is faked.

## A fault in the order of a pragma join

On libSQL, SQLite 3.45.1 planned the join of `pragma_table_list`, `pragma_index_list` and `pragma_index_xinfo` so that the last pragma returned no row. IndexColumns and the unique index half of ConstraintColumns lost every row. The same statement was right on SQLite 3.53 and later and on rqlite.

The two statements now write `CROSS JOIN` for the two pragmas that depend on the one before them. `CROSS JOIN` makes SQLite keep the order that is written, which is the only order that can work, because each pragma takes a value from the one before it. It changes nothing on a newer SQLite, so there is no fragment for libSQL.
