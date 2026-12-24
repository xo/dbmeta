package oracle

import "github.com/xo/dbmeta"

// reservedWords are the words that Oracle refuses as the bare name of a
// column. On 21c they are the words of V$RESERVED_WORDS that have RESERVED = 'Y',
// and no other keyword. Oracle accepts the rest as a column name, for example
// DAY, YEAR and TYPE.
//
// Measured with CREATE TABLE on Oracle 21c (21.3.0.0.0) and 11g (11.2.0.2.0).
// 11g refuses PRIVILEGES and accepts EXCEPT, and 21c does the opposite. The list
// holds both, because a word quoted when it did not need to be is harmless.
// The test passes on 23ai and 26ai too. See D329.
const reservedWords = `
	ACCESS ADD ALL ALTER AND ANY AS ASC AUDIT BETWEEN BY CHAR CHECK CLUSTER
	COLUMN COMMENT COMPRESS CONNECT CREATE CURRENT DATE DECIMAL DEFAULT DELETE
	DESC DISTINCT DROP ELSE EXCEPT EXCLUSIVE EXISTS FILE FLOAT FOR FROM GRANT
	GROUP HAVING IDENTIFIED IMMEDIATE IN INCREMENT INDEX INITIAL INSERT INTEGER
	INTERSECT INTO IS LEVEL LIKE LOCK LONG MAXEXTENTS MINUS MLSLABEL MODE
	MODIFY NOAUDIT NOCOMPRESS NOT NOWAIT NULL NUMBER OF OFFLINE ON ONLINE
	OPTION OR ORDER PCTFREE PRIOR PRIVILEGES PUBLIC RAW RENAME RESOURCE REVOKE ROW ROWID
	ROWNUM ROWS SELECT SESSION SET SHARE SIZE SMALLINT START SUCCESSFUL SYNONYM
	SYSDATE TABLE THEN TO TRIGGER UID UNION UNIQUE UPDATE USER VALIDATE VALUES
	VARCHAR VARCHAR2 VIEW WHENEVER WHERE WITH
`

// reserved answers [dbmeta.Info.Reserved] for this model. See D329.
var reserved = dbmeta.ReservedWords(reservedWords)
