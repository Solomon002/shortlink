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

// link is one short link and how many times it has been followed.
type link struct {
	Code   string
	Target string
	Clicks int64
}

// linkStore saves short links. The app keeps them in memory when no database
// is configured, and in Postgres otherwise.
type linkStore interface {
	// add saves target under a new random code and returns the code.
	add(ctx context.Context, target string) (string, error)
	// visit counts one click on code and returns the address it points to.
	visit(ctx context.Context, code string) (string, bool, error)
	// stats returns a link and its click count, without counting a click.
	stats(ctx context.Context, code string) (link, bool, error)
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
	links map[string]*link
}

func newMemoryStore() *memoryStore {
	return &memoryStore{links: map[string]*link{}}
}

func (s *memoryStore) add(_ context.Context, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for {
		code := randomCode(6)
		if _, taken := s.links[code]; !taken {
			s.links[code] = &link{Code: code, Target: target}
			return code, nil
		}
	}
}

func (s *memoryStore) visit(_ context.Context, code string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.links[code]
	if !ok {
		return "", false, nil
	}
	l.Clicks++
	return l.Target, true, nil
}

func (s *memoryStore) stats(_ context.Context, code string) (link, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.links[code]
	if !ok {
		return link{}, false, nil
	}
	return *l, true, nil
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

	// The table from step 4 has no click counter yet, so add the column.
	_, err = pool.Exec(ctx, `ALTER TABLE links ADD COLUMN IF NOT EXISTS clicks bigint NOT NULL DEFAULT 0`)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("add the clicks column: %w", err)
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

func (s *postgresStore) visit(ctx context.Context, code string) (string, bool, error) {
	// One statement adds the click and reads the address, so two visitors at
	// the same moment are both counted.
	var target string
	err := s.pool.QueryRow(ctx,
		`UPDATE links SET clicks = clicks + 1 WHERE code = $1 RETURNING target`, code).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("count click: %w", err)
	}
	return target, true, nil
}

func (s *postgresStore) stats(ctx context.Context, code string) (link, bool, error) {
	var l link
	err := s.pool.QueryRow(ctx,
		`SELECT code, target, clicks FROM links WHERE code = $1`, code).Scan(&l.Code, &l.Target, &l.Clicks)
	if errors.Is(err, pgx.ErrNoRows) {
		return link{}, false, nil
	}
	if err != nil {
		return link{}, false, fmt.Errorf("look up link: %w", err)
	}
	return l, true, nil
}