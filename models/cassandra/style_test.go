package cassandra

import (
	"strings"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

func TestACollectionOfCassandraIsALiteral(t *testing.T) {
	t.Parallel()
	const id = "11111111-1111-1111-1111-111111111111"
	for _, tt := range []struct {
		typ  string
		v    any
		want string
	}{
		{"uuid", id, id},
		{"list<int>", []any{int64(1), int64(2)}, "[1, 2]"},
		{"set<uuid>", []any{id}, "{" + id + "}"},
		{"map<int, frozen<list<text>>>", map[int][]string{2: {"b"}, 1: {"a'c"}}, "{1: ['a''c'], 2: ['b']}"},
		{"frozen<tuple<int, map<text, int>>>", []any{int64(1), nil}, "(1, NULL)"},
	} {
		typ, err := dump.ParseType(dbmeta.Cassandra, tt.typ)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := dump.Literal(dbmeta.Cassandra, typ, tt.v); err != nil || got != tt.want {
			t.Errorf("the literal of %s is %s, %v, and want %s", tt.typ, got, err, tt.want)
		}
	}
}

// TestAReadOfCassandraHasNoOrder holds that the statement that reads a table has no ORDER BY,
// which CQL refuses for a whole table.
func TestAReadOfCassandraHasNoOrder(t *testing.T) {
	t.Parallel()
	typ, err := dump.ParseType(dbmeta.Cassandra, "int")
	if err != nil {
		t.Fatal(err)
	}
	snap := &dump.Snapshot{Version: dump.SnapshotVersion, Dialect: string(dbmeta.Cassandra), Schemas: []dump.Schema{{Name: "k",
		Tables: []dump.Table{{Name: "t", Columns: []dump.Column{{Name: "id", Type: typ}},
			Constraints: []dump.Constraint{{Kind: "primary key", Columns: []string{"id"}}}}}}}}
	l, err := dump.NewLoader(snap, "k", "t", dbmeta.Cassandra, dump.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if got := l.SelectAll(); strings.Contains(got, "ORDER BY") || l.Ordered() {
		t.Errorf("the read is %s and Ordered is %v", got, l.Ordered())
	}
}
