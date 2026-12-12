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
	for p, err := range dbmeta.RoutineParameters.All(ctx, m, db, dbmeta.Args{Schema: "DBMETA_FIXTURE", Parent: "BOOKS_BY_AUTHOR"}.Map()) {
		if err != nil {
			t.Fatalf("reading the parameters: %v", err)
		}
		if p.Name.V != "P_AUTHOR_ID" {
			t.Errorf("the parameter is %q, want P_AUTHOR_ID", p.Name.V)
		}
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
