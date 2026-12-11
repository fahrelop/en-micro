// Package storetest opens an isolated store per test: each test gets its own
// PostgreSQL schema, so packages can run their database tests in parallel.
package storetest

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/fahrelop/en-micro/internal/store"
	"github.com/jackc/pgx/v5"
)

// Open returns a migrated store in a fresh schema, or skips the test when
// $EM_TEST_DATABASE_URL is unset.
func Open(t *testing.T) *store.Store {
	t.Helper()
	url := os.Getenv("EM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("EM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	schema := "t_" + strings.ToLower(strings.TrimPrefix(store.NewID("x"), "x_"))
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	c.Close(ctx)
	scoped := url
	switch {
	case strings.Contains(url, "://") && strings.Contains(url, "?"):
		scoped += "&search_path=" + schema
	case strings.Contains(url, "://"):
		scoped += "?search_path=" + schema
	default:
		scoped += " search_path=" + schema
	}
	s, err := store.Open(ctx, scoped)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close()
		if c, err := pgx.Connect(context.Background(), url); err == nil {
			c.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
			c.Close(context.Background())
		}
	})
	return s
}
