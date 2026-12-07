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
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/db/mocks"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/sbi/processor"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/factory"
	util_logger "github.com/free5gc/util/logger"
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
