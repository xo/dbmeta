package dbmeta

import (
	"fmt"
	"strings"
)

// Syntax is the lexical forms a product's SQL has. A client that splits text
// into statements reads it to know which characters open a string, a
// comment or a quoted name, so that a semicolon inside one does not end the
// statement. usql's lexer took these per driver, and they are the product's
// grammar, the same for every driver of it. See D143.
type Syntax struct {
	// DollarQuotes is a string between $$ and $$, or between $tag$ and $tag$.
	DollarQuotes bool
	// BlockComments is a comment between /* and */.
	BlockComments bool
	// NestedComments says that a block comment can hold another one, so that
	// `/* a /* b */ c */` is one comment. PostgreSQL, SQL Server and DuckDB
	// read it so. In a product that does not, the first */ ends the comment. It
	// is true only where BlockComments is. See D334.
	NestedComments bool
	// SlashComments is a comment from // to the end of the line.
	SlashComments bool
	// HashComments is a comment from # to the end of the line.
	HashComments bool
	// Backticks is a name between backticks.
	Backticks bool
	// Brackets is a name between square brackets, as SQL Server and SQLite
	// write one. See D264.
	Brackets bool
	// BackslashEscapes says that a backslash in a string between single or
	// double quotes escapes the next character, so `'it\'s'` is one string.
	// The MySQL family reads one. PostgreSQL and the others read a backslash
	// as an ordinary character, and a client that reads it as an escape
	// joins two strings or cuts one. See D266.
	BackslashEscapes bool
	// DashComments is a comment from two dashes to the end of the line. Every
	// SQL product reads one. Cypher does not: `(a)--(b)` is a relationship and
	// `5--3` is 8, so a client that reads two dashes as a comment cuts the
	// statement there. See D261.
	DashComments bool
	// BeginEndBlocks says that the body of a stored program can sit between
	// BEGIN and END with no quotes around it, and hold semicolons that do
	// not end the statement. A CREATE of a PROCEDURE, FUNCTION, TRIGGER or
	// EVENT is the case, and a client that splits at each semicolon cuts the
	// body into pieces that the server refuses. A transaction is not such a body.
	// A client keeps splitting `BEGIN; ...; END;`.
	// False for a product that quotes the body, as PostgreSQL does with
	// dollar quotes, and for one with no stored programs. See D249.
	BeginEndBlocks bool
	// AnonymousBlocks says that a statement which starts with BEGIN or
	// DECLARE is a block of code that the server runs, and a client must keep
	// it whole to its last END. Oracle is the case. The block ends at the
	// semicolon after its last END.
	// False where a bare BEGIN starts a transaction, and where DECLARE is a
	// statement of its own, as in SQL Server. See D252.
	AnonymousBlocks bool
}

// Terminator is what a product does with a semicolon that ends a statement.
type Terminator int

// Terminator values.
const (
	// TerminatorKept is a product that takes the semicolon, which is most.
	TerminatorKept Terminator = iota
	// TerminatorStripped is a product that refuses a semicolon at the end of
	// a statement, such as Trino and Presto, so a client removes it.
	TerminatorStripped
	// TerminatorStrippedUnlessEnd is Oracle, which refuses the semicolon at
	// the end of a statement and needs it at the end of a PL/SQL block, so a
	// client removes it unless the statement ends with `END;` or with `END` and
	// the name of the unit, as `END payroll;` does.
	TerminatorStrippedUnlessEnd
	// TerminatorRequired is a product that refuses a statement that does not
	// end with a semicolon, such as MaxCompute, so a client adds one when the
	// statement has none. A statement of dbmeta already ends with one. See D237.
	TerminatorRequired
)

// Batch is a statement that opens a batch and the one that closes it, such
// as CQL's BEGIN BATCH and APPLY BATCH.
type Batch struct {
	Begin string
	End   string
}

// Fold is what a product does to the case of a name that is not quoted.
type Fold int

// Fold values.
const (
	// FoldNone keeps a name as it is written, and the product either
	// compares names with their case or compares them without it. MySQL,
	// SQL Server and SQLite are the cases.
	FoldNone Fold = iota
	// FoldLower stores a name in lower case, as PostgreSQL does.
	FoldLower
	// FoldUpper stores a name in upper case, as Oracle does.
	FoldUpper
)

// Syntax returns the lexical forms of the dialect's SQL, and false when no
// model is registered for it.
func (d Dialect) Syntax() (Syntax, bool) {
	info, ok := d.Info()
	if !ok {
		return Syntax{}, false
	}
	return info.Syntax, true
}

// FoldIdentifier returns name as the product stores it, so that a caller can
// match it against the catalog. A name between double quotes, or between
// backticks where the product quotes with them, is returned without the
// quotes and as it is written, with a doubled quote made single. Any other
// name is folded as the product folds it. A dialect that no model is
// registered for returns name as it is.
//
// psql folds a pattern the same way before it matches the catalog, which is
// why \d book finds BOOK on Oracle. See D143.
func (d Dialect) FoldIdentifier(name string) string {
	info, ok := d.Info()
	if !ok {
		return name
	}
	if n := len(name); n >= 2 {
		if info.Syntax.Brackets && name[0] == '[' && name[n-1] == ']' {
			return strings.ReplaceAll(name[1:n-1], "]]", "]")
		}
		for _, q := range []byte{'"', '`'} {
			if q == '`' && !info.Syntax.Backticks {
				continue
			}
			if name[0] == q && name[n-1] == q {
				return strings.ReplaceAll(name[1:n-1], string([]byte{q, q}), string(q))
			}
		}
	}
	switch info.Fold {
	case FoldLower:
		return strings.ToLower(name)
	case FoldUpper:
		return strings.ToUpper(name)
	}
	return name
}

// SplitIdentifier splits a qualified name, such as dbo.[my table] or "Sch"."t", into
// its parts as the database reads it, and folds each part as [Dialect.FoldIdentifier]
// does.
//
// A dot outside a quote separates two parts. A part is quoted with double quotes,
// with backticks where the product quotes with them, and with brackets where the
// product writes them, which SQL Server and SQLite do. A doubled closing quote inside
// a quoted part is one quote. Space outside a quote is dropped. A part that is empty
// stays empty, because SQL Server reads db..t as the default schema of db, and the
// caller decides what an empty part means. A quote that is never closed, a character
// after a closing quote that is not a dot, and a name with no text are
// [ErrInvalidIdentifier]. A dialect that no model is registered for returns
// [ErrModelNotBuilt]. See D312.
func (d Dialect) SplitIdentifier(name string) ([]string, error) {
	info, ok := d.Info()
	if !ok {
		return nil, ErrModelNotBuilt
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("splitting an empty name: %w", ErrInvalidIdentifier)
	}
	var parts []string
	var cur strings.Builder
	var plain strings.Builder
	closed := false
	flush := func() {
		cur.WriteString(d.FoldIdentifier(strings.TrimSpace(plain.String())))
		parts = append(parts, cur.String())
		cur.Reset()
		plain.Reset()
		closed = false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		var end byte
		switch {
		case c == '"':
			end = '"'
		case c == '`' && info.Syntax.Backticks:
			end = '`'
		case c == '[' && info.Syntax.Brackets:
			end = ']'
		}
		switch {
		case end != 0:
			if strings.TrimSpace(plain.String()) != "" || closed {
				return nil, fmt.Errorf("splitting %q: a quote inside a part: %w", name, ErrInvalidIdentifier)
			}
			plain.Reset()
			j := i + 1
			for ; j < len(name); j++ {
				if name[j] != end {
					cur.WriteByte(name[j])
					continue
				}
				if j+1 < len(name) && name[j+1] == end {
					cur.WriteByte(end)
					j++
					continue
				}
				break
			}
			if j >= len(name) {
				return nil, fmt.Errorf("splitting %q: a quote is not closed: %w", name, ErrInvalidIdentifier)
			}
			i, closed = j, true
		case c == '.':
			flush()
		case closed && c != ' ' && c != '\t':
			return nil, fmt.Errorf("splitting %q: text after a quoted part: %w", name, ErrInvalidIdentifier)
		default:
			plain.WriteByte(c)
		}
	}
	flush()
	return parts, nil
}

// Pattern splits a psql pattern, such as public.film*, into a schema pattern
// and a name pattern that a query takes, as psql does before it matches the
// catalog.
//
// The pattern splits at the first dot outside double quotes. Text outside
// double quotes is folded as the product folds a name, which is
// FoldIdentifier, and text inside them is kept as it is written, with a
// doubled quote made single. Outside double quotes, * becomes % and ?
// becomes _. A pattern with no dot is a name pattern, and the schema pattern
// is empty. A % or an _ in the pattern stays a wildcard, because the queries
// take a LIKE pattern with no escape.
func (d Dialect) Pattern(p string) (schema, name string) {
	var first, second, run strings.Builder
	cur, split, quote := &first, false, false
	flush := func() {
		cur.WriteString(d.FoldIdentifier(run.String()))
		run.Reset()
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case quote && c == '"' && i+1 < len(p) && p[i+1] == '"':
			cur.WriteByte('"')
			i++
		case c == '"':
			flush()
			quote = !quote
		case quote:
			cur.WriteByte(c)
		case c == '.' && !split:
			flush()
			cur, split = &second, true
		case c == '*':
			run.WriteByte('%')
		case c == '?':
			run.WriteByte('_')
		default:
			run.WriteByte(c)
		}
	}
	flush()
	if !split {
		return "", first.String()
	}
	return first.String(), second.String()
}

// ReservedWords builds the function for [Info.Reserved] from a list of words
// that a model measured, separated by space and written in upper case. The
// function holds its own copy of the list, so a caller cannot change it.
func ReservedWords(words string) func(upper string) bool {
	set := make(map[string]struct{})
	for w := range strings.FieldsSeq(words) {
		set[w] = struct{}{}
	}
	return func(upper string) bool {
		_, ok := set[upper]
		return ok
	}
}

// Reserved reports whether name is a reserved word of the product, which is a
// word that the product refuses as the bare name of a column, so that a client
// must quote it. The match ignores case. A name that already starts with a
// double quote, a backtick or a square bracket is quoted, so it is not a
// reserved word and Reserved returns false for it.
//
// The list holds the words that need quoting and not every keyword. A word that
// the product only treats as a keyword in some places, such as year in PostgreSQL,
// is not in it. Where two products share a dialect, as MySQL and MariaDB do, or
// where two releases differ, the list holds a word that any of them reserves. A
// word quoted when it did not need to be is harmless, and a word left bare when it
// needed quoting is an error.
//
// A dialect that no model is registered for, and a model that holds no list,
// return false. The list is static data that a model measured against a server,
// because the method takes no database. See D329.
func (d Dialect) Reserved(name string) bool {
	info, ok := d.Info()
	if !ok || info.Reserved == nil || name == "" {
		return false
	}
	switch name[0] {
	case '"', '`', '[':
		return false
	}
	return info.Reserved(strings.ToUpper(name))
}
