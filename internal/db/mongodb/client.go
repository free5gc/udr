package mongodb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/mongoapi"
)

// Phase one encapsulates mongoapi's process-wide connection. Only one UDR
// database may be active in a process until mongoapi supports independent clients.
type udrMongo struct {
	client   *mongo.Client
	database *mongo.Database
}

var _ db.UdrDbOperation = (*udrMongo)(nil)

func NewUdr(ctx context.Context, cfg *factory.Mongodb) (db.UdrDbOperation, error) {
	if err := mongoapi.SetMongoDB(cfg.Name, cfg.Url); err != nil {
		return nil, err
	}
	return &udrMongo{client: mongoapi.Client, database: mongoapi.Client.Database(cfg.Name)}, nil
}

func (u *udrMongo) Close(ctx context.Context) error {
	err := u.client.Disconnect(ctx)
	if err == nil && mongoapi.Client == u.client {
		mongoapi.Client = nil
	}
	return err
}

func getOne(collection string, filter bson.M, opts ...interface{}) (db.Document, error) {
	data, err := mongoapi.RestfulAPIGetOne(collection, filter, opts...)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, db.ErrNotFound
	}
	return data, nil
}

func (u *udrMongo) patchOne(ctx context.Context, collection, ueId string, patch []models.PatchItem) (
	db.Document, db.Document, error,
) {
	coll := u.database.Collection(collection)
	// Retry only a failed snapshot match, never an ambiguous write error.
	for attempt := 0; attempt < 3; attempt++ {
		raw, err := coll.FindOne(ctx, bson.M{"ueId": ueId}).Raw()
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil, db.ErrNotFound
		}
		if err != nil {
			return nil, nil, err
		}
		var original db.Document
		if err = bson.Unmarshal(raw, &original); err != nil {
			return nil, nil, err
		}
		id := original["_id"]
		delete(original, "_id")
		updated, err := patchedDocument(original, patch)
		if err != nil {
			return original, nil, err
		}
		// Require the exact document used by test, copy and move. A concurrent
		// modification must be read and patched again under the same deadline.
		filter := bson.M{"_id": id, "ueId": ueId, "$expr": bson.M{
			"$eq": bson.A{"$$ROOT", bson.M{"$literal": raw}},
		}}
		var stored db.Document
		err = coll.FindOneAndReplace(ctx, filter, updated,
			options.FindOneAndReplace().SetReturnDocument(options.After)).Decode(&stored)
		if errors.Is(err, mongo.ErrNoDocuments) {
			continue
		}
		if err != nil {
			return original, nil, err
		}
		delete(stored, "_id")
		return original, stored, nil
	}
	return nil, nil, fmt.Errorf("subscription changed during patch")
}

func patchedDocument(original db.Document, patch []models.PatchItem) (db.Document, error) {
	data, err := json.Marshal(original)
	if err != nil {
		return nil, err
	}
	modified, err := db.ApplySubscriptionPatch(data, patch)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(modified, &fields); err != nil || fields == nil {
		return nil, db.ErrInvalidPatch
	}
	// Reuse unchanged BSON values so integers, dates and binary data retain
	// their original representation across an unrelated JSON modification.
	updated := make(db.Document, len(fields))
	for key, value := range fields {
		if old, exists := original[key]; exists {
			encoded, marshalErr := json.Marshal(old)
			if marshalErr != nil {
				return nil, marshalErr
			}
			if bytes.Equal(value, encoded) {
				updated[key] = old
				continue
			}
		}
		var decoded interface{}
		decoder := json.NewDecoder(bytes.NewReader(value))
		decoder.UseNumber()
		if err = decoder.Decode(&decoded); err != nil {
			return nil, db.ErrInvalidPatch
		}
		updated[key] = decoded
	}
	if updated["ueId"] != original["ueId"] {
		return nil, db.ErrKeyChange
	}
	return updated, nil
}
