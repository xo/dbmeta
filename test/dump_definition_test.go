package test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// TestARoutineDefinitionCreatesTheRoutine makes a function, reads the statement that creates
// it, drops the function and runs the statement. See D339.
func TestARoutineDefinitionCreatesTheRoutine(t *testing.T) {
	for _, tt := range []struct {
		name    string
		dialect dbmeta.Dialect
		open    func(*testing.T) *sql.DB
		// current reads the schema that the function goes in.
		current string
		create  []string
		// drop removes the function, and other the one whose name is like it.
		drop, other   string
		routine, call string
	}{
		{
			name: "mysql", dialect: dbmeta.MySQL, open: openMySQLDump, current: "SELECT DATABASE()",
			create: []string{"DROP FUNCTION IF EXISTS def_total", "DROP FUNCTION IF EXISTS defxtotal",
				"CREATE FUNCTION def_total(a int, b int) RETURNS int DETERMINISTIC RETURN a + b",
				"CREATE FUNCTION defxtotal(z int) RETURNS int DETERMINISTIC RETURN z"},
			drop: "DROP FUNCTION def_total", other: "DROP FUNCTION defxtotal", routine: "def_total", call: "SELECT def_total(2, 3)",
		},
		{
			name: "oracle", dialect: dbmeta.Oracle, open: openOracle, current: "SELECT USER FROM dual",
			create: []string{"CREATE OR REPLACE FUNCTION def_total(a NUMBER, b NUMBER) RETURN NUMBER IS\nBEGIN\n  RETURN a + b;\nEND;",
				"CREATE OR REPLACE FUNCTION defxtotal(z NUMBER) RETURN NUMBER IS BEGIN RETURN z; END;"},
			drop: "DROP FUNCTION def_total", other: "DROP FUNCTION defxtotal", routine: "DEF_TOTAL", call: "SELECT def_total(2, 3) FROM dual",
		},
		{
			name: "duckdb", dialect: dbmeta.DuckDB, open: openDuckDBAt, current: "SELECT current_schema()",
			create: []string{"CREATE MACRO def_total(a, b) AS a + b", "CREATE MACRO defxtotal(z) AS z"},
			drop:   "DROP MACRO def_total", routine: "def_total", call: "SELECT def_total(2, 3)",
		},
		{
			name: "postgres", dialect: dbmeta.PostgreSQL, open: open, current: "SELECT current_schema()",
			create: []string{"CREATE OR REPLACE FUNCTION def_total(a int, b int) RETURNS int LANGUAGE sql AS 'SELECT a + b'",
				"CREATE OR REPLACE FUNCTION defxtotal(z int) RETURNS int LANGUAGE sql AS 'SELECT z'"},
			// PostgreSQL 9.6 needs the types of the arguments.
			drop: "DROP FUNCTION def_total(int, int)", other: "DROP FUNCTION defxtotal(int)",
			routine: "def_total", call: "SELECT def_total(2, 3)",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := tt.open(t)
			t.Cleanup(func() {
				for _, s := range []string{tt.drop, tt.other} {
					// The context of the test has ended here, and the copy of DuckDB is a file
					// that goes away.
					if tt.dialect == dbmeta.DuckDB {
						return
					}
					if _, err := db.ExecContext(context.Background(), s); err != nil {
						t.Errorf("%s: %v", s, err)
					}
				}
			})
			for _, s := range tt.create {
				mustExec(t, db, s)
			}
			var schema string
			if err := db.QueryRowContext(t.Context(), tt.current).Scan(&schema); err != nil {
				t.Fatalf("%s: %v", tt.current, err)
			}
			m := metaFor(t, tt.dialect, db)
			var found []dbmeta.Function
			for f, err := range dbmeta.Functions.Each(t.Context(), m, db, dbmeta.Args{Schema: schema, Name: tt.routine, WithSystem: true}) {
				if err != nil {
					t.Fatalf("reading the functions: %v", err)
				}
				if f.Name == tt.routine {
					found = append(found, f)
				}
			}
			if len(found) != 1 {
				t.Fatalf("%d functions are named %s, and want 1", len(found), tt.routine)
			}
			def, err := dump.RoutineDefinition(t.Context(), m, db, found[0])
			if err != nil {
				t.Fatalf("reading the definition: %v", err)
			}
			mustExec(t, db, tt.drop)
			mustExec(t, db, def)
			var got any
			if err := db.QueryRowContext(t.Context(), tt.call).Scan(&got); err != nil {
				t.Fatalf("%s: %v", tt.call, err)
			}
			if b, ok := got.([]byte); ok {
				got = string(b)
			}
			if fmt.Sprint(got) != "5" {
				t.Errorf("%s gives %v, and want 5, from\n%s", tt.call, got, def)
			}
		})
	}
}

// TestARoutineWithNoSourceHasNoDefinition asks for a function that is compiled into DuckDB.
func TestARoutineWithNoSourceHasNoDefinition(t *testing.T) {
	db := openDuckDBAt(t)
	m := metaFor(t, dbmeta.DuckDB, db)
	f, ok, err := dbmeta.First(dbmeta.Functions.Each(t.Context(), m, db, dbmeta.Args{Name: "abs", WithSystem: true}))
	if err != nil || !ok {
		t.Fatalf("reading abs: %v, %v", ok, err)
	}
	if _, err := dump.RoutineDefinition(t.Context(), m, db, f); !errors.Is(err, dbmeta.ErrNotFound) {
		t.Errorf("the definition of abs gives %v, and want ErrNotFound", err)
	}
}
