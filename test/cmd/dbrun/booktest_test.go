package main

import (
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// TestEveryBooktestFileIsEmbedded holds that the file of each product is in the
// embedded files, is not empty, names the dbtpl example and makes both tables.
func TestEveryBooktestFileIsEmbedded(t *testing.T) {
	t.Parallel()
	for d, src := range booktestSources {
		b, err := booktestFiles.ReadFile(src.file)
		if err != nil {
			t.Errorf("%s: reading %s: %v", d, src.file, err)
			continue
		}
		text := string(b)
		if !strings.Contains(text, "https://github.com/xo/dbtpl") {
			t.Errorf("%s: %s does not name the dbtpl project", d, src.file)
		}
		for _, want := range []string{"CREATE TABLE authors", "CREATE TABLE books", "authors_name_idx", "books_title_idx"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %s does not hold %q", d, src.file, want)
			}
		}
		// SQLite has no routine, so its file holds no say_hello.
		if d != dbmeta.SQLite3 && !strings.Contains(text, "say_hello") {
			t.Errorf("%s: %s does not hold say_hello", d, src.file)
		}
	}
}

// TestBooktestFilesLoadNoRows holds that no file inserts a row, because the
// program of the dbtpl example inserts its own.
func TestBooktestFilesLoadNoRows(t *testing.T) {
	t.Parallel()
	for d, src := range booktestSources {
		b, err := booktestFiles.ReadFile(src.file)
		if err != nil {
			t.Fatalf("%s: reading %s: %v", d, src.file, err)
		}
		if strings.Contains(strings.ToUpper(string(b)), "INSERT INTO") {
			t.Errorf("%s: %s inserts a row", d, src.file)
		}
	}
}

// TestBooktestFilesNeedOnlyUsql holds that no file ends a statement with a line
// that holds only a slash, because usql ends a statement at a semicolon.
func TestBooktestFilesNeedOnlyUsql(t *testing.T) {
	t.Parallel()
	for d, src := range booktestSources {
		b, err := booktestFiles.ReadFile(src.file)
		if err != nil {
			t.Fatalf("%s: reading %s: %v", d, src.file, err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if strings.TrimSpace(l) == "/" {
				t.Errorf("%s: %s line %d is a slash, and usql ends a statement at a semicolon", d, src.file, i+1)
				break
			}
		}
	}
}

// TestBooktestProductsCount holds the products that have the fixture.
func TestBooktestProductsCount(t *testing.T) {
	t.Parallel()
	if got := len(booktestSources); got != 6 {
		t.Errorf("the fixture is written for %d products, and the test expects 6", got)
	}
}
