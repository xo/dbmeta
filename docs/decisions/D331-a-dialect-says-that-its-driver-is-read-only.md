# D331. A dialect says that its driver is read only

Status: Amends D274.

dbimp v0.27.2 and v0.28.0 let four drivers run INSERT, UPDATE and DELETE on one document each: Cosmos DB, Elasticsearch, OpenSearch and Solr. The dbimp maintainers listed what every driver writes on 2026-12-19. DUMP.md still said that Cosmos DB and Athena were read only. `dump.Support` also said that Druid and Drill can be loaded, because a model with type functions, a statement style and a placeholder looks loadable.

## What was decided

`Info.ReadOnly` is true when the driver runs no write. Druid and Drill set it. Drill runs only CREATE TABLE AS, which a load does not use. Pinot is read only and has no model.

`dump.Support` sets `Target` and `Load` to false for a read only dialect, and the reasons wrap `ErrReadOnly`. A product whose driver writes with limits is not flagged. The limits belong in this document and in DUMP.md, because a client meets them as an error from the driver.

## What the drivers answer

Cosmos DB, Elasticsearch, OpenSearch and Solr read the statement themselves. A column list is required. The WHERE is one condition on the id. There is no OR, RETURNING, ON CONFLICT, expression or WHERE-less statement. A multi row INSERT is one request per row and stops at the first error. The container, index or collection must exist. Cosmos DB has no type functions in dbmeta, so it still has no loader. The three search stores load into an index that exists.

Athena writes into an Iceberg table. ClickHouse needs ALTER TABLE for UPDATE and DELETE. Hive and MaxCompute need transactional tables. DynamoDB writes PartiQL with the whole key, InfluxDB writes line protocol, and Phoenix on Avatica uses UPSERT. No driver rewrites an identifier.

## What was not decided

A target that needs REST or an API to create its table (Cosmos DB, the search stores, DynamoDB, Tablestore, Pinot) has no CREATE statement to write. A dump into one of them is not designed. DynamoDB and Pinot have no SQL catalog that dbmeta can read, so they get no model.
