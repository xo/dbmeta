# dbrun

`dbrun` starts, stops and removes the databases this project uses: the ones
dbmeta is tested against, and the Staged ones that no model reads yet (D119).
It is the only thing that starts one (D68). This document tells you how to use
it and how to share the machine with the other people and coding agents that
use it at the same time.

Read the rules first. Then find your task under Common tasks, and use the
reference sections below them when you need a detail. To add a release, a
product or a virtual machine to what `dbrun` can start, read
[`CONTAINERS.md`](CONTAINERS.md) instead. The reasons behind the design are in
`decisions/`: D68, D69, D75, D82, D86, D97, D98, D105, D108, D115, D116, D117, D118,
D119, D120, D122 and D269.

Run every command from the `test` directory of a dbmeta checkout:

```bash
cd test && go run ./cmd/dbrun help
```

To run it from anywhere, build it once with
`go build -o ~/bin/dbrun ./cmd/dbrun`. The examples below write `dbrun` for
either form.

The built program is faster. `go run` compiles dbrun on every command, which
takes a second or more, and that is more than a status of every target now
costs (D122). If you run many commands, build it once and run the program.
Build it again after you pull, because a program built earlier holds the list
of releases it was built with.

## Rules for a shared machine

Several sessions use this machine at once, and each database is a real
container that holds memory. These rules keep one session from breaking the
work of another. They apply to a person and to a coding agent alike.

1. Start a database only with `dbrun`. Never run `podman run` or `docker run`
   yourself, not even a short `--rm` container to read a file from an image.
   To read a file in an image, run
   `podman unshare sh -c 'podman image mount <image>'`, which starts nothing.
2. Run `dbrun status` before you start anything, so that you know what is
   already running.
3. Test on the newest release of a product, unless the task names another
   release. `dbrun start <product>`, such as `dbrun start postgres`, starts
   the newest. Do not move to an older release because the newest is taken.
   If the newest runs for another owner, `dbrun` shares it. If it is stopped,
   `dbrun` creates it again as yours. Use a tier or `all` only when the task
   is a release run.
4. Keep the machine at eight running servers or fewer. The eight include the
   servers of every session. `dbrun` keeps the limit for containers: a start
   that brings the count to nine stops your own oldest server, and refuses
   when none of the eight is yours. A virtual machine is not counted by
   `dbrun`, so count it yourself.
5. Never stop or restart a running server that another owner started.
   `dbrun` refuses to, and `--force` overrides the refusal. Pass `--force`
   only when the person tells you to. Treat a running server with no owner as
   somebody else's too, although `dbrun` lets you stop it (D98). A stopped
   container belongs to nobody, because its owner can be a session that ended
   or a computer that restarted (D108).
6. When your task ends, leave the machine as you found it. Stop or remove each
   server that you started. Leave running each server that was running before
   you began. If you stopped one of those by mistake, start it again.
7. Never run a command that acts on every container, such as
   `podman stop --all`, `podman rm --all` or `podman system prune`.
8. Tell the person which servers you left running when you finish.
9. If you are a coding agent, set `DBMETA_OWNER_NAME` to the name of your
   session on every `dbrun` command, such as
   `DBMETA_OWNER_NAME=dbimp go run ./cmd/dbrun start neo4j`. `status` then
   shows your name beside your session, so the person can see which session
   owns which server. Do not set `DBMETA_OWNER` for this. The session is what
   tells two agents apart (D115).

A server that dbmeta's own tests need is started for them by `dbrun test`,
and removed again at the end unless you pass `--keep`. The next section says
who owns a server and what that changes.

## Owners and sharing

Every server that `dbrun` creates carries its owner, as the container label
`dbmeta.owner` (D98). The owner is, in this order:

1. `DBMETA_OWNER`, when it is set.
2. The session of a coding agent, from `CLAUDE_CODE_SESSION_ID`, written
   `claude-code:<session>`.
3. The login name of a person, written `user:<name>`.

`DBMETA_OWNER_NAME` adds a friendly name, such as `dbimp`, as a second label,
`dbmeta.owner.name`. It is only shown: `status` and every refusal print it
with the owner, as `dbimp (claude-code:05124815)`. The owner label alone
decides who can act on a server, so two sessions that give the same name are
still two owners (D115).

The owner changes what a command does:

| When the server belongs to | `start` | `stop`, `remove` | `test` |
| --- | --- | --- | --- |
| you | starts or shares it | acts | removes it at the end, unless `--keep` |
| another owner, running | shares it, and says whose it is | refuses | shares it, and keeps it |
| another owner, stopped container | creates it again as yours | `remove` acts | creates it again as yours, and removes it at the end |
| another owner, stopped machine | refuses | refuses | refuses |
| no owner | starts or shares it | acts | removes it at the end only if the test started it |

A start that needs room stops only your own oldest server. It never stops a
server of another owner or a server with no owner, unless you pass `--force`.

A server has no owner when it was created before owners existed. A label
cannot be added to a container that exists, and rebuilding one loses what is
in it, so it keeps no owner until you remove it and start it again.

A stopped container has no owner that counts. A session that ends leaves its
stopped servers behind, and so does a restart of the computer, and a refusal
on those sent agents to an older release. So a start of a stopped container
that another owner created removes it and creates it again, with you as its
owner. It loses what was in it, and the setup and the tests build that again.
A stopped machine keeps its owner, because it takes an hour to create (D108).
The maintainers confirmed on 2026-10-10 that `test` and `remove` do not refuse a stopped
container of another owner. A session that wants to keep one reads
`dbrun status -a` first.

Two sessions that test one release share one server. The first session's
`start` creates it, and the second session's `start` finds it running and
uses it. Only the owner stops it.

`status` shows the owner of each running server, as `(yours)`, as
`name (owner)` when the owner gave a name, as the owner alone, or as
`(no owner)`. `status -a` shows a stopped server as `(stopped, <owner>)`, or
as `(stopped, nobody)` when it has no owner.

## Common tasks

Start a server, keep it running, and connect to it with `usql`:

```bash
dbrun start postgres-18
dbrun usql postgres-18
```

Connect with the client the vendor ships, if it is installed. The arguments
after `--` go to the client, and `--as` picks a user that `dsn --json` lists:

```bash
dbrun cli postgres-18 -- -c 'select 1'
dbrun cli couchbase --as user
dbrun cli mariadb --print
```

Get the connection string for a program or a test. `dsn --json` prints one
object for each server, and the `dsn` field is the form the Go driver takes:

```bash
dbrun dsn --json postgres-18 | jq -r '.[0].dsn'
```

Run dbmeta's integration tests against one release. `test` starts the server,
waits for it, runs the tests and removes the server:

```bash
dbrun test clickhouse-25.8
```

Run the tests and keep the server for a closer look afterwards:

```bash
dbrun test clickhouse-25.8 --keep
```

Load the chinook and booktest fixtures after the other tests, and test them, as the nightly run does. `usql` must be on
the path:

```bash
dbrun test postgres-18 --fixtures
```

See every release of a product and its tier, running or not:

```bash
dbrun list couchbase --releases
```

Stop a server and keep it, so that the next `start` resumes it in seconds. Or
remove it, which deletes the container:

```bash
dbrun stop postgres-18
dbrun remove postgres-18
```

Read what a server said while it started:

```bash
dbrun logs postgres-18
```

## Commands

| Command | What it does | Changes anything |
| --- | --- | --- |
| `start` | Starts the server, waits until it answers, runs its setup, and prints the variable the tests read with its DSN, and then the URL that usql takes. The server stays running. | yes |
| `stop` | Stops the server and keeps the container, so that `start` resumes it. | yes |
| `remove` | Stops the server and deletes the container. A machine asks first, because it takes an hour to rebuild. | yes |
| `status` | Prints each running server, its URL and its owner. For a machine, it prints whether the database answers yet. `-a` or `--all` also prints each stopped server, marked `stopped`, with who made it, the way `podman ps -a` does. | no |
| `version` | Connects and prints the version that dbmeta reads. It needs a dbmeta model for the product. | no |
| `dsn` | Prints the URL of the server, running or not. | no |
| `usql` | Runs the `usql` on your `PATH` with the URL of the server, and nothing else. | no |
| `cli` | Runs the native command line client of the product, such as `psql`, with the connection of the server. It starts nothing, and the client must be on your `PATH`. `--as` picks the user, and `--print` prints the command line with the password masked and runs nothing. Arguments after `--` go to the client. See Native clients. | no |
| `test` | Runs dbmeta's integration tests against the server, starting and removing it around them. | yes |
| `fixture` | Drops and makes a data fixture on the server. `dbrun fixture examples <selector>` makes the tables `authors` and `books` with fixed rows, in the default schema of the user in the URL, so that a README prints the same example on PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, SQLite and DuckDB. On MySQL and MariaDB the tables are in the database `examples`. See D244. `dbrun fixture northwind <selector>` drops and rebuilds the database `northwind` on a PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, Firebird or SAP HANA server, or the file `northwind` of SQLite or DuckDB, with the Northwind sample, and on every one of those except Firebird and SAP HANA a schema `hr` that has many kinds of objects, for the describe commands of usql (on Oracle, the users `northwind` and `hr`, on MySQL and MariaDB the databases `northwind` and `hr`, and on SQLite the tables that start with `hr_`). usql applies the files, so `usql` must be on the path. `dbrun fixture dump <selector>` builds the database `dump` with two schemas of objects that test a dump, on PostgreSQL, SQL Server, Oracle, MySQL, MariaDB, SQLite and DuckDB. See D291. `dbrun fixture movies <selector>` replaces the graph of a Neo4j server with a small movie graph. `dbrun fixture chinook <selector>` drops and rebuilds the database `chinook`, a music store with 11 tables, on the same products as northwind (on Oracle a user, on SAP HANA a schema, on SQLite and DuckDB a file, and on Firebird only its own tables). usql applies the files, and the license of the upstream project is in `test/cmd/dbrun/chinook/LICENSE`. `dbrun fixture booktest <selector>` drops and rebuilds the database `booktest`, the two empty tables `authors` and `books` of the dbtpl example, on PostgreSQL, MySQL, MariaDB, SQL Server, Oracle (a user) and SAP HANA (a schema), or the file `booktest` of SQLite or DuckDB, or the tables of the database on Firebird. The SQL comes from dbtpl, and each file names the commit. The Firebird and HANA files are converted from the SQL Server file, and the SQL Server file has the table function `books_by_author`. usql applies the files. On Firebird, northwind and booktest need a usql newer than 0.21.6, which cuts a routine body at the first semicolon (D337). See D254, D256, D259, D260, D290, D291, D316, D317, D323 and D324. | yes |
| `logs` | Prints what the server wrote. `-f` follows it. | no |
| `list` | Prints what a selector names, and touches nothing. The embedded libraries come first, then the servers, containers and machines together, then the hosted services, each by product and then by release, oldest first. | no |
| `build` | Builds the images this repository makes, such as the ones for Cassandra and Oracle 19c. Each one except Oracle 19c has a Containerfile in `test/cmd/dbrun/image/`. `start` and `test` build one when it is missing. | yes |
| `provision` | Builds a Windows machine, which takes about an hour, or imports a vendor appliance with `--from`. | yes |
| `help` | Prints the help. Running `dbrun` with no command does the same. | no |

`remove` asks before it deletes a machine. `--yes` skips the question.
`provision --render` writes the OEM folder of a Windows machine and stops. It
downloads nothing and starts nothing, so it checks the templating in a second.
`provision --watch` starts the machine, prints the address of its screen
viewer, and returns without waiting for the database. [`WINDOWS.md`](WINDOWS.md)
says more about both.

## Selectors

A command acts on the servers that its selectors name. Every command except
`status` and `version` needs at least one.

| You type | You get |
| --- | --- |
| `postgres-18` | that release |
| `postgres` | the newest PostgreSQL release, and only that one. `dbrun` prints which release it picked. |
| `postgres --releases` | every PostgreSQL release |
| `tested` | every release that CI runs on each push |
| `nightly` | every release that CI runs once a night |
| `verified` | every release that a person runs before a release |
| `staged` | every release that no model reads yet, which CI never runs (D119) |
| `all` | every release of every product, and no cluster |
| `k8s-1.37` | a Kubernetes cluster (D269). `k8s` is the newest, and `clusters` is every release. No other selector reaches one. |
| `sqlite3`, `duckdb`, `moderncsqlite`, `chai`, `csvq` | an embedded database, which is a file or a directory and not a server |

## Kubernetes clusters

`dbrun` starts a bare Kubernetes cluster for dbfwd, whose tests port forward to
databases that run inside Kubernetes (D269). The cluster is kind, which runs
the node as one container. `dbrun` installs nothing in the cluster, and dbfwd
installs its own operators.

```bash
dbrun start k8s-1.37
dbrun dsn --json k8s-1.37 | jq -r '.[0].kubeconfig'
kubectl --kubeconfig <that file> get nodes
dbrun stop k8s-1.37
dbrun remove k8s-1.37
```

Four things differ from a server:

1. Nobody shares a cluster. The name of your cluster is `k8s-<release>-<owner>`,
   such as `k8s-1.37-05124815`, where the owner is the first eight letters and
   digits of your session or of your login name. Each owner starts a cluster of
   their own, because each test run installs operators across the whole
   cluster.
2. kind cannot label its node container, so the owner is in
   `state.json` beside the kubeconfig, in
   `~/.local/share/dbmeta/clusters/<cluster>/`.
3. At most two clusters run at once. This is not part of the eight servers. A
   start that makes a third run is refused, and the error names the owners.
   `--force` removes the oldest cluster to make room. A cluster is never
   stopped to make room, because it holds the operators of a test run and
   takes minutes to build again.
4. `stop` stops the node and keeps it, and `start` brings the same cluster back
   and writes the kubeconfig again, because the port of the API server can
   change. `remove` deletes the cluster and its directory. A stopped cluster
   of another owner is removed as a stopped container is, and a running one is
   not, unless you pass `--force`.

`dbrun status` with no selector lists the running clusters after the servers.
Pass `--all` to list the stopped ones too, and `clusters` to list only them.

The kubeconfig is a file of its own with mode 0600. `dbrun` never writes
`~/.kube/config`. `dsn --json` gives the `cluster` name, the kube `context`,
the `kubeconfig` path and the node `image`, with its digest. The node is Ready
and the API answers before `start` returns.

The node images are in `container/cluster.go`, one for each of the four
newest Kubernetes lines, pinned by tag and digest from the notes of a kind
release. Read them with `dbrun list --json --names clusters`. A command that
connects to a database, such as `usql`, `cli`, `version` and `test`, does not
apply to a cluster.

Under podman, `start` raises the process limit of the node from 2048 to 16384,
because a cluster that runs several operators uses the default up (D271).

kind and podman must be on the path. For rootless podman, kind asks for four
kernel modules, `ip6_tables`, `ip6table_nat`, `ip_tables` and `iptable_nat`.
Loading them needs root, and `start` names them if the cluster fails to come
up and they are missing. If kind stops with `could not find a log line that
matches`, set `log_driver = "k8s-file"` under `[containers]` in
`~/.config/containers/containers.conf`.

## Names, ports and credentials

A server is named `<product>-<release>`, such as `clickhouse-26.9` or
`couchbase-8.0.3`. The name is the container name, the selector and what every
message calls it.

The host port of a container is 20000 plus the place of the release in
`container.All`. It stays the same from one start to the next. Do not write a
port into a script or a test. Read it from `dsn --json`, because a release
added earlier in the list moves every port after it. When that happens,
`start` rebuilds a container whose port no longer matches, and `status` says
so. A container that publishes a second port, as QuestDB and Pinot do,
publishes it on the first host port plus 1000 (D124). `dsn --json` prints
that address in the `secondAddress` field. A virtual machine has a fixed port of
its own, named in `container/machine.go` and `container/windows.go`.

The connection string holds the administrator of each product. Most use the
password in `container.Password`.

The MariaDB and MySQL connection strings name no database, because the server
has no database but its own. Before a client creates a table there, it must
run `CREATE DATABASE`. The TiDB and Vitess connection strings name `dbmeta`,
which each of them makes.

The administrator of each product:

| Product | Administrator | Password |
| --- | --- | --- |
| PostgreSQL | `postgres` | `container.Password` |
| MariaDB, MySQL | `root` | `container.Password` |
| SQL Server | `sa` | `container.Password` |
| Oracle | `system` | `container.Password` |
| Oracle Autonomous Database Free | `admin` | `container.Password` followed by `Adb1`, because the image wants 12 characters or more |
| ClickHouse | `default` | `container.Password` |
| Firebird | `SYSDBA` | `container.Password` |
| SAP HANA | `SYSTEM` | `container.Password` |
| Exasol | `sys` | `exasol`, the vendor default, on the nano image and on the Community Edition machine |
| Vertica | `dbmeta`, a pseudo superuser | `container.Password` |
| Couchbase | `Administrator` | `container.Password` |
| SurrealDB | `root` | `container.Password` |
| Neo4j | `neo4j` | `container.Password` |
| ArangoDB | `root` | `container.Password` |
| Databend | `root` | `container.Password` |
| rqlite, Apache Pinot | `admin` | `container.Password` |
| libSQL | `admin`, a name that sqld does not read | `container.LibSQLAdminToken`, a JWT with the claim `{"a":"rw"}` (D153) |
| InfluxDB 1 | `admin` | `container.Password` |
| InfluxDB 2 and 3 | the admin token `_admin` | `container.InfluxDBToken`, which is `apiv3_` and `container.Password`. `/query` takes it as the password |
| CrateDB | `crate` | none. CrateDB takes no password for its superuser, and its URL writes an empty one, `crate:@`. Before dburl v0.35.0, usql read `crate@` as the user `postgres` (D123). |
| Apache Druid | `admin` | `container.Password` |
| CouchDB, QuestDB, TerminusDB | `admin` | `container.Password` |
| Qdrant, Weaviate, Meilisearch, Typesense | `admin`, a name for the administrator's key | `container.Password`, which is the key. None of the four has users, and each checks a key |
| Chroma | `admin` | none. The server of Chroma 1 checks nothing, and the name is checked by nothing. |
| CockroachDB, TiDB, YDB | `root` | `container.Password`, which Init sets |
| MongoDB | `admin`, in the database `admin` | `container.Password` |
| Elasticsearch | `elastic` | `container.Password` |
| Dgraph | `groot` | `container.Password`, which Init sets |
| Virtuoso | `dba` | `container.Password` |
| Milvus | `root` | `container.Password` |
| Alternator | `cassandra`, the access key | the salted hash of `cassandra`, which is the secret key |
| Spanner, BigQuery, Vitess | `admin`, `admin`, `root` | none. Spanner Omni, the Cloud Spanner emulator, the BigQuery emulator and vttestserver check nothing, and the name is checked by nothing. The Spanner URL and DSN carry `usePlainText=true`, because Omni has no certificate (D215) |
| OpenSearch | `admin` | `container.Password`. The first start uses a stronger one that the installer accepts, and replaces it before the server starts (D118) |
| DynamoDB | `dbmeta`, the access key | none. DynamoDB Local checks no key |
| Cosmos | `container.CosmosKey`, the key of the emulator's one account, which Microsoft publishes. The URL has the key as the password and any word as the user, and the DSN of gocosmos has it in `AccountKey` (D225) | none |
| Solr, Drill, Fuseki, ksqlDB | `admin` | `container.Password` |
| PostgREST | `dbmeta_admin`, a role a token names | a signed token, which the DSN carries as the password. There is no anonymous role |
| Stardog, GraphDB, VoltDB | `admin` | `container.Password`. Each appears only with its license file |
| Avatica | `SA`, HSQLDB's administrator | none. SA has no password in HSQLDB, which checks each user the server passes on (D155). |
| Apache Phoenix | `phoenix` | none. Nothing checks a user without Kerberos, and the name says who a test means to be. |
| Cassandra, ScyllaDB | `cassandra` | `cassandra` |
| Apache Hive | `hive` | none. The image configures no authentication. |
| Trino, Presto | `trino`, `presto` | none |
| SingleStore | `root` | `container.Password` |
| Apache Impala | `impala`, the user the image runs as | none. The image configures no authentication. |

Several products also have an ordinary user that their setup creates, each
named `dbmeta_user` with `container.Password`. On Couchbase it is
`container.CouchbaseUser` (D96). On SurrealDB it is `container.SurrealDBUser`,
a user on the database `dbmeta` in the namespace `dbmeta` (D103). On Neo4j it
is `container.Neo4jUser`, with the role `publisher`, and the setup also makes
the database `dbmeta` (D106). ArangoDB, CrateDB, Databend, rqlite,
Apache Pinot and Apache Druid have one too, and D112 and D113 say what each
can do. InfluxDB 1 and 2 have `container.InfluxDBUser`, who can only read
`dbmeta` (D114). libSQL has `container.LibSQLUser`, whose token,
`container.LibSQLUserToken`, has the claim `{"a":"ro"}` and can read and not
write (D153). The standalone Avatica
server has `container.AvaticaUser`, who can read DBMETA.READABLE and nothing
else (D155). InfluxDB 3 Core has none, because it cannot make a principal
with fewer rights than its administrator, and Apache Phoenix has none,
because it checks users only through Kerberos. CouchDB and
TerminusDB have `dbmeta_user`, who can read `dbmeta` and cannot change its
design. Qdrant, Weaviate, Meilisearch and Typesense have a key that can only
read, which goes by the name `dbmeta_user` in the DSN. CockroachDB and TiDB
have `dbmeta_owner`, who owns `dbmeta`, and `dbmeta_user`, who can only read
it. MongoDB, Elasticsearch and Dgraph have `dbmeta_user`, who can only read.
YDB has `dbmetauser`, because YDB allows no underscore in a user name.
ClickHouse has `dbmeta_user`, who can read and write the database `dbmeta` and
read `system.processes`. Its HTTP interface, 8123, is on the second host port,
and the `api` field names it.
Virtuoso, Milvus, Alternator, OpenSearch, Solr, Drill, Fuseki, PostgREST,
Stardog, GraphDB and VoltDB have `dbmeta_user`, who can only read. Cassandra
and ScyllaDB have `container.CassandraUser`, a role that can log in, is no
superuser, and holds no permission. It reads `system` and `system_schema`, and
it cannot read the tables that hold roles and permissions (D195). QuestDB
has `container.QuestDBUser`, the user of its PostgreSQL interface that can
only read. Chroma, Spanner, BigQuery, Vitess,
DynamoDB, Cosmos and ksqlDB have none, and D118 says why. `dsn --json`
prints each in the `principals` field, after the administrator, with its own
connection string (D102). Every other ordinary user is created by the test
that needs it and dropped when that test ends.

## Native clients

`dbrun cli <name>` runs the command line client that the vendor ships for the
product, connected to the server that `dbrun` started. It is the same idea as
`dbrun usql <name>`, with the client of the product in place of `usql`. It
starts nothing and it needs the server to be running. It runs the client that
is on your `PATH`, attached to your terminal, with the arguments that follow
`--`. D236 has the design.

If the client is not on the `PATH`, `cli` says which command is missing and
which product it belongs to, and it offers `dbrun usql <name>`, which needs
only `usql`. `cli` names one server. It refuses a selector that expands to
more than one, so `dbrun cli postgres` is the newest PostgreSQL, and the
command says which release that is first.

`--as` picks the principal, by role or by name, as `dsn --json` prints them.
Without it the client connects as the administrator. `--print` prints the
command line and the names of the environment variables, and runs nothing. It
masks the password as `xxxxx` and never prints the value of a variable.

A hosted service works when its client reads the password from the
environment. Redshift, Neon and PlanetScale do. `dbrun cli redshift` reads the
connection string that `dbrun` resolves (D117) in memory and builds the call
from its host, port, user and database. The password goes only in `PGPASSWORD`
or `MYSQL_PWD`, and the connection string never reaches an argument, an error
or a log. `--as` is not supported for a hosted service, because `dbrun`
resolves one credential for each service. Put the user in that credential.

The product data in `container/` and `hosted/` holds each client: the command, and a
function from the host, the port, the user, the password and the database to
the arguments and the environment variables. `container` still starts and
runs nothing.

### The password

The password goes in an environment variable of the client where the client
reads one, such as `PGPASSWORD`, `MYSQL_PWD` and `SQLCMDPASSWORD`. It is not
an argument, because a process list shows every argument to every user of the
machine. For `cockroach` and `bendsql` the variable holds the whole
connection string.

These clients take the password only as an argument, or read it from a file
that `dbrun` does not write. `cli` prints a note to standard error before
it runs one of them. The password is the fixed one of every container here, and
the container is a throwaway on a development machine, so the cost is small.

| Client | Why the password is an argument |
| --- | --- |
| `sqlplus` | it reads the password only in the connect string |
| `cqlsh` | it reads the password from a credentials file, or from a prompt |
| `mongosh` | it has no environment variable for the password |
| `hdbsql` | its password store needs a step that `dbrun` does not take |
| `arangosh` | it has no environment variable for the password |
| `rqlite` | it reads the password only as `user:password` |
| `cbq` | it has no environment variable for the password |
| `ksql` | it has no environment variable for the password |
| `exaplus` | it has no environment variable for the password |

### Which client each product has

| Command | Products |
| --- | --- |
| `psql` | PostgreSQL, CrateDB, QuestDB |
| `cockroach sql` | CockroachDB |
| `mysql` | MySQL, TiDB, Vitess, SingleStore |
| `mariadb` | MariaDB |
| `sqlcmd` | SQL Server, on a container and on a machine |
| `sqlplus` | Oracle |
| `clickhouse-client` | ClickHouse, on the native port |
| `cqlsh` | Cassandra, ScyllaDB |
| `mongosh` | MongoDB |
| `trino`, `presto-cli` | Trino, Presto |
| `isql-fb` | Firebird. Upstream names it `isql`, which is also the unixODBC tool. |
| `hdbsql` | SAP HANA |
| `beeline` | Apache Hive |
| `impala-shell` | Apache Impala |
| `exaplus` | Exasol |
| `vsql` | Vertica |
| `surreal sql` | SurrealDB |
| `arangosh` | ArangoDB |
| `influx` | InfluxDB 1 |
| `rqlite` | rqlite |
| `cbq` | Couchbase |
| `ksql` | ksqlDB |
| `bendsql` | Databend |
| `sqlline`, `sqlline-thin.py` | Avatica, Phoenix |
| `spanner-cli` | the Spanner emulator |
| `psql` | the hosted services Redshift and Neon, with TLS required |
| `mysql` | the hosted service PlanetScale, with TLS required |
| `sqlite3`, `duckdb` | the embedded SQLite3 and moderncsqlite, and DuckDB. They open the file. |

Only `psql`, `mysql` and `mariadb` were run against a server when this was
written. The other forms come from the options each client documents, and
`TestTheNativeCallHidesThePassword` checks their shape and not their effect.

A product that has none says why in its `client` field, and
`TestEveryServerNamesAClientOrSaysWhy` fails until it does. Today these have
none:

| Products | Why |
| --- | --- |
| Qdrant, Chroma, Weaviate, Milvus | a vector database that answers over HTTP or gRPC, with no shell |
| Meilisearch, Typesense, Solr, Elasticsearch, OpenSearch | a search engine that answers over HTTP, with no shell |
| CouchDB, Dgraph, Druid, Pinot, GraphDB, Fuseki, PostgREST | the server answers over HTTP, with no shell |
| DynamoDB, Alternator, Cosmos, BigQuery | an emulator of a hosted service that answers over HTTP |
| Neo4j | `cypher-shell` speaks Bolt, and the image publishes only the HTTP port |
| libSQL, Drill, Spanner Omni | the shell is inside the image or the jar, and the host has none |
| TerminusDB, Stardog | the command runs one request for each call, and opens no shell |
| VoltDB | its shell is called `sqlcmd`, as the SQL Server one is |
| Virtuoso | the entry publishes the HTTP port, and its `isql` shell is on another port |
| YDB | the `ydb` command runs one statement for each call, and its login options were not measured |
| InfluxDB 2 and 3 | the command runs one request for each call and opens no shell |
| chai, csvq | a Go library with no shell |
| Athena, BigQuery, Cosmos, Databricks, DynamoDB, MaxCompute, Snowflake, Spanner, Tablestore | a hosted service whose client takes a key file, a configuration file or an argument for its secret, or opens no shell. The `client` field of the service in `hosted/hosted.go` says which. Use `dbrun usql`. |

## License files

Stardog, GraphDB and Volt Active Data do not start without a license file
that a person downloads, and each vendor gives one only after a signup. A
coding agent never signs up or downloads one. The maintainers provision each file, the
same way they provision a hosted credential.

`dbrun` finds a product's file in the first of two places that has one:

1. The path in `DBMETA_<PRODUCT>_LICENSE`, such as `DBMETA_STARDOG_LICENSE`.
2. The file `<product>` in `$XDG_CONFIG_HOME/dbmeta/licenses`, such as
   `~/.config/dbmeta/licenses/stardog`.

`dbrun` lists the product's releases only while it finds the file, and mounts
the file read only where the product reads it. No model reads any of the
three, so every release of them is Staged, and CI has no file for any of them
either. See D118 and D119.

## Output

Every command prints for a person by default. `list`, `dsn`, `status` and
`version` also print JSON with `--json`, and `--names` shortens the JSON of
`list` and `dsn` to a list of names, which is what a CI matrix takes.

The JSON is a list of objects, one for each server that the selector names,
with these fields:

| Field | What it holds |
| --- | --- |
| `name` | the server name, such as `couchbase-8.0.3` |
| `product` | the product, such as `couchbase` |
| `release` | the release, such as `8.0.3`. An embedded database has none. |
| `kind` | `container`, `machine`, `embedded` or `hosted` |
| `directory` | true for an embedded database that is a directory, chai and csvq (D116) |
| `tier` | `tested`, `nightly`, `verified` or `staged` |
| `cadence` | for a Staged release only, `tested`, `nightly` or `verified`: how often it is tested once a model reads it. A project that runs Staged releases, such as dbimp, runs the tested ones on each push and the nightly ones at night (D120) |
| `dialect` | the dbmeta dialect, which is the dburl driver name, such as `couchbase`. It is empty until dbimp settles the name, as for Apache Pinot (D112) |
| `env` | the environment variable that dbmeta's tests read the DSN from, such as `DBMETA_COUCHBASE` |
| `also`, `alsoEnv` | every other dialect the server answers, and the variable of each, which dbrun sets to the same DSN. InfluxDB 3 answers `influxql` beside `influxdb` (D114) |
| `dsn` | the connection string that the Go driver takes |
| `url` | the dburl URL, which is what `dburl.Open` and `usql` take |
| `api` | the `http://` address of the server's HTTP API, with credentials, which dbimp's tools read. It is absent for a server that has none (D167) |
| `secondAddress` | the host and port of a container's second port, such as the controller of Pinot, and absent when it has none (D124) |
| `credential` | for a hosted service, where its connection string came from, such as `env DBMETA_SNOWFLAKE_DSN`. It never holds the secret (D117) |
| `license` | the license file on the host that dbrun mounts, for a product that needs one (D118) |
| `viewer` | for a machine, the port of its screen viewer |
| `principals` | every user a test reaches the server as, the administrator first. Each has `role`, which is `administrator` or `user`, `user`, `dsn`, `url` and, where the server has one, `api` |

The `dsn` and `url` fields can differ. The `dsn` field is what `sql.Open`
takes for the driver that dbmeta tests with, and the `url` field is what
`dburl` parses. On MySQL the driver takes a form that is not a URL. On
Couchbase both are the same `couchbase://` URL. On Cassandra and ScyllaDB the
`dsn` is a `cassandra://` URL with the options `connectTimeout=30s` and
`timeout=30s`, because the driver reads only that scheme. The `url` has no
options, and on ScyllaDB it keeps the `scylla://` scheme that dburl reads as
another name for `cassandra` (D195).

On libSQL, Neo4j, ArangoDB, SurrealDB, InfluxDB 1 and 2, Druid, Drill, Solr,
Elasticsearch, OpenSearch and DynamoDB, which Alternator shares, the `dsn` is
the same URL as the `url`, because dbimp's driver for each takes only that form,
and the `http://` address of the HTTP API is the `api` (D167). On SurrealDB
and Neo4j the `url` names the database in its path, such as
`neo4j://neo4j:<password>@127.0.0.1:<port>/dbmeta` (D109). On libSQL it ends
in `?tls=false` (D153). On InfluxDB 1 and 2 it names the database `dbmeta`
(D165).

On the standalone Avatica server and Phoenix the `dsn` is the `http://`
address, which is also the `api`, and the `url` is the `avatica://` form that
dbimp's driver takes, with no path (D155). No dbmeta model reads them yet.
On rqlite and InfluxDB 3 both are the same URL, `rqlite://` and
`influxdb://`, because dbimp's drivers take only that form.

A plain `dsn` prints the name and the URL on one line, separated by spaces. It
does not print the bare URL. Use `dsn --json` in a script.

`status --json` prints the running servers with every field above, and five
more. With `-a`, it prints the stopped servers too. It always prints each
embedded database and each hosted service that the selector names. With no
selector, that is every one.

| Field | What it holds |
| --- | --- |
| `state` | `running` for a container, `answering` or `starting` for a machine, `moved` for a container whose port no longer matches the list, `stopped` for one that is stopped, which only `-a` prints, `embedded` for an embedded database, and `hosted` for a hosted service |
| `owner` | who started the server, and empty when it has no owner |
| `ownerName` | the friendly name the owner gave itself with `DBMETA_OWNER_NAME`, when it gave one |
| `mine` | whether the owner is you |
| `started` | when the server last started, in RFC 3339, as `inspect` writes it in JSON under podman and docker |

`version --json` prints one object for each running server, with `name`,
`display` for the line a person reads, and `versions`, which maps each key
the server reports to its version. The empty key is the main version. A
server whose version cannot be read has an `error` field instead, and the
command then exits 1.

## Exit status

`dbrun` exits 0 when every server it was asked about succeeded, and 1 for any
failure. It does not tell an unknown name apart from a server that did not
start. An error goes to standard error with the prefix `dbrun:`, and each
server that failed also prints a line on standard output that names it.

`start` exits 0 only after the server answered its readiness check and its
setup finished. `test` exits 1 when a test failed.

## What start guarantees

`start` returns after three things, in this order:

1. The container runs, or `dbrun` created it from the image, which it pulls or
   builds when it is missing.
2. The server answered. A container answers its readiness command, which runs
   inside it. A machine, and a container whose image has no shell, answers a
   connection from the host through the driver and the version query.
3. The setup of the product finished, if the product has one. The setup runs
   inside the container on every start. It creates the users or the catalog
   that the tests read, and it is safe to run twice. If it fails, `dbrun`
   prints what it said and runs it again, up to three times, 10 seconds apart
   (D105).

A server waits 90 seconds by default. A product that needs longer names its
own time. SAP HANA, Oracle, Apache Hive, Vertica, Apache Pinot, Apache
Phoenix, Apache Druid, Apache Impala and SingleStore wait 5 minutes. Milvus
and ksqlDB wait 3 minutes. `--timeout` sets another.

A server that answered is not always a server that is fully warm. Couchbase
updates its indexes after a write rather than with it, so a test that writes
and then reads asks for `scan_consistency=request_plus` (D96).

## Lifecycle

| | container | machine | embedded | hosted |
| --- | --- | --- | --- | --- |
| `start` | creates or resumes it | starts the provisioned machine | prints where the file will be, and gives csvq its sample files | prints where the connection string came from |
| `stop` | stops it and keeps it | stops it and keeps it | nothing to do | nothing to do |
| `remove` | deletes it. `--seed` also deletes the kept database of `oracle-19c` | deletes it, after asking | deletes the file | nothing to do |
| after `test` | removed, unless `--keep` | kept, because it takes an hour to rebuild, unless `--remove` | kept, unless `--remove` | nothing to keep |

`oracle-19c` keeps its database. The first `start` builds it, which takes up to
half an hour, and every later `start` of a new container copies it with
`cp --reflink=auto`, which on btrfs takes no time. It runs on a 2.3 GB image
that `dbrun` builds from the 7 GB one, and it needs 8g. Only podman does this.
See D248.

An embedded database runs in the process that opens it and has no server.
SQLite and DuckDB have dbmeta models. moderncsqlite is SQLite without cgo,
a second driver that the sqlite3 model reads, with a file of its own beside
the sqlite3 one. chai and csvq have no model yet, and `dbrun` knows them so
that a test or `usql` can find them (D116). chai and csvq are a directory
rather than a file.

The files live under `$XDG_DATA_HOME/dbmeta/embedded` and stay after a test,
so that `dbrun usql sqlite3` opens what the test built. csvq reads a
directory of CSV files as its tables, so `start`, `test` and `usql` put four
sample files in it: `author.csv`, `book.csv`, `region.csv` and
`shipment.csv`, the core tables of D53. A file that is there already is kept.
`dbrun remove csvq` deletes the directory, and the next command gives the
samples again.

## Hosted services

A hosted service runs somewhere else, such as Snowflake, BigQuery or Neon, and
`dbrun` reaches it with a connection string that you provision. `hosted/`
names every service `dbrun` knows, with the form of its connection string.
A service appears in `list`, `status` and every other command only while its
connection string resolves, and a person without an account never sees it
(D117).

`dbrun` reads the connection string from the first of these that has one:

1. The variable `DBMETA_<NAME>_DSN`, such as `DBMETA_SNOWFLAKE_DSN`.
2. The file `<name>` in `$XDG_CONFIG_HOME/dbmeta/credentials`. Make it
   readable by you alone, with `chmod 600`, or `dbrun` refuses it.
3. The program `dbmeta-credential-<name>` on your path, which prints the
   connection string. Write one to read a password manager.

The connection string of Snowflake has the form
`snowflake://user:key@host/database/schema?role=r&warehouse=w`. The password
of the URL is the private key of the user, as the base64url text, with no
padding, of its PKCS8 DER bytes. The query takes only `role`, `warehouse`,
`timeout` and `timezone`, and the driver of dbimp refuses any other key, such as
`authenticator` or `privateKey`. A host without a suffix is not valid, so give
the full name that ends in `.snowflakecomputing.com`. See D213.

If a driver reads a secret by itself, the connection string holds no secret.
BigQuery and Spanner hold the path of a key file in the key `credential_file`
of the URL, and the file is the secret. The lesser principal of a service is
the file `<name>-reader`, which holds a URL of the same form with the key of
the reader (D218, D229). `dbrun` also sets `GOOGLE_APPLICATION_CREDENTIALS` to
`gcp/<name>.json` in `$XDG_CONFIG_HOME/dbmeta`, when the file is there and the
variable is unset, for a driver that reads it. The drivers of dbimp do not.

Spanner has two test binaries (D231). The hosted Cloud Spanner uses the driver of
dbimp, which reads the URL of the credential file as it is, and the key
`database_role` names a role. Spanner Omni speaks gRPC only, so its tests use
go-sql-spanner, in a binary that the build tag `omni` makes. Both drivers register
the name `spanner`, so no one binary holds both. `dbrun test spanner` runs the
default binary and `dbrun test spanner-2026.r4-lts` runs the Omni one. A default
`dbrun` cannot read the version of Omni, and `dbrun version` says so. Build
`dbrun` with `-tags omni` for that.

The URL of BigQuery is
`bigquery://<project>/<location>/<dataset>?credential_file=<path of the key file>`,
and the model reads that one dataset. The reader has its own key file in its own
URL, and the parity test connects with it (D220, D229).

The connection string of Athena has the form
`athena://<key id>:<secret>@athena.<region>.amazonaws.com/<database>?workgroup=<workgroup>&output=s3://<bucket>/<path>/`.
The key `output` is where the results go, and the workgroup of the test account
forces it. The fixture puts its tables under `tables/dbmeta/` of the bucket that
the key names. The driver is `github.com/xo/dbimp/athena`, which dburl v0.50.0
names. It binds with the ExecutionParameters of the service, returns a NULL as
nil, and reads no credential from the environment. The lesser principal of
Athena is the file `athena-reader` in `$XDG_CONFIG_HOME/dbmeta/credentials`, which
holds a URL of its own (D222, D229). `dsn` masks the secret and prints the key
id.

The connection string of Databricks has the form
`databricks://token:<personal access token>@<workspace>.cloud.databricks.com/<warehouse id>?catalog=<catalog>&schema=<schema>`.
The model reads the catalog and the schema that the string names, and the tests
build their fixture in that schema. The driver is `github.com/xo/dbimp/databricks`,
which dburl v0.50.0 names, and it speaks the SQL Statement Execution API over
HTTPS and writes no log. The warehouse is shared with dbimp and stops after ten
minutes without a statement. The first statement after a stop waits for it to
start, up to a minute, and the free edition has a daily quota of compute, so run
the tests once and not in a loop. The lesser principal is the file
`databricks-reader` in `$XDG_CONFIG_HOME/dbmeta/credentials` (D224, D229).

The connection string of Cosmos DB has the form
`cosmos://<user>:<account key, percent encoded>@<account>.documents.azure.com/<database>`.
The user is any word and the account key is the password. dbsetup made two files in
`$XDG_CONFIG_HOME/dbmeta/credentials`: `cosmos`, which holds the primary key of the
account, and `cosmos-reader`, which holds the read-only key. Both keys are account wide, and
they also reach the database of dbimp, so no test touches a database other than `dbmeta`.
The driver is `github.com/xo/dbimp/cosmos`, which dburl v0.50.0 names, and usql still uses
gocosmos. The tests add the container `book` to the path for the statements that read the
scripts of a container, and `dsn` masks the key (D228). The database `dbmeta` has 400
request units a second that its containers share, so run the tests once and not in a loop.

The connection string of MaxCompute has the form
`maxcompute://<key id>:<secret>@service.<region>.maxcompute.aliyun.com/<project>`.
The key id and the secret are the access key of a RAM user of Alibaba Cloud. The
files are `maxcompute` for the administrator and `maxcompute-reader` for the reader.
The driver is `github.com/xo/dbimp/maxcompute`, which dburl v0.54.0 names (D243). The project must hold the views of
INFORMATION_SCHEMA, which the administrator makes once with
`install package Information_Schema.systables;`, and the views show a new object
after about an hour, so the fixture stays up between runs (D237, D240). The reader
needs CreateInstance on the project, or the service refuses every statement. The
driver retries a connection that the endpoint resets (D243). The tests need
more than ten minutes, so run them with `GOFLAGS=-timeout=60m`. `dsn` masks the key
id and the secret.

`dsn` masks the secret, and `dsn --reveal` prints it. `usql` passes the
connection string in a temporary usql configuration file rather than on the
command line, so that no process list shows it. `test` sets `DBMETA_<NAME>`,
named for the service rather than its dialect. A hosted service that a
model reads is Verified, and the rest are Staged, so CI never runs one (D119).
Neon, Redshift, Snowflake, Cloud Spanner, BigQuery, Amazon Athena, Databricks,
Cosmos DB and MaxCompute are Verified (D216, D220, D222, D224, D228, D237). The emulator entry of Cosmos DB
stays Staged, because the model reads the hosted account. Cloud Spanner, DynamoDB, BigQuery and Cosmos DB also have a
container that runs on one machine: Spanner Omni and the Cloud Spanner
emulator, and the emulators of the other three.

Do not put a connection string in a file in this repository, and do not paste
one into a command that others can see.

## Environment variables

| Variable | What it does |
| --- | --- |
| `DBMETA_RUNNER` | `podman` or `docker`. Without it, `dbrun` uses podman, and docker when podman is absent. CI sets `docker`. |
| `DBMETA_OWNER` | Who you are, for the owner label of each server you create. Without it, `dbrun` uses the session of a coding agent, and then the login name. |
| `DBMETA_<NAME>_DSN` | The connection string of a hosted service, such as `DBMETA_SNOWFLAKE_DSN`. The service appears only while it is set, or while its credential file or helper has one (D117). |
| `DBMETA_<PRODUCT>_LICENSE` | The path of the license file of a product that needs one, such as `DBMETA_STARDOG_LICENSE`. The product appears only while it or `$XDG_CONFIG_HOME/dbmeta/licenses/<product>` names a file (D118). |
| `XDG_CONFIG_HOME` | Where `dbmeta/credentials` lives, the directory of credential files for the hosted services. It defaults to `~/.config`. |
| `DBMETA_OWNER_NAME` | The friendly name of your session, such as `dbimp`, which `status` shows beside the owner. A coding agent sets it on every command (D115). |
| `DBMETA_TEST_BINARY` | A test binary built with `go test -c`. `dbrun test` runs it instead of compiling the tests. CI sets it (D82). |
| `DBMETA_TEST_BINARY_OMNI` | The same for Spanner Omni, built with `go test -tags omni -c`. `dbrun test spanner-<release>` runs it. Without it, `dbrun` runs `go test -tags omni`. It never runs the default binary for Omni (D231). |
| `DBMETA_TEST_RUN` | A pattern for `go test -run`. `dbrun test` runs only the tests that match, which saves a hosted service from a full run. |
| `DBMETA_VM_STATE` | Where the disks of the virtual machines live. They are tens of gigabytes each. |
| `DBMETA_ORACLE_STATE` | Where the Oracle 19c checkout and installer archive live. |
| `DBMETA_SEED_STATE` | Where `oracle-19c` keeps its golden database and the copy a container runs on. It is large and works best on btrfs (D248). |
| `DBMETA_CLUSTER_STATE` | Where each cluster keeps its kubeconfig and its owner. It defaults to `~/.local/share/dbmeta/clusters`. |
| `DBMETA_EMBEDDED_STATE` | Where the files and directories of the embedded databases live. |
| `DBMETA_<DIALECT>` | The DSN that dbmeta's tests read, such as `DBMETA_COUCHBASE`. A server with no dialect yet uses its product, such as `DBMETA_PINOT` (D112), and moderncsqlite uses `DBMETA_MODERNCSQLITE` (D116). `dbrun test` sets it, and each `alsoEnv` variable too (D114). A test skips when it is not set. |

## Using dbrun from another repository

Another repository, such as `usql`, `dbimp` or a driver, uses the same servers
in the same way. Check out dbmeta, run `dbrun` from its `test` directory, and
read the connection string from `dsn --json`. A CI workflow checks out a pinned
dbmeta commit from `main`. A server that dbmeta's list does not name yet gets
its entry in dbmeta first. [`CONTAINERS.md`](CONTAINERS.md) holds the steps,
and the work happens in a dbmeta session or goes to a maintainer. A server that no
dbmeta model reads is Staged, so dbmeta's CI never runs it. Select it by
name, or with the selector `staged` (D119). To run the ones you need on each
push and the rest at night, filter `dbrun list --json staged` on `cadence`,
as dbimp does (D120).

`dbrun usql` runs the `usql` on your `PATH` and passes only the URL. To run a
`usql` that you built, or to pass it flags, read the URL yourself:

```bash
./usql -c 'select 1' "$(dbrun dsn --json postgres-18 | jq -r '.[0].url')"
```

usql's own container tests, in `drivers` and `drivers/metadata`, start their
own containers through dockertest. Those containers run outside `dbrun`, and
outside its limit of eight.

## When something goes wrong

- A container did not start. The error holds every line that podman or docker
  printed, joined into one line. It leaves out the hint of docker,
  `Run 'docker run --help' for more information`, which says nothing about
  the cause. If podman says that the name is already in use, the error also
  names the `podman rm --storage` command that clears it.
- The container stopped before the server answered. `dbrun` ends the wait at
  once, and the error ends with the last 20 lines of the log.
- A server never answered. The error ends with the last 20 lines of the
  container's log. Run `dbrun logs <name>` to read all of it. Then run
  `dbrun remove <name>` and `dbrun start <name>` to build it fresh. A
  container that did not start stays behind until you remove it.
- A server runs and every connection is refused. Run `dbrun status`. If it
  says the server runs on another port than the list asks for, run
  `dbrun start <name>`, which rebuilds the container. If the server runs and
  belongs to another owner, `start` refuses. Ask its owner.
- A start is refused because eight servers run and none is yours. Stop one of
  your own servers, or ask the owner of one. `dbrun` names each server and its
  owner in the refusal.
- A `stop` or `remove` is refused because the server belongs to another owner.
  Leave it, and ask its owner.
- A server was stopped while you used it. Its owner stopped it, somebody
  passed `--force`, or it had no owner and somebody stopped it by name. Run
  `dbrun start <name>` to resume it, and tell the person.
- The setup failed. The error ends with the last lines of the setup's output.

## What dbrun does not start

- Products that are only a cloud service, such as Snowflake, Databricks and
  Athena. There is no server to run. BigQuery and Cloud Spanner are cloud
  services too, and `dbrun` starts the BigQuery emulator, Spanner Omni and the Cloud Spanner
  emulator, as `bigquery-<release>`, `spanner-<release>` and
  `spanneremulator-<release>`.
- Products that are out of scope, which are Db2 and Netezza (D130, D132).
  Neither can be tested here.

## What dbrun does not do

The maintainers chose on 2026-09-27 to leave these as they are for now (D98):

- Every failure exits 1.
- A plain `dsn` prints two columns rather than the bare URL.
- `dsn` prints one scheme for each product.
- A server cannot be pinned against being stopped for room. Only its owner
  stops it, which covers most of the need.
