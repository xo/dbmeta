package test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// loadTarget is a product that a client copies rows into, and the statements that
// make the table that ResolveTable, ReadTable and the loader are tried on.
type loadTarget struct {
	dialect dbmeta.Dialect
	driver  string
	// dsn is the DSN of the connection, which names the database where the product
	// needs one for an unqualified name. An empty env uses dsn alone.
	env, dsn string
	connect  func(admin string) string
	// name is the table as the catalog holds it.
	name string
	// setup makes the table and teardown removes it. The table has the columns id,
	// name, born and seen, and id is the key.
	setup, teardown []string
	// born reads the column born of the row with id 1 as text.
	born string
}

var loadTargets = []loadTarget{
	{
		dialect: dbmeta.PostgreSQL, driver: "pgx", env: "DBMETA_POSTGRES", name: "dbm_load",
		setup:    []string{"CREATE TABLE dbm_load (id integer PRIMARY KEY, name text, born date, seen timestamp)"},
		teardown: []string{"DROP TABLE IF EXISTS dbm_load"},
		born:     "SELECT born::text FROM dbm_load WHERE id = 1",
	},
	{
		dialect: dbmeta.MySQL, driver: "mysql", env: "DBMETA_MYSQL", name: "dbm_load",
		connect: func(admin string) string { return strings.Replace(admin, ")/?", ")/dbm_load_db?", 1) },
		setup: []string{
			"CREATE DATABASE IF NOT EXISTS dbm_load_db",
			"CREATE TABLE dbm_load_db.dbm_load (id int PRIMARY KEY, name varchar(20), born date, seen timestamp NULL)",
		},
		teardown: []string{"DROP DATABASE IF EXISTS dbm_load_db"},
		born:     "SELECT CAST(born AS CHAR) FROM dbm_load WHERE id = 1",
	},
	{
		dialect: dbmeta.SQLServer, driver: "sqlserver", env: "DBMETA_SQLSERVER", name: "dbm_load",
		setup:    []string{"CREATE TABLE dbo.dbm_load (id int PRIMARY KEY, name varchar(20), born date, seen datetime2)"},
		teardown: []string{"DROP TABLE IF EXISTS dbo.dbm_load"},
		born:     "SELECT CONVERT(varchar(10), born, 23) FROM dbm_load WHERE id = 1",
	},
	{
		dialect: dbmeta.Oracle, driver: "oracle", env: "DBMETA_ORACLE", name: "DBM_LOAD",
		setup:    []string{"CREATE TABLE dbm_load (id number(9) PRIMARY KEY, name varchar2(20), born date, seen timestamp)"},
		teardown: []string{"DROP TABLE dbm_load PURGE"},
		born:     "SELECT TO_CHAR(born, 'YYYY-MM-DD') FROM dbm_load WHERE id = 1",
	},
	{
		dialect: dbmeta.SQLite3, driver: "sqlite3", dsn: "file:dbm_load?mode=memory&cache=shared", name: "dbm_load",
		setup:    []string{"CREATE TABLE dbm_load (id integer PRIMARY KEY, name text, born date, seen timestamp)"},
		teardown: []string{"DROP TABLE IF EXISTS dbm_load"},
		born:     "SELECT CAST(born AS TEXT) FROM dbm_load WHERE id = 1",
	},
	{
		dialect: dbmeta.SQLite3, driver: "sqlite", dsn: "file:dbm_load2?mode=memory&cache=shared", name: "dbm_load",
		setup:    []string{"CREATE TABLE dbm_load (id integer PRIMARY KEY, name text, born date, seen timestamp)"},
		teardown: []string{"DROP TABLE IF EXISTS dbm_load"},
		born:     "SELECT CAST(born AS TEXT) FROM dbm_load WHERE id = 1",
	},
	{
		dialect: dbmeta.DuckDB, driver: "duckdb", dsn: "", name: "dbm_load",
		setup:    []string{"CREATE TABLE dbm_load (id integer PRIMARY KEY, name varchar, born date, seen timestamp)"},
		teardown: []string{"DROP TABLE IF EXISTS dbm_load"},
		born:     "SELECT CAST(born AS VARCHAR) FROM dbm_load WHERE id = 1",
	},
}

// TestALoaderMovesRowsIntoATableThatItResolved resolves a name, reads the one table,
// builds a loader of the target for values that no product gave, binds a row and reads
// the date back. It holds the date to the text a script writes, which SQLite and the
// drivers that move a time to their own zone each got wrong once (D310).
func TestALoaderMovesRowsIntoATableThatItResolved(t *testing.T) {
	for _, tg := range loadTargets {
		t.Run(string(tg.dialect)+"/"+tg.driver, func(t *testing.T) {
			dsn := tg.dsn
			if tg.env != "" {
				if dsn = os.Getenv(tg.env); dsn == "" {
					t.Skipf("set %s to run against a server", tg.env)
				}
			}
			ctx := context.WithoutCancel(t.Context())
			admin := openAt(t, tg.driver, dsn)
			if tg.driver == "sqlite3" || tg.driver == "sqlite" {
				admin.SetMaxOpenConns(1)
			}
			for _, q := range tg.teardown {
				admin.ExecContext(ctx, q) //nolint:errcheck // what an earlier run left is not a fault
			}
			for _, q := range tg.setup {
				if _, err := admin.ExecContext(ctx, q); err != nil {
					t.Fatalf("making the table: %v\n%s", err, q)
				}
			}
			t.Cleanup(func() {
				for _, q := range tg.teardown {
					admin.ExecContext(ctx, q) //nolint:errcheck // a cleanup at the end is best effort
				}
			})
			db := admin
			if tg.connect != nil {
				db = openAt(t, tg.driver, tg.connect(dsn))
			}
			versions, err := tg.dialect.Version(ctx, db)
			if err != nil {
				t.Fatalf("reading the version: %v", err)
			}
			m, err := dbmeta.New(tg.dialect, versions)
			if err != nil {
				t.Fatalf("building the meta: %v", err)
			}
			schema, table, err := dump.ResolveTable(ctx, m, db, "", tg.name)
			if err != nil {
				t.Fatalf("resolving %s: %v", tg.name, err)
			}
			if table != tg.name {
				t.Fatalf("resolved %s.%s, want the table %s", schema, table, tg.name)
			}
			t.Logf("resolved %s to %s.%s", tg.name, schema, table)
			if _, _, err := dump.ResolveTable(ctx, m, db, "", "dbm_no_such_table"); !isNotFound(err) {
				t.Errorf("an absent table: got %v, want ErrNotFound", err)
			}
			if s2, t2, err := dump.ResolveTable(ctx, m, db, schema, table); err != nil || s2 != schema || t2 != table {
				t.Errorf("a qualified name: got %s.%s, %v", s2, t2, err)
			}
			snap, err := dump.ReadTable(ctx, m, db, schema, table)
			if err != nil {
				t.Fatalf("reading the table: %v", err)
			}
			if len(snap.Schemas) != 1 || len(snap.Schemas[0].Tables) != 1 || len(snap.Schemas[0].Tables[0].Columns) != 4 {
				t.Fatalf("expected one table with four columns, got %+v", snap.Schemas)
			}
			if k := snap.Schemas[0].Tables[0].Constraints; len(k) == 0 || k[0].Kind != "primary key" {
				t.Errorf("expected the primary key, got %+v", k)
			}
			l, err := dump.NewTargetLoader(snap, schema, table, "", dump.Policy{})
			if err != nil {
				t.Fatalf("building the loader: %v", err)
			}
			l, err = l.WithColumns(tg.dialect.FoldIdentifier("id"), tg.dialect.FoldIdentifier("born"), tg.dialect.FoldIdentifier("name"))
			if err != nil {
				t.Fatalf("naming the columns: %v", err)
			}
			args, err := l.Args([][]any{{int64(1), time.Date(1920, 1, 2, 0, 0, 0, 0, time.UTC), "x"}})
			if err != nil {
				t.Fatalf("binding the row: %v", err)
			}
			stmt := l.InsertArgs(1)
			if _, err := db.ExecContext(ctx, stmt, args...); err != nil {
				t.Fatalf("inserting: %v\n%s", err, stmt)
			}
			var got string
			if err := db.QueryRowContext(ctx, tg.born).Scan(&got); err != nil {
				t.Fatalf("reading the date back: %v", err)
			}
			if got != "1920-01-02" {
				t.Errorf("the date is %q, want 1920-01-02\n%s", got, fmt.Sprint(args...))
			}
		})
	}
}

func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), dbmeta.ErrNotFound.Error())
}

var _ = sql.ErrNoRows
