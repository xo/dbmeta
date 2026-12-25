package test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// plainWord is the only shape of word that a probe writes into a statement.
var plainWord = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_$#]*$`)

// reservedProbe measures [dbmeta.Dialect.Reserved] against a real server.
//
// A word is reserved for this purpose when the server refuses it as the bare
// name of a column, so the probe creates a table with a column of that name
// and sees whether the statement runs. That is the truth that a client needs.
// The list that the server publishes, where it has one, is read as well and
// compared with the probe. See D329.
type reservedProbe struct {
	dialect dbmeta.Dialect

	// words reads every keyword that the server knows, which are the words to
	// probe.
	words func(ctx context.Context, db *sql.DB) ([]string, error)
	// listed reads the words that the server says are reserved. Nil when the
	// server publishes no such list.
	listed func(ctx context.Context, db *sql.DB) ([]string, error)
	// setup holds statements that run first on the connection that probes.
	setup []string
	// create writes the statement that makes a table with one column named
	// word, and drop writes the one that removes it.
	create func(word string) string
	drop   func(word string) string

	// quick writes a cheap query that uses the word as a name. A word that it
	// accepts is accepted as a column without the table, and a word that it
	// refuses goes on to the table. It is nil for a product where a table is
	// cheap. DBMETA_RESERVED_NOQUICK turns it off. Firebird commits every DDL statement to disk, which costs a third
	// of a second, and a select costs nothing.
	quick func(word string) string

	// elsewhere holds the words that [dbmeta.Dialect.Reserved] answers true
	// for, because another release or the other product of the dialect
	// reserves them, and that this server accepts. The reason is the value.
	elsewhere map[string]string
}

// run probes every keyword and compares the answer with the dialect.
func (p reservedProbe) run(t *testing.T, db *sql.DB, release string) {
	t.Helper()
	ctx := t.Context()
	words, err := p.words(ctx, db)
	if err != nil {
		t.Fatalf("reading the keywords: %v", err)
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("taking a connection: %v", err)
	}
	defer conn.Close()
	for _, q := range p.setup {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			t.Fatalf("running %s: %v", q, err)
		}
	}

	var refused, accepted []string
	for _, w := range words {
		if !plainWord.MatchString(w) {
			continue
		}
		if p.quick != nil && os.Getenv("DBMETA_RESERVED_NOQUICK") == "" {
			if quickAccepts(ctx, conn, p.quick(w)) {
				accepted = append(accepted, strings.ToUpper(w))
				continue
			}
		}
		if _, err := conn.ExecContext(ctx, p.create(w)); err != nil {
			refused = append(refused, strings.ToUpper(w))
			continue
		}
		accepted = append(accepted, strings.ToUpper(w))
		if _, err := conn.ExecContext(ctx, p.drop(w)); err != nil {
			t.Fatalf("dropping the table of %s: %v", w, err)
		}
	}
	slices.Sort(refused)
	slices.Sort(accepted)
	refused, accepted = slices.Compact(refused), slices.Compact(accepted)
	t.Logf("%s %s: %d keywords, %d refused as a column, %d accepted", p.dialect, release, len(words), len(refused), len(accepted))
	if path := os.Getenv("DBMETA_RESERVED_DUMP"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatalf("opening %s: %v", path, err)
		}
		_, _ = fmt.Fprintf(f, "%s %s\n%s\n", p.dialect, release, strings.Join(refused, " "))
		if err := f.Close(); err != nil {
			t.Fatalf("closing %s: %v", path, err)
		}
	}

	for _, w := range refused {
		if !p.dialect.Reserved(w) {
			t.Errorf("%s: %s is refused as a column and Reserved says false", release, w)
		}
	}
	for _, w := range accepted {
		if p.dialect.Reserved(w) && p.elsewhere[w] == "" {
			t.Errorf("%s: %s is accepted as a column and Reserved says true", release, w)
		}
	}
	if p.listed == nil {
		return
	}
	list, err := p.listed(ctx, db)
	if err != nil {
		t.Fatalf("reading the reserved list: %v", err)
	}
	for _, w := range list {
		w = strings.ToUpper(w)
		// Oracle lists the operators, such as + and (, as reserved words.
		if !plainWord.MatchString(w) {
			continue
		}
		if !p.dialect.Reserved(w) {
			t.Errorf("%s: the server lists %s as reserved and Reserved says false", release, w)
		}
	}
}

// elsewhere makes the map of reservedProbe.elsewhere from lists of words.
func elsewhere(reason string, lists ...[]string) map[string]string {
	m := make(map[string]string)
	for _, l := range lists {
		for _, w := range l {
			m[w] = reason
		}
	}
	return m
}

// column reads the first column of every row of query as words.
func column(ctx context.Context, db *sql.DB, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("running %s: %w", query, err)
	}
	defer rows.Close()
	var words []string
	for rows.Next() {
		var w sql.NullString
		if err := rows.Scan(&w); err != nil {
			return nil, fmt.Errorf("scanning %s: %w", query, err)
		}
		if w.Valid {
			words = append(words, strings.TrimSpace(w.String))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", query, err)
	}
	return words, nil
}

// TestReservedPostgreSQL compares the list with pg_get_keywords and with the
// words that CREATE TABLE refuses. The categories R and T are reserved. T is
// a word that can be a function or a type, and PostgreSQL refuses it as a
// column name too. C and U are accepted.
func TestReservedPostgreSQL(t *testing.T) {
	db := open(t)
	var release string
	if err := db.QueryRowContext(t.Context(), `show server_version`).Scan(&release); err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	reservedProbe{
		dialect: dbmeta.PostgreSQL,
		words: func(ctx context.Context, db *sql.DB) ([]string, error) {
			return column(ctx, db, `select word from pg_get_keywords()`)
		},
		listed: func(ctx context.Context, db *sql.DB) ([]string, error) {
			return column(ctx, db, `select word from pg_get_keywords() where catcode in ('R', 'T')`)
		},
		create: func(w string) string { return fmt.Sprintf("create temp table dbmeta_rw (%s int)", w) },
		drop:   func(string) string { return "drop table dbmeta_rw" },
	}.run(t, db, release)
}

// sqliteKeywords is the keyword list of https://www.sqlite.org/lang_keywords.html,
// read on 2026-12-12. PRAGMA keyword_list gives the same words from the
// library, but neither driver compiles that pragma in. A word that the page
// does not name is not probed.
const sqliteKeywords = `ABORT ACTION ADD AFTER ALL ALTER ALWAYS ANALYZE AND AS ASC ATTACH AUTOINCREMENT
BEFORE BEGIN BETWEEN BY CASCADE CASE CAST CHECK COLLATE COLUMN COMMIT CONFLICT CONSTRAINT CREATE CROSS
CURRENT CURRENT_DATE CURRENT_TIME CURRENT_TIMESTAMP DATABASE DEFAULT DEFERRABLE DEFERRED DELETE DESC
DETACH DISTINCT DO DROP EACH ELSE END ESCAPE EXCEPT EXCLUDE EXCLUSIVE EXISTS EXPLAIN FAIL FILTER FIRST
FOLLOWING FOR FOREIGN FROM FULL GENERATED GLOB GROUP GROUPS HAVING IF IGNORE IMMEDIATE IN INDEX INDEXED
INITIALLY INNER INSERT INSTEAD INTERSECT INTO IS ISNULL JOIN KEY LAST LEFT LIKE LIMIT MATCH MATERIALIZED
NATURAL NO NOT NOTHING NOTNULL NULL NULLS OF OFFSET ON OR ORDER OTHERS OUTER OVER PARTITION PLAN PRAGMA
PRECEDING PRIMARY QUERY RAISE RANGE RECURSIVE REFERENCES REGEXP REINDEX RELEASE RENAME REPLACE RESTRICT
RETURNING RIGHT ROLLBACK ROW ROWS SAVEPOINT SELECT SET TABLE TEMP TEMPORARY THEN TIES TO TRANSACTION
TRIGGER UNBOUNDED UNION UNIQUE UPDATE USING VACUUM VALUES VIEW VIRTUAL WHEN WHERE WINDOW WITH WITHOUT`

// TestReservedSQLite probes the keywords of the SQLite documentation. SQLite lets
// many keywords stand as a column name, because the parser falls back to an
// identifier for them, so only a few are refused. It runs on both drivers,
// which link different SQLite releases.
func TestReservedSQLite(t *testing.T) {
	for _, driver := range sqliteDrivers {
		t.Run(driver, func(t *testing.T) {
			db := openSQLiteWith(t, driver)
			var release string
			if err := db.QueryRowContext(t.Context(), `select sqlite_version()`).Scan(&release); err != nil {
				t.Fatalf("reading the version: %v", err)
			}
			reservedProbe{
				dialect: dbmeta.SQLite3,
				words: func(_ context.Context, _ *sql.DB) ([]string, error) {
					return strings.Fields(sqliteKeywords), nil
				},
				create: func(w string) string { return fmt.Sprintf("create temp table dbmeta_rw (%s int)", w) },
				drop:   func(string) string { return "drop table dbmeta_rw" },
			}.run(t, db, driver+" "+release)
		})
	}
}

// mysqlOnly are the words that MySQL 9.7 reserves and MariaDB 10.11 and 11.8
// accept as a column. mariaDBOnly are the words that either MariaDB release
// reserves and MySQL 9.7 accepts, and TO_DATE, which only MariaDB 13.0
// reserves. The list holds both, so the other product accepts each word.
// See D329.
var (
	mysqlOnly = strings.Fields(`CUBE CUME_DIST DATABASE DENSE_RANK EMPTY EXTERNAL FIRST_VALUE FUNCTION GENERATED GET GROUPING GROUPS
IO_AFTER_GTIDS IO_BEFORE_GTIDS JSON_TABLE LAG LAST_VALUE LATERAL LEAD LIBRARY NTH_VALUE NTILE OF
OPTIMIZER_COSTS OPTION PERCENT_RANK QUALIFY RANK ROW ROW_NUMBER SCHEMA STORED SYSTEM TABLESAMPLE VIRTUAL WINDOW`)
	mariaDBOnly = strings.Fields(`CURRENT_ROLE DELETE_DOMAIN_ID DO_DOMAIN_IDS IGNORE_DOMAIN_IDS MASTER_DEMOTE_TO_REPLICA
MASTER_DEMOTE_TO_SLAVE MASTER_SSL_VERIFY_SERVER_CERT OFFSET PAGE_CHECKSUM PARSE_VCOL_EXPR PORTION
REF_SYSTEM_ID RETURNING SQL_AFTER_GTIDS SQL_BEFORE_GTIDS STATS_AUTO_RECALC STATS_PERSISTENT
STATS_SAMPLE_PAGES TO_DATE VECTOR`)
)

// TestReservedMySQL compares the list with information_schema.KEYWORDS, whose
// RESERVED column is 1 for a word that needs quoting, and with the words that
// CREATE TABLE refuses. MySQL and MariaDB share the dialect and the list, so
// each reserves words that the other accepts. See elsewhere.
func TestReservedMySQL(t *testing.T) {
	db := openMySQL(t)
	var release, comment string
	if err := db.QueryRowContext(t.Context(), `select version(), @@version_comment`).Scan(&release, &comment); err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	reservedProbe{
		dialect:   dbmeta.MySQL,
		elsewhere: elsewhere("the other product reserves it", mysqlOnly, mariaDBOnly),
		// The connection names no database, and a temporary table needs one.
		// The table is never stored, so the schema is not changed.
		setup: []string{"use mysql"},
		words: func(ctx context.Context, db *sql.DB) ([]string, error) {
			return column(ctx, db, "select word from information_schema.KEYWORDS")
		},
		listed: func(ctx context.Context, db *sql.DB) ([]string, error) {
			// MariaDB lists the words and has no RESERVED column.
			var n int
			err := db.QueryRowContext(ctx, `select count(*) from information_schema.columns
				where table_schema = 'information_schema' and table_name = 'KEYWORDS' and column_name = 'RESERVED'`).Scan(&n)
			if err != nil || n == 0 {
				return nil, err
			}
			return column(ctx, db, "select word from information_schema.KEYWORDS where reserved = 1")
		},
		create: func(w string) string { return fmt.Sprintf("create temporary table dbmeta_rw (%s int)", w) },
		drop:   func(string) string { return "drop temporary table dbmeta_rw" },
	}.run(t, db, release)
}

// TestReservedFirebird compares the list with RDB$KEYWORDS, whose
// RDB$KEYWORD_RESERVED column is true for a word that needs quoting, and with
// the words that CREATE TABLE refuses. RDB$KEYWORDS arrived in Firebird 5.0.
// Firebird 3.0 and 4.0 have no such table, so they probe the words of
// testdata/firebird_candidates.txt. It holds every word in upper case that
// appears as a string in the engine library of 3.0 and 4.0, and every word of
// RDB$KEYWORDS of 5.0, because the library does not show some of them, such as
// MIN and VALUE. A probe tells which ones the server refuses. See D329.
func TestReservedFirebird(t *testing.T) {
	db := openFirebird(t)
	var release string
	if err := db.QueryRowContext(t.Context(), `select rdb$get_context('SYSTEM', 'ENGINE_VERSION') from rdb$database`).Scan(&release); err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	var hasKeywords int
	if err := db.QueryRowContext(t.Context(), `select count(*) from rdb$relations where rdb$relation_name = 'RDB$KEYWORDS'`).Scan(&hasKeywords); err != nil {
		t.Fatalf("looking for RDB$KEYWORDS: %v", err)
	}
	p := reservedProbe{
		dialect: dbmeta.Firebird,
		// Firebird 4.0 and 5.0 reserved these words, and an older release accepts
		// them. No release refuses COMMENT and SCHEMA, and RDB$KEYWORDS of 5.0
		// says that they are reserved.
		elsewhere: elsewhere("reserved from Firebird 4.0 or 5.0", strings.Fields(`BINARY DECFLOAT INT128 LATERAL LOCAL
			PUBLICATION RESETTING TIMEZONE_HOUR TIMEZONE_MINUTE UNBOUNDED VARBINARY WINDOW WITHOUT
			RDB$ERROR RDB$GET_CONTEXT RDB$GET_TRANSACTION_CN RDB$ROLE_IN_USE RDB$SET_CONTEXT
			RDB$SYSTEM_PRIVILEGE RDB$RESET_CONTEXT COMMENT SCHEMA`)),
		words: func(ctx context.Context, db *sql.DB) ([]string, error) {
			if hasKeywords > 0 {
				return column(ctx, db, `select trim(rdb$keyword_name) from rdb$keywords`)
			}
			data, err := os.ReadFile("testdata/firebird_candidates.txt")
			if err != nil {
				return nil, fmt.Errorf("reading the candidates: %w", err)
			}
			return strings.Fields(string(data)), nil
		},
		quick:  func(w string) string { return fmt.Sprintf("select 1 as %s from rdb$database", w) },
		create: func(w string) string { return fmt.Sprintf("create table dbmeta_rw (%s integer)", w) },
		drop:   func(string) string { return "drop table dbmeta_rw" },
	}
	if hasKeywords > 0 {
		p.listed = func(ctx context.Context, db *sql.DB) ([]string, error) {
			return column(ctx, db, `select trim(rdb$keyword_name) from rdb$keywords where rdb$keyword_reserved`)
		}
	}
	p.run(t, db, release)
}

// TestReservedOracle compares the list with V$RESERVED_WORDS, whose RESERVED
// column is Y for a word that needs quoting, and with the words that CREATE
// TABLE refuses. Reading V$RESERVED_WORDS needs a privilege, so the
// connection is the administrator of the server.
func TestReservedOracle(t *testing.T) {
	db := openOracle(t)
	var release string
	if err := db.QueryRowContext(t.Context(), `select version_full from product_component_version`).Scan(&release); err != nil {
		if err := db.QueryRowContext(t.Context(), `select version from product_component_version`).Scan(&release); err != nil {
			t.Fatalf("reading the version: %v", err)
		}
	}
	reservedProbe{
		dialect: dbmeta.Oracle,
		// 11g refuses PRIVILEGES and accepts EXCEPT, and 21c does the opposite.
		elsewhere: elsewhere("another release reserves it", []string{"EXCEPT", "PRIVILEGES"}),
		words: func(ctx context.Context, db *sql.DB) ([]string, error) {
			return column(ctx, db, `select keyword from v$reserved_words`)
		},
		listed: func(ctx context.Context, db *sql.DB) ([]string, error) {
			return column(ctx, db, `select keyword from v$reserved_words where reserved = 'Y'`)
		},
		quick:  func(w string) string { return fmt.Sprintf("select 1 as %s from dual", w) },
		create: func(w string) string { return fmt.Sprintf("create table dbmeta_rw (%s number)", w) },
		drop:   func(string) string { return "drop table dbmeta_rw purge" },
	}.run(t, db, release)
}

// TestReservedSQLServer probes the words of testdata/sqlserver_candidates.txt.
// SQL Server has no catalog that lists its keywords. The file holds the
// Transact-SQL reserved keywords and the ODBC reserved keywords of
// https://learn.microsoft.com/en-us/sql/t-sql/language-elements/reserved-keywords-transact-sql,
// read on 2026-12-12, and a probe tells which ones the server refuses as a
// column. The future keywords are not probed.
func TestReservedSQLServer(t *testing.T) {
	db := openSQLServer(t)
	var release string
	if err := db.QueryRowContext(t.Context(), `select cast(serverproperty('ProductVersion') as nvarchar(50))`).Scan(&release); err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	reservedProbe{
		dialect: dbmeta.SQLServer,
		words: func(context.Context, *sql.DB) ([]string, error) {
			data, err := os.ReadFile("testdata/sqlserver_candidates.txt")
			if err != nil {
				return nil, fmt.Errorf("reading the candidates: %w", err)
			}
			return strings.Fields(string(data)), nil
		},
		create: func(w string) string { return fmt.Sprintf("create table #dbmeta_rw (%s int)", w) },
		drop:   func(string) string { return "drop table #dbmeta_rw" },
	}.run(t, db, release)
}

// TestReservedHANA compares the list with SYS.RESERVED_KEYWORDS, which names
// only the reserved words. The probe reads that view and adds the words of the
// SQL Server candidates and the SQLite keywords, so that a reserved word the
// view does not name can be found. It finds out whether CREATE TABLE refuses
// each one.
func TestReservedHANA(t *testing.T) {
	db := openHANA(t)
	var release string
	if err := db.QueryRowContext(t.Context(), `select version from sys.m_database`).Scan(&release); err != nil {
		t.Fatalf("reading the version: %v", err)
	}
	reserved := func(ctx context.Context, db *sql.DB) ([]string, error) {
		return column(ctx, db, `select reserved_keyword from sys.reserved_keywords`)
	}
	reservedProbe{
		dialect: dbmeta.HANA,
		words: func(ctx context.Context, db *sql.DB) ([]string, error) {
			words, err := reserved(ctx, db)
			if err != nil {
				return nil, err
			}
			data, err := os.ReadFile("testdata/sqlserver_candidates.txt")
			if err != nil {
				return nil, fmt.Errorf("reading the candidates: %w", err)
			}
			return slices.Concat(words, strings.Fields(string(data)), strings.Fields(sqliteKeywords)), nil
		},
		listed: reserved,
		create: func(w string) string { return fmt.Sprintf("create local temporary table #dbmeta_rw (%s int)", w) },
		drop:   func(string) string { return "drop table #dbmeta_rw" },
	}.run(t, db, release)
}

// quickAccepts reports whether the server runs the statement.
func quickAccepts(ctx context.Context, conn *sql.Conn, stmt string) bool {
	rows, err := conn.QueryContext(ctx, stmt)
	if err != nil {
		return false
	}
	defer rows.Close()
	return rows.Err() == nil
}
