# D322. An Oracle vector has its dimensions and format

Status: Decided.

dbtpl asked that a VECTOR column of Oracle 23ai and later be reported with its
dimension count and its format, such as `VECTOR(3, FLOAT32)`. It wants
`VECTOR(*, *)` where either one is not fixed, as the DDL of Oracle writes it.
Before this decision the model reported only `VECTOR`.

## What was measured

The measurement ran on Oracle AI Database 26ai Free 23.26.4. `ALL_TAB_COLS` has
a column `VECTOR_INFO`, and `ALL_TAB_COLUMNS` does not. For each vector column
it holds the dimensions, the format and the storage as text, such as
`VECTOR(3,FLOAT32,DENSE)`. A column declared with `*` holds `*` in that place.
A column declared as plain `VECTOR` holds `VECTOR(*,*,DENSE)`. A sparse column
holds `SPARSE` in place of `DENSE`.

The view also keeps the dimension count in `CHAR_LENGTH`, and it is 0 for a
column with free dimensions. It keeps no format in a column of its own, so
`VECTOR_INFO` is the only source of the format. `DATA_LENGTH` is 8200 for every
vector.

## What was decided

The column query reads `c.vector_info` from 23ai on, and an older release pads
the source with `NULL`, so the set of columns does not change. The spelling is
in `declaredType` in `models/oracle/relation.go`. It removes `,DENSE`, because
dense is the default and the DDL does not write it, and it writes a space after
each comma. It keeps `SPARSE`. The results are `VECTOR(3, FLOAT32)`,
`VECTOR(*, *)`, `VECTOR(3, *)`, `VECTOR(*, INT8)`, `VECTOR(8, BINARY)`,
`VECTOR(2, FLOAT64)` and `VECTOR(4, FLOAT32, SPARSE)`.

The attributes of an object type and the parameters of a routine pass no
`VECTOR_INFO`, because a PL/SQL type has no dimensions. They report `VECTOR`.

## Checks

A unit test checks the statement that spells the type. The fixture creates the
table `vectors` with one column of each kind, and a server older than 23ai
skips that step. The integration test reads the columns and compares each type.
It passed on 26ai, and it skipped on 21c, where all other Oracle tests passed.
