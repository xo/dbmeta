-- Booktest for Oracle, from oracle_schema.sql of the dbtpl example
-- _examples/booktest/sql in https://github.com/xo/dbtpl, commit f94a43e969097fa.
-- dbmeta changes: none. dbrun makes the user booktest and runs the file in its schema.
-- The tables are empty, because the program of the example inserts its own rows.

CREATE TABLE authors (
  author_id INTEGER GENERATED ALWAYS AS IDENTITY NOT NULL CONSTRAINT authors_pkey PRIMARY KEY,
  name NVARCHAR2(255) DEFAULT '' NOT NULL
);

CREATE INDEX authors_name_idx ON authors (name);

CREATE TABLE books (
  book_id INTEGER GENERATED ALWAYS AS IDENTITY NOT NULL CONSTRAINT books_pkey PRIMARY KEY,
  author_id INTEGER NOT NULL CONSTRAINT books_author_id_fkey REFERENCES authors (author_id),
  isbn NVARCHAR2(255) DEFAULT '' NOT NULL CONSTRAINT books_isbn_key UNIQUE,
  title NVARCHAR2(255) DEFAULT '' NOT NULL,
  year INTEGER DEFAULT 2000 NOT NULL,
  available TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,
  description NCLOB,
  tags NCLOB DEFAULT '' NOT NULL
);

CREATE INDEX books_title_idx ON books (title, year);

CREATE FUNCTION say_hello(name IN NVARCHAR2) RETURN NVARCHAR2 AS
BEGIN
  RETURN 'hello ' || name\;
END\;;
