# D340. A dump of some tables holds only what they use

Status: Amends D274.

A filter of `dump.Read` that named tables kept these tables and views, and it kept every type,
sequence and routine of the schema too. So a dump of one table wrote the functions of every other table.
usql asked for a smaller dump on 2026-12-26.

## Decision

- A read with `Filter.Tables` keeps an object of the schema only when a selected table or view uses it.
  The objects are the enums, domains, range types, composite types, collections, table types,
  XML schema collections, sequences, synonyms, routines, partition schemes and partition functions.
- An object is used when its name is in a text of the catalog: the type of a column, a default, a check, an
  index, a trigger, a policy, the key of a partitioned table or the text of a view. An object that is
  used names others in the same way, such as a function that calls a function.
- A name in two schemas keeps both objects, because the text does not always say the schema. A
  snapshot can hold an object too many, and it does not leave out one that a text names.
- A sequence that a selected column owns stays. A sequence that a selected table reads and another table owns
  stays without its owner, because no statement can name a table that is not there.
- The extensions stay. An index can use an operator class of an extension, and the catalog queries do
  not say which extension owns one.
- An event and a trigger of the database are left out, and so are a schema with no object, the grants on
  a schema, and the grants on an object that is left out. A role that only these grants name is left out too.
- `Skipped` lists a type or a routine only when a selected table uses it.
- `Filter.ExcludeTables` alone leaves out the tables and nothing else, as before.

pg_dump writes none of these objects for a table that `-t` names, and says that the dump can fail to load.
A dump here has to load, so it holds what the tables use.

A foreign key to a table that is not selected is still in the script, as in pg_dump, and it fails when the
target does not have the table.

## A schema pattern on Oracle

LIKE of Oracle has no escape character. A filter of one schema with an escaped character, such as
`DUMP\_SEL`, found nothing, and the snapshot was empty with no error. The query gets `_` for an
escaped character now, and the filter is applied to the rows again, as it already was.

## What was rejected

The dependencies of the catalog, such as `pg_depend` and `sys.sql_expression_dependencies`, are exact. Each
product has its own table for them, MySQL has none for a function that a trigger calls, and
PostgreSQL does not record what the text of a function in PL/pgSQL calls.

## Tests

`TestADumpOfSelectedTablesHoldsWhatTheyUse` compares the objects of the snapshot with the expected ones
on PostgreSQL, MySQL, SQL Server, Oracle and DuckDB. It then drops the source, loads the script and
reads the same snapshot again.
