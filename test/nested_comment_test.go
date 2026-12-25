package test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// nestedCommentQuery is the statement that a dialect runs as a probe, when it is
// not a SELECT of an expression. It has one %s, where the comment goes.
var nestedCommentQuery = map[dbmeta.Dialect]string{
	dbmeta.Cassandra: "SELECT key %s FROM system.local",
	dbmeta.Neo4j:     "RETURN 1 %s AS a",
	dbmeta.ArangoDB:  "RETURN 1 %s",
	dbmeta.SurrealDB: "RETURN 1 %s",
	dbmeta.InfluxQL:  "SHOW %s DATABASES",
}

// TestNestedCommentsIsMeasured sends a comment inside a comment to each server
// and holds the model to the answer. `/* a /* b */ c */` is one comment where
// comments nest. Where they do not, the first */ ends it and `c */` is an
// error. The plain comment runs first, so that a server that reads no comment
// at all is not taken for one that does not nest. See D334.
func TestNestedCommentsIsMeasured(t *testing.T) {
	for _, tg := range alignTargets {
		if syn, ok := tg.dialect.Syntax(); !ok || !syn.BlockComments {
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
				if tg.prep != nil {
					var err error
					if dsn, err = tg.prep(t.Context(), dsn); err != nil {
						t.Fatalf("preparing the session: %v", err)
					}
				}
				from := tg.from
				// Oracle before 23ai has no SELECT without a table.
				if tg.dialect == dbmeta.Oracle {
					from = " FROM dual"
				}
				measureNestedComments(t, tg.dialect, openAt(t, driver, dsn), "SELECT 1 %s"+from)
			})
		}
	}
	for _, tg := range []struct {
		dialect dbmeta.Dialect
		open    func(*testing.T) *sql.DB
	}{
		{dbmeta.Elasticsearch, openElasticsearch},
		{dbmeta.OpenSearch, openOpenSearch},
		{dbmeta.InfluxQL, openInfluxQL},
		{dbmeta.Spanner, openSpanner},
	} {
		t.Run(string(tg.dialect), func(t *testing.T) {
			measureNestedComments(t, tg.dialect, tg.open(t), "SELECT 1 %s")
		})
	}
}

func measureNestedComments(t *testing.T, d dbmeta.Dialect, db *sql.DB, query string) {
	t.Helper()
	if q, ok := nestedCommentQuery[d]; ok {
		query = q
	}
	run := func(comment string) error {
		return drainQuery(t.Context(), db, fmt.Sprintf(query, comment))
	}
	if err := run("/* a */"); err != nil {
		t.Fatalf("running a statement with a plain comment: %v", err)
	}
	err := run("/* a /* b */ c */")
	syn, _ := d.Syntax()
	if got := err == nil; got != syn.NestedComments {
		t.Errorf("%s nests comments: %t, and the model says %t (%v)", d, got, syn.NestedComments, err)
	}
	if err != nil {
		t.Logf("%s refused the nested comment: %s", d, strings.SplitN(err.Error(), "\n", 2)[0])
	}
}

// drainQuery runs a statement and reads its rows to the end, because some
// drivers report an error of the statement only then.
func drainQuery(ctx context.Context, db *sql.DB, query string) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return fmt.Errorf("running %s: %w", query, err)
	}
	defer rows.Close()
	for rows.Next() {
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading %s: %w", query, err)
	}
	return nil
}
