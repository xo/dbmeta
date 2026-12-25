# D337. A change of the own password names the right account

Status: Amends D56 and D143.

`\password` of usql with no user took the name from `CurrentUser` and passed it to `Dialect.ChangePassword`. usql ran that on servers on 2026-12-25 as an ordinary user, and it failed on six products. On SQL Server it did worse. A login named `zzlow` had a database user named `zzvictim`, and the statement changed the password of the login `zzvictim`.

## The decision

`CurrentUser` does not change. It answers who the session acts as, and other callers need that.

- `Dialect.PasswordUser(u User)` returns the name that `PasswordChange.User` takes for the user of the session. It takes what `CurrentUser` answered and runs nothing. On SQL Server that is `User.Session`, the login. When the login is absent it returns an error, and never the database user. On Databend it is the user without the quotes and the host.
- `PasswordChange.Self` says that the user changes its own password, and `PasswordChange.Versions` carries what the server reported.
- MariaDB refuses `ALTER USER` for the own account to a user without `CREATE USER`. With `Self`, and a server that reports MariaDB, the statement is `SET PASSWORD = PASSWORD('...')`. MySQL has no `PASSWORD` function from 8.0, so the version decides.
- Databend writes `a@b` as `a%40b`, and a user named `a%40b` in the same way. With `Self` the statement is `ALTER USER USER()`, which names no user, so it cannot reach the wrong one.
- `Info.OldPassword` is true for Vertica and Exasol too, because both refuse the own password without the old one. It is about the own password. An administrator that names another user gives no old password, and nothing changes there.
- Cassandra and ScyllaDB have no statement for the current user. `PasswordUser` gets no name there and returns `ErrMissingParam`. The caller uses the user that it connected with, because only the caller knows it.

The zero value of each new field gives the statement of before, so a caller that names a user sees no change.

## ArangoDB takes no semicolon

`RETURN 1;` is a syntax error on ArangoDB 3.12.14, and `RETURN 1` works. The model sets `TerminatorStripped`, so a client removes it.

## Firebird writes without waiting for the disk

`dbrun` turns off forced writes on each Firebird server that it starts, with `gfix -write async`. The northwind fixture did not finish in 100 seconds before and takes 7 seconds after. A crash of the machine can damage such a database, and a test server holds nothing that matters. The fixtures booktest and northwind need a usql newer than 0.21.6 on Firebird, because that release cuts a routine body at the first semicolon. Both load with the main branch of usql of 2026-12-25, so the files did not change.

## What was measured

`TestAUserChangesItsOwnPassword` makes a user, logs in as that user, changes the password and logs in again. It passed on PostgreSQL 18, MariaDB 13.1, MySQL 26.10, SQL Server 2022, Vertica 25.1, Exasol 2026.2 and Databend 1.2.976. The SQL Server case has a second login with the name of the database user, and that login keeps its password.

A contained user of SQL Server has no login. `ALTER LOGIN` is refused for it, so nothing wrong is changed, and its own password needs `ALTER USER`. That is in `docs/BACKLOG.md`.
