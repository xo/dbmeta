package sqlserver

import (
	"database/sql"

	"github.com/xo/dbmeta"
)

// Schemas, tables, columns, indexes, constraints, sequences, views and
// triggers.

// tableType is the word for the kind of the table t, from 2016, where
// temporal_type and is_external arrived.
const tableType = `CASE WHEN t.temporal_type = 2 THEN 'system versioned table'` +
	` WHEN t.is_external = 1 THEN 'external table' ELSE 'table' END`

// inTypes is the condition that item is one of the types in @types. It is
// dbmeta.InList with +, which is how SQL Server joins strings.
func inTypes(item string) string {
	return `(',' + @types + ',') LIKE ('%,' + ` + item + ` + ',%')`
}

// v12 is SQL Server 2014, which added memory optimized tables and with them
// sys.tables.durability and is_memory_optimized.
var v12 = dbmeta.V(12)

// space is a derived table of the pages allocated to each index of each
// object, which a statement joins on the object and the index.
//
// It reads sys.partitions and sys.allocation_units, and it does not read
// sys.dm_db_partition_stats. That view needs VIEW DATABASE STATE, and a
// statement that names it is refused for a principal without it, which refuses
// the whole kind. The catalog views show what the caller can see and
// refuse nothing.
//
// An allocation unit belongs to its partition by hobt_id for in row and
// overflow data, and by partition_id for LOB data. The two are two joins
// because one join on a CASE of the two is nested loops with a seek for each
// partition, and it took 11 seconds for 4000 tables where this takes 15
// milliseconds. A columnstore index keeps its segments in
// sys.internal_partitions, so those are added. See D206.
const space = `(SELECT u.object_id, u.index_id, SUM(u.pages) AS pages FROM (` +
	`SELECT p.object_id, p.index_id, CAST(au.total_pages AS bigint) AS pages FROM sys.partitions p` +
	` JOIN sys.allocation_units au ON au.container_id = p.hobt_id AND au.type IN (1, 3)` +
	` UNION ALL SELECT p.object_id, p.index_id, CAST(au.total_pages AS bigint) FROM sys.partitions p` +
	` JOIN sys.allocation_units au ON au.container_id = p.partition_id AND au.type = 2` +
	` UNION ALL SELECT p.object_id, p.index_id, CAST(au.total_pages AS bigint) FROM sys.internal_partitions p` +
	` JOIN sys.allocation_units au ON au.container_id = p.hobt_id AND au.type IN (1, 3)` +
	` UNION ALL SELECT p.object_id, p.index_id, CAST(au.total_pages AS bigint) FROM sys.internal_partitions p` +
	` JOIN sys.allocation_units au ON au.container_id = p.partition_id AND au.type = 2` +
	`) u GROUP BY u.object_id, u.index_id)`

// parts is a derived table of the rows and the compression of each index of
// each object, summed and compared over its partitions. lo and hi are the
// least and the greatest compression, so they are equal when every partition
// is compressed the same way.
const parts = `(SELECT p.object_id, p.index_id, SUM(CAST(p.rows AS bigint)) AS row_count,` +
	` MIN(p.data_compression_desc) AS lo, MAX(p.data_compression_desc) AS hi` +
	` FROM sys.partitions p GROUP BY p.object_id, p.index_id)`

// joinSpace and joinParts join those tables to a statement on the object and
// the index that the condition on names.
func joinSpace(on string) string { return `LEFT JOIN ` + space + ` sz ON ` + on }

func joinParts(on string) string { return `LEFT JOIN ` + parts + ` pt ON ` + on }

// compression is ", data_compression=page" when the partitions of the index
// are compressed, ", data_compression=mixed" when they differ, and an empty
// string for none. The compression is a property of a partition and not of a
// column, so it is an option of the table or the index and never
// Column.Compression. A clustered columnstore index is always compressed and
// that is not an option.
const compression = `CASE WHEN pt.lo = pt.hi AND pt.lo IN ('NONE', 'COLUMNSTORE') THEN ''` +
	` WHEN pt.lo IS NULL THEN '' ELSE ', data_compression=' +` +
	` LOWER(CASE WHEN pt.lo = pt.hi THEN pt.lo ELSE 'mixed' END) END`

// rowSecurity is true when an enabled security policy has a predicate on the
// object, which is how SQL Server turns row level security on. The predicate
// applies to every user, the owner and a sysadmin included, so the same
// expression answers row_security_forced. A policy that is switched off
// restricts nothing. Security policies arrived in 2016.
func rowSecurity(object string) string {
	return `CAST(CASE WHEN EXISTS (SELECT 1 FROM sys.security_predicates sp` +
		` JOIN sys.security_policies pol ON pol.object_id = sp.object_id` +
		` WHERE sp.target_object_id = ` + object + ` AND pol.is_enabled = 1)` +
		` THEN 1 ELSE 0 END AS bit)`
}

// isTemporary is true for a table in tempdb whose name begins with a number
// sign, which is how SQL Server names a temporary table.
func isTemporary(name string) string {
	return `(DB_ID() = 2 AND ` + name + ` LIKE '#%')`
}

// storageOptions are the options of a table that are set on the table row
// and are not the default, and the compression. The lock escalation default
// is TABLE. They are joined with a comma and a space, as PostgreSQL joins its
// own.
func storageOptions(alias string) string {
	return `NULLIF(STUFF(CASE WHEN ` + alias + `.lock_escalation_desc <> 'TABLE'` +
		` THEN ', lock_escalation=' + LOWER(` + alias + `.lock_escalation_desc) ELSE '' END` +
		` + ` + compression + `, 1, 2, ''), '')`
}

// declaredType writes the SQL that gives the name of a type with its length,
// precision and scale. name is the SQL that gives the base type name, and props
// is the alias of the row that holds max_length, precision and scale: the column,
// or the alias type that is built on the base type.
func declaredType(name, props string) string {
	return name + ` + CASE` +
		` WHEN ` + name + ` IN ('varchar', 'char', 'varbinary', 'binary')` +
		`  THEN '(' + CASE WHEN ` + props + `.max_length = -1 THEN 'max'` +
		`   ELSE CAST(` + props + `.max_length AS varchar(8)) END + ')'` +
		` WHEN ` + name + ` IN ('nvarchar', 'nchar')` +
		`  THEN '(' + CASE WHEN ` + props + `.max_length = -1 THEN 'max'` +
		`   ELSE CAST(` + props + `.max_length / 2 AS varchar(8)) END + ')'` +
		` WHEN ` + name + ` IN ('decimal', 'numeric')` +
		`  THEN '(' + CAST(` + props + `.precision AS varchar(8)) + ',' + CAST(` + props + `.scale AS varchar(8)) + ')'` +
		` WHEN ` + name + ` IN ('datetime2', 'datetimeoffset', 'time')` +
		`  THEN '(' + CAST(` + props + `.scale AS varchar(8)) + ')'` +
		` ELSE '' END`
}

func registerRelations() {
	dbmeta.Schemas.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Schema]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DB_NAME() AS "catalog"`),
			always(`, s.name AS "name"`),
			always(`, COALESCE(p.name, '') AS "owner"`),
			always(`, NULL AS "comment"`),
			always(`FROM sys.schemas s`),
			always(`LEFT JOIN sys.database_principals p ON p.principal_id = s.principal_id`),
			always(`WHERE ` + notSystem),
			always(`AND (@name = '' OR s.name LIKE @name)`),
			always(`ORDER BY s.name`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog", Desc: "the database in use: a SQL Server schema belongs to one"},
			{Name: "name"},
			{Name: "owner", Desc: "the principal that owns the schema"},
			{Name: "comment", Desc: "always absent: SQL Server records no extended property on a schema this way"},
		},
		Params: []dbmeta.Param{
			{Name: "name", Desc: "schema name pattern, empty for every schema", Default: ""},
			{Name: "with_system", Desc: "include the schemas SQL Server keeps for itself", Default: false},
		},
		Scan: func(rows *sql.Rows) (dbmeta.Schema, error) {
			var v dbmeta.Schema
			err := rows.Scan(&v.Catalog, &v.Name, &v.Owner, &v.Comment)
			return v, err
		},
	})

	// \l. A caller sees the databases it has the right to see, which is
	// every one for a sysadmin and its own for anybody else.
	dbmeta.Databases.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Database]{
		Stmt: dbmeta.Stmt{
			always(`SELECT d.name AS "name"`),
			always(`, COALESCE(SUSER_SNAME(d.owner_sid), '') AS "owner"`),
			always(`, CASE WHEN d.collation_name LIKE '%UTF8%' THEN 'UTF8' ELSE 'UCS-2' END AS "encoding"`),
			always(`, COALESCE(d.collation_name, '') AS "collate"`),
			always(`, COALESCE(d.collation_name, '') AS "ctype"`),
			always(`, NULL AS "access"`),
			always(`, NULL AS "tablespace"`),
			always(`, NULL AS "size"`),
			always(`, NULL AS "comment"`),
			always(`FROM sys.databases d`),
			always(`WHERE (@with_system = 1 OR d.database_id > 4)`),
			always(`AND (@name = '' OR d.name LIKE @name)`),
			always(`ORDER BY d.name`),
		},
		Fields: []dbmeta.Field{
			{Name: "name"},
			{Name: "owner", Desc: "empty where the caller has no right to resolve the owner's login"},
			{
				Name: "encoding",
				Desc: "UTF8 for a UTF-8 collation and UCS-2 otherwise, which is what nvarchar stores",
			},
			{Name: "collate", Desc: "the database collation, which covers both collate and ctype here"},
			{Name: "ctype", Desc: "the same value: SQL Server has one collation rather than two"},
			{Name: "access", Desc: "always absent: read privileges instead"},
			{Name: "tablespace", Desc: "always absent: a filegroup belongs to a database rather than the other way round"},
			{Name: "size", Desc: "always absent: a size needs sys.master_files and a per database read"},
			{Name: "comment", Desc: "always absent"},
		},
		Params: []dbmeta.Param{
			{Name: "name", Desc: "database name pattern, empty for every one", Default: ""},
			{
				Name:    "with_system",
				Desc:    "include master, tempdb, model and msdb, which have ids 1 to 4",
				Default: false,
			},
		},
		Scan: func(rows *sql.Rows) (dbmeta.Database, error) {
			var v dbmeta.Database
			err := rows.Scan(&v.Name, &v.Owner, &v.Encoding, &v.Collate, &v.CType,
				&v.Access, &v.Tablespace, &v.Size, &v.Comment)
			return v, err
		},
	})

	// \d, \dt, \dv. Tables and views are separate catalog views here, so they
	// are unioned, which is what psql lists together.
	dbmeta.Tables.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Table]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DB_NAME() AS "catalog"`),
			always(`, s.name AS "schema"`),
			always(`, t.name AS "name"`),
			// temporal_type and is_external arrived in 2016. An older server
			// has neither kind of table, so the padded alternative is not
			// missing anything it can report.
			{
				{Query: `, 'table' AS "type"`},
				{Min: v13, Query: `, ` + tableType + ` AS "type"`},
			},
			always(`, ` + commentOn("t.object_id") + ` AS "comment"`),
			// A table has an owner of its own only when ALTER AUTHORIZATION
			// set one, and principal_id is NULL otherwise, so the owner is
			// the owner of the schema.
			always(`, COALESCE(USER_NAME(t.principal_id), sp.name) AS "owner"`),
			// durability arrived in 2014. A memory optimized table that keeps
			// only its schema loses its rows at a restart, which is what
			// PostgreSQL calls unlogged.
			{
				{Query: `, CASE WHEN ` + isTemporary("t.name") + ` THEN 'temporary' ELSE 'permanent' END AS "persistence"`},
				{Min: v12, Query: `, CASE WHEN ` + isTemporary("t.name") + ` THEN 'temporary'` +
					` WHEN t.durability = 1 THEN 'unlogged' ELSE 'permanent' END AS "persistence"`},
			},
			{
				{Query: `, LOWER(i.type_desc) AS "access_method"`},
				{Min: v12, Query: `, CASE WHEN t.is_memory_optimized = 1 THEN 'memory optimized'` +
					` ELSE LOWER(i.type_desc) END AS "access_method"`},
			},
			// A memory optimized table has allocation units and no pages, and
			// rows that are not in sys.partitions, so both are absent and
			// never a zero.
			{
				{Query: `, CAST(NULL AS bigint) AS "size"`},
				{Min: v11, Query: `, sz.pages * 8192 AS "size"`},
				{Min: v12, Query: `, CASE WHEN t.is_memory_optimized = 1 THEN CAST(NULL AS bigint)` +
					` ELSE sz.pages * 8192 END AS "size"`},
			},
			{
				{Query: `, pt.row_count AS "rows"`},
				{Min: v12, Query: `, CASE WHEN t.is_memory_optimized = 1 THEN CAST(NULL AS bigint)` +
					` ELSE pt.row_count END AS "rows"`},
			},
			always(`, ` + storageOptions("t") + ` AS "options"`),
			{
				{Query: `, CAST(NULL AS bit) AS "row_security"`},
				{Min: v13, Query: `, ` + rowSecurity("t.object_id") + ` AS "row_security"`},
			},
			{
				{Query: `, CAST(NULL AS bit) AS "row_security_forced"`},
				{Min: v13, Query: `, ` + rowSecurity("t.object_id") + ` AS "row_security_forced"`},
			},
			{
				{Query: `, CAST(NULL AS nvarchar(128)) AS "history_schema", CAST(NULL AS nvarchar(128)) AS "history_table"`},
				{Min: v13, Query: `, hs.name AS "history_schema", ht.name AS "history_table"`},
			},
			always(`FROM sys.tables t`),
			always(`JOIN sys.schemas s ON s.schema_id = t.schema_id`),
			always(`LEFT JOIN sys.database_principals sp ON sp.principal_id = s.principal_id`),
			// A table is a heap, index 0, or has a clustered index, index 1,
			// and never both. A clustered columnstore index is index 1.
			{
				{Query: ``},
				{Min: v13, Query: `LEFT JOIN sys.tables ht ON ht.object_id = t.history_table_id` +
					` LEFT JOIN sys.schemas hs ON hs.schema_id = ht.schema_id`},
			},
			always(`LEFT JOIN sys.indexes i ON i.object_id = t.object_id AND i.index_id IN (0, 1)`),
			always(joinParts(`pt.object_id = t.object_id AND pt.index_id = i.index_id`)),
			{
				{Query: ``},
				{Min: v11, Query: joinSpace(`sz.object_id = t.object_id AND sz.index_id = i.index_id`)},
			},
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@name = '' OR t.name LIKE @name)`),
			{
				{Query: `AND (@types = '' OR ` + inTypes(`'table'`) + `)`},
				{Min: v13, Query: `AND (@types = '' OR ` + inTypes(tableType) + `)`},
			},
			always(`UNION ALL`),
			always(`SELECT DB_NAME(), s.name, v.name, 'view', ` + commentOn("v.object_id") +
				`, COALESCE(USER_NAME(v.principal_id), sp.name), 'permanent', NULL, CAST(NULL AS bigint)` +
				`, CAST(NULL AS bigint), NULL`),
			{
				{Query: `, CAST(NULL AS bit), CAST(NULL AS bit)`},
				{Min: v13, Query: `, ` + rowSecurity("v.object_id") + `, ` + rowSecurity("v.object_id")},
			},
			always(`, CAST(NULL AS nvarchar(128)), CAST(NULL AS nvarchar(128))`),
			always(`FROM sys.views v`),
			always(`JOIN sys.schemas s ON s.schema_id = v.schema_id`),
			always(`LEFT JOIN sys.database_principals sp ON sp.principal_id = s.principal_id`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@name = '' OR v.name LIKE @name)`),
			always(`AND (@types = '' OR ` + inTypes(`'view'`) + `)`),
			always(`ORDER BY 2, 3`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "name"},
			{
				Name: "type",
				Desc: "table, view, external table, or system versioned table for a temporal one",
			},
			{Name: "comment", Desc: "the MS_Description extended property, which is what SQL Server has instead of a comment"},
			{Name: "owner", Desc: "the principal named by ALTER AUTHORIZATION, and the owner of the schema when none was"},
			{
				Name: "persistence",
				Desc: "temporary for a table in tempdb that begins with a number sign, unlogged for a memory optimized table that keeps its schema only, and permanent otherwise",
			},
			{
				Name: "access_method",
				Desc: "heap, clustered or clustered columnstore, which is how the table is stored, and memory optimized. Absent for a view and an external table",
			},
			{
				Name: "size", Min: v11,
				Desc: "allocated bytes of the heap or the clustered index with its LOB, overflow and columnstore data, and not the other indexes. Absent for a view and a memory optimized table",
			},
			{Name: "rows", Desc: "the row count that sys.partitions keeps, summed over the partitions. It is approximate for a heap. Absent for a view"},
			{
				Name: "options",
				Desc: "lock_escalation when it is not TABLE and data_compression when a partition is compressed, absent when neither is set",
			},
			{
				Name: "row_security", Min: v13,
				Desc: "true when an enabled security policy has a predicate on the table or the view",
			},
			{
				Name: "row_security_forced", Min: v13,
				Desc: "the same value: a security predicate applies to the owner and to a sysadmin",
			},
			{
				Name: "history_schema", Min: v13,
				Desc: "the schema of the history table of a system versioned table, and absent for any other table or view",
			},
			{
				Name: "history_table", Min: v13,
				Desc: "the history table of a system versioned table, and absent for any other table or view",
			},
		},
		Params: append(schemaNameSystem("table"), dbmeta.TypesParam()),
		Scan: func(rows *sql.Rows) (dbmeta.Table, error) {
			var v dbmeta.Table
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Name, &v.Type, &v.Comment,
				&v.Owner, &v.Persistence, &v.AccessMethod, &v.Size, &v.Rows,
				&v.Options, &v.RowSecurity, &v.RowSecurityForced,
				&v.HistorySchema, &v.HistoryTable)
			return v, err
		},
	})

	// \d name. sys.columns covers a view's columns as well as a table's, so
	// this needs no union.
	dbmeta.Columns.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Column]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DB_NAME() AS "catalog"`),
			always(`, s.name AS "schema"`),
			always(`, COALESCE(tt.name, o.name) AS "table"`),
			always(`, c.name AS "name"`),
			always(`, c.column_id AS "ordinal"`),
			// The declared type with its length, precision and scale, which
			// is what a person reads and what psql prints. A type that a
			// person made, an alias or a CLR type, carries its schema, because
			// a script needs it to find the type again.
			// The schema collection of an xml column is part of its type too.
			always(`, CASE WHEN ty.is_user_defined = 1 THEN QUOTENAME(ts.name) + '.' + QUOTENAME(ty.name)` +
				` WHEN xc.name IS NOT NULL THEN 'xml(' + CASE WHEN c.is_xml_document = 1 THEN 'DOCUMENT ' ELSE '' END` +
				` + QUOTENAME(xs.name) + '.' + QUOTENAME(xc.name) + ')'` +
				` ELSE ` + declaredType("ty.name", "c") + ` END AS "data_type"`),
			always(`, c.is_nullable AS "nullable"`),
			// A computed column has no default, so its expression takes the place.
			always(`, CASE WHEN c.is_computed = 1 THEN cc.definition ELSE d.definition END AS "default"`),
			// One more join, to the primary key index of the object.
			always(`, CAST(CASE WHEN EXISTS (SELECT 1 FROM sys.index_columns ic` +
				` JOIN sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id` +
				` WHERE i.is_primary_key = 1 AND ic.object_id = c.object_id` +
				` AND ic.column_id = c.column_id) THEN 1 ELSE 0 END AS bit) AS "primary_key"`),
			always(`, CASE WHEN c.is_identity = 1 THEN 'identity' ELSE NULL END AS "identity"`),
			// generated_always_type arrived in 2016, with temporal tables. A
			// rowversion column is one the server fills, and the type is named
			// timestamp in the catalog.
			{
				{Query: `, CASE WHEN c.is_computed = 1 THEN` +
					` CASE WHEN cc.is_persisted = 1 THEN 'stored' ELSE 'virtual' END` +
					` WHEN ty.name = 'timestamp' THEN 'rowversion'` +
					` ELSE NULL END AS "generated"`},
				{Min: v13, Query: `, CASE WHEN c.is_computed = 1 THEN` +
					` CASE WHEN cc.is_persisted = 1 THEN 'stored' ELSE 'virtual' END` +
					` WHEN c.generated_always_type = 1 THEN 'row start'` +
					` WHEN c.generated_always_type = 2 THEN 'row end'` +
					` WHEN ty.name = 'timestamp' THEN 'rowversion'` +
					` ELSE NULL END AS "generated"`},
			},
			always(`, ` + columnComment("c.object_id", "c.column_id") + ` AS "comment"`),
			// A column of an alias type takes the collation of the database, and
			// the server refuses a COLLATE clause on it.
			always(`, CASE WHEN ty.is_user_defined = 1 THEN NULL ELSE c.collation_name END AS "collation"`),
			// The name of a default that a person gave. The server names the others.
			always(`, CASE WHEN d.is_system_named = 0 THEN d.name END AS "default_name"`),
			always(`FROM sys.columns c`),
			always(`JOIN sys.objects o ON o.object_id = c.object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`JOIN sys.types ty ON ty.user_type_id = c.user_type_id`),
			always(`JOIN sys.schemas ts ON ts.schema_id = ty.schema_id`),
			always(`LEFT JOIN sys.xml_schema_collections xc ON xc.xml_collection_id = c.xml_collection_id` +
				` AND c.xml_collection_id > 0`),
			always(`LEFT JOIN sys.schemas xs ON xs.schema_id = xc.schema_id`),
			always(`LEFT JOIN sys.default_constraints d ON d.object_id = c.default_object_id`),
			always(`LEFT JOIN sys.computed_columns cc` +
				` ON cc.object_id = c.object_id AND cc.column_id = c.column_id`),
			// A table type has a table of its own, type TT, and its columns are
			// here under the name of that table. The Types query names it.
			always(`WHERE o.type IN ('U', 'V', 'TT')`),
			always(`AND ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR c.name LIKE @name)`),
			always(`ORDER BY 2, 3, 5`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "table"}, {Name: "name"},
			{Name: "ordinal", Desc: "one based, which is how column_id counts"},
			{
				Name: "data_type",
				Desc: "the declared type with its length, precision and scale, and the digits of a second of a time. An nvarchar length is halved, because max_length counts bytes. An xml column with a schema collection names it",
			},
			{Name: "nullable"},
			{Name: "default", Desc: "the default expression as SQL Server stores it, in brackets, and for a computed column its expression"},
			{Name: "primary_key"},
			{Name: "identity", Desc: "identity for an IDENTITY column, and absent otherwise"},
			{
				Name: "generated",
				Desc: "stored for a persisted computed column, virtual for one computed on read, row start or row end for a period column of a system versioned table, and rowversion for a column that the server numbers",
			},
			{Name: "comment"},
			{Name: "collation", Desc: "the collation of a text column, and absent for any other and for a column of an alias type"},
			{Name: "default_name", Desc: "the name of a default constraint that a person named, and absent when the server named it"},
		},
		Params: schemaParentName("column"),
		Scan: func(rows *sql.Rows) (dbmeta.Column, error) {
			var v dbmeta.Column
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Table, &v.Name, &v.Ordinal,
				&v.DataType, &v.Nullable, &v.Default, &v.PrimaryKey, &v.Identity,
				&v.Generated, &v.Comment, &v.Collation, &v.DefaultName)
			return v, err
		},
	})

	dbmeta.Indexes.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Index]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DB_NAME() AS "catalog"`),
			always(`, s.name AS "schema"`),
			always(`, COALESCE(tt.name, o.name) AS "table"`),
			always(`, i.name AS "name"`),
			always(`, LOWER(i.type_desc) AS "type"`),
			always(`, i.is_unique AS "unique"`),
			always(`, i.is_primary_key AS "primary"`),
			always(`, ` + commentOn("i.object_id") + ` AS "comment"`),
			// The index of a temporary table is temporary, and the index of a
			// memory optimized table that keeps its schema only is unlogged.
			{
				{Query: `, CASE WHEN ` + isTemporary("COALESCE(tt.name, o.name)") + ` THEN 'temporary' ELSE 'permanent' END AS "persistence"`},
				{Min: v12, Query: `, CASE WHEN ` + isTemporary("COALESCE(tt.name, o.name)") + ` THEN 'temporary'` +
					` WHEN t.durability = 1 THEN 'unlogged' ELSE 'permanent' END AS "persistence"`},
			},
			{
				{Query: `, CAST(NULL AS bigint) AS "size"`},
				{Min: v11, Query: `, sz.pages * 8192 AS "size"`},
				{Min: v12, Query: `, CASE WHEN t.is_memory_optimized = 1 THEN CAST(NULL AS bigint)` +
					` ELSE sz.pages * 8192 END AS "size"`},
			},
			always(`, i.filter_definition AS "predicate"`),
			always(`, CAST(CASE WHEN i.is_disabled = 0 AND i.is_hypothetical = 0 THEN 1 ELSE 0 END AS bit) AS "valid"`),
			always(`, CAST(CASE WHEN i.type IN (1, 5) THEN 1 ELSE 0 END AS bit) AS "clustered"`),
			// A primary key and a unique constraint own an index, and neither
			// can be deferred. Any other index has no constraint.
			always(`, CASE WHEN i.is_primary_key = 1 OR i.is_unique_constraint = 1 THEN CAST(0 AS bit) END AS "deferrable"`),
			always(`, CASE WHEN i.is_primary_key = 1 OR i.is_unique_constraint = 1 THEN CAST(0 AS bit) END AS "initially_deferred"`),
			always(`, NULLIF(STUFF(CASE WHEN i.fill_factor NOT IN (0, 100) THEN ', fillfactor=' +` +
				` CAST(i.fill_factor AS varchar(3)) ELSE '' END` +
				` + CASE WHEN i.is_padded = 1 THEN ', pad_index=on' ELSE '' END` +
				` + CASE WHEN i.ignore_dup_key = 1 THEN ', ignore_dup_key=on' ELSE '' END` +
				` + CASE WHEN i.type IN (1, 2) AND i.data_space_id <> 0 AND i.allow_row_locks = 0` +
				` THEN ', allow_row_locks=off' ELSE '' END` +
				` + CASE WHEN i.type IN (1, 2) AND i.data_space_id <> 0 AND i.allow_page_locks = 0` +
				` THEN ', allow_page_locks=off' ELSE '' END` +
				` + ` + compression + `, 1, 2, ''), '') AS "options"`),
			always(`, CASE WHEN i.is_primary_key = 1 THEN 'p' WHEN i.is_unique_constraint = 1 THEN 'u' END AS "constraint_type"`),
			always(`FROM sys.indexes i`),
			always(`JOIN sys.objects o ON o.object_id = i.object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			{
				{Query: ``},
				{Min: v12, Query: `LEFT JOIN sys.tables t ON t.object_id = i.object_id`},
			},
			always(joinParts(`pt.object_id = i.object_id AND pt.index_id = i.index_id`)),
			{
				{Query: ``},
				{Min: v11, Query: joinSpace(`sz.object_id = i.object_id AND sz.index_id = i.index_id`)},
			},
			// index_id 0 is the heap, which is the absence of an index
			always(`WHERE i.index_id > 0 AND i.name IS NOT NULL`),
			always(`AND ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR i.name LIKE @name)`),
			always(`ORDER BY 2, 3, 4`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "table"}, {Name: "name"},
			{
				Name: "type",
				Desc: "clustered, nonclustered, xml, spatial, clustered columnstore or nonclustered columnstore",
			},
			{Name: "unique"}, {Name: "primary"},
			{Name: "comment", Desc: "the extended property on the table, because SQL Server puts none on an index"},
			{Name: "persistence", Desc: "temporary for the index of a temporary table, unlogged for one of a table that keeps its schema only, and permanent otherwise"},
			{
				Name: "size", Min: v11,
				Desc: "allocated bytes of the index with its LOB, overflow and columnstore data. Absent for a memory optimized index",
			},
			{Name: "predicate", Desc: "the WHERE clause of a filtered index, as SQL Server stores it, and absent for an index that covers every row"},
			{Name: "valid", Desc: "false for a disabled index, which the optimizer does not use, and for a hypothetical one"},
			{Name: "clustered", Desc: "true for a clustered index and a clustered columnstore index, which hold the table itself"},
			{Name: "deferrable", Desc: "false for the index of a key constraint, because SQL Server cannot defer one, and absent for any other index"},
			{Name: "initially_deferred", Desc: "false, for the same reason"},
			{
				Name: "options",
				Desc: "fillfactor, pad_index, ignore_dup_key, allow_row_locks and allow_page_locks when they are not the default, and data_compression when a partition is compressed",
			},
			{Name: "constraint_type", Desc: "p for a primary key and u for a unique constraint, and absent for any other index"},
		},
		Params: schemaParentName("index"),
		Scan: func(rows *sql.Rows) (dbmeta.Index, error) {
			var v dbmeta.Index
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Table, &v.Name, &v.Type,
				&v.Unique, &v.Primary, &v.Comment, &v.Persistence, &v.Size,
				&v.Predicate, &v.Valid, &v.Clustered, &v.Deferrable, &v.InitiallyDeferred,
				&v.Options, &v.ConstraintType)
			return v, err
		},
	})

	dbmeta.IndexColumns.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.IndexColumn]{
		Stmt: dbmeta.Stmt{
			always(`SELECT s.name AS "schema"`),
			always(`, COALESCE(tt.name, o.name) AS "table"`),
			always(`, i.name AS "index"`),
			always(`, c.name AS "name"`),
			always(`, ic.key_ordinal AS "ordinal"`),
			// An included column is not part of the key and SQL Server gives
			// it key_ordinal 0, which is reported rather than hidden.
			always(`, CASE WHEN ic.is_included_column = 1 THEN 'included' ELSE NULL END AS "expression"`),
			always(`, ic.is_descending_key AS "descending"`),
			always(`, ic.is_included_column AS "include"`),
			always(`FROM sys.index_columns ic`),
			always(`JOIN sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id`),
			always(`JOIN sys.objects o ON o.object_id = ic.object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id`),
			always(`WHERE i.name IS NOT NULL`),
			always(`AND ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR i.name LIKE @name)`),
			always(`ORDER BY 1, 2, 3, 5`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"}, {Name: "index"}, {Name: "name"},
			{Name: "ordinal", Desc: "one based position in the key, and zero for an included column"},
			{
				Name: "expression",
				Desc: "the word included for a column the index carries and does not sort by. SQL Server has no expression index",
			},
			{Name: "descending"},
			{Name: "include", Desc: "true for an included column, which the index carries and does not sort by"},
		},
		Params: schemaParentName("index"),
		Scan: func(rows *sql.Rows) (dbmeta.IndexColumn, error) {
			var v dbmeta.IndexColumn
			err := rows.Scan(&v.Schema, &v.Table, &v.Index, &v.Name, &v.Ordinal,
				&v.Expression, &v.Descending, &v.Include)
			return v, err
		},
	})

	registerConstraints()

	// sys.sequences arrived in 2012, and so did CREATE SEQUENCE. An older
	// server has no sequences at all, which is why the whole statement is
	// gated rather than padded.
	dbmeta.Sequences.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Sequence]{
		Stmt: dbmeta.Stmt{
			{{Min: v11, Query: `SELECT s.name AS "schema"`}},
			{{Min: v11, Query: `, q.name AS "name"`}},
			{{Min: v11, Query: `, ty.name AS "data_type"`}},
			{{Min: v11, Query: `, CAST(q.start_value AS bigint) AS "start"`}},
			{{Min: v11, Query: `, CAST(q.minimum_value AS bigint) AS "minimum"`}},
			{{Min: v11, Query: `, CAST(q.maximum_value AS bigint) AS "maximum"`}},
			{{Min: v11, Query: `, CAST(q.increment AS bigint) AS "increment"`}},
			{{Min: v11, Query: `, q.is_cycling AS "cycles"`}},
			{{Min: v11, Query: `, '' AS "owned_by"`}},
			{{Min: v11, Query: `, ` + commentOn("q.object_id") + ` AS "comment"`}},
			{{Min: v11, Query: `, CAST(q.cache_size AS bigint) AS "cache_size"`}},
			{{Min: v11, Query: `, CAST(q.last_used_value AS nvarchar(40)) AS "last_value"`}},
			{{Min: v11, Query: `FROM sys.sequences q`}},
			{{Min: v11, Query: `JOIN sys.schemas s ON s.schema_id = q.schema_id`}},
			{{Min: v11, Query: `JOIN sys.types ty ON ty.user_type_id = q.user_type_id`}},
			{{Min: v11, Query: `WHERE ` + notSystem}},
			{{Min: v11, Query: `AND (@schema = '' OR s.name LIKE @schema)`}},
			{{Min: v11, Query: `AND (@name = '' OR q.name LIKE @name)`}},
			{{Min: v11, Query: `ORDER BY 1, 2`}},
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "name"},
			{Name: "data_type", Desc: "the type the sequence was declared with, which SQL Server records"},
			{Name: "start"}, {Name: "minimum"}, {Name: "maximum"}, {Name: "increment"},
			{Name: "cycles"},
			{
				Name: "owned_by",
				Desc: "always empty: a SQL Server sequence is independent of the column that reads it",
			},
			{Name: "comment"},
			{Name: "cache_size", Desc: "the values a session takes at once, and absent when the sequence was made with no cache or with the default"},
			{Name: "last_value", Desc: "the last value that the sequence gave, absent when it gave none"},
		},
		Params: schemaNameSystem("sequence"),
		Scan: func(rows *sql.Rows) (dbmeta.Sequence, error) {
			var v dbmeta.Sequence
			err := rows.Scan(&v.Schema, &v.Name, &v.DataType, &v.Start, &v.Minimum,
				&v.Maximum, &v.Increment, &v.Cycles, &v.OwnedBy, &v.Comment, &v.CacheSize, &v.LastValue)
			return v, err
		},
	})

	// ViewDependencies backs the order of views in a dump. A view reads a relation
	// when sql_expression_dependencies names it. The row of a name that the server
	// did not resolve has no referenced_id, and the join leaves it out. See D278.
	dbmeta.ViewDependencies.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.ViewDependency]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DISTINCT s.name AS "schema"`),
			always(`, v.name AS "view"`),
			always(`, rs.name AS "referenced_schema"`),
			always(`, r.name AS "referenced"`),
			always(`, CASE r.type WHEN 'V' THEN 'view' ELSE 'table' END AS "referenced_type"`),
			always(`FROM sys.sql_expression_dependencies d`),
			always(`JOIN sys.views v ON v.object_id = d.referencing_id`),
			always(`JOIN sys.schemas s ON s.schema_id = v.schema_id`),
			always(`JOIN sys.objects r ON r.object_id = d.referenced_id AND r.object_id <> v.object_id`),
			always(`JOIN sys.schemas rs ON rs.schema_id = r.schema_id`),
			always(`WHERE r.type IN ('U', 'V')`),
			always(`AND ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@name = '' OR v.name LIKE @name)`),
			always(`ORDER BY 1, 2, 3, 4`),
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

	dbmeta.Views.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.View]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DB_NAME() AS "catalog"`),
			always(`, s.name AS "schema"`),
			always(`, v.name AS "name"`),
			always(`, COALESCE(m.definition, '') AS "definition"`),
			always(`, CASE WHEN v.with_check_option = 1 THEN 'cascaded' ELSE 'none' END AS "check_option"`),
			always(`, NULL AS "updatable"`),
			always(`, NULL AS "insertable"`),
			always(`, ` + commentOn("v.object_id") + ` AS "comment"`),
			always(`FROM sys.views v`),
			always(`JOIN sys.schemas s ON s.schema_id = v.schema_id`),
			always(`LEFT JOIN sys.sql_modules m ON m.object_id = v.object_id`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@name = '' OR v.name LIKE @name)`),
			always(`ORDER BY 2, 3`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "name"},
			{
				Name: "definition",
				Desc: "the whole CREATE VIEW statement as written. It is empty where the view was created WITH ENCRYPTION or where the caller has no right to see the definition",
			},
			{Name: "check_option", Desc: "cascaded for WITH CHECK OPTION, and none otherwise"},
			{
				Name: "updatable",
				Desc: "always absent: SQL Server decides at statement time and publishes no flag",
			},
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

	// \d name. A trigger on a table, which is parent_class 1. A trigger on the
	// database is an event trigger and is registered separately.
	dbmeta.Triggers.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Trigger]{
		Stmt: dbmeta.Stmt{
			always(`SELECT s.name AS "schema"`),
			always(`, o.name AS "table"`),
			always(`, tr.name AS "name"`),
			always(`, CASE WHEN tr.is_disabled = 1 THEN 'disabled' ELSE 'enabled' END AS "enabled"`),
			always(`, COALESCE(m.definition, '') AS "definition"`),
			always(`, ` + commentOn("tr.object_id") + ` AS "comment"`),
			// sp_settriggerorder places a trigger first or last for an event.
			always(`, STUFF((SELECT ', ' + CASE WHEN te.is_first = 1 THEN 'first ' ELSE 'last ' END + te.type_desc`),
			always(`    FROM sys.trigger_events te WHERE te.object_id = tr.object_id AND (te.is_first = 1 OR te.is_last = 1)`),
			always(`    ORDER BY te.type FOR XML PATH('')), 1, 2, '') AS "placement"`),
			always(`FROM sys.triggers tr`),
			always(`JOIN sys.objects o ON o.object_id = tr.parent_id`),
			always(`JOIN sys.schemas s ON s.schema_id = o.schema_id`),
			always(`LEFT JOIN sys.sql_modules m ON m.object_id = tr.object_id`),
			always(`WHERE tr.parent_class = 1`),
			always(`AND ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR o.name LIKE @parent)`),
			always(`AND (@name = '' OR tr.name LIKE @name)`),
			always(`ORDER BY 1, 2, 3`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"}, {Name: "name"},
			{Name: "enabled", Desc: "enabled or disabled: SQL Server can disable one trigger"},
			{
				Name: "definition",
				Desc: "the CREATE TRIGGER statement, empty where it was encrypted or the caller has no right to see it",
			},
			{Name: "comment"},
			{Name: "placement", Desc: "the events that sp_settriggerorder made the trigger first or last for, such as first INSERT, and absent when none"},
		},
		Params: schemaParentName("trigger"),
		Scan: func(rows *sql.Rows) (dbmeta.Trigger, error) {
			var v dbmeta.Trigger
			err := rows.Scan(&v.Schema, &v.Table, &v.Name, &v.Enabled, &v.Definition, &v.Comment, &v.Placement)
			return v, err
		},
	})
}

// registerConstraints backs the constraint footers of \d name, and the kind
// that reports their columns.
//
// SQL Server keeps each kind in its own catalog view, so both queries union
// them. A NOT NULL is not among them, which is the one place SQL Server agrees
// with what D49 decided for everybody else: nullability is on the column.
func registerConstraints() {
	dbmeta.Constraints.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.Constraint]{
		Stmt: dbmeta.Stmt{
			// a primary key or a unique constraint, which SQL Server records
			// as a key constraint backed by an index
			always(`SELECT s.name AS "schema"`),
			always(`, COALESCE(tt.name, o.name) AS "table"`),
			always(`, k.name AS "name"`),
			always(`, CASE k.type WHEN 'PK' THEN 'primary key' ELSE 'unique' END AS "type"`),
			always(`, NULL AS "definition"`),
			always(`, CAST(0 AS bit) AS "deferrable"`),
			always(`, CAST(0 AS bit) AS "deferred"`),
			always(`, ` + commentOn("k.object_id") + ` AS "comment"`),
			always(`, CAST(1 AS bit) AS "enforced"`),
			always(`, NULL AS "on_update"`),
			always(`, NULL AS "on_delete"`),
			always(`FROM sys.key_constraints k`),
			always(`JOIN sys.objects o ON o.object_id = k.parent_object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR k.name LIKE @name)`),

			always(`UNION ALL`),
			always(`SELECT s.name, COALESCE(tt.name, o.name), f.name, 'foreign key', NULL,` +
				` CAST(0 AS bit), CAST(0 AS bit), ` + commentOn("f.object_id") +
				`, CAST(CASE WHEN f.is_disabled = 1 THEN 0 ELSE 1 END AS bit)` +
				`, REPLACE(f.update_referential_action_desc, '_', ' ')` +
				`, REPLACE(f.delete_referential_action_desc, '_', ' ')`),
			always(`FROM sys.foreign_keys f`),
			always(`JOIN sys.objects o ON o.object_id = f.parent_object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR f.name LIKE @name)`),

			always(`UNION ALL`),
			always(`SELECT s.name, COALESCE(tt.name, o.name), c.name, 'check', c.definition,` +
				` CAST(0 AS bit), CAST(0 AS bit), ` + commentOn("c.object_id") +
				`, CAST(CASE WHEN c.is_disabled = 1 THEN 0 ELSE 1 END AS bit), NULL, NULL`),
			always(`FROM sys.check_constraints c`),
			always(`JOIN sys.objects o ON o.object_id = c.parent_object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR c.name LIKE @name)`),

			// A default is a named constraint here, which no other database
			// models. It is reported, because a caller reading \d name does
			// see it in the DDL and Column.Default holds the same expression.
			always(`UNION ALL`),
			always(`SELECT s.name, COALESCE(tt.name, o.name), d.name, 'default', d.definition,` +
				` CAST(0 AS bit), CAST(0 AS bit), ` + commentOn("d.object_id") +
				`, CAST(1 AS bit), NULL, NULL`),
			always(`FROM sys.default_constraints d`),
			always(`JOIN sys.objects o ON o.object_id = d.parent_object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR d.name LIKE @name)`),
			always(`ORDER BY 1, 2, 4, 3`),
		},
		Fields: []dbmeta.Field{
			{Name: "schema"}, {Name: "table"},
			{
				Name: "name",
				Desc: "SQL Server generates a name where the DDL gave none, such as PK__author__86516BCF",
			},
			{
				Name: "type",
				Desc: "primary key, unique, foreign key, check, or default. A default is a named constraint here and nowhere else",
			},
			{
				Name: "definition",
				Desc: "the expression, for a check or a default. Absent for a key, whose columns are in constraint_columns",
			},
			{Name: "deferrable", Desc: "always false: SQL Server has no deferred constraint"},
			{Name: "deferred", Desc: "always false, for the same reason"},
			{Name: "comment"},
			{
				Name: "enforced",
				Desc: "false for a foreign key or a check constraint that was disabled with NOCHECK CONSTRAINT, and true for every other. A constraint that was enabled WITH NOCHECK is enforced for new rows and its is_not_trusted flag is not returned. See D206",
			},
			{Name: "on_update", Desc: "the action of a foreign key on update, such as CASCADE or NO ACTION, and absent for any other constraint"},
			{Name: "on_delete", Desc: "the action of a foreign key on delete, and absent for any other constraint"},
		},
		Params: schemaParentName("constraint"),
		Scan: func(rows *sql.Rows) (dbmeta.Constraint, error) {
			var v dbmeta.Constraint
			err := rows.Scan(&v.Schema, &v.Table, &v.Name, &v.Type, &v.Definition,
				&v.Deferrable, &v.Deferred, &v.Comment, &v.Enforced, &v.OnUpdate, &v.OnDelete)
			return v, err
		},
	})

	// The columns of a key come from the index that backs it, and the columns
	// of a foreign key from their own catalog view, which carries the
	// referenced side in the same row.
	dbmeta.ConstraintColumns.Register(dbmeta.SQLServer, &dbmeta.Binding[dbmeta.ConstraintColumn]{
		Stmt: dbmeta.Stmt{
			always(`SELECT DB_NAME() AS "catalog"`),
			always(`, s.name AS "schema"`),
			always(`, COALESCE(tt.name, o.name) AS "table"`),
			always(`, k.name AS "constraint"`),
			always(`, c.name AS "name"`),
			always(`, CAST(ic.key_ordinal AS bigint) AS "ordinal"`),
			always(`, NULL AS "foreign_catalog"`),
			always(`, NULL AS "foreign_schema"`),
			always(`, NULL AS "foreign_table"`),
			always(`, NULL AS "foreign_name"`),
			always(`FROM sys.key_constraints k`),
			always(`JOIN sys.objects o ON o.object_id = k.parent_object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`JOIN sys.index_columns ic` +
				` ON ic.object_id = k.parent_object_id AND ic.index_id = k.unique_index_id`),
			always(`JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id`),
			always(`WHERE ic.is_included_column = 0`),
			always(`AND ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR k.name LIKE @name)`),

			always(`UNION ALL`),
			always(`SELECT DB_NAME(), s.name, COALESCE(tt.name, o.name), f.name, c.name,` +
				` CAST(fc.constraint_column_id AS bigint),` +
				` DB_NAME(), rs.name, ro.name, rc.name`),
			always(`FROM sys.foreign_keys f`),
			always(`JOIN sys.foreign_key_columns fc ON fc.constraint_object_id = f.object_id`),
			always(`JOIN sys.objects o ON o.object_id = fc.parent_object_id`),
			always(`LEFT JOIN sys.table_types tt ON tt.type_table_object_id = o.object_id`),
			always(`JOIN sys.schemas s ON s.schema_id = COALESCE(tt.schema_id, o.schema_id)`),
			always(`JOIN sys.columns c ON c.object_id = fc.parent_object_id AND c.column_id = fc.parent_column_id`),
			always(`JOIN sys.objects ro ON ro.object_id = fc.referenced_object_id`),
			always(`JOIN sys.schemas rs ON rs.schema_id = ro.schema_id`),
			always(`JOIN sys.columns rc` +
				` ON rc.object_id = fc.referenced_object_id AND rc.column_id = fc.referenced_column_id`),
			always(`WHERE ` + notSystem),
			always(`AND (@schema = '' OR s.name LIKE @schema)`),
			always(`AND (@parent = '' OR COALESCE(tt.name, o.name) LIKE @parent)`),
			always(`AND (@name = '' OR f.name LIKE @name)`),
			always(`ORDER BY 2, 3, 4, 6`),
		},
		Fields: []dbmeta.Field{
			{Name: "catalog"}, {Name: "schema"}, {Name: "table"}, {Name: "constraint"},
			{Name: "name", Desc: "the column the constraint is on"},
			{Name: "ordinal", Desc: "one based position within the constraint"},
			{Name: "foreign_catalog", Desc: "set for a foreign key: SQL Server cannot reference another database"},
			{Name: "foreign_schema"}, {Name: "foreign_table"},
			{Name: "foreign_name", Desc: "the column this one points at, in the same position of the key"},
		},
		Params: schemaParentName("constraint"),
		Scan: func(rows *sql.Rows) (dbmeta.ConstraintColumn, error) {
			var v dbmeta.ConstraintColumn
			err := rows.Scan(&v.Catalog, &v.Schema, &v.Table, &v.Constraint, &v.Name,
				&v.Ordinal, &v.ForeignCatalog, &v.ForeignSchema, &v.ForeignTable, &v.ForeignName)
			return v, err
		},
	})
}
