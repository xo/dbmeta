package test

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/dump"
)

// selectedCase is a schema with objects that the selected tables use, and objects that they
// do not.
type selectedCase struct {
	name    string
	dialect dbmeta.Dialect
	open    func(*testing.T) *sql.DB
	create  []string
	// drop removes the objects, and a statement for one that is not there can fail.
	drop []string
	// schemas narrows the read, which Oracle needs to be quick, and tables are the patterns.
	schemas, tables []string
	// want is what the snapshot holds, and it holds nothing else.
	want []string
}

var selectedCases = []selectedCase{
	{
		name: "postgres", dialect: dbmeta.PostgreSQL, open: open,
		tables: []string{`dump\_sel.item`, `dump\_sel.cheap`},
		create: []string{
			"CREATE SCHEMA dump_sel", "CREATE SCHEMA dump_sel2", "CREATE SCHEMA dump_sel3",
			"CREATE ROLE dump_sel_role",
			"CREATE TYPE dump_sel2.mood AS ENUM ('sad', 'ok')",
			"CREATE TYPE dump_sel.colour AS ENUM ('red')",
			`CREATE TYPE dump_sel."my type" AS ENUM ('a')`,
			"CREATE DOMAIN dump_sel.positive AS integer CHECK (VALUE > 0)",
			"CREATE DOMAIN dump_sel.small AS dump_sel.positive CHECK (VALUE < 100)",
			"CREATE DOMAIN dump_sel.word AS text",
			"CREATE TYPE dump_sel.place AS (street text, level dump_sel.small)",
			"CREATE TYPE dump_sel.pair AS (a int, b int)",
			"CREATE TYPE dump_sel.span AS RANGE (subtype = integer)",
			"CREATE TYPE dump_sel.gap AS RANGE (subtype = integer)",
			"CREATE SEQUENCE dump_sel.counter", "CREATE SEQUENCE dump_sel.spare",
			"CREATE FUNCTION dump_sel.twice(n int) RETURNS int LANGUAGE sql IMMUTABLE AS 'SELECT n * 2'",
			"CREATE FUNCTION dump_sel.valid(n int) RETURNS boolean LANGUAGE sql IMMUTABLE AS 'SELECT dump_sel.twice(n) > 0'",
			"CREATE FUNCTION dump_sel.unused() RETURNS int LANGUAGE sql AS 'SELECT 1'",
			"GRANT USAGE ON SCHEMA dump_sel TO dump_sel_role",
			"GRANT EXECUTE ON FUNCTION dump_sel.unused() TO dump_sel_role",
			"CREATE FUNCTION dump_sel.touch() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$",
			"CREATE TABLE dump_sel.other (id serial PRIMARY KEY, colour dump_sel.colour, w dump_sel.word)",
			"CREATE TABLE dump_sel3.far (id serial PRIMARY KEY)",
			// The second default reads the sequence that another table owns.
			`CREATE TABLE dump_sel.item (
				id serial PRIMARY KEY,
				n integer DEFAULT nextval('dump_sel.counter') CHECK (dump_sel.valid(n)),
				shared integer DEFAULT nextval('dump_sel.other_id_seq'),
				mood dump_sel2.mood, odd dump_sel."my type", home dump_sel.place[], r dump_sel.span)`,
			"CREATE TRIGGER item_touch BEFORE INSERT ON dump_sel.item FOR EACH ROW EXECUTE PROCEDURE dump_sel.touch()",
			"CREATE VIEW dump_sel.cheap AS SELECT id FROM dump_sel.item",
			"CREATE VIEW dump_sel.dear AS SELECT id FROM dump_sel.other",
		},
		drop: []string{"DROP SCHEMA IF EXISTS dump_sel CASCADE", "DROP SCHEMA IF EXISTS dump_sel2 CASCADE",
			"DROP SCHEMA IF EXISTS dump_sel3 CASCADE", "DROP ROLE IF EXISTS dump_sel_role"},
		want: []string{
			"dump_sel.table item", "dump_sel.view cheap", "dump_sel.sequence counter", "dump_sel.sequence item_id_seq",
			"dump_sel.sequence other_id_seq", "dump_sel.enum my type", "dump_sel.domain positive", "dump_sel.domain small",
			"dump_sel.range span", "dump_sel.composite place", "dump_sel.routine touch", "dump_sel.routine twice",
			"dump_sel.routine valid", "dump_sel2.enum mood",
		},
	},
	{
		name: "mysql", dialect: dbmeta.MySQL, open: func(t *testing.T) *sql.DB { return openMySQLNamed(t, "dump_sel") },
		tables: []string{"item"},
		create: []string{
			"CREATE FUNCTION twice(n int) RETURNS int DETERMINISTIC RETURN n * 2",
			"CREATE FUNCTION unused() RETURNS int DETERMINISTIC RETURN 1",
			"CREATE EVENT later ON SCHEDULE EVERY 1 YEAR DO DELETE FROM item",
			"CREATE TABLE other (id int PRIMARY KEY)",
			"CREATE TABLE item (id int PRIMARY KEY, n int)",
			"CREATE TRIGGER item_n BEFORE INSERT ON item FOR EACH ROW SET NEW.n = twice(NEW.n)",
		},
		drop: []string{"DROP EVENT later", "DROP TABLE item", "DROP TABLE other", "DROP FUNCTION twice", "DROP FUNCTION unused"},
		want: []string{"dump_sel.table item", "dump_sel.routine twice"},
	},
	{
		name: "sqlserver", dialect: dbmeta.SQLServer, open: func(t *testing.T) *sql.DB { return openSQLServerNamed(t, "dump_sel") },
		tables: []string{"item"},
		create: []string{
			"CREATE SCHEMA app",
			"CREATE TYPE app.code FROM varchar(10) NOT NULL", "CREATE TYPE app.spare FROM int",
			"CREATE SEQUENCE app.counter AS int START WITH 1", "CREATE SEQUENCE app.idle AS int START WITH 1",
			`CREATE XML SCHEMA COLLECTION app.doc AS '<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema"><xsd:element name="a" type="xsd:string"/></xsd:schema>'`,
			`CREATE XML SCHEMA COLLECTION app.nodoc AS '<xsd:schema xmlns:xsd="http://www.w3.org/2001/XMLSchema"><xsd:element name="b" type="xsd:string"/></xsd:schema>'`,
			"CREATE PARTITION FUNCTION pf_used (int) AS RANGE LEFT FOR VALUES (10)",
			"CREATE PARTITION SCHEME ps_used AS PARTITION pf_used ALL TO ([PRIMARY])",
			"CREATE PARTITION FUNCTION pf_idle (int) AS RANGE LEFT FOR VALUES (10)",
			"CREATE PARTITION SCHEME ps_idle AS PARTITION pf_idle ALL TO ([PRIMARY])",
			"CREATE FUNCTION app.twice(@n int) RETURNS int AS BEGIN RETURN @n * 2 END",
			"CREATE FUNCTION app.unused() RETURNS int AS BEGIN RETURN 1 END",
			"CREATE TABLE app.other (id int PRIMARY KEY, s app.spare)",
			`CREATE TABLE app.item (id int NOT NULL, n int DEFAULT (NEXT VALUE FOR app.counter), c app.code, x xml(app.doc),
				CONSTRAINT item_n CHECK (app.twice(n) > 0)) ON ps_used (id)`,
		},
		drop: []string{"DROP TABLE app.other", "DROP TABLE app.item", "DROP FUNCTION app.twice", "DROP FUNCTION app.unused",
			"DROP TYPE app.code", "DROP TYPE app.spare", "DROP SEQUENCE app.counter", "DROP SEQUENCE app.idle",
			"DROP XML SCHEMA COLLECTION app.doc", "DROP XML SCHEMA COLLECTION app.nodoc", "DROP PARTITION SCHEME ps_used",
			"DROP PARTITION FUNCTION pf_used", "DROP PARTITION SCHEME ps_idle", "DROP PARTITION FUNCTION pf_idle", "DROP SCHEMA app"},
		want: []string{"app.table item", "app.sequence counter", "app.domain code", "app.xml doc", "app.routine twice",
			"scheme ps_used", "function pf_used"},
	},
	{
		name: "oracle", dialect: dbmeta.Oracle, open: openOracle,
		schemas: []string{`DUMP\_SEL`}, tables: []string{`DUMP\_SEL.ITEM`},
		create: []string{
			"CREATE USER DUMP_SEL IDENTIFIED BY dump_sel QUOTA UNLIMITED ON USERS DEFAULT TABLESPACE USERS",
			"CREATE TYPE DUMP_SEL.PLACE AS OBJECT (street VARCHAR2(20))",
			"CREATE TYPE DUMP_SEL.IDLE_T AS OBJECT (n NUMBER)",
			"CREATE SEQUENCE DUMP_SEL.COUNTER", "CREATE SEQUENCE DUMP_SEL.SPARE",
			"CREATE FUNCTION DUMP_SEL.TWICE(n NUMBER) RETURN NUMBER IS BEGIN RETURN n * 2; END;",
			"CREATE FUNCTION DUMP_SEL.UNUSED RETURN NUMBER IS BEGIN RETURN 1; END;",
			"CREATE TABLE DUMP_SEL.OTHER (id NUMBER PRIMARY KEY)",
			"CREATE TABLE DUMP_SEL.ITEM (id NUMBER NOT NULL, n NUMBER, home DUMP_SEL.PLACE)",
			"CREATE OR REPLACE TRIGGER DUMP_SEL.ITEM_N BEFORE INSERT ON DUMP_SEL.ITEM FOR EACH ROW BEGIN :NEW.id := DUMP_SEL.COUNTER.NEXTVAL; :NEW.n := DUMP_SEL.TWICE(:NEW.n); END;",
		},
		drop: []string{"DROP USER DUMP_SEL CASCADE"},
		// The source of an object type is a routine of the snapshot too.
		want: []string{"DUMP_SEL.table ITEM", "DUMP_SEL.sequence COUNTER", "DUMP_SEL.composite PLACE", "DUMP_SEL.routine PLACE",
			"DUMP_SEL.routine TWICE"},
	},
	{
		name: "duckdb", dialect: dbmeta.DuckDB, open: openDuckDBAt,
		tables: []string{"item"},
		create: []string{
			"CREATE SEQUENCE counter", "CREATE SEQUENCE spare",
			"CREATE MACRO twice(n) AS n * 2",
			"CREATE TABLE other (id int)",
			"CREATE TABLE item (id int DEFAULT nextval('counter'))",
		},
		drop: []string{"DROP TABLE item", "DROP TABLE other", "DROP SEQUENCE counter", "DROP SEQUENCE spare", "DROP MACRO twice"},
		want: []string{"main.table item", "main.sequence counter"},
	},
}

// snapshotObjects lists the objects of a snapshot, as schema.kind name.
func snapshotObjects(snap *dump.Snapshot) []string {
	var out []string
	for _, sc := range snap.Schemas {
		give := func(kind, name string) { out = append(out, sc.Name+"."+kind+" "+name) }
		for _, v := range sc.Tables {
			give("table", v.Name)
		}
		for _, v := range sc.Views {
			give("view", v.Name)
		}
		for _, v := range sc.Sequences {
			give("sequence", v.Name)
		}
		for _, v := range sc.Enums {
			give("enum", v.Name)
		}
		for _, v := range sc.Domains {
			give("domain", v.Name)
		}
		for _, v := range sc.Ranges {
			give("range", v.Name)
		}
		for _, v := range sc.Composites {
			give("composite", v.Name)
		}
		for _, v := range sc.Collections {
			give("collection", v.Name)
		}
		for _, v := range sc.XMLSchemas {
			give("xml", v.Name)
		}
		for _, v := range sc.TableTypes {
			give("table type", v.Name)
		}
		for _, v := range sc.Synonyms {
			give("synonym", v.Name)
		}
		for _, v := range sc.Events {
			give("event", v.Name)
		}
		for _, v := range sc.Routines {
			give("routine", v.Name)
		}
	}
	for _, v := range snap.PartitionSchemes {
		out = append(out, "scheme "+v.Name)
	}
	for _, v := range snap.PartitionFunctions {
		out = append(out, "function "+v.Name)
	}
	for _, v := range snap.Roles {
		out = append(out, "role "+v.Name)
	}
	return out
}

// TestADumpOfSelectedTablesHoldsWhatTheyUse reads some tables of a schema, compares the
// objects of the snapshot with the ones that these tables use, and loads the script into a
// database that has none of them. See D340.
func TestADumpOfSelectedTablesHoldsWhatTheyUse(t *testing.T) {
	for _, tt := range selectedCases {
		t.Run(tt.name, func(t *testing.T) {
			db := tt.open(t)
			reset := func() {
				for _, s := range tt.drop {
					_, _ = db.ExecContext(context.WithoutCancel(t.Context()), s)
				}
			}
			reset()
			t.Cleanup(reset)
			for _, s := range tt.create {
				mustExec(t, db, s)
			}
			m := metaFor(t, tt.dialect, db)
			filter := dump.Filter{Schemas: tt.schemas, Tables: tt.tables}
			snap, err := dump.Read(t.Context(), m, db, filter)
			if err != nil {
				t.Fatalf("reading: %v", err)
			}
			got, want := snapshotObjects(snap), slices.Clone(tt.want)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("the snapshot holds\n%q\nand the expected objects are\n%q", got, want)
			}
			// The script makes the user of Oracle with NO AUTHENTICATION, which came in 18c.
			if tt.dialect == dbmeta.Oracle && !m.Version().Main().AtLeast(dbmeta.V(18)) {
				return
			}
			roundTripSchema(t, db, m, filter, reset)
		})
	}
}
