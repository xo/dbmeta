package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/container"
)

// booktestFiles holds the SQL of the booktest fixture (D317). Each product has
// one file, and each file names the dbtpl example that it comes from.
//
//go:embed booktest/postgres.sql booktest/mysql.sql booktest/sqlserver.sql booktest/oracle.sql booktest/sqlite3.sql booktest/duckdb.sql booktest/hana.sql booktest/firebird.sql
var booktestFiles embed.FS

// booktestSource names the file of a product, and what goes at the top of it.
type booktestSource struct {
	file string
	// header is a statement that goes at the top of the file, such as the one
	// that chooses the schema on Oracle.
	header string
	// count is a query that returns the number of authors and the number of
	// books, so that a load is checked by what it left.
	count string
}

// booktestSources is every product that has the fixture. usql applies each
// file. MariaDB reads the MySQL file.
var booktestSources = map[dbmeta.Dialect]booktestSource{
	dbmeta.PostgreSQL: {
		file:  "booktest/postgres.sql",
		count: "SELECT (SELECT COUNT(*) FROM authors), (SELECT COUNT(*) FROM books)",
	},
	dbmeta.SQLServer: {
		file:  "booktest/sqlserver.sql",
		count: "SELECT (SELECT COUNT(*) FROM authors), (SELECT COUNT(*) FROM books)",
	},
	dbmeta.Oracle: {
		file:   "booktest/oracle.sql",
		header: "ALTER SESSION SET CURRENT_SCHEMA = booktest;\n",
		count:  "SELECT (SELECT COUNT(*) FROM booktest.authors), (SELECT COUNT(*) FROM booktest.books) FROM dual",
	},
	dbmeta.MySQL: {
		file:  "booktest/mysql.sql",
		count: "SELECT (SELECT COUNT(*) FROM authors), (SELECT COUNT(*) FROM books)",
	},
	dbmeta.SQLite3: {
		file:  "booktest/sqlite3.sql",
		count: "SELECT (SELECT COUNT(*) FROM authors), (SELECT COUNT(*) FROM books)",
	},
	dbmeta.DuckDB: {
		file:  "booktest/duckdb.sql",
		count: "SELECT (SELECT COUNT(*) FROM authors), (SELECT COUNT(*) FROM books)",
	},
	dbmeta.Firebird: {
		file:  "booktest/firebird.sql",
		count: "SELECT (SELECT COUNT(*) FROM authors), (SELECT COUNT(*) FROM books) FROM rdb$database",
	},
	dbmeta.HANA: {
		file:   "booktest/hana.sql",
		header: "SET SCHEMA booktest;\n",
		count:  "SELECT (SELECT COUNT(*) FROM booktest.authors), (SELECT COUNT(*) FROM booktest.books) FROM dummy",
	},
}

// booktestDatabase is the name of the database that the fixture makes.
const booktestDatabase = "booktest"

// doBooktest drops the database booktest and builds it again from the embedded
// SQL, so that two runs leave the same result. It touches that database and
// nothing else. usql applies the file, as it does for chinook. The tables stay
// empty, because the program that reads them inserts its own rows.
func doBooktest(ctx context.Context, r runner, t target) error {
	src, ok := booktestSources[t.Dialect]
	if !ok || (t.Kind != kindContainer && t.Kind != kindEmbedded) {
		return fmt.Errorf("the booktest fixture is not written for %s", t.Name)
	}
	if t.Kind == kindContainer && !r.running(ctx, t.Name) {
		return fmt.Errorf("it is not running. Start it with: dbrun start %s", t.Name)
	}
	if _, err := exec.LookPath("usql"); err != nil {
		return errors.New("usql is not on the path")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err := booktestPrepare(ctx, t); err != nil {
		return err
	}
	target, err := fixtureURL(t, booktestDatabase)
	if err != nil {
		return err
	}
	b, err := booktestFiles.ReadFile(src.file)
	if err != nil {
		return fmt.Errorf("reading %s: %w", src.file, err)
	}
	stderr, err := usqlScript(ctx, target, src.header+string(b))
	if err != nil {
		return fmt.Errorf("applying %s: %w", src.file, err)
	}
	if strings.TrimSpace(stderr) != "" {
		return fmt.Errorf("applying %s: usql reported an error\n%s", src.file, firstLines(stderr, 12))
	}
	out, err := usqlOutput(ctx, target, src.count)
	if err != nil {
		return fmt.Errorf("counting the rows: %w", err)
	}
	var authors, books int
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if _, err := fmt.Sscanf(lines[len(lines)-1], "%d|%d", &authors, &books); err != nil {
		return fmt.Errorf("reading the count %q: %w", out, err)
	}
	if authors != 0 || books != 0 {
		return fmt.Errorf("the fixture has %d authors and %d books, and it must have none", authors, books)
	}
	where := "the database " + booktestDatabase
	switch {
	case t.Kind == kindEmbedded:
		where = "the file " + fixtureFile(t, booktestDatabase)
	case t.Dialect == dbmeta.Oracle:
		where = "the user " + booktestDatabase
	case t.Dialect == dbmeta.HANA:
		where = "the schema " + booktestDatabase
	case t.Dialect == dbmeta.Firebird:
		where = "the tables of the database"
	}
	fmt.Printf("  %-*s booktest: empty authors and books, in %s\n", nameWidth(), t.Name, where)
	return nil
}

// booktestPrepare removes what an earlier run made and makes what the file
// expects to find.
func booktestPrepare(ctx context.Context, t target) error {
	dsn := t.connectDSN()
	switch t.Dialect {
	case dbmeta.PostgreSQL:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + booktestDatabase + "' AND pid <> pg_backend_pid()",
			"DROP DATABASE IF EXISTS " + booktestDatabase,
			"CREATE DATABASE " + booktestDatabase,
		})
	case dbmeta.Oracle:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"BEGIN EXECUTE IMMEDIATE 'DROP USER " + booktestDatabase + " CASCADE'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -1918 THEN RAISE; END IF; END;",
			fmt.Sprintf(`CREATE USER %s IDENTIFIED BY "%s"`, booktestDatabase, container.Password),
			"GRANT CREATE SESSION, CREATE TABLE, CREATE VIEW, CREATE PROCEDURE, UNLIMITED TABLESPACE TO " + booktestDatabase,
		})
	case dbmeta.MySQL:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"DROP DATABASE IF EXISTS " + booktestDatabase,
			"CREATE DATABASE " + booktestDatabase + " CHARACTER SET utf8mb4",
		})
	case dbmeta.SQLServer:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"IF DB_ID('" + booktestDatabase + "') IS NOT NULL BEGIN ALTER DATABASE [" + booktestDatabase +
				"] SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE [" + booktestDatabase + "]; END",
			"CREATE DATABASE [" + booktestDatabase + "]",
		})
	case dbmeta.Firebird:
		// Firebird has no schemas, so the fixture shares the database with
		// everything else in it and drops only its own tables, the child first.
		return dropEach(ctx, t, []string{"DROP TABLE books", "DROP TABLE authors", "DROP FUNCTION say_hello"})
	case dbmeta.HANA:
		// The first drop fails when there is no schema, which is not a fault.
		_ = runSteps(ctx, dsn, dialectDriver(t), []string{"DROP SCHEMA " + booktestDatabase + " CASCADE"})
		return runSteps(ctx, dsn, dialectDriver(t), []string{"CREATE SCHEMA " + booktestDatabase})
	case dbmeta.SQLite3, dbmeta.DuckDB:
		// An embedded database is a file, and the fixture owns a file of its
		// own, so that a run leaves nothing of the one before.
		file := fixtureFile(t, booktestDatabase)
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing %s: %w", file, err)
		}
	}
	return nil
}
