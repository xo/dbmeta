-- Booktest for DuckDB, converted by hand from postgres_schema.sql of the dbtpl
-- example _examples/booktest/sql in https://github.com/xo/dbtpl, commit
-- f94a43e969097fa. dbtpl has no DuckDB file.
-- dbmeta changes from the PostgreSQL file: DuckDB has no SERIAL, so each key
-- takes its default from a sequence. The tags default is the empty list, and
-- say_hello is a macro, because DuckDB has no CREATE FUNCTION.
-- The tables are empty, because the program of the example inserts its own rows.

CREATE SEQUENCE authors_author_id_seq;

CREATE TABLE authors (
  author_id INTEGER DEFAULT nextval('authors_author_id_seq') PRIMARY KEY,
  name VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE INDEX authors_name_idx ON authors (name);

CREATE TYPE book_type AS ENUM (
  'FICTION',
  'NONFICTION'
);

CREATE SEQUENCE books_book_id_seq;

CREATE TABLE books (
  book_id INTEGER DEFAULT nextval('books_book_id_seq') PRIMARY KEY,
  author_id INTEGER NOT NULL REFERENCES authors (author_id),
  isbn VARCHAR(255) DEFAULT '' NOT NULL UNIQUE,
  book_type book_type DEFAULT 'FICTION' NOT NULL,
  title VARCHAR(255) DEFAULT '' NOT NULL,
  year INTEGER DEFAULT 2000 NOT NULL,
  available TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,
  description TEXT DEFAULT '' NOT NULL,
  tags VARCHAR[] DEFAULT [] NOT NULL
);

CREATE INDEX books_title_idx ON books (title, year);

CREATE MACRO say_hello(name) AS 'hello ' || name;
