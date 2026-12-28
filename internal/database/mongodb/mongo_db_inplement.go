package mongodb

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"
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
	collName string, ueId string, patchJSON []byte, filter bson.M,
) (map[string]interface{}, map[string]interface{}, *models.ProblemDetails) {
	patch, err := jsonpatch.DecodePatch(patchJSON)
	if err != nil || len(patch) == 0 {
		return nil, nil, &models.ProblemDetails{
			Status: http.StatusBadRequest, Cause: "INVALID_MSG_FORMAT", Detail: "Invalid JSON Patch document",
		}
	}
	origValue, err := mongoapi.RestfulAPIGetOne(collName, filter)
	if err != nil {
		logger.DbLog.Errorln(err)
		return nil, nil, util.ProblemDetailsSystemFailure("Cannot read the resource to be modified")
	}
	if origValue == nil {
		return nil, nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}
	original, err := json.Marshal(origValue)
	if err != nil {
		return nil, nil, util.ProblemDetailsSystemFailure("Cannot encode the resource to be modified")
	}
	options := jsonpatch.NewApplyOptions()
	options.SupportNegativeIndices = false
	modified, err := patch.ApplyWithOptions(original, options)
	if err != nil {
		return nil, nil, &models.ProblemDetails{
			Status: http.StatusUnprocessableEntity, Cause: "UNPROCESSABLE_REQUEST", Detail: "Cannot apply the JSON Patch",
		}
	}
	var newValue map[string]interface{}
	decoder := json.NewDecoder(bytes.NewReader(modified))
	decoder.UseNumber()
	if err = decoder.Decode(&newValue); err != nil || newValue == nil {
		return nil, nil, &models.ProblemDetails{
			Status: http.StatusUnprocessableEntity, Cause: "UNPROCESSABLE_REQUEST", Detail: "The resource must remain an object",
		}
	}
	newValue["ueId"] = ueId
	// Replace the complete result so removals are persisted. The shared JSON
	// Patch utility uses $set and does not expose whether any document matched.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := mongoapi.Client.Database(m.Name).Collection(collName).ReplaceOne(ctx, filter, newValue)
	if err != nil {
		logger.DbLog.Errorln(err)
		return nil, nil, util.ProblemDetailsSystemFailure("Cannot store the modified resource")
	}
	if result.MatchedCount == 0 {
		return nil, nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}
	return origValue, newValue, nil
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
