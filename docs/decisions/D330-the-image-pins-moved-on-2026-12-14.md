# D330. The image pins moved on 2026-12-14

Status: Decided, amended by D333.

## The decision

The maintainers asked for the pins to move per the repository rules. Read only
checks of every image registry ran on 2026-12-14. Each product followed the
rule that its own file in `container/` records, which is step 2 of
`docs/EVALUATION.md` or the rule for an image that is never rebuilt (D112). The
tier or the cadence of every release stayed as it was. A place in a list keeps
its tier when its release moves. Where a list holds two releases and the
ceiling moves to a new line, the floor moves to the newest release of the line
before it, as D235 did. Where a list holds three or more places, each place
took the newest release of its own line, and the ceiling took the newest
release of all.

The previous move was D235 on 2026-10-22, and the commit of 2026-11-29 moved
the pins again to the newest release of each product without a decision of its
own. The Old column below is what the files held on 2026-12-14.

## What moved

| Product | Old | New |
| --- | --- | --- |
| Apache Avatica | 1.28.0, 1.29.0 | 1.29.0, 1.30.0 |
| CockroachDB | 26.2.8, 26.3.2, 24.3.36, 26.4.1 | 26.2.14, 26.3.7, 24.3.38, 26.4.2 |
| Couchbase | 7.2.9, 7.6.12, 8.0.3 | 7.2.9, 7.6.13, 8.0.4 |
| CrateDB | 6.3.7, 6.4.6, 6.5.1 | 6.3.8, 6.4.8, 6.5.2 |
| Databend | 1.2.881, 1.2.954 | 1.2.881, 1.2.976 |
| Elasticsearch | 8.19.23, 9.5.7, 9.4.8 | 8.19.26, 9.5.7, 9.4.10 |
| Exasol | 2026.2.0 on nano.6 | 2026.2.0 on nano.9 |
| Cosmos DB emulator | EN20261019 | EN20261123 |
| Apache Jena Fuseki | 6.1.0, 6.2.0 | 6.2.0, 6.3.0 |
| InfluxDB 1 | 1.13.1 | 1.13.2 |
| InfluxDB 2 | 2.9.1, 2.8.0 | 2.10.3, 2.9.1 |
| InfluxDB 3 | 3.10.6, 3.12.1, 3.11.7 | 3.10.6, 3.12.3, 3.11.10 |
| ksqlDB | 8.2.4, 8.3.2 | 8.3.3, 8.4.1 |
| Meilisearch | 1.54.3, 1.55.0, 1.58.0 | 1.54.3, 1.55.1, 1.60.1 |
| Milvus | 2.6.25, 3.0.7 | 2.6.28, 3.0.7 |
| MongoDB | 8.0.34, 9.0.8, 8.3.13 | 8.0.40, 9.0.9, 8.3.18 |
| Neo4j | 5.26.34, 2026.10.2 | 5.26.35, 2026.11.0 |
| OpenSearch | 2.19.7, 3.9.0, 3.10.1 | 2.19.8, 3.9.0, 3.10.1 |
| Apache Pinot | 1.4.0, 1.5.1 | 1.5.1, 1.6.0 |
| PostgREST | 14.18, 16.5 | 14.18, 16.8 |
| Qdrant | 1.19.2, 1.20.2 | 1.19.2, 1.20.3 |
| QuestDB | 9.4.3, 10.0.1, 10.2.0 | 9.4.3, 10.0.1, 10.3.0 |
| rqlite | 9.4.5, 10.6.3, 10.8.0 | 9.4.5, 10.6.6, 10.10.0 |
| Spanner emulator | 1.5.59 | 1.5.61 |
| Stardog | 12.1.5, 12.2.3 | 12.1.5, 12.2.4 |
| SurrealDB | 2.7.0, 3.3.4, 3.1.6, 3.2.6, 4.0.1 | 2.7.0, 3.3.5, 3.1.6, 3.2.7, 4.1.0 |
| TerminusDB | 11.1.17, 12.0.8 | 11.1.17, 12.0.9 |
| Vitess | 23.0.8, 24.0.5 | 23.0.9, 24.0.6 |
| Weaviate | 1.39.13, 1.40.2 | 1.40.12, 1.41.3 |
| YDB | 26.2.1.14, 26.3.1.19, 26.4.1.2 | 26.2.1.16, 26.3.1.31, 26.4.1.5 |

The SQL Server 2017 image reports Ubuntu 18.04 in its labels, and the comment
in `container/sqlserver.go` said 16.04. The comment now says 18.04.

## What was not run

No release in the table was started before its pin moved. Every release of
those products is Verified, so CI does not run any of them, and a person
must run each one before the release is recorded. `docs/COVERAGE.md` lists
them under a heading of their own until that happens. Some moves carry a
caution.

- Neo4j 2026.11.0 is a new monthly release. The setup was measured on 2026.10.
- SurrealDB 4.1.0 is a new minor line. The setup and the model were measured on 4.0.1.
- InfluxDB 2.10.3 is a new minor line, and the window of InfluxDB 2 moved with
  it, so 2.8.0 is out. The notes on what InfluxDB 2 answers were measured on 2.9.1 and 2.8.0.
- Weaviate 1.41.3 is a new minor line, and 1.39 is out. The setup was measured on 1.39 and 1.40.
- ksqlDB 8.4.1 is a new minor line of Confluent Platform. The Containerfile
  takes the Kafka broker from the same release, so both change together.
- Apache Pinot 1.6.0 is a new minor line, and 1.4.0 is out.
- Apache Jena Fuseki 6.3.0 is a new minor line, and 6.1.0 is out.
- Avatica 1.30.0 is a new minor line. The command of the entry was measured on 1.29.0.
- CockroachDB 26.2, 26.3 and 26.4 each moved by patch releases only. The newest
  two lines are now 26.3 and 26.4, so 26.2 is a third line that the list keeps.
- The notes on what the Cosmos DB emulator answers were measured on EN20260907. The
  registry gives no date for a tag, so the date comes from the name of the tag.
- Exasol moved from nano.6 to nano.9 of the same line. Each build replaces the
  one before it, so the tag keeps only the newest.
- PostgREST 16.8 and Apache Jena Fuseki 6.3.0 are built here, and the next
  build uses the new release.

## What stayed

- Solr stayed. The release 9.11.0 is a new line, rebuilt on 2026-11-30, and the
  rule in `container/solr.go` does not say whether it replaces 9.10.1. A maintainer decides.
- SingleStore stayed on image 0.2.85. The image 0.2.93 exists, and its engine is
  not known until `dbrun` measures it.
- MariaDB stayed. The vendor ended 10.6 in 2026-07, and the image still got a patch on
  2026-11-23, so the written rule keeps it. 13.2 is a release candidate.
- Cassandra stayed. The image of 3.11 was not rebuilt since 2025-11-14, which the file
  already recorded.
- ClickHouse stayed. The release 25.3 was last rebuilt on 2026-02-02. The rule in
  `container/clickhouse.go` has no limit on age. A floor of 25.8
  replaces a place that `models/clickhouse` measured. `docs/BACKLOG.md` holds the question.
- SAP HANA stayed. The tag 2.00.089.06.20261109.1 was published on 2026-12-09.
  The rule in `container/hana.go` is to take every tag, so it is a fourth
  release and not a replacement.
- PostgreSQL, MySQL, MariaDB, Oracle, SQL Server, Cassandra and ScyllaDB name a
  line and not a patch. Their tags follow the line, so nothing moved.
- CouchDB, Dgraph, Druid, Trino, Presto, TiDB, Hive, Impala, libSQL, ArangoDB,
  DynamoDB Local, GraphDB, Chroma, Firebird, Typesense, Vertica, Virtuoso,
  VoltDB, BigQuery, Spanner Omni and Apache Phoenix already held the newest
  release, or the newest of their lines. Typesense 31 is a release candidate.
- Databend stable stayed on v1.2.881, because the newest stable build is of
  2026-04-17 and the later ones are patches of an older line.

The goldens in `test/testdata` did not change, because each section is named for a
product and a major release, and no major changed. The test of the native clients
in `test/cmd/dbrun/cli_test.go` names `cockroachdb-26.3.7` now.

`docs/BACKLOG.md` holds the decisions that need the maintainers.
