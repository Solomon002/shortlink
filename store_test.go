package main

import (
	"context"
	"os"
	"testing"
)

func TestMemoryStore(t *testing.T) {
	ctx := context.Background()
	s := newMemoryStore()

	code, err := s.add(ctx, "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.get(ctx, code)
	if err != nil || !ok || got != "https://example.com" {
		t.Fatalf("get: got %q, %v, %v", got, ok, err)
	}
	if _, ok, _ := s.get(ctx, "nope00"); ok {
		t.Fatal("an unknown code should not be found")
	}
}

// TestPostgresStore needs a real database. It is skipped unless
// TEST_DATABASE_URL is set.
func TestPostgresStore(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	s, err := newPostgresStore(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.pool.Close)

	code, err := s.add(ctx, "https://example.com/postgres-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(ctx, `DELETE FROM links WHERE code = $1`, code)
	})

	got, ok, err := s.get(ctx, code)
	if err != nil || !ok || got != "https://example.com/postgres-test" {
		t.Fatalf("get: got %q, %v, %v", got, ok, err)
	}
	if _, ok, err := s.get(ctx, "nope00"); err != nil || ok {
		t.Fatalf("an unknown code should be missing without an error: %v, %v", ok, err)
	}
}