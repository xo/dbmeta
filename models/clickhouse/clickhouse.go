// Package clickhouse holds the metadata queries for ClickHouse.
//
// Import it for its effect:
//
//	import _ "github.com/xo/dbmeta/models/clickhouse"
//
// # system, not information_schema
//
// ClickHouse ships both and the native one answers more. information_schema is
// an emulation layer that reports what the standard names and drops what makes
// a ClickHouse table what it is: the engine, the partition key, the sorting
// key, the compression codec per column and the data skipping indices. Every
// query here reads system.
//
// # A database is a schema
//
// ClickHouse has one level of namespace and calls it a database. Schemas and
// Databases both read system.databases, which is what models/mysql does with
// information_schema.SCHEMATA for the same reason.
//
// # What it answers
//
// 26 of the 80. Schemas and databases, tables, columns, views, indexes, index
// columns, constraints, comments, partitioned tables, partitions, row
// policies, types, collations,
// settings, roles, role grants, privileges, functions, aggregates,
// tablespaces, foreign servers, foreign tables, the current schema and the
// current user.
//
// Constraints needs a server with system.constraints. It is absent on 25.8,
// 26.1 and 26.3 and present on 26.8, so the query gates at the release it was
// first seen in rather than at a release nobody here runs.
package clickhouse

import (
	"database/sql"
	"strings"

	"github.com/xo/dbmeta"
)

// versionQuery reads the server version, which ClickHouse reports as four
// numbers such as 26.9.2.8.
const versionQuery = `SELECT version()`

// parseVersion reads the one column versionQuery returns.
func parseVersion(cols []string) (dbmeta.VersionSet, error) {
	var s dbmeta.VersionSet
	if len(cols) != 1 {
		return s, dbmeta.ErrInvalidVersion
	}
	s.Set("", dbmeta.ParseVersion(cols[0]))
	s.Display = "ClickHouse " + cols[0]
	return s, nil
}

// changePassword builds the statement that sets a user's password.
//
// ClickHouse spells it ALTER USER ... IDENTIFIED BY, and the server hashes
// what it is given. A string literal there takes backslash escapes as well as
// a doubled quote, so both are applied and nothing needs detecting: the
// behavior is not a server setting here the way it is in MySQL.
func changePassword(c dbmeta.PasswordChange, _ dbmeta.Quoting) (string, error) {
	backslashes := dbmeta.Quoting{BackslashEscapes: sql.Null[bool]{V: true, Valid: true}}
	return "ALTER USER " + quoteName(c.User) +
		" IDENTIFIED BY " + dbmeta.QuoteLiteral(c.Password, backslashes), nil
}

// quoteName returns a name between backticks. A backslash escapes the next
// character inside backticks as it does inside a string literal, so it is
// doubled as well as the backtick. dbmeta.QuoteIdentifier doubles only the
// closing character, and a name that ends in a backslash then escapes
// its own closing backtick.
func quoteName(name string) string {
	return "`" + strings.NewReplacer(`\`, `\\`, "`", "``").Replace(name) + "`"
}

func init() {
	dbmeta.RegisterDialect(dbmeta.ClickHouse, &dbmeta.Info{
		// The names are what the driver of dbimp reports, in upper case, with
		// Nullable and LowCardinality already taken off and the size of a
		// Decimal left out. Measured on ClickHouse 26.9 (D245).
		ColumnAlign: dbmeta.RightAligned("INT8", "INT16", "INT32", "INT64", "INT128", "INT256",
			"UINT8", "UINT16", "UINT32", "UINT64", "UINT128", "UINT256", "FLOAT32", "FLOAT64", "DECIMAL"),
		// The syntax is usql's lexer flags for this product, and the fold
		// is measured by scanEveryQuery (D143).
		Syntax: dbmeta.Syntax{BackslashEscapes: true, DashComments: true, DollarQuotes: true, BlockComments: true, NestedComments: true, SlashComments: true, HashComments: true, Backticks: true},
		// dbimp's driver binds by position and writes a question mark.
		Placeholder:    func(int) string { return "?" },
		VersionQuery:   versionQuery,
		VersionColumns: 1,
		ParseVersion:   parseVersion,
		ChangePassword: changePassword,
	})
	registerRelations()
	registerExtra()
	registerRoles()
}

// v268 is where system.constraints appeared.
//
// It is absent on 25.3, 25.8, 26.1 and 26.3 and present on 26.8 and 26.9, all
// checked against a running server. Somewhere in 26.4 to 26.8 it arrived, and
// the gate is the release it was seen in rather than a guess at the real one:
// a server between the two is told the query is too old, which under reports
// and never lies.
var v268 = dbmeta.V(26, 8)

// v256 is where system.named_collections gained create_query and source,
// which is ClickHouse pull request 78582 and the 25.6 changelog. This one is
// known rather than bracketed: measured absent on 25.3.14.14 and present on
// 25.8.33.6, and the release between them is what upstream records.
var v256 = dbmeta.V(25, 6)

// always is a fragment every release takes.
func always(query string) dbmeta.Choice { return dbmeta.Choice{{Query: query}} }

// systemDatabases are the databases ClickHouse keeps for itself.
const systemDatabases = `'system', 'information_schema', 'INFORMATION_SCHEMA'`

// notSystem filters those out unless the caller asks for them. The column is
// named by the caller, because system.databases calls it name and everything
// else calls it database.
func notSystem(col string) string {
	return `(@with_system = 1 OR ` + col + ` NOT IN (` + systemDatabases + `))`
}

// schemaNameSystem is the filter set most queries take.
func schemaNameSystem(kind string) []dbmeta.Param {
	return []dbmeta.Param{
		{Name: "schema", Desc: "database name pattern, empty for every database", Default: ""},
		{Name: "name", Desc: kind + " name pattern, empty for every one", Default: ""},
		{Name: "with_system", Desc: "include the databases ClickHouse keeps for itself", Default: false},
	}
}

// childParams are the parameters of a kind whose objects belong to a table,
// such as a column. parent filters the table, and name filters the object
// itself, as in every other model.
func childParams(kind string) []dbmeta.Param {
	return []dbmeta.Param{
		{Name: "parent", Desc: "table name pattern, empty for every table", Default: ""},
		{Name: "schema", Desc: "database name pattern, empty for every database", Default: ""},
		{Name: "name", Desc: kind + " name pattern, empty for every " + kind, Default: ""},
		{Name: "with_system", Desc: "include the databases ClickHouse keeps for itself", Default: false},
	}
}

// tableType is the word for a table's kind, which the engine decides.
const tableType = `multiIf(t.engine = 'MaterializedView', 'materialized view'` +
	`, t.engine IN (` + viewEngines + `), 'view'` +
	`, t.is_temporary, 'temporary table', 'table')`

// viewEngines are the table engines that make a table a view.
//
// ClickHouse has three and they are not the same thing. View is a stored
// query. MaterializedView writes rows as they arrive into a target table.
// LiveView and WindowView are experimental and are views all the same.
const viewEngines = `'View', 'MaterializedView', 'LiveView', 'WindowView'`

// foreignEngines are the table engines whose data lives somewhere else.
//
// A ClickHouse table with one of these is a foreign table in the PostgreSQL
// sense: the statement reads it like any other and the rows are held by
// another system. The list is the engines that reach a named remote rather
// than every integration engine, because a Kafka or a File engine is a pipe
// rather than a table somebody else owns.
const foreignEngines = `'MySQL', 'PostgreSQL', 'MaterializedPostgreSQL',` +
	` 'MongoDB', 'SQLite', 'ODBC', 'JDBC', 'Redis', 'S3', 'URL', 'HDFS',` +
	` 'Iceberg', 'DeltaLake', 'Hudi'`
