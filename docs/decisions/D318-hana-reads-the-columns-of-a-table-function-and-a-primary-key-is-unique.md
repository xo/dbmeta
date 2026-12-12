# D318. HANA reads the columns of a table function, and a primary key index is unique

Status: Amended by D319.

The `dbtpl` maintainers found two gaps in the HANA model on 2026-12-12, while they made Go code from the Northwind fixture.

## The columns of a table function

A table function is declared `RETURNS TABLE (...)`. `SYS.FUNCTION_PARAMETERS` has one row for it, a `RETURN` parameter of the type `TABLE_TYPE`, and no more. `RoutineParameters` gave only that row, where PostgreSQL gives a row with the mode `table` for each column of the returned table.

HANA keeps those columns in `SYS.FUNCTION_PARAMETER_COLUMNS`. A table that a function returns has the parameter position 0 there. `RoutineParameters` now adds a row with the mode `table` for each such column. Its ordinal continues after the last parameter, so the order is the one that PostgreSQL gives and no ordinal repeats. The data type is spelled the way the other rows spell it.

A table typed parameter of a function or a procedure is not read. It has a parameter position above 0 and a name, and this decision leaves it out.

## A primary key index is unique

`Index.Unique` came from `INDEX_TYPE LIKE '%UNIQUE%'`. The index of a primary key has a type such as `CPBTREE`, and `SYS.INDEXES` marks the key in `CONSTRAINT`, so every primary key index read as not unique. The field is now true when the type says unique or when `CONSTRAINT` is `PRIMARY KEY`.

## What was measured

Both were read on SAP HANA 2.00.088. The fixture has a table function `book_titles`, which returns three columns, and `TestHANATableFunctionColumns` reads them. `TestHANADescribeFields` requires every primary index to be unique. The whole HANA test set passes.
