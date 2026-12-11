# D314. A column names the sequence it owns

Status: Amends D47.

The `dbtpl` maintainers asked on 2026-12-12 for one fact per column. A consumer that generates code must know which columns the database fills in itself. `Column.Identity` answers that for an identity column on every product that has one. It does not answer for a PostgreSQL `serial` or `bigserial` column, because `attidentity` is empty there. The only trace is a default of `nextval(...)` and a sequence that the column owns.

`dbtpl` read `Sequences` and matched `OwnedBy` to the column, which costs a second statement and depends on the text format of `OwnedBy`.

`Column.OwnedSequence` holds the qualified name of that sequence, as `schema.name` with each part quoted where it needs it. It comes from the dependency of the type `a` in `pg_depend`, with the column as the referenced object. The lookup is by the table and the column number, which `pg_depend_reference_index` holds, so it passes the D47 cost test. `EXPLAIN` on PostgreSQL 19 shows one index probe for each column and no scan of the catalog.

An identity column owns its sequence with the type `i`. The field leaves that case absent, because `Identity` already answers it.

Only the PostgreSQL model fills the field. CockroachDB shares the statement, but it numbers a `serial` column with `unique_rowid()` and owns no sequence, so it reports absent. Redshift has its own statement and has no such ownership, so it reports absent too.

The test is `TestSerialColumnOwnsItsSequence`. It ran on PostgreSQL 9.6 and 15, and the scan tests ran on CockroachDB 26.3.
