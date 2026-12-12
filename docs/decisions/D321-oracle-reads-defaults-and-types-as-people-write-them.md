# D321. Oracle reads defaults and types as people write them

Status: Decided.

dbtpl asked for three changes to what the Oracle model reports. It also asked
for a table function in the Oracle fixtures.

## A default has no trailing white space

Oracle keeps the text of a DEFAULT as a LONG and adds a space after it. A
column declared `DEFAULT 2000` reports `2000 `, and `DEFAULT ''` reports
`'' `. dbmeta now removes the white space at the end of the text. It keeps
the leading characters and everything inside quotes. A LONG cannot be wrapped
in a function, so the Scan function does it, in `trimDefault`. Every place
that reads a default uses it: the columns, the parameters of a routine, and
the domains of 23ai.

## A type of PUBLIC has no owner

The type builder already left out the owner SYS. A column of type XMLTYPE
reached through a public synonym reported `"PUBLIC"."XMLTYPE"`. PUBLIC owns no
type, so the builder leaves out that owner in the same way.

## The fixtures have a table function

dbtpl runs `SELECT * FROM TABLE(books_by_author(1))`. The fixture
`dbmeta_fixture` and the booktest file for Oracle now make the object type
`book_row`, the collection type `book_rows` and the pipelined function
`books_by_author` with the parameter `p_author_id`. The fixture also has the
table `typed`, which holds the defaults 2000 and 'x' and a column of XMLTYPE.
`TestBooktestFixture` and `TestOracleDefaultsAndTypesAsWritten` check what
dbmeta reports. In the booktest file, every semicolon inside the function has
a backslash, as in D317, so that usql does not end the statement there.

## What was measured

On Oracle 21c Express, `dbrun fixture booktest oracle-21c` ran twice with the
same result, and the two tests passed. Oracle 23ai and later were not run for
these three changes.
