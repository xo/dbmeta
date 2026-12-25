# D333. The pins that waited are settled, and the nightly run loads fixtures

Status: Amends D330.

D235 and D330 left pins that the written rules did not decide, and the backlog asked whether CI loads the Chinook and booktest fixtures. The maintainers decided both on 2026-12-25.

## The pins

| Product | Decision |
| --- | --- |
| Solr | 9.11.0 takes the place of 9.10.1. A new 9 line replaces the newest 9 line, so the list does not grow |
| ClickHouse | The floor moves from 25.3 to 25.8, because 25.3 was last rebuilt on 2026-02-02. 26.3 takes the place of 25.3 in the list, so no host port moves |
| MariaDB | 10.6 stays, because its image still gets patches |
| Cassandra | 3.11 stays |
| SAP HANA | 2.00.089 waits. A fourth release moves the host port of every server after it, and its records do not exist |

SingleStore 0.2.93 needs a measurement first, and `docs/BACKLOG.md` holds it.

ClickHouse 26.3.85.2 passes the whole suite. It has no `system.constraints` and no `system.functions.deterministic`, so both arrived in 26.4 to 26.8, and the gate stays at 26.8. The gate at 25.6 for `system.named_collections.create_query` stays too, because it costs one fragment and a server of 25.3 keeps working. No release in the list tests the older side of it now.

Solr 9.11.0 fails two tests, and 9.10.1 and 10.1.0 fail the same two. The source only dump finds no row in the fixture, and a literal cannot hold a letter that ISO-8859-1 does not have. The new pin did not cause either.

## The fixtures

`dbrun test --fixtures` runs the tests, then loads both fixtures and runs the two tests that read them. The order matters: with the fixtures loaded first, the parity test fails on MySQL and MariaDB, because a user with few privileges does not see the two new databases. The nightly job uses it, and the job of a push does not, so that a push stays fast. The nightly job installs usql from a pinned release and checks its SHA-256, because usql applies the files.

Oracle 11g cannot hold the fixtures, because it has no identity column and no INSERT of several rows. `dbrun` says so and runs only the other tests. Every other Nightly release holds both.
