package dump_test

import (
	"errors"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
	_ "github.com/xo/dbmeta/models/avatica"
	_ "github.com/xo/dbmeta/models/clickhouse"
	_ "github.com/xo/dbmeta/models/cratedb"
	_ "github.com/xo/dbmeta/models/databend"
	_ "github.com/xo/dbmeta/models/duckdb"
	_ "github.com/xo/dbmeta/models/exasol"
	_ "github.com/xo/dbmeta/models/firebird"
	_ "github.com/xo/dbmeta/models/hana"
	_ "github.com/xo/dbmeta/models/mysql"
	_ "github.com/xo/dbmeta/models/oracle"
	_ "github.com/xo/dbmeta/models/questdb"
	_ "github.com/xo/dbmeta/models/spanner"
	_ "github.com/xo/dbmeta/models/sqlite3"
	_ "github.com/xo/dbmeta/models/sqlserver"
	_ "github.com/xo/dbmeta/models/vertica"
)

func TestASQLiteNumericColumnIsLossyOnATargetWithAFloat(t *testing.T) {
	t.Parallel()
	typ, err := dump.ParseType(dbmeta.SQLite3, "numeric")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if typ.Kind != dump.Decimal || typ.Precision != 0 {
		t.Fatalf("expected a decimal with no precision, got %+v", typ)
	}
	snap := &dump.Snapshot{
		Version: dump.SnapshotVersion, Dialect: "sqlite3",
		Schemas: []dump.Schema{{Name: "main", Tables: []dump.Table{{
			Name: "t", Columns: []dump.Column{{Name: "unit_price", Type: typ, Nullable: true}},
		}}}},
	}
	for _, tt := range []struct {
		dialect dbmeta.Dialect
		sql     string
	}{
		{dbmeta.DuckDB, "DOUBLE"},
		{dbmeta.MySQL, "double"},
		{dbmeta.SQLServer, "float"},
		{dbmeta.Avatica, "DOUBLE"},
		{dbmeta.ClickHouse, "Float64"},
		{dbmeta.CrateDB, "double precision"},
		{dbmeta.Databend, "DOUBLE"},
		{dbmeta.Exasol, "DOUBLE PRECISION"},
		{dbmeta.Firebird, "DOUBLE PRECISION"},
		{dbmeta.HANA, "DOUBLE"},
		{dbmeta.QuestDB, "double"},
		{dbmeta.Spanner, "FLOAT64"},
		{dbmeta.Vertica, "FLOAT"},
	} {
		if _, err := dump.MakePlan(snap, tt.dialect, dump.Policy{}); !errors.Is(err, dump.ErrNoEquivalent) {
			t.Errorf("%s with no lossy level allowed: got %v, want ErrNoEquivalent", tt.dialect, err)
		}
		plan, err := dump.MakePlan(snap, tt.dialect, dump.Policy{Default: dump.Allow{Lossy: true}})
		if err != nil {
			t.Errorf("%s with the lossy level allowed: expected no error, got: %v", tt.dialect, err)
			continue
		}
		if got := plan.Columns[0]; got.SQL != tt.sql || got.Level != dump.Lossy || got.Note == "" {
			t.Errorf("%s: got %q at %v with note %q, want %q at Lossy with a note", tt.dialect, got.SQL, got.Level, got.Note, tt.sql)
		}
	}
	// Oracle has a NUMBER with no limit, so it is exact there.
	plan, err := dump.MakePlan(snap, dbmeta.Oracle, dump.Policy{})
	if err != nil {
		t.Fatalf("Oracle: expected no error, got: %v", err)
	}
	if got := plan.Columns[0]; got.SQL != "NUMBER" || got.Level != dump.Exact {
		t.Errorf("Oracle: got %q at %v, want NUMBER at Exact", got.SQL, got.Level)
	}
}
