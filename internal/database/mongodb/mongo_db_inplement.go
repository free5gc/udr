package mongodb

import (
	"context"
	"encoding/json"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/mongoapi"
)

type MongoDbConnector struct {
	*factory.Mongodb
}

func NewMongoDbConnector(mongo *factory.Mongodb) MongoDbConnector {
	return MongoDbConnector{
		Mongodb: mongo,
	}
}

func (m MongoDbConnector) PatchDataToDBAndNotify(
	collName string, ueId string, patchItem []models.PatchItem, filter bson.M,
) (origValue, newValue map[string]interface{}, err error) {
	origValue, err = mongoapi.RestfulAPIGetOne(collName, filter)
	if err != nil {
		return
	}

	patchJSON, err := json.Marshal(patchItem)
	if err != nil {
		return
	}

	if err = mongoapi.RestfulAPIJSONPatch(collName, filter, patchJSON); err != nil {
		return
	}

	newValue, err = mongoapi.RestfulAPIGetOne(collName, filter)
	if err != nil {
		return
	}

	return
}

// ReplaceDataInDB uses ReplaceOne, so that a filter on other fields than the key acts as a
// compare-and-swap: MongoDB checks it and writes the document in one atomic operation.
func (m MongoDbConnector) ReplaceDataInDB(
	collName string, filter bson.M, doc map[string]interface{},
) (matched bool, err error) {
	result, err := mongoapi.Client.Database(m.Name).Collection(collName).ReplaceOne(
		context.Background(), filter, doc)
	if err != nil {
		return false, fmt.Errorf("ReplaceDataInDB err: %w", err)
	}
	return result.MatchedCount > 0, nil
}

func (m MongoDbConnector) GetDataFromDB(
	collName string, filter bson.M) (
	map[string]interface{}, *models.ProblemDetails,
) {
	data, err := mongoapi.RestfulAPIGetOne(collName, filter)
	if err != nil {
		return nil, openapi.ProblemDetailsSystemFailure(err.Error())
	}
	if data == nil {
		return nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}
	return data, nil
}

func (m MongoDbConnector) GetDataFromDBWithArg(collName string, filter bson.M, strength int) (
	map[string]interface{}, *models.ProblemDetails,
) {
	data, err := mongoapi.RestfulAPIGetOne(collName, filter, strength)
	if err != nil {
		return nil, openapi.ProblemDetailsSystemFailure(err.Error())
	}
	if data == nil {
		logger.ConsumerLog.Errorln("filter: ", filter)
		return nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}

	return data, nil
}

func (m MongoDbConnector) DeleteDataFromDB(collName string, filter bson.M) {
	if err := mongoapi.RestfulAPIDeleteOne(collName, filter); err != nil {
		logger.DataRepoLog.Errorf("deleteDataFromDB: %+v", err)
	}
}
