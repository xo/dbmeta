package clickhouse

import (
	"testing"
	"time"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// TestAColumnIsNullableOnce holds that the text of a type from the catalog keeps its own
// Nullable, and that the type of another product gets one.
func TestAColumnIsNullableOnce(t *testing.T) {
	t.Parallel()
	for typ, want := range map[string]string{
		"String":                           `"n" Nullable(String)`,
		"Nullable(Decimal(8, 2))":          `"n" Nullable(Decimal(8, 2))`,
		"LowCardinality(Nullable(String))": `"n" LowCardinality(Nullable(String))`,
		"Array(String)":                    `"n" Array(String)`,
	} {
		if got := column(dump.Column{Name: "n", Nullable: true}, typ, quoteIdentifier, literal); got != want {
			t.Errorf("column(%s) is %s, and want %s", typ, got, want)
		}
	}
}

func TestANestedValueOfClickHouseIsALiteral(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tt := range []struct {
		typ  string
		v    any
		want string
	}{
		{"Array(Nullable(String))", []any{"a'b", nil}, `['a\'b', NULL]`},
		{"Map(String, Array(Int32))", map[string]any{"b": []any{int64(2)}, "a": []any{}}, "{'a': [], 'b': [2]}"},
		{"Tuple(a Int32, b Enum8('x, y' = 1))", []any{int64(1), "x, y"}, "tuple(1, 'x, y')"},
		{"DateTime('Asia/Tokyo')", at, "fromUnixTimestamp64Micro(1767323045000000)"},
		{"DateTime64(9, 'Asia/Tokyo')", at.Add(1), "fromUnixTimestamp64Nano(1767323045000000001)"},
		{"DateTime64(6, 'UTC')", at, "'2026-01-02 03:04:05'"},
	} {
		typ, err := dump.ParseType(dbmeta.ClickHouse, tt.typ)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := dump.Literal(dbmeta.ClickHouse, typ, tt.v); err != nil || got != tt.want {
			t.Errorf("the literal of %s is %s, %v, and want %s", tt.typ, got, err, tt.want)
		}
	}
}
