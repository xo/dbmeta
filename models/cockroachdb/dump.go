package cockroachdb

import (
	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// The dump of CockroachDB. It reads and writes the SQL of PostgreSQL, so the type
// functions and the style are the ones of the postgres model, which registers
// first. See D280. The queries of the model list crdb_internal, as psql does (D128), and
// a dump leaves it out (D338).
func init() {
	dump.RegisterLike(dbmeta.CockroachDB, dbmeta.PostgreSQL, nil, func(s *dump.Style) {
		s.SystemSchemas = []string{"crdb_internal"}
	})
}
