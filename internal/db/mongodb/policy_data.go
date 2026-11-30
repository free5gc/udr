package mongodb

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/util/mongoapi"
)

func (u *udrMongo) GetBdtData(ctx context.Context, bdtReferenceId string) (db.Document, error) {
	return getOne(collBdtData, bson.M{"bdtReferenceId": bdtReferenceId})
}

func (u *udrMongo) PutBdtData(ctx context.Context, bdtReferenceId string, data db.Document) (bool, error) {
	return mongoapi.RestfulAPIPutOne(collBdtData, bson.M{"bdtReferenceId": bdtReferenceId}, data)
}

func (u *udrMongo) DeleteBdtData(ctx context.Context, bdtReferenceId string) error {
	return mongoapi.RestfulAPIDeleteOne(collBdtData, bson.M{"bdtReferenceId": bdtReferenceId})
}

func (u *udrMongo) ListBdtData(ctx context.Context) ([]db.Document, error) {
	return mongoapi.RestfulAPIGetMany(collBdtData, bson.M{})
}

func (u *udrMongo) GetPlmnUePolicySet(ctx context.Context, plmnId string) (db.Document, error) {
	return getOne(collPlmnUePolicySet, bson.M{"plmnId": plmnId})
}

func (u *udrMongo) GetSponsorConnectivityData(ctx context.Context, sponsorId string) (db.Document, error) {
	return getOne(collSponsorConnectivityData, bson.M{"sponsorId": sponsorId})
}

func (u *udrMongo) GetUeAmPolicyData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collUeAmPolicyData, bson.M{"ueId": ueId})
}

func (u *udrMongo) GetUeSmPolicyData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collUeSmPolicyData, bson.M{"ueId": ueId})
}

func (u *udrMongo) GetUeOperatorSpecificData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collUeOperatorSpecificData, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutUeOperatorSpecificData(ctx context.Context, ueId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collUeOperatorSpecificData, bson.M{"ueId": ueId}, data)
	return err
}

func (u *udrMongo) GetUsageMonData(ctx context.Context, ueId string, usageMonId string) (db.Document, error) {
	return getOne(collUsageMonData, bson.M{"ueId": ueId, "usageMonId": usageMonId})
}

func (u *udrMongo) PutUsageMonData(ctx context.Context, ueId string, usageMonId string, data db.Document) error {
	_, err := mongoapi.RestfulAPIPutOne(collUsageMonData, bson.M{"ueId": ueId, "usageMonId": usageMonId}, data)
	return err
}

func (u *udrMongo) DeleteUsageMonData(ctx context.Context, ueId string, usageMonId string) error {
	return mongoapi.RestfulAPIDeleteOne(collUsageMonData, bson.M{"ueId": ueId, "usageMonId": usageMonId})
}

func (u *udrMongo) GetUePolicySet(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collUePolicySet, bson.M{"ueId": ueId})
}

func (u *udrMongo) PutUePolicySet(ctx context.Context, ueId string, data db.Document) (bool, error) {
	return mongoapi.RestfulAPIPutOne(collUePolicySet, bson.M{"ueId": ueId}, data)
}

func (u *udrMongo) MergePatchUePolicySet(ctx context.Context, ueId string, patch db.Document) error {
	return mongoapi.RestfulAPIMergePatch(collUePolicySet, bson.M{"ueId": ueId}, patch)
}
