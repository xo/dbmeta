# D313. PostgreSQL quoting needs no session

Status: Amends D56.

The `usql` maintainers asked on 2026-11-30 that `Dialect.Quoting` return at once, with no query, for every dialect whose quoting needs no session. `usql` called it on each connect, and on PostgreSQL that ran `SHOW standard_conforming_strings` for nothing.

D311 showed that PostgreSQL needs no state to quote a literal, because a value with a backslash is written as `E'...'`, which reads the same whatever `standard_conforming_strings` is. Only `ChangePassword` still used the state. It writes a password in the E form now, so the PostgreSQL model has no `QuotingQuery` and `Dialect.Quoting` returns the zero value for it. CockroachDB and Redshift copy that model and need nothing either.

CrateDB copied the query too. Its password statement used the state only to double a backslash, and CrateDB has no backslash escape, so it writes the literal with no state.

MySQL, MariaDB and Vertica still read their state, because the answer changes with `sql_mode` and with `standard_conforming_strings` there. A caller that wants to know whether a dialect needs a session asks `Dialect.QuotingQuery`, which is empty when it does not. `usql` does not have to know the list.

Every hostile password of D56 was set and used to log in again on PostgreSQL 19, CockroachDB and CrateDB.
