-- Booktest for SQL Server, from sqlserver_schema.sql of the dbtpl example
-- _examples/booktest/sql in https://github.com/xo/dbtpl, commit f94a43e969097fa.
-- dbmeta changes: the function books_by_author at the end, which is not in the
-- original. dbtpl calls a table function as SELECT * FROM f(args), and no other
-- fixture has one on SQL Server (D323).
-- The tables are empty, because the program of the example inserts its own rows.

CREATE TABLE authors (
  author_id INTEGER NOT NULL IDENTITY(1,1) CONSTRAINT authors_pkey PRIMARY KEY,
  name VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE INDEX authors_name_idx ON authors (name);

CREATE TABLE books (
  book_id INTEGER NOT NULL IDENTITY CONSTRAINT books_pkey PRIMARY KEY,
  author_id INTEGER NOT NULL CONSTRAINT books_author_id_fkey FOREIGN KEY REFERENCES authors (author_id),
  isbn NVARCHAR(255) NOT NULL DEFAULT '' CONSTRAINT books_isbn_key UNIQUE,
  title NVARCHAR(255) NOT NULL DEFAULT '',
  year INTEGER NOT NULL DEFAULT 2000,
  available DATETIME2 DEFAULT CURRENT_TIMESTAMP NOT NULL,
  description NTEXT DEFAULT '' NOT NULL,
  tags TEXT DEFAULT '' NOT NULL
);

CREATE INDEX books_title_idx ON books (title, year);

CREATE PROCEDURE say_hello @name NVARCHAR(255), @result NVARCHAR(255) OUTPUT AS
BEGIN
  SELECT @result = CONCAT('hello ', @name)\;
END;

CREATE FUNCTION books_by_author(@author_id INT) RETURNS TABLE AS
RETURN (SELECT book_id, title FROM books WHERE author_id = @author_id);
