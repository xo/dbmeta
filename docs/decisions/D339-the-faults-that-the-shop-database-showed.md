# D339. The faults that the shop database showed

Status: Amends D255, D274 and D298.

usql made one sample database, a shop, on PostgreSQL, MySQL, SQL Server, Oracle and ClickHouse for
its website. On 2026-12-26 it reported seven faults that the database showed with v0.55.15. Each one
was reproduced on PostgreSQL 18, MySQL 26.10, SQL Server 2025, Oracle 26ai and ClickHouse 26.11.

## Decision

- `dump.RoutineDefinition` returns the statement that creates one routine. MySQL, MariaDB and DuckDB
  keep the body and the parameters apart, and Oracle keeps the source by line, so
  `Function.Definition` stays absent there. The function reads the missing parts with one more
  query and builds the statement as a dump does.
- `Tables` of Oracle gives a materialized view the type `materialized view`. Oracle lists it as a table
  too, and the row said `table`. A filter on the type `table` leaves it out now.
- The Oracle statements for tables, columns, constraint columns and indexes carry optimizer hints. The
  section below has the times.
- An enum goes to DuckDB as `ENUM('a', 'b')`, written in the column. PostgreSQL names the type of the
  column, so the reader finds the labels in the snapshot. ClickHouse has the labels in the
  text of `Enum8` and `Enum16`. A column of MySQL with an enum was a VARCHAR in DuckDB and is an enum now.
  Every other target gets the string that an enum of MySQL already got.
- A dump to another product gives an index or a key a new name when its schema has the name already.
  The new name is the table, an underscore and the old name, and the statement of an index has a note.
  The first one keeps its name. `Style.IndexNamesPerTable` says that a product needs no new name for an
  index, and MySQL and SQL Server say so.
- A timestamp with seven or eight digits of a second becomes a TIMESTAMP in DuckDB and not a
  TIMESTAMP_NS, and the level is Lossy. A TIMESTAMP_NS ends in the year 2262, and SQL Server writes
  the year 9999 in the period of each current row. A dump of a `datetime2` column to DuckDB needs the
  Lossy level from now on, as a dump to PostgreSQL does. A source with nine digits still gets a
  TIMESTAMP_NS.

## The Oracle statements

`\d products` took 27.7 seconds after the shared pool was flushed and 10.4 seconds the second time. The time is
in the plan. The dictionary views are large statements themselves, and the estimates for them are
wrong, so statistics feedback made Oracle plan each statement again at the second run. The table has
the seconds of one statement for one table of the shop, on 26ai with a warm dictionary.

| Statement | First run before | Second run before | First run now | Second run now |
| --- | --- | --- | --- | --- |
| tables | 7.6 | 3.5 | 3.0 | 0.5 |
| columns | 3.8 | 2.0 | 2.3 | 0.4 |
| constraint columns | 5.6 | 1.8 | 2.7 | 0.2 |
| indexes | 2.7 | 0.8 | 0.3 | 0.02 |

All four turn statistics feedback off. The tables and the indexes also turn off cost based
transformation, adaptive plans and dynamic sampling. The columns and the constraint columns do
not, because the constraint columns took 1.1 seconds at each run with them and 0.2 without. A
read of all tables with the system objects took 1.0 seconds in place of 1.9.

## Rejected

- To write `owner LIKE NVL(@schema, '%')` in place of `(@schema IS NULL OR owner LIKE @schema)`. A read of one
  table took 0.01 seconds. The plan is kept by the text of the statement, so a read of every table
  then used the plan for one table, and the constraint columns did not end in 100 seconds.
- To fill `Function.Definition` in the statement. On Oracle and MySQL it needs an aggregate for each
  row, which can pass the length that the product allows.
- To make each enum with `CREATE TYPE` in DuckDB. ClickHouse and MySQL have no name for one.
- To keep TIMESTAMP_NS and refuse the row. The plan said Exact, and the load failed at the row.

## Test

`TestADumpLoadsIntoDuckDB` moves a table with each of the four faults. `TestARoutineDefinitionCreatesTheRoutine`
drops a function and creates it from its definition, on MySQL, Oracle, DuckDB and PostgreSQL.
`TestOracleTablesNamesAMaterializedView` reads the type.
