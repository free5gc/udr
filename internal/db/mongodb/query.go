package mongodb

import (
	"context"
	"encoding/json"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/util/mongoapi"
)

func (u *udrMongo) GetIdentityData(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collIdentityData, bson.M{"$or": []bson.M{{"gpsi": ueId}, {"ueId": ueId}}})
}

func (u *udrMongo) ListSmfRegistrations(ctx context.Context, ueId string) ([]db.Document, error) {
	return mongoapi.RestfulAPIGetMany(collSmfRegistration, bson.M{"ueId": ueId}, mongoapi.COLLATION_STRENGTH_IGNORE_CASE)
}

func (u *udrMongo) ListSmData(
	ctx context.Context, ueId, servingPlmnId string, q db.SmDataQuery,
) ([]db.Document, error) {
	filter := bson.M{"ueId": ueId, "servingPlmnId": servingPlmnId}
	if q.Snssai != nil {
		filter["singleNssai.sst"] = q.Snssai.Sst
		if q.Snssai.Sd != "" {
			filter["singleNssai.sd"] = q.Snssai.Sd
		}
	}
	if q.Dnn != "" {
		filter["dnnConfigurations."+util.EscapeDnn(q.Dnn)] = bson.M{"$exists": true}
	}
	return mongoapi.RestfulAPIGetMany(collSmData, filter, mongoapi.COLLATION_STRENGTH_IGNORE_CASE)
}

func (u *udrMongo) GetUeSmPolicyDataIgnoreCase(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collUeSmPolicyData, bson.M{"ueId": ueId}, mongoapi.COLLATION_STRENGTH_IGNORE_CASE)
}

func (u *udrMongo) ListUsageMonData(ctx context.Context, ueId string) ([]db.Document, error) {
	return mongoapi.RestfulAPIGetMany(collUsageMonData, bson.M{"ueId": ueId})
}

// The existing notification path reads by UE alone after patching by limitId.
func (u *udrMongo) GetUsageMonDataForUe(ctx context.Context, ueId string) (db.Document, error) {
	return getOne(collUsageMonData, bson.M{"ueId": ueId})
}

func (u *udrMongo) MergePatchUsageMonData(ctx context.Context, ueId, limitId string, patch db.Document) error {
	return mongoapi.RestfulAPIMergePatch(collUsageMonData, bson.M{"ueId": ueId, "limitId": limitId}, patch)
}

func (u *udrMongo) PatchUeOperatorSpecificData(ctx context.Context, ueId string, patch []models.PatchItem) error {
	payload, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	return mongoapi.RestfulAPIJSONPatchExtend(collUeOperatorSpecificData, bson.M{"ueId": ueId}, payload,
		"operatorSpecificDataContainerMap")
}

func (u *udrMongo) ListInfluenceData(ctx context.Context, q db.InfluenceDataQuery) ([]db.Document, error) {
	var filters []bson.M
	if len(q.InfluenceIds) != 0 {
		filters = append(filters, bson.M{"influenceId": bson.M{"$in": q.InfluenceIds}})
	}
	if len(q.Dnns) != 0 {
		filters = append(filters, bson.M{"dnn": bson.M{"$in": q.Dnns}})
	}
	if len(q.InternalGroupIds) != 0 {
		filters = append(filters, bson.M{"$or": []bson.M{
			{"interGroupId": bson.M{"$in": q.InternalGroupIds}}, {"interGroupId": "AnyUE"},
		}})
	} else if len(q.Supis) != 0 {
		filters = append(filters, bson.M{"$or": []bson.M{{"supi": bson.M{"$in": q.Supis}}, {"interGroupId": "AnyUE"}}})
	}
	if q.Snssais != nil {
		var matches []bson.M
		for _, snssai := range q.Snssais {
			matches = append(matches, bson.M{"snssai.sst": snssai.Sst, "snssai.sd": snssai.Sd})
		}
		filters = append(filters, bson.M{"$or": matches})
	}
	// An unfiltered request historically returns an empty array without querying.
	if len(filters) == 0 {
		return []db.Document{}, nil
	}
	return mongoapi.RestfulAPIGetMany(collInfluenceData, bson.M{"$and": filters})
}
