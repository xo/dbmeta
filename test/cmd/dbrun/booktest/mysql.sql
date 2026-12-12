-- Booktest for MySQL, from mysql_schema.sql of the dbtpl example
-- _examples/booktest/sql in https://github.com/xo/dbtpl, commit f94a43e969097fa.
-- dbmeta changes: the foreign key is a table constraint named books_author_id_fkey,
-- because MySQL and MariaDB read a column REFERENCES and then ignore it.
-- MariaDB reads this file as well.
-- The tables are empty, because the program of the example inserts its own rows.

CREATE TABLE authors (
  author_id INTEGER AUTO_INCREMENT NOT NULL PRIMARY KEY,
  name VARCHAR(255) DEFAULT '' NOT NULL
) ENGINE=InnoDB;

CREATE INDEX authors_name_idx ON authors (name);

CREATE TABLE books (
  book_id INTEGER AUTO_INCREMENT NOT NULL PRIMARY KEY,
  author_id INTEGER NOT NULL,
  isbn VARCHAR(255) DEFAULT '' NOT NULL UNIQUE,
  book_type ENUM('FICTION', 'NONFICTION') DEFAULT 'FICTION' NOT NULL,
  title VARCHAR(255) DEFAULT '' NOT NULL,
  year INTEGER DEFAULT 2000 NOT NULL,
  available DATETIME DEFAULT CURRENT_TIMESTAMP NOT NULL,
  description TEXT DEFAULT '' NOT NULL,
  tags TEXT DEFAULT '' NOT NULL,
  CONSTRAINT books_author_id_fkey FOREIGN KEY (author_id) REFERENCES authors (author_id)
) ENGINE=InnoDB;

CREATE INDEX books_title_idx ON books (title, year);

CREATE FUNCTION say_hello(name VARCHAR(255)) RETURNS VARCHAR(255)
  DETERMINISTIC
BEGIN
  RETURN CONCAT('hello ', name)\;
END;
