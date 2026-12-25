package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/SAP/go-hdb/driver"
	_ "github.com/apache/arrow-go/v18/arrow/flight/flightsql/driver"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/nakagami/firebirdsql"
	_ "github.com/vertica/vertica-sql-go"
	_ "github.com/xo/cassandra"
	_ "github.com/xo/dbimp/arangodb"
	_ "github.com/xo/dbimp/athena"
	_ "github.com/xo/dbimp/avatica"
	_ "github.com/xo/dbimp/bigquery"
	_ "github.com/xo/dbimp/clickhouse"
	_ "github.com/xo/dbimp/cosmos"
	_ "github.com/xo/dbimp/couchbase"
	_ "github.com/xo/dbimp/databend"
	_ "github.com/xo/dbimp/databricks"
	_ "github.com/xo/dbimp/drill"
	_ "github.com/xo/dbimp/druid"
	_ "github.com/xo/dbimp/elasticsearch"
	_ "github.com/xo/dbimp/exasol"
	_ "github.com/xo/dbimp/hive"
	_ "github.com/xo/dbimp/influxdb"
	_ "github.com/xo/dbimp/libsql"
	_ "github.com/xo/dbimp/maxcompute"
	_ "github.com/xo/dbimp/neo4j"
	_ "github.com/xo/dbimp/opensearch"
	_ "github.com/xo/dbimp/rqlite"
	_ "github.com/xo/dbimp/snowflake"
	_ "github.com/xo/dbimp/solr"
	_ "github.com/xo/dbimp/surrealdb"
	_ "github.com/xo/dbimp/tablestore"
	_ "github.com/xo/dbimp/trino"
	_ "github.com/xo/oracle"
	_ "github.com/ydb-platform/ydb-go-sdk/v3"

	"github.com/xo/dbmeta"
	_ "github.com/xo/dbmeta/all"
)

// drivers names the driver each dialect connects with. It is the one the
// dburl registry names for that dialect, which D154 requires, and D59 is why
// Oracle differs.
//
// SQLite and DuckDB are not here. They are a library rather than a server, so
// there is no connection for dbrun to make: their tests open their own file.
var drivers = map[dbmeta.Dialect]string{
	dbmeta.PostgreSQL: "pgx",
	// cockroachdb:// opens pgx, as dburl v0.35.0 says.
	dbmeta.CockroachDB: "pgx",
	// cratedb:// opens pgx too.
	dbmeta.CrateDB: "pgx",
	// questdb:// opens pgx too, on QuestDB's PostgreSQL interface, and
	// redshift:// opens it on a Redshift cluster.
	dbmeta.QuestDB:  "pgx",
	dbmeta.Redshift: "pgx",
	// snowflake:// opens the driver of dbimp, which dburl names (D154, D213).
	dbmeta.Snowflake: "snowflake",
	dbmeta.MySQL:     "mysql",
	// tidb://, vitess:// and memsql:// open the mysql driver.
	dbmeta.TiDB:       "mysql",
	dbmeta.MemSQL:     "mysql",
	dbmeta.Vitess:     "mysql",
	dbmeta.SQLServer:  "sqlserver",
	dbmeta.Oracle:     "oracle",
	dbmeta.Cassandra:  "cassandra",
	dbmeta.ClickHouse: "clickhouse",
	dbmeta.Trino:      "trino",
	dbmeta.Presto:     "trino",
	dbmeta.Firebird:   "firebirdsql",
	dbmeta.HANA:       "hdb",
	dbmeta.Hive:       "hive",
	dbmeta.Exasol:     "exasol",
	dbmeta.Vertica:    "vertica",
	dbmeta.Couchbase:  "couchbase",
	dbmeta.Databend:   "databend",
	dbmeta.Drill:      "drill",
	dbmeta.Druid:      "druid",
	dbmeta.Impala:     "hive",
	dbmeta.Rqlite:     "rqlite",
	dbmeta.InfluxDB:   "influxdb",
	dbmeta.LibSQL:     "libsql",
	dbmeta.Neo4j:      "neo4j",
	dbmeta.YDB:        "ydb",
	// spanner:// names the driver of dbimp, which a default dbrun links. A dbrun
	// built with -tags omni links go-sql-spanner instead, because Spanner Omni
	// speaks gRPC only and both drivers register the name spanner (D154, D231).
	dbmeta.Spanner: "spanner",
	// bigquery:// opens the driver of dbimp, which dburl v0.50.0 names (D154,
	// D229).
	dbmeta.BigQuery: "bigquery",
	// athena:// opens the driver of dbimp, which dburl v0.50.0 names (D154, D229).
	dbmeta.Athena: "athena",
	// databricks:// opens the driver of dbimp, which dburl v0.50.0 names (D154,
	// D229).
	dbmeta.Databricks: "databricks",
	// maxcompute:// opens the driver of dbimp, which dburl v0.54.0 names (D154,
	// D243).
	dbmeta.MaxCompute: "maxcompute",
	// cosmos:// opens the driver of dbimp, which dburl v0.50.0 names (D154, D228).
	dbmeta.Cosmos:   "cosmos",
	dbmeta.ArangoDB: "arangodb",

	// tablestore:// opens the driver of dbimp, which dburl v0.54.0 names (D154,
	// D243).
	dbmeta.Tablestore: "tablestore",

	// elasticsearch:// opens dbimp's driver (D177).
	dbmeta.Elasticsearch: "elasticsearch",

	// opensearch:// opens dbimp's driver (D181).
	dbmeta.OpenSearch: "opensearch",

	// avatica:// opens dbimp's driver, in front of HSQLDB (D186).
	dbmeta.Avatica: "avatica",

	// influxql:// opens the same driver, with sqlmode=disable (D165).
	dbmeta.InfluxQL:  "influxdb",
	dbmeta.SurrealDB: "surrealdb",
	dbmeta.Solr:      "solr",
}

// doVersion connects and prints what dbmeta reads, rather than what the
// product's own client prints.
//
// The difference is worth seeing. A version string a model parses one way and
// a person reads another way is how a fragment ends up gated on the wrong
// number.
func doVersion(ctx context.Context, r runner, t target) error {
	if t.Kind == kindEmbedded {
		fmt.Printf("  %-*s embedded, whatever the driver links\n", nameWidth(), t.Name)
		return nil
	}
	if t.Kind != kindHosted && !r.running(ctx, t.Name) {
		return nil
	}
	versions, err := readVersion(ctx, t)
	if err != nil {
		return err
	}
	fmt.Printf("  %-*s %s\n", nameWidth(), t.Name, versions)
	return nil
}

// readVersion connects to a running server and reads its version the way
// dbmeta does.
func readVersion(ctx context.Context, t target) (dbmeta.VersionSet, error) {
	driver, ok := drivers[t.Dialect]
	if !ok {
		return dbmeta.VersionSet{}, fmt.Errorf("no driver for %s", t.Dialect)
	}
	if t.Dialect == dbmeta.Spanner && (t.testTag() == omniTag) != spannerOmniBuild() {
		return dbmeta.VersionSet{}, fmt.Errorf("%s needs the other dbrun: build it with -tags %s, or without it", t.Name, omniTag)
	}
	dsn := t.connectDSN()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return dbmeta.VersionSet{}, fmt.Errorf("opening: %w", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	versions, err := t.Dialect.Version(ctx, db)
	if err != nil {
		return dbmeta.VersionSet{}, fmt.Errorf("reading the version: %w", err)
	}
	return versions, nil
}

// doTest runs the integration tests against one server.
//
// What happens afterwards differs by kind and that is deliberate. A container
// is removed, because rebuilding it is a minute and leaving it is how a
// machine fills with servers nobody can place. A virtual machine is kept,
// because rebuilding it is an hour for Windows and a fresh import for an
// appliance. Both reviews of this design wanted one
// rule with a flag, and the asymmetry is real, so the answer is to say which
// one happened rather than to pick the wrong default for one of them.
// --keep and --remove override it.
func doTest(ctx context.Context, r runner, t target, o options) error {
	if t.Kind == kindHosted {
		// Nothing to start or remove. The tests read the connection string
		// from their environment, where no process list shows it.
		fmt.Printf("=== %s ===\n", t.Name)
		return goTest(ctx, t.testTag(), t.env()...)
	}
	if t.Kind == kindEmbedded {
		fmt.Printf("=== %s ===\n", t.Name)
		// The file is named the same way a server's DSN is, so the tests put
		// the database where dbrun says and it is still there afterwards.
		// --remove deletes it, and nothing else does: a library is kept the
		// way a machine is, so that `dbrun usql sqlite3` can open what the
		// test built.
		dir := filepath.Dir(t.DSN)
		if t.Directory {
			// csvq reads a directory of files, which has to exist.
			dir = t.DSN
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("making the directory for %s: %w", t.DSN, err)
		}
		if err := extractSamples(t); err != nil {
			return err
		}
		if err := goTest(ctx, "", t.Env+"="+t.DSN); err != nil {
			return err
		}
		if o.fixtures {
			if err := testFixtures(ctx, r, t, t.Env+"="+t.DSN); err != nil {
				return err
			}
		}
		if o.remove {
			// chai and csvq are a directory, which goes with what it holds.
			remove := os.Remove
			if t.Directory {
				remove = os.RemoveAll
			}
			if err := remove(t.DSN); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("removing %s: %w", t.DSN, err)
			}
			fmt.Printf("  removed %s\n", t.DSN)
			return nil
		}
		fmt.Printf("  kept %s\n", t.DSN)
		return nil
	}
	fmt.Printf("=== %s ===\n", t.Name)

	// A server that was already up when the test began is somebody's, and
	// the test only borrows it, unless it is the caller's own. A server with
	// no owner was removed here once, when it predated owners and another
	// session had started it. See D98.
	wasUp := r.running(ctx, t.Name)
	if err := doStart(ctx, r, t, o); err != nil {
		return err
	}

	keep := t.Kind == kindMachine
	switch {
	case o.keep:
		keep = true
	case o.remove:
		keep = false
	}
	// A test never removes a server it cannot touch, which is one another
	// session started and this test only shared, nor one that was up before
	// it began and is not the caller's. See D98.
	owner := r.owner(ctx, t.Name)
	shared := !mayTouch(owner, currentOwner(), o.force) ||
		(wasUp && owner != currentOwner() && !o.force)
	defer func() {
		if shared {
			fmt.Printf("  kept %s, which belongs to %s\n", t.Name, r.who(ctx, t.Name))
			return
		}
		if keep {
			fmt.Printf("  kept %s\n", t.Name)
			return
		}
		// context.WithoutCancel, so that a canceled run still cleans up
		// rather than leaving a container bound to a port.
		r.quiet(context.WithoutCancel(ctx), t.Remove...)
		fmt.Printf("  removed %s\n", t.Name)
	}()

	if err := goTest(ctx, t.testTag(), t.env()...); err != nil {
		return err
	}
	if o.fixtures {
		return testFixtures(ctx, r, t, t.env()...)
	}
	return nil
}

// testFixtures loads the chinook and booktest fixtures and runs the tests that
// read them. It says why when the server cannot hold them. It runs after the
// other tests, because the parity test compares the databases that each user
// sees, and two more databases change that answer. See D333.
func testFixtures(ctx context.Context, r runner, t target, env ...string) error {
	if reason := noTestFixtures(t); reason != "" {
		fmt.Printf("  no fixtures on %s: %s\n", t.Name, reason)
		return nil
	}
	if err := doChinook(ctx, r, t); err != nil {
		return fmt.Errorf("loading chinook: %w", err)
	}
	if err := doBooktest(ctx, r, t); err != nil {
		return fmt.Errorf("loading booktest: %w", err)
	}
	return goTestRun(ctx, t.testTag(), "^Test(Chinook|Booktest)Fixture$", env...)
}

// noTestFixtures says why a server cannot hold the chinook and booktest
// fixtures, and is empty when it can.
func noTestFixtures(t target) string {
	_, chinook := chinookSources[t.Dialect]
	_, booktest := booktestSources[t.Dialect]
	switch {
	case !chinook || !booktest:
		return "they are not written for this product"
	case t.Name == "oracle-11g":
		return "it has no identity column and no INSERT of several rows"
	}
	return ""
}

// omniTag is the build tag of the test binary and of the dbrun that read Spanner
// Omni, which speaks gRPC only. The binary of every other target has no tag. See
// D231.
const omniTag = "omni"

// testTag returns the build tag of the test binary that the target needs, or
// empty for the default one. A container that answers Spanner is Spanner Omni,
// and the driver of go-sql-spanner reads it. The hosted Cloud Spanner uses the
// driver of dbimp, which the default binary holds. Both drivers register the
// name spanner, so no one binary holds both. See D231.
func (t target) testTag() string {
	if t.Dialect == dbmeta.Spanner && t.Kind != kindHosted {
		return omniTag
	}
	return ""
}

// goTest runs the integration tests, with the environment variables of the
// server set when there is one to point at. A server that answers two
// dialects sets two (D114).
//
// DBMETA_TEST_BINARY names a test binary built earlier by `go test -c`, and
// running that rather than `go test` is what makes the CI matrix affordable.
// Compiling the tests takes about ninety seconds, because the test module
// links every driver and two of them are cgo, and a matrix job spends only a
// second or two actually testing. Measured on one nightly job: 103 seconds in
// the step, 95 of them compiling and 1.4 running. The workflow builds the
// binary once and every job runs it. See D82.
//
// A target that needs a tag has a binary of its own, named by
// DBMETA_TEST_BINARY_OMNI for the tag omni (D231). The workflow builds both.
// If that variable is not set, dbrun runs `go test -tags omni`, and it never
// runs the default binary for such a target, because that binary cannot reach
// the server.
//
// A person runs `go test`, which is what they want: it recompiles what they
// just changed. Nothing is set for them and nothing changes.
//
// DBMETA_TEST_RUN limits the tests to the ones that its pattern names, so that
// a person can run one test against a hosted service that bills each call.
func goTest(ctx context.Context, tag string, env ...string) error {
	return goTestRun(ctx, tag, os.Getenv("DBMETA_TEST_RUN"), env...)
}

// goTestRun runs the tests that pattern names, and every test when it is empty.
func goTestRun(ctx context.Context, tag, pattern string, env ...string) error {
	argv := []string{"go", "test", "-count=1", "./..."}
	if tag != "" {
		argv = []string{"go", "test", "-tags", tag, "-count=1", "./..."}
	}
	binEnv := testBinaryEnv(tag)
	if bin := os.Getenv(binEnv); bin != "" {
		// An absolute path, because the tests run with the test module as the
		// working directory and a relative one is read against it.
		abs, err := filepath.Abs(bin)
		if err != nil {
			return fmt.Errorf("resolving %s %s: %w", binEnv, bin, err)
		}
		if _, err := os.Stat(abs); err != nil {
			return fmt.Errorf("reading %s %s: %w", binEnv, abs, err)
		}
		argv = []string{abs, "-test.count=1"}
	}
	if pattern != "" {
		flag := "-run"
		if os.Getenv(binEnv) != "" {
			flag = "-test.run"
		}
		argv = append(argv, flag, pattern)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Run(); err != nil {
		return errors.New("the tests failed")
	}
	fmt.Println("  passed")
	return nil
}

// testBinaryEnv is the variable that names the prebuilt test binary for a build
// tag. The default binary has DBMETA_TEST_BINARY and a tag adds its name in
// capitals, such as DBMETA_TEST_BINARY_OMNI.
func testBinaryEnv(tag string) string {
	if tag == "" {
		return "DBMETA_TEST_BINARY"
	}
	return "DBMETA_TEST_BINARY_" + strings.ToUpper(tag)
}
