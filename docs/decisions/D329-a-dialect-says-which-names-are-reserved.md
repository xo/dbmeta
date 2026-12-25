# D329. A dialect says which names are reserved

Status: Amends D143.

dbtpl writes a column name bare unless `FoldIdentifier` changes it or it is not a plain word. On Firebird that wrote `year` bare, and Firebird refused it. A client cannot know the reserved words of a product without a list, and the rule of dbtpl is that a product fact lives in dbmeta. The maintainers approved the design on 2026-12-12.

## What was decided

`Dialect.Reserved(name)` says whether name is a reserved word of the product. The match ignores case. A name that already starts with a double quote, a backtick or a square bracket is quoted, so `Reserved` returns false for it. A dialect with no model, and a model with no list, return false.

The list holds the words that the product refuses as the bare name of a column, and no others. It is the strict list. A client quotes exactly those words. A word that is only a keyword in some places, such as `year` in PostgreSQL, is not in it.

A model holds its list in `keywords.go` as one string of upper case words, and sets `Info.Reserved` to `dbmeta.ReservedWords(list)`. The function keeps its own copy, so a caller cannot change it. There is no exported map or slice.

## Why a static list

`Reserved` takes no database, as `QuoteIdentifier` takes none. A list read from the server at run time was rejected. It needs a connection, a privilege (Oracle reads `V$RESERVED_WORDS` only as an administrator) and a statement per product, and SQL Server and SQLite have no such catalog at all. The list changes only when a release adds a keyword, and a test in the `test` module compares it with each server.

## How the lists were measured

A word counts as reserved when `CREATE TABLE t (word int)` is refused, or the product's closest form. Each test reads the keywords that the server lists, probes each one, and fails when a refused word is missing from the list. Where the server publishes a list of reserved words, the test fails when that list holds a word that `Reserved` does not. The same probe wrote the data. `DBMETA_RESERVED_DUMP` names a file that the test appends the refused words to.

| Product | Words | Source of the candidates | Releases measured |
| --- | --- | --- | --- |
| PostgreSQL | 101 | `pg_get_keywords()` | 14.24 and 19.0 |
| MySQL and MariaDB | 287 | `information_schema.KEYWORDS` | MySQL 9.7.2, MariaDB 10.11.19, 11.8.9, 13.0.2 and 13.1.2 |
| Oracle | 110 | `V$RESERVED_WORDS` | 11g (11.2) and 21c (21.3) |
| SQL Server | 179 | the Microsoft documentation | 2019 and 2022 |
| SQLite | 58 | the SQLite documentation | 3.53.4 and 3.54.1 |
| Firebird | 220 | the strings of the engine library, and `RDB$KEYWORDS` from 5.0 | 3.0.14, 4.0.7 and 5.0.4 |
| SAP HANA | 86 | `SYS.RESERVED_KEYWORDS` | 2.00.082 |

PostgreSQL refuses exactly the categories R (reserved) and T (reserved, can be a function or type) of `pg_get_keywords()`. It accepts C and U as a column name. The only difference between 14 and 19 is SYSTEM_USER, which arrived in 16.

MySQL and MariaDB share one dialect and one `Info`, so the list is the union of the two. MySQL 9.7 reserves 264 words and MariaDB 11.8 reserves 247. Each reserves words that the other accepts. MySQL alone reserves DATABASE, SCHEMA, ROW, FUNCTION and WINDOW. MariaDB alone reserves OFFSET, RETURNING and VECTOR. MariaDB 10.11 reserves MASTER_SSL_VERIFY_SERVER_CERT and 11.8 does not. Quoting a word that did not need it is harmless and leaving one bare is an error, so a word that any release reserves is in the list. A version gate needs the version of the server, and a client that asks has no connection, so there is none. MariaDB 13.0 reserves TO_DATE, and the other releases accept it. MariaDB 11.8 and 10.11 list their keywords in `information_schema.KEYWORDS` and have no RESERVED column.

Oracle 11g and 21c each refuse 109 words. 11g refuses PRIVILEGES and accepts EXCEPT, and 21c does the opposite, so the list holds both.

SQLite accepts most keywords as a name, because its parser falls back to an identifier. Neither driver compiles `PRAGMA keyword_list`, so the candidates are the words of the documentation.

SQL Server has no catalog of keywords. Its documentation lists the Transact-SQL words and the ODBC words, and the probe found that 179 of the 312 are refused. The ODBC words that SQL Server accepts as a column, such as YEAR and DAY, are not in the list.

## What was not measured

MySQL 8.4, Oracle 19c and 23ai, SQL Server 2017 and 2025, and Firebird 5.0 were not measured when the lists were written, because a container of each existed and another session owned it. A test runs against any of them with `dbrun test`.

On 2026-12-25 the test passed on every MariaDB, MySQL and Oracle release of the Tested and Nightly tiers, which includes MySQL 8.4, Oracle 23ai and Oracle 26ai. That run added TO_DATE for MariaDB 13.0 and PRIVILEGES for Oracle 11g. Oracle 19c, and SQL Server 2017 and 2025, are left.

On the same day the test ran on Firebird 5.0.4 and found 12 words that the list did not have. MIN, VALUE, RECORD_VERSION, RDB$DB_KEY and RDB$RECORD_VERSION are reserved in 3.0 and 4.0 too. The strings of the engine library do not show them, so the first run never tried them. The candidates now hold every word of `RDB$KEYWORDS` of 5.0 as well. The list also has COMMENT and SCHEMA, which 5.0 marks as reserved and accepts as a column.

Every other dialect of the root list answers false. `docs/BACKLOG.md` holds the follow up.

Firebird 3.0 and 4.0 have no `RDB$KEYWORDS`. The candidates are the upper case strings of the engine library of each release, and the words of `RDB$KEYWORDS` of 5.0. A `CREATE TABLE` costs a third of a second there, so the test first tries `select 1 as word` and runs `CREATE TABLE` only for a word that the select refuses. Both forms gave the same answer for a sample of 671 words and for all 109 words on Oracle. Firebird 3.0 refuses 198 words, 4.0 refuses 217 and 5.0 refuses 218. YEAR is one of them. The list keeps the 19 that 4.0 added and the one that 5.0 added, and the test names them. The list of SAP HANA is the view `SYS.RESERVED_KEYWORDS` and CONSTRAINT, which the view leaves out.

## SQL Server wiring

The SQL Server list is in `models/sqlserver/keywords.go`. The line `Reserved: reserved,` in `Info` of `models/sqlserver/sqlserver.go` and the SQL Server rows of `TestReserved` in `all/syntax_test.go` were left for the maintainers, because another session was editing that package.
