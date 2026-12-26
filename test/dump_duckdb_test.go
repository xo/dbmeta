package test

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// intoCase is a schema of one product that a dump moves into another one.
type intoCase struct {
	name     string
	dialect  dbmeta.Dialect
	open     func(*testing.T) *sql.DB
	setup    []string
	teardown []string
	policy   dump.Policy
	tables   []string
	// query reads what the copy holds in DuckDB, and want is the text of its rows.
	query, want string
	// has are the texts that the script for DuckDB holds.
	has []string
}

func intoCases() []intoCase {
	return []intoCase{
		{
			name: "postgres", dialect: dbmeta.PostgreSQL, open: open,
			setup: []string{
				"DROP SCHEMA IF EXISTS dump_into CASCADE", "CREATE SCHEMA dump_into",
				`CREATE TYPE dump_into."Mood" AS ENUM ('sad', 'it''s ok', 'happy')`,
				`CREATE TABLE dump_into.review (id int PRIMARY KEY, feeling dump_into."Mood" DEFAULT 'happy', past dump_into."Mood"[])`,
				"INSERT INTO dump_into.review VALUES (1, 'it''s ok', '{sad,happy}'), (2, DEFAULT, NULL)",
			},
			teardown: []string{"DROP SCHEMA IF EXISTS dump_into CASCADE"},
			tables:   []string{"review"},
			query:    "SELECT id, feeling::VARCHAR, past::VARCHAR FROM dump_into.review ORDER BY id",
			want:     "[1 it's ok [sad, happy]]\n[2 happy <nil>]",
			has:      []string{`"feeling" ENUM('sad', 'it''s ok', 'happy')`, `"past" ENUM('sad', 'it''s ok', 'happy')[]`},
		},
		{
			name: "clickhouse", dialect: dbmeta.ClickHouse, open: openClickHouse,
			setup: []string{
				"DROP DATABASE IF EXISTS dump_into", "CREATE DATABASE dump_into",
				"CREATE TABLE dump_into.product (id Int32, category Enum8('tea' = 1, 'it\\'s, coffee' = -2)) ENGINE = MergeTree ORDER BY id",
				"INSERT INTO dump_into.product VALUES (1, 'tea'), (2, 'it\\'s, coffee')",
			},
			teardown: []string{"DROP DATABASE IF EXISTS dump_into"},
			tables:   []string{"product"},
			query:    "SELECT id, category::VARCHAR FROM dump_into.product ORDER BY id",
			want:     "[1 tea]\n[2 it's, coffee]",
			has:      []string{`"category" ENUM(`, `'it''s, coffee'`},
		},
		{
			name: "mysql", dialect: dbmeta.MySQL, open: openMySQL,
			setup: []string{
				"DROP DATABASE IF EXISTS dump_into", "CREATE DATABASE dump_into",
				"CREATE TABLE dump_into.product (id int PRIMARY KEY, code int, UNIQUE KEY code (code))",
				"CREATE TABLE dump_into.item (id int PRIMARY KEY, code int, product_id int, UNIQUE KEY code (code), FOREIGN KEY (product_id) REFERENCES product (id))",
				"CREATE TABLE dump_into.review (id int PRIMARY KEY, product_id int, KEY item (product_id), FOREIGN KEY (product_id) REFERENCES product (id))",
				"CREATE TABLE dump_into.stock (id int PRIMARY KEY, product_id int, FOREIGN KEY (product_id) REFERENCES product (id))",
				"INSERT INTO dump_into.product VALUES (1, 1)",
				"INSERT INTO dump_into.item VALUES (1, 1, 1)", "INSERT INTO dump_into.review VALUES (1, 1)",
				"INSERT INTO dump_into.stock VALUES (1, 1)",
			},
			teardown: []string{"DROP DATABASE IF EXISTS dump_into"},
			tables:   []string{"product", "item", "review", "stock"},
			query:    "SELECT table_name, index_name FROM duckdb_indexes() ORDER BY 1, 2",
			want:     "[item product_id]\n[review review_item]\n[stock stock_product_id]",
		},
		{
			name: "sqlserver", dialect: dbmeta.SQLServer, open: openSQLServer,
			setup: append(dropSQLServerInto(),
				"CREATE SCHEMA dump_into",
				"CREATE TABLE dump_into.price (id int PRIMARY KEY, valid_from datetime2 GENERATED ALWAYS AS ROW START NOT NULL, "+
					"valid_to datetime2 GENERATED ALWAYS AS ROW END NOT NULL, PERIOD FOR SYSTEM_TIME (valid_from, valid_to)) "+
					"WITH (SYSTEM_VERSIONING = ON (HISTORY_TABLE = dump_into.price_history))",
				"INSERT INTO dump_into.price (id) VALUES (1)"),
			teardown: dropSQLServerInto(),
			policy:   dump.Policy{Default: dump.Allow{Lossy: true}},
			tables:   []string{"price"},
			query:    "SELECT id, valid_to::VARCHAR FROM dump_into.price",
			want:     "[1 9999-12-31 23:59:59.999999]",
			has:      []string{`"valid_to" TIMESTAMP NOT NULL`},
		},
	}
}

func dropSQLServerInto() []string {
	return []string{
		"IF OBJECT_ID('dump_into.price') IS NOT NULL ALTER TABLE dump_into.price SET (SYSTEM_VERSIONING = OFF)",
		"DROP TABLE IF EXISTS dump_into.price", "DROP TABLE IF EXISTS dump_into.price_history", "DROP SCHEMA IF EXISTS dump_into",
	}
}

// TestADumpLoadsIntoDuckDB moves the tables that stopped a dump of usql: an enum of
// PostgreSQL and of ClickHouse, two indexes of MySQL with one name, and the end of the period
// of a temporal table of SQL Server. See D339.
func TestADumpLoadsIntoDuckDB(t *testing.T) {
	for _, tt := range intoCases() {
		t.Run(tt.name, func(t *testing.T) {
			db := tt.open(t)
			t.Cleanup(func() {
				for _, s := range tt.teardown {
					// The context of the test has ended here.
					if _, err := db.ExecContext(context.Background(), s); err != nil {
						t.Errorf("%s: %v", s, err)
					}
				}
			})
			for _, s := range tt.setup {
				mustExec(t, db, s)
			}
			snap, err := dump.Read(t.Context(), metaFor(t, tt.dialect, db), db, dump.Filter{Schemas: []string{"dump_into"}})
			if err != nil {
				t.Fatalf("reading: %v", err)
			}
			var pre, post []dump.Statement
			var script strings.Builder
			for st, err := range dump.Script(snap, dbmeta.DuckDB, tt.policy) {
				if err != nil {
					t.Fatalf("writing the script: %v", err)
				}
				script.WriteString(st.SQL + ";\n")
				if st.Stage == dump.Post {
					post = append(post, st)
				} else {
					pre = append(pre, st)
				}
			}
			for _, text := range tt.has {
				if !strings.Contains(script.String(), text) {
					t.Errorf("the script has no %s:\n%s", text, script.String())
				}
			}
			dst := openDuckDBAt(t)
			runScript(t, dst, pre)
			for _, form := range []string{"literal", "bound"} {
				for _, table := range slices.Backward(tt.tables) {
					mustExec(t, dst, "DELETE FROM dump_into."+table)
				}
				for _, table := range tt.tables {
					loadInto(t, db, dst, snap, table, form, tt.policy)
				}
			}
			runScript(t, dst, post)
			if got := cellText(readCells(t, dst, tt.query)); got != tt.want {
				t.Errorf("%s gives\n%s\nwant\n%s", tt.query, got, tt.want)
			}
		})
	}
}

// loadInto writes the rows of a table into DuckDB, as literals or as bound values.
func loadInto(t *testing.T, src, dst *sql.DB, snap *dump.Snapshot, table, form string, policy dump.Policy) {
	t.Helper()
	l, err := dump.NewLoader(snap, "dump_into", table, dbmeta.DuckDB, policy)
	if err != nil {
		t.Fatalf("preparing the loader of %s: %v", table, err)
	}
	cells := readCells(t, src, l.SelectAll())
	if len(cells) == 0 {
		t.Fatalf("%s gives no row", l.SelectAll())
	}
	if form == "literal" {
		s, err := l.Insert(cells)
		if err != nil {
			t.Fatalf("writing the INSERT of %s: %v", table, err)
		}
		mustExec(t, dst, s)
		return
	}
	args, err := l.Args(cells)
	if err != nil {
		t.Fatalf("converting the rows of %s: %v", table, err)
	}
	if _, err := dst.ExecContext(t.Context(), l.InsertArgs(len(cells)), args...); err != nil {
		t.Fatalf("%s: %v", l.InsertArgs(len(cells)), err)
	}
}
