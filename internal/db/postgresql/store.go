package postgresql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/free5gc/udr/internal/db"
)

// All table names and predicates are adapter constants; resource values use SQL parameters.
func (u *udrPostgres) getOne(ctx context.Context, table, where string, args ...interface{}) (db.Document, error) {
	var data []byte
	err := u.pool.QueryRow(ctx, "SELECT doc - '_id' FROM "+pgx.Identifier{table}.Sanitize()+
		" WHERE "+where+" ORDER BY id LIMIT 1", args...).Scan(&data)
	if err != nil {
		return nil, dbError(err)
	}
	var doc db.Document
	err = json.Unmarshal(data, &doc)
	return doc, err
}

func (u *udrPostgres) list(ctx context.Context, table, where string, args ...interface{}) ([]db.Document, error) {
	rows, err := u.pool.Query(ctx, "SELECT doc - '_id' FROM "+pgx.Identifier{table}.Sanitize()+
		" WHERE "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, dbError(err)
	}
	defer rows.Close()
	// Mongo's GetMany returns nil for an empty query result.
	var result []db.Document
	for rows.Next() {
		var data []byte
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		var doc db.Document
		if err = json.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		result = append(result, doc)
	}
	return result, rows.Err()
}

func (u *udrPostgres) putOne(
	ctx context.Context, table, where string, data db.Document, args ...interface{},
) (bool, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return false, err
	}
	// Lock the lookup key even when no row exists. Different resources/UEs can
	// proceed concurrently, while competing inserts of the same resource serialize.
	key, err := json.Marshal([]interface{}{u.schema, table, where, args})
	if err != nil {
		return false, err
	}
	existed := false
	err = pgx.BeginFunc(ctx, u.pool, func(tx pgx.Tx) error {
		if _, lockErr := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", string(key)); lockErr != nil {
			return lockErr
		}
		var id int64
		lookupErr := tx.QueryRow(ctx, "SELECT id FROM "+pgx.Identifier{table}.Sanitize()+
			" WHERE "+where+" ORDER BY id LIMIT 1 FOR UPDATE", args...).Scan(&id)
		if errors.Is(lookupErr, pgx.ErrNoRows) {
			// Preserve the payload as supplied, including an absent resource key.
			_, insertErr := tx.Exec(ctx, "INSERT INTO "+pgx.Identifier{table}.Sanitize()+" (doc) VALUES ($1)", payload)
			return insertErr
		}
		if lookupErr != nil {
			return lookupErr
		}
		existed = true
		_, updateErr := tx.Exec(ctx, "UPDATE "+pgx.Identifier{table}.Sanitize()+" SET doc = doc || $1::jsonb WHERE id = $2",
			payload, id)
		return updateErr
	})
	if err != nil {
		return false, dbError(err)
	}
	return existed, nil
}

func (u *udrPostgres) deleteOne(ctx context.Context, table, where string, args ...interface{}) error {
	name := pgx.Identifier{table}.Sanitize()
	_, err := u.pool.Exec(ctx, "DELETE FROM "+name+" WHERE id = (SELECT id FROM "+name+
		" WHERE "+where+" ORDER BY id LIMIT 1 FOR UPDATE)", args...)
	return dbError(err)
}

// changeOne locks a snapshot and applies the legacy $set of the modified document.
// Top-level fields removed by a JSON/merge patch therefore remain in storage.
func (u *udrPostgres) changeOne(
	ctx context.Context, table, where string, change func([]byte) ([]byte, error), args ...interface{},
) (db.Document, db.Document, error) {
	var original, updated db.Document
	var readErr error
	err := pgx.BeginFunc(ctx, u.pool, func(tx pgx.Tx) error {
		var id int64
		var data []byte
		name := pgx.Identifier{table}.Sanitize()
		if lookupErr := tx.QueryRow(ctx, "SELECT id, doc - '_id' FROM "+name+
			" WHERE "+where+" ORDER BY id LIMIT 1 FOR UPDATE", args...).Scan(&id, &data); lookupErr != nil {
			return lookupErr
		}
		if decodeErr := json.Unmarshal(data, &original); decodeErr != nil {
			return decodeErr
		}
		modified, changeErr := change(data)
		if changeErr != nil {
			return changeErr
		}
		// Reject non-object patch results, like mongoapi's map unmarshal.
		var object db.Document
		if decodeErr := json.Unmarshal(modified, &object); decodeErr != nil || object == nil {
			return fmt.Errorf("patch result must be an object")
		}
		if _, updateErr := tx.Exec(ctx, "UPDATE "+name+
			" SET doc = doc || $1::jsonb WHERE id = $2", modified, id); updateErr != nil {
			return updateErr
		}
		// Mongo's patch wrapper reads again using the original lookup key. If
		// a patch changes that key, the write still succeeds but the read misses.
		readErr = tx.QueryRow(ctx, "SELECT doc - '_id' FROM "+name+
			" WHERE "+where+" ORDER BY id LIMIT 1", args...).Scan(&data)
		if errors.Is(readErr, pgx.ErrNoRows) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
		return json.Unmarshal(data, &updated)
	})
	if err != nil {
		return original, nil, dbError(err)
	}
	return original, updated, dbError(readErr)
}
