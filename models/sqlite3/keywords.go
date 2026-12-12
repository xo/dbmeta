package sqlite3

import "github.com/xo/dbmeta"

// reservedWords are the keywords that SQLite refuses as the bare name of a
// column. SQLite lets most keywords stand as a name, because its parser falls
// back to an identifier for them, so the list is 58 of the 147 keywords of its
// documentation. A column named key, row or year is fine.
//
// Measured with CREATE TABLE on SQLite 3.53.4 (mattn/go-sqlite3) and 3.54.1
// (modernc.org/sqlite). The two answer the same. See D329.
const reservedWords = `
	ADD ALL ALTER AND AS AUTOINCREMENT BETWEEN CASE CHECK COLLATE COMMIT
	CONSTRAINT CREATE DEFAULT DEFERRABLE DELETE DISTINCT DROP ELSE ESCAPE
	EXCEPT EXISTS FOREIGN FROM GROUP HAVING IN INDEX INSERT INTERSECT INTO IS
	ISNULL JOIN LIMIT NOT NOTHING NOTNULL NULL ON OR ORDER PRIMARY REFERENCES
	RETURNING SELECT SET TABLE THEN TO TRANSACTION UNION UNIQUE UPDATE USING
	VALUES WHEN WHERE
`

// reserved answers [dbmeta.Info.Reserved] for this model. See D329.
var reserved = dbmeta.ReservedWords(reservedWords)
