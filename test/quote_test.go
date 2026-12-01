package test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// hostileStrings are values that a literal has to carry through unchanged.
var hostileStrings = []string{
	"plain", `a'b`, `a\b`, `bar\'`, `\`, `x\`, `''`, `\\`, `a\'; SELECT 1 --`,
	"line\nbreak\ttab\r", `"double"`, "é☃", "% _ [x]", `\n`, `\0`, ` `,
}

// hostileNames are names that a quoted identifier has to carry through unchanged.
var hostileNames = []string{
	"plain", "a b", "a`b", `a"b`, `a]b`, `a\b`, `x\`, "é☃", "select", `a'b`, "MixedCase", "a;b",
}

// TestQuotingIsMeasured writes each hostile value as a literal and as a quoted name, and
// has each server of each driver read it back (D311). A server whose answer depends on the
// session runs in both states.
func TestQuotingIsMeasured(t *testing.T) {
	for _, tg := range alignTargets {
		if _, err := dump.QuoteLiteral(tg.dialect, "x", dbmeta.Quoting{}); err != nil {
			continue
		}
		for _, driver := range tg.drivers {
			t.Run(string(tg.dialect)+"/"+driver, func(t *testing.T) {
				dsn, ok := tg.dsns[driver]
				if !ok {
					if dsn = os.Getenv(tg.env); dsn == "" {
						t.Skipf("set %s to run against a server", tg.env)
					}
				}
				measureQuoting(t, tg, driver, dsn)
			})
		}
	}
}

func measureQuoting(t *testing.T, tg alignTarget, driver, dsn string) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	db := openAt(t, driver, dsn)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	defer conn.Close()
	// Oracle before 23ai has no SELECT without a table.
	if tg.dialect == dbmeta.Oracle && tg.from == "" {
		tg.from = " FROM dual"
	}
	for _, q := range tg.before {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("preparing the session: %v", err)
		}
	}
	for _, q := range tg.after {
		defer conn.ExecContext(ctx, q) //nolint:errcheck // a cleanup at the end is best effort
	}
	// Each state of the session that changes the answer.
	states := []string{""}
	switch tg.dialect {
	case dbmeta.MySQL:
		states = []string{"SET SESSION sql_mode = ''", "SET SESSION sql_mode = 'NO_BACKSLASH_ESCAPES'"}
	case dbmeta.PostgreSQL:
		states = []string{"SET standard_conforming_strings = on", "SET standard_conforming_strings = off"}
	}
	for _, state := range states {
		if state != "" {
			if _, err := conn.ExecContext(ctx, state); err != nil {
				// PostgreSQL 19 removed standard_conforming_strings = off.
				if tg.dialect == dbmeta.PostgreSQL && strings.Contains(err.Error(), "non-standard string literals") {
					t.Logf("%s: %v", state, err)
					continue
				}
				t.Fatalf("setting the session: %v", err)
			}
		}
		q := readQuoting(ctx, t, conn, tg.dialect)
		for _, v := range hostileStrings {
			lit, err := dump.QuoteLiteral(tg.dialect, v, q)
			if err != nil {
				t.Errorf("%q in %q: %v", v, state, err)
				continue
			}
			var got sql.NullString
			if err := conn.QueryRowContext(ctx, "SELECT "+lit+tg.from).Scan(&got); err != nil {
				t.Errorf("%q in %q: %v\n%s", v, state, err, lit)
				continue
			}
			if got.String != v {
				t.Errorf("%q in %q: the server read %q from %s", v, state, got.String, lit)
			}
		}
	}
	for _, name := range hostileNames {
		id, err := dump.QuoteIdentifier(tg.dialect, name)
		if err != nil {
			if tg.dialect == dbmeta.Oracle && strings.Contains(name, `"`) {
				continue
			}
			t.Errorf("name %q: %v", name, err)
			continue
		}
		cols, err := columnNames(ctx, conn, "SELECT 1 AS "+id+tg.from)
		if err != nil {
			t.Errorf("name %q: %v\n%s", name, err, id)
			continue
		}
		if len(cols) != 1 {
			t.Errorf("name %q: the server returned %d columns", name, len(cols))
			continue
		}
		if cols[0] != name {
			t.Errorf("name %q: the server named the column %q from %s", name, cols[0], id)
		}
	}
}

// readQuoting reads the session of conn the way a client does.
func readQuoting(ctx context.Context, t *testing.T, conn *sql.Conn, d dbmeta.Dialect) dbmeta.Quoting {
	t.Helper()
	query, n, ok := d.QuotingQuery()
	if !ok {
		return dbmeta.Quoting{}
	}
	cols := make([]string, n)
	ptrs := make([]any, n)
	for i := range cols {
		ptrs[i] = &cols[i]
	}
	if err := conn.QueryRowContext(ctx, query).Scan(ptrs...); err != nil {
		t.Fatalf("reading the quoting: %v", err)
	}
	q, err := d.ParseQuoting(cols)
	if err != nil {
		t.Fatalf("parsing the quoting: %v", err)
	}
	return q
}

// columnNames runs query and returns the names of its columns.
func columnNames(ctx context.Context, conn *sql.Conn, query string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	return cols, rows.Err()
}
