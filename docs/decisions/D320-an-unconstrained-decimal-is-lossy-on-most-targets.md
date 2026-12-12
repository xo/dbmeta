# D320. An unconstrained decimal is lossy on most targets

Status: Decided.

The `usql` maintainers reported that `usql sq:northwind.db --dump --target duckdb` stops with an error about columns that have no allowed type in the target. The columns are declared `numeric` with no precision. The flag `--allow-lossy` did not help.

SQLite reads a column declared `numeric` as a decimal with the precision 0, which means that no limit is known. SQLite stores such a number as a real, so the value is not exact in the source either. The DuckDB model returned `ErrNoEquivalent` for a precision of 0. A policy cannot override that error, so a dump of any SQLite database with a `numeric` column to DuckDB was impossible.

A decimal of unknown precision is now written as the floating point type of the target, at the Lossy level, with a note. The note says that the decimal has no declared precision and that the float is not exact. The function `dump.UnboundedDecimal` builds that rendering, and each model passes the name of its own float. A user who passes `--allow-lossy` gets a working dump and a warning. A user who does not pass it still gets the error, because the level is Lossy.

These targets changed, with the float that they use: Avatica `DOUBLE`, ClickHouse `Float64`, CrateDB `double precision`, Databend `DOUBLE`, DuckDB `DOUBLE`, Exasol `DOUBLE PRECISION`, Firebird `DOUBLE PRECISION`, HANA `DOUBLE`, MySQL `double`, QuestDB `double`, Spanner `FLOAT64`, SQL Server `float` and Vertica `FLOAT`. A precision above the maximum of the target is not changed and still has no equivalent in most of them.

These targets are not changed. Oracle writes `NUMBER` with no limit, which is exact. PostgreSQL writes `numeric` with no limit, which is exact. SQLite writes `numeric`, which is already Lossy. Cassandra writes `decimal`, which has no limit. TiDB, Vitess, SingleStore, CockroachDB and the other products that share a model follow the model they share.

No earlier decision set the old behavior, so D320 amends none.

`TestASQLiteNumericColumnIsLossyOnATargetWithAFloat` in `dump/unbounded_test.go` makes a plan from a SQLite column of `numeric` to each of these targets.
