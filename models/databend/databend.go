// Package databend holds the metadata queries for Databend.
//
// Import it for its effect:
//
//	import _ "github.com/xo/dbmeta/models/databend"
//
// # system, not information_schema
//
// Databend ships both, and information_schema answers less and answers some
// of it wrong: it reports an ordinal position of 1 for every column, measured
// on 1.2.881 and 1.2.948 on 2026-09-30. Every query here reads system, and
// sequences, which only the table function show_sequences() lists.
//
// # A database is a schema
//
// Databend's names are a catalog, a database and a table, and a connection
// reaches the catalog default. Schemas and Databases both read
// system.databases, which is what models/mysql does for the same reason.
//
// # Functions and sequences belong to no database
//
// A user defined function, a procedure and a sequence belong to the tenant
// and not to a database, so each is reported with an empty schema.
//
// # What it answers
//
// 20 of the 80, on 1.2.881 and 1.2.951. Index columns and constraint
// columns are read out of a list that system records as text. docs/COVERAGE.md says why each of the
// rest is not answered. See D140.
package databend

import (
	"database/sql"
	"strings"

	"github.com/xo/dbmeta"
)

// versionQuery reads the banner, which is "Databend Query v1.2.948-nightly-
// 1df0991d1f(rust-1.100.0-nightly-...)".
const versionQuery = `SELECT version()`

func init() {
	dbmeta.RegisterDialect(dbmeta.Databend, &dbmeta.Info{
		Syntax: dbmeta.Syntax{BackslashEscapes: true, DashComments: true},
		// The names are what the driver of dbimp reports, with the size of a
		// DECIMAL in the name. Measured on Databend 1.2.954 (D245).
		ColumnAlign: dbmeta.RightAligned("INT8", "INT16", "INT32", "INT64", "UINT8", "UINT16", "UINT32", "UINT64",
			"FLOAT32", "FLOAT64", "DECIMAL"),
		// The syntax is usql's lexer flags for this product, and the fold
		// is measured by scanEveryQuery (D143).
		Fold: dbmeta.FoldLower,
		// dbimp's driver sends a positional argument for each question mark,
		// and the server binds it (dbimp D120).
		Placeholder:    func(int) string { return "?" },
		ScanTypes:      true,
		VersionQuery:   versionQuery,
		VersionColumns: 1,
		ParseVersion:   parseVersion,
		ChangePassword: changePassword,
		PasswordUser:   passwordUser,
	})
	register()
}

// parseVersion reads the release from the banner.
func parseVersion(cols []string) (dbmeta.VersionSet, error) {
	if len(cols) < 1 {
		return dbmeta.VersionSet{}, dbmeta.ErrInvalidVersion
	}
	_, rest, ok := strings.Cut(cols[0], "Databend Query v")
	if !ok {
		return dbmeta.VersionSet{}, dbmeta.ErrInvalidVersion
	}
	release, _, _ := strings.Cut(rest, "-")
	release, _, _ = strings.Cut(release, "(")
	v := dbmeta.ParseVersion(release)
	if v.Unknown {
		return dbmeta.VersionSet{}, dbmeta.ErrInvalidVersion
	}
	v.Raw = release
	var set dbmeta.VersionSet
	set.Set("", v)
	set.Display = "Databend " + release
	return set, nil
}

// passwordUser returns the user in the text of current_user(), which is the
// user and the host, each in single quotes: 'root'@'%'. ALTER USER takes the user
// alone. Databend writes an at sign in the name as %40 there and changes nothing
// else, so a name that really holds %40 reads the same as one with an at sign.
// changePassword names no user for a change of the own password, so that it
// cannot reach the wrong one.
func passwordUser(u dbmeta.User) string {
	i := strings.LastIndex(u.Name, "'@'")
	if i < 1 || u.Name[0] != '\'' {
		return u.Name
	}
	return strings.ReplaceAll(u.Name[1:i], "%40", "@")
}

// changePassword builds ALTER USER. Databend names a user with a string
// literal, and a backslash escapes the next character in one. USER() is the user
// of the session, and a change of the own password uses it.
func changePassword(c dbmeta.PasswordChange, _ dbmeta.Quoting) (string, error) {
	backslashes := dbmeta.Quoting{BackslashEscapes: sql.Null[bool]{V: true, Valid: true}}
	user := "USER()"
	if !c.Self {
		user = dbmeta.QuoteLiteral(c.User, backslashes)
	}
	return "ALTER USER " + user +
		" IDENTIFIED BY " + dbmeta.QuoteLiteral(c.Password, backslashes), nil
}
