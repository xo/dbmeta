# D325. SQLite reads the temp and attached schemas

Status: Amended by D326.

The `dbtpl` maintainers found on 2026-12-12 that the SQLite model read only `sqlite_schema`, which is the main database. A TEMP table or view lives in `sqlite_temp_schema`. A database that `ATTACH` added is a schema of its own. Neither was listed, and `Table.Schema` was always `main`, although `Schemas` and `Databases` already read `pragma_database_list` and name every one of them.

## The decision

Every kind that reads objects now reads every schema that `pragma_database_list` names. These are Tables, Columns, Indexes, IndexColumns, Constraints, ConstraintColumns, Views and Triggers. The schema column holds the real name: `main`, `temp` or the name that `ATTACH` gave.

If the caller passes no schema, the answer is `main`, as before. A consumer such as `usql` or `dbtpl` that never asks for a schema sees no temporary object and no attached database. A `schema` pattern chooses another schema and is matched with LIKE, so `temp` or an attached name chooses one and `%` chooses all of them. The maintainers chose this default so that the change does not alter what an existing consumer prints.

## How one statement reaches every schema

A statement cannot take a schema name as a parameter for `sqlite_schema`. The names of the attached databases are not known when the statement is built, so a `UNION ALL` over them cannot be written. A walk, as in D146, makes `Query.Build` return an error for SQLite, and a walk is for a product that offers no single statement.

The per table pragmas take the schema as their second argument. `pragma_table_list` lists the tables, views, virtual tables and shadow tables of every schema in one call, and it comes with SQLite 3.37, which is the floor of this model. So the statements start from it:

```sql
FROM pragma_table_list t JOIN pragma_table_xinfo(t.name, t.schema) c
```

The same form reads `pragma_index_list`, `pragma_index_xinfo` and `pragma_foreign_key_list`. `pragma_table_list` also gives the kind of the object, so the shadow table test that read the text of every virtual table is gone. The pragma adds one row for the catalog table of each schema, and the statements leave those out. A foreign key cannot cross databases, so `ForeignSchema` is the schema of the table. D315 reads `pragma_index_list` of the same schema.

## What an attached database lacks

The text of an object is in the `sqlite_schema` of its schema, and a statement cannot name a schema that it does not contain. The statements read `main.sqlite_schema` and `temp.sqlite_schema` and join the text on the schema and the name. So `main` and `temp` are complete, and an attached database lacks four things:

- `Table.Definition` is absent.
- `View.Definition` is absent, and the view is still listed.
- `Index.Definition` and `Index.Predicate` are absent.
- No trigger is listed, because only `sqlite_schema` holds a trigger and no pragma lists one.

A caller that needs those reads `<name>.sqlite_schema` itself. `Tables` and `Views` set no value rather than a wrong one. D315 and every other answer from a pragma are complete for an attached database. libSQL finds its vector indexes in `main` only. `docs/COVERAGE.md` records this under SQLite.

## What was measured

The test `TestSQLiteTempAndAttached` makes a temp table, view and trigger, and attaches an in-memory database with two tables, an index and a view, on one connection. It passes on both drivers. `mattn/go-sqlite3` reports SQLite 3.53.4 and `modernc.org/sqlite` reports 3.54.1. The `sqlite3` command line, 3.50.4, gave the same rows from `pragma_table_list` and the per table pragmas.

The cost test of D47 holds. With 3000 tables of three columns and one unique index each, Tables ran in 9 ms, Columns in 4 ms and Indexes in 7 ms. With 9000 tables they ran in 40 ms, 13 ms and 21 ms. The time follows the catalog. This differs from the join that `docs/COVERAGE.md` records for `Table.Options`, which reads `pragma_table_list` again for each table. Here `pragma_table_list` is the outer table and runs once.

IndexColumns now starts from the index list, so it also lists the key columns of a WITHOUT ROWID table, which have no row in `sqlite_schema` and which Indexes already listed.

## rqlite and libSQL

rqlite 10.8.0 and libSQL 0.24.33 answer `main` only, and neither can make a temp object or an attachment. D326 holds what each server answers and the one fault that the change showed on SQLite 3.45.
