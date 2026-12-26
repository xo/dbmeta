# Backlog

This document lists work that is known and not done. Each item names the
decision or the measurement that found it.

A decision is not a backlog item. It goes in [`decisions/`](decisions/README.md).
A question for a maintainer goes at the end of [`PLAN.md`](PLAN.md), under Open questions
for a maintainer. When an item here is done, delete it, and record in `decisions/`
anything that was decided on the way (D110).

## Dumps

### Write a compound key of Cassandra

`Constraints` gives a row for each column of a key and no row says whether the column is in the
partition key or the clustering key. A dump of a table with
`PRIMARY KEY ((a, b), c)` therefore writes the key once for each column, in the wrong order, and
Cassandra refuses the script. The catalog has both facts, in `kind` and `clustering_order` of
`system_schema.columns`, so the key needs a field that holds them. Found with D338.

### Write a duration of Cassandra and bind a collection

A duration is written as a string, and CQL refuses it. It takes `P1M2DT3H` with no quotes, and no
fraction of a second in that form. `Loader.Args` gives a list, a map or a tuple of ClickHouse and
Cassandra as JSON text, which neither product takes for a placeholder, so a client writes
those rows as literals. Found with D338.

### Dump a composite type of CockroachDB

A dump of a schema of CockroachDB 26.4.2 that holds the type `pair AS (a int, b text)` writes the schema and
not the type, and says nothing about it. Found with D338.

### Leave out what the selected tables do not need

`dump.Read` with a filter of tables reads the types, the sequences and the routines of the whole
schema, so `usql --dump --table` writes them all. usql asked for this on 2026-12-26 and plans it
for v0.23.0. Decide which of those objects a selected table depends on: the type of a column, the
sequence of a default, and the function of a default, a check or a trigger.

### Make the Oracle copy of northwind compare equal

`TestOracleCopiesTheNorthwindFixture` fails on 26ai when the northwind fixture is loaded, and it is skipped
without the fixture. The copy holds the constraints that have no name in another order. The output
is the same with v0.55.15 and with the changes of D339. Compare these constraints by their content.

### Find why the parity of CockroachDB failed once

`TestPrivilegeParity/cockroachdb/same/owner` reported more rows of extended statistics than the
administrator has, in one run of the whole suite on 26.4.2. The test passes alone. A table that
an earlier test left is one possible cause, and nobody checked it. Found with D338.

## Servers

### Finish the native clients of dbrun cli

D236 added `dbrun cli`. Three things are left:

1. The maintainers chose on 2026-10-22 that `cqlsh` and `sqlplus` keep the password as an
   argument, with a note, and that `dbrun` writes no temporary file for them.
   Nine clients take it that way: `sqlplus`, `cqlsh`, `mongosh`, `hdbsql`,
   `arangosh`, `rqlite`, `cbq`, `ksql` and `exaplus`. The last seven need a
   measurement of what each client offers.
2. Only `psql`, `mysql` and `mariadb` were run, and `psql` on Redshift. Run the
   other clients against a server and correct the forms that are wrong.
3. Redshift, Neon and PlanetScale have a client. The other hosted services have
   none, and each one says why in `hosted/hosted.go`. A hosted service has one
   credential, so `--as` is not supported. Running a client inside the
   container when the host has none is open. The maintainers chose host only for now.

### Measure the new SingleStore image

SingleStore image 0.2.93 was built on 2026-12-07, and the pin is 0.2.85. The engine that it holds is
not known until `dbrun` starts it. Start it, read the engine, and then move the pin (D235, D330).

### Add HANA 2.00.089 when its records are worth the work

SAP published the tag 2.00.089.06.20261109.1 on 2026-12-09. D333 leaves it out for now, because a
fourth release moves the host port of every server after it, and the parity and conformance
records are of 2.00.088. When it is added, record both again.

### Find why the Hive setup fails on a slow machine

The Hive setup fails on a GitHub runner, soon after HiveServer2 first answers,
with a SerDeException: "proto.class has to be set". It comes from one of the
`PROTO_` tables at the end of the schema script, which dbmeta does not read.
It never failed on a development machine. D105 runs the setup again after a
failure, and D107 made the script safe to run twice, so a retry can get past
it. The cause is not known.

### Read the log when Oracle 21c does not answer

`oracle-21c` did not answer in five minutes on one CI run, and it answers in
under a minute on every other run. The cause was not recorded. D105 now
prints the last 20 lines of the container's log when a server never answers.
When it happens again, read that log and decide whether the entry needs a
change.

### Find why oracle-26ai and QuestDB failed in CI

On 2026-10-08 the first CI run on 90d0261 failed two jobs, and both passed when
rerun, so neither touches that change. `oracle-26ai` failed in the image's
setup, when it reset the SYSTEM password, with ORA-65048 on `ALTER USER SYSTEM`.
It failed again on 76f266b the same day, at the same statement, with ORA-04021,
a timeout while it waited to lock an object. So the setup of the 26ai image
races a job that the database starts itself, and two runs in about thirty
lost. `questdb-9.4.3` failed once, in `TestQuestDBFixtureObjects` at
`questdb_test.go:216`, with the view `recent` listed and the view `book`
missing. The cause of neither is known. For Oracle, read what the image runs
at start and whether `dbrun` can wait for it, or start the server again when
that statement fails.

`questdb-9.4.3` and `questdb-10.0.1` each failed once on 2026-10-10, in
`TestPrivilegeParity` for the read-only principal: the `tables` query read "the
same rows with different values". The cause was `Table.Rows` (D207), which reads
`table_row_count`: a WAL table applies its writes later, so the count differed
between two reads, and the setup waited only for the table `book`. The setup now
waits until `wal_tables()` shows no table with `sequencerTxn` above `writerTxn`.
If the failure returns, read the log first.

### Find why Databend's first start can fail

The first start of `databend-1.2.948` after the pull of the image did
not answer. The image's bootstrap script starts the query server one second
after the metadata server, and the metadata server was still waiting to become
the leader, so the query server gave up with "cannot connect to
http://0.0.0.0:9191". It did not happen again in four fresh starts (D112). If
it comes back in CI, the entry can start the two servers itself and wait for
the metadata server between them.

### Move the ceilings that move

Three ceilings move faster than the others. Databend publishes a weekly
release almost every day, ArangoDB's release is the newest 3.12 patch, and
Neo4j's is the newest monthly release (D106, D112). When a newer release is
published, replace it in the file in `container/` and in the row in
`EVALUATION.md`.

### Consider a SQL layer for what a product does not answer

This is not a priority (D166). Apache Pinot keeps its catalog only in the
Controller's REST API, and its Broker's SQL has no information_schema, no
SHOW and no DESCRIBE, measured on 1.4 and 1.5 on 2026-10-01. InfluxDB names
its release only in `GET /ping`. A generic SQL layer, in a driver or beside
one, can answer such statements, for example SHOW TABLES, DESCRIBE and
`SELECT version()`, from what the product does expose. If a maintainer takes it up,
a Pinot model can walk those statements, as Impala's does (D146), and the
InfluxDB models can read the release with a statement.

### Finish what D204 left open for Redshift

A grant of a table to a role is not in `Privileges`, because only
SVV_RELATION_PRIVILEGES lists it and that view shows a user only the rows of
that user. The routine
parameters, the types, the casts, the aggregates and the operators have a
source in pg_catalog and are not read. The partitions of a Spectrum table
(SVV_EXTERNAL_PARTITIONS) are not read, because the Glue table of the fixture
has none. A run with a partitioned Glue table finishes them (D221).

### Read what Snowflake answers and no kind holds

Measured by D203 and left out. `Roles` is answerable by SHOW ROLES, and Role has
bools that Snowflake has no source for. `Indexes` and `IndexColumns` are
answerable by INFORMATION_SCHEMA.INDEXES and INDEX_COLUMNS for a hybrid table,
which a trial account refuses to make, so no row was read. The same account
refuses masking policies, row access policies and materialized views. A run on
an Enterprise account with a hybrid table and a row access policy finishes
them.

### Settle the size and the rows of CrateDB and QuestDB

D207 measured it. The sources for the size and the row count of a CrateDB table
(`sys.shards`, and `pg_class.reltuples`) and of a QuestDB table
(`table_storage()`) cost a scan of the whole catalog for each read.
`Table.Size` and `Table.Rows` are left NULL for CrateDB, and `Table.Size` for
QuestDB. If either product makes the join follow the filter, the fields can be
added. Redshift reads them only on request (D212, D232).

### Read the options of a Redshift table without SVV_TABLE_INFO

D232 left `Table.Options` NULL for a Redshift table and a view by default,
because the distribution style and the sort key came from SVV_TABLE_INFO. The
columns `reldiststyle` of `pg_class` and `attisdistkey` and `attsortkeyord` of
`pg_attribute` hold the same facts, and every user can read them. They were not
measured. If they answer in one statement with a bounded plan, the options can
be read with no grant, and only the size and the rows need `WithTableInfo`.

### Read the settings of a CrateDB user

`sys.users.session_settings` is the analogue of `RoleSettings`. One statement
returns the object as JSON text and not as `name=value` lines, because CrateDB
cannot read the value of a key that the statement does not name. A later
release can change that.

## Dump

Found by the round trip tests of `dump` (D274, D276, D278, D291 to D299). `TestDumpFixtureRoundTrips`
holds what the fixture shows, and its files in `test/testdata/dump_fixture/` are empty for
every product that has the fixture. D298 and D299 record what a dump leaves out, and why.

### Basic dump for more products

D302 holds the order and the reasons. A basic dump is the columns of a table and its rows. CrateDB
and QuestDB are done, ClickHouse and Spanner are done (D303), SAP HANA, Firebird, Exasol, Vertica, Databend, Avatica and
Cassandra (with ScyllaDB) are done (D304), the source only dump of sixteen products is done (D305), and CockroachDB, TiDB, Vitess, SingleStore,
libSQL and rqlite were done in D280.
What is left, in order:

1. Redshift. It needs a credential that the maintainers enter (D117), so it cannot be started here.
2. Snowflake, BigQuery and Databricks. They are hosted services with no local test, so each needs a
   credential that the maintainers enter (D117). An INSERT of one row is slow and costs money there, so the
   batches must be large.
3. Apache Phoenix. It speaks the protocol of Avatica and has no model and no dialect, so it needs both first.
4. Run the source only dump of Athena, MaxCompute and Tablestore against a real service. They have type functions and a
   style (D305), and no container that `dbrun` starts, so the test of each skips until a maintainer enters a
   credential (D117).
5. A load of staged files for the warehouses, which D274 leaves out because a dump is a list of statements.
6. A QuestDB DECIMAL and a QuestDB array read as `unknown`. `table_columns` names the type, one table at a
   time, so the model cannot give it without a second statement for each table (rule 13).

## PostgreSQL model

### Read the sections of `\d` that no kind answers

D201 left four things out. psql's Referenced by section lists the constraints of
other tables that name this one, and `Constraints` filters by the table that owns
the constraint, so a kind or a filter on `confrelid` is needed. The token types
that `\dFp+` prints come from `ts_token_type` of the parser. The index footer of
`\d NAME` prints the tablespace of each index. `Subscriptions` lists the
subscriptions of every database, and psql narrows to the current one.

### Make the owner of a sequence cost what the rows cost

The `owned_by` column of `Sequences` reads `pg_depend` by `objid` alone, and the
index of that catalog starts with `classid`. Each sequence scans the table, so
5005 sequences took 5.9 seconds on release 15, and one sequence by name takes
0.2 ms. D201 measured it. The fix is to add the class of the sequence and of the
table to the subselect. Measure it before and after, on a catalog of thousands
of sequences.

## Consumers

### Move the rules of the products with no model out of usql

ODBC, csvq and Cosmos keep rules of their own in usql's drivers, such as
ODBC's usql_trim, csvq's SHOW routing and the trailing semicolon Cosmos strips,
and have no model here, so D143's Info fields do not reach them. Athena has a
model now (D222), and its usql driver keeps the same rule for the semicolon.
D230 moved the placeholder, the version text and the query and scan flags.
What is left is these rules, the InfluxDB and csvq versions, and the semicolon.

### Measure usql again, now that it reads dbmeta

usql reads its metadata through dbmeta. The column "usql today" in
[`COMMANDS.md`](COMMANDS.md), and what [`USQL.md`](USQL.md) says usql answers, were
measured before that change. Measure both again on the current usql.

### Move usql's \copy statements here

D230 moved the placeholder of \copy here, as `Dialect.Placeholder`. The probe of
the columns of a table, `SELECT * FROM t WHERE 1=0`, is still in usql's drivers.
It is not a read of the catalog, so it needs a decision beside D56 before any
of it lands here.

## Models

### Reserved words for the other dialects

D329 gave `Dialect.Reserved` a list for Firebird, PostgreSQL, MySQL and MariaDB, Oracle, SQL Server, SAP HANA and SQLite. Every other dialect answers false, so a client that quotes a column only when it is not a plain word writes a reserved word bare. The products left are CockroachDB, Redshift, TiDB, Vitess, SingleStore, DuckDB, ClickHouse, Trino, Presto, Vertica, Snowflake, BigQuery, Exasol, Databend, CrateDB, QuestDB and the rest of the root `Dialect` list. Measure each one with a `CREATE TABLE` probe against a server, as D329 did.

### Measure the facts of D309 on the other dialects

D309 gave eight dialects a `TimeKind`, six a `SuperuserQuery` and the PostgreSQL
and MySQL families a `VersionNum`. ClickHouse, Vertica, Trino, Presto, Databend,
Exasol, Firebird, HANA, Hive, Impala, Drill, BigQuery and the other products have
no `TimeKind`. Their type names are in `test/align_test.go`, and each one needs a
probe in `test/timekind_test.go`. ClickHouse, Vertica, HANA, Exasol and Firebird
also have users, so each can have a `SuperuserQuery`. TiDB, Vitess and SingleStore
take the names of MySQL for `TimeKind` and were not run. Redshift has
`pg_user.usesuper` and no server runs here.

### Read the size and the clustered flag of an index

D205 left `Index.Size` and `Index.Clustered` NULL on MariaDB and MySQL. The
sources are `mysql.innodb_index_stats` (the size in pages, a table of the mysql
schema) and `INNODB_INDEXES` or `INNODB_SYS_INDEXES` (the type, where 1 is the
clustered index). Both refuse a user without the PROCESS privilege or SELECT on
the mysql schema, as measured on MariaDB 12.3. They can come back as a
fragment that a parity scene marks as refused for the grantee, if a maintainer wants the
fields more than the statement that answers for every principal.

### MariaDB puts the compression comment in the data type

`Column.DataType` is `COLUMN_TYPE`, and MariaDB writes `/*M!100301 COMPRESSED*/`
into it for a compressed column, so the type reads `text /*M!100301 COMPRESSED*/`
on 12.3. D205 reads `Column.Compression` from that comment and did not change
`DataType`. A caller that compares types sees the comment.

### HANA: the result type of a table function and table typed parameters

`Functions.result_type` for a HANA table function reads `TABLE_TYPE`, where
PostgreSQL gives the column list. D319 left it alone. A table typed parameter
of a function or a procedure is not read either: `RoutineParameters` gives the
parameter and not its columns, which are in `SYS.FUNCTION_PARAMETER_COLUMNS`
and `SYS.PROCEDURE_PARAMETER_COLUMNS` with a parameter position above 0 (D318).

### SQLite: definitions and triggers of an attached database

D325 reads the tables, columns and indexes of an attached database, and not its
definition text, its index predicates or its triggers. Only `<schema>.sqlite_schema`
holds them, and a statement cannot name a schema it does not contain. The way to
read them is a second statement for each name that `pragma_database_list`
gives, which is a walk (D146) and needs `Query.Build` to take a second step.
`sqlite_dbpage` and `dbstat` do not help: mattn/go-sqlite3 has neither, and
neither holds text.

### Load the Chinook and booktest fixtures on SQL Server and SAP HANA in CI

The nightly job loads both fixtures on PostgreSQL, MySQL, MariaDB and Oracle (D333). SQL Server has no
Nightly release, and CI does not run SAP HANA, which also needs a usql built with the `saphana`
tag. A person runs `dbrun test --fixtures` on them. See D316, D317 and D324.

### Ask Redshift, MaxCompute and Tablestore if comments nest

`Syntax.NestedComments` is false for the three, and nobody ran the probe on them (D334). Run
`TestNestedCommentsIsMeasured` on Redshift first, because it comes from PostgreSQL. The test has no
entry for the three services yet.

### Measure the reserved words on the releases that were not run

D329 records the releases that the lists were measured on. Oracle 19c and SQL Server
2017 and 2025 were not run. Firebird 5.0, MariaDB 13.0 and 13.1 and Oracle 11g
each found words that the first releases did not, so a release that was not run
can differ.
Run `TestReserved*` in the `test` module on each, add the words it refuses, and
record the release in `docs/decisions/D329-a-dialect-says-which-names-are-reserved.md`.

### Run the table function columns on the releases that were not run

D327 ran on Oracle 21c only, and D328 ran on SQL Server 2017 only. Run
`TestOracleTableFunctionColumns` on 19c, 23ai and 26ai, and
`TestSQLServerTableFunctionColumns` on 2019, 2022 and 2025. A CLR table function
has the object type `FT` and no test database holds one, so that branch of the
SQL Server statement has never run.

### Find why the SQL Server contained user reads fewer databases

`TestPrivilegeParity/sqlserver` fails on SQL Server 2017 for the contained user:
the databases kind returns fewer rows than for the administrator. It was seen
while D328 was measured. Nobody checked whether the commit before D328 fails the
same way, so the cause can be an older release difference and not the new
statement. Decide whether it is a product difference, then record it in D61 or
rewrite the golden file.

### Give the dump source test its rows for six products

`TestASourceOnlyDumpReadsATable` fails for influxql, influxdb, surrealdb,
elasticsearch, opensearch and solr with "fixture has no row". It fails on old and new
releases alike, so the cause is a missing list of rows in `sourceSides()` in
`test/dump_source_test.go`. Give each product its `rows` statements, or drop the
check for a product whose fixture holds no row.

### Fix the quoting of QuestDB, Databend, OpenSearch, Solr and Firebird

`TestQuotingIsMeasured` fails for QuestDB on a name that holds a double quote,
for Databend on a literal that ends with a backslash, and for OpenSearch on
literals that hold a backslash. It fails on the old releases too (QuestDB 9.4.3,
Databend 1.2.881 and OpenSearch 3.10.1), so the pin move did not cause it. It fails on
Solr 9.10.1, 9.11.0 and 10.1.0 for a literal with a letter that ISO-8859-1 does not have. On
Firebird 3.0 and 4.0 the server gives an empty string for the literal of one space, and nobody
checked if the server or the driver removes it. The
rules are in `dump.QuoteLiteral` and `dump.QuoteIdentifier` (D311).

### Run the patch releases that D330 moved and nobody ran

cockroachdb-26.2.14, couchbase-7.6.13, cratedb-6.3.8, elasticsearch-8.19.26,
neo4j-5.26.35, surrealdb-3.2.7, vitess-23.0.9 and ydb-26.2.1.16 are patch moves
of a line that ran before. They are listed in `docs/COVERAGE.md` as not yet run.
The image of exasol-2026.2.0 was also not checked against the pin nano.9.

### Vitess reads the size of one tablet

`Table.Size` and `Rows` on Vitess are the numbers of the tablet that vtgate
picks, and a keyspace with several shards holds the rest elsewhere. A sum over
the shards needs vtgate to run one statement on every shard, which it does not
do for `information_schema`.

### A Validated field on Constraint

D206 fills `Constraint.Enforced` for SQL Server and Oracle as "the server checks
a new row". Both products also say whether the rows that were already there are
known to satisfy the constraint: `is_not_trusted` on SQL Server and `VALIDATED`
on Oracle. PostgreSQL has `convalidated`. No field carries it on `Constraint`.
Add `Validated sql.Null[bool]` to the root type and fill it in the three models.
`NotNull.Validated` already exists.

### Oracle sizes of partitioned tables and subpartitions

`PartitionedTable.DirectSize` and `TotalSize` are NULL on Oracle, and
`Partitions` has no rows for subpartitions (D206). A size needs the connected
user and a sum over `USER_SEGMENTS`. A subpartition needs a kind that is not a
LONG in a UNION.

### Settle the size and the rows of a Vertica table and the encoding of its columns

D208 measured it. The size and the rows of a table are in
`v_monitor.projection_storage` and the encoding of a column is in
`v_catalog.projection_columns`. A subquery on either for every table or column
made a read of one table 3 to 22 times slower, and the cost grew with the
catalog. `Table.Size`, `Table.Rows` and `Column.Compression` are NULL. A
projection of a replicated table is also repeated on every node, so a sum of
rows is not the rows. If a later release gives a view that follows the filter,
the fields can be added.

### Options and size of a SQLite table

D208 leaves `Table.Options` NULL on SQLite. `pragma_table_list` has the strict
and the WITHOUT ROWID flags, and joining it for every table grows with the
square of the catalog. A shadow table is listed as a `table`, and
`pragma_table_list` calls it `shadow`. A maintainer decides whether the type changes.
`Table.Size` needs `dbstat`, which scans the file and is not in the mattn
driver.

### Row security for Vertica, ClickHouse and Databend

`Table.RowSecurity` is NULL for all three. The Vertica and ClickHouse sources
(`access_policy` and `row_policies`) are refused to or filtered for a user who
is not an administrator, and a flag that reads `false` for that user is a wrong
answer. Databend 1.2.951 has no catalog for its row access policies. A later
release can add one.

### The SETTINGS clause of a ClickHouse table

The settings of a MergeTree table, such as `index_granularity`, are in
`engine_full` as text after SETTINGS. A statement cannot split them, so
`Table.Options` has the clauses that have a column of their own.

### SAP HANA size and row count

`Table.Size`, `Table.Rows` and `Index.Size` are NULL on SAP HANA (D209). The
sources are `SYS.M_TABLES`, `SYS.M_RS_INDEXES` and `SYS.M_CS_INDEXES`, and any
user reads them for the objects it can see. The planner reads one row when the
filter is a literal, a plain `= ?` or a plain `LIKE ?`, and reads every table
when the filter is the `(? = '' OR x LIKE ?)` form that all the models use. Fill
the three fields when one statement can pass a pattern that the planner pushes
down, and measure with 3000 tables.

### Exasol left join to the object sizes

`Table.Size` on Exasol joins `EXA_ALL_OBJECT_SIZES`, which costs 85 ms at 3000
tables for one table, and 41 ms with the fixture only (D209). An inner join
costs 10 ms and can drop a table that a user sees in `EXA_ALL_TABLES` and not
in `EXA_ALL_OBJECT_SIZES`. Run the parity targets with an inner join, and keep
it if the rows do not change.

### Spanner table and index size

`Table.Size`, `Index.Size` and `Tablespace.Size` are NULL on Spanner (D216,
D219). The source is `SPANNER_SYS.TABLE_SIZES_STATS_1HOUR`. On 2026-10-10 a
table with 2000 rows of 500 bytes and an index, in a named schema and in the
default schema, was in Cloud Spanner for 35 minutes and the view held only the
row unknown_table_name with 0 bytes for the two hourly intervals after it.
Cloud Spanner needs more time or more data, and the cause is not known. Check
again with a table that is older than a few hours, and read how the view names a
table in a named schema, which this measurement did not show.

### Spanner objects that no kind holds

Spanner has objects that the 65 kinds have no place for (D216). A property graph is
in `INFORMATION_SCHEMA.PROPERTY_GRAPHS` as one JSON value, a model is in `MODELS`
and refused by Spanner Omni, a placement is in `PLACEMENTS` and needs an instance
partition, a table synonym has no kind but is a `Table` of type synonym, and a
proto bundle is one binary descriptor in `SCHEMATA`. Ask the maintainers whether any of
them is worth a kind, with the cost test of D47. The ON UPDATE expression, the
hidden flag and the identity kind of a column, the options of a sequence, and
the security type of a view are columns of INFORMATION_SCHEMA that no field holds
either.

### Spanner index definition

`Index.Definition` and `Index.Using` are NULL on Spanner (D216). INFORMATION_SCHEMA
keeps the parts of an index and not its statement. A statement can build
CREATE INDEX from `INDEX_COLUMNS`, `INDEXES` and `INDEX_OPTIONS` with one
aggregate, and the work is to write it and to measure it on a large catalog.

### BigQuery grants on a table and a dataset with no table

`Privileges` reads the IAM bindings of the dataset only, because OBJECT_PRIVILEGES
answers one object at a time, and a table has a row only if somebody sets a binding on
it (D226). Set one on a fixture table and measure the rows. Schemas, CurrentSchema and
Privileges read no row for a dataset with no table or view, because `@@dataset_id` is
NULL and the tables of the dataset name it. A dbimp driver that tells the dataset of the
connection to a statement removes the limit.

### BigQuery on a large catalog

No catalog of thousands of tables was built on BigQuery, because each table is a
job of a second or more and each INFORMATION_SCHEMA read bills 10 MB (D220). Build
one in a loop, run a dry run of each statement, and read the time of the job, to
check the cost test of D47.

### BigQuery generated columns and row access policies

BigQuery refused every generated column that the fixture tried, with "Unsupported
generated column expression", so the mapping of `Column.Generated` is not
measured. A row access policy exists, and no view lists it: the views that DeepSeek and
Gemini named answer not found (D226). See D220.

### Run the Exasol Community Edition machine on the driver of dbimp

D234 moved the Exasol tests to the driver of dbimp, which dbimp tagged in v0.20.0. The
Verified Community Edition machine `exasol-2025.2.1` was not run on it, and the two
`exasol@2025` sections of `parity.txt` were edited by hand. Run `dbrun test exasol-2025.2.1` on a
development machine and read the diff of the goldens.

### Two tests that fail on ArangoDB and Elasticsearch

A full run of `arangodb-3.12.14` and `elasticsearch-9.5.7` on 2026-12-25 failed in two tests, and a build
from before that day fails the same way. Both products are Verified, so CI does not show it.
`TestASourceOnlyDumpReadsATable` copied no row on both products. It writes into PostgreSQL, and `dbrun test`
started none. Nobody checked if that is the whole cause. `TestQuotingIsMeasured` sends a SELECT to
ArangoDB, whose language is AQL and has no SELECT.

### The own password of a contained user of SQL Server

A contained user has its password in the database and no login, so `ALTER LOGIN` is refused for it. Its
own password needs `ALTER USER [name] WITH PASSWORD = N'new', OLD_PASSWORD = N'old'`. `ChangePassword`
builds only `ALTER LOGIN`, and nothing tells it that the session is a contained user (D337).

### Measure the Cosmos DB columns on the hosted account

D336 measured `Columns` on the emulator alone, because the key of the account was not on the
machine. Run the Cosmos DB tests, `TestConformance` and `TestPrivilegeParity` with the hosted account in
`DBMETA_COSMOS`, and read the diff of the goldens. The read-only key reads `$containers`, so it
must read the columns too.

### Cosmos DB, one index for each entry of the policy

`Indexes` for Cosmos DB is one row for each container, the policy (D233). One row for each
entry, with a composite index as one row, needs a hook that expands a row into several
objects, or a way to drop the rows of a composite index after the first. Both change the
root package, which is a maintainer's decision. `IndexColumn` has no field for the kind of an entry,
so `Expression` carries it. A `Kind` field on the index column is cleaner. The status
and the parents of a partition key range have no field on `Partition` either.

### Measure what the Cosmos DB account cannot build yet

The account has no vector search, no change feed of all versions, no analytical store and
no region to write to but one, so a vector embedding policy, a vector index, a change feed
retention, an analytical time to live and a custom conflict resolution policy were never
measured, and the autoscale columns of `$offers` were not either. The statements read them
by the names that Microsoft documents, and they are NULL on this account. If an account
gets one of those capabilities, extend the fixture and the tests of Tables and of the index
columns. The vector rows of `$index_paths` were not read, for the same reason.

### Databricks table size, defaults and checks have no source

Databricks answers 17 of the 80 kinds (D224). The size, the row count, the location and
the clustering columns of a table are in DESCRIBE DETAIL. A column default, an identity
column, a generated column and a CHECK constraint are in SHOW CREATE TABLE and SHOW
TBLPROPERTIES. All of them are statements that a SELECT cannot read, and INFORMATION_SCHEMA
reports a default as NULL and an identity column as NO. D146 allows a walk for four
products, and Databricks is not one. A walk costs one statement for each table, and the
warehouse is shared and has a daily quota. The maintainers decided on 2026-10-11 that Athena gets no
walk, and Databricks follows the same rule. Ask Databricks and dbimp for a relation that holds them: `system.information_schema.tables`
has no size column on the release that was measured.

### Databricks on other principals, a catalog of thousands of tables and a cluster

The reader of the test account sees no routine and no volume, because it holds no
EXECUTE and no READ VOLUME. A principal that holds them was not measured. No catalog of
thousands of tables was built, because the free edition has a daily quota of compute, so
the plan of each statement against a large catalog was not checked. The version of a
cluster, `dbr_version`, was not read, because the account has a warehouse only. The
connection, share, external location and storage credential relations were read on an
account that holds none, so `ForeignServers` was shown to run and the others were left
out (D224).

### Athena table comments, partitions and functions have no source

Athena answers 8 of the 66 kinds (D222). The comment and the location of a table,
the values of a partition and the function list are behind SHOW CREATE TABLE, SHOW
TBLPROPERTIES, SHOW PARTITIONS, DESCRIBE and SHOW FUNCTIONS, which a SELECT cannot
read. D146 allows a walk for five products, and Athena is not one. A walk costs
one statement for each table, and each Athena statement is a job of one to six
seconds. The maintainers decided on 2026-10-11 that Athena gets no walk. The hidden tables `"t$partitions"`,
`"t$properties"` and `"t$files"` are per table too.

### Athena on a large catalog and on other workgroups

No catalog of thousands of tables was built on Athena, because a table is a job of
several seconds. INFORMATION_SCHEMA scans no data, so the cost of a read is time
and not money. The engine version of the workgroup is not read. A test of the other
principals that an account can hold, such as a role with Lake Formation grants that
hide a table, was not made (D222).

### MaxCompute reader, primary keys, external tables and schemas

MaxCompute answers 15 of the 66 kinds (D237). Three pieces of work are known and not done.

- The primary key of a transactional table is in DESC and in no view. Ask Alibaba for a
  key column in COLUMNS or a view of constraints. D146 allows a walk for five products,
  and MaxCompute is not one, and the driver cannot read a statement that is not a SELECT
  in any case.
- External tables need the RAM role aliyunodpsdefaultrole and an OSS bucket, so the
  fixture builds none and no query reads them. A project that is schema enabled was not
  measured either, and its INFORMATION_SCHEMA reports a schema in the column that holds
  the project here.
- The tenant level views of `SYSTEM_CATALOG.INFORMATION_SCHEMA` need a tenant role that the
  administrator does not have. The documentation says that they lag by about three hours
  as well, so they are not a way around the delay.

### Tablestore on a large instance, on other instance types and on other principals

No instance with thousands of tables was built, so the cost of SHOW FULL TABLES on one was
not measured. The instance of the tests is of type HYBRID, and an instance that holds only
time series tables was not tried, so SHOW FULL TABLES was not read there. The reader is the
one principal besides the administrator, and a RAM user with rights on some tables of the
instance and not on others was not made (D241). The walks of Columns, Indexes and
IndexColumns run one statement for each table, and the cost was measured on four tables only
(D242). A column of an automatic key, whose Extra the model does not read, was not measured either.
