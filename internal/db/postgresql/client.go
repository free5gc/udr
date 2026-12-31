package postgresql

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/pkg/factory"
)

type udrPostgres struct {
	pool   *pgxpool.Pool
	schema string
}

var _ db.UdrDbOperation = (*udrPostgres)(nil)

func NewUdr(ctx context.Context, cfg *factory.Postgresql) (db.UdrDbOperation, error) {
	if cfg == nil || cfg.Dsn == "" {
		return nil, fmt.Errorf("missing PostgreSQL DSN")
	}
	config, err := pgxpool.ParseConfig(cfg.Dsn)
	if err != nil {
		// A parser error can contain credentials from the DSN.
		return nil, fmt.Errorf("invalid PostgreSQL DSN")
	}
	schema := cfg.Schema
	if schema == "" {
		schema = "udr"
	}
	config.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{schema}.Sanitize()
	config.ConnConfig.RuntimeParams["default_transaction_isolation"] = "read committed"
	if config.ConnConfig.ConnectTimeout == 0 {
		config.ConnConfig.ConnectTimeout = 5 * time.Second
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL pool: %w", err)
	}
	if err = waitForSchema(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &udrPostgres{pool: pool, schema: schema}, nil
}

// Only retry transient connection failures. Missing migrations and
// authentication errors must reach the caller before NRF registration.
func waitForSchema(ctx context.Context, pool *pgxpool.Pool) error {
	for {
		var version int
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := pool.QueryRow(attempt, "SELECT version FROM udr_schema_version WHERE singleton = true").Scan(&version)
		cancel()
		if err == nil {
			if version != 1 {
				return fmt.Errorf("unsupported PostgreSQL UDR schema version %d", version)
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var pgErr *pgconn.PgError
		var netErr *net.OpError
		if errors.As(err, &pgErr) {
			if pgErr.Code != "57P03" {
				return fmt.Errorf("open PostgreSQL UDR schema: %w", err)
			}
		} else if !errors.As(err, &netErr) && !errors.Is(err, context.DeadlineExceeded) && !pgconn.Timeout(err) {
			return fmt.Errorf("open PostgreSQL UDR schema: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (u *udrPostgres) Close(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		u.pool.Close()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return db.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("%w: %s", db.ErrAlreadyExists, pgErr.ConstraintName)
	}
	return err
}
