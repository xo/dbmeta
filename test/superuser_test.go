package test

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// superuserTarget is a product, an administrator, and the statements that make a
// user with no power over the server.
type superuserTarget struct {
	dialect dbmeta.Dialect
	driver  string
	env     string
	// make creates the plain user, and drop removes it. A product with no
	// statement for one has the administrator checked alone.
	make, drop []string
	// dsn turns the DSN of the administrator into the one of the plain user.
	dsn func(admin string) string
}

var superuserTargets = []superuserTarget{
	{
		dialect: dbmeta.PostgreSQL, driver: "pgx", env: "DBMETA_POSTGRES",
		make: []string{"CREATE ROLE dbm_plain LOGIN PASSWORD 'x'"}, drop: []string{"DROP ROLE IF EXISTS dbm_plain"},
		dsn: func(admin string) string { return swapUserinfo(admin, "dbm_plain:x") },
	},
	{
		dialect: dbmeta.CockroachDB, driver: "pgx", env: "DBMETA_COCKROACHDB",
		make: []string{"CREATE USER dbm_plain WITH PASSWORD 'x'"}, drop: []string{"DROP USER IF EXISTS dbm_plain"},
		dsn: func(admin string) string { return swapUserinfo(admin, "dbm_plain:x") },
	},
	{dialect: dbmeta.CrateDB, driver: "pgx", env: "DBMETA_CRATEDB"},
	{
		dialect: dbmeta.MySQL, driver: "mysql", env: "DBMETA_MYSQL",
		make: []string{"CREATE USER 'dbm_plain'@'%' IDENTIFIED BY 'x'"}, drop: []string{"DROP USER IF EXISTS 'dbm_plain'@'%'"},
		dsn: func(admin string) string {
			_, rest, _ := strings.Cut(admin, "@")
			return "dbm_plain:x@" + rest
		},
	},
	{
		dialect: dbmeta.SQLServer, driver: "sqlserver", env: "DBMETA_SQLSERVER",
		make: []string{"CREATE LOGIN dbm_plain WITH PASSWORD = 'P4ssw0rd!xyz', CHECK_POLICY = OFF"}, drop: []string{"DROP LOGIN dbm_plain"},
		dsn: func(admin string) string { return swapUserinfo(admin, "dbm_plain:P4ssw0rd%21xyz") },
	},
	{
		dialect: dbmeta.Oracle, driver: "oracle", env: "DBMETA_ORACLE",
		make: []string{"CREATE USER dbm_plain IDENTIFIED BY x", "GRANT CREATE SESSION TO dbm_plain"}, drop: []string{"DROP USER dbm_plain"},
		dsn: func(admin string) string { return swapUserinfo(admin, "dbm_plain:x") },
	},
}

// replaceUser swaps the user and the password of a URL.
func swapUserinfo(dsn, userinfo string) string {
	scheme, rest, _ := strings.Cut(dsn, "://")
	_, rest, _ = strings.Cut(rest, "@")
	return scheme + "://" + userinfo + "@" + rest
}

// TestSuperuserQueryIsMeasured runs the statement of each product as its
// administrator and as a user with no power, and holds the model to true and
// false (D309).
func TestSuperuserQueryIsMeasured(t *testing.T) {
	for _, tg := range superuserTargets {
		t.Run(string(tg.dialect), func(t *testing.T) {
			dsn := os.Getenv(tg.env)
			if dsn == "" {
				t.Skipf("set %s to run against a server", tg.env)
			}
			query, ok := tg.dialect.SuperuserQuery()
			if !ok {
				t.Fatalf("the model has no superuser statement")
			}
			admin := openAt(t, tg.driver, dsn)
			if got := readSuperuser(t, tg.dialect, admin, query); !got {
				t.Errorf("the administrator is not a superuser")
			}
			if tg.make == nil {
				return
			}
			for _, q := range tg.drop {
				admin.ExecContext(t.Context(), q) //nolint:errcheck // what an earlier run left is not a fault
			}
			for _, q := range tg.make {
				if _, err := admin.ExecContext(t.Context(), q); err != nil {
					t.Fatalf("making the plain user: %v\n%s", err, q)
				}
			}
			t.Cleanup(func() {
				for _, q := range tg.drop {
					if _, err := admin.ExecContext(context.WithoutCancel(t.Context()), q); err != nil {
						t.Errorf("removing the plain user: %v", err)
					}
				}
			})
			plain := openAt(t, tg.driver, tg.dsn(dsn))
			if got := readSuperuser(t, tg.dialect, plain, query); got {
				t.Errorf("the plain user is a superuser")
			}
		})
	}
}

func readSuperuser(t *testing.T, d dbmeta.Dialect, db *sql.DB, query string) bool {
	t.Helper()
	var col sql.NullString
	if err := db.QueryRowContext(t.Context(), query).Scan(&col); err != nil {
		t.Fatalf("running the statement: %v\n%s", err, query)
	}
	got, err := d.ParseSuperuser(col.String)
	if err != nil {
		t.Fatalf("reading %q: %v", col.String, err)
	}
	return got
}

// TestVersionNumMatchesTheServer compares the integer form of the version with
// the one that a server reports as server_version_num (D309).
func TestVersionNumMatchesTheServer(t *testing.T) {
	for _, tg := range []struct {
		dialect dbmeta.Dialect
		env     string
	}{
		{dbmeta.PostgreSQL, "DBMETA_POSTGRES"},
		{dbmeta.CockroachDB, "DBMETA_COCKROACHDB"},
		{dbmeta.CrateDB, "DBMETA_CRATEDB"},
	} {
		t.Run(string(tg.dialect), func(t *testing.T) {
			dsn := os.Getenv(tg.env)
			if dsn == "" {
				t.Skipf("set %s to run against a server", tg.env)
			}
			db := openAt(t, "pgx", dsn)
			versions, err := tg.dialect.Version(t.Context(), db)
			if err != nil {
				t.Fatalf("reading the version: %v", err)
			}
			var want string
			if err := db.QueryRowContext(t.Context(), "SHOW server_version_num").Scan(&want); err != nil {
				t.Fatalf("reading server_version_num: %v", err)
			}
			got, ok := tg.dialect.VersionNum(versions)
			if !ok || got != atoi(want) {
				t.Errorf("expected %s, got %d, %v for %s", want, got, ok, versions)
			}
		})
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
