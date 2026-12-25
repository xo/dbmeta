# D334. Syntax says which dialects nest block comments

Status: Amends D143.

In PostgreSQL a block comment can hold another one, so `/* a /* b */ c */` is one comment. In SQLite the first `*/` ends the comment, and `c */` is an error. A client that splits text into statements must know which rule the product follows. usql asked for it on 2026-12-25.

`Dialect.Classify` ended every comment at the first `*/`. So it read `/* a /* n */ b */ insert into t values (1) returning id` as a statement `B` that returns no rows, and usql did not print the rows.

## Decision

`Syntax.NestedComments` is true when a block comment can hold another one. It is true only where `BlockComments` is. `Classify` reads it.

The probe is a statement with `/* a /* b */ c */`. A product whose comments nest runs it, and any other refuses it. `TestNestedCommentsIsMeasured` sends it to a server and holds the model to the answer.

| How it was decided | Nests | Does not nest |
| --- | --- | --- |
| Run on a server | PostgreSQL, SQL Server, DuckDB, ClickHouse, CockroachDB, QuestDB, Vertica and Elasticsearch | MySQL, MariaDB, TiDB, Vitess, SingleStore, Oracle, SQLite, libSQL, rqlite, CrateDB, Trino, Presto, Firebird, YDB, Cassandra, ScyllaDB, Neo4j, SurrealDB, ArangoDB, Solr, Avatica, InfluxQL, Spanner, Drill, OpenSearch, Druid, Impala, Couchbase, Exasol and SAP HANA |
| The documentation or the grammar of the product says so | Databricks | BigQuery, and Athena, which runs Trino |
| The parser of another project says so | | Snowflake |
| Nothing says so | | Redshift, MaxCompute and Tablestore |

The newest release of each product ran, except for Vitess, where 23.0.9 ran because 24.0.6 did not start. The oldest release of each server product that nests ran too, except for the SQL Server releases that need a Windows machine, and gave the same answer. For SQL Server that was 2017.

CrateDB takes its model from PostgreSQL and has a parser of its own, so it sets the field to false. CockroachDB takes the value of PostgreSQL, and a server confirmed it.

False is what every client did before, so an unknown product keeps its behavior. Redshift is the one to check first, because it comes from PostgreSQL. `docs/BACKLOG.md` holds the three.
