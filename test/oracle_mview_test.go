package test

import (
	"context"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// TestOracleTablesNamesAMaterializedView reads a materialized view, which Oracle lists as a
// table too. It is one row of its own type, and the type is a filter. See D339.
func TestOracleTablesNamesAMaterializedView(t *testing.T) {
	db := openOracle(t)
	drop := []string{
		"BEGIN EXECUTE IMMEDIATE 'DROP MATERIALIZED VIEW mv_type_v'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -12003 THEN RAISE; END IF; END;",
		"BEGIN EXECUTE IMMEDIATE 'DROP TABLE mv_type_t'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;",
	}
	for _, s := range drop {
		mustExec(t, db, s)
	}
	t.Cleanup(func() {
		for _, s := range drop {
			// The context of the test has ended here.
			if _, err := db.ExecContext(context.Background(), s); err != nil {
				t.Errorf("%s: %v", s, err)
			}
		}
	})
	mustExec(t, db, "CREATE TABLE mv_type_t (id NUMBER(9) PRIMARY KEY)")
	mustExec(t, db, "CREATE MATERIALIZED VIEW mv_type_v AS SELECT id FROM mv_type_t")
	var user string
	if err := db.QueryRowContext(t.Context(), "SELECT USER FROM dual").Scan(&user); err != nil {
		t.Fatalf("reading the user: %v", err)
	}
	m := metaFor(t, dbmeta.Oracle, db)
	for _, tt := range []struct {
		types []string
		want  string
	}{
		{nil, "MV_TYPE_T table, MV_TYPE_V materialized view"},
		{[]string{"table"}, "MV_TYPE_T table"},
		{[]string{"materialized view"}, "MV_TYPE_V materialized view"},
	} {
		var got []string
		for r, err := range dbmeta.Tables.Each(t.Context(), m, db, dbmeta.Args{Schema: user, Name: "MV_TYPE_%", Types: tt.types, WithSystem: true}) {
			if err != nil {
				t.Fatalf("reading the tables: %v", err)
			}
			got = append(got, r.Name+" "+r.Type)
		}
		if got := strings.Join(got, ", "); got != tt.want {
			t.Errorf("types %v gives %s, and want %s", tt.types, got, tt.want)
		}
	}
	snap, err := dump.Read(t.Context(), m, db, dump.Filter{Schemas: []string{user}, Tables: []string{"MV_TYPE_%"}, WithSystem: true})
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	if len(snap.Schemas) != 1 || len(snap.Schemas[0].Tables) != 1 || len(snap.Schemas[0].Views) != 1 || !snap.Schemas[0].Views[0].Materialized {
		t.Errorf("the snapshot is %+v, and want one table and one materialized view", snap.Schemas)
	}
}
