package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/free5gc/openapi/models"
	DataRepository "github.com/free5gc/openapi/udr/DR"
	udr_context "github.com/free5gc/udr/internal/context"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/factory"
)

func PreHandleOnDataChangeNotify(ueId string, resourcePath string,
	origValue map[string]interface{}, newValue map[string]interface{},
) {
	// Report the persisted representation, not the PATCH instructions: copy,
	// move and array edits may have different notification representations.
	original, err := policyDataJSON(origValue)
	if err != nil {
		logger.SBILog.Errorln(err)
		return
	}
	modified, err := policyDataJSON(newValue)
	if err != nil {
		logger.SBILog.Errorln(err)
		return
	}
	before, beforeOK := original.(map[string]interface{})
	after, afterOK := modified.(map[string]interface{})
	if !beforeOK || !afterOK {
		return
	}
	keys := make(map[string]struct{})
	for key := range before {
		keys[key] = struct{}{}
	}
	for key := range after {
		keys[key] = struct{}{}
	}
	orderedKeys := make([]string, 0, len(keys))
	for key := range keys {
		if key != "ueId" { // MongoDB lookup metadata is not part of the resource.
			orderedKeys = append(orderedKeys, key)
		}
	}
	sort.Strings(orderedKeys)
	var changes []models.ChangeItem
	for _, key := range orderedKeys {
		oldValue, existed := before[key]
		value, exists := after[key]
		if existed == exists && reflect.DeepEqual(oldValue, value) {
			continue
		}
		change := models.ChangeItem{
			Op:   models.ChangeType_REPLACE,
			Path: "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1"),
		}
		if !existed {
			change.Op = models.ChangeType_ADD
		} else {
			change.OrigValue = oldValue
			if oldValue == nil {
				change.OrigValue = json.RawMessage("null")
			}
		}
		if !exists {
			change.Op = models.ChangeType_REMOVE
		} else {
			change.NewValue = value
			if value == nil {
				change.NewValue = json.RawMessage("null")
			}
		}
		changes = append(changes, change)
	}
	if len(changes) == 0 {
		return
	}

	notifyItem := models.NotifyItem{
		ResourceId: udr_context.GetSelf().GetIPv4GroupUri(udr_context.NUDR_DR) +
			strings.TrimPrefix(resourcePath, factory.UdrDrResUriPrefix),
		Changes: changes,
	}

	go SendOnDataChangeNotify(ueId, []models.NotifyItem{notifyItem})
}

func PreHandlePolicyDataChangeNotification(ueId string, dataId string, value, original interface{}) {
	resourcePath := "/policy-data/ues/" + url.PathEscape(ueId)
	policyDataChangeNotification := models.Udr_DR_PolicyDataChangeNotification{}

	if ueId != "" {
		policyDataChangeNotification.UeId = ueId
	}

	switch v := value.(type) {
	case models.Udr_DR_AmPolicyData:
		policyDataChangeNotification.AmPolicyData = &v
		resourcePath += "/am-data"
	case models.Udr_DR_UePolicySet:
		policyDataChangeNotification.UePolicySet = &v
		resourcePath += "/ue-policy-set"
	case models.Udr_DR_SmPolicyData:
		policyDataChangeNotification.SmPolicyData = &v
		resourcePath += "/sm-data"
	case models.Udr_DR_UsageMonData:
		policyDataChangeNotification.UsageMonId = dataId
		policyDataChangeNotification.UsageMonData = &v
		resourcePath += "/sm-data/" + url.PathEscape(dataId)
	case models.Udr_DR_SponsorConnectivityData:
		policyDataChangeNotification.SponsorId = dataId
		policyDataChangeNotification.SponsorConnectivityData = &v
		resourcePath = "/policy-data/sponsor-connectivity-data/" + url.PathEscape(dataId)
	case map[string]models.Udr_DR_OperatorSpecificDataContainer:
		policyDataChangeNotification.OpSpecDataMap = v
		resourcePath += "/operator-specific-data"
		// With map notifications the subscription identifies the resource;
		// ueId is only applicable to the legacy opSpecData representation.
		policyDataChangeNotification.UeId = ""
	case models.Udr_DR_BdtData:
		policyDataChangeNotification.BdtRefId = dataId
		policyDataChangeNotification.BdtData = &v
		resourcePath = "/policy-data/bdt-data/" + url.PathEscape(dataId)
	default:
		return
	}

	if ueId == "" && policyDataChangeNotification.BdtData == nil &&
		policyDataChangeNotification.SponsorConnectivityData == nil {
		return
	}
	if dataId == "" && (policyDataChangeNotification.BdtData != nil ||
		policyDataChangeNotification.SponsorConnectivityData != nil || policyDataChangeNotification.UsageMonData != nil) {
		return
	}
	resourceUri := udr_context.GetSelf().GetIPv4GroupUri(udr_context.NUDR_DR) + resourcePath
	go SendPolicyDataChangeNotification(policyDataChangeNotification, resourceUri, original, value)
}

func PreHandleInfluenceDataUpdateNotification(influenceId string, original, modified *models.Udr_DR_TrafficInfluData) {
	resUri := fmt.Sprintf("%s/application-data/influenceData/%s",
		udr_context.GetSelf().GetIPv4GroupUri(udr_context.NUDR_DR), influenceId)

	go SendInfluenceDataUpdateNotification(resUri, original, modified)
}

func SendOnDataChangeNotify(ueId string, notifyItems []models.NotifyItem) {
	defer func() {
		if p := recover(); p != nil {
			logger.HttpLog.Errorf("panic: %v\n%s", p, string(debug.Stack()))
		}
	}()

	udrSelf := udr_context.GetSelf()
	configuration := DataRepository.NewConfiguration()
	client := DataRepository.NewAPIClient(configuration)

	// Snapshot under the context lock, then fan out unlocked: each iteration
	for _, record := range udrSelf.SubscriptionDataSubscriptionsSnapshot() {
		if record == nil || record.Subscription == nil {
			logger.SBILog.Errorln("Invalid subscription data subscription record")
			continue
		}
		subscriptionDataSubscription := record.Subscription
		if subscriptionDataSubscription.UeId != "" && ueId != subscriptionDataSubscription.UeId ||
			subscriptionDataSubscription.Expiry != nil && !time.Now().Before(*subscriptionDataSubscription.Expiry) {
			continue
		}
		var subscribedItems []models.NotifyItem
		for _, item := range notifyItems {
			for _, monitored := range subscriptionDataSubscription.MonitoredResourceUris {
				// TS 29.505 5.4.2.5: ignore base URI differences introduced by an SCP.
				uri, err := url.Parse(monitored)
				resource, resourceErr := url.Parse(item.ResourceId)
				if err != nil || resourceErr != nil || uri.Fragment != "" {
					continue
				}
				monPath, resPath := uri.Path, resource.Path
				monStart := strings.Index(monPath, "/subscription-data/")
				resStart := strings.Index(resPath, "/subscription-data/")
				if monStart >= 0 && resStart >= 0 && monPath[monStart:] == resPath[resStart:] {
					subscribedItems = append(subscribedItems, item)
					break
				}
			}
		}
		if len(subscribedItems) > 0 {
			ctx := context.Background()

			onDataChangeNotifyUrl := subscriptionDataSubscription.CallbackReference

			dataChangeReq := DataRepository.SubscriptionDataSubscriptionsOnDataChangeRequest{
				RequestBody: &models.Udr_DR_DataChangeNotify{
					UeId:            ueId,
					NotifyItems:     subscribedItems,
					SdmSubscription: subscriptionDataSubscription.SdmSubscription,
				},
			}
			originalCallback := subscriptionDataSubscription.OriginalCallbackReference
			if originalCallback == "" && subscriptionDataSubscription.SdmSubscription != nil {
				originalCallback = subscriptionDataSubscription.SdmSubscription.CallbackReference
			}
			if originalCallback != "" {
				dataChangeReq.RequestBody.OriginalCallbackReference = []string{originalCallback}
			}
			rsp, err := client.SubsToNotifyCollectionApi.SubscriptionDataSubscriptionsOnDataChange(
				ctx, onDataChangeNotifyUrl, &dataChangeReq)

			if err != nil {
				logger.SBILog.Errorln(err.Error())
			} else if rsp == nil {
				logger.SBILog.Errorln("Empty SubscriptionDataSubscriptionsOnDataChangePost response")
			}
		}
	}
}

func SendPolicyDataChangeNotification(policyDataChangeNotification models.Udr_DR_PolicyDataChangeNotification,
	resourceUri string, original, modified interface{},
) {
	defer func() {
		if p := recover(); p != nil {
			// Print stack for panic to log. Fatalf() will let program exit.
			logger.HttpLog.Fatalf("panic: %v\n%s", p, string(debug.Stack()))
		}
	}()

	udrSelf := udr_context.GetSelf()
	// Compare JSON representations, so BSON types and omitted model fields do not
	// change the meaning of a JSON pointer or produce spurious fragment updates.
	originalJSON, err := policyDataJSON(original)
	if err != nil {
		logger.SBILog.Errorln(err)
		return
	}
	modifiedJSON, err := policyDataJSON(modified)
	if err != nil {
		logger.SBILog.Errorln(err)
		return
	}

	for _, record := range udrSelf.PolicyDataSubscriptionsSnapshot() {
		if record == nil || record.Subscription == nil {
			logger.SBILog.Errorln("Invalid policy data subscription record")
			continue
		}
		ctx := context.Background()

		policyDataSubscription := record.Subscription
		notification, notify, err := filterPolicyDataNotification(policyDataSubscription,
			policyDataChangeNotification, resourceUri, originalJSON, modifiedJSON)
		if err != nil {
			logger.SBILog.Errorln(err)
			continue
		}
		if !notify {
			continue
		}
		policyDataChangeNotificationUrl := policyDataSubscription.NotificationUri

		configuration := DataRepository.NewConfiguration()
		client := DataRepository.NewAPIClient(configuration)

		req := DataRepository.CreateIndividualPolicyDataSubscriptionPolicyDataChangeNotificationRequest{
			RequestBody: []models.Udr_DR_PolicyDataChangeNotification{
				notification,
			},
		}
		rsp, err := client.PolicyDataSubscriptionsCollectionApi.
			CreateIndividualPolicyDataSubscriptionPolicyDataChangeNotification(ctx,
				policyDataChangeNotificationUrl, &req)

		if err != nil {
			logger.SBILog.Errorln(err.Error())
		} else if rsp == nil {
			logger.SBILog.Errorln("Empty CreateIndividualPolicyDataSubscriptionPolicyDataChangeNotificationPost response")
		}
	}
}

// policyDataJSON preserves JSON numbers when comparing and reporting fragments.
func policyDataJSON(value interface{}) (interface{}, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var result interface{}
	err = decoder.Decode(&result)
	return result, err
}

// Match the same resource URI, never a parent resource or identifier prefix.
// Absolute URIs must address the same UDR; queries and fragments are not policy resource selectors.
func policyResourceMatches(monitored, resource string) bool {
	mon, err := url.Parse(monitored)
	if err != nil || monitored == "" || mon.RawQuery != "" || mon.ForceQuery || mon.Fragment != "" || mon.User != nil {
		return false
	}
	res, err := url.Parse(resource)
	if err != nil || mon.Opaque != "" || mon.Host == "" && mon.Scheme != "" {
		return false
	}
	// A relative URI refers to this UDR, not to the origin of the other URI.
	// Use the same origin when validating subscriptions and matching events.
	if (mon.Host == "") != (res.Host == "") {
		base, parseErr := url.Parse(udr_context.GetSelf().GetIPv4GroupUri(udr_context.NUDR_DR))
		if parseErr != nil || base.Host == "" || base.Scheme == "" {
			return false
		}
		if mon.Host == "" {
			mon.Scheme, mon.Host = base.Scheme, base.Host
		} else {
			res.Scheme, res.Host = base.Scheme, base.Host
		}
	}
	if mon.Host != "" && (!strings.EqualFold(mon.Host, res.Host) || !strings.EqualFold(mon.Scheme, res.Scheme)) {
		return false
	}
	monPath := strings.TrimSuffix(mon.EscapedPath(), "/")
	resPath := strings.TrimSuffix(res.EscapedPath(), "/")
	if !strings.HasPrefix(monPath, "/") {
		return false
	}
	monSegments, resSegments := strings.Split(monPath, "/"), strings.Split(resPath, "/")
	if len(monSegments) != len(resSegments) {
		return false
	}
	policyData := false
	for i, segment := range monSegments {
		segment, err = url.PathUnescape(segment)
		if err != nil || segment == "." || segment == ".." || i > 0 && segment == "" {
			return false
		}
		other, err := url.PathUnescape(resSegments[i])
		if err != nil || segment != other {
			return false
		}
		policyData = policyData || segment == "policy-data"
	}
	return policyData
}

func isOperatorSpecificDataResource(rawURI string) bool {
	uri, err := url.Parse(rawURI)
	if err != nil {
		return false
	}
	segments := strings.Split(strings.TrimSuffix(uri.EscapedPath(), "/"), "/")
	n := len(segments)
	if n < 5 || segments[n-4] != "policy-data" || segments[n-3] != "ues" || segments[n-1] != "operator-specific-data" {
		return false
	}
	ueID, err := url.PathUnescape(segments[n-2])
	return err == nil && ueID != "" && ueID != "." && ueID != ".."
}

func filterPolicyDataNotification(subscription *models.Udr_DR_PolicyDataSubscription,
	notification models.Udr_DR_PolicyDataChangeNotification, resourceUri string, original, modified interface{},
) (models.Udr_DR_PolicyDataChangeNotification, bool, error) {
	matched := false
	for _, uri := range subscription.MonitoredResourceUris {
		if policyResourceMatches(uri, resourceUri) {
			matched = true
			break
		}
	}
	if !matched || reflect.DeepEqual(original, modified) {
		return models.Udr_DR_PolicyDataChangeNotification{}, false, nil
	}

	features, pd := validatePolicyDataSubscription(subscription)
	if pd != nil {
		return models.Udr_DR_PolicyDataChangeNotification{}, false, fmt.Errorf("invalid policy subscription: %s", pd.Detail)
	}
	if subscription.Expiry != nil && !time.Now().Before(*subscription.Expiry) {
		return models.Udr_DR_PolicyDataChangeNotification{}, false, nil
	}

	var fragments []models.Udr_DR_UpdatedItem
	partial, changed := false, false
	for _, resource := range subscription.MonResItems {
		// Items are relative to their resource, not to one of its descendants.
		if !policyResourceMatches(resource.MonResourceUri, resourceUri) {
			continue
		}
		partial = true
		for _, item := range resource.Items {
			tokens, err := policyItemTokens(item)
			if err != nil {
				return models.Udr_DR_PolicyDataChangeNotification{}, false, err
			}
			before, beforeExists := policyItemValue(original, tokens)
			after, afterExists := policyItemValue(modified, tokens)
			if beforeExists != afterExists || !reflect.DeepEqual(before, after) {
				changed = true
			}
			if beforeExists || afterExists {
				if after == nil {
					// UpdatedItem.Value has omitempty; preserve the required JSON null.
					after = json.RawMessage("null")
				}
				fragments = append(fragments, models.Udr_DR_UpdatedItem{Item: item, Value: after})
			}
		}
	}
	isOperatorSpecific := isOperatorSpecificDataResource(resourceUri)
	var excluded []string
	for _, resource := range subscription.ExcludedResItems {
		if !policyResourceMatches(resource.MonResourceUri, resourceUri) {
			continue
		}
		// TS 29.519 restricts exclusions to OperatorSpecificData, on a
		// different resource from any monResItems entry.
		if partial || !isOperatorSpecific {
			return models.Udr_DR_PolicyDataChangeNotification{}, false, nil
		}
		excluded = append(excluded, resource.Items...)
	}
	if len(excluded) > 0 && !policyChangeOutsideExcluded(original, modified, "", excluded) {
		return models.Udr_DR_PolicyDataChangeNotification{}, false, nil
	}
	if partial {
		if !changed {
			return models.Udr_DR_PolicyDataChangeNotification{}, false, nil
		}
		// Do not retain the full resource when only fragments were requested.
		notification = models.Udr_DR_PolicyDataChangeNotification{
			ReportedFragments: []models.Udr_DR_NotificationItem{{ResourceId: resourceUri, NotifItems: fragments}},
		}
	}
	if !partial && isOperatorSpecific {
		if !features.GetFeature(13) {
			return models.Udr_DR_PolicyDataChangeNotification{}, false, nil
		}
		// An empty map is not representable by opSpecDataMap (minProperties: 1).
		if len(notification.OpSpecDataMap) == 0 {
			return models.Udr_DR_PolicyDataChangeNotification{}, false,
				fmt.Errorf("empty OperatorSpecificData cannot be represented by opSpecDataMap")
		}
		notification.UeId = ""
	}
	// In PolicyDataChangeNotification, notifId is applicable to feature 10
	// (TS 29.519 5.4.2.11). The subscription itself requires it for 10 or 18.
	if features.GetFeature(10) {
		notification.NotifId = subscription.NotifId
	} else {
		notification.NotifId = ""
	}
	return notification, true, nil
}

func policyItemTokens(item string) ([]string, error) {
	if item == "" {
		return nil, nil // RFC 6901: the empty pointer selects the entire resource.
	}
	if !strings.HasPrefix(item, "/") {
		return nil, fmt.Errorf("invalid policy resource item %q", item)
	}
	tokens := strings.Split(item[1:], "/")
	for i, token := range tokens {
		for j := 0; j < len(token); j++ {
			if token[j] == '~' {
				if j+1 == len(token) || token[j+1] != '0' && token[j+1] != '1' {
					return nil, fmt.Errorf("invalid policy resource item %q", item)
				}
				j++
			}
		}
		tokens[i] = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
	}
	return tokens, nil
}

func policyItemValue(value interface{}, tokens []string) (interface{}, bool) {
	for _, token := range tokens {
		switch data := value.(type) {
		case map[string]interface{}:
			var exists bool
			value, exists = data[token]
			if !exists {
				return nil, false
			}
		case []interface{}:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(data) || strconv.Itoa(index) != token {
				return nil, false
			}
			value = data[index]
		default:
			return nil, false
		}
	}
	return value, true
}

func policyChangeOutsideExcluded(original, modified interface{}, path string, excluded []string) bool {
	for _, item := range excluded {
		if path == item {
			return false
		}
	}
	if reflect.DeepEqual(original, modified) {
		return false
	}
	before, beforeMap := original.(map[string]interface{})
	after, afterMap := modified.(map[string]interface{})
	if (beforeMap || original == nil) && (afterMap || modified == nil) && (beforeMap || afterMap) {
		keys := make(map[string]struct{})
		for key := range before {
			keys[key] = struct{}{}
		}
		for key := range after {
			keys[key] = struct{}{}
		}
		if len(keys) == 0 {
			return true
		}
		for key := range keys {
			childPath := path + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
			oldValue, oldExists := before[key]
			newValue, newExists := after[key]
			if oldExists != newExists && oldValue == nil && newValue == nil {
				// A present null is different from an absent property.
				if policyChangeOutsideExcluded(false, true, childPath, excluded) {
					return true
				}
			} else if policyChangeOutsideExcluded(oldValue, newValue, childPath, excluded) {
				return true
			}
		}
		return false
	}
	beforeArray, beforeIsArray := original.([]interface{})
	afterArray, afterIsArray := modified.([]interface{})
	if beforeIsArray && afterIsArray {
		for i := 0; i < max(len(beforeArray), len(afterArray)); i++ {
			var oldValue, newValue interface{}
			oldExists, newExists := i < len(beforeArray), i < len(afterArray)
			if oldExists {
				oldValue = beforeArray[i]
			}
			if newExists {
				newValue = afterArray[i]
			}
			if oldExists != newExists && oldValue == nil && newValue == nil {
				// A present null is different from an absent array element.
				oldValue, newValue = false, true
			}
			if policyChangeOutsideExcluded(oldValue, newValue, path+"/"+strconv.Itoa(i), excluded) {
				return true
			}
		}
		return false
	}
	return true
}

func SendInfluenceDataUpdateNotification(resUri string, original, modified *models.Udr_DR_TrafficInfluData) {
	udrSelf := udr_context.GetSelf()

	configuration := DataRepository.NewConfiguration()
	client := DataRepository.NewAPIClient(configuration)

	var trafficInfluDataNotif models.Udr_DR_TrafficInfluDataNotif
	trafficInfluDataNotif.ResUri = resUri
	udrSelf.InfluenceDataSubscriptions.Range(func(key, value interface{}) bool {
		record, ok := value.(*udr_context.InfluenceDataSubscriptionRecord)
		if !ok || record.Subscription == nil {
			logger.HttpLog.Errorf("Failed to load influenceData subscription ID [%+v]", key)
			return true
		}
		influenceDataSubscription := record.Subscription
		ctx := context.Background()
		influenceDataChangeNotificationUrl := influenceDataSubscription.NotificationUri

		// Check if the modified data is subscribed
		// If positive, send notification about the update
		if checkInfluenceDataSubscription(modified, influenceDataSubscription) {
			logger.HttpLog.Tracef("Send notification about update of influence data")
			trafficInfluDataNotif.TrafficInfluData = modified

			req := DataRepository.CreateIndividualInfluenceDataSubscriptionTrafficInfluenceDataChangeNotificationRequest{
				RequestBody: []interface{}{trafficInfluDataNotif},
			}
			rsp, err := client.InfluenceDataSubscriptionsCollectionApi.
				CreateIndividualInfluenceDataSubscriptionTrafficInfluenceDataChangeNotification(
					ctx, influenceDataChangeNotificationUrl, &req)

			if err != nil {
				logger.SBILog.Errorln(err.Error())
			} else if rsp == nil {
				logger.SBILog.Errorln(
					"Empty CreateIndividualInfluenceDataSubscriptionTrafficInfluenceDataChangeNotificationPost response")
			}
		} else if checkInfluenceDataSubscription(original, influenceDataSubscription) {
			// If the modified data is not subscribed or nil, check if the original data is subscribed
			// If positive, send notification about the removal
			logger.HttpLog.Tracef("Send notification about removal of influence data")
			trafficInfluDataNotif.TrafficInfluData = nil
			req := DataRepository.CreateIndividualInfluenceDataSubscriptionTrafficInfluenceDataChangeNotificationRequest{
				RequestBody: []interface{}{trafficInfluDataNotif},
			}
			rsp, err := client.InfluenceDataSubscriptionsCollectionApi.
				CreateIndividualInfluenceDataSubscriptionTrafficInfluenceDataChangeNotification(
					ctx, influenceDataChangeNotificationUrl, &req)

			if err != nil {
				logger.SBILog.Errorln(err.Error())
			} else if rsp == nil {
				logger.SBILog.Errorln(
					"Empty CreateIndividualInfluenceDataSubscriptionTrafficInfluenceDataChangeNotificationPost response")
			}
		}
		return true
	})
}

func checkInfluenceDataSubscription(data *models.Udr_DR_TrafficInfluData, sub *models.Udr_DR_TrafficInfluSub) bool {
	if data == nil || sub == nil {
		return false
	}
	if data.Dnn != "" && !util.Contain(data.Dnn, sub.Dnns) {
		return false
	} else if data.Snssai != nil && !util.Contain(*data.Snssai, sub.Snssais) {
		return false
	} else if data.InterGroupId != "AnyUE" {
		if data.InterGroupId != "" && !util.Contain(data.InterGroupId, sub.InternalGroupIds) {
			return false
		} else if data.Supi != "" && !util.Contain(data.Supi, sub.Supis) {
			return false
		}
	}
	return true
}
