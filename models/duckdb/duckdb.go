// Package duckdb holds the metadata queries for DuckDB.
//
// Import it for its effect:
//
//	import _ "github.com/xo/dbmeta/models/duckdb"
//
// # A catalog of table functions
//
// DuckDB publishes its catalog as table functions named duckdb_something,
// rather than as views. They behave like tables in a FROM clause, so a query
// here reads much like a PostgreSQL one:
//
//	FROM duckdb_columns() c JOIN duckdb_tables() t ON t.table_oid = c.table_oid
//
// The functions carry lists where PostgreSQL carries arrays, and
// unnest(list) WITH ORDINALITY turns one into rows. That is how the columns of
// a constraint, the columns of an index, the labels of an enum and the
// parameters of a function are read, and it is the same shape the PostgreSQL
// model uses for the same four things. The expressions of an index are the one
// list that has the type VARCHAR, and a cast to VARCHAR[] makes it a list.
//
// # An embedded database with no server
//
// Like SQLite, DuckDB is a library. The release under test is whichever one
// the Go driver was built with, there is nothing to run in a container, and
// the model carries no version gate. D42 puts both in a CI job that starts
// nothing.
//
// Unlike SQLite, the driver needs cgo, which D48 allows in the test module and
// nowhere else.
//
// # What it answers
//
// Twenty three of the 80, which includes the named NOT NULL constraints. The catalog is unusually complete for an embedded
// database: it has comments on most objects, real enumerated types,
// sequences, and a constraint catalog that names the columns of a key and the columns it references.
//
// What it has none of is everything that needs more than one user or more than
// one process. No roles, no privileges, no triggers, no tablespaces. See
// docs/COVERAGE.md for the rejected analogues, of which the interesting one is
// column statistics.
package duckdb

import (
	"strings"

	"github.com/xo/dbmeta"
)

// Reference is the DuckDB release these queries were written against.
const Reference = "1.5.5"

func init() {
	dbmeta.RegisterDialect(dbmeta.DuckDB, &dbmeta.Info{
		// The names are what duckdb-go reports, with the size of a DECIMAL in the
		// name. Measured on DuckDB (D245).
		ColumnAlign: dbmeta.RightAligned("TINYINT", "SMALLINT", "INTEGER", "BIGINT", "HUGEINT",
			"UTINYINT", "USMALLINT", "UINTEGER", "UBIGINT", "UHUGEINT", "FLOAT", "DOUBLE", "DECIMAL"),
		// A BLOB scans as bytes (D258).
		TimeKind: dbmeta.TimeKinds(map[dbmeta.TimeKind][]string{
			dbmeta.TimeDate:      {"DATE"},
			dbmeta.TimeOfDay:     {"TIME"},
			dbmeta.TimeOfDayZone: {"TIMETZ"},
			dbmeta.TimeStamp:     {"TIMESTAMP", "TIMESTAMP_S", "TIMESTAMP_MS", "TIMESTAMP_NS"},
			dbmeta.TimeStampZone: {"TIMESTAMPTZ"},
		}),
		IsBinary: dbmeta.BinaryNames("BLOB"),
		// The syntax was usql's lexer flags for this product, and the fold
		// is measured by scanEveryQuery (D143). DuckDB's parser comes from
		// PostgreSQL's, and on 1.5.5 it reads `$$x;y$$` and `$tag$a;b$tag$` as
		// strings, which usql's flags left out. It reads `E''` strings with
		// backslash escapes, it refuses a backtick and a `#` comment, and
		// `//` is integer division. Measured on 2026-10-02.
		Syntax: dbmeta.Syntax{DashComments: true, DollarQuotes: true, BlockComments: true, NestedComments: true},
		// RETURNING sends the changed rows to the client (D264).
		Statements: dbmeta.Statements{Returning: dbmeta.ReturningRows},
		// DuckDB is a library, the same as SQLite.
		Embedded:       true,
		Placeholder:    func(int) string { return "?" },
		VersionQuery:   `SELECT version()`,
		VersionColumns: 1,
		ParseVersion:   parseVersion,
	})
	registerRelations()
	registerServer()
}

// parseVersion reads what version() returns, such as "v1.5.5". The leading v
// is what DuckDB prints and ParseVersion already skips it.
func parseVersion(cols []string) (dbmeta.VersionSet, error) {
	if len(cols) == 0 {
		return dbmeta.VersionSet{}, dbmeta.ErrInvalidVersion
	}
	raw := strings.TrimSpace(cols[0])
	ver := dbmeta.ParseVersion(raw)
	ver.Raw = raw
	var set dbmeta.VersionSet
	set.Set("", ver)
	set.Display = "DuckDB " + raw
	return set, nil
}

// internalOf excludes the objects DuckDB ships with itself, for one catalog
// alias, in a line that starts with prefix, which is WHERE or AND. Every
// catalog function carries the flag, so this is the whole of the system object
// rule and there is no list of schema names to keep up to date. Every other
// model here carries such a list.
func internalOf(prefix, alias string) dbmeta.Choice {
	return dbmeta.Choice{
		{Query: prefix + ` (@with_system OR NOT ` + alias + `.internal)`},
	}
}

// userSchemas is internalOf for a schema. DuckDB marks main internal in every
// database, including the one a person created, so the plain filter hides the
// schema that holds their tables. A schema of the system and temp databases
// stays hidden, and so do information_schema and pg_catalog.
func userSchemas(prefix, alias string) dbmeta.Choice {
	return dbmeta.Choice{
		{Query: prefix + ` (@with_system OR NOT ` + alias + `.internal` +
			` OR (` + alias + `.schema_name = 'main'` +
			` AND ` + alias + `.database_name NOT IN ('system', 'temp')))`},
	}
}

// visibleOf is the expression that says whether an object is on the search path
// of the session. A name with no schema reaches the default database and the
// schemas of current_schemas, and it always reaches the temp and system
// databases. The alias names a catalog function that has the columns
// database_name and schema_name. See D262 and D308.
func visibleOf(alias string) string {
	return `(` + alias + `.database_name = current_database()` +
		` OR ` + alias + `.database_name IN ('temp', 'system'))` +
		` AND list_contains(current_schemas(true), ` + alias + `.schema_name)`
}

// visibleField is the description of the Visible field of every kind.
const visibleDesc = "whether the object is on the search path of the session, as psql applies it to a list with no schema in its pattern. The default database and the schemas of search_path, and the temp and system databases"

func schemaNameSystem(kind string) []dbmeta.Param {
	return []dbmeta.Param{
		{Name: "schema", Desc: "schema name pattern, empty for every schema", Default: ""},
		{Name: "name", Desc: kind + " name pattern, empty for every " + kind, Default: ""},
		{Name: "with_system", Desc: "include the objects DuckDB ships with itself", Default: false},
	}
}

// schemaParentName are the parameters of a kind whose objects belong to a
// table, such as a column.
func schemaParentName(kind string) []dbmeta.Param {
	return schemaParentOf("table", kind)
}

// schemaParentOf are the parameters of a kind whose objects belong to the
// object parent names, such as a parameter to its routine.
func schemaParentOf(parent, kind string) []dbmeta.Param {
	return append([]dbmeta.Param{
		{Name: "parent", Desc: parent + " name pattern, empty for every " + parent, Default: ""},
	}, schemaNameSystem(kind)...)
}

// always wraps SQL that is the same on every release, which is all of it.
func always(query string) dbmeta.Choice { return dbmeta.Choice{{Query: query}} }
