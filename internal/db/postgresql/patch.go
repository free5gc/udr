package postgresql

import (
	"context"
	"encoding/json"

	jsonpatch "github.com/evanphx/json-patch/v5"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
)

func (u *udrPostgres) patchOne(
	ctx context.Context, table, where string, patch []models.PatchItem, args ...interface{},
) (db.Document, db.Document, error) {
	payload, err := json.Marshal(patch)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := jsonpatch.DecodePatch(payload)
	if err != nil {
		return nil, nil, err
	}
	return u.changeOne(ctx, table, where, parsed.Apply, args...)
}

func (u *udrPostgres) mergePatch(
	ctx context.Context, table, where string, patch db.Document, args ...interface{},
) error {
	payload, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	original, _, err := u.changeOne(ctx, table, where, func(data []byte) ([]byte, error) {
		return jsonpatch.MergePatch(data, payload)
	}, args...)
	if err == db.ErrNotFound && original == nil {
		// mongoapi marshals the missing document as null, which MergePatch
		// rejects. Preserve a patch error rather than mapping it to HTTP 404.
		_, err = jsonpatch.MergePatch([]byte("null"), payload)
	} else if err == db.ErrNotFound {
		// MergePatch has no post-write lookup in mongoapi.
		return nil
	}
	return err
}
