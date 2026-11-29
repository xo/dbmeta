# D311. The model quotes a string and a name

Status: Amends D127.

The `usql` maintainers decided on 2026-11-30 that `:'name'` and `:"name"` take their quoting from `dbmeta`. Before, `usql` wrote the same text on every database: quotes around the value and each quote doubled. That is wrong where the server reads an escape.

`dump.QuoteLiteral(dialect, value, quoting)` writes a string literal that the server reads back as the same string. `dump.QuoteIdentifier(dialect, name)` does the same for a quoted name. Both use the statement style of the dialect, so a derived product such as TiDB or CockroachDB answers as its parent does. Neither takes a database.

A connection is not needed in one case only. MySQL and MariaDB read a backslash as an escape unless `sql_mode` holds `NO_BACKSLASH_ESCAPES`. A value with no backslash is the same in both modes, so it needs nothing. A value with a backslash needs the `Quoting` that `Dialect.Quoting` reads, and without it the answer is `ErrQuotingUnknown`. A client reads the state once for each session. PostgreSQL needs no state, because a value with a backslash is written as `E'...'`, which reads the same whatever `standard_conforming_strings` is. PostgreSQL 19 refuses to turn that setting off at all.

The functions refuse a value that the product cannot carry with `ErrInvalidString`. That is a NUL on every product, and a double quote in a name on Oracle, which has no escape for one.

Two details follow from psql. The `E'...'` form has no space before it, and psql writes one, so a client that wants the same text adds the space. SQL Server writes `N'...'` so that no character is lost to the code page.

The measurement found one fault. ClickHouse reads a backslash as an escape inside a quoted name, so a name that ended in a backslash escaped its closing quote. `quoteIdentifier` in the ClickHouse model doubles the backslash now, and the dump takes the fix too.

Every hostile value was written and read back, as a literal and as a name, on PostgreSQL 19, MySQL 26.10 in both modes, MariaDB 13.1 in both modes, SQL Server 2022, Oracle 26ai, ClickHouse 26.11, CockroachDB 26.4.1, CrateDB 6.5.1, SQLite with both drivers and DuckDB. PostgreSQL 18 ran with the setting on and off. Products not listed use the style written for the dump and were not run.
