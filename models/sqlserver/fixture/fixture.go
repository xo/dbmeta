// Package fixture holds a known good Microsoft SQL Server schema.
//
// Like every fixture here it is exported API and additive: a later release can
// add an object and will not rename or remove one. See the PostgreSQL fixture
// for the rules, which are the same.
//
// It is versioned on the SQL Server release, and one step needs release 13,
// which is SQL Server 2016.
package fixture

import (
	"errors"

	"github.com/xo/dbmeta"
)

// Releases a step needs. SQL Server 2016 is 13.
var (
	// CREATE SEQUENCE arrived in SQL Server 2012, and so did the catalog view
	// that lists one, which is why the Sequences query gates here too.
	v11 = dbmeta.V(11)
	v13 = dbmeta.V(13)
)

// Step is one statement of a fixture, with its alternatives by version.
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

// Fixture is a schema, with the statements that build it and drop it.
type Fixture struct {
	Name     string
	Schema   string
	Setup    []Step
	Teardown []Step
}

// ResolveSetup returns the statements that build the fixture on this server.
func (f Fixture) ResolveSetup(versions dbmeta.VersionSet) ([]Result, error) {
	return resolve(f.Setup, versions)
}

// ResolveTeardown returns the statements that drop it.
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

// drop builds a teardown step that works on every release.
//
// DROP ... IF EXISTS arrived in SQL Server 2016. On 2014 and older it is a
// syntax error, so every drop failed, nothing was removed, and the next test
// hit "There is already an object named 'dbmeta_fixture'". That is the shape
// of fault a version gate exists to prevent, and it was invisible until a
// machine ran 2012 and 2014, because every Linux container is 2017 or newer.
//
// The older form tests for the object first. OBJECT_ID covers a table, a view,
// a routine, a trigger and a sequence, and a type and a schema have their own
// functions.
func drop(name, kind, object string) Step {
	return dropFrom(name, kind, object, dbmeta.Version{})
}

// dropFrom is drop for an object the older releases do not have at all.
//
// Both alternatives carry the floor, so a server below it resolves to
// ErrVersionTooOld and the step is skipped rather than run. Guarding the
// statement is not enough for a sequence: "DROP SEQUENCE" is rejected by SQL
// Server 2008 R2 when the batch is parsed, whatever the IF around it says.
func dropFrom(name, kind, object string, since dbmeta.Version) Step {
	// The modern form, and the one every tested release takes.
	modern := "DROP " + kind + " IF EXISTS " + object
	var exists string
	switch kind {
	case "TYPE":
		exists = "TYPE_ID('" + object + "')"
	case "SCHEMA":
		exists = "SCHEMA_ID('" + object + "')"
	default:
		exists = "OBJECT_ID('" + object + "')"
	}
	older := "IF " + exists + " IS NOT NULL DROP " + kind + " " + object
	return Step{Name: name, Stmt: dbmeta.Stmt{{
		{Min: since, Query: older},
		{Min: v13, Query: modern},
	}}}
}

// from is a step the older releases cannot run at all.
func from(name string, since dbmeta.Version, query string) Step {
	return Step{Name: name, Stmt: dbmeta.Stmt{{{Min: since, Query: query}}}}
}

// Everything is a schema holding one of every object the SQL Server queries
// read.
//
// The names match the other fixtures, because the cross family conformance
// test reads the same core objects everywhere. See D53.
//
// Each statement is run on its own. SQL Server needs CREATE SCHEMA and
// CREATE VIEW to be the first statement of a batch, which a caller running one
// statement per Exec satisfies without a GO separator.
var Everything = Fixture{
	Name:   "everything",
	Schema: "dbmeta_fixture",
	Setup: []Step{
		at("schema", `CREATE SCHEMA dbmeta_fixture`),

		from("sequence", v11, `CREATE SEQUENCE dbmeta_fixture.counter
	AS bigint START WITH 10 INCREMENT BY 2 CACHE 20`),

		// An alias type, which is what SQL Server has instead of a domain.
		at("alias type", `CREATE TYPE dbmeta_fixture.shortname FROM nvarchar(64) NOT NULL`),

		at("author table", `CREATE TABLE dbmeta_fixture.author (
	author_id int NOT NULL CONSTRAINT author_pk PRIMARY KEY,
	name nvarchar(255) NOT NULL,
	rating int NULL,
	shade nvarchar(9) NULL CONSTRAINT author_shade_default DEFAULT 'red'
)`),

		at("book table", `CREATE TABLE dbmeta_fixture.book (
	book_id int NOT NULL CONSTRAINT book_pk PRIMARY KEY,
	author_id int NOT NULL CONSTRAINT book_author_fk
		REFERENCES dbmeta_fixture.author(author_id),
	title nvarchar(255) NOT NULL CONSTRAINT book_title_unique UNIQUE,
	published date NULL,
	CONSTRAINT title_not_empty CHECK (title <> '')
)`),
		at("book index", `CREATE INDEX book_published ON dbmeta_fixture.book (published)`),

		// A filtered index with an included column and a fill factor, and an
		// index that is disabled.
		at("author index", `CREATE INDEX author_rating ON dbmeta_fixture.author (rating)
	INCLUDE (name) WHERE rating IS NOT NULL WITH (FILLFACTOR = 70)`),
		at("disabled index", `CREATE INDEX author_name_off ON dbmeta_fixture.author (name)`),
		at("disable index", `ALTER INDEX author_name_off ON dbmeta_fixture.author DISABLE`),

		at("view", `CREATE VIEW dbmeta_fixture.recent AS
	SELECT book_id, title FROM dbmeta_fixture.book WHERE published IS NOT NULL`),

		// A composite primary key and a composite foreign key.
		at("region table", `CREATE TABLE dbmeta_fixture.region (
	country nvarchar(64) NOT NULL,
	area nvarchar(64) NOT NULL,
	CONSTRAINT region_pk PRIMARY KEY (country, area)
)`),
		at("shipment table", `CREATE TABLE dbmeta_fixture.shipment (
	shipment_id int NOT NULL CONSTRAINT shipment_pk PRIMARY KEY,
	country nvarchar(64) NOT NULL,
	area nvarchar(64) NOT NULL,
	amount int NOT NULL,
	CONSTRAINT shipment_region_fk FOREIGN KEY (country, area)
		REFERENCES dbmeta_fixture.region(country, area)
)`),

		// An identity column and a computed column, on a table of their own
		// rather than on a core table. See D53.
		at("extras table", `CREATE TABLE dbmeta_fixture.extras (
	extras_id int IDENTITY(1,1) NOT NULL CONSTRAINT extras_pk PRIMARY KEY,
	title nvarchar(255) NOT NULL,
	slug AS LOWER(title) PERSISTED
)`),

		// A check constraint that is switched off, which SQL Server does not
		// enforce on a new row.
		at("extras check", `ALTER TABLE dbmeta_fixture.extras
	ADD CONSTRAINT extras_title_check CHECK (title <> 'x')`),
		at("disable extras check", `ALTER TABLE dbmeta_fixture.extras
	NOCHECK CONSTRAINT extras_title_check`),

		// A table in three partitions, compressed. The partition function and
		// the scheme belong to the database and not to a schema, so they carry
		// the name of the fixture.
		at("partition function", `CREATE PARTITION FUNCTION dbmeta_fixture_pf (int)
	AS RANGE RIGHT FOR VALUES (100, 200)`),
		at("partition scheme", `CREATE PARTITION SCHEME dbmeta_fixture_ps
	AS PARTITION dbmeta_fixture_pf ALL TO ([PRIMARY])`),
		at("sales table", `CREATE TABLE dbmeta_fixture.sales (
	sale_id int NOT NULL,
	amount int NOT NULL
) ON dbmeta_fixture_ps (sale_id) WITH (DATA_COMPRESSION = PAGE)`),
		at("sales rows", `INSERT INTO dbmeta_fixture.sales (sale_id, amount) VALUES (1, 5), (150, 6), (151, 7), (250, 8)`),

		// Row level security, from 2016: a filter and two block predicates on
		// one table, through an inline function.
		from("secret table", v13, `CREATE TABLE dbmeta_fixture.secret (
	secret_id int NOT NULL,
	owner_name sysname NOT NULL
)`),
		from("secret function", v13, `CREATE FUNCTION dbmeta_fixture.secret_check(@owner sysname)
RETURNS TABLE WITH SCHEMABINDING
AS RETURN SELECT 1 AS allowed WHERE @owner = USER_NAME()`),
		from("secret policy", v13, `CREATE SECURITY POLICY dbmeta_fixture.secret_policy
	ADD FILTER PREDICATE dbmeta_fixture.secret_check(owner_name) ON dbmeta_fixture.secret,
	ADD BLOCK PREDICATE dbmeta_fixture.secret_check(owner_name) ON dbmeta_fixture.secret AFTER INSERT,
	ADD BLOCK PREDICATE dbmeta_fixture.secret_check(owner_name) ON dbmeta_fixture.secret BEFORE DELETE
	WITH (STATE = ON)`),
		// A second policy on the same table that is switched off, so that
		// Policies has one that restricts nothing (D211). Only one policy can
		// filter a table at a time, and a policy that is off does not count.
		from("secret policy off", v13, `CREATE SECURITY POLICY dbmeta_fixture.secret_policy_off
	ADD FILTER PREDICATE dbmeta_fixture.secret_check(owner_name) ON dbmeta_fixture.secret
	WITH (STATE = OFF)`),

		at("procedure", `CREATE PROCEDURE dbmeta_fixture.addup
	@a int, @b int, @total int OUTPUT
AS
BEGIN
	SET @total = @a + @b
END`),
		at("function", `CREATE FUNCTION dbmeta_fixture.shout(@s nvarchar(255))
RETURNS nvarchar(255)
AS
BEGIN
	RETURN UPPER(@s)
END`),
		// An inline table function, which a client calls as SELECT * FROM f(args).
		at("table function", `CREATE FUNCTION dbmeta_fixture.books_by_author(@author_id int)
RETURNS TABLE
AS
RETURN (SELECT book_id, title FROM dbmeta_fixture.book WHERE author_id = @author_id)`),
		// A multi statement table function, which declares its columns in a
		// table variable. SQL Server records them in sys.columns as it does for
		// an inline one.
		at("multi statement table function", `CREATE FUNCTION dbmeta_fixture.book_titles(@min_id int)
RETURNS @titles TABLE (book_id int NOT NULL, title nvarchar(255) NULL)
AS
BEGIN
	INSERT INTO @titles SELECT book_id, title FROM dbmeta_fixture.book WHERE book_id >= @min_id
	RETURN
END`),

		at("trigger", `CREATE TRIGGER dbmeta_fixture.book_touch
ON dbmeta_fixture.book AFTER UPDATE
AS
BEGIN
	SET NOCOUNT ON
END`),

		// Comments are extended properties here, and there is no COMMENT ON.
		at("table comment", `EXEC sp_addextendedproperty
	@name = N'MS_Description', @value = N'people who write',
	@level0type = N'SCHEMA', @level0name = N'dbmeta_fixture',
	@level1type = N'TABLE', @level1name = N'author'`),
		at("column comment", `EXEC sp_addextendedproperty
	@name = N'MS_Description', @value = N'surrogate key',
	@level0type = N'SCHEMA', @level0name = N'dbmeta_fixture',
	@level1type = N'TABLE', @level1name = N'author',
	@level2type = N'COLUMN', @level2name = N'author_id'`),

		// Rows and statistics over them, so that ColumnStats has something to
		// report.
		//
		// The statistics step is not gated, and was until a 2012 machine ran.
		// It had v13 on it, matching a comment saying
		// sys.dm_db_stats_properties arrived in release 13, and that was
		// wrong twice: the view arrived in 2012 SP1, which is why the query
		// gates at v11, and CREATE STATISTICS was there long
		// before any release here. The two gates disagreeing meant 2012 and
		// 2014 reported the query supported and then had nothing to report,
		// which no container can show because they are all 13 or newer.
		at("author rows", `INSERT INTO dbmeta_fixture.author (author_id, name, rating)
	SELECT TOP 200 ROW_NUMBER() OVER (ORDER BY (SELECT NULL)),
		'author ' + CAST(ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) AS nvarchar(8)),
		ROW_NUMBER() OVER (ORDER BY (SELECT NULL)) % 5
	FROM sys.all_objects`),
		at("statistics",
			`CREATE STATISTICS author_name_rating ON dbmeta_fixture.author (name, rating)`),
		at("analyze", `UPDATE STATISTICS dbmeta_fixture.author`),
	},
	Teardown: []Step{
		from("drop secret policy off", v13, `DROP SECURITY POLICY IF EXISTS dbmeta_fixture.secret_policy_off`),
		from("drop secret policy", v13, `DROP SECURITY POLICY IF EXISTS dbmeta_fixture.secret_policy`),
		from("drop secret function", v13, `DROP FUNCTION IF EXISTS dbmeta_fixture.secret_check`),
		from("drop secret", v13, `DROP TABLE IF EXISTS dbmeta_fixture.secret`),
		drop("drop sales", "TABLE", "dbmeta_fixture.sales"),
		at("drop partition scheme", `IF EXISTS (SELECT 1 FROM sys.partition_schemes WHERE name = 'dbmeta_fixture_ps')
	DROP PARTITION SCHEME dbmeta_fixture_ps`),
		at("drop partition function", `IF EXISTS (SELECT 1 FROM sys.partition_functions WHERE name = 'dbmeta_fixture_pf')
	DROP PARTITION FUNCTION dbmeta_fixture_pf`),
		drop("drop trigger", "TRIGGER", "dbmeta_fixture.book_touch"),
		drop("drop multi statement table function", "FUNCTION", "dbmeta_fixture.book_titles"),
		drop("drop table function", "FUNCTION", "dbmeta_fixture.books_by_author"),
		drop("drop function", "FUNCTION", "dbmeta_fixture.shout"),
		drop("drop procedure", "PROCEDURE", "dbmeta_fixture.addup"),
		drop("drop view", "VIEW", "dbmeta_fixture.recent"),
		drop("drop extras", "TABLE", "dbmeta_fixture.extras"),
		drop("drop shipment", "TABLE", "dbmeta_fixture.shipment"),
		drop("drop region", "TABLE", "dbmeta_fixture.region"),
		drop("drop book", "TABLE", "dbmeta_fixture.book"),
		drop("drop author", "TABLE", "dbmeta_fixture.author"),
		drop("drop type", "TYPE", "dbmeta_fixture.shortname"),
		dropFrom("drop sequence", "SEQUENCE", "dbmeta_fixture.counter", v11),
		drop("drop schema", "SCHEMA", "dbmeta_fixture"),
	},
}
