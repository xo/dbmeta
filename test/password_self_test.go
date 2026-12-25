package test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// selfPassword is a user that changes its own password, on one product.
type selfPassword struct {
	name    string
	dialect dbmeta.Dialect
	driver  string
	env     string
	open    func(t *testing.T) *sql.DB
	// setup makes the user with the password startPassword, and teardown
	// removes it.
	setup, teardown []string
	// user is the name that the connection string takes, and want is the name
	// that PasswordUser must return.
	user, want string
	// dsn makes the connection string of the user. A nil one replaces the user
	// of a URL.
	dsn func(t *testing.T, base, user, password string) string
}

// startPassword is the password that the user has before the test changes it.
const startPassword = "Start-P4ss!x"

// selfPasswords is every product where the user of a plain change of password
// was wrong or was refused, and PostgreSQL, where it was right. See D337.
var selfPasswords = []selfPassword{
	{
		name: "postgres", dialect: dbmeta.PostgreSQL, driver: "pgx", env: "DBMETA_POSTGRES", open: func(t *testing.T) *sql.DB {
			t.Helper()
			return openAt(t, "pgx", dsnOf(t, "DBMETA_POSTGRES"))
		},
		setup:    []string{`CREATE ROLE dbmeta_self LOGIN PASSWORD '` + startPassword + `'`},
		teardown: []string{`DROP ROLE IF EXISTS dbmeta_self`},
		user:     "dbmeta_self", want: "dbmeta_self",
	},
	{
		name: "mysql", dialect: dbmeta.MySQL, driver: "mysql", env: "DBMETA_MYSQL", open: openMySQL,
		setup:    []string{`CREATE USER 'dbmeta_self'@'%' IDENTIFIED BY '` + startPassword + `'`},
		teardown: []string{`DROP USER IF EXISTS 'dbmeta_self'@'%'`},
		user:     "dbmeta_self", want: "dbmeta_self@%",
		dsn: func(t *testing.T, base, user, password string) string {
			t.Helper()
			return mysqlAt(t, base, user, password, "")
		},
	},
	{
		// The database user has the name of another login. The change must reach
		// the login of the connection and leave the other one alone.
		name: "sqlserver", dialect: dbmeta.SQLServer, driver: "sqlserver", env: "DBMETA_SQLSERVER", open: openSQLServer,
		setup: []string{
			`CREATE LOGIN dbmeta_other WITH PASSWORD = N'` + startPassword + `', CHECK_POLICY = OFF`,
			`CREATE LOGIN dbmeta_self WITH PASSWORD = N'` + startPassword + `', CHECK_POLICY = OFF`,
			`CREATE USER dbmeta_other FOR LOGIN dbmeta_self`,
			`GRANT ALTER ANY LOGIN TO dbmeta_self`,
		},
		teardown: []string{
			`IF DATABASE_PRINCIPAL_ID('dbmeta_other') IS NOT NULL DROP USER dbmeta_other`,
			`IF SUSER_ID('dbmeta_self') IS NOT NULL DROP LOGIN dbmeta_self`,
			`IF SUSER_ID('dbmeta_other') IS NOT NULL DROP LOGIN dbmeta_other`,
		},
		user: "dbmeta_self", want: "dbmeta_self",
	},
	{
		name: "vertica", dialect: dbmeta.Vertica, driver: "vertica", env: "DBMETA_VERTICA", open: openVertica,
		setup:    []string{`CREATE USER dbmeta_self IDENTIFIED BY '` + startPassword + `'`},
		teardown: []string{`DROP USER IF EXISTS dbmeta_self`},
		user:     "dbmeta_self", want: "dbmeta_self",
	},
	{
		name: "exasol", dialect: dbmeta.Exasol, driver: "exasol", env: "DBMETA_EXASOL", open: openExasol,
		setup: []string{
			`CREATE USER dbmeta_self IDENTIFIED BY "` + startPassword + `"`,
			`GRANT CREATE SESSION TO dbmeta_self`,
		},
		teardown: []string{`DROP USER IF EXISTS dbmeta_self`},
		user:     "DBMETA_SELF", want: "DBMETA_SELF",
	},
	{
		// A quote and an at sign in the name are what the text of current_user()
		// can be read wrongly for.
		name: "databend", dialect: dbmeta.Databend, driver: "databend", env: "DBMETA_DATABEND", open: openDatabend,
		setup: []string{
			`CREATE USER 'dbmeta@self' IDENTIFIED BY '` + startPassword + `'`,
		},
		teardown: []string{`DROP USER IF EXISTS 'dbmeta@self'`},
		user:     "dbmeta@self", want: "dbmeta@self",
	},
}

// TestAUserChangesItsOwnPassword does what a client does when a person changes a
// password and names no user. It logs in as an ordinary user, asks who that is,
// runs the statement as that user, and logs in with the new password.
func TestAUserChangesItsOwnPassword(t *testing.T) {
	for _, p := range selfPasswords {
		t.Run(p.name, func(t *testing.T) {
			base := dsnOf(t, p.env)
			admin := p.open(t)
			for _, stmt := range p.teardown {
				exec(t, admin, stmt)
			}
			t.Cleanup(func() {
				for _, stmt := range p.teardown {
					cleanup(t, admin, stmt)
				}
			})
			for _, stmt := range p.setup {
				exec(t, admin, stmt)
			}
			dsn := p.dsn
			if dsn == nil {
				dsn = replaceUser
			}
			ctx := t.Context()
			self := openAt(t, p.driver, dsn(t, base, p.user, startPassword))
			versions, err := p.dialect.Version(ctx, self)
			if err != nil {
				t.Fatalf("reading the version: %v", err)
			}
			m, err := dbmeta.New(p.dialect, versions)
			if err != nil {
				t.Fatalf("building the metadata: %v", err)
			}
			var user dbmeta.User
			for v, err := range dbmeta.CurrentUser.All(ctx, m, self, nil) {
				if err != nil {
					t.Fatalf("reading the current user: %v", err)
				}
				user = v
			}
			name, err := p.dialect.PasswordUser(user)
			if err != nil || name != p.want {
				t.Fatalf("expected the user %q from %+v, got %q, %v", p.want, user, name, err)
			}
			q, err := p.dialect.Quoting(ctx, self)
			if err != nil {
				t.Fatalf("reading the quoting state: %v", err)
			}
			const next = `Next-P4ss!'x\`
			change := dbmeta.PasswordChange{User: name, Password: next, Self: true, Versions: versions}
			if info, _ := p.dialect.Info(); info.OldPassword {
				// Without the old password the product refuses the change, which
				// is what the flag says. SQL Server accepts it here, because the
				// login holds ALTER ANY LOGIN.
				stmt, err := p.dialect.ChangePassword(change, q)
				if err != nil {
					t.Fatalf("building the statement: %v", err)
				}
				if p.dialect != dbmeta.SQLServer {
					if _, err := self.ExecContext(ctx, stmt); err == nil {
						t.Error("expected a refusal without the old password")
					}
				}
				change.Old = startPassword
			}
			stmt, err := p.dialect.ChangePassword(change, q)
			if err != nil {
				t.Fatalf("building the statement: %v", err)
			}
			if _, err := self.ExecContext(ctx, stmt); err != nil {
				t.Fatalf("changing its own password with %s: %v", strings.ReplaceAll(stmt, next, "..."), err)
			}
			if err := openAt(t, p.driver, dsn(t, base, p.user, next)).PingContext(ctx); err != nil {
				t.Errorf("logging in with the new password: %v", err)
			}
			if p.dialect == dbmeta.SQLServer {
				if err := openAt(t, p.driver, dsn(t, base, "dbmeta_other", startPassword)).PingContext(ctx); err != nil {
					t.Errorf("the change reached the login dbmeta_other: %v", err)
				}
			}
		})
	}
}

// TestArangoDBRefusesASemicolon checks why the model says that a client removes
// the semicolon at the end of a statement.
func TestArangoDBRefusesASemicolon(t *testing.T) {
	db := openArangoDB(t)
	info, ok := dbmeta.ArangoDB.Info()
	if !ok || info.Terminator != dbmeta.TerminatorStripped {
		t.Errorf("expected the terminator to be stripped, got %+v", info.Terminator)
	}
	for stmt, works := range map[string]bool{"RETURN 1": true, "RETURN 1;": false} {
		var n int
		if err := db.QueryRowContext(t.Context(), stmt).Scan(&n); (err == nil) != works {
			t.Errorf("%s: expected works=%v, got %v", stmt, works, err)
		}
	}
}
