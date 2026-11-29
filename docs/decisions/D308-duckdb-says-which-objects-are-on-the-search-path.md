# D308. DuckDB says which objects are on the search path

Status: Amends D262.

The `usql` maintainers found that `\dt` and `\d orders` on DuckDB listed and matched tables in every schema. psql shows only the objects that the search path makes visible, unless a pattern names a schema. D262 gave `Visible` to usql for that, and it said the field is absent on a product with no search path. DuckDB has one, so the field was a gap in the model and not a choice.

The DuckDB model now fills `Visible` on `Tables`, `Indexes`, `Sequences`, `Comments`, `Functions`, `Aggregates` and `Types`. `Index.TableVisible` has the same value as `Visible`, because an index lives in the schema of its table.

An object is visible when two things are true. Its database is the current database or one of `temp` and `system`, and its schema is in `current_schemas(true)`. `current_schemas(true)` always holds `main` and `pg_catalog`, whatever `search_path` says, so an object of `main` is visible after `SET search_path`. A table in an attached database is not visible until `USE` names that database.

The statement does not filter. A row that is not visible still arrives with `Visible` false, and `usql` decides what to show (rule 13 and D262).
