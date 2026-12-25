package cosmos

import (
	"testing"

	"github.com/xo/dbmeta"
)

// TestDocumentColumn checks the column that each shape of a row makes. The rows
// have the types that the driver gives, and a hosted container cannot hold every
// one of them at the version of the API that the fixture names.
func TestDocumentColumn(t *testing.T) {
	t.Parallel()
	id := dbmeta.Column{Name: "id", Ordinal: 1, DataType: "string", PrimaryKey: true}
	key := func(name string, ordinal int) dbmeta.Column {
		return dbmeta.Column{Name: name, Ordinal: ordinal, Nullable: true, PrimaryKey: true}
	}
	for _, tt := range []struct {
		name string
		path string
		isID bool
		pos  any
		want dbmeta.Column
	}{
		{"the id", "/id", true, nil, id},
		{"the id as the partition key", "/id", true, int64(0), id},
		{"the id as the second path of the key", "/id", true, int64(1), id},
		{"one path", "/author_id", false, int64(0), key("author_id", 2)},
		{"the second path", "/user", false, int64(1), key("user", 3)},
		{"a nested path", "/address/city", false, int64(0), key("/address/city", 2)},
		{"a quoted path", `/"first name"`, false, int64(0), key(`/"first name"`, 2)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.want.Schema, tt.want.Table = "d", "c"
			got := documentColumn(row{
				"database": "d", "container": "c", "path": tt.path,
				"document_id": tt.isID, "partition_key_position": tt.pos,
			})
			if got != tt.want {
				t.Errorf("expected %+v, got %+v", tt.want, got)
			}
		})
	}
}
