# D307. The dialect says whether a COPY reads its rows from the client

Status: Decided.

`usql` loads the plain output of pg_dump. After a COPY FROM STDIN statement, it reads the lines that follow as the rows, up to a line that holds only `\.`. To know that a statement is such a COPY, `usql` parsed it with its own grammar. That is a classification of a statement, so it belongs with `Dialect.Classify` (D264).

`Dialect.CopyFromStdin(stmt)` returns true when the text holds a COPY that reads its rows from the client. It uses the same lexer as `Classify`, so a STDIN in a string, a quoted name or a comment does not count. A COPY TO STDOUT, a COPY from a file and a COPY from a program do not count either.

The rows can follow only a COPY that is sent alone. If the text holds a COPY FROM STDIN and any other statement, the method returns true and `ErrCopyFromStdinNotAlone`. A trailing comment is not a statement.

`Statements.CopyFromStdin` turns it on. PostgreSQL and CockroachDB have it. CrateDB copies the PostgreSQL information and turns it off, because CrateDB has no COPY FROM STDIN. No other product was checked, so every other dialect returns false.

`Classify` keeps its signature, because a consumer already calls it.
