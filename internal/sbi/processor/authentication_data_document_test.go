package processor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi/models"
	udr_context "github.com/free5gc/udr/internal/context"
	"github.com/free5gc/udr/internal/database"
	"github.com/free5gc/udr/internal/database/mongodb"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/factory"
	"github.com/free5gc/util/mongoapi"
)

const (
	authTestUeId = "imsi-208930000001463"
	authTestDb   = "test5gc"
	authTestColl = "test.issue1463.authenticationSubscription"
	sqnRead      = "000000000023"
	sqnNext      = "000000000024"
	sqnOther     = "000000000030"

	conditionalPatch = `[{"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
		{"op":"replace","path":"/sequenceNumber","value":{"sqn":"` + sqnNext + `"}}]`
	unconditionalPatch = `[{"op":"replace","path":"/sequenceNumber","value":{"sqn":"` + sqnNext + `"}}]`
)

// parsePatch decodes a patch the way the HTTP handler does.
func parsePatch(t *testing.T, patch string) []models.PatchItem {
	t.Helper()
	var items []models.PatchItem
	require.NoError(t, json.Unmarshal([]byte(patch), &items))
	return items
}

func modifyAuth(p *Processor, collName, ueId string, patch []models.PatchItem) *httptest.ResponseRecorder {
	c, w := newTestContext()
	p.ModifyAuthenticationProcedure(c, collName, ueId, patch)
	c.Writer.WriteHeaderNow()
	return w
}

// requireTestFailed checks for a PatchResult reporting the "test" at index of path.
func requireTestFailed(t *testing.T, w *httptest.ResponseRecorder, path, index string) {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var result models.PatchResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	require.Len(t, result.Report, 1)
	require.Equal(t, path, result.Report[0].Path)
	require.Contains(t, result.Report[0].Reason, "test operation failed")
	require.Contains(t, result.Report[0].Reason, "index= "+index)
}

func requireNotFound(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	var pd models.ProblemDetails
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &pd))
	require.Equal(t, "DATA_NOT_FOUND", pd.Cause)
}

func authDoc(sqn string) map[string]interface{} {
	return map[string]interface{}{
		"ueId":                 authTestUeId,
		"authenticationMethod": "5G_AKA",
		"sequenceNumber":       map[string]interface{}{"sqn": sqn},
	}
}

func copyDoc(t *testing.T, doc map[string]interface{}) map[string]interface{} {
	t.Helper()
	raw, err := json.Marshal(doc)
	require.NoError(t, err)
	var copied map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &copied))
	return copied
}

// memAuthDb keeps one authentication subscription in memory. ReplaceDataInDB matches like the
// MongoDB filter {"ueId": ..., "sequenceNumber.sqn": ...}, with nil matching a missing SQN.
type memAuthDb struct {
	database.DbConnector
	t   *testing.T
	doc map[string]interface{} // nil: no document

	replaceFilter bson.M
	plain         []models.PatchItem
}

func storedSqnOf(doc map[string]interface{}) interface{} {
	if seq, ok := doc["sequenceNumber"].(map[string]interface{}); ok {
		return seq["sqn"]
	}
	return nil
}

func (m *memAuthDb) GetDataFromDB(string, bson.M) (map[string]interface{}, *models.ProblemDetails) {
	if m.doc == nil {
		return nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}
	return copyDoc(m.t, m.doc), nil
}

func (m *memAuthDb) ReplaceDataInDB(_ string, filter bson.M, doc map[string]interface{}) (bool, error) {
	m.replaceFilter = filter
	if m.doc == nil || filter["ueId"] != m.doc["ueId"] ||
		!reflect.DeepEqual(filter["sequenceNumber.sqn"], storedSqnOf(m.doc)) {
		return false, nil
	}
	m.doc = copyDoc(m.t, doc)
	return true, nil
}

func (m *memAuthDb) PatchDataToDBAndNotify(
	_ string, _ string, patchItem []models.PatchItem, _ bson.M,
) (map[string]interface{}, map[string]interface{}, error) {
	m.plain = patchItem
	return nil, nil, nil
}

// afterReadDb runs afterRead once, right after the first read: it stands for another request
// that changes the document between the read and the conditional write.
type afterReadDb struct {
	database.DbConnector
	afterRead func()
	once      sync.Once
	gets      int
}

func (d *afterReadDb) GetDataFromDB(collName string, filter bson.M) (map[string]interface{}, *models.ProblemDetails) {
	d.gets++
	value, pd := d.DbConnector.GetDataFromDB(collName, filter)
	d.once.Do(d.afterRead)
	return value, pd
}

func TestModifyAuthenticationProcedure(t *testing.T) {
	newDb := func(doc map[string]interface{}) (*memAuthDb, *Processor) {
		db := &memAuthDb{t: t, doc: doc}
		return db, &Processor{DbConnector: db}
	}

	t.Run("test matches", func(t *testing.T) {
		db, p := newDb(authDoc(sqnRead))
		w := modifyAuth(p, "", authTestUeId, parsePatch(t, conditionalPatch))
		require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
		require.Equal(t, authDoc(sqnNext), db.doc)
		require.Equal(t, bson.M{"ueId": authTestUeId, "sequenceNumber.sqn": sqnRead}, db.replaceFilter)
		require.Nil(t, db.plain)
	})
	t.Run("test does not match", func(t *testing.T) {
		db, p := newDb(authDoc(sqnOther))
		requireTestFailed(t, modifyAuth(p, "", authTestUeId, parsePatch(t, conditionalPatch)), sqnPath, "0")
		require.Equal(t, authDoc(sqnOther), db.doc)
		require.Nil(t, db.replaceFilter, "nothing may be written")
	})
	t.Run("SQN changed between read and write", func(t *testing.T) {
		db, _ := newDb(authDoc(sqnRead))
		wrapped := &afterReadDb{DbConnector: db, afterRead: func() { db.doc = authDoc(sqnOther) }}
		w := modifyAuth(&Processor{DbConnector: wrapped}, "", authTestUeId, parsePatch(t, conditionalPatch))
		requireTestFailed(t, w, sqnPath, "0")
		require.Equal(t, authDoc(sqnOther), db.doc, "the other request's SQN must be kept")
		require.Equal(t, 2, wrapped.gets)
	})
	t.Run("document deleted between read and write", func(t *testing.T) {
		db, _ := newDb(authDoc(sqnRead))
		wrapped := &afterReadDb{DbConnector: db, afterRead: func() { db.doc = nil }}
		requireNotFound(t, modifyAuth(&Processor{DbConnector: wrapped}, "", authTestUeId, parsePatch(t, conditionalPatch)))
		require.Nil(t, db.doc)
	})
	t.Run("unknown UE", func(t *testing.T) {
		db, p := newDb(nil)
		requireNotFound(t, modifyAuth(p, "", authTestUeId, parsePatch(t, conditionalPatch)))
		require.Nil(t, db.replaceFilter)
	})

	// Items are applied in order, each to the result of the ones before it.
	for name, tc := range map[string]struct {
		doc   map[string]interface{}
		patch string
		want  map[string]interface{}
	}{
		"add a member, then below it": {
			authDoc(sqnRead),
			`[{"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
			  {"op":"add","path":"/x","value":{}},{"op":"add","path":"/x/y","value":1}]`,
			func() map[string]interface{} {
				d := authDoc(sqnRead)
				d["x"] = map[string]interface{}{"y": float64(1)}
				return d
			}(),
		},
		"replace the sequence number, then one of its members": {
			authDoc(sqnRead),
			`[{"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
			  {"op":"replace","path":"/sequenceNumber","value":{"sqn":"` + sqnNext + `","sqnScheme":"NON_TIME_BASED"}},
			  {"op":"replace","path":"/sequenceNumber/sqnScheme","value":"GENERAL"}]`,
			func() map[string]interface{} {
				d := authDoc(sqnNext)
				d["sequenceNumber"].(map[string]interface{})["sqnScheme"] = "GENERAL"
				return d
			}(),
		},
		"move and copy": {
			authDoc(sqnRead),
			`[{"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
			  {"op":"copy","from":"/sequenceNumber/sqn","path":"/lastSqn"},
			  {"op":"move","from":"/authenticationMethod","path":"/method"},
			  {"op":"test","path":"/method","value":"5G_AKA"}]`,
			map[string]interface{}{
				"ueId":           authTestUeId,
				"method":         "5G_AKA",
				"lastSqn":        sqnRead,
				"sequenceNumber": map[string]interface{}{"sqn": sqnRead},
			},
		},
		"array positions": {
			func() map[string]interface{} {
				d := authDoc(sqnRead)
				d["list"] = []interface{}{"a", "b"}
				return d
			}(),
			`[{"op":"test","path":"/list/1","value":"b"},
			  {"op":"add","path":"/list/0","value":"z"},
			  {"op":"remove","path":"/list/2"},
			  {"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
			  {"op":"replace","path":"/sequenceNumber/sqn","value":"` + sqnNext + `"}]`,
			func() map[string]interface{} {
				d := authDoc(sqnNext)
				d["list"] = []interface{}{"z", "a"}
				return d
			}(),
		},
		"test after the SQN was modified compares the modified value": {
			authDoc(sqnRead),
			`[{"op":"replace","path":"/sequenceNumber/sqn","value":"` + sqnNext + `"},
			  {"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnNext + `"}]`,
			authDoc(sqnNext),
		},
	} {
		t.Run(name, func(t *testing.T) {
			db, p := newDb(tc.doc)
			w := modifyAuth(p, "", authTestUeId, parsePatch(t, tc.patch))
			require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
			require.Equal(t, tc.want, db.doc)
			// The write is conditional on the SQN that was read, not on the tested value.
			require.Equal(t, sqnRead, db.replaceFilter["sequenceNumber.sqn"])
		})
	}

	// A failing item leaves the document untouched.
	for name, tc := range map[string]struct {
		doc         map[string]interface{}
		patch       string
		path, index string // "": the patch does not apply and the original error is returned
	}{
		"test before the SQN was modified sees the modified value": {
			authDoc(sqnRead),
			`[{"op":"replace","path":"/sequenceNumber/sqn","value":"` + sqnNext + `"},
			  {"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"}]`,
			sqnPath, "1",
		},
		"another test fails": {
			authDoc(sqnRead),
			`[{"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
			  {"op":"test","path":"/authenticationMethod","value":"EAP_AKA_PRIME"},
			  {"op":"replace","path":"/sequenceNumber/sqn","value":"` + sqnNext + `"}]`,
			"/authenticationMethod", "1",
		},
		"sequence number without an SQN": {
			map[string]interface{}{"ueId": authTestUeId, "sequenceNumber": map[string]interface{}{}},
			conditionalPatch,
			sqnPath, "0",
		},
		"path does not exist": {
			authDoc(sqnRead),
			`[{"op":"test","path":"/sequenceNumber/sqn","value":"` + sqnRead + `"},
			  {"op":"replace","path":"/missing/x","value":1}]`,
			"", "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			db, p := newDb(tc.doc)
			before := copyDoc(t, tc.doc)
			w := modifyAuth(p, "", authTestUeId, parsePatch(t, tc.patch))
			if tc.path == "" {
				require.Equal(t, http.StatusInternalServerError, w.Code, w.Body.String())
				var pd models.ProblemDetails
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &pd))
				require.Equal(t, "MODIFY_NOT_ALLOWED", pd.Cause)
			} else {
				requireTestFailed(t, w, tc.path, tc.index)
			}
			require.Equal(t, before, db.doc)
			require.Nil(t, db.replaceFilter, "nothing may be written")
		})
	}

	// Everything but a "test" of exactly /sequenceNumber/sqn takes the original path, untouched.
	for name, raw := range map[string]string{
		"no test":            unconditionalPatch,
		"test on other path": `[{"op":"test","path":"/authenticationMethod","value":"5G_AKA"}]`,
		"SQN-like path":      `[{"op":"test","path":"/sequenceNumberX/sqn","value":"` + sqnRead + `"}]`,
		"below the SQN":      `[{"op":"test","path":"/sequenceNumber/sqn/x","value":"` + sqnRead + `"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			db, p := newDb(authDoc(sqnRead))
			patch := parsePatch(t, raw)
			w := modifyAuth(p, "", authTestUeId, patch)
			require.Equal(t, http.StatusNoContent, w.Code)
			require.Equal(t, patch, db.plain)
			require.Nil(t, db.replaceFilter)
		})
	}
}

// Set up before any test runs: notifications are sent from goroutines that may outlive their test
// and that read this map.
func init() {
	if udrSelf := udr_context.GetSelf(); udrSelf.SubscriptionDataSubscriptions == nil {
		udrSelf.SubscriptionDataSubscriptions = make(map[string]*udr_context.SubscriptionDataSubscriptionRecord)
	}
}

// Subscribers are notified of an applied conditional patch, with the documents before and after
// it, but not of a rejected one.
func TestModifyAuthenticationProcedure_Notification(t *testing.T) {
	const ueId = "imsi-208930000001464" // not used by other tests, whose notifications may still be in flight
	notified := make(chan models.Udr_DR_DataChangeNotify, 2)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body models.Udr_DR_DataChangeNotify
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode notification: %v", err)
		}
		notified <- body
		w.WriteHeader(http.StatusNoContent)
	}))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	defer server.Close()

	udrSelf := udr_context.GetSelf()
	subsId := udrSelf.CreateSubscriptionDataSubscription(&models.Udr_DR_SubscriptionDataSubscriptions{
		UeId:              ueId,
		CallbackReference: server.URL,
	}, udr_context.SubscriptionCallbackTarget{})
	defer udrSelf.DeleteSubscriptionDataSubscription(subsId)

	patch := parsePatch(t, conditionalPatch)
	db := &memAuthDb{t: t, doc: authDoc(sqnOther)}
	db.doc["ueId"] = ueId
	modifyAuth(&Processor{DbConnector: db}, "", ueId, patch)
	select {
	case <-notified:
		t.Fatal("notified of a rejected patch")
	case <-time.After(200 * time.Millisecond):
	}

	db.doc["sequenceNumber"] = map[string]interface{}{"sqn": sqnRead}
	modifyAuth(&Processor{DbConnector: db}, "", ueId, patch)
	select {
	case body := <-notified:
		require.Equal(t, ueId, body.UeId)
		require.Len(t, body.NotifyItems, 1)
		require.Len(t, body.NotifyItems[0].Changes, 1, "the test is not a change")
		change := body.NotifyItems[0].Changes[0]
		require.Equal(t, "/sequenceNumber", change.Path)
		origValue, _ := change.OrigValue.(map[string]interface{})
		newValue, _ := change.NewValue.(map[string]interface{})
		require.Equal(t, map[string]interface{}{"sqn": sqnRead}, origValue["sequenceNumber"])
		require.Equal(t, map[string]interface{}{"sqn": sqnNext}, newValue["sequenceNumber"])
	case <-time.After(5 * time.Second):
		t.Fatal("not notified of an applied patch")
	}
}

// setupAuthMongo runs only against the MongoDB named by UDR_TEST_MONGODB_URI, so that the tests
// never write to a MongoDB that happens to listen on the default port.
func setupAuthMongo(t *testing.T) *Processor {
	t.Helper()
	uri := os.Getenv("UDR_TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("UDR_TEST_MONGODB_URI is not set")
	}
	require.NoError(t, mongoapi.SetMongoDB(authTestDb, uri))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, mongoapi.Client.Ping(ctx, nil))
	t.Cleanup(func() { require.NoError(t, mongoapi.Drop(authTestColl)) })
	return &Processor{DbConnector: mongodb.NewMongoDbConnector(&factory.Mongodb{Name: authTestDb, Url: uri})}
}

func putAuthSubs(t *testing.T, sqn string) {
	t.Helper()
	_, err := mongoapi.RestfulAPIPutOne(authTestColl, bson.M{"ueId": authTestUeId}, authDoc(sqn))
	require.NoError(t, err)
}

func getAuthSubs(t *testing.T) map[string]interface{} {
	t.Helper()
	doc, err := mongoapi.RestfulAPIGetOne(authTestColl, bson.M{"ueId": authTestUeId})
	require.NoError(t, err)
	return doc
}

func TestModifyAuthenticationProcedure_MongoDB(t *testing.T) {
	p := setupAuthMongo(t)
	patch := parsePatch(t, conditionalPatch)

	for name, raw := range map[string]string{"test matches": conditionalPatch, "no test": unconditionalPatch} {
		t.Run(name, func(t *testing.T) {
			putAuthSubs(t, sqnRead)
			w := modifyAuth(p, authTestColl, authTestUeId, parsePatch(t, raw))
			require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
			require.Equal(t, authDoc(sqnNext), getAuthSubs(t))
		})
	}
	t.Run("test does not match", func(t *testing.T) {
		putAuthSubs(t, sqnOther)
		requireTestFailed(t, modifyAuth(p, authTestColl, authTestUeId, patch), sqnPath, "0")
		require.Equal(t, authDoc(sqnOther), getAuthSubs(t))
	})
	t.Run("SQN changed between read and write", func(t *testing.T) {
		putAuthSubs(t, sqnRead)
		wrapped := &afterReadDb{DbConnector: p.DbConnector, afterRead: func() { putAuthSubs(t, sqnOther) }}
		requireTestFailed(t, modifyAuth(&Processor{DbConnector: wrapped}, authTestColl, authTestUeId, patch), sqnPath, "0")
		require.Equal(t, authDoc(sqnOther), getAuthSubs(t))
	})
	t.Run("document deleted between read and write", func(t *testing.T) {
		putAuthSubs(t, sqnRead)
		wrapped := &afterReadDb{DbConnector: p.DbConnector, afterRead: func() {
			require.NoError(t, mongoapi.RestfulAPIDeleteOne(authTestColl, bson.M{"ueId": authTestUeId}))
		}}
		requireNotFound(t, modifyAuth(&Processor{DbConnector: wrapped}, authTestColl, authTestUeId, patch))
		require.Nil(t, getAuthSubs(t))
	})
}

// free5gc/free5gc#1463: of concurrent updates based on the same SQN, exactly one may succeed.
func TestModifyAuthenticationProcedure_MongoDBConcurrent(t *testing.T) {
	p := setupAuthMongo(t)
	patch := parsePatch(t, conditionalPatch)
	const requests = 8

	for round := 0; round < 100; round++ {
		putAuthSubs(t, sqnRead)
		var responses [requests]*httptest.ResponseRecorder
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range responses {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				responses[i] = modifyAuth(p, authTestColl, authTestUeId, patch)
			}()
		}
		close(start)
		wg.Wait()

		succeeded := 0
		for _, w := range responses {
			if w.Code == http.StatusNoContent {
				succeeded++
				continue
			}
			requireTestFailed(t, w, sqnPath, "0")
		}
		require.Equal(t, 1, succeeded, "round %d", round)
		require.Equal(t, authDoc(sqnNext), getAuthSubs(t))
	}
}
