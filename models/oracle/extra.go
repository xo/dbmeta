package oracle

import (
	"database/sql"

	"github.com/xo/dbmeta"
)

// notGeneratedNotNull excludes the check constraint Oracle writes for a NOT
// NULL.
//
// The dictionary records a NOT NULL as a check constraint with a generated
// name, and D49 says that is not a constraint row. Both the constraint query
// and the constraint column query need the rule, and writing it twice is how
// they came apart: ConstraintColumns dropped every check rather than only
// these, so a real check had a row in one query and no columns in the other.
//
// A CHECK written without a name gets a generated name too, so the name alone
// dropped it as well. From 12c the condition is text in search_condition_vc,
// and only a condition of the form "COL" IS NOT NULL is excluded. Before
// 12c the condition is a LONG, which a WHERE cannot read, so 11g still drops
// an unnamed check. usql found an unnamed check missing on 2026-09-30.
var notGeneratedNotNull = dbmeta.Choice{
	{Query: `AND NOT (c.constraint_type = 'C'` +
		` AND c.generated = 'GENERATED NAME' AND c.constraint_name LIKE 'SYS_C%')`},
	{Min: v12, Query: `AND NOT (c.constraint_type = 'C'` +
		` AND c.generated = 'GENERATED NAME' AND c.search_condition_vc LIKE '"%" IS NOT NULL')`},
}

func registerExtra() {
	// \d NAME, the constraint section.
	//
	// Oracle names the kinds with one letter and the letters are its own, so
	// they are translated to the words psql uses. R is a foreign key because
	// Oracle calls it a referential constraint, and C covers both a check and
	// a NOT NULL, which D49 says is not a constraint row, so the NOT NULL
	// ones are filtered out by their generated search condition.
	dbmeta.Constraints.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Constraint]{
		Stmt: dbmeta.Stmt{
			always(`SELECT c.owner AS "schema"`),
			always(`, c.table_name AS "table"`),
			always(`, c.constraint_name AS "name"`),
			always(`, CASE c.constraint_type`),
			always(`    WHEN 'P' THEN 'primary key' WHEN 'U' THEN 'unique'`),
			always(`    WHEN 'R' THEN 'foreign key' WHEN 'C' THEN 'check'`),
			always(`    WHEN 'V' THEN 'check option' WHEN 'O' THEN 'read only'`),
			always(`    ELSE LOWER(c.constraint_type) END AS "type"`),
			// search_condition is a LONG. search_condition_vc is the same
			// thing as a VARCHAR2 and arrived in 12c, so an older release
			// reads the LONG and a newer one reads the string.
			dbmeta.Choice{
				{Query: `, c.search_condition AS "definition"`},
				{Min: v12, Query: `, c.search_condition_vc AS "definition"`},
			},
			always(`, CASE c.deferrable WHEN 'DEFERRABLE' THEN 1 ELSE 0 END AS "deferrable"`),
			always(`, CASE c.deferred WHEN 'DEFERRED' THEN 1 ELSE 0 END AS "deferred"`),
			always(`, NULL AS "comment"`),
			// ENABLED checks every new row. DISABLED checks none, whether or not
			// the constraint is also marked RELY. VALIDATED says whether the
			// rows that were there before are known to satisfy it, and Enforced
			// does not hold that. See D206.
			always(`, CASE c.status WHEN 'ENABLED' THEN 1 ELSE 0 END AS "enforced"`),
			always(`FROM all_constraints c`),
			notSystem("WHERE", "c.owner"),
			notGeneratedNotNull,
			always(`AND (@schema IS NULL OR c.owner LIKE @schema)`),
			always(`AND (@parent IS NULL OR c.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR c.constraint_name LIKE @name)`),
			always(`ORDER BY c.owner, c.table_name, c.constraint_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"}, {Name: "name"},
			{Name: "type", Desc: "the psql word for Oracle's one letter kind"},
			{Name: "definition", Desc: "the check condition, absent for a key"},
			{Name: "deferrable"}, {Name: "deferred"},
			{Name: "comment", Desc: "always absent: Oracle records no comment on a constraint"},
			{
				Name: "enforced",
				Desc: "true when the status is ENABLED, which checks every new row, and false for DISABLED. VALIDATED or NOT VALIDATED is not returned. See D206",
			},
		},
		Params: childParams("table", "constraint"),
		Scan: func(rows *sql.Rows) (dbmeta.Constraint, error) {
			var v dbmeta.Constraint
			err := rows.Scan(&v.Schema, &v.Table, &v.Name, &v.Type, &v.Definition,
				&v.Deferrable, &v.Deferred, &v.Comment, &v.Enforced)
			return v, err
		},
	})

	// The columns of each constraint, in order, with what a foreign key
	// points at. D46 added this kind because both consumers need it.
	dbmeta.ConstraintColumns.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.ConstraintColumn]{
		Stmt: dbmeta.Stmt{
			always(`SELECT /*+ ` + noFeedback + ` */ SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, cc.owner AS "schema"`),
			always(`, cc.table_name AS "table"`),
			always(`, cc.constraint_name AS "constraint"`),
			always(`, cc.column_name AS "name"`),
			// A check constraint has no position, because its columns are
			// the ones its condition names rather than an ordered list.
			always(`, NVL(cc.position, 1) AS "ordinal"`),
			always(`, CASE WHEN r.owner IS NULL THEN NULL`),
			always(`    ELSE SYS_CONTEXT('USERENV', 'DB_NAME') END AS "foreign_catalog"`),
			always(`, r.owner AS "foreign_schema"`),
			always(`, r.table_name AS "foreign_table"`),
			always(`, rc.column_name AS "foreign_name"`),
			always(`FROM all_cons_columns cc`),
			always(`JOIN all_constraints c`),
			always(`  ON c.owner = cc.owner AND c.constraint_name = cc.constraint_name`),
			// The constraint a foreign key points at, and the column of it in
			// the same position.
			always(`LEFT JOIN all_constraints r`),
			always(`  ON r.owner = c.r_owner AND r.constraint_name = c.r_constraint_name`),
			always(`LEFT JOIN all_cons_columns rc`),
			always(`  ON rc.owner = r.owner AND rc.constraint_name = r.constraint_name`),
			always(`  AND rc.position = cc.position`),
			notSystem("WHERE", "cc.owner"),
			always(`AND c.constraint_type IN ('P', 'U', 'R', 'C')`),
			notGeneratedNotNull,
			always(`AND (@schema IS NULL OR cc.owner LIKE @schema)`),
			always(`AND (@parent IS NULL OR cc.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR cc.constraint_name LIKE @name)`),
			always(`ORDER BY cc.owner, cc.table_name, cc.constraint_name, cc.position`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "table"},
			{Name: "constraint"}, {Name: "name"}, {Name: "ordinal"},
			{Name: "foreign_catalog"}, {Name: "foreign_schema"},
			{Name: "foreign_table"}, {Name: "foreign_name"},
		},
		Params: childParams("table", "constraint"),
		Scan: func(rows *sql.Rows) (dbmeta.ConstraintColumn, error) {
			var v dbmeta.ConstraintColumn
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Table, &v.Constraint,
				&v.Name, &v.Ordinal, &v.ForeignCatalog, &v.ForeignSchema,
				&v.ForeignTable, &v.ForeignName)
			return v, err
		},
	})

	// \di.
	dbmeta.Indexes.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Index]{
		Stmt: dbmeta.Stmt{
			always(`SELECT /*+ ` + quickPlan + ` */ SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, i.owner AS "schema"`),
			always(`, i.table_name AS "table"`),
			always(`, i.index_name AS "name"`),
			always(`, LOWER(i.index_type) AS "type"`),
			always(`, CASE i.uniqueness WHEN 'UNIQUE' THEN 1 ELSE 0 END AS "unique"`),
			// Oracle has no flag for this. An index is the primary key's when
			// a primary key constraint names it.
			always(`, CASE WHEN c.constraint_type = 'P' THEN 1 ELSE 0 END AS "primary"`),
			always(`, NULL AS "comment"`),
			always(`, i.owner AS "owner"`),
			always(`, CASE WHEN i.temporary = 'Y' THEN 'temporary' ELSE 'permanent' END AS "persistence"`),
			// See Tables for why only an index of the connected user has a size.
			always(`, CASE WHEN i.owner = USER THEN NVL(sg.bytes, 0) END AS "size"`),
			// A partitioned index has a status of N/A, because each partition
			// has its own, and that is no answer.
			always(`, CASE i.status WHEN 'VALID' THEN 1 WHEN 'UNUSABLE' THEN 0 END AS "valid"`),
			// An index organized table is stored in its primary key index.
			always(`, CASE WHEN i.index_type LIKE 'IOT%' THEN 1 ELSE 0 END AS "clustered"`),
			always(`, CASE c.deferrable WHEN 'DEFERRABLE' THEN 1 WHEN 'NOT DEFERRABLE' THEN 0 END AS "deferrable"`),
			always(`, CASE c.deferred WHEN 'DEFERRED' THEN 1 WHEN 'IMMEDIATE' THEN 0 END AS "initially_deferred"`),
			always(`, LTRIM(CASE WHEN i.visibility = 'INVISIBLE' THEN ', invisible' END`),
			always(`  || CASE WHEN i.compression = 'ENABLED' THEN ', compress=' || i.prefix_length END`),
			always(`  || CASE WHEN i.temporary = 'N' AND i.logging = 'NO' THEN ', nologging' END, ', ') AS "options"`),
			always(`, LOWER(c.constraint_type) AS "constraint_type"`),
			always(`FROM all_indexes i`),
			// The constraint that owns the index, which is one row for each
			// index. A primary key and a unique constraint can share an index,
			// and then the primary key wins.
			always(`LEFT JOIN (SELECT k.owner, k.index_name, MIN(k.constraint_type) AS constraint_type,`),
			always(`    MIN(k.deferrable) AS deferrable, MIN(k.deferred) AS deferred`),
			always(`  FROM all_constraints k WHERE k.constraint_type IN ('P', 'U') AND k.index_name IS NOT NULL`),
			always(`  GROUP BY k.owner, k.index_name) c`),
			always(`  ON c.owner = i.owner AND c.index_name = i.index_name`),
			always(`LEFT JOIN (SELECT s.segment_name, SUM(s.bytes) AS bytes FROM user_segments s`),
			always(`  WHERE s.segment_type IN ('INDEX', 'INDEX PARTITION', 'INDEX SUBPARTITION')`),
			always(`  GROUP BY s.segment_name) sg ON sg.segment_name = i.index_name`),
			notSystem("WHERE", "i.owner"),
			always(`AND (@schema IS NULL OR i.owner LIKE @schema)`),
			always(`AND (@parent IS NULL OR i.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR i.index_name LIKE @name)`),
			always(`ORDER BY i.owner, i.table_name, i.index_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "table"}, {Name: "name"},
			{Name: "type", Desc: "normal, bitmap, iot - top or a domain index"},
			{Name: "unique"},
			{Name: "primary", Desc: "true when a primary key constraint uses this index"},
			{Name: "comment", Desc: "always absent: Oracle records no comment on an index"},
			{Name: "owner", Desc: "the schema of the index"},
			{Name: "persistence", Desc: "temporary for the index of a global temporary table, and permanent otherwise"},
			{Name: "size", Desc: "bytes of the index segments, partitions included. Absent for an index of another schema than the connected user, as for Tables"},
			{Name: "valid", Desc: "false for an UNUSABLE index and absent for a partitioned index, whose status is per partition"},
			{Name: "clustered", Desc: "true for the primary key index of an index organized table, which holds the table"},
			{Name: "deferrable", Desc: "of the primary key or unique constraint that owns the index, and absent for any other index"},
			{Name: "initially_deferred", Desc: "of the same constraint"},
			{Name: "options", Desc: "invisible, compress with the prefix length, and nologging, when they are set. Absent when none is"},
			{Name: "constraint_type", Desc: "p for a primary key and u for a unique constraint, and absent for any other index"},
		},
		Params: childParams("table", "index"),
		Scan: func(rows *sql.Rows) (dbmeta.Index, error) {
			var v dbmeta.Index
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Table, &v.Name, &v.Type,
				&v.Unique, &v.Primary, &v.Comment, &v.Owner, &v.Persistence, &v.Size,
				&v.Valid, &v.Clustered, &v.Deferrable, &v.InitiallyDeferred,
				&v.Options, &v.ConstraintType)
			return v, err
		},
	})

	// The columns of each index, in order.
	dbmeta.IndexColumns.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.IndexColumn]{
		Stmt: dbmeta.Stmt{
			always(`SELECT ic.index_owner AS "schema"`),
			always(`, ic.table_name AS "table"`),
			always(`, ic.index_name AS "index"`),
			always(`, ic.column_name AS "name"`),
			always(`, ic.column_position AS "ordinal"`),
			// A function based index stores its expression separately and
			// puts a generated name in column_name.
			always(`, e.column_expression AS "expression"`),
			always(`, CASE ic.descend WHEN 'DESC' THEN 1 ELSE 0 END AS "descending"`),
			always(`FROM all_ind_columns ic`),
			always(`LEFT JOIN all_ind_expressions e`),
			always(`  ON e.index_owner = ic.index_owner AND e.index_name = ic.index_name`),
			always(`  AND e.column_position = ic.column_position`),
			notSystem("WHERE", "ic.index_owner"),
			always(`AND (@schema IS NULL OR ic.index_owner LIKE @schema)`),
			always(`AND (@parent IS NULL OR ic.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR ic.index_name LIKE @name)`),
			always(`ORDER BY ic.index_owner, ic.index_name, ic.column_position`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"}, {Name: "index"}, {Name: "name"},
			{Name: "ordinal"},
			{Name: "expression", Desc: "set for a function based index"},
			{Name: "descending"},
		},
		Params: childParams("table", "index"),
		Scan: func(rows *sql.Rows) (dbmeta.IndexColumn, error) {
			var v dbmeta.IndexColumn
			err := rows.Scan(&v.Schema, &v.Table, &v.Index, &v.Name, &v.Ordinal,
				&v.Expression, &v.Descending)
			return v, err
		},
	})

	// \ds.
	dbmeta.Sequences.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Sequence]{
		Stmt: dbmeta.Stmt{
			always(`SELECT s.sequence_owner AS "schema"`),
			always(`, s.sequence_name AS "name"`),
			always(`, 'NUMBER' AS "data_type"`),
			// last_number is the value that the next NEXTVAL gives, which is what a
			// copy must start with. Oracle does not record START WITH.
			always(`, s.last_number AS "start"`),
			always(`, s.min_value AS "minimum"`),
			always(`, s.max_value AS "maximum"`),
			always(`, s.increment_by AS "increment"`),
			always(`, CASE s.cycle_flag WHEN 'Y' THEN 1 ELSE 0 END AS "cycles"`),
			always(`, '' AS "owned_by"`),
			always(`, NULL AS "comment"`),
			always(`, s.cache_size AS "cache_size"`),
			always(`FROM all_sequences s`),
			notSystem("WHERE", "s.sequence_owner"),
			always(`AND (@schema IS NULL OR s.sequence_owner LIKE @schema)`),
			always(`AND (@name IS NULL OR s.sequence_name LIKE @name)`),
			always(`ORDER BY s.sequence_owner, s.sequence_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "name"},
			{Name: "data_type", Desc: "always NUMBER: an Oracle sequence has no declared type"},
			{
				Name: "start",
				Desc: "the value that the next NEXTVAL gives, which is what Oracle keeps: it does not record the START WITH",
			},
			{Name: "minimum"}, {Name: "maximum"}, {Name: "increment"}, {Name: "cycles"},
			{Name: "owned_by", Desc: "always empty: an Oracle sequence is independent of any column"},
			{Name: "comment", Desc: "always absent: Oracle records no comment on a sequence"},
			{Name: "cache_size", Desc: "the values a session takes at once, and zero for NOCACHE"},
		},
		Params: schemaNameSystem("sequence"),
		Scan: func(rows *sql.Rows) (dbmeta.Sequence, error) {
			var v dbmeta.Sequence
			err := rows.Scan(&v.Schema, &v.Name, &v.DataType, &v.Start, &v.Minimum,
				&v.Maximum, &v.Increment, &v.Cycles, dbmeta.NullAsEmpty(&v.OwnedBy), &v.Comment,
				&v.CacheSize)
			return v, err
		},
	})

	// The statement a view selects. D46 added this kind.
	dbmeta.Views.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.View]{
		Stmt: dbmeta.Stmt{
			always(`SELECT SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, v.owner AS "schema"`),
			always(`, v.view_name AS "name"`),
			// text is a LONG. text_vc is the same as a VARCHAR2 and arrived
			// in 18c, so an older release reads the LONG.
			dbmeta.Choice{
				{Query: `, v.text AS "definition"`},
				{Min: v18, Query: `, v.text_vc AS "definition"`},
			},
			always(`, NULL AS "check_option"`),
			always(`, NULL AS "updatable"`),
			always(`, NULL AS "insertable"`),
			always(`, c.comments AS "comment"`),
			always(`FROM all_views v`),
			always(`LEFT JOIN all_tab_comments c`),
			always(`  ON c.owner = v.owner AND c.table_name = v.view_name`),
			notSystem("WHERE", "v.owner"),
			always(`AND (@schema IS NULL OR v.owner LIKE @schema)`),
			always(`AND (@name IS NULL OR v.view_name LIKE @name)`),
			always(`ORDER BY v.owner, v.view_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "name"},
			{Name: "definition", Desc: "the SELECT, stored as a LONG before 18c"},
			{
				Name: "check_option",
				Desc: "always absent: Oracle records WITH CHECK OPTION as a constraint rather than here",
			},
			{Name: "updatable", Desc: "always absent: Oracle decides this per statement"},
			{Name: "insertable", Desc: "always absent, for the same reason"},
			{Name: "comment"},
		},
		Params: schemaNameSystem("view"),
		Scan: func(rows *sql.Rows) (dbmeta.View, error) {
			var v dbmeta.View
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Name, &v.Definition,
				&v.CheckOption, &v.Updatable, &v.Insertable, &v.Comment)
			return v, err
		},
	})

	// The database that the connection is using (D265). In a pluggable
	// database that is the container, which CON_NAME names from 12c. Before
	// that, a database has one name and DB_NAME has it.
	dbmeta.CurrentDatabase.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.DatabaseName]{
		Stmt: dbmeta.Stmt{
			dbmeta.Choice{
				{Query: `SELECT SYS_CONTEXT('USERENV', 'DB_NAME') AS "name" FROM dual`},
				{Min: v12, Query: `SELECT SYS_CONTEXT('USERENV', 'CON_NAME') AS "name" FROM dual`},
			},
		},
		Fields: []dbmeta.Field{
			{Name: "name", Desc: "the pluggable database from 12c, and the database before that"},
		},
		Scan: func(rows *sql.Rows) (dbmeta.DatabaseName, error) {
			var v dbmeta.DatabaseName
			err := rows.Scan(&v.Name)
			return v, err
		},
	})

	// The schema an unqualified name resolves in.
	dbmeta.CurrentSchema.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Schema]{
		Stmt: dbmeta.Stmt{
			always(`SELECT SYS_CONTEXT('USERENV', 'DB_NAME') AS "catalog"`),
			always(`, SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') AS "name"`),
			always(`, SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') AS "owner"`),
			always(`, NULL AS "comment"`),
			always(`FROM dual`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"},
			{Name: "name", Desc: "what ALTER SESSION SET CURRENT_SCHEMA last set, or the user"},
			{Name: "owner", Desc: "the same as the name: an Oracle schema is a user"},
			{Name: "comment", Desc: "always absent"},
		},
		Scan: func(rows *sql.Rows) (dbmeta.Schema, error) {
			var v dbmeta.Schema
			err := rows.Scan(&v.Catalog, &v.Name, &v.Owner, &v.Comment)
			return v, err
		},
	})

	// Who the connection authenticated as. D55 added this kind.
	dbmeta.CurrentUser.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.User]{
		Stmt: dbmeta.Stmt{
			// CURRENT_SCHEMA is the effective one and SESSION_USER is who
			// logged in. ALTER SESSION SET CURRENT_SCHEMA moves the first and
			// leaves the second, which is the distinction D55 reports.
			always(`SELECT SYS_CONTEXT('USERENV', 'CURRENT_USER') AS "name"`),
			always(`, SYS_CONTEXT('USERENV', 'SESSION_USER') AS "session"`),
			always(`FROM dual`),
		},
		Fields: []dbmeta.Field{
			{Name: "name", Desc: "the effective user"},
			{Name: "session", Desc: "the user the connection authenticated as"},
		},
		Scan: func(rows *sql.Rows) (dbmeta.User, error) {
			var v dbmeta.User
			err := rows.Scan(&v.Name, &v.Session)
			return v, err
		},
	})
}

// registerMaterializedViews registers the materialized views with the clauses that
// build and refresh them.
func registerMaterializedViews() {
	dbmeta.MaterializedViews.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.MaterializedView]{
		Stmt: dbmeta.Stmt{
			always(`SELECT v.owner AS "schema"`),
			always(`, v.mview_name AS "name"`),
			// query is a LONG, which a statement can select and cannot join, so it
			// is the only one in the list.
			always(`, v.query AS "definition"`),
			always(`, 'BUILD ' || CASE v.build_mode WHEN 'DEFERRED' THEN 'DEFERRED' ELSE 'IMMEDIATE' END`),
			always(`  || ' REFRESH ' || CASE WHEN v.refresh_method = 'NEVER' THEN 'NEVER' ELSE v.refresh_method END`),
			always(`  || CASE v.refresh_mode WHEN 'COMMIT' THEN ' ON COMMIT' WHEN 'DEMAND' THEN ' ON DEMAND' END`),
			always(`  || CASE v.rewrite_enabled WHEN 'Y' THEN ' ENABLE QUERY REWRITE' END AS "options"`),
			always(`, c.comments AS "comment"`),
			always(`FROM all_mviews v`),
			always(`LEFT JOIN all_tab_comments c`),
			always(`  ON c.owner = v.owner AND c.table_name = v.mview_name`),
			notSystem("WHERE", "v.owner"),
			always(`AND (@schema IS NULL OR v.owner LIKE @schema)`),
			always(`AND (@name IS NULL OR v.mview_name LIKE @name)`),
			always(`ORDER BY v.owner, v.mview_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "name"},
			{Name: "definition", Desc: "the query, which Oracle stores as a LONG"},
			{Name: "options", Desc: "BUILD, REFRESH and ON clauses, and ENABLE QUERY REWRITE when it is on"},
			{Name: "comment"},
		},
		Params: schemaNameSystem("materialized view"),
		Scan: func(rows *sql.Rows) (dbmeta.MaterializedView, error) {
			var v dbmeta.MaterializedView
			err := rows.Scan(&v.Schema, &v.Name, &v.Definition, &v.Options, &v.Comment)
			return v, err
		},
	})
}

// registerSynonyms registers the synonyms of the schemas. A public synonym belongs
// to the schema PUBLIC, which is not one that the dump reads.
func registerSynonyms() {
	dbmeta.Synonyms.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Synonym]{
		Stmt: dbmeta.Stmt{
			always(`SELECT s.owner AS "schema"`),
			always(`, s.synonym_name AS "name"`),
			always(`, s.table_owner AS "target_schema"`),
			always(`, s.table_name AS "target"`),
			always(`, CAST(NULL AS VARCHAR2(128)) AS "target_database"`),
			always(`, s.db_link AS "target_server"`),
			always(`FROM all_synonyms s`),
			notSystem("WHERE", "s.owner"),
			always(`AND (@schema IS NULL OR s.owner LIKE @schema)`),
			always(`AND (@name IS NULL OR s.synonym_name LIKE @name)`),
			always(`ORDER BY s.owner, s.synonym_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "name"},
			{Name: "target_schema", Desc: "the owner of the object, which is absent for a synonym of a remote object that names none"},
			{Name: "target", Desc: "the name of the object"},
			{Name: "target_database", Desc: "always absent: an Oracle synonym names a database link and not a database"},
			{Name: "target_server", Desc: "the database link, and absent for an object of this database"},
		},
		Params: schemaNameSystem("synonym"),
		Scan: func(rows *sql.Rows) (dbmeta.Synonym, error) {
			var v dbmeta.Synonym
			err := rows.Scan(&v.Schema, &v.Name, &v.TargetSchema, &v.Target, &v.TargetDatabase, &v.TargetServer)
			return v, err
		},
	})
}

// registerMaterializedViewLogs lists the logs of the changes to a table. The log table
// is a table to the dictionary, and a dump leaves it out and writes the log. See D296.
func registerMaterializedViewLogs() {
	dbmeta.MaterializedViewLogs.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.MaterializedViewLog]{
		Stmt: dbmeta.Stmt{
			always(`SELECT l.log_owner AS "schema"`),
			always(`, l.master AS "master"`),
			always(`, l.log_table AS "log_table"`),
			always(`, CASE l.primary_key WHEN 'YES' THEN 1 ELSE 0 END AS "primary_key"`),
			always(`, CASE l.rowids WHEN 'YES' THEN 1 ELSE 0 END AS "row_id"`),
			always(`, CASE l.sequence WHEN 'YES' THEN 1 ELSE 0 END AS "sequence"`),
			always(`, CASE l.object_id WHEN 'YES' THEN 1 ELSE 0 END AS "object_id"`),
			always(`, CASE l.include_new_values WHEN 'YES' THEN 1 ELSE 0 END AS "include_new"`),
			always(`, CASE l.filter_columns WHEN 'YES' THEN 1 ELSE 0 END AS "filter_columns"`),
			// The dictionary view of the filter columns is for an administrator only, so the
			// columns come from the log table. Its columns are the filter columns, the columns
			// of the primary key of the master, and columns that end in $$.
			always(`, CASE WHEN l.filter_columns = 'YES' THEN (SELECT `),
			listagg(`'"' || f.column_name || '"'`, "f.column_id"),
			always(` FROM all_tab_columns f WHERE f.owner = l.log_owner AND f.table_name = l.log_table` +
				` AND f.column_name NOT LIKE '%$$' AND NOT EXISTS (SELECT 1 FROM all_constraints k` +
				` JOIN all_cons_columns kc ON kc.owner = k.owner AND kc.constraint_name = k.constraint_name` +
				` WHERE k.constraint_type = 'P' AND k.owner = l.log_owner AND k.table_name = l.master` +
				` AND kc.column_name = f.column_name)) END AS "columns"`),
			always(`FROM all_mview_logs l`),
			notSystem("WHERE", "l.log_owner"),
			always(`AND (@schema IS NULL OR l.log_owner LIKE @schema)`),
			always(`AND (@name IS NULL OR l.master LIKE @name)`),
			always(`ORDER BY l.log_owner, l.master`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "master", Desc: "the table that the log records"},
			{Name: "log_table", Desc: "the table that holds the log"},
			{Name: "primary_key"}, {Name: "row_id"}, {Name: "sequence"}, {Name: "object_id"},
			{Name: "include_new", Desc: "true when an entry holds the new values of a changed row"},
			{Name: "filter_columns", Desc: "true when the log holds columns that a person named"},
			{Name: "columns", Desc: "the columns that a person named, quoted and joined by commas, or absent"},
		},
		Params: schemaNameSystem("log"),
		Scan: func(rows *sql.Rows) (dbmeta.MaterializedViewLog, error) {
			var v dbmeta.MaterializedViewLog
			err := rows.Scan(&v.Schema, &v.Master, &v.LogTable, &v.PrimaryKey, &v.RowID, &v.Sequence, &v.ObjectID,
				&v.IncludeNew, &v.FilterColumns, &v.Columns)
			return v, err
		},
	})
}

// registerViewDependencies lists the relations that each view reads, which a dump needs
// to write one view after the views that it reads. The dictionary keeps them for a view
// and for a materialized view, and a reference over a database link is left out. See D297.
func registerViewDependencies() {
	dbmeta.ViewDependencies.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.ViewDependency]{
		Stmt: dbmeta.Stmt{
			always(`SELECT d.owner AS "schema"`),
			always(`, d.name AS "view"`),
			always(`, d.referenced_owner AS "referenced_schema"`),
			always(`, d.referenced_name AS "referenced"`),
			always(`, CASE d.referenced_type WHEN 'VIEW' THEN 'view' WHEN 'MATERIALIZED VIEW' THEN 'materialized view' ELSE 'table' END AS "referenced_type"`),
			always(`FROM all_dependencies d`),
			always(`WHERE d.type = 'VIEW' AND d.referenced_type IN ('TABLE', 'VIEW', 'MATERIALIZED VIEW')`),
			always(`AND d.referenced_link_name IS NULL`),
			always(`AND NOT (d.owner = d.referenced_owner AND d.name = d.referenced_name)`),
			notSystem("AND", "d.owner"),
			always(`AND (@schema IS NULL OR d.owner LIKE @schema)`),
			always(`AND (@name IS NULL OR d.name LIKE @name)`),
			always(`ORDER BY d.owner, d.name, d.referenced_owner, d.referenced_name`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "view"}, {Name: "referenced_schema"}, {Name: "referenced"}, {Name: "referenced_type"},
		},
		Params: schemaNameSystem("view"),
		Scan: func(rows *sql.Rows) (dbmeta.ViewDependency, error) {
			var v dbmeta.ViewDependency
			err := rows.Scan(&v.Schema, &v.View, &v.ReferencedSchema, &v.Referenced, &v.ReferencedType)
			return v, err
		},
	})
}

// registerSubpartitionTemplates lists the subpartitions that each partition of a table
// gets. HIGH_BOUND is a LONG, which no expression can use, so the rows come apart from
// the partitioned tables. See D297.
func registerSubpartitionTemplates() {
	dbmeta.SubpartitionTemplates.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.SubpartitionTemplate]{
		Stmt: dbmeta.Stmt{
			always(`SELECT t.user_name AS "schema"`),
			always(`, t.table_name AS "table"`),
			always(`, t.subpartition_name AS "name"`),
			always(`, t.subpartition_position AS "position"`),
			always(`, t.high_bound AS "bound"`),
			always(`FROM all_subpartition_templates t`),
			notSystem("WHERE", "t.user_name"),
			always(`AND (@schema IS NULL OR t.user_name LIKE @schema)`),
			always(`AND (@parent IS NULL OR t.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR t.subpartition_name LIKE @name)`),
			always(`ORDER BY t.user_name, t.table_name, t.subpartition_position`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"}, {Name: "name"},
			{Name: "position", Desc: "the order in the template, from one"},
			{Name: "bound", Desc: "the upper bound of a range subpartition or the values of a list one, absent for hash"},
		},
		Params: childParams("table", "subpartition"),
		Scan: func(rows *sql.Rows) (dbmeta.SubpartitionTemplate, error) {
			var v dbmeta.SubpartitionTemplate
			err := rows.Scan(&v.Schema, &v.Table, &v.Name, &v.Position, &v.Bound)
			return v, err
		},
	})
}

// registerSubpartitions lists the subpartitions of every partition. HIGH_VALUE is a LONG,
// so the rows come apart from the partitions. See D299.
func registerSubpartitions() {
	dbmeta.Subpartitions.Register(dbmeta.Oracle, &dbmeta.Binding[dbmeta.Subpartition]{
		Stmt: dbmeta.Stmt{
			always(`SELECT p.table_owner AS "schema"`),
			always(`, p.table_name AS "table"`),
			always(`, p.partition_name AS "partition"`),
			always(`, p.subpartition_name AS "name"`),
			always(`, p.subpartition_position AS "position"`),
			always(`, p.high_value AS "bound"`),
			always(`FROM all_tab_subpartitions p`),
			notSystem("WHERE", "p.table_owner"),
			always(`AND (@schema IS NULL OR p.table_owner LIKE @schema)`),
			always(`AND (@parent IS NULL OR p.table_name LIKE @parent)`),
			always(`AND (@name IS NULL OR p.subpartition_name LIKE @name)`),
			always(`ORDER BY p.table_owner, p.table_name, p.partition_name, p.subpartition_position`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"}, {Name: "partition"}, {Name: "name"},
			{Name: "position", Desc: "the order in the partition, from one"},
			{Name: "bound", Desc: "HIGH_VALUE as the dictionary keeps it, and absent for hash"},
		},
		Params: childParams("table", "subpartition"),
		Scan: func(rows *sql.Rows) (dbmeta.Subpartition, error) {
			var v dbmeta.Subpartition
			err := rows.Scan(&v.Schema, &v.Table, &v.Partition, &v.Name, &v.Position, &v.Bound)
			return v, err
		},
	})
}
