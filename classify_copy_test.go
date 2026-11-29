package dbmeta_test

import (
	"errors"
	"testing"

	"github.com/xo/dbmeta"
	_ "github.com/xo/dbmeta/models/cockroachdb"
	_ "github.com/xo/dbmeta/models/cratedb"
	_ "github.com/xo/dbmeta/models/mysql"
	_ "github.com/xo/dbmeta/models/postgres"
)

// TestCopyFromStdin holds the statements that read their rows from the
// client. They are the cases of usql. See D307.
func TestCopyFromStdin(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		stmt string
		want bool
		err  error
	}{
		{"COPY public.t (a, b) FROM stdin;", true, nil},
		{"copy t from stdin", true, nil},
		{"COPY t FROM STDIN WITH (FORMAT csv, HEADER true);", true, nil},
		{"COPY t FROM STDIN CSV HEADER;", true, nil},
		{"copy t from stdin where a > 1;", true, nil},
		{"/* load */ -- the rows\ncopy t from stdin;", true, nil},
		{`copy "from" from stdin;`, true, nil},
		{"copy t from stdin; -- the rows follow", true, nil},
		{"copy t to stdout;", false, nil},
		{"copy (select * from stdin) to stdout;", false, nil},
		{"copy t from '/tmp/stdin';", false, nil},
		{"copy t from program 'cat stdin';", false, nil},
		{"select 'copy t from stdin';", false, nil},
		{"select 1 -- copy t from stdin\n;", false, nil},
		{"insert into stdin values (1);", false, nil},
		{"select 1;", false, nil},
		{"select 1; copy t from stdin;", true, dbmeta.ErrCopyFromStdinNotAlone},
		{"copy t from stdin; copy u from stdin;", true, dbmeta.ErrCopyFromStdinNotAlone},
	} {
		for _, d := range []dbmeta.Dialect{dbmeta.PostgreSQL, dbmeta.CockroachDB} {
			got, err := d.CopyFromStdin(tt.stmt)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("%s: %q: got %t and %v, want %t and %v", d, tt.stmt, got, err, tt.want, tt.err)
			}
		}
	}
	// a dialect with no COPY FROM STDIN, and one with no model
	for _, d := range []dbmeta.Dialect{dbmeta.MySQL, dbmeta.CrateDB, dbmeta.Dialect("no-such-dialect")} {
		if got, err := d.CopyFromStdin("copy t from stdin;"); got || err != nil {
			t.Errorf("%s: got %t and %v, want false and nil", d, got, err)
		}
	}
}
