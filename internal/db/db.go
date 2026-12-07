package db

import "errors"

// Document preserves the existing schemaless API payload, including resource keys.
type Document = map[string]interface{}

var (
	ErrNotFound      = errors.New("db: not found")
	ErrAlreadyExists = errors.New("db: already exists")
)

type DbType string

const (
	DbTypeMongoDB    DbType = "mongodb"
	DbTypePostgreSQL DbType = "postgresql"
)
