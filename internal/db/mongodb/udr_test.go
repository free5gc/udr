package mongodb

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db/dbtest"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/mongoapi"
)

func TestUdrContract(t *testing.T) {
	url := os.Getenv("MONGODB_URL")
	if url == "" {
		t.Skip("set MONGODB_URL to run MongoDB contract tests")
	}
	ctx := context.Background()
	name := "udr_contract_" + uuid.New().String()
	store, err := NewUdr(ctx, &factory.Mongodb{Name: name, Url: url})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close(ctx)) })
	t.Cleanup(func() { require.NoError(t, mongoapi.Client.Database(name).Drop(ctx)) })
	resources := map[string]string{
		collAmf3gppRegistration:        "Amf3gppRegistration",
		collAmfNon3gppRegistration:     "AmfNon3gppRegistration",
		collSmfRegistration:            "SmfRegistration",
		collSmsf3gppRegistration:       "Smsf3gppRegistration",
		collSmsfNon3gppRegistration:    "SmsfNon3gppRegistration",
		collAuthenticationSubscription: "AuthenticationSubscription",
		collAuthenticationStatus:       "AuthenticationStatus",
		collAuthenticationSoR:          "AuthenticationSoR",
		collAmData:                     "AmData",
		collSmfSelectionData:           "SmfSelectionData",
		collSmsData:                    "SmsData",
		collSmsMngData:                 "SmsMngData",
		collTraceData:                  "TraceData",
		collSharedData:                 "SharedData",
		collOdbData:                    "OdbData",
		collEeProfileData:              "EeProfileData",
		collOperatorSpecificData:       "OperatorSpecificData",
		collPpData:                     "PpData",
		collBdtData:                    "BdtData",
		collPlmnUePolicySet:            "PlmnUePolicySet",
		collSponsorConnectivityData:    "SponsorConnectivityData",
		collUeAmPolicyData:             "UeAmPolicyData",
		collUeSmPolicyData:             "UeSmPolicyData",
		collUeOperatorSpecificData:     "UeOperatorSpecificData",
		collUsageMonData:               "UsageMonData",
		collUePolicySet:                "UePolicySet",
		collInfluenceData:              "InfluenceData",
		collPfd:                        "Pfd",
		collSmData:                     "SmData",
		collIdentityData:               "IdentityData",
	}
	for collection, resource := range resources {
		first, second := dbtest.SeedDocuments(resource)
		_, err = mongoapi.Client.Database(name).Collection(collection).InsertMany(ctx, []interface{}{second, first})
		require.NoError(t, err)
	}
	t.Run("unmodified BSON fields", func(t *testing.T) {
		coll := mongoapi.Client.Database(name).Collection(collAmf3gppRegistration)
		const counter int64 = 9007199254740993
		_, insertErr := coll.InsertOne(ctx, bson.M{"ueId": "large", "counter": counter, "purgeFlag": false})
		require.NoError(t, insertErr)
		_, _, patchErr := store.PatchAmf3gppRegistration(ctx, "large",
			[]models.PatchItem{{Op: models.PatchOperation_REPLACE, Path: "/purgeFlag", Value: true}})
		require.NoError(t, patchErr)
		data, readErr := store.GetAmf3gppRegistration(ctx, "large")
		require.NoError(t, readErr)
		require.Equal(t, counter, data["counter"])
	})
	dbtest.RunUdrSuite(t, store)
	for collection, resource := range resources {
		count, countErr := mongoapi.Client.Database(name).Collection(collection).CountDocuments(ctx,
			bson.M{"marker": "second-" + resource})
		require.NoError(t, countErr)
		require.EqualValues(t, 1, count, resource)
	}
}
