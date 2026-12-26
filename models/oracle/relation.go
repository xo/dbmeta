package oracle

import (
	"database/sql"

	"github.com/xo/dbmeta"
)

// The releases a fragment gates on.
var (
	// v12 is where the identity column and search_condition_vc arrived.
	v12 = dbmeta.V(12)
	// v122 is where LISTAGG took an ON OVERFLOW clause.
	v122 = dbmeta.V(12, 2)
	// v18 is where all_views.text_vc arrived.
	v18 = dbmeta.V(18)
	// v23 is where the SQL domain arrived, with it all_domains.
	v23 = dbmeta.V(23)
)

// listagg builds a LISTAGG over a correlated subquery.
//
// LISTAGG returns a VARCHAR2, and a VARCHAR2 holds 4000 bytes. Before 12.2
// going past that raises ORA-01489 and the whole query fails, so a schema
// nobody calls unusual can stop a metadata read. 12.2 added ON OVERFLOW
// TRUNCATE, which cuts the string and appends a count instead. The fragment
// takes it where the release has it. Both sides return one VARCHAR2 column,
// which is what rule 3 asks.
func listagg(expr, order string) dbmeta.Choice {
	return dbmeta.Choice{
		{Query: `LISTAGG(` + expr + `, ', ') WITHIN GROUP (ORDER BY ` + order + `)`},
		{Min: v122, Query: `LISTAGG(` + expr + `, ', ' ON OVERFLOW TRUNCATE)` +
			` WITHIN GROUP (ORDER BY ` + order + `)`},
	}
}

// The schemas Oracle keeps for itself.
//
// Oracle has no flag for this. There is no "is this a system user" column, so
// the list is written out, which is what every other tool that reads this
// dictionary does. It is long because an Oracle install creates a lot of
// users that nobody calls a schema.
const systemSchemas = `'SYS', 'SYSTEM', 'SYSAUX', 'OUTLN', 'DBSNMP', 'APPQOSSYS',
	'CTXSYS', 'MDSYS', 'OLAPSYS', 'ORDDATA', 'ORDPLUGINS', 'ORDSYS', 'SI_INFORMTN_SCHEMA',
	'WMSYS', 'XDB', 'ANONYMOUS', 'APEX_PUBLIC_USER', 'FLOWS_FILES', 'LBACSYS',
	'AUDSYS', 'GSMADMIN_INTERNAL', 'GSMCATUSER', 'GSMUSER', 'DIP', 'ORACLE_OCM',
	'REMOTE_SCHEDULER_AGENT', 'SYSBACKUP', 'SYSDG', 'SYSKM', 'SYSRAC', 'SYS$UMF',
	'DVSYS', 'DVF', 'GGSYS', 'PDBADMIN', 'XS$NULL', 'DBSFWUSER', 'MDDATA'`

// notSystem filters the system schemas out unless the caller asks for them.
//
// Oracle has two sources for this and neither answers alone.
//
// all_users.oracle_maintained arrived in 18c and says whether Oracle created
// the user. It is the authority, because it finds what no written list can:
// 19c adds OJVMSYS, 21c adds DGPDB_INT, and 23ai adds BAASSYS, GGSHAREDCAP
// and VECSYS. A list written today goes stale at the next release, and this
// one had: VECSYS objects were reported as somebody's schema.
//
// The written list stays for two reasons. 11g has no such column. And from
// 19c the flag calls PDBADMIN a person's account, which by Oracle's own
// definition it is, because the script that creates the pluggable database
// creates it rather than the catalog scripts. It is the image's administrator
// rather than anybody's schema, so it is excluded by name on every release.
//
// So the test is the list on 11g, and the list and the flag on 18c and later.
//
// The column is named by the caller, because the dictionary spells the owner
// differently from view to view. So is the prefix, because the test is the
// first term of one WHERE and a later term of another.
func notSystem(prefix, col string) dbmeta.Choice {
	named, flagged := systemTest(prefix, col)
	return dbmeta.Choice{{Query: named}, {Min: v18, Query: flagged}}
}

// notSystemAt is notSystem for a query whose own floor is already 18c or
// later. The flag is there on every release such a query runs on, so there is
// nothing to choose between and one fragment says so.
func notSystemAt(floor dbmeta.Version, prefix, col string) dbmeta.Choice {
	_, flagged := systemTest(prefix, col)
	return dbmeta.Choice{{Min: floor, Query: flagged}}
}

// systemTest builds the two forms of the test, ungated. Both are written once
// here, because the same rule written out twice is how two copies come apart.
func systemTest(prefix, col string) (named, flagged string) {
	named = prefix + ` (@with_system = 1 OR ` + col + ` NOT IN (` + systemSchemas + `))`
	// all_users.username is NOT NULL, so this NOT IN cannot go unknown and
	// swallow every row the way a NOT IN over a nullable column can.
	flagged = named + ` AND (@with_system = 1 OR ` + col +
		` NOT IN (SELECT au.username FROM all_users au` +
		` WHERE au.oracle_maintained = 'Y'))`
	return named, flagged
}

// always is a fragment that every release takes.
func always(query string) dbmeta.Choice { return dbmeta.Choice{{Query: query}} }

// schemaNameSystem is the filter set most queries take.
func schemaNameSystem(kind string) []dbmeta.Param {
	return []dbmeta.Param{
		{Name: "schema", Desc: "schema name pattern, empty for every schema", Default: ""},
		{Name: "name", Desc: kind + " name pattern, empty for every one", Default: ""},
		{Name: "with_system", Desc: "include the schemas Oracle keeps for itself", Default: false},
	}
}

// objectType is the word for the kind of the object o. Oracle lists a materialized
// view as a table and again as a materialized view, and mv is its row in all_mviews.
const objectType = `CASE WHEN o.object_type = 'VIEW' THEN 'view'` +
	` WHEN mv.mview_name IS NOT NULL THEN 'materialized view' ELSE 'table' END`

// The hints for a statement that joins several dictionary views. Each of those
// views is a large statement itself, so Oracle spends seconds on the plan and
// milliseconds on the rows. See D339.
const (
	// noFeedback keeps Oracle from making a second plan. The estimates for the
	// dictionary are wrong, so with feedback the second run of a statement cost as
	// much as the first.
	noFeedback = `OPT_PARAM('_optimizer_use_feedback' 'false')`
	// quickPlan also leaves out the steps that cost the most time in the plan. Use
	// it only where the plan that comes out is measured, with a filter and without.
	quickPlan = noFeedback + ` OPT_PARAM('_optimizer_cost_based_transformation' 'off')` +
		` OPT_PARAM('_optimizer_adaptive_plans' 'false') OPT_PARAM('optimizer_dynamic_sampling' 0)`
)

// childParams are the parameters of a kind whose objects belong to another
// object, such as a column to its table. parent filters the object it
// belongs to, and name filters the object itself, as in every other model.
func childParams(parent, kind string) []dbmeta.Param {
	return []dbmeta.Param{
		{Name: "parent", Desc: parent + " name pattern, empty for every " + parent, Default: ""},
		{Name: "schema", Desc: "schema name pattern, empty for every schema", Default: ""},
		{Name: "name", Desc: kind + " name pattern, empty for every " + kind, Default: ""},
		{Name: "with_system", Desc: "include the schemas Oracle keeps for itself", Default: false},
	}
}

// declaredType writes the SQL that gives the declared type of a column or of an
// attribute of a type, from the columns that the dictionary keeps its parts in.
// A type of SYS is one of Oracle, and so is a type that a public synonym
// reaches. PUBLIC owns no type, so neither shows its owner. See D321.
//
// vectorInfo is the SQL for the VECTOR_INFO column of 23ai, which holds the
// dimension count, the format and the storage of a vector column. Oracle writes
// them as VECTOR(3,FLOAT32,DENSE), and this writes VECTOR(3, FLOAT32) as the
// DDL does. A sparse vector keeps its word. Pass NULL where the source has no
// such column. See D322.
func declaredType(name, owner, charLength, dataLength, precision, scale, charUsed, vectorInfo string) string {
	vector := ``
	if vectorInfo != `NULL` {
		vector = ` WHEN ` + name + ` = 'VECTOR' AND ` + vectorInfo + ` IS NOT NULL` +
			`  THEN REPLACE(REPLACE(` + vectorInfo + `, ',DENSE', ''), ',', ', ')`
	}
	return `CASE` +
		` WHEN ` + owner + ` IS NOT NULL AND ` + owner + ` NOT IN ('SYS', 'PUBLIC')` +
		`  THEN '"' || ` + owner + ` || '"."' || ` + name + ` || '"'` +
		vector +
		` WHEN ` + name + ` IN ('VARCHAR2', 'NVARCHAR2', 'CHAR', 'NCHAR')` +
		`  THEN ` + name + ` || '(' || ` + charLength + ` ||` +
		`   CASE WHEN ` + charUsed + ` = 'C' AND ` + name + ` IN ('VARCHAR2', 'CHAR') THEN ' CHAR' END || ')'` +
		` WHEN ` + name + ` IN ('RAW', 'UROWID') THEN ` + name + ` || '(' || ` + dataLength + ` || ')'` +
		` WHEN ` + name + ` = 'FLOAT' THEN 'FLOAT(' || ` + precision + ` || ')'` +
		` WHEN ` + name + ` = 'NUMBER' THEN` +
		`  CASE WHEN ` + precision + ` IS NULL AND ` + scale + ` IS NULL THEN 'NUMBER'` +
		`   WHEN ` + precision + ` IS NULL THEN 'NUMBER(*,' || ` + scale + ` || ')'` +
		`   WHEN ` + scale + ` = 0 THEN 'NUMBER(' || ` + precision + ` || ')'` +
		`   ELSE 'NUMBER(' || ` + precision + ` || ',' || ` + scale + ` || ')' END` +
		` ELSE ` + name + ` END`
}

func registerRelations() {
	// \dn. A schema is a user in Oracle, so this reads the users.
	dbmeta.Schemas.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Schema]{
		Stmt: dbmeta.Stmt{
			always(`SELECT SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, u.username AS "name"`),
			// A schema and its owner are the same user, which is what having
			// no schema object separate from the user means.
			always(`, u.username AS "owner"`),
			always(`, NULL AS "comment"`),
			always(`FROM all_users u`),
			notSystem("WHERE", "u.username"),
			always(`AND (@name IS NULL OR u.username LIKE @name)`),
			always(`ORDER BY u.username`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog", Desc: "the database name: Oracle has one per instance"},
			{Name: "name"},
			{Name: "owner", Desc: "the same as the name: an Oracle schema is a user"},
			{Name: "comment", Desc: "always absent: Oracle records no comment on a user"},
		},
		Params: []dbmeta.Param{
			{Name: "name", Desc: "schema name pattern, empty for every schema", Default: ""},
			{Name: "with_system", Desc: "include the schemas Oracle keeps for itself", Default: false},
		},
		Scan: func(rows *sql.Rows) (dbmeta.Schema, error) {
			var v dbmeta.Schema
			err := rows.Scan(&v.Catalog, &v.Name, &v.Owner, &v.Comment)
			return v, err
		},
	})

	// \dt, \dv and bare \d. Tables and views in one answer, which is the
	// shape psql uses, joined to the comment the dictionary keeps separately.
	//
	// The hint keeps the optimizer from pushing the join into all_tables. With
	// fresh dictionary statistics it expects one row from all_objects, which
	// holds thousands, and it then runs all_tables once for each object. The
	// statement took more than 200 seconds on 19c and 26ai, and 5 seconds with
	// the hint. See D255.
	dbmeta.Tables.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Table]{
		Stmt: dbmeta.Stmt{
			always(`SELECT /*+ NO_PUSH_PRED(t) ` + quickPlan + ` */ SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, o.owner AS "schema"`),
			always(`, o.object_name AS "name"`),
			always(`, ` + objectType + ` AS "type"`),
			always(`, c.comments AS "comment"`),
			// A table belongs to the schema and the schema is the user, so the
			// owner of the table is the owner of the schema. See D206.
			always(`, o.owner AS "owner"`),
			always(`, CASE WHEN t.temporary = 'Y' THEN 'temporary' ELSE 'permanent' END AS "persistence"`),
			// An index organized table keeps its rows in its primary key index,
			// and a table in a cluster keeps them with the other tables of the
			// cluster. A view has no storage.
			always(`, CASE WHEN t.table_name IS NULL THEN NULL`),
			always(`    WHEN t.iot_type = 'IOT' THEN 'index organized'`),
			always(`    WHEN t.cluster_name IS NOT NULL THEN 'cluster'`),
			always(`    ELSE 'heap' END AS "access_method"`),
			// USER_SEGMENTS is the only view of segments that every user can
			// read, and it holds the segments of the user. DBA_SEGMENTS needs
			// SELECT_CATALOG_ROLE, and a statement that names it fails for
			// every user without it. So the size is known for a table of the
			// connected user and absent for any other. A table that has no
			// rows has no segment yet, from 11.2, and that is a size of zero.
			always(`, CASE WHEN o.owner = USER AND t.table_name IS NOT NULL THEN NVL(sg.bytes, 0) END AS "size"`),
			always(`, t.num_rows AS "rows"`),
			always(`, LTRIM(CASE WHEN t.temporary = 'Y' THEN ', on_commit=' ||`),
			always(`    CASE t.duration WHEN 'SYS$TRANSACTION' THEN 'delete_rows' ELSE 'preserve_rows' END END`),
			always(`  || CASE WHEN t.temporary = 'N' AND t.logging = 'NO' THEN ', nologging' END`),
			always(`  || CASE WHEN t.iot_type IS NULL AND t.pct_free NOT IN (0, 10) THEN ', pctfree=' || t.pct_free END`),
			always(`  || CASE WHEN t.compression = 'ENABLED' THEN ', compress=' || LOWER(NVL(t.compress_for, 'basic')) END`),
			always(`  || CASE WHEN t.row_movement = 'ENABLED' THEN ', row_movement' END`),
			always(`  || CASE WHEN t.read_only = 'YES' THEN ', read_only' END, ', ') AS "options"`),
			always(`, CASE WHEN pol.object_name IS NULL THEN 0 ELSE 1 END AS "row_security"`),
			always(`, CASE WHEN pol.object_name IS NULL THEN 0 ELSE 1 END AS "row_security_forced"`),
			// An object table is made of a type.
			// A relational table is in ALL_TABLES, so only a table that is not there
			// can be an object table, and the view of object tables is read for it alone.
			always(`, CASE WHEN o.object_type = 'TABLE' AND t.table_name IS NULL THEN (SELECT ot.table_type_owner || '.' || ot.table_type`),
			always(`    FROM all_object_tables ot WHERE ot.owner = o.owner AND ot.table_name = o.object_name) END AS "of_type"`),
			always(`FROM all_objects o`),
			always(`LEFT JOIN all_tab_comments c`),
			always(`  ON c.owner = o.owner AND c.table_name = o.object_name`),
			always(`LEFT JOIN all_tables t`),
			always(`  ON t.owner = o.owner AND t.table_name = o.object_name`),
			always(`LEFT JOIN all_mviews mv`),
			always(`  ON mv.owner = o.owner AND mv.mview_name = o.object_name`),
			always(`LEFT JOIN (SELECT s.segment_name, SUM(s.bytes) AS bytes FROM user_segments s`),
			always(`  WHERE s.segment_type IN ('TABLE', 'TABLE PARTITION', 'TABLE SUBPARTITION')`),
			always(`  GROUP BY s.segment_name) sg ON sg.segment_name = o.object_name`),
			// A virtual private database policy is on the object, and a policy
			// that is switched off restricts nothing.
			always(`LEFT JOIN (SELECT DISTINCT p.object_owner, p.object_name FROM all_policies p`),
			always(`  WHERE p.enable = 'YES') pol ON pol.object_owner = o.owner AND pol.object_name = o.object_name`),
			always(`WHERE o.object_type IN ('TABLE', 'VIEW')`),
			// A nested table or an overflow segment is a table to the
			// dictionary and not a table to a person.
			always(`AND o.secondary = 'N'`),
			notSystem("AND", "o.owner"),
			always(`AND (@schema IS NULL OR o.owner LIKE @schema)`),
			always(`AND (@name IS NULL OR o.object_name LIKE @name)`),
			always(`AND (@types IS NULL OR ` + dbmeta.InList(`@types`, objectType) + `)`),
			always(`ORDER BY o.owner, o.object_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "name"},
			{Name: "type", Desc: "table, view or materialized view"},
			{Name: "comment", Desc: "the COMMENT ON TABLE, which Oracle keeps in its own view"},
			{Name: "owner", Desc: "the schema, because the owner of a table is the user whose schema it is in"},
			{Name: "persistence", Desc: "temporary for a global temporary table and permanent for every other relation"},
			{Name: "access_method", Desc: "heap, index organized or cluster, and absent for a view"},
			{
				Name: "size",
				Desc: "bytes of the table segments, partitions included, and not the indexes or the LOBs. Absent for a table of another schema than the connected user, because only USER_SEGMENTS is readable by every user",
			},
			{Name: "rows", Desc: "NUM_ROWS of the last statistics gathering, which is absent for a table that was never analyzed"},
			{
				Name: "options",
				Desc: "on_commit for a temporary table, and nologging, pctfree, compress, row_movement and read_only when they are not the default. Absent when none is set",
			},
			{Name: "row_security", Desc: "true when an enabled virtual private database policy is on the object"},
			{Name: "row_security_forced", Desc: "the same value: a policy applies to the owner of the table"},
			{Name: "of_type", Desc: "the object type of an object table, as owner.type, and absent for any other table"},
		},
		Params: append(schemaNameSystem("table"), dbmeta.TypesParam()),
		Scan: func(rows *sql.Rows) (dbmeta.Table, error) {
			var v dbmeta.Table
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Name, &v.Type, &v.Comment,
				&v.Owner, &v.Persistence, &v.AccessMethod, &v.Size, &v.Rows,
				&v.Options, &v.RowSecurity, &v.RowSecurityForced, &v.OfType)
			return v, err
		},
	})
}

func registerColumns() {
	// \d NAME. The column list, with the primary key flag D47 requires and
	// the comment Oracle keeps in a view of its own.
	dbmeta.Columns.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Column]{
		Stmt: dbmeta.Stmt{
			always(`SELECT /*+ ` + noFeedback + ` */ SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, c.owner AS "schema"`),
			always(`, c.table_name AS "table"`),
			always(`, c.column_name AS "name"`),
			// An invisible column has no column_id, and comes after the others.
			always(`, NVL(c.column_id, 1000 + c.internal_column_id) AS "ordinal"`),
			// The declared type, with the length, the precision and the scale,
			// which is what a person reads and what a script needs. all_tab_cols
			// keeps them in columns of their own. A type that a person made
			// carries its owner, and a type of Oracle does not.
			// A REF column reports the type that it points at, so ALL_REFS says which
			// column is a reference. Only a column of a type that a person made can be
			// one, and the view is read for those columns alone.
			always(`, CASE WHEN c.data_type_owner IS NOT NULL AND EXISTS (SELECT 1 FROM all_refs rf`),
			always(`    WHERE rf.owner = c.owner AND rf.table_name = c.table_name AND rf.column_name = c.column_name)`),
			// A vector column keeps its dimensions and format in VECTOR_INFO, which
			// arrived in 23ai. An older release has no such column. See D322.
			dbmeta.Choice{
				{Query: `    THEN 'REF ' ELSE '' END || ` + declaredType("c.data_type", "c.data_type_owner", "c.char_length",
					"c.data_length", "c.data_precision", "c.data_scale", "c.char_used", "NULL") + ` AS "data_type"`},
				{Min: v23, Query: `    THEN 'REF ' ELSE '' END || ` + declaredType("c.data_type", "c.data_type_owner", "c.char_length",
					"c.data_length", "c.data_precision", "c.data_scale", "c.char_used", "c.vector_info") + ` AS "data_type"`},
			},
			// Oracle records nullability as a Y or an N rather than a
			// boolean, because it had no boolean type until 23ai.
			always(`, CASE c.nullable WHEN 'Y' THEN 1 ELSE 0 END AS "nullable"`),
			// data_default is a LONG, and a LONG cannot be joined, compared,
			// or wrapped in most functions. It is selected bare and scanned
			// as text, which is the only thing a LONG allows.
			always(`, c.data_default AS "default"`),
			always(`, CASE WHEN k.column_name IS NULL THEN 0 ELSE 1 END AS "primary_key"`),
			// An identity column arrived in 12c. Older releases have no such
			// thing, so the column is padded with NULL rather than a literal
			// and Field.Min says the difference. See docs/NULLS.md.
			dbmeta.Choice{
				{Query: `, NULL AS "identity"`},
				{Min: v12, Query: `, (SELECT LOWER(ic.generation_type) FROM all_tab_identity_cols ic` +
					` WHERE ic.owner = c.owner AND ic.table_name = c.table_name` +
					` AND ic.column_name = c.column_name) AS "identity"`},
			},
			// A virtual column is Oracle's generated column, and it is
			// reported from 11g on.
			always(`, NULLIF(c.virtual_column, 'NO') AS "generated"`),
			always(`, m.comments AS "comment"`),
			// The collation of a column arrived in 12.2. A type that is not text
			// has none.
			dbmeta.Choice{
				{Query: `, NULL AS "collation"`},
				{Min: v122, Query: `, c.collation AS "collation"`},
			},
			// An invisible column is hidden and made by a person. The system makes the
			// other hidden columns, such as the one behind a function based index. The
			// invisible column and the view column USER_GENERATED arrived in 12c, so no
			// column is invisible before it.
			dbmeta.Choice{
				{Query: `, 0 AS "invisible"`},
				{Min: v12, Query: `, CASE WHEN c.hidden_column = 'YES' AND c.user_generated = 'YES' THEN 1 ELSE 0 END AS "invisible"`},
			},
			// A nested table column has a type that a person made, so the view of nested
			// tables is read for those columns alone.
			always(`, CASE WHEN c.data_type_owner IS NOT NULL THEN (SELECT nt.table_name FROM all_nested_tables nt`),
			always(`    WHERE nt.owner = c.owner AND nt.parent_table_name = c.table_name`),
			always(`    AND nt.parent_table_column = c.column_name) END AS "nested_storage"`),
			always(`FROM all_tab_cols c`),
			always(`LEFT JOIN all_col_comments m`),
			always(`  ON m.owner = c.owner AND m.table_name = c.table_name` +
				` AND m.column_name = c.column_name`),
			// The primary key columns, reached once rather than per row.
			always(`LEFT JOIN (`),
			always(`  SELECT cc.owner, cc.table_name, cc.column_name`),
			always(`  FROM all_cons_columns cc`),
			always(`  JOIN all_constraints k2 ON k2.owner = cc.owner`),
			always(`    AND k2.constraint_name = cc.constraint_name AND k2.constraint_type = 'P'`),
			always(`) k ON k.owner = c.owner AND k.table_name = c.table_name` +
				` AND k.column_name = c.column_name`),
			// A hidden column is one the system made, such as the one behind
			// a function based index. Nobody asked for it and psql shows no
			// equivalent.
			dbmeta.Choice{
				{Query: `WHERE c.hidden_column = 'NO'`},
				{Min: v12, Query: `WHERE (c.hidden_column = 'NO' OR (c.hidden_column = 'YES' AND c.user_generated = 'YES'))`},
			},
			notSystem("AND", "c.owner"),
			always(`AND (@schema IS NULL OR c.owner LIKE @schema)`),
			always(`AND (@parent IS NULL OR c.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR c.column_name LIKE @name)`),
			always(`ORDER BY c.owner, c.table_name, NVL(c.column_id, 1000 + c.internal_column_id)`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "table"}, {Name: "name"},
			{Name: "ordinal"},
			{
				Name: "data_type",
				Desc: "the declared type with its length, precision and scale, such as VARCHAR2(200 CHAR) or NUMBER(14,2). A type that a person made has its owner in quotes",
			},
			{Name: "nullable"},
			{Name: "default", Desc: "the DEFAULT text, which Oracle stores as a LONG"},
			{Name: "primary_key"},
			{
				Name: "identity", Min: v12,
				Desc: "always or by default for an identity column, absent for any other and before 12c where Oracle had none",
			},
			{Name: "generated", Desc: "set for a virtual column"},
			{Name: "comment", Desc: "the COMMENT ON COLUMN"},
			{Name: "collation", Min: v122, Desc: "the collation of a text column, absent before 12.2 where Oracle had none per column"},
			{Name: "invisible", Desc: "true for an INVISIBLE column, which is hidden from SELECT * and from an INSERT with no column list"},
			{Name: "nested_storage", Desc: "the table that stores a nested table column, absent for any other column"},
		},
		Params: childParams("table", "column"),
		Scan: func(rows *sql.Rows) (dbmeta.Column, error) {
			var v dbmeta.Column
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Table, &v.Name, &v.Ordinal,
				&v.DataType, &v.Nullable, trimDefault(&v.Default), &v.PrimaryKey,
				&v.Identity, &v.Generated, &v.Comment, &v.Collation, &v.Invisible, &v.NestedStorage)
			return v, err
		},
	})
}
