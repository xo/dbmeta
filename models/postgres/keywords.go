package postgres

import "github.com/xo/dbmeta"

// reservedWords are the words that PostgreSQL refuses as the bare name of a
// column. They are the categories reserved and reserved (can be function or
// type) of pg_get_keywords(), which are R and T in its catcode column. The
// words that are only unreserved, or that cannot be a function or type, are
// not in it. A column named year is fine.
//
// Measured with CREATE TABLE on PostgreSQL 14.24 and 19.0. The two differ by
// one word: SYSTEM_USER arrived in 16, and the list keeps it. See D329.
const reservedWords = `
	ALL ANALYSE ANALYZE AND ANY ARRAY AS ASC ASYMMETRIC AUTHORIZATION BINARY
	BOTH CASE CAST CHECK COLLATE COLLATION COLUMN CONCURRENTLY CONSTRAINT
	CREATE CROSS CURRENT_CATALOG CURRENT_DATE CURRENT_ROLE CURRENT_SCHEMA
	CURRENT_TIME CURRENT_TIMESTAMP CURRENT_USER DEFAULT DEFERRABLE DESC
	DISTINCT DO ELSE END EXCEPT FALSE FETCH FOR FOREIGN FREEZE FROM FULL GRANT
	GROUP HAVING ILIKE IN INITIALLY INNER INTERSECT INTO IS ISNULL JOIN LATERAL
	LEADING LEFT LIKE LIMIT LOCALTIME LOCALTIMESTAMP NATURAL NOT NOTNULL NULL
	OFFSET ON ONLY OR ORDER OUTER OVERLAPS PLACING PRIMARY REFERENCES RETURNING
	RIGHT SELECT SESSION_USER SIMILAR SOME SYMMETRIC SYSTEM_USER TABLE
	TABLESAMPLE THEN TO TRAILING TRUE UNION UNIQUE USER USING VARIADIC VERBOSE
	WHEN WHERE WINDOW WITH
`

// reserved answers [dbmeta.Info.Reserved] for this model. See D329.
var reserved = dbmeta.ReservedWords(reservedWords)
