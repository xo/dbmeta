# D310. A loader for the table of the target

Status: Amends D274.

The `usql` maintainers decided on 2026-11-29 that `\copy` builds its INSERT from the dump loader and refuses a database that `dbmeta` does not model. The source of `\copy` is any query, and the table is read from the target. D274 made the loader for a dump, where the snapshot is the source of the values. Six changes make it fit a copy.

1. `NewTargetLoader(snapshot, schema, table, from, policy)` takes a snapshot of the target and the dialect `from` of the driver that gives the values. The loader reads each value by the rules of `from`, which are the session clock of MySQL and the byte order of a SQL Server uuid. An empty `from` means no rule, so a MySQL TIMESTAMP does not move by the offset of the client. `SourceSession(dialect)` gives the statements that set the session of the source. A loader with no source writes no `SelectAll`. A column that the target computes is not moved.
2. `Loader.WithColumns(names...)` keeps the given order. A name with no column is `ErrNotFound`, a computed column is `ErrComputedColumn` and a name given twice is `ErrBadValue`.
3. `Capability.Load` is true when the dialect has type functions, a statement style and a placeholder. It does not need a binary literal, which binding does not use, so Trino, Impala and Hive load and have no `Target`.
4. `Style.BindTimeAsText` binds a date and a time as the text that a script writes. The driver of SQLite binds a `time.Time` as 1920-01-02 00:00:00+00:00 and the script writes 1920-01-02, so SQLite sets it. A product with a session clock binds the clock as text already.
5. `ReadTable(ctx, m, db, schema, table)` reads the columns, the constraints and the identity of one table. `Read` runs every query for the whole schema.
6. `ResolveTable(ctx, m, db, schema, table)` finds a table as the database does. The search path decides on PostgreSQL and DuckDB, the schema of the session decides on MySQL, SQL Server also looks in dbo, SQLite looks in temp and then in main, and Oracle follows a synonym of the schema or of PUBLIC. The statements take the name as it is, because SQL Server, Oracle, SQLite and DuckDB have no escape in LIKE, and the rows are held to the name again.

The loader, `ReadTable` and `ResolveTable` were run on PostgreSQL, MySQL, SQL Server, Oracle, SQLite with both drivers, and DuckDB. Each inserted a row through placeholders and read the date back as 1920-01-02.
