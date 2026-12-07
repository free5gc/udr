package postgresql

import (
	"context"
	"errors"
	"fmt"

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
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL pool: %w", err)
	}
	var version int
	err = pool.QueryRow(ctx, "SELECT version FROM udr_schema_version WHERE singleton = true").Scan(&version)
	if err != nil || version != 1 {
		pool.Close()
		if err != nil {
			return nil, fmt.Errorf("open PostgreSQL UDR schema (apply migrations first): %w", err)
		}
		return nil, fmt.Errorf("unsupported PostgreSQL UDR schema version %d", version)
	}
	return &udrPostgres{pool: pool, schema: schema}, nil
}

func (u *udrPostgres) Close(ctx context.Context) error {
	// pgxpool.Close drains borrowed connections; it does not take a context.
	u.pool.Close()
	return nil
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
