package dump_test

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
	_ "github.com/xo/dbmeta/models/hive"
	_ "github.com/xo/dbmeta/models/impala"
	_ "github.com/xo/dbmeta/models/mysql"
	_ "github.com/xo/dbmeta/models/trino"
)

// snapshotOf is a one table snapshot of the dialect d, with the columns given as
// name and the text of the type.
func snapshotOf(t *testing.T, d dbmeta.Dialect, cols ...[2]string) *dump.Snapshot {
	t.Helper()
	var columns []dump.Column
	for _, c := range cols {
		typ, err := dump.ParseType(d, c[1])
		if err != nil {
			t.Fatalf("parsing %s: %v", c[1], err)
		}
		columns = append(columns, dump.Column{Name: c[0], Type: typ, Nullable: true})
	}
	return &dump.Snapshot{
		Version: dump.SnapshotVersion, Dialect: string(d),
		Schemas: []dump.Schema{{Name: "s", Tables: []dump.Table{{Name: "t", Columns: columns}}}},
	}
}

func TestATargetLoaderReadsAValueByTheRulesOfItsSource(t *testing.T) {
	t.Parallel()
	snap := snapshotOf(t, dbmeta.MySQL, [2]string{"ts", "timestamp"})
	// 10:00 in a zone that is not UTC.
	value := time.Date(2026, 11, 29, 10, 0, 0, 0, time.FixedZone("x", 7*3600))
	for _, tt := range []struct {
		name string
		from dbmeta.Dialect
		want string
	}{
		// A MySQL driver gives the clock of the session in its own location, so the
		// clock is the value, whatever the location.
		{"a source with a session clock", dbmeta.MySQL, "2026-11-29 10:00:00"},
		// A source with no rule gives an instant, which the target reads in UTC.
		{"no source", "", "2026-11-29 03:00:00"},
	} {
		l, err := dump.NewTargetLoader(snap, "s", "t", tt.from, dump.Policy{})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		args, err := l.Args([][]any{{value}})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got, _ := args[0].(string); got != tt.want {
			t.Errorf("%s: got %v, want %s", tt.name, args[0], tt.want)
		}
	}
}

func TestATargetLoaderHasNoQueryToReadFromItsSource(t *testing.T) {
	t.Parallel()
	l, err := dump.NewTargetLoader(snapshotOf(t, dbmeta.MySQL, [2]string{"id", "int"}), "s", "t", "", dump.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if got := l.SelectAll(); got != "" {
		t.Errorf("SelectAll: got %q, want nothing", got)
	}
	if got := dump.SourceSession(dbmeta.MySQL); len(got) == 0 {
		t.Errorf("SourceSession: got nothing for MySQL")
	}
	if got := dump.SourceSession(dbmeta.PostgreSQL); len(got) != 0 && got[0] == "" {
		t.Errorf("SourceSession: got %q for PostgreSQL", got)
	}
}

func TestATargetLoaderBindsADateAsTextForSQLite(t *testing.T) {
	t.Parallel()
	snap := snapshotOf(t, dbmeta.SQLite3, [2]string{"born", "date"})
	if _, err := dump.NewTargetLoader(snap, "main", "t", dbmeta.PostgreSQL, dump.Policy{}); !errors.Is(err, dbmeta.ErrNotFound) {
		t.Fatalf("a table the snapshot lacks: got %v, want ErrNotFound", err)
	}
	l, err := dump.NewTargetLoader(snap, "s", "t", dbmeta.PostgreSQL, dump.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	args, err := l.Args([][]any{{time.Date(1920, 1, 2, 0, 0, 0, 0, time.UTC)}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := args[0].(string); got != "1920-01-02" {
		t.Errorf("got %v, want 1920-01-02", args[0])
	}
}

func TestWithColumnsKeepsTheOrderAndNamesWhatIsWrong(t *testing.T) {
	t.Parallel()
	l, err := dump.NewTargetLoader(pgSnapshot(), "public", "t", "", dump.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	sub, err := l.WithColumns("name", "id")
	if err != nil {
		t.Fatal(err)
	}
	if got := sub.Columns(); len(got) != 2 || got[0] != "name" || got[1] != "id" {
		t.Errorf("Columns: got %v, want [name id]", got)
	}
	if got := len(l.Columns()); got != 3 {
		t.Errorf("the loader it came from changed: %d columns", got)
	}
	// id is identity always, so the INSERT overrides it, and a loader with no id does not.
	if got := sub.InsertArgs(1); !contains(got, "OVERRIDING") {
		t.Errorf("InsertArgs: got %s, want an override for the identity column", got)
	}
	only, err := l.WithColumns("name")
	if err != nil {
		t.Fatal(err)
	}
	if got := only.InsertArgs(1); contains(got, "OVERRIDING") {
		t.Errorf("InsertArgs: got %s, want no override without the identity column", got)
	}
	for name, want := range map[string]error{
		"nope": dbmeta.ErrNotFound,
		"n":    dump.ErrComputedColumn,
	} {
		if _, err := l.WithColumns(name); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
	}
	if _, err := l.WithColumns("id", "id"); !errors.Is(err, dump.ErrBadValue) {
		t.Errorf("a column twice: got %v, want ErrBadValue", err)
	}
	if _, err := l.WithColumns(); !errors.Is(err, dbmeta.ErrNotFound) {
		t.Errorf("no column: got %v, want ErrNotFound", err)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestSupportSaysWhichDialectsLoad(t *testing.T) {
	t.Parallel()
	for _, d := range []dbmeta.Dialect{dbmeta.PostgreSQL, dbmeta.MySQL, dbmeta.SQLite3, dbmeta.Oracle, dbmeta.Trino, dbmeta.Impala, dbmeta.Hive} {
		if c := dump.Support(d); !c.Load || c.LoadWhy != nil {
			t.Errorf("%s: got %+v, want a loader", d, c)
		}
	}
	for _, d := range []dbmeta.Dialect{dbmeta.Redshift, dbmeta.Dialect("no-such-product")} {
		c := dump.Support(d)
		if c.Load || c.LoadWhy == nil {
			t.Errorf("%s: got %+v, want no loader and a reason", d, c)
		}
	}
	if c := dump.Support(dbmeta.Trino); c.Target {
		t.Errorf("Trino: got a target, want a loader only")
	}
}

func TestQuoteLiteralNeedsTheSessionOnlyForABackslash(t *testing.T) {
	if got, err := dump.QuoteLiteral(dbmeta.MySQL, `a'b`, dbmeta.Quoting{}); err != nil || got != `'a''b'` {
		t.Errorf("a value with no backslash: got %q, %v", got, err)
	}
	if _, err := dump.QuoteLiteral(dbmeta.MySQL, `a\b`, dbmeta.Quoting{}); !errors.Is(err, dbmeta.ErrQuotingUnknown) {
		t.Errorf("a backslash with no session: got %v", err)
	}
	on := dbmeta.Quoting{BackslashEscapes: sql.Null[bool]{V: true, Valid: true}}
	off := dbmeta.Quoting{BackslashEscapes: sql.Null[bool]{V: false, Valid: true}}
	if got, _ := dump.QuoteLiteral(dbmeta.MySQL, `a\b`, on); got != `'a\\b'` {
		t.Errorf("escapes on: got %q", got)
	}
	if got, _ := dump.QuoteLiteral(dbmeta.MySQL, `a\b`, off); got != `'a\b'` {
		t.Errorf("escapes off: got %q", got)
	}
	if _, err := dump.QuoteLiteral(dbmeta.MySQL, "a\x00b", on); !errors.Is(err, dbmeta.ErrInvalidString) {
		t.Errorf("a NUL: got %v", err)
	}
}
