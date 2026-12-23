package sbi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi/models"
	udr_context "github.com/free5gc/udr/internal/context"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/mongoapi"
)

// A request that matches the '/application-data/influenceData/:influenceId/:subscriptionId'
// pattern with an influenceId other than "subs-to-notify" names no resource of the Nudr_DR API.
// TS 29.500 Table 5.2.7.2-1 requires a 404 ProblemDetails with cause
// RESOURCE_URI_STRUCTURE_NOT_FOUND and TS 29.501 clause 4.8.2 requires the
// "application/problem+json" Content-Type, instead of gin's text/plain "404 page not found".
// The handlers return before touching the processor, so no database is needed.
func TestUDR_InfluenceDataUnmatchedSubResource_ResourceUriStructureNotFound(t *testing.T) {
	reqUri := factory.UdrDrResUriPrefix + "/application-data/influenceData/influenceId0001/no-such-resource"

	for _, method := range []string{http.MethodDelete, http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			server := setupHttpServer(t)
			req, err := http.NewRequestWithContext(context.Background(), method, reqUri, nil)
			require.Nil(t, err)
			rsp := httptest.NewRecorder()
			server.ServeHTTP(rsp, req)

			require.Equal(t, http.StatusNotFound, rsp.Code)
			require.Equal(t, "application/problem+json", rsp.Header().Get("Content-Type"))
			require.NotContains(t, rsp.Body.String(), "404 page not found")

			problemDetail := models.ProblemDetails{}
			require.Nil(t, json.Unmarshal(rsp.Body.Bytes(), &problemDetail))
			require.Equal(t, int32(http.StatusNotFound), problemDetail.Status)
			require.Equal(t, "RESOURCE_URI_STRUCTURE_NOT_FOUND", problemDetail.Cause)
			require.Contains(t, problemDetail.Detail, reqUri)
		})
	}
}

// Exercise the PATCH routes through MongoDB and capture the actual callback JSON.
// TS 29.571 clause 5.2.4.9 requires the URI of the changed resource in resourceId.
func TestUDR_PatchNotificationResourceURI(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping testing in short mode")
	}
	setupMongoDB(t)
	udrSelf := udr_context.GetSelf()
	originalScheme, originalAddress, originalPort := udrSelf.UriScheme, udrSelf.RegisterIPv4, udrSelf.SBIPort
	originalSubscriptions := udrSelf.SubscriptionDataSubscriptions
	originalGenerator := udrSelf.SubscriptionDataSubscriptionIDGenerator
	t.Cleanup(func() {
		udrSelf.UriScheme, udrSelf.RegisterIPv4, udrSelf.SBIPort = originalScheme, originalAddress, originalPort
		udrSelf.SubscriptionDataSubscriptions = originalSubscriptions
		udrSelf.SubscriptionDataSubscriptionIDGenerator = originalGenerator
	})
	udrSelf.SubscriptionDataSubscriptions = make(map[string]*udr_context.SubscriptionDataSubscriptionRecord)
	udrSelf.RegisterIPv4, udrSelf.SBIPort = "127.0.0.10", 8000

	for _, scheme := range []models.UriScheme{models.UriScheme_HTTP, models.UriScheme_HTTPS} {
		t.Run(string(scheme), func(t *testing.T) {
			udrSelf.UriScheme = scheme
			ueId, encodedUeId, plmnId := "imsi-208930000001440", "imsi-208930000001440", "20893"
			if scheme == models.UriScheme_HTTPS {
				ueId, encodedUeId, plmnId = "imsi-208930000001441", "imsi-%3208930000001441", "00101"
			}
			for _, tc := range []struct {
				name, resource, collection, field string
				before, after                     interface{}
			}{
				{
					"AMF 3GPP", plmnId + "/amf-3gpp-access", "subscriptionData.contextData.amf3gppAccess",
					"amfInstanceId", "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002",
				},
				{
					"AMF non-3GPP", plmnId + "/amf-non-3gpp-access", "subscriptionData.contextData.amfNon3gppAccess",
					"amfInstanceId", "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002",
				},
				{
					"authentication", plmnId + "/authentication-subscription",
					"subscriptionData.authenticationData.authenticationSubscription", "authenticationManagementField", "8000", "8001",
				},
				{
					"operator-specific", "operator-specific-data", "subscriptionData.operatorSpecificData", "vendorData",
					map[string]interface{}{"dataType": "string", "value": "before"},
					map[string]interface{}{"dataType": "string", "value": "after"},
				},
				{"provisioned parameters", "pp-data", "subscriptionData.ppData", "supportedFeatures", "1", "2"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					server := setupHttpServer(t)
					filter := bson.M{"ueId": ueId}
					before := map[string]interface{}{"ueId": ueId, tc.field: tc.before}
					after := map[string]interface{}{"ueId": ueId, tc.field: tc.after}
					_, err := mongoapi.RestfulAPIPutOne(tc.collection, filter, before)
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, mongoapi.RestfulAPIDeleteOne(tc.collection, filter)) })

					notifications := make(chan models.Udr_DR_DataChangeNotify, 2)
					callback := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						var notification models.Udr_DR_DataChangeNotify
						if decodeErr := json.NewDecoder(r.Body).Decode(&notification); decodeErr != nil {
							t.Errorf("decode callback: %v", decodeErr)
							w.WriteHeader(http.StatusBadRequest)
							return
						}
						w.WriteHeader(http.StatusNoContent)
						notifications <- notification
					}))
					callback.Config.Protocols = new(http.Protocols)
					callback.Config.Protocols.SetUnencryptedHTTP2(true)
					callback.Start()
					t.Cleanup(callback.Close)
					subscriptionId := udrSelf.CreateSubscriptionDataSubscription(
						&models.Udr_DR_SubscriptionDataSubscriptions{
							UeId: ueId, CallbackReference: callback.URL,
						}, udr_context.SubscriptionCallbackTarget{})
					t.Cleanup(func() { udrSelf.DeleteSubscriptionDataSubscription(subscriptionId) })

					path := factory.UdrDrResUriPrefix + "/subscription-data/" + encodedUeId + "/" + tc.resource
					patch, err := json.Marshal([]models.PatchItem{{
						Op: models.PatchOperation_REPLACE, Path: "/" + tc.field, Value: tc.after,
					}})
					require.NoError(t, err)
					req := httptest.NewRequestWithContext(context.Background(), http.MethodPatch,
						path+"?supported-features=1", bytes.NewReader(patch))
					req.Host = "request-host.example"
					req.Header.Set("Content-Type", "application/json-patch+json")
					rsp := httptest.NewRecorder()
					server.ServeHTTP(rsp, req)
					require.Equal(t, http.StatusNoContent, rsp.Code, rsp.Body.String())
					stored, err := mongoapi.RestfulAPIGetOne(tc.collection, filter)
					require.NoError(t, err)
					require.Equal(t, after, stored)

					select {
					case notification := <-notifications:
						require.Equal(t, ueId, notification.UeId)
						require.Len(t, notification.NotifyItems, 1)
						item := notification.NotifyItems[0]
						require.Equal(t, fmt.Sprintf("%s://127.0.0.10:8000%s", scheme, path), item.ResourceId)
						require.Len(t, item.Changes, 1)
						require.Equal(t, "/"+tc.field, item.Changes[0].Path)
						require.Equal(t, before, item.Changes[0].OrigValue)
						require.Equal(t, after, item.Changes[0].NewValue)
					case <-time.After(5 * time.Second):
						t.Fatal("no data change notification received")
					}

					// A failed PATCH must leave the document intact and send no notification.
					req = httptest.NewRequestWithContext(context.Background(), http.MethodPatch, path,
						strings.NewReader(`[{"op":"replace","path":"/missing","value":"unused"}]`))
					req.Header.Set("Content-Type", "application/json-patch+json")
					rsp = httptest.NewRecorder()
					server.ServeHTTP(rsp, req)
					require.GreaterOrEqual(t, rsp.Code, http.StatusBadRequest)
					stored, err = mongoapi.RestfulAPIGetOne(tc.collection, filter)
					require.NoError(t, err)
					require.Equal(t, after, stored)
					select {
					case notification := <-notifications:
						t.Fatalf("unexpected notification after failed PATCH: %+v", notification)
					case <-time.After(100 * time.Millisecond):
					}
				})
			}
		})
	}
}
