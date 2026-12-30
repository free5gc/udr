package processor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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
		"full": {MonitoredResourceUris: []string{resourceUri}, SupportedFeatures: "200"},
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
	self := udr_context.GetSelf()
	originalScheme, originalAddress, originalPort := self.UriScheme, self.RegisterIPv4, self.SBIPort
	self.UriScheme, self.RegisterIPv4, self.SBIPort = models.UriScheme_HTTPS, "127.0.0.1", 29504
	t.Cleanup(func() {
		self.UriScheme, self.RegisterIPv4, self.SBIPort = originalScheme, originalAddress, originalPort
	})
	const path = "/nudr-dr/v2/policy-data/ues/imsi-001/sm-data/limit-1"
	resource := udr_context.GetSelf().GetIPv4GroupUri(udr_context.NUDR_DR) +
		"/policy-data/ues/imsi-001/sm-data/limit-1"
	parent := resource[:len(resource)-len("/limit-1")]
	for _, tc := range []struct {
		name, uri string
		match     bool
	}{
		{"exact", resource, true},
		{"relative-path", "/nudr-dr/v2/policy-data/ues/imsi-001/sm-data/limit-1", true},
		{"different parent resource", parent, false},
		{"trailing-slash", resource + "/", true},
		{"encoded-identifier", strings.Replace(resource, "imsi-001", "imsi-%3001", 1), true},
		{"other-ue", strings.Replace(resource, "imsi-001", "imsi-002", 1), false},
		{"identifier-prefix", strings.TrimSuffix(resource, "-1"), false},
		{"other-host", "https://another.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", false},
		{"other-scheme", strings.Replace(resource, "https:", "http:", 1), false},
		{"query", resource + "?ueId=imsi-002", false},
		{"fragment", resource + "#subscCats", false},
		{"empty", "", false},
		{"root", "/", false},
		{"malformed", "%zz", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.match, policyResourceMatches(tc.uri, resource))
		})
	}
	assert.True(t, policyResourceMatches(resource, path))
	assert.False(t, policyResourceMatches(path, "https://another.example"+path))
	assert.False(t, policyResourceMatches("https://another.example"+path, path))
	assert.False(t, policyResourceMatches("/nudr-dr/v2/policy-data/ues/imsi-001/sm-data", resource))
	assert.False(t, policyResourceMatches("/nudr-dr/v2/policy-data/ues/imsi-001/sm-data",
		strings.Replace(parent, "imsi-001/sm-data", "imsi-001%2Fsm-data", 1)))
}

func TestFilterPolicyDataNotificationResourceScope(t *testing.T) {
	const parent = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data"
	const child = parent + "/limit-1"
	for _, tc := range []struct {
		name          string
		uris          []string
		parent, child bool
	}{
		{"SM policy only", []string{parent}, true, false},
		{"usage monitoring only", []string{child}, false, true},
		{"both resources", []string{parent, child}, true, true},
		{"another usage entry", []string{parent + "/limit-2"}, false, false},
		{"another UE", []string{strings.Replace(parent, "imsi-001", "imsi-002", 1)}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subscription := models.Udr_DR_PolicyDataSubscription{
				NotificationUri: "http://pcf.example/notify", MonitoredResourceUris: tc.uris,
			}
			for uri, want := range map[string]bool{parent: tc.parent, child: tc.child} {
				_, notify, err := filterPolicyDataNotification(&subscription,
					models.Udr_DR_PolicyDataChangeNotification{}, uri, "before", "after")
				require.NoError(t, err)
				assert.Equal(t, want, notify, "resource: %s", uri)
			}
		})
	}
}

func TestFilterPolicyDataNotificationFragments(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/ue-policy-set"
	for _, tc := range []struct {
		name, item, before, after string
		notify, invalid           bool
	}{
		{"root pointer", "", `{"pei":"old"}`, `{"pei":"new"}`, true, false},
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
				NotificationUri:       "http://pcf.example/notify",
				MonitoredResourceUris: []string{resource},
				SupportedFeatures:     "200",
				MonResItems: []models.Udr_DR_ResourceItem{{
					MonResourceUri: resource, Items: []string{tc.item},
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
		notify, invalid     bool
	}{
		{
			"excluded-only", `{"private":{"dataType":"string","value":"old"},"public":{"dataType":"string","value":"old"}}`,
			`{"private":{"dataType":"string","value":"new"},"public":{"dataType":"string","value":"old"}}`, false, false,
		},
		{
			"other-change", `{"private":{"dataType":"string","value":"old"},"public":{"dataType":"string","value":"old"}}`,
			`{"private":{"dataType":"string","value":"new"},"public":{"dataType":"string","value":"new"}}`, true, false,
		},
		{"excluded-removal", `{"private":{"dataType":"string","value":"old"}}`, `{}`, false, false},
		{"other-removal-empty-map", `{"public":{"dataType":"string","value":"old"}}`, `{}`, false, true},
		{"null-added", `{}`, `{"public":{"dataType":"object","value":{"optional":null}}}`, true, false},
		{"empty-object-added", `{}`, `{"public":{"dataType":"object","value":{}}}`, true, false},
		{
			"unchanged", `{"public":{"dataType":"string","value":"old"}}`,
			`{"public":{"dataType":"string","value":"old"}}`, false, false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before, after interface{}
			require.NoError(t, json.Unmarshal([]byte(tc.before), &before))
			require.NoError(t, json.Unmarshal([]byte(tc.after), &after))
			var data map[string]models.Udr_DR_OperatorSpecificDataContainer
			require.NoError(t, json.Unmarshal([]byte(tc.after), &data))
			notification := models.Udr_DR_PolicyDataChangeNotification{OpSpecDataMap: data}
			subscription := models.Udr_DR_PolicyDataSubscription{
				NotificationUri:       "http://pcf.example/notify",
				MonitoredResourceUris: []string{resource}, SupportedFeatures: "21000", NotifId: "excluded",
				ExcludedResItems: []models.Udr_DR_ResourceItem{{MonResourceUri: resource, Items: []string{"/private"}}},
			}
			got, notify, err := filterPolicyDataNotification(&subscription, notification, resource, before, after)
			if tc.invalid {
				require.ErrorContains(t, err, "empty OperatorSpecificData")
				assert.False(t, notify)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.notify, notify)
			if notify {
				assert.Equal(t, data, got.OpSpecDataMap)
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
				NotificationUri:       "http://pcf.example/notify",
				MonitoredResourceUris: []string{resource},
				SupportedFeatures:     "21000",
				NotifId:               "excluded",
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
		subscription := models.Udr_DR_PolicyDataSubscription{
			NotificationUri: "http://pcf.example/notify", MonitoredResourceUris: []string{tc.uri},
		}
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
			NotificationUri:       "http://pcf.example/notify",
			MonitoredResourceUris: []string{resource}, SupportedFeatures: "200", NotifId: "fragment",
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
		missingID, wrongResource   bool
		missingFeatures            bool
	}{
		{name: "missing creation features", missingFeatures: true},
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
		{name: "exclusion wrong resource", features: "21000", excluded: true, wrongResource: true, invalid: true},
		{name: "partial missing correlation", features: "200", partial: true, missingID: true, invalid: true},
		{name: "partial capability missing correlation", features: "200", missingID: true, invalid: true},
		{name: "exclusion missing correlation", features: "21000", excluded: true, missingID: true, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subscription := models.Udr_DR_PolicyDataSubscription{
				NotificationUri: "http://pcf.example/notify", MonitoredResourceUris: []string{resource},
				SupportedFeatures: tc.features,
				NotifId:           "correlation",
			}
			if tc.missingID {
				subscription.NotifId = ""
			}
			if tc.partial {
				subscription.MonResItems = items
			}
			if tc.excluded {
				subscription.ExcludedResItems = items
				if !tc.wrongResource {
					const operatorResource = "/policy-data/ues/imsi-001/operator-specific-data"
					subscription.MonitoredResourceUris = []string{operatorResource}
					subscription.ExcludedResItems = []models.Udr_DR_ResourceItem{
						{MonResourceUri: operatorResource, Items: []string{"/private"}},
					}
				}
			}
			p := &Processor{}
			c, w := newTestContext()
			before := len(self.PolicyDataSubscriptions)
			p.PolicyDataSubsToNotifyPostProcedure(c, subscription)
			if tc.invalid || tc.missingFeatures {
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
				NotificationUri:       "http://pcf.example/notify",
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

func TestPolicyDataSubscriptionResourceValidation(t *testing.T) {
	const base = "/nudr-dr/v2/policy-data/ues/imsi-001/"
	const ue = base + "ue-policy-set"
	const operator = base + "operator-specific-data"
	item := func(uri string, paths ...string) []models.Udr_DR_ResourceItem {
		return []models.Udr_DR_ResourceItem{{MonResourceUri: uri, Items: paths}}
	}
	self := udr_context.GetSelf()
	originalScheme, originalAddress, originalPort := self.UriScheme, self.RegisterIPv4, self.SBIPort
	self.UriScheme, self.RegisterIPv4, self.SBIPort = models.UriScheme_HTTPS, "127.0.0.1", 29504
	t.Cleanup(func() {
		self.UriScheme, self.RegisterIPv4, self.SBIPort = originalScheme, originalAddress, originalPort
	})
	absolute := self.GetIPv4GroupUri(udr_context.NUDR_DR) + "/policy-data/ues/imsi-001/"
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
		name     string
		uris     []string
		partial  []models.Udr_DR_ResourceItem
		excluded []models.Udr_DR_ResourceItem
		valid    bool
	}{
		{"different resources", []string{ue, operator}, item(ue, "/subscCats"), item(operator, "/private"), true},
		{"same resource", []string{operator}, item(operator, "/public"), item(operator, "/private"), false},
		{"outside monitored resource", []string{ue}, item(operator, "/public"), nil, false},
		{"excluded outside monitored resource", []string{ue}, nil, item(operator, "/private"), false},
		{"empty items", []string{ue}, item(ue), nil, false},
		{"invalid JSON pointer", []string{ue}, item(ue, "/bad~2key"), nil, false},
		{"wrong excluded resource", []string{ue}, nil, item(ue, "/private"), false},
		{"missing monitored resources", nil, nil, nil, false},
		{"subscription resource", []string{"/nudr-dr/v2/policy-data/subs-to-notify/1"}, nil, nil, false},
		{"absolute partial selector", []string{ue}, item(absolute+"ue-policy-set", "/subscCats"), nil, true},
		{"relative partial selector", []string{absolute + "ue-policy-set"}, item(ue, "/subscCats"), nil, true},
		{"absolute exclusion selector", []string{operator}, nil, item(absolute+"operator-specific-data", "/private"), true},
		{"partial selector other host", []string{ue}, item("https://another.example"+ue, "/subscCats"), nil, false},
		{
			"excluded selector other host",
			[]string{operator},
			nil,
			item("https://another.example"+operator, "/private"), false,
		},
		{
			"relative selector other monitored host",
			[]string{"https://another.example" + ue},
			item(ue, "/subscCats"), nil, false,
		},
		{"partial selector other scheme", []string{ue}, item(strings.Replace(absolute, "https:", "http:", 1)+
			"ue-policy-set", "/subscCats"), nil, false},
		{"partial selector query", []string{ue}, item(ue+"?fields=pei", "/subscCats"), nil, false},
		{"excluded selector fragment", []string{operator}, nil, item(operator+"#private", "/private"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subscription := models.Udr_DR_PolicyDataSubscription{
				NotificationUri: "http://pcf.example/notify", SupportedFeatures: "21200", NotifId: "correlation",
				MonitoredResourceUris: tc.uris, MonResItems: tc.partial, ExcludedResItems: tc.excluded,
			}
			p := &Processor{}
			c, w := newTestContext()
			p.PolicyDataSubsToNotifyPostProcedure(c, subscription)
			if tc.valid {
				require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
			} else {
				require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			}
			original := models.Udr_DR_PolicyDataSubscription{
				NotificationUri: "http://pcf.example/old", SupportedFeatures: "0", MonitoredResourceUris: []string{ue},
			}
			id := self.CreatePolicyDataSubscription(&original, udr_context.SubscriptionCallbackTarget{})
			c, w = newTestContext()
			p.PolicyDataSubsToNotifySubsIdPutProcedure(c, id, subscription)
			if tc.valid {
				require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			} else {
				require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
				assert.Equal(t, &original, self.PolicyDataSubscriptions[id].Subscription)
			}
		})
	}
}

func TestFilterPolicyDataNotificationOperatorFeatures(t *testing.T) {
	const resource = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/operator-specific-data"
	before := map[string]interface{}{"public": map[string]interface{}{"value": "old"}}
	subscription := models.Udr_DR_PolicyDataSubscription{
		NotificationUri: "http://pcf.example/notify", MonitoredResourceUris: []string{resource},
		SupportedFeatures: "0",
	}
	data := map[string]models.Udr_DR_OperatorSpecificDataContainer{
		"public": {DataType: "string", Value: "new"},
	}
	notification := models.Udr_DR_PolicyDataChangeNotification{OpSpecDataMap: data}
	_, send, err := filterPolicyDataNotification(&subscription, notification, resource, before, data)
	require.NoError(t, err)
	assert.False(t, send, "feature 13 must be negotiated before using opSpecDataMap")

	subscription.SupportedFeatures = "1000"
	notification.OpSpecDataMap = map[string]models.Udr_DR_OperatorSpecificDataContainer{}
	_, send, err = filterPolicyDataNotification(&subscription, notification, resource, before, map[string]interface{}{})
	require.Error(t, err, "an empty opSpecDataMap violates the Rel-17 minProperties constraint")
	assert.False(t, send)

	notification.OpSpecDataMap = nil
	_, send, err = filterPolicyDataNotification(&subscription, notification, resource, before, nil)
	require.Error(t, err, "a nil opSpecDataMap must not emit an empty notification")
	assert.False(t, send)

	partial := models.Udr_DR_PolicyDataSubscription{
		NotificationUri: "http://pcf.example/notify", MonitoredResourceUris: []string{resource},
		SupportedFeatures: "200", NotifId: "partial",
		MonResItems: []models.Udr_DR_ResourceItem{{MonResourceUri: resource, Items: []string{"/public"}}},
	}
	got, send, err := filterPolicyDataNotification(&partial, notification, resource, before, nil)
	require.NoError(t, err)
	assert.True(t, send)
	require.Len(t, got.ReportedFragments, 1)
	assert.Equal(t, json.RawMessage("null"), got.ReportedFragments[0].NotifItems[0].Value)
}

func TestFilterPolicyDataNotificationParentAndChildMonResItems(t *testing.T) {
	const parent = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data"
	const child = parent + "/limit-1"
	subscription := models.Udr_DR_PolicyDataSubscription{
		NotificationUri: "http://pcf.example/notify", SupportedFeatures: "200", NotifId: "nested",
		MonitoredResourceUris: []string{parent, child},
		MonResItems: []models.Udr_DR_ResourceItem{
			{MonResourceUri: parent, Items: []string{"/umData"}},
			{MonResourceUri: child, Items: []string{"/resetTime"}},
		},
	}
	got, send, err := filterPolicyDataNotification(&subscription,
		models.Udr_DR_PolicyDataChangeNotification{
			UeId: "imsi-001", UsageMonId: "limit-1",
			UsageMonData: &models.Udr_DR_UsageMonData{LimitId: "limit-1"},
		},
		child,
		map[string]interface{}{"limitId": "limit-1", "resetTime": "t1"},
		map[string]interface{}{"limitId": "limit-1", "resetTime": "t2"})
	require.NoError(t, err)
	require.True(t, send)
	assert.Equal(t, "nested", got.NotifId)
	require.Len(t, got.ReportedFragments, 1)
	assert.Equal(t, child, got.ReportedFragments[0].ResourceId)
	require.Len(t, got.ReportedFragments[0].NotifItems, 1)
	assert.Equal(t, "/resetTime", got.ReportedFragments[0].NotifItems[0].Item)
	assert.Equal(t, "t2", got.ReportedFragments[0].NotifItems[0].Value)
}

func TestFilterPolicyDataNotificationParentFragmentAndFullChild(t *testing.T) {
	const parent = "http://udr.example/nudr-dr/v2/policy-data/ues/imsi-001/sm-data"
	const child = parent + "/limit-1"
	data := models.Udr_DR_UsageMonData{LimitId: "limit-1"}
	notification := models.Udr_DR_PolicyDataChangeNotification{
		UeId: "imsi-001", UsageMonId: "limit-1", UsageMonData: &data,
	}
	for _, tc := range []struct {
		name string
		uris []string
		send bool
	}{
		{"parent fragment only", []string{parent}, false},
		{"explicit full child after parent", []string{parent, child}, true},
		{"explicit full child before parent", []string{child, parent}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subscription := models.Udr_DR_PolicyDataSubscription{
				NotificationUri: "http://pcf.example/notify", SupportedFeatures: "200", NotifId: "nested",
				MonitoredResourceUris: tc.uris,
				MonResItems: []models.Udr_DR_ResourceItem{{
					MonResourceUri: parent, Items: []string{"/umData/other-limit"},
				}},
			}
			got, send, err := filterPolicyDataNotification(&subscription, notification, child,
				map[string]interface{}{"limitId": "limit-1", "resetTime": "t1"},
				map[string]interface{}{"limitId": "limit-1", "resetTime": "t2"})
			require.NoError(t, err)
			require.Equal(t, tc.send, send)
			if send {
				notification.NotifId = "nested"
				assert.Equal(t, notification, got)
				assert.Empty(t, got.ReportedFragments)
			}
		})
	}
}

func TestPolicyDataSubscriptionUpdateKeepsNegotiatedFeatures(t *testing.T) {
	const resource = "/nudr-dr/v2/policy-data/ues/imsi-001/ue-policy-set"
	self := udr_context.GetSelf()
	originalSubscriptions := self.PolicyDataSubscriptions
	originalID := self.PolicyDataSubscriptionIDGenerator
	self.PolicyDataSubscriptions = make(map[string]*udr_context.PolicyDataSubscriptionRecord)
	t.Cleanup(func() {
		self.PolicyDataSubscriptions = originalSubscriptions
		self.PolicyDataSubscriptionIDGenerator = originalID
	})
	subscription := models.Udr_DR_PolicyDataSubscription{
		NotificationUri: "http://pcf.example/notify", SupportedFeatures: "000200", NotifId: "original",
		MonitoredResourceUris: []string{resource},
	}
	id := self.CreatePolicyDataSubscription(&subscription, udr_context.SubscriptionCallbackTarget{})
	update := subscription
	update.SupportedFeatures = ""
	update.NotifId = "updated"
	p := &Processor{}
	c, w := newTestContext()
	p.PolicyDataSubsToNotifySubsIdPutProcedure(c, id, update)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	stored, ok := self.GetPolicyDataSubscription(id)
	require.True(t, ok)
	assert.Equal(t, "000200", stored.SupportedFeatures)
	assert.Equal(t, "updated", stored.NotifId)

	update.NotifId = ""
	c, w = newTestContext()
	p.PolicyDataSubsToNotifySubsIdPutProcedure(c, id, update)
	require.Equal(t, http.StatusBadRequest, w.Code)
	after, ok := self.GetPolicyDataSubscription(id)
	require.True(t, ok)
	assert.Equal(t, stored, after)
}

func TestCheckInfluenceDataSubscription(t *testing.T) {
	const (
		supi  = "imsi-001010000000001"
		other = "imsi-001010000000002"
		group = "001010000000001"
	)
	snssai := models.Snssai{Sst: 1, Sd: "010203"}
	ue := &models.Udr_DR_TrafficInfluData{Dnn: "internet", Snssai: &snssai, Supi: supi}
	groupData := &models.Udr_DR_TrafficInfluData{Dnn: "internet", Snssai: &snssai, InterGroupId: group}
	anyUE := &models.Udr_DR_TrafficInfluData{Dnn: "internet", InterGroupId: "AnyUE"}
	supiOnly := &models.Udr_DR_TrafficInfluSub{Supis: []string{supi}}
	dnnOnly := &models.Udr_DR_TrafficInfluSub{Dnns: []string{"internet"}}
	combined := &models.Udr_DR_TrafficInfluSub{
		Dnns:             []string{"ims", "internet"},
		Snssais:          []models.Snssai{snssai},
		Supis:            []string{other, supi},
		InternalGroupIds: []string{group},
	}
	expired := time.Unix(1, 0)
	tests := []struct {
		name string
		data *models.Udr_DR_TrafficInfluData
		sub  *models.Udr_DR_TrafficInfluSub
		want bool
	}{
		{"SUPI-only", ue, supiOnly, true},
		{"DNN-only", ue, dnnOnly, true},
		{"S-NSSAI-only", ue, &models.Udr_DR_TrafficInfluSub{Snssais: []models.Snssai{snssai}}, true},
		{"group-only", groupData, &models.Udr_DR_TrafficInfluSub{InternalGroupIds: []string{group}}, true},
		{"UE matches combined subscription", ue, combined, true},
		{"group matches combined subscription", groupData, combined, true},
		{"missing SUPI", &models.Udr_DR_TrafficInfluData{Dnn: "internet"}, supiOnly, false},
		{"different SUPI", ue, &models.Udr_DR_TrafficInfluSub{Supis: []string{other}}, false},
		{"different group", groupData, &models.Udr_DR_TrafficInfluSub{InternalGroupIds: []string{"other"}}, false},
		{"group does not match SUPI", groupData, supiOnly, false},
		{"different DNN", ue, &models.Udr_DR_TrafficInfluSub{Dnns: []string{"ims"}, Supis: []string{supi}}, false},
		{"different SD", ue, &models.Udr_DR_TrafficInfluSub{Snssais: []models.Snssai{{Sst: 1, Sd: "112233"}}}, false},
		{"missing DNN", &models.Udr_DR_TrafficInfluData{Supi: supi, Snssai: &snssai}, combined, false},
		{"missing S-NSSAI", &models.Udr_DR_TrafficInfluData{Supi: supi, Dnn: "internet"}, combined, false},
		{"explicit AnyUE", anyUE, &models.Udr_DR_TrafficInfluSub{InternalGroupIds: []string{"AnyUE"}}, true},
		{"AnyUE without opt-in", anyUE, dnnOnly, false},
		{"AnyUE with SUPI only", anyUE, supiOnly, false},
		{"AnyUE with different group", anyUE, &models.Udr_DR_TrafficInfluSub{InternalGroupIds: []string{group}}, false},
		{"AnyUE with wrong DNN", anyUE, &models.Udr_DR_TrafficInfluSub{
			InternalGroupIds: []string{"AnyUE"}, Dnns: []string{"ims"},
		}, false},
		{"expired", ue, &models.Udr_DR_TrafficInfluSub{Supis: []string{supi}, Expiry: &expired}, false},
		{"no filters", ue, &models.Udr_DR_TrafficInfluSub{}, false},
		{"nil data", nil, supiOnly, false},
		{"nil subscription", ue, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, checkInfluenceDataSubscription(tt.data, tt.sub))
		})
	}
}

func TestSendInfluenceDataUpdateNotificationSUPIOnly(t *testing.T) {
	const (
		resource = "http://udr.example/nudr-dr/v2/application-data/influenceData/1"
		supi     = "imsi-001010000000001"
	)
	var mu sync.Mutex
	var received []models.Udr_DR_TrafficInfluDataNotif
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []models.Udr_DR_TrafficInfluDataNotif
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode callback: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Len(t, body, 1)
		mu.Lock()
		received = append(received, body...)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	defer server.Close()

	self := udr_context.GetSelf()
	const id = "test-influence-supi-only"
	record := &udr_context.InfluenceDataSubscriptionRecord{
		Subscription: &models.Udr_DR_TrafficInfluSub{
			Supis:             []string{supi},
			NotificationUri:   server.URL,
			SupportedFeatures: "400", // TS 29.504 Table 6.1.8-1, feature 11: EnhancedInfluDataNotification.
		},
	}
	_, loaded := self.InfluenceDataSubscriptions.LoadOrStore(id, record)
	require.False(t, loaded)
	defer self.InfluenceDataSubscriptions.Delete(id)

	data := &models.Udr_DR_TrafficInfluData{AfAppId: "app", Dnn: "internet", Supi: supi}
	other := &models.Udr_DR_TrafficInfluData{AfAppId: "app", Dnn: "internet", Supi: "imsi-001010000000002"}
	SendInfluenceDataUpdateNotification(resource, nil, other)
	SendInfluenceDataUpdateNotification(resource, other, data)
	SendInfluenceDataUpdateNotification(resource, data, other)
	SendInfluenceDataUpdateNotification(resource, data, nil)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, received, 3)
	assert.Equal(t, data, received[0].TrafficInfluData)
	assert.Nil(t, received[1].TrafficInfluData)
	assert.Nil(t, received[2].TrafficInfluData)
	for _, notification := range received {
		assert.Equal(t, resource, notification.ResUri)
	}
}
