package test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// chinookServer is one server that holds the chinook fixture of D316, and how
// to open it and read it.
type chinookServer struct {
	dialect dbmeta.Dialect
	// open opens the database that dbrun fixture chinook made, or skips.
	open func(t *testing.T) *sql.DB
	// schema is the schema that holds the tables. It is empty for a product
	// that has none.
	schema string
	// quote writes an identifier the way the server wants it.
	quote func(string) string
	// from is what goes between FROM and the quoted name of a table, such as
	// the schema.
	from string
}

func quoteDouble(s string) string { return `"` + s + `"` }

// chinookRows is the number of rows that each table holds, by the name of the
// table without its case or its underscores.
var chinookRows = map[string]int{
	"album":         347,
	"artist":        275,
	"customer":      59,
	"employee":      8,
	"genre":         25,
	"invoice":       412,
	"invoiceline":   2240,
	"mediatype":     5,
	"playlist":      18,
	"playlisttrack": 8715,
	"track":         3503,
}

// chinookForeignKeys is the number of foreign keys in the fixture.
const chinookForeignKeys = 11

// chinookServers lists every product that has the fixture.
func chinookServers() map[string]chinookServer {
	return map[string]chinookServer{
		"postgres": {
			dialect: dbmeta.PostgreSQL,
			open:    func(t *testing.T) *sql.DB { return openPostgresDatabase(t, "chinook", false) },
			schema:  "public",
			quote:   quoteDouble,
			from:    `"public".`,
		},
		"sqlserver": {
			dialect: dbmeta.SQLServer,
			open: func(t *testing.T) *sql.DB {
				openSQLServer(t)
				return openSQLServerAt(t, "chinook")
			},
			schema: "dbo",
			quote:  func(s string) string { return "[" + s + "]" },
			from:   "[dbo].",
		},
		"mysql": {
			dialect: dbmeta.MySQL,
			open:    func(t *testing.T) *sql.DB { return openMySQLAt(t, "chinook") },
			schema:  "chinook",
			quote:   func(s string) string { return "`" + s + "`" },
			from:    "`chinook`.",
		},
		"oracle": {
			dialect: dbmeta.Oracle,
			open:    openOracle,
			schema:  "CHINOOK",
			quote:   quoteDouble,
			from:    `"CHINOOK".`,
		},
		"firebird": {
			dialect: dbmeta.Firebird,
			open:    openFirebird,
			quote:   quoteDouble,
		},
		"hana": {
			dialect: dbmeta.HANA,
			open:    openHANA,
			schema:  "CHINOOK",
			quote:   quoteDouble,
			from:    `"CHINOOK".`,
		},
		"sqlite3": {
			dialect: dbmeta.SQLite3,
			open:    func(t *testing.T) *sql.DB { return openEmbeddedFixture(t, sqliteDrivers[0], "chinook.db") },
			schema:  "main",
			quote:   quoteDouble,
		},
		"duckdb": {
			dialect: dbmeta.DuckDB,
			open:    func(t *testing.T) *sql.DB { return openEmbeddedFixture(t, "duckdb", "chinook.duckdb") },
			schema:  "main",
			quote:   quoteDouble,
		},
	}
}

// chinookKey writes a name the same way on every server, because the product
// decides the case of a name and the underscores of the PostgreSQL script.
func chinookKey(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "_", ""))
}

// TestChinookFixture reads the chinook fixture with dbmeta on every server that
// has it, and checks the tables, the rows in each, the foreign keys and the
// columns of one table. Run dbrun fixture chinook for the product first. A
// server that does not hold the fixture skips the test.
func TestChinookFixture(t *testing.T) {
	for name, srv := range chinookServers() {
		t.Run(name, func(t *testing.T) {
			db := srv.open(t)
			ctx := t.Context()
			versions, err := srv.dialect.Version(ctx, db)
			if err != nil {
				// CI builds no chinook fixture, so the database is not there.
				t.Skipf("no chinook fixture, run dbrun fixture chinook: %v", err)
			}
			m, err := dbmeta.New(srv.dialect, versions)
			if err != nil {
				t.Fatalf("building the metadata: %v", err)
			}
			args := dbmeta.Args{Schema: srv.schema}.Map()
			tables := make(map[string]string)
			for v, err := range dbmeta.Tables.All(ctx, m, db, args) {
				if err != nil {
					t.Skipf("no chinook fixture, run dbrun fixture chinook: %v", err)
				}
				if _, ok := chinookRows[chinookKey(v.Name)]; ok {
					tables[chinookKey(v.Name)] = v.Name
				}
			}
			if len(tables) == 0 {
				t.Skip("no chinook fixture, run dbrun fixture chinook")
			}
			for key, want := range chinookRows {
				actual, ok := tables[key]
				if !ok {
					t.Errorf("expected the table %s, and dbmeta did not list it", key)
					continue
				}
				var got int
				query := "SELECT COUNT(*) FROM " + srv.from + srv.quote(actual)
				if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil {
					t.Errorf("counting %s: %v", actual, err)
					continue
				}
				if got != want {
					t.Errorf("%s has %d rows, and upstream has %d", actual, got, want)
				}
			}
			var foreign int
			for c, err := range dbmeta.Constraints.All(ctx, m, db, dbmeta.Args{Schema: srv.schema}.Map()) {
				if err != nil {
					t.Fatalf("reading the constraints: %v", err)
				}
				if _, ok := chinookRows[chinookKey(c.Table)]; !ok {
					continue
				}
				if ty := strings.ToLower(c.Type); strings.HasPrefix(ty, "foreign") || ty == "f" {
					foreign++
				}
			}
			if foreign != chinookForeignKeys {
				t.Errorf("dbmeta lists %d foreign keys, and upstream has %d", foreign, chinookForeignKeys)
			}
			cargs := dbmeta.Args{Schema: srv.schema, Parent: tables["track"]}.Map()
			var columns []string
			for c, err := range dbmeta.Columns.All(ctx, m, db, cargs) {
				if err != nil {
					t.Fatalf("reading the columns of track: %v", err)
				}
				columns = append(columns, chinookKey(c.Name))
			}
			want := "trackid name albumid mediatypeid genreid composer milliseconds bytes unitprice"
			if got := strings.Join(columns, " "); got != want {
				t.Errorf("track has the columns %q, and upstream has %q", got, want)
			}
		})
	}
}
