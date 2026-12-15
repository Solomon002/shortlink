package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// linkStore saves short links. The app keeps them in memory when no database
// is configured, and in Postgres otherwise.
type linkStore interface {
	// add saves target under a new random code and returns the code.
	add(ctx context.Context, target string) (string, error)
	// get returns the address saved under code, and whether it exists.
	get(ctx context.Context, code string) (string, bool, error)
}

func randomCode(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))]
	}
	return string(b)
}

// memoryStore forgets everything when the app restarts.
type memoryStore struct {
	mu    sync.Mutex
	links map[string]string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{links: map[string]string{}}
}

func (s *memoryStore) add(_ context.Context, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for {
		code := randomCode(6)
		if _, taken := s.links[code]; !taken {
			s.links[code] = target
			return code, nil
		}
	}
}

func (s *memoryStore) get(_ context.Context, code string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	target, ok := s.links[code]
	return target, ok, nil
}

// postgresStore keeps links in a Postgres table, so they survive restarts.
type postgresStore struct {
	pool *pgxpool.Pool
}

func newPostgresStore(ctx context.Context, databaseURL string) (*postgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("set up database connection: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("reach the database: %w", err)
	}

	_, err = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS links (
			code       text PRIMARY KEY,
			target     text NOT NULL,
			created_at timestamptz NOT NULL DEFAULT now()
		)`)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("create the links table: %w", err)
	}
	return &postgresStore{pool: pool}, nil
}

func (s *postgresStore) add(ctx context.Context, target string) (string, error) {
	// A random code can, rarely, already exist. In that case the insert adds
	// nothing, so try a different code.
	for range 5 {
		code := randomCode(6)
		tag, err := s.pool.Exec(ctx,
			`INSERT INTO links (code, target) VALUES ($1, $2) ON CONFLICT (code) DO NOTHING`,
			code, target)
		if err != nil {
			return "", fmt.Errorf("save link: %w", err)
		}
		if tag.RowsAffected() == 1 {
			return code, nil
		}
	}
	return "", errors.New("could not find a free code")
}

func (s *postgresStore) get(ctx context.Context, code string) (string, bool, error) {
	var target string
	err := s.pool.QueryRow(ctx, `SELECT target FROM links WHERE code = $1`, code).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("look up link: %w", err)
	}
	return target, true, nil
}