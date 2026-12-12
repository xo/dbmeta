# D328. A SQL Server table function has its columns as table rows

Status: Decided.

The `dbtpl` maintainers asked that the columns of the table that a function returns come as `RoutineParameters` rows with the mode `table`. PostgreSQL does this for `RETURNS TABLE`. HANA does it since D318 and D319, and Oracle since D327. This decision does the same for SQL Server.

## What SQL Server shows

SQL Server has three kinds of function that return a table. `IF` is an inline function, such as `books_by_author` in the booktest fixture (D323). `TF` is a function that declares a table variable and fills it. `FT` is a CLR table function. The `sys.columns` view holds the columns of all three under the object id of the function, with `column_id` numbered from 1.

Neither of the first two kinds has a row in `sys.parameters` with `parameter_id` 0. A scalar function has that row, and `Functions` reads it as the `result_type`. So a table function has an empty `result_type` and no return row. There is no table return row to remove, which is different from HANA in D319.

The type of a column is `sys.types.name` for `user_type_id`, which is the spelling that the parameter rows already use, so `int` and `nvarchar` carry no length. The length, precision and scale stay in `sys.columns` and are not part of this change.

## The rule

`RoutineParameters` has a second `SELECT` joined by `UNION ALL`. It reads `sys.columns` joined to `sys.objects` for the types `IF`, `TF` and `FT`. Each column becomes a row with the mode `table`, the column name, the type name and no default. The ordinal is `column_id` plus the highest `parameter_id` of the function, or zero if the function has no parameter. A function that has parameters keeps its `in` rows. A scalar function, a procedure and a CLR scalar function get no `table` row. The second `SELECT` is a union because a table function with no parameter has no row in `sys.parameters` to join to.

The filters for the schema, the parent and the name apply to both halves. The statement has the same columns on every release and no version fragment. One correlated subquery finds the last parameter of one function, which uses the index on `object_id`, so nothing scans the whole catalog. `Functions.result_type` does not change.

## What was measured

The tests ran on SQL Server 2017 14.0.3550. The `sqlserver-2025` container of another session was stopped and was not started, so that release was not run. The columns that this statement reads from `sys.columns` are old ones, and it uses nothing that a later release added.

`TestSQLServerTableFunctionColumns` reads the inline function `books_by_author` and the new multi statement function `book_titles` in the model fixture, and `books_by_author` in the booktest database. It checks the `in` row, the `table` rows `book_id` and `title` with their types and ordinals, and that the scalar function `shout` and the procedure `addup` have no `table` row. `TestBooktestFixture` checks the same rows for booktest. No CLR table function was tested, because the CLR test database has none, so the `FT` case follows from the shape of `sys.columns` and not from a measurement.

The privilege parity test for SQL Server reports one difference, for `databases` as the contained user. It does not involve this query. It was not run with `-update`.
