# D312. The dialect splits a qualified name

Status: Amends D143.

The `usql` maintainers decided on 2026-11-30 that `\copy` takes the split of a qualified name from `dbmeta`. `usql` split a name at dots outside quotes and folded each part with `FoldIdentifier`. That read double quotes and backticks and not the brackets of SQL Server, so `[dbo].[t]` was not found.

`Dialect.SplitIdentifier(name)` returns the parts of a qualified name as the database reads it, each folded as `FoldIdentifier` folds it. A part is quoted with double quotes, with backticks where the product quotes with them, or with brackets where the product writes them. A doubled closing quote inside a part is one quote. Space outside a quote is dropped. An empty part stays empty, because SQL Server reads `db..t` as the default schema of `db`. A quote that is never closed, text after a quoted part, a quote inside a plain part and a name with no text are `ErrInvalidIdentifier`.

`FoldIdentifier` reads a name between brackets too, for a product whose syntax has brackets. Before, `[Book]` kept its brackets on SQL Server.

The rule follows `Syntax.Backticks`, `Syntax.Brackets` and `Fold`, which each model already sets. The function has no table of its own. It is tested against the quoted forms of PostgreSQL, Oracle, MySQL and SQL Server. The forms were not run against a server, because the function only reads text and the quote characters are the ones measured for D311.
