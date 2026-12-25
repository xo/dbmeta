# D338. A dump loads into the product that it came from

Status: Amends D302, D303 and D304.

usql reported on 2026-12-26 that a dump of ClickHouse, Cassandra, CockroachDB and QuestDB did
not load into the same product. `TestABasicDumpMovesATable` moves a table between two products
and never into the same one, where the type of a column is the text of the catalog. So no
test read that path.

## Decision

- ClickHouse: a type that already says Nullable gets no second one. A column with the type
  `LowCardinality(Nullable(String))` is nullable in `Columns`, which called it not nullable before.
- Cassandra: `Style.UnorderedKey` says that the product refuses `ORDER BY` for a whole table.
  `Loader.SelectAll` then writes none, and `Loader.Ordered` is false.
- CockroachDB: `Style.SystemSchemas` names the schemas that the queries of a model list and that a
  dump leaves out. It holds `crdb_internal`. The queries still list it, as D128 decided. A
  filter that sets `WithSystem` or names the schema with no wildcard reads it. The columns are
  read with one query for each schema, because a query for every schema took 21 seconds on
  26.4.2, and nearly all of that was `crdb_internal`.
- QuestDB: `Columns` reads `information_schema.questdb_columns`, which names the types of QuestDB. The
  view `information_schema.columns` gave the types of PostgreSQL, such as `character varying`
  for a SYMBOL and `unknown` for a DECIMAL, and QuestDB takes neither in a CREATE TABLE. Both
  views have the same rows on 9.4.3, 10.0.1 and 10.3.0.

The test then found values that did not load:

- An array, a tuple or a map of ClickHouse and a collection of Cassandra were written as JSON in a
  string. `Style.ValueLiteral` of each model writes them now, and `dump.Literal` writes the
  values inside.
- CQL refuses a string for a uuid. `Style.BareUUID` writes one with no quotes. This holds for a dump
  from another product too.
- A column of ClickHouse with a zone of its own, such as `DateTime('Asia/Tokyo')`, read the text
  of an instant as a clock in that zone, so the value moved by 9 hours with no error. The literal is now
  `fromUnixTimestamp64Micro` or `fromUnixTimestamp64Nano`, which names no clock.
- A decimal of another product with no declared digits becomes a double in QuestDB, and its literal kept the
  suffix `m`, which a double refuses. It has no suffix now.

## Rejected

- To translate the PostgreSQL names of QuestDB to its own in the dump. A SYMBOL becomes a VARCHAR
  that way, and a DECIMAL has no digits left to write.
- To hide `crdb_internal` in the queries. D128 rejected it, and a dump does not need it.

## Test

`TestADumpLoadsIntoTheSameProduct` dumps a table of each of the four products, drops it, loads the script
and the rows as literals, and compares the rows.
