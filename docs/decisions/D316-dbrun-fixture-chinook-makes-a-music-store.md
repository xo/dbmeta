# D316. dbrun fixture chinook makes a music store

Status: Decided.

The maintainers asked on 2026-12-12 for the Chinook sample database on the
products that have the northwind fixture of D254. Chinook is a music store with
11 tables: artists, albums, tracks, genres, media types, playlists, employees,
customers, invoices and invoice lines. It has real data and a small, regular
shape, so a reader of the metadata finds the same objects on every product.

## The decision

`dbrun fixture chinook <selector>` drops the database `chinook` and builds it
again from the embedded SQL, in the same way as `dbrun fixture northwind`.
usql applies the file. A run on a product that has no file is refused.

The fixture runs on PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, Firebird,
SAP HANA, SQLite and DuckDB. These are the products of the northwind fixture,
and no product of that list is left out. The place of the data is the same as
for northwind. PostgreSQL, MySQL, MariaDB and SQL Server have a database named
`chinook`. Oracle has a user named `chinook`, and SAP HANA has a schema named
`chinook`. SQLite and DuckDB have a file named `chinook` beside the file of the
product. Firebird has no schema, so the tables share the database with
everything else in it, and a run drops only the tables that its own file makes.

After the load, dbrun counts the customers and the invoices and fails when
they are not 59 and 412, which are the numbers that upstream loads. The test
`TestChinookFixture` in the `test` module reads every table with dbmeta, counts
its rows against upstream, counts the foreign keys and lists the columns of
`track`.

## Where the files come from

Upstream is https://github.com/lerocha/chinook-database, version 1.4.5, at
the commit that `test/cmd/dbrun/chinook/convert/chinook.py` names. Its license
is MIT, with the copyright of Luis Rocha. The license is in
`test/cmd/dbrun/chinook/LICENSE`, and the first lines of every SQL file name
the project, the version and the commit.

Upstream has a script for PostgreSQL, MySQL, SQL Server, Oracle and SQLite.
Those five files are the upstream scripts with the statements that make and
choose the database taken out, because dbrun does that. Upstream has no script
for DuckDB, Firebird and SAP HANA, so the converter makes those three from the
PostgreSQL script. It changes the type names, writes dates in the ISO form,
and for Firebird and SAP HANA writes one row in each INSERT statement. The
rows are the same. dbrun does not run the converter, as it does not run the
one of northwind. MariaDB reads the MySQL file.

## What no product holds

The fixture holds the tables, the keys and the indexes that upstream has, and
nothing more. It has no views, no routines and no `hr` schema as northwind
does.

## SAP HANA

usql builds the driver of SAP HANA only with the tag `saphana`, so a `usql`
that was built without it refuses the file. Install it with
`go install -tags saphana github.com/xo/usql@main`.
