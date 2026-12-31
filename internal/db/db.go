package db

import (
	"encoding/json"
	"errors"

	jsonpatch "github.com/evanphx/json-patch/v5"

	"github.com/free5gc/openapi/models"
)

// Document preserves the existing schemaless API payload, including resource keys.
type Document = map[string]interface{}

var (
	ErrKeyChange     = errors.New("db: resource key cannot be changed")
	ErrInvalidPatch  = errors.New("db: patch cannot be applied")
	ErrNotFound      = errors.New("db: not found")
	ErrAlreadyExists = errors.New("db: already exists")
)

type DbType string

const (
	DbTypeMongoDB    DbType = "mongodb"
	DbTypePostgreSQL DbType = "postgresql"
)

// ApplySubscriptionPatch protects the URI identity, including the source of a move.
func ApplySubscriptionPatch(data []byte, patch []models.PatchItem) ([]byte, error) {
	for _, item := range patch {
		if item.Path == "/ueId" && item.Op != models.PatchOperation_TEST ||
			item.Op == models.PatchOperation_MOVE && item.From == "/ueId" {
			return nil, ErrKeyChange
		}
	}
	payload, err := json.Marshal(patch)
	if err != nil {
		return nil, err
	}
	ops, err := jsonpatch.DecodePatch(payload)
	if err != nil || len(ops) == 0 {
		return nil, ErrInvalidPatch
	}
	options := jsonpatch.NewApplyOptions()
	options.SupportNegativeIndices = false
	result, err := ops.ApplyWithOptions(data, options)
	if err != nil {
		return nil, ErrInvalidPatch
	}
	return result, nil
}

// ValidateUsageMonPatch protects both keys of the usage monitoring record.
func ValidateUsageMonPatch(ueId, limitId string, patch Document) error {
	if id, ok := patch["ueId"]; ok && id != ueId {
		return ErrKeyChange
	}
	if id, ok := patch["limitId"]; ok && id != limitId {
		return ErrKeyChange
	}
	if _, ok := patch["usageMonId"]; ok {
		return ErrKeyChange
	}
	return nil
}
