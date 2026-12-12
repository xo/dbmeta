# D319. A HANA table function has no return row

Status: Amends D318.

The `dbtpl` maintainers asked on 2026-12-12 whether the `return` row of a HANA table function can be left out. D318 added a row with the mode `table` for each column of the returned table. `SYS.FUNCTION_PARAMETERS` also holds a `RETURN` parameter of the type `TABLE_TYPE` for the same function, so `RoutineParameters` gave both.

The `RETURN` row only says that the function returns a table. The `table` rows say it with the columns, and a table function always has at least one. PostgreSQL gives the `table` rows and no return row for `RETURNS TABLE`. A consumer that read both products had to know to skip the HANA row, or it made a result column of the type `TABLE_TYPE`.

`RoutineParameters` now leaves out a `RETURN` parameter whose type is `TABLE_TYPE`. A function that returns a value keeps its `return` row. `Functions` still reads `result_type` from the same view and is unchanged, so it says `TABLE_TYPE` for a table function.

`TestHANATableFunctionColumns` checks that no return row appears, on SAP HANA 2.00.088.
