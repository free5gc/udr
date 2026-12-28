package sbi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"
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
			ueId, encodedUeId := "imsi-208930000001440", "imsi-208930000001440"
			if scheme == models.UriScheme_HTTPS {
				ueId, encodedUeId = "imsi-208930000001441", "imsi-%3208930000001441"
			}
			for _, tc := range []struct {
				name, resource, collection, field string
				before, after                     interface{}
			}{
				{
					"AMF 3GPP", "context-data/amf-3gpp-access", "subscriptionData.contextData.amf3gppAccess",
					"amfInstanceId", "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002",
				},
				{
					"AMF non-3GPP", "context-data/amf-non-3gpp-access", "subscriptionData.contextData.amfNon3gppAccess",
					"amfInstanceId", "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002",
				},
				{
					"authentication", "authentication-data/authentication-subscription",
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
					if strings.HasPrefix(tc.resource, "context-data/") {
						for _, document := range []map[string]interface{}{before, after} {
							document["deregCallbackUri"] = "http://amf.example/deregister"
							document["guami"] = map[string]interface{}{
								"plmnId": map[string]interface{}{"mcc": "208", "mnc": "93"}, "amfId": "000001",
							}
							document["ratType"] = "NR"
						}
						if tc.name == "AMF non-3GPP" {
							before["ratType"], after["ratType"] = "WLAN", "WLAN"
						}
					}
					if tc.name == "authentication" {
						before["authenticationMethod"], after["authenticationMethod"] = "5G_AKA", "5G_AKA"
						before["vectorGenerationInHss"], after["vectorGenerationInHss"] = true, true
					}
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
					path := factory.UdrDrResUriPrefix + "/subscription-data/" + encodedUeId + "/" + tc.resource
					subscription := models.Udr_DR_SubscriptionDataSubscriptions{
						UeId: ueId, CallbackReference: callback.URL, MonitoredResourceUris: []string{path},
					}
					if scheme == models.UriScheme_HTTPS {
						subscription.OriginalCallbackReference = "http://nf.example/data-change"
					}
					body, err := json.Marshal(subscription)
					require.NoError(t, err)
					subscribe := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
						factory.UdrDrResUriPrefix+"/subscription-data/subs-to-notify", bytes.NewReader(body))
					subscribe.Header.Set("Content-Type", "application/json")
					subRsp := httptest.NewRecorder()
					server.ServeHTTP(subRsp, subscribe)
					require.Equal(t, http.StatusCreated, subRsp.Code, subRsp.Body.String())
					location := subRsp.Header().Get("Location")
					subscriptionId := location[strings.LastIndex(location, "/")+1:]
					t.Cleanup(func() { udrSelf.DeleteSubscriptionDataSubscription(subscriptionId) })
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
						if subscription.OriginalCallbackReference == "" {
							require.Empty(t, notification.OriginalCallbackReference)
						} else {
							require.Equal(t, []string{subscription.OriginalCallbackReference}, notification.OriginalCallbackReference)
						}
						require.Len(t, notification.NotifyItems, 1)
						item := notification.NotifyItems[0]
						require.Equal(t, fmt.Sprintf("%s://127.0.0.10:8000%s", scheme, path), item.ResourceId)
						require.Len(t, item.Changes, 1)
						require.Equal(t, models.ChangeType_REPLACE, item.Changes[0].Op)
						require.Equal(t, "/"+tc.field, item.Changes[0].Path)
						require.Equal(t, tc.before, item.Changes[0].OrigValue)
						require.Equal(t, tc.after, item.Changes[0].NewValue)
					case <-time.After(5 * time.Second):
						t.Fatal("no data change notification received")
					}

					// RFC 6902 section 5: a failed test rolls back the preceding modification.
					failedPatch, err := json.Marshal([]models.PatchItem{
						{Op: models.PatchOperation_REPLACE, Path: "/" + tc.field, Value: tc.before},
						{Op: models.PatchOperation_TEST, Path: "/" + tc.field, Value: tc.after},
					})
					require.NoError(t, err)
					req = httptest.NewRequestWithContext(context.Background(), http.MethodPatch, path,
						bytes.NewReader(failedPatch))
					req.Header.Set("Content-Type", "application/json-patch+json")
					rsp = httptest.NewRecorder()
					server.ServeHTTP(rsp, req)
					require.Equal(t, http.StatusUnprocessableEntity, rsp.Code)
					require.Equal(t, "application/problem+json", rsp.Header().Get("Content-Type"))
					var problem models.ProblemDetails
					require.NoError(t, json.Unmarshal(rsp.Body.Bytes(), &problem))
					require.Equal(t, "UNPROCESSABLE_REQUEST", problem.Cause)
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

	// RFC 6902 4.1-4.6 and TS 29.571 5.2.4.8-9: applying the
	// received changes must reproduce the actual, fully persisted document.
	t.Run("operations and failures", func(t *testing.T) {
		udrSelf.UriScheme = models.UriScheme_HTTP
		const ueId = "imsi-208930000001449"
		const collection = "subscriptionData.operatorSpecificData"
		const path = "/nudr-dr/v2/subscription-data/" + ueId + "/operator-specific-data"
		const original = `{
			"a/b~c":{"dataType":"array","value":[1,2]},
			"copySource":{"dataType":"string","value":"copy"},
			"moveSource":{"dataType":"string","value":"move"},
			"removed":{"dataType":"string","value":"remove"},
			"flag":{"dataType":"boolean","value":true},
			"nothing":{"dataType":"string","value":"was-set"},
			"zero":{"dataType":"number","value":1}
		}`
		const expected = `{
			"a/b~c":{"dataType":"array","value":[3,2]},
			"copySource":{"dataType":"string","value":"copy"},
			"copy":{"dataType":"string","value":"copy"},
			"moved":{"dataType":"string","value":"move"},
			"flag":{"dataType":"boolean","value":false},
			"nothing":{"dataType":"null","value":null},
			"zero":{"dataType":"number","value":0}
		}`
		server := setupHttpServer(t)
		var document map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(original), &document))
		document["ueId"] = ueId
		filter := bson.M{"ueId": ueId}
		_, err := mongoapi.RestfulAPIPutOne(collection, filter, document)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, mongoapi.RestfulAPIDeleteOne(collection, filter)) })
		notifications := make(chan []byte, 8)
		callback := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, readErr := io.ReadAll(r.Body)
			if readErr != nil {
				t.Errorf("read callback: %v", readErr)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			notifications <- body
		}))
		callback.Config.Protocols = new(http.Protocols)
		callback.Config.Protocols.SetUnencryptedHTTP2(true)
		callback.Start()
		t.Cleanup(callback.Close)
		subscription := models.Udr_DR_SubscriptionDataSubscriptions{
			UeId: ueId, CallbackReference: callback.URL, MonitoredResourceUris: []string{path},
			OriginalCallbackReference: "http://nf.example/data-change",
		}
		body, err := json.Marshal(subscription)
		require.NoError(t, err)
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
			factory.UdrDrResUriPrefix+"/subscription-data/subs-to-notify", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rsp := httptest.NewRecorder()
		server.ServeHTTP(rsp, req)
		require.Equal(t, http.StatusCreated, rsp.Code, rsp.Body.String())
		location := rsp.Header().Get("Location")
		id := location[strings.LastIndex(location, "/")+1:]
		t.Cleanup(func() { udrSelf.DeleteSubscriptionDataSubscription(id) })
		patch := func(body string) *httptest.ResponseRecorder {
			t.Helper()
			request := httptest.NewRequestWithContext(context.Background(), http.MethodPatch, path, strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json-patch+json")
			response := httptest.NewRecorder()
			server.ServeHTTP(response, request)
			return response
		}
		rsp = patch(`[
			{"op":"replace","path":"/a~1b~0c/value/0","value":3},
			{"op":"copy","from":"/copySource","path":"/copy"},
			{"op":"move","from":"/moveSource","path":"/moved"},
			{"op":"remove","path":"/removed"},
			{"op":"replace","path":"/flag/value","value":false},
			{"op":"replace","path":"/nothing/dataType","value":"null"},
			{"op":"replace","path":"/nothing/value","value":null},
			{"op":"replace","path":"/zero/value","value":0},
			{"op":"test","path":"/flag/value","value":false}
		]`)
		require.Equal(t, http.StatusNoContent, rsp.Code, rsp.Body.String())
		stored, err := mongoapi.RestfulAPIGetOne(collection, filter)
		require.NoError(t, err)
		delete(stored, "ueId")
		storedJSON, err := json.Marshal(stored)
		require.NoError(t, err)
		require.JSONEq(t, expected, string(storedJSON))
		select {
		case body := <-notifications:
			var notification models.Udr_DR_DataChangeNotify
			require.NoError(t, json.Unmarshal(body, &notification))
			require.Len(t, notification.NotifyItems, 1)
			item := notification.NotifyItems[0]
			require.Equal(t, udrSelf.GetIPv4GroupUri(udr_context.NUDR_DR)+
				"/subscription-data/"+ueId+"/operator-specific-data", item.ResourceId)
			var operations []map[string]interface{}
			for _, change := range item.Changes {
				require.Contains(t, []models.ChangeType{
					models.ChangeType_ADD, models.ChangeType_REMOVE, models.ChangeType_REPLACE,
				}, change.Op)
				require.False(t, strings.HasPrefix(change.Path, "/a~1b~0c/value/"), "arrays require complete replacement")
				operation := map[string]interface{}{"op": strings.ToLower(string(change.Op)), "path": change.Path}
				if change.Op != models.ChangeType_REMOVE {
					operation["value"] = change.NewValue
				}
				operations = append(operations, operation)
			}
			encoded, encodeErr := json.Marshal(operations)
			require.NoError(t, encodeErr)
			receivedPatch, decodeErr := jsonpatch.DecodePatch(encoded)
			require.NoError(t, decodeErr)
			reconstructed, applyErr := receivedPatch.Apply([]byte(original))
			require.NoError(t, applyErr)
			require.JSONEq(t, expected, string(reconstructed))
		case <-time.After(5 * time.Second):
			t.Fatal("no notification for the multi-operation PATCH")
		}

		// A successful test changes no resource representation (RFC 6902 4.6).
		rsp = patch(`[{"op":"test","path":"/flag/value","value":false}]`)
		require.Equal(t, http.StatusNoContent, rsp.Code, rsp.Body.String())
		rsp = patch(`[{"op":"test","path":"","value":` + expected + `},
			{"op":"test","path":"/nothing/value","value":null}]`)
		require.Equal(t, http.StatusNoContent, rsp.Code, rsp.Body.String())
		rsp = patch(`[
			{"op":"remove","path":"/nothing"},
			{"op":"test","path":"/nothing","value":null}
		]`)
		require.Equal(t, http.StatusUnprocessableEntity, rsp.Code, rsp.Body.String())
		require.Contains(t, rsp.Body.String(), `"cause":"UNPROCESSABLE_REQUEST"`)
		for _, invalid := range []string{
			`[{"op":"test","path":"/nothing/value"}]`, "[", `[]`, `[{"op":"invalid","path":"/flag"}]`,
		} {
			rsp = patch(invalid)
			require.Equal(t, http.StatusBadRequest, rsp.Code, rsp.Body.String())
			require.Equal(t, "application/problem+json", rsp.Header().Get("Content-Type"))
			require.Contains(t, rsp.Body.String(), `"cause":"INVALID_MSG_FORMAT"`)
		}

		// A MongoDB write rejection is a dependency failure, not a forbidden PATCH.
		db := mongoapi.Client.Database("test5gc")
		err = db.RunCommand(context.Background(), bson.D{
			{Key: "collMod", Value: collection}, {Key: "validator", Value: bson.M{"flag.value": false}},
		}).Err()
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, db.RunCommand(context.Background(), bson.D{
				{Key: "collMod", Value: collection}, {Key: "validator", Value: bson.M{}},
			}).Err())
		})
		rsp = patch(`[{"op":"replace","path":"/flag/value","value":true}]`)
		require.Equal(t, http.StatusInternalServerError, rsp.Code, rsp.Body.String())
		require.Equal(t, "application/problem+json", rsp.Header().Get("Content-Type"))
		require.Contains(t, rsp.Body.String(), `"cause":"SYSTEM_FAILURE"`)
		stored, err = mongoapi.RestfulAPIGetOne(collection, filter)
		require.NoError(t, err)
		delete(stored, "ueId")
		storedJSON, err = json.Marshal(stored)
		require.NoError(t, err)
		require.JSONEq(t, expected, string(storedJSON))

		require.NoError(t, mongoapi.RestfulAPIDeleteOne(collection, filter))
		rsp = patch(`[{"op":"add","path":"/flag","value":{"dataType":"boolean","value":true}}]`)
		require.Equal(t, http.StatusNotFound, rsp.Code, rsp.Body.String())
		require.Equal(t, "application/problem+json", rsp.Header().Get("Content-Type"))
		require.Contains(t, rsp.Body.String(), `"cause":"DATA_NOT_FOUND"`)
		stored, err = mongoapi.RestfulAPIGetOne(collection, filter)
		require.NoError(t, err)
		require.Nil(t, stored)
		select {
		case body := <-notifications:
			t.Fatalf("unexpected notification for a no-op or failed PATCH: %s", body)
		case <-time.After(100 * time.Millisecond):
		}
	})
}
