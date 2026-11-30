package mongodb

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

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
	for _, collection := range []string{
		collAmf3gppRegistration,
		collAmfNon3gppRegistration,
		collSmfRegistration,
		collSmsf3gppRegistration,
		collSmsfNon3gppRegistration,
		collAuthenticationSubscription,
		collAuthenticationStatus,
		collAuthenticationSoR,
		collAmData,
		collSmfSelectionData,
		collSmsData,
		collSmsMngData,
		collTraceData,
		collSharedData,
		collOdbData,
		collEeProfileData,
		collOperatorSpecificData,
		collPpData,
		collBdtData,
		collPlmnUePolicySet,
		collSponsorConnectivityData,
		collUeAmPolicyData,
		collUeSmPolicyData,
		collUeOperatorSpecificData,
		collUsageMonData,
		collUePolicySet,
		collInfluenceData,
		collPfd,
		collSmData, collIdentityData,
	} {
		_, err := mongoapi.Client.Database(name).Collection(collection).InsertOne(ctx, bson.M{
			"ueId": "contract-seed", "servingPlmnId": "contract-seed", "pduSessionId": int32(1),
			"sharedDataId": "contract-seed", "bdtReferenceId": "contract-seed", "plmnId": "contract-seed",
			"sponsorId": "contract-seed", "usageMonId": "contract-seed", "influenceId": "contract-seed",
			"applicationId": "contract-seed", "gpsi": "contract-gpsi", "marker": "original", "retained": "keep",
			"singleNssai": bson.M{"sst": 1, "sd": "ABCDEF"}, "dnnConfigurations": bson.M{"internet_example": bson.M{}},
			"dnn": "internet", "snssai": bson.M{"sst": 1, "sd": "ABCDEF"},
			"supi": "contract-supi", "interGroupId": "contract-group",
		})
		require.NoError(t, err)
	}
	dbtest.RunUdrSuite(t, store)
}
