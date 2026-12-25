// Command dbrun starts the databases this project uses.
//
// It is the only thing that starts one. D68 says so, and this exists because
// a rule nobody can follow is a rule that gets broken: the shell script it
// replaced started a server, tested it and threw it away, and nothing else,
// so anybody who wanted to keep one reached for podman and named it whatever
// they were thinking. docs/DBRUN.md says how to use it, and D70 is the
// design.
//
// It lives in the test module rather than at the repository root, because
// version opens a connection, which needs a driver, which hard rule 1 keeps
// out of the root module.
//
//	dbrun help
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if !errors.Is(err, errSilent) {
			fmt.Fprintln(os.Stderr, "dbrun:", err)
		}
		os.Exit(1)
	}
}

// errSilent is returned by a command that has already said what went wrong,
// so that main exits without printing a second line.
var errSilent = errors.New("already reported")

type options struct {
	allReleases bool
	keep        bool
	fixtures    bool
	seed        bool
	remove      bool
	asJSON      bool
	namesOnly   bool
	yes         bool
	force       bool
	follow      bool
	all         bool
	reveal      bool
	render      bool
	watch       bool
	printOnly   bool
	timeout     time.Duration
	from        string
	// fixture is the name that follows the command fixture.
	fixture string
	as      string
	// extra is what follows `--` after cli, which goes to the client.
	extra []string
}

func run(args []string) error {
	// Bare prints the help. It used to start every release of every database
	// and run the whole suite, which is half an hour of containers and is
	// almost never what somebody meant by typing the command with nothing
	// after it.
	if len(args) == 0 {
		usage(os.Stdout)
		return nil
	}
	command, rest := args[0], args[1:]
	var extra []string
	if command == "cli" {
		// Everything after `--` belongs to the client, and flag parsing never
		// sees it, so a client flag such as -c is not read as a dbrun flag.
		if i := slices.Index(rest, "--"); i >= 0 {
			rest, extra = rest[:i], rest[i+1:]
		}
	}

	var o options
	fs := flag.NewFlagSet("dbrun "+command, flag.ContinueOnError)
	fs.BoolVar(&o.allReleases, "releases", false,
		"widen a product selector to every release of it")
	fs.BoolVar(&o.keep, "keep", false, "after test, leave the server running")
	fs.BoolVar(&o.fixtures, "fixtures", false,
		"with test, then load the chinook and booktest fixtures and test them")
	fs.BoolVar(&o.seed, "seed", false,
		"with remove, also delete the kept database of a server that keeps one")
	fs.BoolVar(&o.remove, "remove", false, "after test, delete the server")
	fs.BoolVar(&o.asJSON, "json", false, "print machine readable output")
	fs.BoolVar(&o.namesOnly, "names", false,
		"with --json, print just the names, which is what a CI matrix takes")
	fs.BoolVar(&o.yes, "yes", false, "do not ask before a destructive command")
	fs.BoolVar(&o.force, "force", false,
		"act on a server that another owner started, and stop another owner's to make room")
	fs.BoolVar(&o.follow, "f", false, "follow the log")
	fs.BoolVar(&o.all, "a", false, "with status, also show the stopped servers")
	fs.BoolVar(&o.all, "all", false, "with status, also show the stopped servers")
	fs.BoolVar(&o.reveal, "reveal", false, "with dsn, print a hosted service's connection string with its secret")
	fs.BoolVar(&o.render, "render", false,
		"with provision, write the OEM folder and stop, without downloading or starting anything")
	fs.BoolVar(&o.watch, "watch", false,
		"with provision, leave the machine running rather than waiting for it")
	fs.BoolVar(&o.printOnly, "print", false,
		"with cli, print the command line with the password masked, and run nothing")
	fs.StringVar(&o.as, "as", "",
		"with cli, the user to connect as: its role or its name, as dsn --json shows them")
	fs.StringVar(&o.from, "from", "",
		"with provision, the machine image a person downloaded, for an appliance")
	fs.DurationVar(&o.timeout, "timeout", 0,
		"how long to wait for a server to answer, zero for the default")
	fs.Usage = func() { usage(os.Stderr) }

	switch command {
	case "help", "-h", "--help":
		usage(os.Stdout)
		return nil
	}
	// Flags are accepted anywhere, not only before the first selector. Go's
	// flag package stops at the first non-flag argument, so `list postgres
	// --releases` reads the flag as the name of a database. Splitting them
	// first is the whole fix.
	flags, selectors := splitArgs(rest)
	if err := fs.Parse(flags); err != nil {
		return errSilent
	}
	o.extra = extra
	if command == "fixture" {
		// The first word names the fixture and the rest select servers.
		if len(selectors) < 2 {
			return errors.New("fixture needs a name and a selector. Try: dbrun fixture examples postgres")
		}
		o.fixture, selectors = selectors[0], selectors[1:]
	}
	if o.keep && o.remove {
		return errors.New("--keep and --remove ask for opposite things")
	}

	// Ctrl-C has to reach the container, or a canceled run leaves one bound
	// to a port with nothing to say why.
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()

	all := targets()
	if len(selectors) == 0 {
		// status and version answer a question about what is already there
		// and change nothing, so asking them about everything is what
		// somebody meant. Every other command acts, and has to be told what
		// to act on.
		// A cluster is in no tier, so all skips it. status adds clusters by
		// name, because a person who asks what is running wants them too.
		switch command {
		case "status":
			selectors = []string{"all", "clusters"}
		case "version":
			selectors = []string{"all"}
		default:
			return fmt.Errorf("%s needs a selector. Try: dbrun %s all, or dbrun list all",
				command, command)
		}
	}
	picked, notes, err := resolve(all, selectors, o.allReleases)
	if err != nil {
		return err
	}
	// A bare product resolves to the newest release, and every command says
	// which one before it acts. The answer changes the month a release ships,
	// and a silent default is the part that causes a fault.
	// The note goes to the error output when the result is JSON, so that a
	// program reads the JSON and nothing else.
	for _, n := range notes {
		if o.asJSON {
			fmt.Fprintln(os.Stderr, n)
			continue
		}
		fmt.Println(n)
	}
	if command == "cli" && len(picked) != 1 {
		return fmt.Errorf("cli runs one client, and %d servers were named. Name one, such as: dbrun cli %s",
			len(picked), picked[0].Name)
	}

	switch command {
	case "list":
		return cmdList(picked, o)
	case "dsn":
		return cmdDSN(picked, o)
	case "start", "stop", "remove", "status", "version", "usql", "cli", "test", "logs", "fixture":
		return withRunner(ctx, command, picked, o)
	case "build":
		return cmdBuild(ctx, picked)
	case "provision":
		return cmdProvision(ctx, picked, o)
	}
	return fmt.Errorf("no command called %q. Try: dbrun help", command)
}

// splitArgs separates the flags from the selectors, wherever they appear.
//
// Every flag dbrun takes is a boolean except --timeout and --from, so only
// those consume the word after them, and only when they are not written with
// an equals sign.
func splitArgs(args []string) ([]string, []string) {
	var flags, selectors []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return flags, append(selectors, args[i+1:]...)
		case arg == "-timeout" || arg == "--timeout" || arg == "-from" || arg == "--from" ||
			arg == "-as" || arg == "--as":
			flags = append(flags, arg)
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		case strings.HasPrefix(arg, "-") && arg != "-":
			flags = append(flags, arg)
		default:
			selectors = append(selectors, arg)
		}
	}
	return flags, selectors
}

// once in the list and once in an example
//
//nolint:dupword // a help text names each command twice on purpose,
func usage(w *os.File) {
	fmt.Fprint(w, `dbrun starts the databases this project uses.

It is the only thing that starts one, which is D68. The list of releases lives
in the Go package github.com/xo/dbmeta/container, so this command and the CI
workflow cannot disagree about what was tested.

Usage: dbrun <command> [selector...] [flags]

Commands:
  start       start it, leave it running, print its URL
  stop        stop it, keeping it so start resumes it
  remove      stop and delete it
  status      what is running, with a URL for each
  version     connect and print the version dbmeta parses
  dsn         print the dburl style URL, running or not
  usql        connect to it with usql, which must be on the path
  cli         connect to it with its own client, such as psql, which must be
              on the path. Arguments after -- go to the client
  test        run the integration tests against it
  logs        show what the server said
  fixture     drop and rebuild a data fixture. examples is the tables authors
              and books. northwind is the database northwind, for PostgreSQL,
              MySQL, MariaDB, SQL Server, Oracle, SQLite, DuckDB, Firebird and
              SAP HANA. chinook is the database chinook, a music store, for the
              same products. booktest is the database booktest, the empty tables of
              the dbtpl example, for PostgreSQL, SQL Server, Oracle, MySQL, MariaDB,
              SQLite, DuckDB, Firebird and SAP HANA. dump is the database dump, with the objects that test a dump,
              for PostgreSQL, SQL Server, Oracle, MySQL, MariaDB, SQLite and DuckDB.
              movies is a movie graph, for Neo4j. usql applies the
              scripts of northwind, chinook, booktest and movies. Run as: dbrun fixture examples <selector>
  list        show what a selector expands to, without touching anything
  build       build the images this repository makes, such as Cassandra's
  provision   build a Windows machine, which takes about an hour, or import
              an appliance from the file you downloaded, which takes minutes
  help        this

Selectors:
  postgres-18     that release
  postgres        the newest PostgreSQL, and only that one
  sqlite3         an embedded library, which has no server to start. The
                  others are duckdb, moderncsqlite, chai and csvq
  tested          the releases CI runs on every push
  nightly         the releases CI runs at night
  verified        the releases a person runs before a release, never in CI
  staged          the releases no model reads yet, which CI never runs
  all             every release of every product, and no cluster
  k8s-1.37        a bare Kubernetes cluster that kind runs, for dbfwd. k8s is
                  the newest, and clusters is every release. No other selector
                  reaches one. Each owner has a cluster of its own, at most two
                  run at once, and stop keeps the node so that start brings
                  the same cluster back. dsn --json names its kubeconfig and
                  its kube context, and nothing is installed inside it

Flags:
  --releases      widen a product selector to every release of it
  --keep          after test, leave the server running
  --remove        after test, delete the server
  --fixtures      with test, after the tests, load the chinook and booktest fixtures
                  and run the tests that read them, where the server can hold them. usql must be on the path
  --seed          with remove, also delete the kept database of a server that keeps one
  --timeout       how long to wait for a server to answer
  --json          machine readable output, for list, dsn, status and version
  --names         with --json, just the names, which is what a CI matrix takes
  --yes           do not ask before deleting a machine
  --force         act on a server another owner started, and stop another
                  owner's server to make room
  --render        with provision, write the OEM folder and stop
  --watch         with provision, leave the machine running rather than waiting
  --from          with provision, the appliance image you downloaded
  --as            with cli, the user to connect as, by role or by name
  --print         with cli, print the command line with the password masked
  -f              follow the log
  -a, --all       with status, also show the stopped servers and who made them
  --reveal        with dsn, print a hosted service's secret rather than masking it

Environment:
  DBMETA_RUNNER         podman by default, set to docker to use that instead
  DBMETA_CLUSTER_STATE  where the clusters keep their kubeconfig and their owner,
                        which is $XDG_DATA_HOME/dbmeta/clusters by default
  DBMETA_OWNER          who you are, which dbrun labels each server it creates
                        with. It defaults to the coding agent's session, or to
                        your login name
  DBMETA_<NAME>_DSN     the connection string of a hosted service, such as
                        DBMETA_SNOWFLAKE_DSN. The service appears only while
                        it, a file in $XDG_CONFIG_HOME/dbmeta/credentials or a
                        dbmeta-credential-<name> helper has one
  DBMETA_<PRODUCT>_LICENSE
                        the license file of a product that needs one, such as
                        DBMETA_STARDOG_LICENSE. The product appears only while
                        it or a file in $XDG_CONFIG_HOME/dbmeta/licenses has one
  DBMETA_OWNER_NAME     your friendly name, such as dbimp, which status shows
                        beside the owner. A coding agent sets it to the name
                        of its session
  DBMETA_VM_STATE       where the machine disks live, which are tens of
                        gigabytes each. Defaults under $XDG_DATA_HOME/dbmeta
  DBMETA_ORACLE_STATE   where the Oracle 19c checkout and archive live
  DBMETA_EMBEDDED_STATE where the embedded databases live. They are kept
                        after a test, so usql can open what the test built

Examples:
  dbrun start postgres            the newest PostgreSQL, left running
  dbrun test clickhouse-25.8      one release, tested and removed
  dbrun test sqlite3              no container, it is a library
  dbrun usql sqlite3              open the file the last test left
  dbrun status                    what is up
  dbrun usql oracle               a shell on the newest Oracle
  dbrun cli postgres-18           psql on that release
  dbrun cli mysql -- -e 'select 1'
                                  mysql with arguments of its own
  dbrun test all                  everything, which is what a release needs
`)
}
