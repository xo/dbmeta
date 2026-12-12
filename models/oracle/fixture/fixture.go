// Package fixture builds the schema the Oracle queries read.
//
// It creates one of every object those queries report, so a test has rows
// worth checking rather than an empty catalog. Hard rule 9 requires it, and
// D53 requires the core objects to match every other fixture, so that the
// cross family comparison reads the same schema everywhere.
//
// # A schema is a user
//
// Oracle has no schema object separate from the user that owns it, so the
// fixture creates a user and its objects live there. That also means the
// teardown is one statement: dropping the user cascades to everything it owns.
//
// # Dropping what can be absent
//
// Oracle had no DROP ... IF EXISTS before 23ai, so a teardown that runs
// against a clean database raises ORA-01918 and stops. Every drop here is
// wrapped in a block that catches its own error, which is the idiom Oracle
// users have written for twenty years and is what a version gate has to
// produce anyway.
package fixture

import (
	"errors"

	"github.com/xo/dbmeta"
)

// 12c is where an identity column arrived. Before that the same effect needs a
// sequence and a trigger, which is what every Oracle schema did for years.
var v12 = dbmeta.V(12)

// 23ai is where the VECTOR type arrived. See D322.
var v23 = dbmeta.V(23)

// Step is one statement the fixture runs.
type Step struct {
	Name string
	Stmt dbmeta.Stmt
}

// Result is what a step resolved to for one server.
type Result struct {
	Name    string
	Query   string
	Skipped bool
	Reason  string
}

// Fixture is a schema and the statements that build and remove it.
type Fixture struct {
	Name     string
	Schema   string
	Setup    []Step
	Teardown []Step
}

// ResolveSetup returns the setup for a server.
func (f Fixture) ResolveSetup(versions dbmeta.VersionSet) ([]Result, error) {
	return resolve(f.Setup, versions)
}

// ResolveTeardown returns the teardown for a server.
func (f Fixture) ResolveTeardown(versions dbmeta.VersionSet) ([]Result, error) {
	return resolve(f.Teardown, versions)
}

func resolve(steps []Step, versions dbmeta.VersionSet) ([]Result, error) {
	out := make([]Result, 0, len(steps))
	for _, step := range steps {
		query, err := step.Stmt.Build(versions)
		switch {
		case errors.Is(err, dbmeta.ErrVersionTooOld):
			out = append(out, Result{
				Name:    step.Name,
				Skipped: true,
				Reason:  "the server is older than this step needs",
			})
		case err != nil:
			return nil, err
		default:
			out = append(out, Result{Name: step.Name, Query: query})
		}
	}
	return out, nil
}

func at(name, query string) Step {
	return Step{Name: name, Stmt: dbmeta.Always(query)}
}

// ignoring wraps a statement so that its own failure does not stop the run.
//
// This is the Oracle idiom for a conditional drop. There is no DROP ... IF
// EXISTS before 23ai, and a teardown has to work on a database where the
// object is already gone.
func ignoring(name, query string) Step {
	return at(name, `BEGIN EXECUTE IMMEDIATE '`+query+`'; EXCEPTION WHEN OTHERS THEN NULL; END;`)
}

// Everything is a schema holding one of every object the Oracle queries read.
var Everything = Fixture{
	Name:   "everything",
	Schema: "DBMETA_FIXTURE",
	Setup: []Step{
		// A schema is a user, and the user needs somewhere to put its
		// segments. UNLIMITED TABLESPACE is the blunt way and it is the right
		// one for a fixture that is dropped afterwards.
		at("user", `CREATE USER dbmeta_fixture IDENTIFIED BY "P4ssw0rd"`),
		at("quota", `GRANT UNLIMITED TABLESPACE TO dbmeta_fixture`),
		at("create session", `GRANT CREATE SESSION TO dbmeta_fixture`),

		at("author", `CREATE TABLE dbmeta_fixture.author (
	author_id NUMBER(10) CONSTRAINT author_pk PRIMARY KEY,
	name VARCHAR2(100) NOT NULL,
	rating NUMBER(3),
	shade VARCHAR2(20) DEFAULT 'red',
	CONSTRAINT author_rating_ck CHECK (rating IS NULL OR rating BETWEEN 0 AND 5)
)`),
		at("book", `CREATE TABLE dbmeta_fixture.book (
	book_id NUMBER(10) CONSTRAINT book_pk PRIMARY KEY,
	author_id NUMBER(10) NOT NULL CONSTRAINT book_author_fk REFERENCES dbmeta_fixture.author (author_id),
	title VARCHAR2(200) NOT NULL CONSTRAINT book_title_uq UNIQUE,
	published DATE
)`),
		// A table with defaults and a column of XMLTYPE. Oracle writes a space
		// after a default, and reaches XMLTYPE through a public synonym. See D321.
		at("typed table", `CREATE TABLE dbmeta_fixture.typed (
	typed_id NUMBER(10) PRIMARY KEY,
	rank NUMBER(10) DEFAULT 2000 NOT NULL,
	mark VARCHAR2(10) DEFAULT 'x' NOT NULL,
	blank VARCHAR2(10) DEFAULT '' ,
	doc XMLTYPE
)`),
		// A two column key, so that ConstraintColumns has an order to report.
		at("region", `CREATE TABLE dbmeta_fixture.region (
	country VARCHAR2(2) NOT NULL,
	area VARCHAR2(20) NOT NULL,
	CONSTRAINT region_pk PRIMARY KEY (country, area)
)`),
		at("shipment", `CREATE TABLE dbmeta_fixture.shipment (
	shipment_id NUMBER(10) CONSTRAINT shipment_pk PRIMARY KEY,
	country VARCHAR2(2) NOT NULL,
	area VARCHAR2(20) NOT NULL,
	amount NUMBER(12,2) NOT NULL,
	CONSTRAINT shipment_region_fk FOREIGN KEY (country, area)
		REFERENCES dbmeta_fixture.region (country, area)
)`),
		at("recent", `CREATE VIEW dbmeta_fixture.recent AS
	SELECT book_id, title FROM dbmeta_fixture.book WHERE published IS NOT NULL`),

		// An identity column is 12c and later. 11g gets the column without
		// the identity, so the table is there either way and only the one
		// property differs.
		{Name: "extras", Stmt: dbmeta.Stmt{{
			{Query: `CREATE TABLE dbmeta_fixture.extras (
	extras_id NUMBER(10) PRIMARY KEY,
	label VARCHAR2(40),
	shouted VARCHAR2(80) GENERATED ALWAYS AS (UPPER(label))
)`},
			{Min: v12, Query: `CREATE TABLE dbmeta_fixture.extras (
	extras_id NUMBER GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
	label VARCHAR2(40),
	shouted VARCHAR2(80) GENERATED ALWAYS AS (UPPER(label))
)`},
		}}},

		// One column of each kind of vector, which 23ai alone has. An older
		// server skips the step. The dimensions and the format are fixed, free,
		// or one of each, and the format can be any of the four. See D322.
		{Name: "vectors", Stmt: dbmeta.Stmt{{
			{Min: v23, Query: `CREATE TABLE dbmeta_fixture.vectors (
	vectors_id NUMBER(10) PRIMARY KEY,
	fixed VECTOR(3, FLOAT32),
	free VECTOR(*, *),
	sized VECTOR(3, *),
	typed VECTOR(*, INT8),
	bits VECTOR(8, BINARY),
	wide VECTOR(2, FLOAT64),
	sparse VECTOR(4, FLOAT32, SPARSE)
)`},
		}}},

		// On published rather than title. Oracle backs a unique constraint
		// with an index of its own, so a second index on title is ORA-01408,
		// "such column list already indexed". This one has to be a column no
		// constraint already covers to be a distinct index at all.
		at("index", `CREATE INDEX dbmeta_fixture.book_published_ix ON dbmeta_fixture.book (published)`),
		at("sequence", `CREATE SEQUENCE dbmeta_fixture.counter START WITH 10 INCREMENT BY 2 CACHE 20`),

		// An index that the optimizer does not see, and one that cannot be
		// used, on the extras table that the cross family test does not read.
		at("invisible index", `CREATE INDEX dbmeta_fixture.extras_label_ix ON dbmeta_fixture.extras (label) INVISIBLE`),
		at("unusable index", `CREATE INDEX dbmeta_fixture.extras_shouted_ix ON dbmeta_fixture.extras (shouted)`),
		at("make unusable", `ALTER INDEX dbmeta_fixture.extras_shouted_ix UNUSABLE`),
		// A check constraint that is switched off, which Oracle does not
		// enforce on a new row.
		at("disabled check", `ALTER TABLE dbmeta_fixture.extras
	ADD CONSTRAINT extras_label_ck CHECK (label <> 'x') DISABLE`),

		// A temporary table, a table kept in its primary key index, and a
		// table with storage options.
		at("temporary table", `CREATE GLOBAL TEMPORARY TABLE dbmeta_fixture.scratch (id NUMBER)
	ON COMMIT DELETE ROWS`),
		at("index organized table", `CREATE TABLE dbmeta_fixture.lookup (
	code VARCHAR2(10) PRIMARY KEY,
	meaning VARCHAR2(40)
) ORGANIZATION INDEX`),
		at("logbook table", `CREATE TABLE dbmeta_fixture.logbook (id NUMBER) PCTFREE 20 NOLOGGING`),
		at("logbook rows", `INSERT INTO dbmeta_fixture.logbook SELECT LEVEL FROM dual CONNECT BY LEVEL <= 100`),

		// Partitioning is an option that Express does not have, so the step
		// catches its own refusal and the tests look for the table.
		ignoring("sales table", `CREATE TABLE dbmeta_fixture.sales (
	sale_id NUMBER(10),
	amount NUMBER(10)
) PARTITION BY RANGE (sale_id) (
	PARTITION sales_p1 VALUES LESS THAN (100),
	PARTITION sales_p2 VALUES LESS THAN (200),
	PARTITION sales_pmax VALUES LESS THAN (MAXVALUE)
)`),

		// A virtual private database policy. DBMS_RLS needs the Enterprise
		// option, so the steps that use it catch the refusal too.
		at("secret table", `CREATE TABLE dbmeta_fixture.secret (
	secret_id NUMBER(10),
	owner_name VARCHAR2(30)
)`),
		at("secret function", `CREATE FUNCTION dbmeta_fixture.secret_check (schema_name IN VARCHAR2, table_name IN VARCHAR2)
RETURN VARCHAR2 IS
BEGIN
	RETURN '1 = 1';
END;`),
		at("secret policy", `BEGIN
	DBMS_RLS.ADD_POLICY(
		object_schema => 'DBMETA_FIXTURE', object_name => 'SECRET',
		policy_name => 'SECRET_POLICY', function_schema => 'DBMETA_FIXTURE',
		policy_function => 'SECRET_CHECK', statement_types => 'SELECT,INSERT,UPDATE',
		update_check => TRUE);
EXCEPTION WHEN OTHERS THEN NULL;
END;`),
		// A second policy on the same table that is switched off, so that
		// Policies has one that restricts nothing (D211). It names DELETE,
		// which the first policy does not.
		at("secret policy off", `BEGIN
	DBMS_RLS.ADD_POLICY(
		object_schema => 'DBMETA_FIXTURE', object_name => 'SECRET',
		policy_name => 'SECRET_POLICY_OFF', function_schema => 'DBMETA_FIXTURE',
		policy_function => 'SECRET_CHECK', statement_types => 'DELETE');
	DBMS_RLS.ENABLE_POLICY(
		object_schema => 'DBMETA_FIXTURE', object_name => 'SECRET',
		policy_name => 'SECRET_POLICY_OFF', enable => FALSE);
EXCEPTION WHEN OTHERS THEN NULL;
END;`),

		at("table comment", `COMMENT ON TABLE dbmeta_fixture.author IS 'people who write'`),
		at("column comment", `COMMENT ON COLUMN dbmeta_fixture.author.name IS 'what they are called'`),

		at("function", `CREATE FUNCTION dbmeta_fixture.shout (word IN VARCHAR2) RETURN VARCHAR2 IS
BEGIN
	RETURN UPPER(word);
END;`),
		at("procedure", `CREATE PROCEDURE dbmeta_fixture.addup (a IN NUMBER, b IN NUMBER, total OUT NUMBER) IS
BEGIN
	total := a + b;
END;`),
		// A table function, which SELECT * FROM TABLE(books_by_author(1)) reads.
		// The collection type comes first, and it has an object type for a row.
		at("book row type", `CREATE TYPE dbmeta_fixture.book_row AS OBJECT (book_id NUMBER, title VARCHAR2(200))`),
		at("book rows type", `CREATE TYPE dbmeta_fixture.book_rows AS TABLE OF dbmeta_fixture.book_row`),
		at("table function", `CREATE FUNCTION dbmeta_fixture.books_by_author (p_author_id IN NUMBER)
RETURN dbmeta_fixture.book_rows PIPELINED IS
BEGIN
	FOR r IN (SELECT book_id, title FROM dbmeta_fixture.book WHERE author_id = p_author_id ORDER BY book_id) LOOP
		PIPE ROW (dbmeta_fixture.book_row(r.book_id, r.title));
	END LOOP;
	RETURN;
END;`),
		// Arguments of an object type and of a collection type, which have
		// attributes that must not become table columns. See D327.
		at("record function", `CREATE FUNCTION dbmeta_fixture.book_count (b IN dbmeta_fixture.book_row, found OUT dbmeta_fixture.book_rows)
RETURN NUMBER IS
BEGIN
	RETURN 1;
END;`),
		at("number table type", `CREATE TYPE dbmeta_fixture.number_list AS TABLE OF NUMBER`),
		at("number table function", `CREATE FUNCTION dbmeta_fixture.numbers_up_to (top IN NUMBER)
RETURN dbmeta_fixture.number_list PIPELINED IS
BEGIN
	RETURN;
END;`),
		at("trigger", `CREATE TRIGGER dbmeta_fixture.book_touch
	BEFORE UPDATE ON dbmeta_fixture.book
	FOR EACH ROW
BEGIN
	NULL;
END;`),

		// Rows and statistics over them, so that ColumnStats reports
		// something.
		at("author rows", `INSERT INTO dbmeta_fixture.author (author_id, name, rating)
	SELECT LEVEL, 'author ' || LEVEL, MOD(LEVEL, 5) FROM dual CONNECT BY LEVEL <= 200`),
		// A column group, which ExtendedStats reads. It is made before the
		// statistics are gathered, so that they cover it.
		at("column group", `DECLARE
	extension VARCHAR2(30);
BEGIN
	extension := DBMS_STATS.CREATE_EXTENDED_STATS('DBMETA_FIXTURE', 'AUTHOR', '(NAME, RATING)');
END;`),
		at("analyze", `BEGIN
	DBMS_STATS.GATHER_TABLE_STATS('DBMETA_FIXTURE', 'AUTHOR');
END;`),
	},
	Teardown: []Step{
		// One statement removes the lot, because everything the fixture built
		// belongs to the user it built.
		ignoring("drop user", `DROP USER dbmeta_fixture CASCADE`),
	},
}
