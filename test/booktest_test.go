package test

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// booktestServer is one server that holds the booktest fixture of D317, and
// how to open it and what it must answer.
type booktestServer struct {
	dialect dbmeta.Dialect
	// open opens the database that dbrun fixture booktest made, or skips.
	open func(t *testing.T) *sql.DB
	// schema is the schema that holds the tables.
	schema string
	// generated says whether a column is a generated key. Each product has its
	// own answer: an identity, a serial column that owns a sequence, or a
	// default that reads the next value of a sequence.
	generated func(c dbmeta.Column) bool
	// foreignKey is the name of the foreign key that the dbtpl file gives, and
	// empty where the file names none.
	foreignKey string
	// routine is the name of the routine, and empty where the product has none.
	routine string
	// tableFunction is the name of a function that returns rows, and empty
	// where the file has none.
	tableFunction string
	// tableParams is what the parameters of tableFunction must read, each as
	// name and mode, and empty where the test does not check them.
	tableParams []string
	// shared says that the database holds other things too, so the test reads
	// only the tables of the fixture. Firebird has no schema (D324).
	shared bool
}

// identityKind is a generated key that [dbmeta.Column.Identity] reports.
func identityKind(c dbmeta.Column) bool { return c.Identity.Valid && c.Identity.V != "" }

// booktestServers lists every product that has the fixture.
func booktestServers() map[string]booktestServer {
	return map[string]booktestServer{
		"postgres": {
			dialect: dbmeta.PostgreSQL,
			open:    func(t *testing.T) *sql.DB { return openPostgresDatabase(t, "booktest", false) },
			schema:  "public",
			// A serial column owns its sequence. See D314.
			generated:  func(c dbmeta.Column) bool { return c.OwnedSequence.Valid },
			foreignKey: "books_author_id_fkey",
			routine:    "say_hello",
		},
		"sqlserver": {
			dialect: dbmeta.SQLServer,
			open: func(t *testing.T) *sql.DB {
				openSQLServer(t)
				return openSQLServerAt(t, "booktest")
			},
			schema:     "dbo",
			generated:  identityKind,
			foreignKey: "books_author_id_fkey",
			routine:    "say_hello",
			// An inline table function, which dbtpl reads with SELECT * FROM f(1). See D323.
			tableFunction: "books_by_author",
			tableParams:   []string{"@author_id in", "book_id table", "title table"},
		},
		"mysql": {
			dialect:    dbmeta.MySQL,
			open:       func(t *testing.T) *sql.DB { return openMySQLAt(t, "booktest") },
			schema:     "booktest",
			generated:  identityKind,
			foreignKey: "books_author_id_fkey",
			routine:    "say_hello",
		},
		"oracle": {
			dialect:    dbmeta.Oracle,
			open:       openOracle,
			schema:     "BOOKTEST",
			generated:  identityKind,
			foreignKey: "books_author_id_fkey",
			routine:    "say_hello",
			// A pipelined function, which dbtpl reads with SELECT * FROM TABLE(f(1)).
			tableFunction: "books_by_author",
		},
		"firebird": {
			dialect:    dbmeta.Firebird,
			open:       openFirebird,
			generated:  identityKind,
			foreignKey: "books_author_id_fkey",
			routine:    "say_hello",
			shared:     true,
		},
		"hana": {
			dialect:    dbmeta.HANA,
			open:       openHANA,
			schema:     "BOOKTEST",
			generated:  identityKind,
			foreignKey: "books_author_id_fkey",
			routine:    "say_hello",
		},
		"sqlite3": {
			dialect: dbmeta.SQLite3,
			open:    func(t *testing.T) *sql.DB { return openEmbeddedFixture(t, sqliteDrivers[0], "booktest.db") },
			schema:  "main",
			// The only rowid alias, which is what a lone INTEGER primary key is. See D315.
			generated: identityKind,
		},
		"duckdb": {
			dialect: dbmeta.DuckDB,
			open:    func(t *testing.T) *sql.DB { return openEmbeddedFixture(t, "duckdb", "booktest.duckdb") },
			schema:  "main",
			// DuckDB has no identity, so the default reads a sequence.
			generated: func(c dbmeta.Column) bool { return strings.Contains(c.Default.V, "nextval(") },
			routine:   "say_hello",
		},
	}
}

// TestBooktestFixture reads the booktest fixture with dbmeta on every server
// that has it, and checks the tables, the generated keys, the defaults, the
// indexes, the foreign key and the routine. Run dbrun fixture booktest for the
// product first. A server that does not hold the fixture skips the test.
func TestBooktestFixture(t *testing.T) {
	for name, srv := range booktestServers() {
		t.Run(name, func(t *testing.T) {
			db := srv.open(t)
			ctx := t.Context()
			versions, err := srv.dialect.Version(ctx, db)
			if err != nil {
				// CI builds no booktest fixture, so the database is not there.
				t.Skipf("no booktest fixture, run dbrun fixture booktest: %v", err)
			}
			m, err := dbmeta.New(srv.dialect, versions)
			if err != nil {
				t.Fatalf("building the metadata: %v", err)
			}
			tables := make(map[string]string)
			for v, err := range dbmeta.Tables.All(ctx, m, db, dbmeta.Args{Schema: srv.schema}.Map()) {
				if err != nil {
					t.Skipf("no booktest fixture, run dbrun fixture booktest: %v", err)
				}
				name := strings.ToLower(v.Name)
				if srv.shared && name != "authors" && name != "books" {
					continue
				}
				// SAP HANA says row table or column table.
				if strings.HasSuffix(v.Type, "table") {
					tables[name] = v.Name
				}
			}
			if len(tables) == 0 {
				t.Skip("no booktest fixture, run dbrun fixture booktest")
			}
			if len(tables) != 2 || tables["authors"] == "" || tables["books"] == "" {
				t.Fatalf("expected the tables authors and books and nothing else, got %v", tables)
			}
			for _, table := range []string{"authors", "books"} {
				var rows int
				if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+booktestFrom(srv, tables[table])).Scan(&rows); err != nil {
					t.Fatalf("counting %s: %v", table, err)
				}
				if rows != 0 {
					t.Errorf("%s has %d rows, and the fixture holds none", table, rows)
				}
			}

			columns := make(map[string]dbmeta.Column)
			for table, actual := range tables {
				args := dbmeta.Args{Schema: srv.schema, Parent: actual}.Map()
				for c, err := range dbmeta.Columns.All(ctx, m, db, args) {
					if err != nil {
						t.Fatalf("reading the columns of %s: %v", table, err)
					}
					columns[table+"."+strings.ToLower(c.Name)] = c
				}
			}
			for _, key := range []string{"authors.author_id", "books.book_id"} {
				c, ok := columns[key]
				switch {
				case !ok:
					t.Errorf("dbmeta does not list the column %s", key)
				case !srv.generated(c):
					t.Errorf("%s is not a generated key: identity %v, owned sequence %v, default %v", key, c.Identity, c.OwnedSequence, c.Default)
				case !c.PrimaryKey:
					t.Errorf("%s is not part of the primary key", key)
				}
			}
			for _, key := range []string{"authors.name", "books.isbn", "books.title", "books.year", "books.available", "books.description", "books.tags", "books.author_id"} {
				c, ok := columns[key]
				switch {
				case !ok:
					t.Errorf("dbmeta does not list the column %s", key)
				case c.Nullable && key == "books.description" && srv.dialect == dbmeta.Oracle:
					// The source of dbtpl declares an NCLOB with no NOT NULL here, and
					// the file keeps it.
				case c.Nullable:
					t.Errorf("%s is nullable, and the fixture says NOT NULL", key)
				}
			}
			// author_id has no default, and the others have one.
			if c := columns["books.author_id"]; c.Default.Valid {
				t.Errorf("books.author_id has the default %q, and the fixture has none", c.Default.V)
			}
			for key, want := range map[string]string{"books.year": "2000", "books.available": "", "authors.name": "''", "books.title": "''", "books.isbn": "''"} {
				c := columns[key]
				// MySQL and SAP HANA give the text of a string default with no quotes
				// (D276).
				unquoted := want == "''" && (c.DefaultIsLiteral.V || srv.dialect == dbmeta.HANA)
				switch {
				case !c.Default.Valid:
					t.Errorf("%s has no default", key)
				case unquoted:
					if c.Default.V != "" {
						t.Errorf("%s has the default %q, and the fixture sets an empty string", key, c.Default.V)
					}
				case !strings.Contains(c.Default.V, want):
					t.Errorf("%s has the default %q, and the fixture sets %q", key, c.Default.V, want)
				}
			}

			indexes := make(map[string]dbmeta.Index)
			for table, actual := range tables {
				args := dbmeta.Args{Schema: srv.schema, Parent: actual}.Map()
				for i, err := range dbmeta.Indexes.All(ctx, m, db, args) {
					if err != nil {
						t.Fatalf("reading the indexes of %s: %v", table, err)
					}
					indexes[strings.ToLower(i.Name)] = i
				}
			}
			for name, table := range map[string]string{"authors_name_idx": "authors", "books_title_idx": "books"} {
				i, ok := indexes[name]
				switch {
				case !ok:
					t.Errorf("dbmeta does not list the index %s", name)
				case i.Unique || i.Primary:
					t.Errorf("%s is unique or primary, and the fixture makes it plain", name)
				case !strings.EqualFold(i.Table, table):
					t.Errorf("%s is on %s, and the fixture puts it on %s", name, i.Table, table)
				}
			}
			var unique bool
			for _, i := range indexes {
				if strings.EqualFold(i.Table, "books") && i.Unique && !i.Primary {
					unique = true
				}
			}
			if !unique {
				t.Error("dbmeta lists no unique index on books, and the fixture makes one for isbn")
			}

			var foreign int
			names := make(map[string]bool)
			for c, err := range dbmeta.Constraints.All(ctx, m, db, dbmeta.Args{Schema: srv.schema}.Map()) {
				if err != nil {
					t.Fatalf("reading the constraints: %v", err)
				}
				if srv.shared && !strings.EqualFold(c.Table, "authors") && !strings.EqualFold(c.Table, "books") {
					continue
				}
				names[strings.ToLower(c.Name)] = true
				if strings.HasPrefix(strings.ToLower(c.Type), "foreign") {
					foreign++
					if !strings.EqualFold(c.Table, "books") {
						t.Errorf("the foreign key %s is on %s, and the fixture puts it on books", c.Name, c.Table)
					}
				}
			}
			if foreign != 1 {
				t.Errorf("dbmeta lists %d foreign keys, and the fixture makes one", foreign)
			}
			if srv.foreignKey != "" && !names[srv.foreignKey] {
				t.Errorf("dbmeta does not list the foreign key %s", srv.foreignKey)
			}
			if srv.foreignKey != "" {
				for _, want := range []string{"authors_pkey", "books_pkey"} {
					// MySQL and MariaDB name every primary key PRIMARY.
					if srv.dialect != dbmeta.MySQL && !names[want] {
						t.Errorf("dbmeta does not list the constraint %s", want)
					}
				}
			}

			var found bool
			var tableFunction dbmeta.Function
			for f, err := range dbmeta.Functions.All(ctx, m, db, dbmeta.Args{Schema: srv.schema}.Map()) {
				if err != nil {
					t.Fatalf("reading the routines: %v", err)
				}
				if srv.routine != "" && strings.EqualFold(f.Name, srv.routine) {
					found = true
				}
				if srv.tableFunction != "" && strings.EqualFold(f.Name, srv.tableFunction) {
					tableFunction = f
				}
			}
			if srv.routine != "" && !found {
				t.Errorf("dbmeta does not list the routine %s", srv.routine)
			}
			if srv.tableFunction != "" && tableFunction.Name == "" {
				t.Errorf("dbmeta does not list the table function %s", srv.tableFunction)
			}
			if len(srv.tableParams) > 0 && tableFunction.Name != "" {
				if tableFunction.Kind != "func" {
					t.Errorf("%s has the kind %q, and a table function is a func", srv.tableFunction, tableFunction.Kind)
				}
				var params []string
				args := dbmeta.Args{Schema: srv.schema, Parent: tableFunction.Name}.Map()
				for p, err := range dbmeta.RoutineParameters.All(ctx, m, db, args) {
					if err != nil {
						t.Fatalf("reading the parameters of %s: %v", srv.tableFunction, err)
					}
					if p.RoutineID.V == tableFunction.ID.V {
						params = append(params, p.Name.V+" "+p.Mode)
					}
				}
				if !slices.Equal(params, srv.tableParams) {
					t.Errorf("%s has the parameters %v, and the fixture gives it %v", srv.tableFunction, params, srv.tableParams)
				}
			}
		})
	}
}

// booktestFrom writes the table name for a FROM clause, qualified by the
// schema where the product has one.
func booktestFrom(srv booktestServer, table string) string {
	switch srv.dialect {
	case dbmeta.MySQL:
		return "`" + table + "`"
	case dbmeta.SQLServer:
		return "[" + srv.schema + "].[" + table + "]"
	case dbmeta.SQLite3, dbmeta.DuckDB:
		return `"` + table + `"`
	}
	if srv.schema == "" {
		return `"` + table + `"`
	}
	return `"` + srv.schema + `"."` + table + `"`
}
