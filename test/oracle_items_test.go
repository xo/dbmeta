package test

import (
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// TestOracleDefaultsAndTypesAsWritten checks that a default has no trailing
// space, that a type reached through a public synonym has no owner, and that
// the table function of the fixture is reported. See D321.
func TestOracleDefaultsAndTypesAsWritten(t *testing.T) {
	db := openOracle(t)
	ctx := t.Context()
	m := setupOracle(t, db)

	args := dbmeta.Args{Schema: "DBMETA_FIXTURE", Parent: "TYPED"}.Map()
	columns := make(map[string]dbmeta.Column)
	for c, err := range dbmeta.Columns.All(ctx, m, db, args) {
		if err != nil {
			t.Fatalf("reading the columns: %v", err)
		}
		columns[c.Name] = c
	}
	for name, want := range map[string]string{"RANK": "2000", "MARK": "'x'", "BLANK": "NULL"} {
		got := columns[name].Default
		switch {
		case !got.Valid:
			t.Errorf("%s has no default", name)
		case got.V != strings.TrimSpace(got.V):
			t.Errorf("%s has the default %q, which has white space around it", name, got.V)
		case name != "BLANK" && got.V != want:
			t.Errorf("%s has the default %q, want %q", name, got.V, want)
		}
	}
	if got := columns["DOC"].DataType; strings.Contains(got, "PUBLIC") || !strings.Contains(got, "XMLTYPE") {
		t.Errorf("DOC has the type %q, want XMLTYPE with no owner", got)
	}

	var found bool
	for f, err := range dbmeta.Functions.All(ctx, m, db, oraArgs()) {
		if err != nil {
			t.Fatalf("reading the functions: %v", err)
		}
		if f.Name == "BOOKS_BY_AUTHOR" {
			found = true
			if !strings.Contains(f.ResultType.V, "BOOK_ROWS") {
				t.Logf("the table function returns %q", f.ResultType.V)
			}
		}
	}
	if !found {
		t.Error("dbmeta does not list the table function BOOKS_BY_AUTHOR")
	}
}

// TestOracleTableFunctionColumns checks that the columns of the table that a
// function returns come as parameters with the mode table, after the last
// parameter. A record argument and a table of a scalar give none. See D327.
func TestOracleTableFunctionColumns(t *testing.T) {
	db := openOracle(t)
	ctx := t.Context()
	m := setupOracle(t, db)

	read := func(schema, routine string) []dbmeta.RoutineParameter {
		t.Helper()
		var all []dbmeta.RoutineParameter
		args := dbmeta.Args{Schema: schema, Parent: routine}.Map()
		for p, err := range dbmeta.RoutineParameters.All(ctx, m, db, args) {
			if err != nil {
				t.Fatalf("reading the parameters of %s: %v", routine, err)
			}
			all = append(all, p)
		}
		return all
	}
	type want struct {
		name, mode, dataType string
		ordinal              int
	}
	check := func(schema, routine string, wants []want) {
		t.Helper()
		got := read(schema, routine)
		if len(got) != len(wants) {
			t.Fatalf("%s.%s has %d parameters, want %d: %+v", schema, routine, len(got), len(wants), got)
		}
		for i, w := range wants {
			p := got[i]
			if p.Name.V != w.name || p.Mode != w.mode || p.DataType != w.dataType || int(p.Ordinal) != w.ordinal {
				t.Errorf("%s.%s parameter %d is %q %q %q %d, want %+v", schema, routine, i,
					p.Name.V, p.Mode, p.DataType, p.Ordinal, w)
			}
		}
	}
	check("DBMETA_FIXTURE", "BOOKS_BY_AUTHOR", []want{
		{"P_AUTHOR_ID", "IN", "NUMBER", 1},
		{"BOOK_ID", "table", "NUMBER", 2},
		{"TITLE", "table", "VARCHAR2", 3},
	})
	// A record argument and a collection argument are not a returned table.
	check("DBMETA_FIXTURE", "BOOK_COUNT", []want{
		{"B", "IN", "OBJECT", 1},
		{"FOUND", "OUT", "TABLE", 2},
	})
	// A table of a scalar names no column.
	check("DBMETA_FIXTURE", "NUMBERS_UP_TO", []want{
		{"TOP", "IN", "NUMBER", 1},
	})

	// The function of the booktest fixture, when dbrun loaded it.
	if got := read("BOOKTEST", "BOOKS_BY_AUTHOR"); len(got) > 0 {
		check("BOOKTEST", "BOOKS_BY_AUTHOR", []want{
			{"P_AUTHOR_ID", "IN", "NUMBER", 1},
			{"BOOK_ID", "table", "INTEGER", 2},
			{"TITLE", "table", "NVARCHAR2", 3},
		})
	}
}

// TestOracleVectorColumnsHaveTheirDimensions checks that a vector column
// reports its dimension count and its format as Oracle writes them in DDL.
// Only 23ai and later have the type. See D322.
func TestOracleVectorColumnsHaveTheirDimensions(t *testing.T) {
	db := openOracle(t)
	ctx := t.Context()
	m := setupOracle(t, db)

	columns := make(map[string]dbmeta.Column)
	args := dbmeta.Args{Schema: "DBMETA_FIXTURE", Parent: "VECTORS"}.Map()
	for c, err := range dbmeta.Columns.All(ctx, m, db, args) {
		if err != nil {
			t.Fatalf("reading the columns: %v", err)
		}
		columns[c.Name] = c
	}
	if len(columns) == 0 {
		t.Skip("the server has no VECTOR type")
	}
	for name, want := range map[string]string{
		"FIXED":  "VECTOR(3, FLOAT32)",
		"FREE":   "VECTOR(*, *)",
		"SIZED":  "VECTOR(3, *)",
		"TYPED":  "VECTOR(*, INT8)",
		"BITS":   "VECTOR(8, BINARY)",
		"WIDE":   "VECTOR(2, FLOAT64)",
		"SPARSE": "VECTOR(4, FLOAT32, SPARSE)",
	} {
		if got := columns[name].DataType; got != want {
			t.Errorf("%s has the type %q, want %q", name, got, want)
		}
	}
}
