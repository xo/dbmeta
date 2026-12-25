# D335. A Firebird default is the value alone

Status: Amends D304.

Firebird keeps the source text of a default as the person typed it, with the clause that starts it. The model returned that text, so `Column.Default` was `DEFAULT 7`. A client that writes `DEFAULT` and the field got `DEFAULT DEFAULT 7`, which is not valid SQL. dbtpl asked for the value alone, as every other model returns it.

The maintainers decided on 2026-12-25 that dbmeta removes the start of the clause. The field now holds `7`. It is the same for a column, a domain and the parameter of a routine.

## What changes for a client

A client that removed the word itself sees a value with no word. A client that printed the text as it came prints it without the word. The style of the dump in D304 removed the word, and it no longer does.

A copy from Firebird to another product now keeps a default that is a number, a string, a boolean or the current time. Before, the `dump` package did not read a text that starts with the word, so it reported each one as not translated.

## What was measured

Firebird 5.0 kept `default 7`, `DEFAULT   9` and, for a parameter written as `x int = 1`, the text `= 1`. So the word can be in any case and with any white space, and an `=` can be in its place.

The source is a blob, so the Scan function removes the start and not the statement, as `trimDefault` does for Oracle (D321). `TestFirebirdDefaultsAreValues` checks each form on Firebird 3.0, 4.0 and 5.0.
