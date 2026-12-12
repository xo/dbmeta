# D317. dbrun fixture booktest makes the tables of the dbtpl example

Status: Amended by D324.

The maintainers of dbtpl asked for the booktest example of dbtpl to run on
the fixtures of dbmeta. The example has two tables, `authors` and `books`, and
it inserts its own rows. The `examples` fixture of D244 has the same table
names and different columns, and usql prints it in its README, so it stays as
it is.

## The decision

`dbrun fixture booktest <selector>` drops the database `booktest` and builds it
again from the embedded SQL, in the same way as `dbrun fixture chinook` (D316).
usql applies the file. A run on a product that has no file is refused.

The fixture runs on PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, SQLite and
DuckDB. PostgreSQL, MySQL, MariaDB and SQL Server have a database named
`booktest`. Oracle has a user named `booktest`, and the file runs in its
schema. SQLite and DuckDB have the files `booktest.db` and `booktest.duckdb`
beside the file of the product.

The tables are empty. After the load, dbrun counts the rows and fails when
there is one.

The tables hold what dbtpl asks for:

1. A generated key in `authors.author_id` and `books.book_id`.
2. NOT NULL columns with defaults, such as `name` of `''` and `year` of 2000.
3. An enum `book_type` on PostgreSQL, MySQL, MariaDB and DuckDB.
4. A foreign key from `books.author_id` to `authors`.
5. The indexes `authors_name_idx` and `books_title_idx`, and a unique key on
   `isbn`.
6. The routine `say_hello`, which is a function on PostgreSQL, MySQL, MariaDB
   and Oracle, a procedure with an OUTPUT parameter on SQL Server, and a macro
   on DuckDB. SQLite has none.

## Where the files come from

The files for PostgreSQL, MySQL, SQL Server, Oracle and SQLite are the
`*_schema.sql` files of `_examples/booktest/sql` in https://github.com/xo/dbtpl.
The first lines of each file name the project and the commit. Two files differ
from the source:

1. MySQL and MariaDB read a column REFERENCES and ignore it, so the MySQL file
   has the foreign key as a table constraint named `books_author_id_fkey`.
2. DuckDB has no file in dbtpl. The DuckDB file is the PostgreSQL file with a
   sequence for each key, an empty list as the default of `tags`, and a macro
   for `say_hello`.

MariaDB reads the MySQL file. The backslash before a semicolon in a routine is
the way that usql reads a semicolon that does not end a statement.

## What dbmeta reports

`TestBooktestFixture` in the `test` module reads the fixture on every product.
A serial column on PostgreSQL has `Column.OwnedSequence` (D314). SQL Server,
MySQL, MariaDB and Oracle report `Column.Identity`. SQLite reports the rowid
alias (D315). DuckDB has no identity, so the default of the key reads a
sequence. DuckDB reports `say_hello` as a function of kind macro.

## What was measured

The fixture was loaded twice and read by `TestBooktestFixture` on PostgreSQL 19, MariaDB 13.1, MySQL 9.7, SQL Server 2025, Oracle 21c, SQLite and DuckDB. Both loads gave the same result on each.

MySQL gives the text of a string default with no quotes, so the test reads an empty `DefaultIsLiteral` default as the empty string (D276). The MySQL file loaded as it is, and MySQL accepted the literal default of `''` on `description TEXT`. The dbtpl source declares `books.description` on Oracle as an NCLOB that accepts NULL, and the file keeps it, so the test does not require NOT NULL for that one column.

The test did not run on MySQL 26.10 or Oracle 26ai. The containers of those two belonged to another session and were stopped.
