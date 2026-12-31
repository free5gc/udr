package mongodb

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"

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

// Read the same usage monitoring record that was patched.
func (u *udrMongo) GetUsageMonDataByLimitId(ctx context.Context, ueId, limitId string) (db.Document, error) {
	return getOne(collUsageMonData, bson.M{"ueId": ueId, "limitId": limitId})
}

func (u *udrMongo) MergePatchUsageMonData(ctx context.Context, ueId, limitId string, patch db.Document) error {
	if err := db.ValidateUsageMonPatch(ueId, limitId, patch); err != nil {
		return err
	}
	return mongoapi.RestfulAPIMergePatch(collUsageMonData, bson.M{"ueId": ueId, "limitId": limitId}, patch)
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
