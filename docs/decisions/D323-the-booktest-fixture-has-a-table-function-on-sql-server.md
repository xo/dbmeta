# D323. The booktest fixture has a table function on SQL Server

Status: Decided.

dbtpl reads a table function with `SELECT * FROM f(args)`, and it asked for one
in the booktest fixture of D317. No fixture had one on SQL Server.

## The decision

The file `test/cmd/dbrun/booktest/sqlserver.sql` makes an inline table function
`books_by_author(@author_id INT)` that returns `book_id` and `title` of the
books of one author. The first lines of the file say that this function is not
in the dbtpl source.

The model fixture of SQL Server, `models/sqlserver/fixture`, makes
`dbmeta_fixture.books_by_author` in the same way, and drops it at the end.

## What the tests check

`TestBooktestFixture` reads the function with `dbmeta.Functions` and holds that
its kind is `func`. It reads the parameters with `dbmeta.RoutineParameters` and
holds that the only one is `@author_id` with the mode `in`. An inline table
function has no return parameter on SQL Server, because the result is a table
and not a value. `TestSQLServerRoutines` holds the same two facts for the
function of the model fixture.

## What was measured

On SQL Server 2025 (17.0.5005.3, RTM-CU9) the fixture loaded twice with the same
result: empty tables, and the function answers `SELECT * FROM
books_by_author(1)` with no rows. `TestBooktestFixture` and
`TestSQLServerRoutines` pass. The model fixture ran 32 steps and skipped none,
so it makes and drops `books_by_author` on that release. Older releases were not
run.
