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
	for range 3 {
		got, ok, err := s.visit(ctx, code)
		if err != nil || !ok || got != "https://example.com" {
			t.Fatalf("visit: got %q, %v, %v", got, ok, err)
		}
	}
	l, ok, err := s.stats(ctx, code)
	if err != nil || !ok || l.Clicks != 3 {
		t.Fatalf("stats: got %+v, %v, %v", l, ok, err)
	}
	if _, ok, _ := s.visit(ctx, "nope00"); ok {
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

	for range 2 {
		got, ok, err := s.visit(ctx, code)
		if err != nil || !ok || got != "https://example.com/postgres-test" {
			t.Fatalf("visit: got %q, %v, %v", got, ok, err)
		}
	}
	l, ok, err := s.stats(ctx, code)
	if err != nil || !ok || l.Clicks != 2 {
		t.Fatalf("stats: got %+v, %v, %v", l, ok, err)
	}
	if _, ok, err := s.visit(ctx, "nope00"); err != nil || ok {
		t.Fatalf("an unknown code should be missing without an error: %v, %v", ok, err)
	}
}