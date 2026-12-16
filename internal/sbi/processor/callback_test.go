package processor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"
	udr_context "github.com/free5gc/udr/internal/context"
)

func TestSendPolicyDataChangeNotificationScope(t *testing.T) {
	const resourceUri = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/ue-policy-set"
	original := models.Udr_DR_UePolicySet{SubscCats: []string{"old"}, Pei: "imei-private"}
	modified := models.Udr_DR_UePolicySet{SubscCats: []string{"new"}, Pei: "imei-private"}
	notification := models.Udr_DR_PolicyDataChangeNotification{UeId: "imsi-001", UePolicySet: &modified}

	var mu sync.Mutex
	received := make(map[string][]models.Udr_DR_PolicyDataChangeNotification)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []models.Udr_DR_PolicyDataChangeNotification
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode callback: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		assert.Equal(t, http.MethodPost, r.Method)
		mu.Lock()
		received[r.URL.Path] = append(received[r.URL.Path], body...)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	defer server.Close()

	subscriptions := map[string]models.Udr_DR_PolicyDataSubscription{
		"full": {MonitoredResourceUris: []string{resourceUri}},
		"partial": {
			MonitoredResourceUris: []string{resourceUri},
			SupportedFeatures:     "200",
			MonResItems:           []models.Udr_DR_ResourceItem{{MonResourceUri: resourceUri, Items: []string{"/subscCats"}}},
		},
		"unnegotiated-partial": {
			MonitoredResourceUris: []string{resourceUri},
			SupportedFeatures:     "0",
			MonResItems:           []models.Udr_DR_ResourceItem{{MonResourceUri: resourceUri, Items: []string{"/subscCats"}}},
		},
		"unchanged-fragment": {
			MonitoredResourceUris: []string{resourceUri},
			SupportedFeatures:     "200",
			MonResItems:           []models.Udr_DR_ResourceItem{{MonResourceUri: resourceUri, Items: []string{"/pei"}}},
		},
		"other-ue": {
			MonitoredResourceUris: []string{"http://udr.example/nudr-dr/v2/policy-data/ues/imsi-002/ue-policy-set"},
		},
		"other-resource": {
			MonitoredResourceUris: []string{"http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data"},
		},
		"empty-scope": {},
	}
	self := udr_context.GetSelf()
	originalSubscriptions := self.PolicyDataSubscriptions
	originalSubscriptionID := self.PolicyDataSubscriptionIDGenerator
	self.PolicyDataSubscriptions = make(map[string]*udr_context.PolicyDataSubscriptionRecord)
	self.PolicyDataSubscriptionIDGenerator = 1
	t.Cleanup(func() {
		self.PolicyDataSubscriptions = originalSubscriptions
		self.PolicyDataSubscriptionIDGenerator = originalSubscriptionID
	})
	for name, subscription := range subscriptions {
		subscription.NotificationUri = server.URL + "/" + name
		subscription.NotifId = name
		id := self.CreatePolicyDataSubscription(&subscription, udr_context.SubscriptionCallbackTarget{})
		t.Cleanup(func() { self.DeletePolicyDataSubscription(id) })
	}

	SendPolicyDataChangeNotification(notification, resourceUri, original, modified)
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, received, 2)
	require.Len(t, received["/full"], 1)
	assert.Equal(t, &modified, received["/full"][0].UePolicySet)
	assert.Equal(t, "imsi-001", received["/full"][0].UeId)
	assert.Equal(t, "full", received["/full"][0].NotifId)
	require.Len(t, received["/partial"], 1)
	partial := received["/partial"][0]
	assert.Nil(t, partial.UePolicySet)
	assert.Empty(t, partial.UeId)
	assert.Equal(t, "partial", partial.NotifId)
	require.Len(t, partial.ReportedFragments, 1)
	assert.Equal(t, resourceUri, partial.ReportedFragments[0].ResourceId)
	require.Len(t, partial.ReportedFragments[0].NotifItems, 1)
	assert.Equal(t, "/subscCats", partial.ReportedFragments[0].NotifItems[0].Item)
	assert.Equal(t, []interface{}{"new"}, partial.ReportedFragments[0].NotifItems[0].Value)
	assert.Empty(t, notification.NotifId)
	assert.Empty(t, notification.ReportedFragments)
}

func TestPolicyResourceMatches(t *testing.T) {
	const resource = "https://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data/limit-1"
	for _, tc := range []struct {
		name, uri string
		match     bool
	}{
		{"exact", resource, true},
		{"relative-path", "/nudr-dr/v2/policy-data/ues/imsi-001/sm-data/limit-1", true},
		{"collection", "https://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", true},
		{"trailing-slash", resource + "/", true},
		{"encoded-identifier", "https://udr.example/nudr-dr/v2/policy-data/ues/imsi-%3001/sm-data/limit-1", true},
		{"other-ue", "https://udr.example/nudr-dr/v2/policy-data/ues/imsi-002/sm-data/limit-1", false},
		{"identifier-prefix", "https://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data/limit", false},
		{"other-host", "https://another.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", false},
		{"other-scheme", "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", false},
		{"query", resource + "?ueId=imsi-002", false},
		{"fragment", resource + "#subscCats", false},
		{"empty", "", false},
		{"root", "/", false},
		{"malformed", "%zz", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.match, policyResourceMatches(tc.uri, resource, true))
		})
	}
	assert.False(t, policyResourceMatches("/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", resource, false))
	assert.False(t, policyResourceMatches("/nudr-dr/v2/policy-data/ues/imsi-001/sm-data",
		"https://udr.example/nudr-dr/v2/policy-data/ues/imsi-001%2Fsm-data", true))
}

func TestFilterPolicyDataNotificationFragments(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/ue-policy-set"
	for _, tc := range []struct {
		name, item, before, after string
		notify, invalid           bool
	}{
		{"changed", "/subscCats", `{"subscCats":["a"]}`, `{"subscCats":["b"]}`, true, false},
		{"unchanged", "/subscCats", `{"subscCats":["a"],"pei":"x"}`, `{"subscCats":["a"],"pei":"y"}`, false, false},
		{"removed", "/pei", `{"pei":"x"}`, `{}`, true, false},
		{"missing", "/pei", `{"subscCats":["a"]}`, `{"subscCats":["b"]}`, false, false},
		{"escaped-map-key", "/a~1b~0c", `{"a/b~c":1}`, `{"a/b~c":2}`, true, false},
		{"array-element", "/subscCats/1", `{"subscCats":["a","b"]}`, `{"subscCats":["a","c"]}`, true, false},
		{"invalid-pointer", "/bad~2key", `{}`, `{"pei":"x"}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before, after interface{}
			require.NoError(t, json.Unmarshal([]byte(tc.before), &before))
			require.NoError(t, json.Unmarshal([]byte(tc.after), &after))
			subscription := models.Udr_DR_PolicyDataSubscription{
				MonitoredResourceUris: []string{resource},
				SupportedFeatures:     "200",
				MonResItems: []models.Udr_DR_ResourceItem{{
					MonResourceUri: "/nudr-dr/v2/policy-data/ues/imsi-001/ue-policy-set", Items: []string{tc.item},
				}},
				NotifId: "fragment",
			}
			got, notify, err := filterPolicyDataNotification(&subscription,
				models.Udr_DR_PolicyDataChangeNotification{}, resource, before, after)
			assert.Equal(t, tc.notify, notify)
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if notify {
				require.Len(t, got.ReportedFragments, 1)
				require.Len(t, got.ReportedFragments[0].NotifItems, 1)
				assert.Equal(t, tc.item, got.ReportedFragments[0].NotifItems[0].Item)
				if tc.name == "removed" {
					body, marshalErr := json.Marshal(got)
					require.NoError(t, marshalErr)
					assert.Contains(t, string(body), `"value":null`)
				}
			}
		})
	}
}

func TestFilterPolicyDataNotificationExclusions(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/operator-specific-data"
	for _, tc := range []struct {
		name, before, after string
		notify              bool
	}{
		{
			"excluded-only", `{"private":{"value":1},"public":{"value":1}}`,
			`{"private":{"value":2},"public":{"value":1}}`, false,
		},
		{
			"other-change", `{"private":{"value":1},"public":{"value":1}}`,
			`{"private":{"value":2},"public":{"value":2}}`, true,
		},
		{"excluded-removal", `{"private":{"value":1}}`, `{}`, false},
		{"other-removal", `{"public":{"value":1}}`, `{}`, true},
		{"null-added", `{}`, `{"public":null}`, true},
		{"empty-object-added", `{}`, `{"public":{}}`, true},
		{"unchanged", `{"public":{"value":1}}`, `{"public":{"value":1}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before, after interface{}
			require.NoError(t, json.Unmarshal([]byte(tc.before), &before))
			require.NoError(t, json.Unmarshal([]byte(tc.after), &after))
			notification := models.Udr_DR_PolicyDataChangeNotification{
				UeId: "imsi-001",
				OpSpecDataMap: map[string]models.Udr_DR_OperatorSpecificDataContainer{
					"private": {Value: 2}, "public": {Value: 2},
				},
			}
			subscription := models.Udr_DR_PolicyDataSubscription{
				MonitoredResourceUris: []string{resource},
				SupportedFeatures:     "21000",
				ExcludedResItems:      []models.Udr_DR_ResourceItem{{MonResourceUri: resource, Items: []string{"/private"}}},
			}
			got, notify, err := filterPolicyDataNotification(&subscription, notification, resource, before, after)
			require.NoError(t, err)
			assert.Equal(t, tc.notify, notify)
			if notify {
				assert.Equal(t, notification.OpSpecDataMap, got.OpSpecDataMap)
				assert.Empty(t, got.ReportedFragments)
			}
		})
	}
}

func TestFilterPolicyDataNotificationArrayExclusions(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/operator-specific-data"
	for _, tc := range []struct {
		name, before, after, excluded string
		notify                        bool
	}{
		{"excluded-tail-removed", `[1,2]`, `[1]`, "/public/value/1", false},
		{"excluded-tail-added", `[1]`, `[1,2]`, "/public/value/1", false},
		{"excluded-null-removed", `[1,null]`, `[1]`, "/public/value/1", false},
		{"excluded-null-added", `[1]`, `[1,null]`, "/public/value/1", false},
		{"other-tail-removed", `[1,2]`, `[1]`, "/public/value/0", true},
		{"other-tail-added", `[1]`, `[1,2]`, "/public/value/0", true},
		{"other-null-removed", `[1,null]`, `[1]`, "/public/value/0", true},
		{"other-null-added", `[1]`, `[1,null]`, "/public/value/0", true},
		{"sibling-changed", `[1,2]`, `[3]`, "/public/value/1", true},
		{"shifted-indices", `[1,2,3]`, `[1,3]`, "/public/value/1", true},
		{"excluded-object-field-removed", `[1,{"private":2}]`, `[1]`, "/public/value/1/private", false},
		{"other-object-field-removed", `[1,{"private":2,"public":3}]`, `[1]`, "/public/value/1/private", true},
		{"empty-object-removed", `[1,{}]`, `[1]`, "/public/value/1/private", true},
		{"empty-array-removed", `[1,[]]`, `[1]`, "/public/value/0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var original, modified []interface{}
			require.NoError(t, json.Unmarshal([]byte(tc.before), &original))
			require.NoError(t, json.Unmarshal([]byte(tc.after), &modified))
			before := map[string]models.Udr_DR_OperatorSpecificDataContainer{"public": {Value: original}}
			after := map[string]models.Udr_DR_OperatorSpecificDataContainer{"public": {Value: modified}}
			beforeJSON, err := policyDataJSON(before)
			require.NoError(t, err)
			afterJSON, err := policyDataJSON(after)
			require.NoError(t, err)
			subscription := models.Udr_DR_PolicyDataSubscription{
				MonitoredResourceUris: []string{resource},
				SupportedFeatures:     "21000",
				ExcludedResItems:      []models.Udr_DR_ResourceItem{{MonResourceUri: resource, Items: []string{tc.excluded}}},
			}
			notification := models.Udr_DR_PolicyDataChangeNotification{UeId: "imsi-001", OpSpecDataMap: after}
			got, notify, err := filterPolicyDataNotification(&subscription, notification, resource, beforeJSON, afterJSON)
			require.NoError(t, err)
			assert.Equal(t, tc.notify, notify)
			if notify {
				assert.Equal(t, after, got.OpSpecDataMap)
			}
		})
	}
}

func TestFilterPolicyDataNotificationBdt(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/bdt-data/bdt-1"
	notification := models.Udr_DR_PolicyDataChangeNotification{BdtRefId: "bdt-1", BdtData: &models.Udr_DR_BdtData{}}
	for _, tc := range []struct {
		uri    string
		notify bool
	}{
		{resource, true},
		{"http://udr.example/nudr-dr/v2/policy-data/bdt-data/bdt-2", false},
		{"http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", false},
	} {
		subscription := models.Udr_DR_PolicyDataSubscription{MonitoredResourceUris: []string{tc.uri}}
		got, notify, err := filterPolicyDataNotification(&subscription, notification, resource, nil, map[string]interface{}{})
		require.NoError(t, err)
		assert.Equal(t, tc.notify, notify)
		if notify {
			assert.Equal(t, "bdt-1", got.BdtRefId)
			assert.Empty(t, got.UeId)
		}
	}
}

func TestFilterPolicyDataNotificationInvalidFragmentScope(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data"
	for _, item := range []models.Udr_DR_ResourceItem{
		{MonResourceUri: "%zz", Items: []string{"/umData"}},
		{MonResourceUri: resource},
		{MonResourceUri: "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-002/sm-data", Items: []string{"/umData"}},
	} {
		subscription := models.Udr_DR_PolicyDataSubscription{
			MonitoredResourceUris: []string{resource}, SupportedFeatures: "200",
			MonResItems: []models.Udr_DR_ResourceItem{item},
		}
		_, notify, err := filterPolicyDataNotification(&subscription,
			models.Udr_DR_PolicyDataChangeNotification{}, resource, nil, map[string]interface{}{"umData": "new"})
		require.Error(t, err)
		assert.False(t, notify)
	}
}

func TestPolicyDataJSONPreservesNumbers(t *testing.T) {
	data, err := policyDataJSON(map[string]interface{}{"volume": uint64(9007199254740993)})
	require.NoError(t, err)
	tokens, err := policyItemTokens("/volume")
	require.NoError(t, err)
	value, found := policyItemValue(data, tokens)
	require.True(t, found)
	assert.Equal(t, json.Number("9007199254740993"), value)
}

func TestSendPolicyDataChangeNotificationUEIsolation(t *testing.T) {
	const base = "http://udr.example/nudr-dr/v2/policy-data/ues/"
	var mu sync.Mutex
	received := make(map[string][]models.Udr_DR_PolicyDataChangeNotification)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []models.Udr_DR_PolicyDataChangeNotification
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode callback: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		received[r.URL.Path] = append(received[r.URL.Path], body...)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	defer server.Close()
	self := udr_context.GetSelf()
	originalSubscriptions := self.PolicyDataSubscriptions
	originalSubscriptionID := self.PolicyDataSubscriptionIDGenerator
	self.PolicyDataSubscriptions = make(map[string]*udr_context.PolicyDataSubscriptionRecord)
	self.PolicyDataSubscriptionIDGenerator = 1
	t.Cleanup(func() {
		self.PolicyDataSubscriptions = originalSubscriptions
		self.PolicyDataSubscriptionIDGenerator = originalSubscriptionID
	})
	for _, ueId := range []string{"imsi-001", "imsi-002"} {
		subscription := models.Udr_DR_PolicyDataSubscription{
			NotificationUri:       server.URL + "/" + ueId,
			MonitoredResourceUris: []string{base + ueId + "/am-data", base + ueId + "/sm-data"},
		}
		id := self.CreatePolicyDataSubscription(&subscription, udr_context.SubscriptionCallbackTarget{})
		t.Cleanup(func() { self.DeletePolicyDataSubscription(id) })
	}
	amData := models.Udr_DR_AmPolicyData{SubscCats: []string{"private-category"}}
	smData := models.Udr_DR_SmPolicyData{UmData: map[string]models.Udr_DR_UsageMonData{
		"limit-1": {LimitId: "limit-1"},
	}}
	SendPolicyDataChangeNotification(models.Udr_DR_PolicyDataChangeNotification{
		UeId: "imsi-001", AmPolicyData: &amData,
	}, base+"imsi-001/am-data", models.Udr_DR_AmPolicyData{}, amData)
	SendPolicyDataChangeNotification(models.Udr_DR_PolicyDataChangeNotification{
		UeId: "imsi-001", SmPolicyData: &smData,
	}, base+"imsi-001/sm-data", models.Udr_DR_SmPolicyData{}, smData)
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, received, 1)
	require.Len(t, received["/imsi-001"], 2)
	assert.Equal(t, &amData, received["/imsi-001"][0].AmPolicyData)
	assert.Equal(t, &smData, received["/imsi-001"][1].SmPolicyData)
	assert.Empty(t, received["/imsi-002"])
}

func TestPolicyDataSubscriptionFeatureNegotiation(t *testing.T) {
	const resource = "/policy-data/ues/imsi-001/ue-policy-set"
	items := []models.Udr_DR_ResourceItem{{MonResourceUri: resource, Items: []string{"/subscCats"}}}
	self := udr_context.GetSelf()
	originalSubscriptions := self.PolicyDataSubscriptions
	originalID := self.PolicyDataSubscriptionIDGenerator
	originalOAuth := self.OAuth2Required
	self.PolicyDataSubscriptions = make(map[string]*udr_context.PolicyDataSubscriptionRecord)
	self.PolicyDataSubscriptionIDGenerator = 1
	self.OAuth2Required = false
	t.Cleanup(func() {
		self.PolicyDataSubscriptions = originalSubscriptions
		self.PolicyDataSubscriptionIDGenerator = originalID
		self.OAuth2Required = originalOAuth
	})

	for _, tc := range []struct {
		name, features, negotiated string
		partial, excluded, invalid bool
	}{
		{name: "legacy full subscription"},
		{name: "zero full subscription", features: "0", negotiated: "000000"},
		{name: "zero with partial", features: "0", partial: true, invalid: true},
		{name: "missing with partial", partial: true, invalid: true},
		{name: "wrong feature with partial", features: "1000", partial: true, invalid: true},
		{name: "partial supported", features: "200", negotiated: "000200", partial: true},
		{name: "unsupported bits removed", features: "FFFF", negotiated: "001200", partial: true},
		{name: "invalid hex", features: "xyz", invalid: true},
		{name: "zero with exclusion", features: "0", excluded: true, invalid: true},
		{name: "exclusion missing dependency", features: "20000", excluded: true, invalid: true},
		{name: "exclusion supported", features: "21000", negotiated: "021000", excluded: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subscription := models.Udr_DR_PolicyDataSubscription{
				NotificationUri: "http://pcf.example/notify", MonitoredResourceUris: []string{resource},
				SupportedFeatures: tc.features,
			}
			if tc.partial {
				subscription.MonResItems = items
			}
			if tc.excluded {
				subscription.ExcludedResItems = items
			}
			p := &Processor{}
			c, w := newTestContext()
			before := len(self.PolicyDataSubscriptions)
			p.PolicyDataSubsToNotifyPostProcedure(c, subscription)
			if tc.invalid {
				require.Equal(t, http.StatusBadRequest, w.Code)
				assert.Len(t, self.PolicyDataSubscriptions, before)
			} else {
				require.Equal(t, http.StatusCreated, w.Code)
				var response models.Udr_DR_PolicyDataSubscription
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
				assert.Equal(t, tc.negotiated, response.SupportedFeatures)
			}

			original := models.Udr_DR_PolicyDataSubscription{MonitoredResourceUris: []string{resource}}
			id := self.CreatePolicyDataSubscription(&original, udr_context.SubscriptionCallbackTarget{})
			c, w = newTestContext()
			p.PolicyDataSubsToNotifySubsIdPutProcedure(c, id, subscription)
			if tc.invalid {
				require.Equal(t, http.StatusBadRequest, w.Code)
				assert.Equal(t, &original, self.PolicyDataSubscriptions[id].Subscription)
			} else {
				require.Equal(t, http.StatusOK, w.Code)
				var response models.Udr_DR_PolicyDataSubscription
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
				assert.Equal(t, tc.negotiated, response.SupportedFeatures)
				assert.Equal(t, response, *self.PolicyDataSubscriptions[id].Subscription)
			}
		})
	}
}

func TestFilterPolicyDataNotificationRequiresNegotiatedFeature(t *testing.T) {
	const resource = "/policy-data/ues/imsi-001/ue-policy-set"
	for _, features := range []string{"", "0", "1000", "invalid"} {
		t.Run(features, func(t *testing.T) {
			subscription := models.Udr_DR_PolicyDataSubscription{
				MonitoredResourceUris: []string{resource}, SupportedFeatures: features,
				MonResItems: []models.Udr_DR_ResourceItem{{MonResourceUri: resource, Items: []string{"/subscCats"}}},
			}
			_, send, err := filterPolicyDataNotification(&subscription,
				models.Udr_DR_PolicyDataChangeNotification{}, resource,
				map[string]interface{}{"subscCats": "old"}, map[string]interface{}{"subscCats": "new"})
			require.Error(t, err)
			assert.False(t, send)
		})
	}
}
