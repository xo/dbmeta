package main

import (
	"testing"

	"github.com/xo/dbmeta/container"
)

// TestNightlyServersHoldTheFixtures checks that every nightly release loads the
// chinook and booktest fixtures, except Oracle 11g, whose SQL cannot hold them.
// A new product in the tier fails here until somebody decides. See D333.
func TestNightlyServersHoldTheFixtures(t *testing.T) {
	t.Parallel()
	for _, s := range container.AtTier(container.Nightly) {
		reason := noTestFixtures(target{Name: s.Name(), Dialect: s.Dialect})
		if got, want := reason != "", s.Name() == "oracle-11g"; got != want {
			t.Errorf("%s: the reason for no fixtures is %q", s.Name(), reason)
		}
	}
}
