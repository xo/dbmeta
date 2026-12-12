"""chinook makes the files of the Chinook fixture from the scripts of the upstream
project, https://github.com/lerocha/chinook-database, version 1.4.5.

usage: python3 -I chinook.py UPSTREAM OUT

UPSTREAM is the directory ChinookDatabase/DataSources of a checkout, and OUT is
the directory chinook/ of dbrun. The script writes one file for each product.

PostgreSQL, MySQL, SQL Server, Oracle and SQLite have a script upstream. The
file of each is that script with the statements that make and choose the
database taken out, because dbrun does that. Every other statement is as
upstream wrote it.

DuckDB, Firebird and SAP HANA have no script upstream. Their files are made
from the PostgreSQL script. Firebird and SAP HANA take no list of rows in one
INSERT, so each row is a statement of its own.

dbrun does not run this script.
"""
import os
import re
import sys

COMMIT = "7f67772503d71ba90f19283c38e93923addb43fa"

# The tables in the order that a row can be loaded, parents first.
ORDER = ["genre", "media_type", "artist", "album", "track", "employee", "customer",
         "invoice", "invoice_line", "playlist", "playlist_track"]


def strip_comments(src):
    return re.sub(r"/\*.*?\*/", "", src, flags=re.S)


def split(src):
    """Split at each semicolon that is outside a quote."""
    out, buf, quoted = [], [], False
    for c in src:
        if c == "'":
            quoted = not quoted
        if c == ";" and not quoted:
            out.append("".join(buf).strip())
            buf = []
        else:
            buf.append(c)
    rest = "".join(buf).strip()
    if rest:
        out.append(rest)
    return [s for s in out if s]


def header(product, script):
    return (
        f"-- Chinook for {product}, from {script} of\n"
        "-- https://github.com/lerocha/chinook-database, version 1.4.5, commit\n"
        f"-- {COMMIT[:12]}. The license is MIT, and it is in the file LICENSE of this\n"
        "-- directory.\n"
    )


def write(out, name, head, stmts):
    with open(os.path.join(out, name), "w", encoding="utf-8", newline="\n") as f:
        f.write(head)
        for s in stmts:
            f.write(s + ";\n")


def upstream(path, drop, product, script, out, name, pre=None):
    src = open(path, encoding="utf-8").read()
    if pre:
        src = pre(src)
    stmts = [s for s in split(strip_comments(src)) if not drop(s)]
    write(out, name, header(product, script), stmts)


def parse_postgres(path):
    """Return the tables, the keys, the indexes and the inserts of the script."""
    stmts = split(strip_comments(open(path, encoding="utf-8").read()))
    tables, fks, indexes, inserts = {}, [], [], {}
    for s in stmts:
        if s.startswith("CREATE TABLE"):
            m = re.match(r"CREATE TABLE (\w+)\s*\((.*)\)\s*$", s, re.S)
            cols, cons = [], []
            for line in m.group(2).split("\n"):
                line = line.strip().rstrip(",")
                if not line:
                    continue
                if line.startswith("CONSTRAINT"):
                    cons.append(line)
                else:
                    cols.append(line)
            tables[m.group(1)] = (cols, cons)
        elif s.startswith("ALTER TABLE"):
            fks.append(re.sub(r"\s+", " ", s))
        elif s.startswith("CREATE INDEX"):
            indexes.append(s)
        elif s.startswith("INSERT INTO"):
            inserts.setdefault(re.match(r"INSERT INTO (\w+)", s).group(1), []).append(s)
    return tables, fks, indexes, inserts


def rows_of(insert):
    """Split an INSERT of a list of rows into its head and the text of each row."""
    head, body = insert.split(" VALUES", 1)
    rows, depth, quoted, start = [], 0, False, 0
    for i, c in enumerate(body):
        if c == "'":
            quoted = not quoted
        elif quoted:
            continue
        elif c == "(":
            if depth == 0:
                start = i
            depth += 1
        elif c == ")":
            depth -= 1
            if depth == 0:
                rows.append(body[start:i + 1])
    return head, rows


def plain(row):
    """Write a row with no N prefix on a string and each date in the ISO form."""
    row = re.sub(r"(?<![\w'])N'", "'", row)
    return re.sub(r"'(\d{4})/(\d{1,2})/(\d{1,2})'",
                  lambda m: "'%s-%02d-%02d 00:00:00'" % (m.group(1), int(m.group(2)), int(m.group(3))), row)


def one_row_each(inserts, tables=ORDER):
    out = []
    for t in tables:
        for insert in inserts[t]:
            head, rows = rows_of(insert)
            for r in rows:
                out.append(f"{head} VALUES {plain(r)}")
    return out


def convert_type(t, product):
    t = t.strip()
    if product == "hana":
        t = re.sub(r"^VARCHAR", "NVARCHAR", t)
        t = t.replace("NUMERIC", "DECIMAL")
    t = re.sub(r"\bINT\b", "INTEGER", t)
    return t


def table_sql(name, cols, cons, product, inline_fks):
    lines = []
    for c in cols:
        m = re.match(r"(\w+) (.*)$", c)
        lines.append(f"    {m.group(1)} {convert_type(m.group(2), product)}")
    lines.extend("    " + c for c in cons)
    lines.extend("    " + f for f in inline_fks)
    return f"CREATE TABLE {name}\n(\n" + ",\n".join(lines) + "\n)"


def foreign_keys(fks):
    """Return each key as the table, the name and the clause, with no action."""
    out = []
    for s in fks:
        m = re.match(r"ALTER TABLE (\w+) ADD CONSTRAINT (\w+) (FOREIGN KEY .*?) ON DELETE", s)
        out.append((m.group(1), m.group(2), m.group(3)))
    return out


def derived(path, out, product, name, head_extra=""):
    tables, fks, indexes, inserts = parse_postgres(path)
    keys = foreign_keys(fks)
    stmts = []
    if product == "duckdb":
        # DuckDB takes no key added to a table, so each key is in CREATE TABLE.
        for t in ORDER:
            inline = [f"CONSTRAINT {n} {c}" for (tt, n, c) in keys if tt == t]
            stmts.append(table_sql(t, *tables[t], product, inline))
        stmts.extend(one_row_each_block(inserts))
        stmts.extend(indexes)
    else:
        for t in ORDER:
            stmts.append(table_sql(t, *tables[t], product, []))
        stmts.extend(one_row_each(inserts))
        stmts.extend(f"ALTER TABLE {t} ADD CONSTRAINT {n} {c}" for (t, n, c) in keys)
        stmts.extend(indexes)
    write(out, name, header(product, "Chinook_PostgreSql.sql") + head_extra, stmts)


def one_row_each_block(inserts):
    """DuckDB takes a list of rows, so each table is one statement. The table
    employee refers to itself, and DuckDB refuses a row that refers to another
    row of the same statement, so each of its rows is a statement."""
    out = []
    for t in ORDER:
        if t == "employee":
            out.extend(one_row_each({"employee": inserts[t]}, ["employee"]))
            continue
        for insert in inserts[t]:
            head, rows = rows_of(insert)
            out.append(head + " VALUES\n    " + ",\n    ".join(plain(r) for r in rows))
    return out


def main():
    src, out = sys.argv[1], sys.argv[2]
    p = lambda f: os.path.join(src, f)
    upstream(p("Chinook_PostgreSql.sql"),
             lambda s: s.startswith(("DROP DATABASE", "CREATE DATABASE", "\\c")),
             "PostgreSQL", "Chinook_PostgreSql.sql", out, "postgres.sql")
    upstream(p("Chinook_MySql.sql"),
             lambda s: s.startswith(("DROP DATABASE", "CREATE DATABASE", "USE ")),
             "MySQL and MariaDB", "Chinook_MySql.sql", out, "mysql.sql")
    upstream(p("Chinook_SqlServer.sql"),
             lambda s: s.startswith(("CREATE DATABASE", "USE ")),
             "SQL Server", "Chinook_SqlServer.sql", out, "sqlserver.sql",
             pre=lambda t: re.sub(r"IF EXISTS \(SELECT name FROM master.*?\nEND\n", "",
                                  re.sub(r"(?m)^GO\s*$", "", t), flags=re.S))
    upstream(p("Chinook_Oracle.sql"),
             lambda s: s.startswith(("GRANT", "CONNECT", "commit", "exit")),
             "Oracle", "Chinook_Oracle.sql", out, "oracle.sql")
    upstream(p("Chinook_Sqlite.sql"),
             lambda s: s.startswith("DROP TABLE"),
             "SQLite", "Chinook_Sqlite.sql", out, "sqlite3.sql")
    derived(p("Chinook_PostgreSql.sql"), out, "duckdb", "duckdb.sql")
    derived(p("Chinook_PostgreSql.sql"), out, "firebird", "firebird.sql")
    derived(p("Chinook_PostgreSql.sql"), out, "hana", "hana.sql")


main()
