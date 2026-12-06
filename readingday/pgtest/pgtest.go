// Package pgtest gives each integration test its own empty PostgreSQL database.
//
// One container starts per test binary. Each schema is applied once to a
// template database, and every test gets a fast copy of that template, so tests
// stay isolated without paying for a new container each time. Testcontainers
// removes the container when the test binary exits.
package pgtest

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	startOnce sync.Once
	startErr  error
	baseURL   *url.URL
	admin     *pgxpool.Pool

	mu        sync.Mutex // serializes CREATE DATABASE and guards templates/seq
	templates = map[string]string{}
	seq       int
)

// New returns a pool connected to a new database that already has schema applied.
func New(t testing.TB, schema string) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	startOnce.Do(func() { startErr = start(ctx) })
	if startErr != nil {
		t.Fatalf("pgtest: start postgres: %v", startErr)
	}

	mu.Lock()
	tmpl, err := template(ctx, schema)
	var name string
	if err == nil {
		seq++
		name = fmt.Sprintf("t%d", seq)
		_, err = admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, tmpl))
	}
	mu.Unlock()
	if err != nil {
		t.Fatalf("pgtest: create database: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn(name))
	if err != nil {
		t.Fatalf("pgtest: connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func start(ctx context.Context) error {
	pgc, err := postgres.Run(ctx, "postgres:15-alpine",
		postgres.WithDatabase("postgres"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		// Durability is useless for throwaway test data.
		testcontainers.WithCmdArgs("-c", "fsync=off", "-c", "synchronous_commit=off", "-c", "full_page_writes=off"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(time.Minute),
		),
	)
	if err != nil {
		return err
	}
	raw, err := pgc.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return err
	}
	if baseURL, err = url.Parse(raw); err != nil {
		return err
	}
	admin, err = pgxpool.New(ctx, dsn("postgres"))
	return err
}

// template returns the template database for schema, creating it on first use.
// The caller holds mu.
func template(ctx context.Context, schema string) (string, error) {
	if name, ok := templates[schema]; ok {
		return name, nil
	}
	name := fmt.Sprintf("tmpl%d", len(templates)+1)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		return "", err
	}
	pool, err := pgxpool.New(ctx, dsn(name))
	if err != nil {
		return "", err
	}
	_, err = pool.Exec(ctx, schema)
	pool.Close() // a template must have no open connections to be copied
	if err != nil {
		return "", fmt.Errorf("apply schema: %w", err)
	}
	templates[schema] = name
	return name, nil
}

func dsn(db string) string {
	u := *baseURL
	u.Path = "/" + db
	return u.String()
}
