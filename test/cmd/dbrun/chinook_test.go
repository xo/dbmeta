package main

import (
	"strings"
	"testing"

	"github.com/xo/dbmeta"
)

// TestEveryChinookFileIsEmbedded holds that the file of each product is in the
// embedded files, is not empty and names the upstream project.
func TestEveryChinookFileIsEmbedded(t *testing.T) {
	t.Parallel()
	for d, src := range chinookSources {
		b, err := chinookFiles.ReadFile(src.file)
		if err != nil {
			t.Errorf("%s: reading %s: %v", d, src.file, err)
			continue
		}
		if len(b) == 0 {
			t.Errorf("%s: %s is empty", d, src.file)
		}
		if !strings.Contains(string(b), "https://github.com/lerocha/chinook-database") {
			t.Errorf("%s: %s does not name the upstream project", d, src.file)
		}
	}
}

// TestChinookFilesNeedOnlyUsql holds that no file ends a statement with a line
// that holds only a slash, because usql ends a statement at a semicolon.
func TestChinookFilesNeedOnlyUsql(t *testing.T) {
	t.Parallel()
	for d, src := range chinookSources {
		b, err := chinookFiles.ReadFile(src.file)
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

// TestChinookLicenseIsEmbedded holds that the license of the upstream project
// travels with the files, because the project asks for it.
func TestChinookLicenseIsEmbedded(t *testing.T) {
	t.Parallel()
	b, err := chinookFiles.ReadFile("chinook/LICENSE")
	if err != nil {
		t.Fatalf("reading the license: %v", err)
	}
	if !strings.Contains(string(b), "Luis Rocha") {
		t.Error("the license does not name its author")
	}
}

// TestChinookProductsCount holds the products that have the fixture.
func TestChinookProductsCount(t *testing.T) {
	t.Parallel()
	if got := len(chinookSources); got != 8 {
		t.Errorf("the fixture is written for %d products, and the test expects 8", got)
	}
}

// TestChinookFirebirdFileMakesElevenTables holds that the expression that
// drops the tables of a Firebird run finds every table of the file, because a
// table it misses stays in the database and makes the next run fail.
func TestChinookFirebirdFileMakesElevenTables(t *testing.T) {
	t.Parallel()
	b, err := chinookFiles.ReadFile(chinookSources[dbmeta.Firebird].file)
	if err != nil {
		t.Fatalf("reading the file: %v", err)
	}
	if got := len(chinookCreate.FindAllString(string(b), -1)); got != 11 {
		t.Errorf("the expression finds %d tables, and the file makes 11", got)
	}
}
