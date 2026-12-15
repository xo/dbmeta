package container

import (
	"fmt"
	"net/url"

	"github.com/xo/dbmeta"
)

// The CockroachDB releases dbmeta is tested against.
//
// CockroachDB speaks the PostgreSQL wire protocol, and usql reaches it with
// the scheme cockroachdb, which dburl sends to pgx. It has a dialect of its
// own, cockroachdb, from dburl v0.35.0, and models/cockroachdb reads it. The
// model shares most of the postgres model's statements, because CockroachDB
// imitates PostgreSQL's catalog. See D123.
//
// # The range
//
// docker.io/cockroachdb/cockroach builds each point release tag once, so the
// rule in D112 applies: the newest release of each of the last two lines.
// Checked on 2026-12-14, the newest lines are 26.4 and 26.3, and the releases
// are v26.4.2 and v26.3.7, both of 2026-12-03. 26.2 is a third line, and it is
// kept too with its newest release, v26.2.14, of 2026-12-09. v24.3.38, of
// 2026-12-02, is kept as well, because 24.3 is the oldest line with
// long term support that is still patched, to 2027-05-05. CockroachDB is under
// the CockroachDB Software License, which is source available and needs no
// license key for a single node.
//
// # The users
//
// The image makes certificates and runs the server in secure mode.
// --accept-sql-without-tls lets a password log in without TLS, which is what
// sslmode=disable asks for. The check and Init log in as root with its client
// certificate, so they work before root has a password. Init gives root
// [Password] and makes the database dbmeta, owned by [CockroachDBOwner], and
// [CockroachDBUser], who can connect to it. That is the superuser, the owner
// and the grantee that PostgreSQL has. Every user can create a table in the
// schema public, as on PostgreSQL 14 and older, so Init gives the schema to
// the owner and takes that right from everybody else.

// CockroachDBOwner owns the database dbmeta. Its password is [Password].
const CockroachDBOwner = "dbmeta_owner"

// CockroachDBUser can connect to the database dbmeta. Its password is
// [Password].
const CockroachDBUser = "dbmeta_user"

// cockroachSQL runs SQL as root with the client certificate.
const cockroachSQL = "cockroach sql --certs-dir=/cockroach/certs --host=127.0.0.1"

// cockroachdb is the CockroachDB image.
var cockroachdb = product{
	dialect:   dbmeta.CockroachDB,
	name:      "cockroachdb",
	client:    cockroachClient(),
	image:     "docker.io/cockroachdb/cockroach",
	tagPrefix: "v",
	port:      26257,
	env: map[string]string{
		// The usage report that goes to the vendor. It is read before the
		// first start.
		"COCKROACH_SKIP_ENABLING_DIAGNOSTIC_REPORTING": "true",
	},
	args:  []string{"start-single-node", "--accept-sql-without-tls"},
	ready: []string{"sh", "-c", cockroachSQL + " -e 'SELECT 1'"},
	init: []string{"sh", "-c", cockroachSQL + ` -e "
ALTER USER root WITH PASSWORD '` + Password + `';
CREATE USER IF NOT EXISTS ` + CockroachDBOwner + ` WITH PASSWORD '` + Password + `';
CREATE USER IF NOT EXISTS ` + CockroachDBUser + ` WITH PASSWORD '` + Password + `';
CREATE DATABASE IF NOT EXISTS dbmeta;
ALTER DATABASE dbmeta OWNER TO ` + CockroachDBOwner + `;
GRANT CONNECT ON DATABASE dbmeta TO ` + CockroachDBUser + `;
ALTER SCHEMA dbmeta.public OWNER TO ` + CockroachDBOwner + `;
REVOKE CREATE ON SCHEMA dbmeta.public FROM public;"`},
	dsn: cockroachURL("postgres", "root"),
	url: cockroachURL("cockroachdb", "root"),
	users: []Principal{
		{Role: User, User: CockroachDBOwner, dsn: cockroachURL("postgres", CockroachDBOwner), url: cockroachURL("cockroachdb", CockroachDBOwner)},
		{Role: User, User: CockroachDBUser, dsn: cockroachURL("postgres", CockroachDBUser), url: cockroachURL("cockroachdb", CockroachDBUser)},
	},
}

// cockroachURL is the address of the database dbmeta as one user, with the
// scheme pgx takes or the one usql takes.
func cockroachURL(scheme, user string) func(port int) string {
	return func(port int) string {
		return fmt.Sprintf("%s://%s:%s@127.0.0.1:%d/dbmeta?sslmode=disable",
			scheme, user, url.QueryEscape(Password), port)
	}
}

// CockroachDB is every CockroachDB release dbmeta is tested against.
//
// The newest of the last two lines on every push, and the oldest line with
// long term support at night. They were the cadence each had while it was
// Staged (D120).
var CockroachDB = list{}.add(cockroachdb, Verified, "26.2.14", "26.3.7").
	add(cockroachdb, Verified, "24.3.38").
	add(cockroachdb, Verified, "26.4.2")
