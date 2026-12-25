package all_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/xo/dbmeta"
)

// TestFoldIdentifier checks the rule each fold follows, and that a quoted
// name keeps its case. Each product's fold is measured against a real server
// by scanEveryQuery in the test module (D143).
func TestFoldIdentifier(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dialect  dbmeta.Dialect
		in, want string
	}{
		{dbmeta.PostgreSQL, "Book", "book"},
		{dbmeta.PostgreSQL, `"Book"`, "Book"},
		{dbmeta.PostgreSQL, `"a""b"`, `a"b`},
		{dbmeta.Oracle, "book", "BOOK"},
		{dbmeta.Oracle, `"book"`, "book"},
		{dbmeta.MySQL, "Book", "Book"},
		{dbmeta.MySQL, "`Book`", "Book"},
		// SQL Server quotes with brackets and double quotes, and not with
		// backticks, so a backtick is part of the name.
		{dbmeta.SQLServer, "`Book`", "`Book`"},
		{dbmeta.SQLServer, "[Book]", "Book"},
		{dbmeta.SQLServer, "[a]]b]", "a]b"},
		{dbmeta.PostgreSQL, "[Book]", "[book]"},
		{dbmeta.Dialect("no such dialect"), "Book", "Book"},
	} {
		if got := c.dialect.FoldIdentifier(c.in); got != c.want {
			t.Errorf("%s: FoldIdentifier(%q) = %q, want %q", c.dialect, c.in, got, c.want)
		}
	}
}

// TestPattern checks how a psql pattern splits and folds: at the first dot
// outside double quotes, with the text outside them folded as the product
// folds a name, and * and ? made LIKE wildcards. See D169.
func TestPattern(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dialect      dbmeta.Dialect
		in           string
		schema, name string
	}{
		{dbmeta.PostgreSQL, "", "", ""},
		{dbmeta.PostgreSQL, "film*", "", "film%"},
		{dbmeta.PostgreSQL, "Public.Film?", "public", "film_"},
		{dbmeta.PostgreSQL, `"Public"."Film*"`, "Public", "Film*"},
		{dbmeta.PostgreSQL, `"a.b".c`, "a.b", "c"},
		{dbmeta.PostgreSQL, `x."a""b"`, "x", `a"b`},
		{dbmeta.PostgreSQL, "a.b.c", "a", "b.c"},
		{dbmeta.PostgreSQL, `my"Table"x`, "", "myTablex"},
		{dbmeta.Oracle, "hr.emp*", "HR", "EMP%"},
		{dbmeta.Oracle, `hr."emp"`, "HR", "emp"},
		{dbmeta.MySQL, "Shop.Film*", "Shop", "Film%"},
		{dbmeta.Dialect("no such dialect"), "A.b*", "A", "b%"},
	} {
		schema, name := c.dialect.Pattern(c.in)
		if schema != c.schema || name != c.name {
			t.Errorf("%s: Pattern(%q) = %q, %q, want %q, %q", c.dialect, c.in, schema, name, c.schema, c.name)
		}
	}
}

// TestSplitIdentifier checks that a qualified name splits as each product reads it (D312).
func TestSplitIdentifier(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dialect dbmeta.Dialect
		in      string
		want    []string
		bad     bool
	}{
		{dbmeta.PostgreSQL, "Public.Film", []string{"public", "film"}, false},
		{dbmeta.PostgreSQL, `"Sch"."a.b"`, []string{"Sch", "a.b"}, false},
		{dbmeta.PostgreSQL, `"a""b"`, []string{`a"b`}, false},
		{dbmeta.Oracle, `scott."emp"`, []string{"SCOTT", "emp"}, false},
		{dbmeta.MySQL, "`My.Db`.T", []string{"My.Db", "T"}, false},
		{dbmeta.SQLServer, "[dbo].[my table]", []string{"dbo", "my table"}, false},
		{dbmeta.SQLServer, "db..[t]", []string{"db", "", "t"}, false},
		{dbmeta.SQLServer, "[a]]b].t", []string{"a]b", "t"}, false},
		{dbmeta.SQLServer, ` "x" . y `, []string{"x", "y"}, false},
		{dbmeta.PostgreSQL, `"open`, nil, true},
		{dbmeta.PostgreSQL, `"a"b`, nil, true},
		{dbmeta.PostgreSQL, `a"b"`, nil, true},
		{dbmeta.PostgreSQL, "  ", nil, true},
	} {
		got, err := c.dialect.SplitIdentifier(c.in)
		if c.bad {
			if !errors.Is(err, dbmeta.ErrInvalidIdentifier) {
				t.Errorf("%s: SplitIdentifier(%q) = %q, %v, want ErrInvalidIdentifier", c.dialect, c.in, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: SplitIdentifier(%q) = %q, %v, want %q", c.dialect, c.in, got, err, c.want)
		}
	}
	if _, err := dbmeta.Dialect("no such dialect").SplitIdentifier("a"); !errors.Is(err, dbmeta.ErrModelNotBuilt) {
		t.Errorf("an unknown dialect: got %v", err)
	}
}

// TestReserved checks that a name is matched in any case, that a quoted name
// is not a reserved word, that a name that is no reserved word is false, and
// that a dialect with no list answers false. The lists are measured against a
// server by the test module (D329).
func TestReserved(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dialect dbmeta.Dialect
		name    string
		want    bool
	}{
		{dbmeta.PostgreSQL, "select", true},
		{dbmeta.PostgreSQL, "SELECT", true},
		{dbmeta.PostgreSQL, "Select", true},
		// year is a keyword of PostgreSQL that a column can be named.
		{dbmeta.PostgreSQL, "year", false},
		{dbmeta.PostgreSQL, "book", false},
		{dbmeta.PostgreSQL, `"select"`, false},
		{dbmeta.PostgreSQL, "", false},
		// year is reserved in Firebird and it is not in PostgreSQL.
		{dbmeta.Firebird, "year", true},
		{dbmeta.Firebird, "value", true},
		{dbmeta.Firebird, "Min", true},
		{dbmeta.Firebird, "Year", true},
		{dbmeta.Firebird, `"year"`, false},
		{dbmeta.MySQL, "`select`", false},
		{dbmeta.MySQL, "select", true},
		{dbmeta.MySQL, "year", false},
		{dbmeta.Oracle, "level", true},
		{dbmeta.Oracle, "year", false},
		{dbmeta.SQLite3, "select", true},
		{dbmeta.SQLite3, "year", false},
		{dbmeta.SQLServer, "select", true},
		{dbmeta.SQLServer, "Table", true},
		{dbmeta.SQLServer, "[select]", false},
		{dbmeta.SQLServer, "year", false},
		{dbmeta.Dialect("no such dialect"), "select", false},
	} {
		if _, ok := c.dialect.Info(); !ok {
			continue
		}
		if got := c.dialect.Reserved(c.name); got != c.want {
			t.Errorf("%s: Reserved(%q) = %t, want %t", c.dialect, c.name, got, c.want)
		}
	}
}

// TestNestedCommentsNeedsBlockComments checks that no model says that comments nest
// where it says that there are none. See D334.
func TestNestedCommentsNeedsBlockComments(t *testing.T) {
	t.Parallel()
	for _, d := range dbmeta.Dialects() {
		if syn, ok := d.Syntax(); ok && syn.NestedComments && !syn.BlockComments {
			t.Errorf("%s: NestedComments is true and BlockComments is false", d)
		}
	}
}
