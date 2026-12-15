package container

import "github.com/xo/dbmeta"

// The Elasticsearch releases dbrun starts.
//
// models/elasticsearch reads them through the driver of github.com/xo/dbimp,
// which sends SQL to /_sql on the HTTP interface, and which dburl's
// elasticsearch scheme opens (D177). They were here first for the tests of
// that driver (D118).
//
// # The range
//
// docker.io/library/elasticsearch builds each release tag once, and three
// lines still get releases. Checked on 2026-12-14, 9.5.7 and 9.4.10 were built
// on 2026-12-11 and 8.19.26 on 2026-12-02, and 9.3.8, of 2026-08-11, looks
// finished. The rule in D112 gives 9.4.10 and 9.5.7. 8.19 is still
// patched and is what many servers run, so it is the floor, 9.5.7 is the
// ceiling, and 9.4.10 is kept between them. The image is under the Elastic License 2.0,
// the SSPL or the AGPL, and the basic license it makes for itself includes
// security and SQL.
//
// # The users
//
// The image gives the administrator elastic [Password]. Security is on and
// TLS is off, so a password works over plain HTTP. Init makes the role
// dbmeta_role, which can read the indices whose names start with dbmeta,
// [ElasticsearchUser] with that role, and the index dbmeta.
//
// The role also holds the cluster privilege cluster:monitor/main. It is the
// action behind GET /, which the driver sends to read the release, so
// without it the user is refused with HTTP 403 and Dialect.Version fails. It
// is the smallest privilege that works. The named privilege monitor holds it
// and a great deal more. See D192.

// ElasticsearchUser can read the indices whose names start with dbmeta, and
// read the release of the server.
// Its password is [Password].
const ElasticsearchUser = "dbmeta_user"

// esCurl is a curl of the HTTP interface as the administrator.
const esCurl = "curl -sf -o /dev/null -u 'elastic:" + Password + "' -H 'Content-Type: application/json' "

// elasticsearch is the Elasticsearch image.
var elasticsearch = product{
	dialect: dbmeta.Elasticsearch,
	name:    "elasticsearch",
	client:  NoClient("a search engine that answers over HTTP, with no shell"),
	image:   "docker.io/library/elasticsearch",
	port:    9200,
	env: map[string]string{
		"ELASTIC_PASSWORD":                     Password,
		"discovery.type":                       "single-node",
		"xpack.security.enabled":               "true",
		"xpack.security.http.ssl.enabled":      "false",
		"xpack.security.transport.ssl.enabled": "false",
		"xpack.ml.enabled":                     "false",
		"ES_JAVA_OPTS":                         "-Xms1g -Xmx1g",
	},
	ready: []string{"sh", "-c", esCurl + `-d '{"query":"SELECT 1"}' 'http://127.0.0.1:9200/_sql?format=json'`},
	init: []string{"sh", "-c", `set -e
` + esCurl + `-X PUT -d '{"cluster":["cluster:monitor/main"],"indices":[{"names":["dbmeta*"],"privileges":["read","view_index_metadata"]}]}' http://127.0.0.1:9200/_security/role/dbmeta_role
` + esCurl + `-X PUT -d '{"password":"` + Password + `","roles":["dbmeta_role"]}' http://127.0.0.1:9200/_security/user/` + ElasticsearchUser + `
` + esCurl + `-I http://127.0.0.1:9200/dbmeta || ` + esCurl + `-X PUT http://127.0.0.1:9200/dbmeta`},
	dsn:   keyURL("elasticsearch", "elastic"),
	api:   keyHTTP("elastic", Password),
	users: []Principal{{Role: User, User: ElasticsearchUser, dsn: keyURL("elasticsearch", ElasticsearchUser), api: keyHTTP(ElasticsearchUser, Password)}},
}

// Elasticsearch is every Elasticsearch release dbrun starts.
//
// models/elasticsearch reads them. None runs in CI, because the image pull failed
// there often enough to fail the whole run (D277). A person runs them before a
// release.
var Elasticsearch = list{}.add(elasticsearch, Verified, "8.19.26", "9.5.7").
	add(elasticsearch, Verified, "9.4.10")
