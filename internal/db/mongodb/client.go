package mongodb

import (
	"context"
	"encoding/json"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/mongoapi"
)

// Phase one encapsulates mongoapi's process-wide connection. Only one UDR
// database may be active in a process until mongoapi supports independent clients.
type udrMongo struct{ client *mongo.Client }

var _ db.UdrDbOperation = (*udrMongo)(nil)

func NewUdr(ctx context.Context, cfg *factory.Mongodb) (db.UdrDbOperation, error) {
	if err := mongoapi.SetMongoDB(cfg.Name, cfg.Url); err != nil {
		return nil, err
	}
	return &udrMongo{client: mongoapi.Client}, nil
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

// Keep the existing read/patch/read sequence and mongoapi patch semantics.
func patchOne(collection string, filter bson.M, patch []models.PatchItem) (db.Document, db.Document, error) {
	original, err := getOne(collection, filter)
	if err != nil {
		return nil, nil, err
	}
	payload, err := json.Marshal(patch)
	if err != nil {
		return original, nil, err
	}
	if err = mongoapi.RestfulAPIJSONPatch(collection, filter, payload); err != nil {
		return original, nil, err
	}
	updated, err := getOne(collection, filter)
	return original, updated, err
}
