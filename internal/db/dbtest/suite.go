// Package dbtest defines storage-independent UDR contracts.
package dbtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
)

// SeedDocuments gives each resource a distinct marker. Compound keys share
// the UE so a query that ignores the other key cannot pass by accident.
func SeedDocuments(resource string) (db.Document, db.Document) {
	first := db.Document{
		"ueId": "contract-seed", "servingPlmnId": "contract-seed", "pduSessionId": int32(1),
		"sharedDataId": "contract-seed", "bdtReferenceId": "contract-seed", "plmnId": "contract-seed",
		"sponsorId": "contract-seed", "usageMonId": "contract-seed", "limitId": "contract-seed",
		"influenceId": "contract-seed", "applicationId": "contract-seed", "gpsi": "contract-gpsi",
		"marker": resource, "retained": "keep", "singleNssai": db.Document{"sst": 1, "sd": "ABCDEF"},
		"dnnConfigurations": db.Document{"internet_example": db.Document{}},
		"dnn":               "internet", "snssai": db.Document{"sst": 1, "sd": "ABCDEF"},
		"supi": "contract-supi", "interGroupId": "contract-group",
	}
	second := db.Document{
		"ueId": "second", "servingPlmnId": "second", "pduSessionId": int32(2),
		"sharedDataId": "second", "bdtReferenceId": "second", "plmnId": "second",
		"sponsorId": "second", "usageMonId": "second", "limitId": "second",
		"influenceId": "second", "applicationId": "second", "gpsi": "second-gpsi",
		"marker": "second-" + resource,
	}
	switch resource {
	case "SmfRegistration", "UsageMonData", "AmData", "SmfSelectionData", "SmsData", "SmsMngData", "TraceData", "SmData":
		second["ueId"] = first["ueId"]
	}
	return first, second
}

// RunUdrSuite expects a fresh store populated with SeedDocuments.
// Provisioned SM data additionally has singleNssai={sst:1, sd:"ABCDEF"},
// dnnConfigurations={"internet_example":{}}. Identity has gpsi="contract-gpsi".
// Influence data has dnn="internet", snssai={sst:1,sd:"ABCDEF"},
// supi="contract-supi", interGroupId="contract-group".
// Setup/teardown are the implementation runner's responsibility. Assertions
// below access storage exclusively through UdrDbOperation.
func RunUdrSuite(t *testing.T, store db.UdrDbOperation) {
	ctx := context.Background()
	patch := []models.PatchItem{{Op: models.PatchOperation_REPLACE, Path: "/marker", Value: "patched"}}
	t.Run("Amf3gppRegistration", func(t *testing.T) {
		data, err := store.GetAmf3gppRegistration(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetAmf3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "Amf3gppRegistration", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutAmf3gppRegistration(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetAmf3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutAmf3gppRegistration(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetAmf3gppRegistration(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		original, updated, err := store.PatchAmf3gppRegistration(ctx, "contract-seed", patch)
		require.NoError(t, err)
		require.Equal(t, "updated", original["marker"])
		require.Equal(t, "patched", updated["marker"])
		_, _, err = store.PatchAmf3gppRegistration(ctx, "absent", patch)
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("AmfNon3gppRegistration", func(t *testing.T) {
		data, err := store.GetAmfNon3gppRegistration(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetAmfNon3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "AmfNon3gppRegistration", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutAmfNon3gppRegistration(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetAmfNon3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutAmfNon3gppRegistration(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetAmfNon3gppRegistration(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		original, updated, err := store.PatchAmfNon3gppRegistration(ctx, "contract-seed", patch)
		require.NoError(t, err)
		require.Equal(t, "updated", original["marker"])
		require.Equal(t, "patched", updated["marker"])
		_, _, err = store.PatchAmfNon3gppRegistration(ctx, "absent", patch)
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("SmfRegistration", func(t *testing.T) {
		data, err := store.GetSmfRegistration(ctx, "contract-missing", 99)
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSmfRegistration(ctx, "contract-seed", 1)
		require.NoError(t, err)
		require.Equal(t, "SmfRegistration", data["marker"])
		registrations, listErr := store.ListSmfRegistrations(ctx, "contract-seed")
		require.NoError(t, listErr)
		require.Len(t, registrations, 2)
		require.NotContains(t, data, "_id")
		existed, putErr := store.PutSmfRegistration(ctx, "contract-seed", 1, db.Document{
			"ueId":         "contract-seed",
			"pduSessionId": int32(1),
			"marker":       "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, true, existed)
		data, err = store.GetSmfRegistration(ctx, "contract-seed", 1)
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		existed, putErr = store.PutSmfRegistration(ctx, "contract-missing", 99, db.Document{
			"ueId":         "contract-missing",
			"pduSessionId": int32(99),
			"marker":       "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, false, existed)
		data, err = store.GetSmfRegistration(ctx, "contract-missing", 99)
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.NoError(t, store.DeleteSmfRegistration(ctx, "contract-seed", 1))
		require.NoError(t, store.DeleteSmfRegistration(ctx, "contract-seed", 1))
		_, err = store.GetSmfRegistration(ctx, "contract-seed", 1)
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("Smsf3gppRegistration", func(t *testing.T) {
		data, err := store.GetSmsf3gppRegistration(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSmsf3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "Smsf3gppRegistration", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutSmsf3gppRegistration(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetSmsf3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutSmsf3gppRegistration(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetSmsf3gppRegistration(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.NoError(t, store.DeleteSmsf3gppRegistration(ctx, "contract-seed"))
		require.NoError(t, store.DeleteSmsf3gppRegistration(ctx, "contract-seed"))
		_, err = store.GetSmsf3gppRegistration(ctx, "contract-seed")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("SmsfNon3gppRegistration", func(t *testing.T) {
		data, err := store.GetSmsfNon3gppRegistration(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSmsfNon3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "SmsfNon3gppRegistration", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutSmsfNon3gppRegistration(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetSmsfNon3gppRegistration(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutSmsfNon3gppRegistration(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetSmsfNon3gppRegistration(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.NoError(t, store.DeleteSmsfNon3gppRegistration(ctx, "contract-seed"))
		require.NoError(t, store.DeleteSmsfNon3gppRegistration(ctx, "contract-seed"))
		_, err = store.GetSmsfNon3gppRegistration(ctx, "contract-seed")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("AuthenticationSubscription", func(t *testing.T) {
		data, err := store.GetAuthenticationSubscription(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetAuthenticationSubscription(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "AuthenticationSubscription", data["marker"])
		require.NotContains(t, data, "_id")
		original, updated, err := store.PatchAuthenticationSubscription(ctx, "contract-seed", patch)
		require.NoError(t, err)
		require.Equal(t, "AuthenticationSubscription", original["marker"])
		require.Equal(t, "patched", updated["marker"])
		_, _, err = store.PatchAuthenticationSubscription(ctx, "absent", patch)
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("AuthenticationStatus", func(t *testing.T) {
		data, err := store.GetAuthenticationStatus(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetAuthenticationStatus(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "AuthenticationStatus", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutAuthenticationStatus(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetAuthenticationStatus(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutAuthenticationStatus(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetAuthenticationStatus(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
	})
	t.Run("AuthenticationSoR", func(t *testing.T) {
		data, err := store.GetAuthenticationSoR(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetAuthenticationSoR(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "AuthenticationSoR", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutAuthenticationSoR(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetAuthenticationSoR(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutAuthenticationSoR(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetAuthenticationSoR(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
	})
	t.Run("AmData", func(t *testing.T) {
		data, err := store.GetAmData(ctx, "contract-missing", "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetAmData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "AmData", data["marker"])
		data, err = store.GetAmData(ctx, "contract-seed", "second")
		require.NoError(t, err)
		require.Equal(t, "second-AmData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("SmfSelectionData", func(t *testing.T) {
		data, err := store.GetSmfSelectionData(ctx, "contract-missing", "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSmfSelectionData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "SmfSelectionData", data["marker"])
		data, err = store.GetSmfSelectionData(ctx, "contract-seed", "second")
		require.NoError(t, err)
		require.Equal(t, "second-SmfSelectionData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("SmsData", func(t *testing.T) {
		data, err := store.GetSmsData(ctx, "contract-missing", "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSmsData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "SmsData", data["marker"])
		data, err = store.GetSmsData(ctx, "contract-seed", "second")
		require.NoError(t, err)
		require.Equal(t, "second-SmsData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("SmsMngData", func(t *testing.T) {
		data, err := store.GetSmsMngData(ctx, "contract-missing", "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSmsMngData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "SmsMngData", data["marker"])
		data, err = store.GetSmsMngData(ctx, "contract-seed", "second")
		require.NoError(t, err)
		require.Equal(t, "second-SmsMngData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("TraceData", func(t *testing.T) {
		data, err := store.GetTraceData(ctx, "contract-missing", "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetTraceData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "TraceData", data["marker"])
		data, err = store.GetTraceData(ctx, "contract-seed", "second")
		require.NoError(t, err)
		require.Equal(t, "second-TraceData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("SharedData", func(t *testing.T) {
		data, err := store.GetSharedData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSharedData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "SharedData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("OdbData", func(t *testing.T) {
		data, err := store.GetOdbData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetOdbData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "OdbData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("EeProfileData", func(t *testing.T) {
		data, err := store.GetEeProfileData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetEeProfileData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "EeProfileData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("OperatorSpecificData", func(t *testing.T) {
		data, err := store.GetOperatorSpecificData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetOperatorSpecificData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "OperatorSpecificData", data["marker"])
		require.NotContains(t, data, "_id")
		original, updated, err := store.PatchOperatorSpecificData(ctx, "contract-seed", patch)
		require.NoError(t, err)
		require.Equal(t, "OperatorSpecificData", original["marker"])
		require.Equal(t, "patched", updated["marker"])
		_, _, err = store.PatchOperatorSpecificData(ctx, "absent", patch)
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("PpData", func(t *testing.T) {
		data, err := store.GetPpData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetPpData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "PpData", data["marker"])
		require.NotContains(t, data, "_id")
		original, updated, err := store.PatchPpData(ctx, "contract-seed", patch)
		require.NoError(t, err)
		require.Equal(t, "PpData", original["marker"])
		require.Equal(t, "patched", updated["marker"])
		_, _, err = store.PatchPpData(ctx, "absent", patch)
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("BdtData", func(t *testing.T) {
		data, err := store.GetBdtData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetBdtData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "BdtData", data["marker"])
		require.NotContains(t, data, "_id")
		existed, putErr := store.PutBdtData(ctx, "contract-seed", db.Document{
			"bdtReferenceId": "contract-seed",
			"marker":         "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, true, existed)
		data, err = store.GetBdtData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		existed, putErr = store.PutBdtData(ctx, "contract-missing", db.Document{
			"bdtReferenceId": "contract-missing",
			"marker":         "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, false, existed)
		data, err = store.GetBdtData(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		list, listErr := store.ListBdtData(ctx)
		require.NoError(t, listErr)
		require.Len(t, list, 3)
		require.NoError(t, store.DeleteBdtData(ctx, "contract-seed"))
		require.NoError(t, store.DeleteBdtData(ctx, "contract-seed"))
		_, err = store.GetBdtData(ctx, "contract-seed")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("PlmnUePolicySet", func(t *testing.T) {
		data, err := store.GetPlmnUePolicySet(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetPlmnUePolicySet(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "PlmnUePolicySet", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("SponsorConnectivityData", func(t *testing.T) {
		data, err := store.GetSponsorConnectivityData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetSponsorConnectivityData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "SponsorConnectivityData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("UeAmPolicyData", func(t *testing.T) {
		data, err := store.GetUeAmPolicyData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetUeAmPolicyData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "UeAmPolicyData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("UeSmPolicyData", func(t *testing.T) {
		data, err := store.GetUeSmPolicyData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetUeSmPolicyData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "UeSmPolicyData", data["marker"])
		require.NotContains(t, data, "_id")
	})
	t.Run("UeOperatorSpecificData", func(t *testing.T) {
		data, err := store.GetUeOperatorSpecificData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetUeOperatorSpecificData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "UeOperatorSpecificData", data["marker"])
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutUeOperatorSpecificData(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		}))
		data, err = store.GetUeOperatorSpecificData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutUeOperatorSpecificData(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		}))
		data, err = store.GetUeOperatorSpecificData(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
	})
	t.Run("UsageMonData", func(t *testing.T) {
		data, err := store.GetUsageMonData(ctx, "contract-missing", "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetUsageMonData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "UsageMonData", data["marker"])
		limits, listErr := store.ListUsageMonData(ctx, "contract-seed")
		require.NoError(t, listErr)
		require.Len(t, limits, 2)
		require.NotContains(t, data, "_id")
		require.NoError(t, store.PutUsageMonData(ctx, "contract-seed", "contract-seed", db.Document{
			"ueId":       "contract-seed",
			"usageMonId": "contract-seed",
			"marker":     "updated",
		}))
		data, err = store.GetUsageMonData(ctx, "contract-seed", "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		require.NoError(t, store.PutUsageMonData(ctx, "contract-missing", "contract-missing", db.Document{
			"ueId":       "contract-missing",
			"usageMonId": "contract-missing",
			"marker":     "updated",
		}))
		data, err = store.GetUsageMonData(ctx, "contract-missing", "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.NoError(t, store.DeleteUsageMonData(ctx, "contract-seed", "contract-seed"))
		require.NoError(t, store.DeleteUsageMonData(ctx, "contract-seed", "contract-seed"))
		_, err = store.GetUsageMonData(ctx, "contract-seed", "contract-seed")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("UePolicySet", func(t *testing.T) {
		data, err := store.GetUePolicySet(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetUePolicySet(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "UePolicySet", data["marker"])
		require.NotContains(t, data, "_id")
		existed, putErr := store.PutUePolicySet(ctx, "contract-seed", db.Document{
			"ueId":   "contract-seed",
			"marker": "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, true, existed)
		data, err = store.GetUePolicySet(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		existed, putErr = store.PutUePolicySet(ctx, "contract-missing", db.Document{
			"ueId":   "contract-missing",
			"marker": "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, false, existed)
		data, err = store.GetUePolicySet(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.NoError(t, store.MergePatchUePolicySet(ctx, "contract-seed", db.Document{"marker": "merged"}))
		data, err = store.GetUePolicySet(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "merged", data["marker"])
	})
	t.Run("InfluenceData", func(t *testing.T) {
		data, err := store.GetInfluenceData(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetInfluenceData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "InfluenceData", data["marker"])
		require.NotContains(t, data, "_id")
		existed, putErr := store.PutInfluenceData(ctx, "contract-seed", db.Document{
			"influenceId": "contract-seed",
			"marker":      "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, true, existed)
		data, err = store.GetInfluenceData(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		existed, putErr = store.PutInfluenceData(ctx, "contract-missing", db.Document{
			"influenceId": "contract-missing",
			"marker":      "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, false, existed)
		data, err = store.GetInfluenceData(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.NoError(t, store.DeleteInfluenceData(ctx, "contract-seed"))
		require.NoError(t, store.DeleteInfluenceData(ctx, "contract-seed"))
		_, err = store.GetInfluenceData(ctx, "contract-seed")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("Pfd", func(t *testing.T) {
		data, err := store.GetPfd(ctx, "contract-missing")
		require.ErrorIs(t, err, db.ErrNotFound)
		require.Nil(t, data)
		data, err = store.GetPfd(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "Pfd", data["marker"])
		require.NotContains(t, data, "_id")
		existed, putErr := store.PutPfd(ctx, "contract-seed", db.Document{
			"applicationId": "contract-seed",
			"marker":        "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, true, existed)
		data, err = store.GetPfd(ctx, "contract-seed")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		require.Equal(t, "keep", data["retained"])
		existed, putErr = store.PutPfd(ctx, "contract-missing", db.Document{
			"applicationId": "contract-missing",
			"marker":        "updated",
		})
		require.NoError(t, putErr)
		require.Equal(t, false, existed)
		data, err = store.GetPfd(ctx, "contract-missing")
		require.NoError(t, err)
		require.Equal(t, "updated", data["marker"])
		list, listErr := store.ListPfds(ctx)
		require.NoError(t, listErr)
		require.Len(t, list, 3)
		require.NoError(t, store.DeletePfd(ctx, "contract-seed"))
		require.NoError(t, store.DeletePfd(ctx, "contract-seed"))
		_, err = store.GetPfd(ctx, "contract-seed")
		require.ErrorIs(t, err, db.ErrNotFound)
	})

	t.Run("patch removal", func(t *testing.T) {
		require.NoError(t, store.PutAmf3gppRegistration(ctx, "remove-ue", db.Document{
			"ueId": "remove-ue", "retained": "keep",
		}))
		_, updated, err := store.PatchAmf3gppRegistration(ctx, "remove-ue",
			[]models.PatchItem{{Op: models.PatchOperation_REMOVE, Path: "/retained"}})
		require.NoError(t, err)
		require.NotContains(t, updated, "retained")
		stored, err := store.GetAmf3gppRegistration(ctx, "remove-ue")
		require.NoError(t, err)
		require.NotContains(t, stored, "retained")
		_, err = store.PutUePolicySet(ctx, "remove-ue", db.Document{"ueId": "remove-ue", "retained": "keep"})
		require.NoError(t, err)
		require.NoError(t, store.MergePatchUePolicySet(ctx, "remove-ue", db.Document{"retained": nil}))
		data, err := store.GetUePolicySet(ctx, "remove-ue")
		require.NoError(t, err)
		require.Equal(t, "keep", data["retained"])
	})

	t.Run("patch resource key", func(t *testing.T) {
		require.NoError(t, store.PutAmf3gppRegistration(ctx, "key-before", db.Document{"ueId": "key-before"}))
		original, updated, err := store.PatchAmf3gppRegistration(ctx, "key-before",
			[]models.PatchItem{{Op: models.PatchOperation_REPLACE, Path: "/ueId", Value: "key-after"}})
		require.Error(t, err)
		require.NotErrorIs(t, err, db.ErrNotFound)
		require.Equal(t, "key-before", original["ueId"])
		require.Nil(t, updated)
		data, err := store.GetAmf3gppRegistration(ctx, "key-before")
		require.NoError(t, err)
		require.Equal(t, original, data)
		_, err = store.GetAmf3gppRegistration(ctx, "key-after")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("missing merge does not upsert", func(t *testing.T) {
		err := store.MergePatchUePolicySet(ctx, "merge-absent", db.Document{"marker": "missing"})
		require.Error(t, err)
		require.NotErrorIs(t, err, db.ErrNotFound)
		_, err = store.GetUePolicySet(ctx, "merge-absent")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("nested patch compatibility", func(t *testing.T) {
		require.NoError(t, store.PutAmf3gppRegistration(ctx, "nested", db.Document{
			"ueId": "nested", "nested": db.Document{"keep": true, "remove": true},
		}))
		original, updated, err := store.PatchAmf3gppRegistration(ctx, "nested",
			[]models.PatchItem{{Op: models.PatchOperation_REMOVE, Path: "/nested/remove"}})
		require.NoError(t, err)
		require.Contains(t, original["nested"], "remove")
		require.NotContains(t, updated["nested"], "remove")
		require.Contains(t, updated["nested"], "keep")
	})

	t.Run("identity", func(t *testing.T) {
		for _, key := range []string{"contract-seed", "contract-gpsi"} {
			data, err := store.GetIdentityData(ctx, key)
			require.NoError(t, err)
			require.Equal(t, "contract-seed", data["ueId"])
		}
		_, err := store.GetIdentityData(ctx, "missing")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("SM data filters", func(t *testing.T) {
		q := db.SmDataQuery{Snssai: &models.Snssai{Sst: 1, Sd: "abcdef"}, Dnn: "internet.example"}
		data, err := store.ListSmData(ctx, "CONTRACT-SEED", "contract-seed", q)
		require.NoError(t, err)
		require.Len(t, data, 1)
		q.Snssai.Sst = 2
		data, err = store.ListSmData(ctx, "contract-seed", "contract-seed", q)
		require.NoError(t, err)
		require.Empty(t, data)
		q.Snssai = nil
		q.Dnn = "missing"
		data, err = store.ListSmData(ctx, "contract-seed", "contract-seed", q)
		require.NoError(t, err)
		require.Empty(t, data)
	})
	t.Run("SMF list collation", func(t *testing.T) {
		// The CRUD case left the newly inserted record with the missing key.
		data, err := store.ListSmfRegistrations(ctx, "CONTRACT-MISSING")
		require.NoError(t, err)
		require.Len(t, data, 1)
		data, err = store.ListSmfRegistrations(ctx, "absent")
		require.NoError(t, err)
		require.Empty(t, data)
	})
	t.Run("SM policy collation", func(t *testing.T) {
		_, err := store.GetUeSmPolicyDataIgnoreCase(ctx, "CONTRACT-SEED")
		require.NoError(t, err)
		_, err = store.GetUeSmPolicyData(ctx, "CONTRACT-SEED")
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = store.GetUeSmPolicyDataIgnoreCase(ctx, "missing")
		require.ErrorIs(t, err, db.ErrNotFound)
	})
	t.Run("usage monitoring", func(t *testing.T) {
		require.NoError(t, store.PutUsageMonData(ctx, "usage-ue", "usage-id", db.Document{
			"ueId": "usage-ue", "usageMonId": "usage-id", "limitId": "limit-id", "marker": "before",
		}))
		require.Error(t, store.MergePatchUsageMonData(ctx, "usage-ue", "limit-id", db.Document{"limitId": "other"}))
		require.NoError(t, store.MergePatchUsageMonData(ctx, "usage-ue", "limit-id", db.Document{"marker": "after"}))
		data, err := store.GetUsageMonDataByLimitId(ctx, "usage-ue", "limit-id")
		require.NoError(t, err)
		require.Equal(t, "after", data["marker"])
		list, err := store.ListUsageMonData(ctx, "usage-ue")
		require.NoError(t, err)
		require.Len(t, list, 1)
		_, err = store.GetUsageMonDataByLimitId(ctx, "usage-ue", "absent")
		require.ErrorIs(t, err, db.ErrNotFound)
		list, err = store.ListUsageMonData(ctx, "absent")
		require.NoError(t, err)
		require.Empty(t, list)
	})
	t.Run("operator-specific map replacement", func(t *testing.T) {
		require.NoError(t, store.PutUeOperatorSpecificData(ctx, "operator-ue", db.Document{
			"ueId": "operator-ue", "operatorSpecificDataContainerMap": db.Document{"field": "before", "removed": true},
		}))
		require.NoError(t, store.PutUeOperatorSpecificData(ctx, "operator-ue", db.Document{
			"operatorSpecificDataContainerMap": db.Document{"field": "after"},
		}))
		data, err := store.GetUeOperatorSpecificData(ctx, "operator-ue")
		require.NoError(t, err)
		require.Equal(t, map[string]interface{}{"field": "after"}, data["operatorSpecificDataContainerMap"])
	})
	t.Run("operator-specific map key does not affect document lookup", func(t *testing.T) {
		require.NoError(t, store.PutUeOperatorSpecificData(ctx, "operator-before", db.Document{
			"ueId": "operator-before", "operatorSpecificDataContainerMap": db.Document{"ueId": "operator-before"},
		}))
		require.NoError(t, store.PutUeOperatorSpecificData(ctx, "operator-before", db.Document{
			"operatorSpecificDataContainerMap": db.Document{"ueId": "operator-after"},
		}))
		data, err := store.GetUeOperatorSpecificData(ctx, "operator-before")
		require.NoError(t, err)
		require.Equal(t, "operator-before", data["ueId"])
		require.Equal(t, map[string]interface{}{"ueId": "operator-after"}, data["operatorSpecificDataContainerMap"])
		_, err = store.GetUeOperatorSpecificData(ctx, "operator-after")
		require.ErrorIs(t, err, db.ErrNotFound)
	})

	t.Run("influence queries", func(t *testing.T) {
		_, err := store.PutInfluenceData(ctx, "query-id", db.Document{
			"influenceId": "query-id", "dnn": "internet", "supi": "query-supi",
			"snssai": db.Document{"sst": 1, "sd": "ABCDEF"}, "interGroupId": "AnyUE",
		})
		require.NoError(t, err)
		for _, q := range []db.InfluenceDataQuery{
			{InfluenceIds: []string{"query-id"}},
			{Dnns: []string{"internet"}, Supis: []string{"other-supi"}},
			{InternalGroupIds: []string{"other-group"}, Supis: []string{"other-supi"}},
			{Snssais: []models.Snssai{{Sst: 1, Sd: "ABCDEF"}}},
		} {
			data, err := store.ListInfluenceData(ctx, q)
			require.NoError(t, err)
			require.Len(t, data, 1)
			require.Equal(t, "query-id", data[0]["influenceId"])
		}
		for _, q := range []db.InfluenceDataQuery{
			{}, {Dnns: []string{"missing"}}, {InfluenceIds: []string{"query-id"}, Dnns: []string{"missing"}},
		} {
			data, err := store.ListInfluenceData(ctx, q)
			require.NoError(t, err)
			require.Empty(t, data)
		}
	})
	t.Run("influence group precedence and empty S-NSSAI", func(t *testing.T) {
		_, err := store.PutInfluenceData(ctx, "group-query", db.Document{
			"influenceId": "group-query", "interGroupId": "group-a", "supi": "supi-a", "dnn": "internet",
		})
		require.NoError(t, err)
		data, err := store.ListInfluenceData(ctx, db.InfluenceDataQuery{
			InfluenceIds: []string{"group-query"}, InternalGroupIds: []string{"group-b"}, Supis: []string{"supi-a"},
		})
		require.NoError(t, err)
		require.Empty(t, data)
		data, err = store.ListInfluenceData(ctx, db.InfluenceDataQuery{
			InfluenceIds: []string{"group-query"}, InternalGroupIds: []string{"group-a"}, Supis: []string{"supi-b"},
		})
		require.NoError(t, err)
		require.Len(t, data, 1)
		data, err = store.ListInfluenceData(ctx, db.InfluenceDataQuery{
			InfluenceIds: []string{"group-query"}, Dnns: []string{"INTERNET"},
		})
		require.NoError(t, err)
		require.Empty(t, data)
		_, err = store.ListInfluenceData(ctx, db.InfluenceDataQuery{Snssais: []models.Snssai{}})
		require.Error(t, err)
	})
}
