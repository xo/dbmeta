package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/xo/dbmeta"
	"github.com/xo/dbmeta/container"
)

// chinookFiles holds the SQL of the chinook fixture (D316). Each product has one
// file, and the directory holds the license of the upstream project.
//
//go:embed chinook/LICENSE chinook/postgres.sql chinook/sqlserver.sql chinook/oracle.sql chinook/mysql.sql chinook/sqlite3.sql chinook/duckdb.sql chinook/firebird.sql chinook/hana.sql
var chinookFiles embed.FS

// chinookSource names the file of a product, the statement that counts the
// rows, and what goes at the top of the file.
type chinookSource struct {
	file string
	// count is a query that returns the number of customers and the number of
	// invoices, so that a load is checked by what it left.
	count string
	// header is a statement that goes at the top of the file, such as the one
	// that chooses the schema on Oracle.
	header string
}

// chinookSources is every product that has the fixture. usql applies each file.
var chinookSources = map[dbmeta.Dialect]chinookSource{
	dbmeta.PostgreSQL: {
		file:  "chinook/postgres.sql",
		count: "SELECT (SELECT COUNT(*) FROM customer), (SELECT COUNT(*) FROM invoice)",
	},
	dbmeta.SQLServer: {
		file:  "chinook/sqlserver.sql",
		count: "SELECT (SELECT COUNT(*) FROM [Customer]), (SELECT COUNT(*) FROM [Invoice])",
	},
	dbmeta.Oracle: {
		file:   "chinook/oracle.sql",
		count:  "SELECT (SELECT COUNT(*) FROM chinook.Customer), (SELECT COUNT(*) FROM chinook.Invoice) FROM dual",
		header: "ALTER SESSION SET CURRENT_SCHEMA = chinook;\n",
	},
	dbmeta.MySQL: {
		file:  "chinook/mysql.sql",
		count: "SELECT (SELECT COUNT(*) FROM Customer), (SELECT COUNT(*) FROM Invoice)",
	},
	dbmeta.SQLite3: {
		file:  "chinook/sqlite3.sql",
		count: "SELECT (SELECT COUNT(*) FROM Customer), (SELECT COUNT(*) FROM Invoice)",
	},
	dbmeta.DuckDB: {
		file:  "chinook/duckdb.sql",
		count: "SELECT (SELECT COUNT(*) FROM customer), (SELECT COUNT(*) FROM invoice)",
	},
	dbmeta.Firebird: {
		file:  "chinook/firebird.sql",
		count: "SELECT (SELECT COUNT(*) FROM customer), (SELECT COUNT(*) FROM invoice) FROM rdb$database",
	},
	dbmeta.HANA: {
		file:   "chinook/hana.sql",
		header: "SET SCHEMA chinook;\n",
		count:  "SELECT (SELECT COUNT(*) FROM chinook.customer), (SELECT COUNT(*) FROM chinook.invoice) FROM dummy",
	},
}

// chinookDatabase is the name of the database that the fixture makes.
const chinookDatabase = "chinook"

// The number of customers and of invoices that the upstream scripts load.
const (
	chinookCustomers = 59
	chinookInvoices  = 412
)

// doChinook drops the database chinook and builds it again from the embedded
// SQL, so that two runs leave the same rows. It touches that database and
// nothing else. usql applies the file, as it does for northwind.
func doChinook(ctx context.Context, r runner, t target) error {
	src, ok := chinookSources[t.Dialect]
	if !ok || (t.Kind != kindContainer && t.Kind != kindEmbedded) {
		return fmt.Errorf("the chinook fixture is not written for %s", t.Name)
	}
	if t.Kind == kindContainer && !r.running(ctx, t.Name) {
		return fmt.Errorf("it is not running. Start it with: dbrun start %s", t.Name)
	}
	if _, err := exec.LookPath("usql"); err != nil {
		return errors.New("usql is not on the path")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if err := chinookPrepare(ctx, t); err != nil {
		return err
	}
	target, err := fixtureURL(t, chinookDatabase)
	if err != nil {
		return err
	}
	b, err := chinookFiles.ReadFile(src.file)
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
	var customers, invoices int
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if _, err := fmt.Sscanf(lines[len(lines)-1], "%d|%d", &customers, &invoices); err != nil {
		return fmt.Errorf("reading the count %q: %w", out, err)
	}
	if customers != chinookCustomers || invoices != chinookInvoices {
		return fmt.Errorf("the fixture has %d customers and %d invoices, and upstream has %d and %d",
			customers, invoices, chinookCustomers, chinookInvoices)
	}
	where := "the database " + chinookDatabase
	if t.Kind == kindEmbedded {
		where = "the file " + fixtureFile(t, chinookDatabase)
	}
	fmt.Printf("  %-*s chinook: %d customers and %d invoices, in %s\n", nameWidth(), t.Name, customers, invoices, where)
	return nil
}

// chinookPrepare removes what an earlier run made and makes what the file
// expects to find.
func chinookPrepare(ctx context.Context, t target) error {
	dsn := t.connectDSN()
	switch t.Dialect {
	case dbmeta.PostgreSQL:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + chinookDatabase + "' AND pid <> pg_backend_pid()",
			"DROP DATABASE IF EXISTS " + chinookDatabase,
			"CREATE DATABASE " + chinookDatabase,
		})
	case dbmeta.Oracle:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"BEGIN EXECUTE IMMEDIATE 'DROP USER " + chinookDatabase + " CASCADE'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -1918 THEN RAISE; END IF; END;",
			fmt.Sprintf(`CREATE USER %s IDENTIFIED BY "%s"`, chinookDatabase, container.Password),
			"GRANT CREATE SESSION, CREATE TABLE, CREATE VIEW, UNLIMITED TABLESPACE TO " + chinookDatabase,
		})
	case dbmeta.MySQL:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"DROP DATABASE IF EXISTS " + chinookDatabase,
			"CREATE DATABASE " + chinookDatabase + " CHARACTER SET utf8mb4",
		})
	case dbmeta.SQLServer:
		return runSteps(ctx, dsn, dialectDriver(t), []string{
			"IF DB_ID('" + chinookDatabase + "') IS NOT NULL BEGIN ALTER DATABASE [" + chinookDatabase +
				"] SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE [" + chinookDatabase + "]; END",
			"CREATE DATABASE [" + chinookDatabase + "]",
		})
	case dbmeta.Firebird:
		return firebirdChinookPrepare(ctx, t)
	case dbmeta.HANA:
		// The first drop fails when there is no schema, which is not a fault.
		_ = runSteps(ctx, dsn, dialectDriver(t), []string{"DROP SCHEMA " + chinookDatabase + " CASCADE"})
		return runSteps(ctx, dsn, dialectDriver(t), []string{"CREATE SCHEMA " + chinookDatabase})
	case dbmeta.SQLite3, dbmeta.DuckDB:
		// An embedded database is a file, and the fixture owns a file of its
		// own, so that a run leaves nothing of the one before.
		file := fixtureFile(t, chinookDatabase)
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing %s: %w", file, err)
		}
	}
	return nil
}

// chinookCreate matches the statements of the Firebird file that make a table.
var chinookCreate = regexp.MustCompile(`(?im)^create\s+table\s+(\w+)`)

// firebirdChinookPrepare drops the tables that the file makes. Firebird has no
// schemas, so the fixture shares the database with everything else in it and
// drops nothing but its own tables. The tables go in the opposite order of
// their creation, which puts a child before its parent.
func firebirdChinookPrepare(ctx context.Context, t target) error {
	src := chinookSources[t.Dialect]
	b, err := chinookFiles.ReadFile(src.file)
	if err != nil {
		return fmt.Errorf("reading %s: %w", src.file, err)
	}
	var steps []string
	for _, m := range chinookCreate.FindAllStringSubmatch(string(b), -1) {
		steps = append(steps, "DROP TABLE "+m[1])
	}
	slices.Reverse(steps)
	return dropEach(ctx, t, steps)
}
