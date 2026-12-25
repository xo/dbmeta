package all_test

import (
	"database/sql"
	"testing"

	"github.com/xo/dbmeta"
)

// TestPasswordUser checks the name that a change of the user's own password
// takes, from the current user as each product answers it, and the statement that
// it makes. TestAUserChangesItsOwnPassword in the test module proves them on
// servers. See D337.
func TestPasswordUser(t *testing.T) {
	t.Parallel()
	backslash := dbmeta.Quoting{BackslashEscapes: sql.Null[bool]{V: true, Valid: true}}
	var mariadb, mysql dbmeta.VersionSet
	mariadb.Set("mariadb", dbmeta.V(13, 1))
	mysql.Set("mysql", dbmeta.V(26, 10))
	for _, c := range []struct {
		name     string
		d        dbmeta.Dialect
		in       dbmeta.User
		versions dbmeta.VersionSet
		user     string
		stmt     string
	}{
		{
			"the login and not the database user", dbmeta.SQLServer,
			dbmeta.User{Name: "victim", Session: sql.Null[string]{V: "low", Valid: true}}, dbmeta.VersionSet{},
			"low", `ALTER LOGIN [low] WITH PASSWORD = N'new'`,
		},
		{
			"a user of MariaDB", dbmeta.MySQL, dbmeta.User{Name: "u@%"}, mariadb,
			"u@%", `SET PASSWORD = PASSWORD('new')`,
		},
		{
			"a user of MySQL", dbmeta.MySQL, dbmeta.User{Name: "u@%"}, mysql,
			"u@%", `ALTER USER 'u'@'%' IDENTIFIED BY 'new'`,
		},
		{
			"a user of Databend", dbmeta.Databend, dbmeta.User{Name: `'root'@'%'`}, dbmeta.VersionSet{},
			"root", `ALTER USER USER() IDENTIFIED BY 'new'`,
		},
		{
			"an at sign in Databend", dbmeta.Databend, dbmeta.User{Name: `'a%40b'@'%'`}, dbmeta.VersionSet{},
			"a@b", `ALTER USER USER() IDENTIFIED BY 'new'`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			user, err := c.d.PasswordUser(c.in)
			if err != nil || user != c.user {
				t.Fatalf("expected %q, got %q, %v", c.user, user, err)
			}
			stmt, err := c.d.ChangePassword(
				dbmeta.PasswordChange{User: user, Password: "new", Self: true, Versions: c.versions}, backslash)
			if err != nil || stmt != c.stmt {
				t.Errorf("expected %s, got %s, %v", c.stmt, stmt, err)
			}
		})
	}
	// SQL Server that did not say who logged in gives no name, and not the one of
	// the database user.
	if got, err := dbmeta.SQLServer.PasswordUser(dbmeta.User{Name: "dbo"}); err == nil {
		t.Errorf("expected an error without the login, got %q", got)
	}
}
