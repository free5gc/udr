package mongodb

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/util/mongoapi"
)

func (u *udrMongo) GetInfluenceData(ctx context.Context, influenceId string) (db.Document, error) {
	return getOne(collInfluenceData, bson.M{"influenceId": influenceId})
}

func (u *udrMongo) PutInfluenceData(ctx context.Context, influenceId string, data db.Document) (bool, error) {
	return mongoapi.RestfulAPIPutOne(collInfluenceData, bson.M{"influenceId": influenceId}, data)
}

func (u *udrMongo) DeleteInfluenceData(ctx context.Context, influenceId string) error {
	return mongoapi.RestfulAPIDeleteOne(collInfluenceData, bson.M{"influenceId": influenceId})
}

func (u *udrMongo) GetPfd(ctx context.Context, applicationId string) (db.Document, error) {
	return getOne(collPfd, bson.M{"applicationId": applicationId})
}

func (u *udrMongo) PutPfd(ctx context.Context, applicationId string, data db.Document) (bool, error) {
	return mongoapi.RestfulAPIPutOne(collPfd, bson.M{"applicationId": applicationId}, data)
}

func (u *udrMongo) DeletePfd(ctx context.Context, applicationId string) error {
	return mongoapi.RestfulAPIDeleteOne(collPfd, bson.M{"applicationId": applicationId})
}

func (u *udrMongo) ListPfds(ctx context.Context) ([]db.Document, error) {
	return mongoapi.RestfulAPIGetMany(collPfd, bson.M{})
}
