package test

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// sameCase is a table of one product that is dumped, dropped and loaded into the same product.
type sameCase struct {
	name    string
	dialect dbmeta.Dialect
	open    func(*testing.T) *sql.DB
	// before and after make and remove what holds the table.
	before, after []string
	create        []string
	insert        []string
	// drop is what a client does before it loads the script.
	drop   []string
	filter dump.Filter
	schema string
	table  string
	// from names the table in a SELECT.
	from string
	rows int
	// types are the texts that the script has to hold.
	types []string
}

func sameCases() []sameCase {
	return []sameCase{
		{
			name: "clickhouse", dialect: dbmeta.ClickHouse, open: openClickHouse,
			before: []string{"DROP DATABASE IF EXISTS dump_same", "CREATE DATABASE dump_same"},
			create: []string{"CREATE TABLE dump_same.t (id Int32, s Nullable(String), n Nullable(Decimal(8, 2)), " +
				"ts Nullable(DateTime64(6)), lc LowCardinality(Nullable(String)), a Array(Nullable(String)), " +
				"tz DateTime('Asia/Tokyo'), nz DateTime64(9, 'America/New_York'), at Array(DateTime('Asia/Tokyo')), " +
				"ad Array(Decimal(38, 10)), af Array(Float64), au Array(UUID), " +
				"m Map(String, Array(Int32)), tu Tuple(a Int32, b Nullable(String))) ENGINE = MergeTree ORDER BY id"},
			insert: []string{"INSERT INTO dump_same.t VALUES (1, 'a', 1.25, '2026-01-02 03:04:05', 'x', ['p\\'q', NULL], " +
				"'2026-01-02 03:04:05', '2026-01-02 03:04:05.123456789', ['2026-01-02 03:04:05'], " +
				"[1234567890123456789012345678.0123456789], [1.5, nan], ['11111111-1111-1111-1111-111111111111'], " +
				"{'a': [1, 2]}, (1, NULL))", "INSERT INTO dump_same.t (id) VALUES (2)"},
			drop:   []string{"DROP DATABASE dump_same"},
			after:  []string{"DROP DATABASE IF EXISTS dump_same"},
			filter: dump.Filter{Schemas: []string{`dump\_same`}}, schema: "dump_same", table: "t", from: "dump_same.t", rows: 2,
			types: []string{`"n" Nullable(Decimal(8, 2))`, `"lc" LowCardinality(Nullable(String))`, `"a" Array(Nullable(String))`},
		},
		{
			name: "cassandra", dialect: dbmeta.Cassandra, open: openCassandra,
			before: []string{"DROP KEYSPACE IF EXISTS dump_same",
				"CREATE KEYSPACE dump_same WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 1}"},
			create: []string{"CREATE TABLE dump_same.t (id int PRIMARY KEY, s text, ts timestamp, l list<int>, u uuid, n decimal, " +
				"su set<uuid>, m map<text, int>, mf map<int, frozen<list<text>>>, lt list<timestamp>, ld list<decimal>, " +
				"lf list<double>, lb list<blob>, dd list<date>, tu tuple<int, text>, f frozen<map<text, frozen<set<int>>>>)"},
			insert: []string{"INSERT INTO dump_same.t (id, s, ts, l, u, n, su, m, mf, lt, ld, lf, lb, dd, tu, f) VALUES " +
				"(1, 'a', '2026-01-02 03:04:05+0000', [1, 2], 11111111-1111-1111-1111-111111111111, 1.25, " +
				"{11111111-1111-1111-1111-111111111111}, {'b': 2, 'a': 1}, {1: ['x''y']}, ['2026-01-02 03:04:05+0000'], " +
				"[1.5], [1.5, NaN], [0x01], ['2026-01-02'], (1, null), {'k': {1, 2}})",
				"INSERT INTO dump_same.t (id) VALUES (2)"},
			drop:   []string{"DROP KEYSPACE dump_same"},
			after:  []string{"DROP KEYSPACE IF EXISTS dump_same"},
			filter: dump.Filter{Schemas: []string{`dump\_same`}}, schema: "dump_same", table: "t", from: "dump_same.t", rows: 2,
			types: []string{`"l" list<int>`, `PRIMARY KEY ("id")`},
		},
		{
			name: "cassandra compound key", dialect: dbmeta.Cassandra, open: openCassandra,
			before: []string{"DROP KEYSPACE IF EXISTS dump_key",
				"CREATE KEYSPACE dump_key WITH replication = {'class': 'SimpleStrategy', 'replication_factor': 1}"},
			// The names of the key are not in the order of the alphabet, which the catalog has.
			create: []string{"CREATE TABLE dump_key.t (z int, b text, y int, a int, \"Odd c\" int, n text, shared text STATIC, " +
				"PRIMARY KEY ((z, b), y, a, \"Odd c\")) WITH CLUSTERING ORDER BY (y ASC, a DESC, \"Odd c\" ASC)"},
			insert: []string{"INSERT INTO dump_key.t (z, b, y, a, \"Odd c\", n, shared) VALUES (1, 'p', 1, 1, 1, 'x', 's')",
				"INSERT INTO dump_key.t (z, b, y, a, \"Odd c\", n) VALUES (1, 'p', 1, 2, 1, 'y')",
				"INSERT INTO dump_key.t (z, b, y, a, \"Odd c\") VALUES (2, 'p', 1, 1, 1)"},
			drop:   []string{"DROP KEYSPACE dump_key"},
			after:  []string{"DROP KEYSPACE IF EXISTS dump_key"},
			filter: dump.Filter{Schemas: []string{`dump\_key`}}, schema: "dump_key", table: "t", from: "dump_key.t", rows: 3,
			types: []string{`PRIMARY KEY (("z", "b"), "y", "a", "Odd c")`, `"shared" text STATIC`,
				`WITH CLUSTERING ORDER BY ("y" ASC, "a" DESC, "Odd c" ASC)`},
		},
		{
			name: "sqlserver xml", dialect: dbmeta.SQLServer, open: func(t *testing.T) *sql.DB { return openSQLServerNamed(t, "dump_xml") },
			create: []string{"CREATE SCHEMA app",
				`CREATE XML SCHEMA COLLECTION app.doc AS '<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema"><xsd:element name="a" type="xsd:string"/></xsd:schema>'`,
				"CREATE TABLE app.t (id int NOT NULL PRIMARY KEY, x xml(app.doc), d xml(DOCUMENT app.doc), p xml)"},
			insert: []string{"INSERT INTO app.t VALUES (1, '<a>1</a><a>2</a>', '<a>3</a>', '<b/>')", "INSERT INTO app.t (id) VALUES (2)"},
			drop:   []string{"DROP TABLE app.t", "DROP XML SCHEMA COLLECTION app.doc", "DROP SCHEMA app"},
			filter: dump.Filter{Schemas: []string{"app"}}, schema: "app", table: "t", from: "app.t", rows: 2,
			types: []string{"[x] xml([app].[doc])", "[d] xml(DOCUMENT [app].[doc])", "[p] xml"},
		},
		{
			name: "cockroachdb", dialect: dbmeta.CockroachDB, open: openCockroachDB,
			before: []string{"DROP TABLE IF EXISTS public.dump_same"},
			create: []string{"CREATE TABLE public.dump_same (id int PRIMARY KEY, s text, n decimal(8, 2), ts timestamp)"},
			insert: []string{"INSERT INTO public.dump_same VALUES (1, 'a', 1.25, '2026-01-02 03:04:05')", "INSERT INTO public.dump_same (id) VALUES (2)"},
			drop:   []string{"DROP TABLE public.dump_same"},
			after:  []string{"DROP TABLE IF EXISTS public.dump_same"},
			// The schemas are not named, so the dump is of the whole database.
			filter: dump.Filter{Tables: []string{`dump\_same`}}, schema: "public", table: "dump_same", from: "public.dump_same", rows: 2,
			types: []string{`"n" numeric(8,2)`},
		},
		{
			name: "questdb", dialect: dbmeta.QuestDB, open: openQuestDB,
			before: []string{"DROP TABLE IF EXISTS dump_same"},
			create: []string{"CREATE TABLE dump_same (id int, s varchar, n decimal(8, 2), ts timestamp, d double, st string, " +
				"sy symbol, u uuid, ip ipv4, dt date, tn timestamp_ns, l long, c char, g geohash(5c), lg long256, a double[])"},
			insert: []string{"INSERT INTO dump_same VALUES (1, 'a', 1.25m, '2026-01-02T03:04:05.000001Z', 2.5, 'b', 'c', " +
				"'11111111-1111-1111-1111-111111111111', '10.0.0.1', '2026-01-02T03:04:05.006Z', '2026-01-02T03:04:05.000000007Z', 9, 'z', 'u33dc', '0x1f', ARRAY[1.5, 2.0])",
				"INSERT INTO dump_same (id) VALUES (2)"},
			drop:   []string{"DROP TABLE dump_same"},
			after:  []string{"DROP TABLE IF EXISTS dump_same"},
			filter: dump.Filter{Tables: []string{`dump\_same`}}, schema: "public", table: "dump_same", from: "dump_same", rows: 2,
			types: []string{`"s" VARCHAR`, `"n" DECIMAL(8,2)`, `"ts" TIMESTAMP`, `"d" DOUBLE`, `"sy" SYMBOL`, `"g" GEOHASH(5c)`},
		},
	}
}

// TestADumpLoadsIntoTheSameProduct dumps a table with a NULL in each column that can hold one,
// drops the table, loads the script and the rows as literals, and requires the same rows. It
// reads the rows with the statement that the loader writes, as a client does. The type of
// a column is the text of the catalog here, which a dump to another product never writes.
// See D338.
func TestADumpLoadsIntoTheSameProduct(t *testing.T) {
	for _, tt := range sameCases() {
		t.Run(tt.name, func(t *testing.T) {
			db := tt.open(t)
			for _, s := range tt.before {
				mustExec(t, db, s)
			}
			t.Cleanup(func() {
				for _, s := range tt.after {
					// The context of the test has ended here.
					if _, err := db.ExecContext(context.Background(), s); err != nil {
						t.Errorf("%s: %v", s, err)
					}
				}
			})
			for _, s := range slices.Concat(tt.create, tt.insert) {
				mustExec(t, db, s)
			}
			settleSame(t, db, tt)
			snap, err := dump.Read(t.Context(), metaFor(t, tt.dialect, db), db, tt.filter)
			if err != nil {
				t.Fatalf("reading: %v", err)
			}
			for _, s := range snap.Schemas {
				if s.Name == "crdb_internal" {
					t.Errorf("the snapshot holds the schema that the product keeps for itself")
				}
			}
			l, err := dump.NewLoader(snap, tt.schema, tt.table, tt.dialect, dump.Policy{})
			if err != nil {
				t.Fatalf("preparing the loader: %v", err)
			}
			cells := readCells(t, db, l.SelectAll())
			if len(cells) != tt.rows {
				t.Fatalf("%s gives %d rows, and want %d", l.SelectAll(), len(cells), tt.rows)
			}
			want := cellText(cells)
			var script strings.Builder
			var stmts []string
			for st, err := range dump.Script(snap, tt.dialect, dump.Policy{}) {
				if err != nil {
					t.Fatalf("writing the script: %v", err)
				}
				if st.SQL != "" {
					stmts = append(stmts, st.SQL)
					script.WriteString(st.SQL + ";\n")
				}
			}
			for _, text := range tt.types {
				if !strings.Contains(script.String(), text) {
					t.Errorf("the script has no %s:\n%s", text, script.String())
				}
			}
			for _, s := range slices.Concat(tt.drop, stmts) {
				mustExec(t, db, s)
			}
			for batch := range slices.Chunk(cells, l.BatchSize()) {
				s, err := l.Insert(batch)
				if err != nil {
					t.Fatalf("writing the INSERT: %v", err)
				}
				mustExec(t, db, s)
			}
			settleSame(t, db, tt)
			copied, err := dump.Read(t.Context(), metaFor(t, tt.dialect, db), db, tt.filter)
			if err != nil {
				t.Fatalf("reading the copy: %v", err)
			}
			if got, want := snapshotText(t, copied), snapshotText(t, snap); got != want {
				t.Errorf("the copy differs from the source:\n%s", lineDiff(want, got))
			}
			// QuestDB keeps the plan of a statement by its text, so the second read differs.
			if got := cellText(readCells(t, db, fresh(l.SelectAll()))); got != want {
				t.Errorf("the rows differ.\nsource:\n%s\ncopy:\n%s", want, got)
			}
		})
	}
}

// snapshotText is the snapshot as JSON.
func snapshotText(t *testing.T, snap *dump.Snapshot) string {
	t.Helper()
	b, err := snap.JSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// settleSame waits until a table of QuestDB shows every row.
func settleSame(t *testing.T, db *sql.DB, tt sameCase) {
	t.Helper()
	if tt.dialect != dbmeta.QuestDB {
		return
	}
	for range 300 {
		if len(readCells(t, db, fresh("SELECT ")+"id FROM "+tt.from)) == tt.rows {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s never showed %d rows", tt.name, tt.rows)
}

// cellText writes the rows as one string, in the order that they came.
func cellText(rows [][]any) string {
	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = fmt.Sprintf("%v", row)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}
