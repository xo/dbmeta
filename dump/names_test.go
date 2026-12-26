package dump_test

import (
	"strings"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// TestASecondIndexOfTheSameNameGetsANewOne checks the names of two unique keys and two
// indexes that MySQL holds in one schema, for three targets.
func TestASecondIndexOfTheSameNameGetsANewOne(t *testing.T) {
	t.Parallel()
	typ, err := dump.ParseType(dbmeta.MySQL, "int")
	if err != nil {
		t.Fatal(err)
	}
	table := func(name string) dump.Table {
		return dump.Table{
			Name: name, Columns: []dump.Column{{Name: "id", Type: typ}, {Name: "ref", Type: typ}},
			Constraints: []dump.Constraint{{Name: "code", Kind: "unique", Columns: []string{"id"}}},
			Indexes: []dump.Index{
				{Name: "code", Unique: true, Columns: []dump.IndexColumn{{Name: "id"}}},
				{Name: "Ref", Columns: []dump.IndexColumn{{Name: "ref"}}},
			},
		}
	}
	snap := &dump.Snapshot{Dialect: string(dbmeta.MySQL), Schemas: []dump.Schema{{Name: "shop", Tables: []dump.Table{table("a"), table("b")}}}}
	for _, tt := range []struct {
		target   dbmeta.Dialect
		has, not []string
	}{
		{dbmeta.PostgreSQL, []string{`CONSTRAINT "code" UNIQUE`, `CONSTRAINT "b_code" UNIQUE`, `INDEX "Ref" ON`, `INDEX "b_Ref" ON`}, nil},
		{dbmeta.SQLServer, []string{"CONSTRAINT [b_code] UNIQUE", "INDEX [Ref] ON"}, []string{"b_Ref"}},
		{dbmeta.MySQL, nil, []string{"b_code", "b_Ref"}},
	} {
		var script, notes strings.Builder
		for st, err := range dump.Script(snap, tt.target, dump.Policy{}) {
			if err != nil {
				t.Fatalf("%s: %v", tt.target, err)
			}
			script.WriteString(st.SQL + ";\n")
			notes.WriteString(st.Note + "\n")
		}
		for _, text := range tt.has {
			if !strings.Contains(script.String(), text) {
				t.Errorf("the script for %s has no %s:\n%s", tt.target, text, script.String())
			}
		}
		for _, text := range tt.not {
			if strings.Contains(script.String(), text) {
				t.Errorf("the script for %s holds %s:\n%s", tt.target, text, script.String())
			}
		}
		if tt.target == dbmeta.PostgreSQL && !strings.Contains(notes.String(), "this index is b_Ref") {
			t.Errorf("no note names the new index:\n%s", notes.String())
		}
	}
}
