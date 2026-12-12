# D327. An Oracle table function has its columns as table rows

Status: Decided.

The `dbtpl` maintainers asked on 2026-12-12 that the columns of the table that an Oracle function returns come as `RoutineParameters` rows with the mode `table`. PostgreSQL does this for `RETURNS TABLE`, and the HANA model does it since D318 and D319.

## What Oracle shows

For the pipelined function `books_by_author`, `ALL_ARGUMENTS` has the return value at position 0 and data level 0, with the data type `TABLE` and the collection type in `TYPE_OWNER` and `TYPE_NAME`. It has no row at data level 1 or 2. Oracle does not expand a type that has a name, so the columns `book_id` and `title` are not there at all. A plain function that returns a collection, a function that returns a `VARRAY`, and a function with an argument of an object type all showed the same: one row at level 0 and nothing below it.

The columns are in the type views. `ALL_COLL_TYPES` gives the element type of the collection, and `ALL_TYPE_ATTRS` gives the attributes of that element type, with `ATTR_NO` and `ATTR_TYPE_NAME`.

## The rule

`RoutineParameters` joins the return value of a function to `ALL_COLL_TYPES` and `ALL_TYPE_ATTRS`. The join applies only at position 0 and only when the data type is `TABLE` or `VARRAY`. For each attribute of the element type, the result has a row with the mode `table`. The name is the attribute name and the data type is `ATTR_TYPE_NAME`. The ordinal is the attribute number plus the highest parameter position of the function, so the columns follow the parameters. One subquery finds that position for one function, and nothing scans the whole catalog.

An argument of an object type or a collection type, in or out, is not at position 0, so it gets no table rows. A collection of a scalar, such as `TABLE OF NUMBER`, has no element type with attributes, so it gets none either. The statement keeps the same columns on every release, and it has no fragment for a release.

The statement never gave a row for the return value, whether it is a scalar or a collection, because it reads position above 0 only. That is unchanged. A function that returns a collection of an object type is now described by its `table` rows, and `Functions` still gives `TABLE` as its `result_type`. The `default` column is a `LONG`, which cannot be in a `UNION`, so the statement uses a join and not a second `SELECT`.

## What was measured

All of it on Oracle 21c XE. The tests `TestOracleTableFunctionColumns` and `TestOracleDefaultsAndTypesAsWritten` read `BOOKS_BY_AUTHOR` in the fixture, and `BOOKS_BY_AUTHOR` in the booktest schema, and check the `in` row and the `table` rows with their types and ordinals. The fixture also has a function with an object argument and a collection argument, and a pipelined function that returns a table of `NUMBER`. They give no `table` row.
