# D341. A dump keeps the key of Cassandra and the type of an xml column

Status: Amends D296 and D304.

Two dumps lost a part of the schema. Cassandra refused the script of a table with a key of more than one
column, because the script wrote the key once for each column. SQL Server took the script of
a column of the type `xml(app.doc)`, and the copy had the type `xml`, which takes any XML.

## Decision

- `ConstraintColumn.KeyPart` is `partition` or `clustering`, and `ConstraintColumn.Descending` is the order of
  a clustering column. Cassandra and ScyllaDB fill both, from `kind` and `clustering_order` of
  `system_schema.columns`. Both are absent for every other model.
- `Column.Static` says that the rows of a partition share the value of the column. Only a table with a
  clustering key can have such a column, so the dump of these tables needs it.
- `Constraint.PartitionColumns`, `Constraint.Descending` and `Column.Static` of the snapshot hold these facts.
  The script writes `PRIMARY KEY (("a", "b"), "c")`, `STATIC` and `WITH CLUSTERING ORDER BY`.
- `Constraints` of Cassandra still gives a row for each column of the key, because CQL cannot join the names
  in one statement. The dump keeps the first row and takes the columns from `ConstraintColumns`.
- `Column.DataType` of SQL Server is `xml([app].[doc])` or `xml(DOCUMENT [app].[doc])` for a column with a
  schema collection. An alias type has its schema in the same place already.

## What is left

A partition of Cassandra can hold a static value and no row. A read gives that value with NULL for each
clustering column, and Cassandra refuses an INSERT of that row. It is in the backlog.

## Tests

`TestADumpLoadsIntoTheSameProduct` has a table for each. It drops the table, loads the script and the rows,
and compares the snapshots and the rows. It ran on Cassandra 5.0 and 3.11, ScyllaDB 2026.4, and
SQL Server 2025 and 2017.
