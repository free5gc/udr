package sbi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang/mock/gomock"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/free5gc/openapi/models"
	udr_context "github.com/free5gc/udr/internal/context"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/db/mocks"
	"github.com/free5gc/udr/internal/db/mongodb"
	"github.com/free5gc/udr/internal/db/postgresql"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/sbi/processor"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/factory"
	util_logger "github.com/free5gc/util/logger"
	"github.com/free5gc/util/mongoapi"
)

type testdata struct {
	influId string
	supi    string
}

func setupHttpServer(t *testing.T, databases ...db.UdrDbOperation) *gin.Engine {
	router := util_logger.NewGinWithLogrus(logger.GinLog)
	dataRepositoryGroup := router.Group(factory.UdrDrResUriPrefix)
	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	udr := NewMockUDR(ctrl)
	factory.UdrConfig = &factory.Config{
		Configuration: &factory.Configuration{
			DbConnectorType: "mongodb",
			Mongodb:         &factory.Mongodb{},
			Sbi: &factory.Sbi{
				BindingIPv4: "127.0.0.1",
				Port:        8000,
			},
		},
	}
	udr.EXPECT().
		Config().
		Return(factory.UdrConfig).
		AnyTimes()

	var database db.UdrDbOperation
	if len(databases) != 0 {
		database = databases[0]
	} else {
		mock := mocks.NewMockUdrDbOperation(ctrl)
		mock.EXPECT().ListInfluenceData(gomock.Any(), db.InfluenceDataQuery{}).Return([]db.Document{}, nil).AnyTimes()
		database = mock
	}
	processor := processor.NewProcessor(udr, database)
	udr.EXPECT().Processor().Return(processor).AnyTimes()

	s := NewServer(udr, "")
	dataRepositoryRoutes := s.getDataRepositoryRoutes()
	AddService(dataRepositoryGroup, dataRepositoryRoutes)
	return router
}

func getUri(t *testing.T, server *gin.Engine, baseUri, extUri string) *httptest.ResponseRecorder {
	reqUri := baseUri + extUri
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, reqUri, nil)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)
	return rsp
}

func getInfluData(supi string) *models.Udr_DR_TrafficInfluData {
	return &models.Udr_DR_TrafficInfluData{
		Dnn: "internet",
		Snssai: &models.Snssai{
			Sst: 1, Sd: "010203",
		},
		Supi: supi,
		TrafficFilters: []models.Nef_FlowInfo{{
			FlowId:           1,
			FlowDescriptions: []string{"permit out ip from 60.60.0.1 8080 to any"},
		}},
		TrafficRoutes: []models.RouteToLocation{{
			Dnai: "edge1", RouteProfId: "1",
		}, {
			Dnai: "edge2", RouteProfId: "2",
		}},
		NwAreaInfo: &models.Pcf_BDTPolCtrl_NetworkAreaInfo{
			Tais: []models.Tai{{
				PlmnId: &models.PlmnId{
					Mcc: "208", Mnc: "93",
				},
				Tac: "1",
			}},
		},
	}
}

func postPutInfluData(
	t *testing.T, server *gin.Engine, method string, baseUri, extUri string, influData *models.Udr_DR_TrafficInfluData,
) (
	*httptest.ResponseRecorder, []byte,
) {
	reqUri := baseUri + extUri
	bjson, err := json.Marshal(influData)
	require.Nil(t, err)
	reqBody := bytes.NewReader(bjson)
	req, err := http.NewRequestWithContext(context.Background(), method, reqUri, reqBody)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)
	return rsp, bjson
}

func postInfluData(
	t *testing.T, server *gin.Engine, baseUri, extUri string, influData *models.Udr_DR_TrafficInfluData,
) (
	*httptest.ResponseRecorder, []byte,
) {
	return postPutInfluData(t, server, http.MethodPost, baseUri, extUri, influData)
}

func putInfluData(t *testing.T, server *gin.Engine, baseUri, extUri string, influData *models.Udr_DR_TrafficInfluData) (
	*httptest.ResponseRecorder, []byte,
) {
	return postPutInfluData(t, server, http.MethodPut, baseUri, extUri, influData)
}

func delUri(t *testing.T, server *gin.Engine, baseUri, extUri string) *httptest.ResponseRecorder {
	reqUri := baseUri + extUri
	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, reqUri, nil)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)
	return rsp
}

func TestUDR_Root(t *testing.T) {
	server := setupHttpServer(t)
	reqUri := factory.UdrDrResUriPrefix + "/"

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, reqUri, nil)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)

	t.Run("UDR Root", func(t *testing.T) {
		require.Equal(t, http.StatusNotImplemented, rsp.Code)
		require.Equal(t, "Hello World!", rsp.Body.String())
	})
}

func TestUDR_GetSubs2Notify_GetBeforeCreateingOne(t *testing.T) {
	server := setupHttpServer(t)
	reqUri := factory.UdrDrResUriPrefix + "/application-data/influenceData/subs-to-notify?dnn=internet"

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, reqUri, nil)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)

	t.Run("UDR subs-to-notify Get before Create, dnn==internet", func(t *testing.T) {
		require.Equal(t, http.StatusOK, rsp.Code)
		require.Equal(t, "null", rsp.Body.String())
	})
}

func TestUDR_GetSubs2Notify_CreateThenGet(t *testing.T) {
	server := setupHttpServer(t)
	baseUri := factory.UdrDrResUriPrefix + "/application-data/influenceData/subs-to-notify"
	reqUri := baseUri

	test := models.Udr_DR_TrafficInfluSub{
		Dnns: []string{"internet", "outernet"},
		Snssais: []models.Snssai{{
			Sst: 1, Sd: "010203",
		}, {
			Sst: 1, Sd: "112233",
		}},
		NotificationUri: "http://127.0.0.1/notifyMePlease",
	}
	bjson, err := json.Marshal(test)
	require.Nil(t, err)
	reqBody := bytes.NewReader(bjson)

	test.NotificationUri = ""
	bjson_bad, err := json.Marshal(test)
	require.Nil(t, err)
	reqBody_bad := bytes.NewReader(bjson_bad)

	// Create one - w/o the mandatory NotificationUri:
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, reqUri, reqBody_bad)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)
	t.Run("UDR subs-to-notify CreateThenGet - Create w/o mandatory notificationUri", func(t *testing.T) {
		require.Equal(t, http.StatusBadRequest, rsp.Code)
	})

	// Create one - normal
	req, err = http.NewRequestWithContext(context.Background(), http.MethodPost, reqUri, reqBody)
	require.Nil(t, err)
	rsp = httptest.NewRecorder()
	server.ServeHTTP(rsp, req)
	// Linter complains not closing response body even tried to close,
	// ==> remove the comments manually to test if location header is there.
	// location := rsp.Result().Header.Get("Location")
	// err = rsp.Result().Body.Close()
	// require.Nil(t, err)
	// require.NotNil(t, location)
	// t.Log("location:", location)
	t.Run("UDR subs-to-notify CreateThenGet - Create normal case", func(t *testing.T) {
		require.Equal(t, http.StatusCreated, rsp.Code)
		require.Equal(t, string(bjson), rsp.Body.String())
		// require.True(t, strings.Contains(location, baseUri+"/"))
		// require.True(t, strings.HasPrefix(location, udr_context.GetSelf().GetIPv4Uri()+baseUri+"/"))
	})

	// Get success
	rsp = getUri(t, server, baseUri, "?dnn=internet")
	t.Run("UDR subs-to-notify CreateThenGet - get", func(t *testing.T) {
		require.Equal(t, http.StatusOK, rsp.Code)
		require.Equal(t, "["+string(bjson)+"]", rsp.Body.String())
	})

	// Get without a filter
	rsp = getUri(t, server, baseUri, "")
	t.Run("UDR subs-to-notify CreateThenGet - get w/o a filter", func(t *testing.T) {
		require.Equal(t, http.StatusBadRequest, rsp.Code)
	})

	// Get a non-exist DNN
	rsp = getUri(t, server, baseUri, "?dnn=ThisIsABadDNN")
	t.Run("UDR subs-to-notify CreateThenGet - get bad DNN", func(t *testing.T) {
		require.Equal(t, http.StatusOK, rsp.Code)
		require.Equal(t, "null", rsp.Body.String())
	})
}

func TestUDR_InfluData_GetBeforeCreateing(t *testing.T) {
	server := setupHttpServer(t)
	reqUri := factory.UdrDrResUriPrefix + "/application-data/influenceData"

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, reqUri, nil)
	require.Nil(t, err)
	rsp := httptest.NewRecorder()
	server.ServeHTTP(rsp, req)

	t.Run("UDR influ-data Get before Create",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, "[]", rsp.Body.String())
		})
}

func TestUDR_InfluData_CreateThenGet(t *testing.T) {
	// PUT, PATCH, DELETE
	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)
	database := mocks.NewMockUdrDbOperation(ctrl)
	documents := make(map[string]db.Document)
	database.EXPECT().GetInfluenceData(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, id string) (db.Document, error) {
			if data, ok := documents[id]; ok {
				return util.ToDocument(data), nil
			}
			return nil, db.ErrNotFound
		}).AnyTimes()
	database.EXPECT().PutInfluenceData(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, id string, data db.Document) (bool, error) {
			_, existed := documents[id]
			documents[id] = util.ToDocument(data)
			return existed, nil
		}).AnyTimes()
	database.EXPECT().DeleteInfluenceData(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, id string) error { delete(documents, id); return nil }).AnyTimes()
	database.EXPECT().ListInfluenceData(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, q db.InfluenceDataQuery) ([]db.Document, error) {
			result := []db.Document{}
			// This API sequence only issues DNN and unfiltered queries. Database
			// filter behavior is covered separately by the contract suite.
			if len(q.Dnns) == 0 {
				return result, nil
			}
			for _, data := range documents {
				if data["dnn"] == q.Dnns[0] {
					result = append(result, util.ToDocument(data))
				}
			}
			return result, nil
		}).AnyTimes()
	server := setupHttpServer(t, database)
	baseUri := factory.UdrDrResUriPrefix + "/application-data/influenceData"
	td1 := testdata{"/influenceId0001", "imsi-208930000000001"}
	td2 := testdata{"/influenceId0002", "imsi-208930000000002"}

	// Create one - bad method (POST not allowed)
	influData := getInfluData(td1.supi)
	rsp, _ := postInfluData(t, server, baseUri, td1.influId, influData)
	t.Run("UDR influ-data CreateThenGet - Create one - bad method",
		func(t *testing.T) {
			require.Equal(t, http.StatusMethodNotAllowed, rsp.Code)
		})

	// Create one - normal
	influData = getInfluData(td1.supi)
	rsp, bjson := putInfluData(t, server, baseUri, td1.influId, influData)
	t.Run("UDR influ-data CreateThenGet - Create normal case",
		func(t *testing.T) {
			require.Equal(t, http.StatusCreated, rsp.Code)
			require.Equal(t, string(bjson), rsp.Body.String())
		})

	// Create one - update existing one with identical data
	influData = getInfluData(td1.supi)
	rsp, bjson = putInfluData(t, server, baseUri, td1.influId, influData)
	t.Run("UDR influ-data CreateThenGet - Create - update existing one-identical data",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, string(bjson), rsp.Body.String())
		})

	// Create one - update existing one with some difference
	influData = getInfluData(td1.supi)
	influData.Snssai.Sst = 2
	rsp, bjson = putInfluData(t, server, baseUri, td1.influId, influData)
	t.Run("UDR influ-data CreateThenGet - Create - update existing one-with some difference",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, string(bjson), rsp.Body.String())
		})

	// Note: NOT WORING
	// Patch - update existing one with some difference
	// influData = &models.Udr_DR_TrafficInfluData{
	// 	Snssai: &models.Snssai{
	// 		Sst: 1, Sd: "995995",
	// 	}}
	// bjson, err = json.Marshal(influData)
	// require.Nil(t, err)
	// reqBody = bytes.NewReader(bjson)
	// req, err = http.NewRequestWithContext(context.Background(), http.MethodPatch, reqUri, reqBody)
	// require.Nil(t, err)
	// rsp = httptest.NewRecorder()
	// server.ServeHTTP(rsp, req)
	// t.Run("UDR influ-data CreateThenGet - Patch - update existing one-with some difference",
	// 	func(t *testing.T) {
	// 		require.Equal(t, http.StatusNoContent, rsp.Code)
	// 		require.Equal(t, string(bjson), rsp.Body.String())
	// 	})

	// Get success
	rsp = getUri(t, server, baseUri, "?dnns="+influData.Dnn)
	testRsp := []models.Udr_DR_TrafficInfluData{}
	err := json.Unmarshal(rsp.Body.Bytes(), &testRsp)
	require.Nil(t, err)
	t.Run("UDR influ-data CreateThenGet - get",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, influData.Dnn, testRsp[0].Dnn)
			require.Equal(t, influData.Snssai, testRsp[0].Snssai)
			// ResUri differs here
		})

	// Create with td2 - normal
	influData = getInfluData(td2.supi)
	rsp, bjson = putInfluData(t, server, baseUri, td2.influId, influData)
	t.Run("UDR influ-data CreateThenGet - Create normal case",
		func(t *testing.T) {
			require.Equal(t, http.StatusCreated, rsp.Code)
			require.Equal(t, string(bjson), rsp.Body.String())
		})

	// Get - 2 influencesIds
	rsp = getUri(t, server, baseUri, "?dnns="+influData.Dnn)
	err = json.Unmarshal(rsp.Body.Bytes(), &testRsp)
	t.Log(rsp.Body.String())
	require.Nil(t, err)
	t.Run("UDR influ-data CreateThenGet - get - 2 influData",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, 2, len(testRsp))
		})

	// Get a non-exist Supi
	rsp = getUri(t, server, baseUri, "?Supi=BadSupi")
	err = json.Unmarshal(rsp.Body.Bytes(), &testRsp)
	require.Nil(t, err)
	t.Run("UDR influ-data CreateThenGet - Bad DNN",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			// expect zero influData
			require.Equal(t, 0, len(testRsp))
		})

	// Delete td2
	reqUri := baseUri + td2.influId
	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, reqUri, nil)
	require.Nil(t, err)
	rsp = httptest.NewRecorder()
	server.ServeHTTP(rsp, req)
	t.Run("UDR influ-data CreateThenGet - Delete td2",
		func(t *testing.T) {
			require.Equal(t, http.StatusNoContent, rsp.Code)
		})

	// Get - 1 influenceId left
	rsp = getUri(t, server, baseUri, "?dnns="+influData.Dnn)
	err = json.Unmarshal(rsp.Body.Bytes(), &testRsp)
	t.Log(rsp.Body.String())
	require.Nil(t, err)
	t.Run("UDR influ-data CreateThenGet - get - 1 influData left",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, 1, len(testRsp))
		})

	// Delete td1
	rsp = delUri(t, server, baseUri, td1.influId)
	t.Run("UDR influ-data CreateThenGet - Delete td1",
		func(t *testing.T) {
			require.Equal(t, http.StatusNoContent, rsp.Code)
		})

	// Get without a filter - 0 influenceId
	rsp = getUri(t, server, baseUri, "?dnns="+influData.Dnn)
	err = json.Unmarshal(rsp.Body.Bytes(), &testRsp)
	t.Log(rsp.Body.String())
	require.Nil(t, err)
	t.Run("UDR influ-data CreateThenGet - get - all influData deleted",
		func(t *testing.T) {
			require.Equal(t, http.StatusOK, rsp.Code)
			require.Equal(t, 0, len(testRsp))
		})
}

func TestUDR_SMPolicyKeys(t *testing.T) {
	const supi = "imsi-snssai-key-test"
	query := url.Values{"snssai": {`{"sst":222,"sd":"00007b"}`}, "dnn": {"default"}}
	uri := factory.UdrDrResUriPrefix + "/policy-data/ues/" + supi + "/sm-data?" + query.Encode()
	entry := models.Udr_DR_SmPolicySnssaiData{
		Snssai:          &models.Snssai{Sst: 222, Sd: "00007B"},
		SmPolicyDnnData: map[string]models.Udr_DR_SmPolicyDnnData{"default": {Dnn: "default", GbrDl: "100 Mbps"}},
	}
	for _, tc := range []struct {
		name, key string
		alias     bool
		conflict  bool
		missing   bool
		status    int
	}{
		{name: "standard", key: "222-00007b", status: http.StatusOK},
		{name: "legacy decimal", key: "22200007b", status: http.StatusOK},
		{name: "legacy hex", key: "de00007b", status: http.StatusOK},
		{name: "entry identity", key: "1-010203", status: http.StatusOK},
		{name: "duplicate", key: "de00007b", alias: true, status: http.StatusOK},
		{name: "conflict", key: "de00007b", alias: true, conflict: true, status: http.StatusInternalServerError},
		{name: "missing snssai", key: "old", missing: true, status: http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := map[string]models.Udr_DR_SmPolicySnssaiData{tc.key: entry}
			if tc.alias {
				alias := entry
				alias.Snssai = &models.Snssai{Sst: 222, Sd: "00007b"}
				if tc.conflict {
					alias.UeSliceMbr = &models.SliceMbr{Downlink: "1 Gbps"}
				}
				entries["222-00007b"] = alias
			}
			if tc.missing {
				entries[tc.key] = models.Udr_DR_SmPolicySnssaiData{}
			}
			ctrl := gomock.NewController(t)
			t.Cleanup(ctrl.Finish)
			database := mocks.NewMockUdrDbOperation(ctrl)
			stored := util.ToDocument(map[string]interface{}{"ueId": supi, "smPolicySnssaiData": entries})
			database.EXPECT().GetUeSmPolicyDataIgnoreCase(gomock.Any(), supi).Return(stored, nil)
			if tc.status == http.StatusOK {
				database.EXPECT().ListUsageMonData(gomock.Any(), supi).Return([]db.Document{}, nil)
			}
			server := setupHttpServer(t, database)
			rsp := getUri(t, server, uri, "")
			require.Equal(t, tc.status, rsp.Code, rsp.Body.String())
			if tc.status == http.StatusOK {
				var got models.Udr_DR_SmPolicyData
				require.NoError(t, json.Unmarshal(rsp.Body.Bytes(), &got))
				require.Len(t, got.SmPolicySnssaiData, 1)
				result := got.SmPolicySnssaiData["222-00007b"]
				require.Equal(t, entry.SmPolicyDnnData, result.SmPolicyDnnData)
				if !tc.alias {
					require.Equal(t, entry.Snssai, result.Snssai)
				}
				data, ok := stored["smPolicySnssaiData"].(map[string]interface{})
				require.True(t, ok)
				require.Contains(t, data, tc.key)
			}
		})
	}
}

// Cancel at the boundary between a real write and the notification read.
type cancelAfterPut struct {
	db.UdrDbOperation
	cancel context.CancelFunc
}

func (d *cancelAfterPut) PutUeOperatorSpecificData(ctx context.Context, ueId string, data db.Document) error {
	err := d.UdrDbOperation.PutUeOperatorSpecificData(ctx, ueId, data)
	if err == nil && d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	return err
}

func TestUDR_PolicyNotifications(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping testing in short mode")
	}
	const ue = "imsi-001010000000091"
	// Seed the provisioned data that has no public PUT route.
	fixtures := []struct {
		collection, table, body string
	}{
		{
			"policyData.ues.smData", "policy_ue_sm_data",
			`{"smPolicySnssaiData":{"1-010203":{"snssai":{"sst":1,"sd":"010203"}}}}`,
		},
		{
			"subscriptionData.authenticationData.authenticationSubscription", "subscription_authentication",
			`{"authenticationMethod":"5G_AKA"}`,
		},
		{"subscriptionData.contextData.amf3gppAccess", "subscription_amf_3gpp_registration", `{"purgeFlag":false}`},
		{"subscriptionData.contextData.amfNon3gppAccess", "subscription_amf_non_3gpp_registration", `{"purgeFlag":false}`},
		{"subscriptionData.operatorSpecificData", "subscription_operator_specific_data", `{}`},
		{"subscriptionData.ppData", "subscription_pp_data", `{}`},
	}
	t.Run("MongoDB", func(t *testing.T) {
		mongoURL := os.Getenv("MONGODB_URL")
		if mongoURL == "" {
			t.Skip("set MONGODB_URL to run MongoDB API tests")
		}
		name := "udr_api_" + uuid.NewString()
		store, err := mongodb.NewUdr(t.Context(), &factory.Mongodb{Name: name, Url: mongoURL})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close(context.Background())) })
		database := mongoapi.Client.Database(name)
		t.Cleanup(func() { require.NoError(t, database.Drop(context.Background())) })
		for _, fixture := range fixtures {
			var data bson.M
			require.NoError(t, json.Unmarshal([]byte(fixture.body), &data))
			data["ueId"] = ue
			_, err = database.Collection(fixture.collection).InsertOne(t.Context(), data)
			require.NoError(t, err)
		}
		testPolicyNotifications(t, store)
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		dsn := os.Getenv("POSTGRESQL_DSN")
		if dsn == "" {
			t.Skip("set POSTGRESQL_DSN to run PostgreSQL API tests")
		}
		ctx := t.Context()
		conn, err := pgx.Connect(ctx, dsn)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, conn.Close(context.Background())) })
		schema := "udr_api_" + uuid.NewString()
		name := pgx.Identifier{schema}.Sanitize()
		_, err = conn.Exec(ctx, "CREATE SCHEMA "+name)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, dropErr := conn.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE")
			require.NoError(t, dropErr)
		})
		migration, err := os.ReadFile("../db/postgresql/migrations/001_init.sql")
		require.NoError(t, err)
		_, err = conn.Exec(ctx, "SET search_path TO "+name+";"+string(migration))
		require.NoError(t, err)
		for _, fixture := range fixtures {
			_, err = conn.Exec(ctx, "INSERT INTO "+pgx.Identifier{fixture.table}.Sanitize()+
				" (doc) VALUES ($1::jsonb || jsonb_build_object('ueId', $2::text))", fixture.body, ue)
			require.NoError(t, err)
		}
		store, err := postgresql.NewUdr(ctx, &factory.Postgresql{Dsn: dsn, Schema: schema})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close(context.Background())) })
		testPolicyNotifications(t, store)
	})
}

// Expected payloads follow TS 29.519 5.4.2.10 notes 2-4 and 5.4.2.11.
func testPolicyNotifications(t *testing.T, store db.UdrDbOperation) {
	database := &cancelAfterPut{UdrDbOperation: store}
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
	originalScheme, originalAddress, originalPort := self.UriScheme, self.RegisterIPv4, self.SBIPort
	self.UriScheme, self.RegisterIPv4, self.SBIPort = models.UriScheme_HTTP, "127.0.0.1", 8000
	t.Cleanup(func() {
		self.UriScheme, self.RegisterIPv4, self.SBIPort = originalScheme, originalAddress, originalPort
	})
	type callback struct {
		path string
		body []byte
	}
	received := make(chan callback, 64)
	callbackServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode callback: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- callback{path: r.URL.Path, body: body}
		w.WriteHeader(http.StatusNoContent)
	}))
	callbackServer.Config.Protocols = new(http.Protocols)
	callbackServer.Config.Protocols.SetUnencryptedHTTP2(true)
	callbackServer.Start()
	defer callbackServer.Close()
	router := setupHttpServer(t, database)
	requestCtx := t.Context()
	send := func(t *testing.T, method, uri, body string, status int) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(requestCtx, method, uri, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.Equal(t, status, w.Code, w.Body.String())
		return w
	}
	const ue = "imsi-001010000000091"
	const prefix = factory.UdrDrResUriPrefix
	const operator = prefix + "/policy-data/ues/" + ue + "/operator-specific-data"
	const policy = prefix + "/policy-data/ues/" + ue + "/ue-policy-set"
	resourceURI := self.GetIPv4GroupUri(udr_context.NUDR_DR) + "/policy-data/ues/" + ue + "/operator-specific-data"
	t.Run("PFD URI identity", func(t *testing.T) {
		const uri = prefix + "/application-data/pfds/app1"
		const body = `{"applicationId":"app2","pfds":[{"pfdId":"one","domainNames":["example.org"]}]}`
		for _, status := range []int{http.StatusCreated, http.StatusOK} {
			w := send(t, http.MethodPut, uri, body, status)
			if status == http.StatusCreated {
				location := self.GetIPv4GroupUri(udr_context.NUDR_DR) + "/application-data/pfds/app1"
				require.Equal(t, location, w.Header().Get("Location"))
			}
			require.Contains(t, w.Body.String(), `"applicationId":"app1"`)
		}
		list, err := store.ListPfds(t.Context())
		require.NoError(t, err)
		require.Len(t, list, 1)
		require.Equal(t, "app1", list[0]["applicationId"])
	})
	t.Run("subscription lookup key", func(t *testing.T) {
		previous := self.SubscriptionDataSubscriptions
		previousID := self.SubscriptionDataSubscriptionIDGenerator
		self.SubscriptionDataSubscriptions = make(map[string]*udr_context.SubscriptionDataSubscriptionRecord)
		t.Cleanup(func() {
			self.SubscriptionDataSubscriptions = previous
			self.SubscriptionDataSubscriptionIDGenerator = previousID
		})
		id := self.CreateSubscriptionDataSubscription(&models.Udr_DR_SubscriptionDataSubscriptions{
			UeId: ue, CallbackReference: callbackServer.URL + "/unexpected",
		}, udr_context.SubscriptionCallbackTarget{})
		defer self.DeleteSubscriptionDataSubscription(id)
		for _, path := range []string{
			"/context-data/amf-3gpp-access", "/context-data/amf-non-3gpp-access",
			"/authentication-data/authentication-subscription", "/operator-specific-data", "/pp-data",
		} {
			t.Run(path, func(t *testing.T) {
				uri := prefix + "/subscription-data/" + ue + path
				before := send(t, http.MethodGet, uri, "", http.StatusOK)
				w := send(t, http.MethodPatch, uri,
					`[{"op":"replace","path":"/ueId","value":"imsi-001010000000092"}]`, http.StatusForbidden)
				require.Equal(t, "application/problem+json", w.Header().Get("Content-Type"))
				var pd models.ProblemDetails
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &pd))
				require.Equal(t, "MODIFICATION_NOT_ALLOWED", pd.Cause)
				require.Len(t, pd.InvalidParams, 1)
				require.Equal(t, "/ueId", pd.InvalidParams[0].Param)
				after := send(t, http.MethodGet, uri, "", http.StatusOK)
				require.JSONEq(t, before.Body.String(), after.Body.String())
			})
		}
		select {
		case event := <-received:
			t.Fatalf("unexpected callback %s", event.path)
		case <-time.After(100 * time.Millisecond):
		}
	})
	request := func(method, uri, body string, status int) *httptest.ResponseRecorder {
		return send(t, method, uri, body, status)
	}
	request(http.MethodPut, operator, `{"private":{"dataType":"string","value":"one"},`+
		`"public":{"dataType":"string","value":"one"}}`, http.StatusOK)
	request(http.MethodPut, policy, `{"subscCats":["old"],"pei":"private-imei"}`, http.StatusCreated)

	create := func(name, uri, features, selector string) string {
		body := `{"notificationUri":"` + callbackServer.URL + `/` + name + `","notifId":"` + name +
			`","supportedFeatures":"` + features + `","monitoredResourceUris":["` + uri + `"]` + selector + `}`
		w := request(http.MethodPost, prefix+"/policy-data/subs-to-notify", body, http.StatusCreated)
		return w.Header().Get("Location")
	}
	create("full", operator, "1000", "")
	excludedLocation := create("excluded", operator, "21000",
		`,"excludedResItems":[{"monResourceUri":"`+operator+`","items":["/private"]}]`)
	for _, tc := range []struct {
		field string
		param string
	}{
		{"supportedFeatures", "/supportedFeatures"},
		{"notificationUri", "/notificationUri"},
		{"monitoredResourceUris", "/monitoredResourceUris"},
		{"notifId", "/notifId"},
	} {
		body := map[string]interface{}{
			"notificationUri": callbackServer.URL + "/missing", "notifId": "missing",
			"supportedFeatures": "21000", "monitoredResourceUris": []string{operator},
		}
		delete(body, tc.field)
		data, err := json.Marshal(body)
		require.NoError(t, err)
		for _, method := range []string{http.MethodPost, http.MethodPut} {
			if method == http.MethodPut && tc.field == "supportedFeatures" {
				continue // PUT retains the features negotiated during creation.
			}
			uri := prefix + "/policy-data/subs-to-notify"
			if method == http.MethodPut {
				uri = excludedLocation
			}
			w := request(method, uri, string(data), http.StatusBadRequest)
			var problem models.ProblemDetails
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &problem))
			require.Equal(t, "MANDATORY_IE_MISSING", problem.Cause)
			require.Len(t, problem.InvalidParams, 1)
			require.Equal(t, tc.param, problem.InvalidParams[0].Param)
		}
	}
	create("partial", operator, "200",
		`,"monResItems":[{"monResourceUri":"`+resourceURI+`","items":["/public/value"]}]`)
	create("expired", operator, "1000", `,"expiry":"2000-01-01T00:00:00Z"`)
	create("other-ue", prefix+"/policy-data/ues/imsi-001010000000092/operator-specific-data", "1000", "")
	create("ue-partial", self.GetIPv4GroupUri(udr_context.NUDR_DR)+"/policy-data/ues/"+ue+"/ue-policy-set", "200",
		`,"monResItems":[{"monResourceUri":"`+policy+`","items":["/subscCats"]}]`)

	collect := func(expected map[string]string) {
		for range len(expected) {
			select {
			case event := <-received:
				body, ok := expected[event.path]
				require.True(t, ok, "unexpected callback %s: %s", event.path, event.body)
				require.JSONEq(t, body, string(event.body))
				delete(expected, event.path)
			case <-time.After(3 * time.Second):
				t.Fatalf("missing callbacks: %v", expected)
			}
		}
		select {
		case event := <-received:
			t.Fatalf("unexpected callback %s: %s", event.path, event.body)
		case <-time.After(100 * time.Millisecond):
		}
	}
	for _, tc := range []struct {
		resource, features, selector string
	}{
		{policy, "200", `"monResItems":[{"monResourceUri":"http://another.example` + policy +
			`","items":["/subscCats"]}]`},
		{operator, "21000", `"excludedResItems":[{"monResourceUri":"http://another.example` + operator +
			`","items":["/private"]}]`},
		{policy, "200", `"monResItems":[{"monResourceUri":"` + policy + `?fields=pei","items":["/subscCats"]}]`},
	} {
		body := `{"notificationUri":"` + callbackServer.URL + `/invalid","notifId":"invalid",` +
			`"supportedFeatures":"` + tc.features + `","monitoredResourceUris":["` + tc.resource + `"],` + tc.selector + `}`
		request(http.MethodPost, prefix+"/policy-data/subs-to-notify", body, http.StatusBadRequest)
		request(http.MethodPut, excludedLocation, body, http.StatusBadRequest)
	}
	var cancel context.CancelFunc
	requestCtx, cancel = context.WithCancel(t.Context())
	defer cancel()
	database.cancel = cancel
	request(http.MethodPatch, operator, `[{"op":"replace","path":"/private/value","value":"two"}]`,
		http.StatusNoContent)
	require.ErrorIs(t, requestCtx.Err(), context.Canceled)
	requestCtx = t.Context()
	collect(map[string]string{
		"/full": `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"},` +
			`"public":{"dataType":"string","value":"one"}}}]`,
	})
	w := request(http.MethodGet, operator, "", http.StatusOK)
	require.JSONEq(t, `{"private":{"dataType":"string","value":"two"},`+
		`"public":{"dataType":"string","value":"one"}}`, w.Body.String())

	request(http.MethodPut, operator, `{"private":{"dataType":"string","value":"two"},`+
		`"public":{"dataType":"string","value":"three"}}`, http.StatusOK)
	collect(map[string]string{
		"/full": `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"},` +
			`"public":{"dataType":"string","value":"three"}}}]`,
		"/excluded": `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"},` +
			`"public":{"dataType":"string","value":"three"}}}]`,
		"/partial": `[{"notifId":"partial","reportedFragments":[{"resourceId":"` + resourceURI +
			`","notifItems":[{"item":"/public/value","value":"three"}]}]}]`,
	})
	request(http.MethodPatch, operator, `[{"op":"remove","path":"/public"}]`, http.StatusNoContent)
	collect(map[string]string{
		"/full":     `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"}}}]`,
		"/excluded": `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"}}}]`,
		"/partial": `[{"notifId":"partial","reportedFragments":[{"resourceId":"` + resourceURI +
			`","notifItems":[{"item":"/public/value","value":null}]}]}]`,
	})
	request(http.MethodPut, operator, `{"private":{"dataType":"string","value":"two"}}`, http.StatusOK)
	collect(map[string]string{})
	request(http.MethodPatch, operator, `[{"op":"replace","path":"/missing/value","value":"one"}]`,
		http.StatusForbidden)
	collect(map[string]string{})

	invalid := `{"notificationUri":"` + callbackServer.URL +
		`/invalid","supportedFeatures":"200","monitoredResourceUris":["` + policy +
		`"],"monResItems":[{"monResourceUri":"` + policy + `","items":["/subscCats"]}]}`
	request(http.MethodPost, prefix+"/policy-data/subs-to-notify", invalid, http.StatusBadRequest)
	request(http.MethodPut, excludedLocation, invalid, http.StatusBadRequest)
	request(http.MethodPatch, operator,
		`[{"op":"add","path":"/public","value":{"dataType":"string","value":"four"}}]`, http.StatusNoContent)
	collect(map[string]string{
		"/full": `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"},` +
			`"public":{"dataType":"string","value":"four"}}}]`,
		"/excluded": `[{"opSpecDataMap":{"private":{"dataType":"string","value":"two"},` +
			`"public":{"dataType":"string","value":"four"}}}]`,
		"/partial": `[{"notifId":"partial","reportedFragments":[{"resourceId":"` + resourceURI +
			`","notifItems":[{"item":"/public/value","value":"four"}]}]}]`,
	})
	request(http.MethodPatch, policy, `{"subscCats":["new"]}`, http.StatusNoContent)
	collect(map[string]string{
		"/ue-partial": `[{"notifId":"ue-partial","reportedFragments":[{"resourceId":"` +
			self.GetIPv4GroupUri(udr_context.NUDR_DR) + "/policy-data/ues/" + ue + `/ue-policy-set",` +
			`"notifItems":[{"item":"/subscCats","value":["new"]}]}]}]`,
	})

	const parent = prefix + "/policy-data/ues/" + ue + "/sm-data"
	const child = parent + "/limit-1"
	request(http.MethodPut, child,
		`{"limitId":"limit-1","umLevel":"SESSION_LEVEL","resetTime":"2026-01-01T00:00:00Z"}`, http.StatusOK)
	create("sm-only", parent, "0", "")
	create("usage-only", child, "0", "")
	create("usage-other", parent+"/limit-2", "0", "")
	create("parent-partial", parent, "200",
		`,"monResItems":[{"monResourceUri":"`+parent+`","items":["/umData/other-limit"]}]`)
	request(http.MethodPost, prefix+"/policy-data/subs-to-notify",
		`{"notificationUri":"`+callbackServer.URL+`/mixed","notifId":"mixed","supportedFeatures":"200",`+
			`"monitoredResourceUris":["`+parent+`","`+child+`"],`+
			`"monResItems":[{"monResourceUri":"`+parent+`","items":["/umData/other-limit"]}]}`,
		http.StatusCreated)
	for _, body := range []string{
		`{"limit-1":{"limitId":"limit-2"}}`,
		`{"limit-1":{"limitId":null,"resetTime":"2026-02-01T00:00:00Z"}}`,
		`{"limit-1":{"limitId":"","resetTime":"2026-02-01T00:00:00Z"}}`,
		`{"umData":{"limit-1":{"limitId":"limit-2","umLevel":"SESSION_LEVEL"}}}`,
	} {
		w = request(http.MethodPatch, parent, body, http.StatusForbidden)
		require.Contains(t, w.Body.String(), `"cause":"MODIFICATION_NOT_ALLOWED"`)
		stored, readErr := store.GetUsageMonData(t.Context(), ue, "limit-1")
		require.NoError(t, readErr)
		require.Equal(t, "limit-1", stored["limitId"])
		require.Equal(t, "2026-01-01T00:00:00Z", stored["resetTime"])
		collect(map[string]string{})
	}
	request(http.MethodPatch, parent, `{"limit-1":{"resetTime":"2026-02-01T00:00:00Z"}}`, http.StatusNoContent)
	w = request(http.MethodGet, child, "", http.StatusOK)
	require.JSONEq(t, `{"ueId":"`+ue+`","usageMonId":"limit-1",`+
		`"limitId":"limit-1","umLevel":"SESSION_LEVEL","resetTime":"2026-02-01T00:00:00Z"}`,
		w.Body.String())
	collect(map[string]string{
		"/sm-only": `[{"ueId":"` + ue + `","smPolicyData":{"smPolicySnssaiData":{` +
			`"1-010203":{"snssai":{"sst":1,"sd":"010203"}}},"umData":{"limit-1":{` +
			`"limitId":"limit-1","umLevel":"SESSION_LEVEL","resetTime":"2026-02-01T00:00:00Z"}}}}]`,
		"/usage-only": `[{"ueId":"` + ue + `","usageMonId":"limit-1",` +
			`"usageMonData":{"limitId":"limit-1","umLevel":"SESSION_LEVEL","resetTime":"2026-02-01T00:00:00Z"}}]`,
		"/mixed": `[{"notifId":"mixed","ueId":"` + ue + `","usageMonId":"limit-1",` +
			`"usageMonData":{"limitId":"limit-1","umLevel":"SESSION_LEVEL","resetTime":"2026-02-01T00:00:00Z"}}]`,
	})

	// An empty OperatorSpecificData resource is valid, but Rel-17 requires a
	// nonempty opSpecDataMap. Keep this limitation explicit in the real API path.
	request(http.MethodPatch, operator, `[{"op":"remove","path":"/private"},{"op":"remove","path":"/public"}]`,
		http.StatusNoContent)
	w = request(http.MethodGet, operator, "", http.StatusOK)
	require.JSONEq(t, `{}`, w.Body.String())
	collect(map[string]string{
		"/partial": `[{"notifId":"partial","reportedFragments":[{"resourceId":"` + resourceURI +
			`","notifItems":[{"item":"/public/value","value":null}]}]}]`,
	})
}

func TestUDR_AuthenticationSubscriptionDatabaseResult(t *testing.T) {
	const ueId = "imsi-db-interface-test"
	for _, tc := range []struct {
		name   string
		data   db.Document
		err    error
		status int
		cause  string
	}{
		{name: "document keys preserved", data: db.Document{"ueId": ueId, "customField": "kept"}, status: http.StatusOK},
		{
			name: "not found", err: fmt.Errorf("lookup: %w", db.ErrNotFound),
			status: http.StatusNotFound, cause: "DATA_NOT_FOUND",
		},
		{
			name: "database failure", err: errors.New("database unavailable"),
			status: http.StatusInternalServerError, cause: "SYSTEM_FAILURE",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			t.Cleanup(ctrl.Finish)
			database := mocks.NewMockUdrDbOperation(ctrl)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			database.EXPECT().GetAuthenticationSubscription(ctx, ueId).Return(tc.data, tc.err)
			server := setupHttpServer(t, database)
			uri := factory.UdrDrResUriPrefix + "/subscription-data/" + ueId + "/20893/authentication-subscription"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
			require.NoError(t, err)
			rsp := httptest.NewRecorder()
			server.ServeHTTP(rsp, req)
			require.Equal(t, tc.status, rsp.Code, rsp.Body.String())
			if tc.err == nil {
				var got db.Document
				require.NoError(t, json.Unmarshal(rsp.Body.Bytes(), &got))
				require.Equal(t, tc.data, got)
			} else {
				var got models.ProblemDetails
				require.NoError(t, json.Unmarshal(rsp.Body.Bytes(), &got))
				require.Equal(t, tc.cause, got.Cause)
			}
		})
	}
}

func TestUDR_SmfRegistrationListDatabaseResult(t *testing.T) {
	const ueId = "imsi-smf-registration-list-test"
	for _, tc := range []struct {
		name   string
		data   []db.Document
		err    error
		status int
	}{
		{
			name: "registrations", data: []db.Document{{"ueId": ueId, "pduSessionId": 1}},
			status: http.StatusOK,
		},
		{name: "nil result", status: http.StatusOK},
		{name: "empty list", data: []db.Document{}, status: http.StatusOK},
		{
			name: "database failure", err: errors.New("database unavailable"),
			status: http.StatusInternalServerError,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			t.Cleanup(ctrl.Finish)
			database := mocks.NewMockUdrDbOperation(ctrl)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			database.EXPECT().ListSmfRegistrations(ctx, ueId).Return(tc.data, tc.err)
			server := setupHttpServer(t, database)
			uri := factory.UdrDrResUriPrefix + "/subscription-data/" + ueId + "/20893/smf-registrations"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
			require.NoError(t, err)
			rsp := httptest.NewRecorder()
			server.ServeHTTP(rsp, req)
			require.Equal(t, tc.status, rsp.Code, rsp.Body.String())
			if tc.err == nil {
				want, marshalErr := json.Marshal(tc.data)
				require.NoError(t, marshalErr)
				require.JSONEq(t, string(want), rsp.Body.String())
			} else {
				var got models.ProblemDetails
				require.NoError(t, json.Unmarshal(rsp.Body.Bytes(), &got))
				require.Equal(t, int32(http.StatusInternalServerError), got.Status)
				require.Equal(t, "SYSTEM_FAILURE", got.Cause)
				require.Equal(t, "Failed to query SMF registration list", got.Detail)
			}
		})
	}
}
