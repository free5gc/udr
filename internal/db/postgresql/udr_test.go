package postgresql

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/db/dbtest"
	"github.com/free5gc/udr/pkg/factory"
)

//go:embed migrations/001_init.sql
var initialSchema string

func newTestStore(t *testing.T) *udrPostgres {
	t.Helper()
	dsn := os.Getenv("POSTGRESQL_DSN")
	if dsn == "" {
		t.Skip("set POSTGRESQL_DSN to run PostgreSQL contract tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	schema := "udr_contract_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		defer admin.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, dropErr := admin.Exec(cleanupCtx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		require.NoError(t, dropErr)
	})
	_, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize())
	require.NoError(t, err)
	config, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	config.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{schema}.Sanitize()
	setup, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer setup.Close()
	_, err = setup.Exec(ctx, initialSchema)
	require.NoError(t, err)
	store, err := NewUdr(ctx, &factory.Postgresql{Dsn: dsn, Schema: schema})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close(context.Background())) })
	return store.(*udrPostgres)
}

func TestUdrContract(t *testing.T) {
	store := newTestStore(t)
	resources := map[string]string{
		tableAmf3gppRegistration:        "Amf3gppRegistration",
		tableAmfNon3gppRegistration:     "AmfNon3gppRegistration",
		tableSmfRegistration:            "SmfRegistration",
		tableSmsf3gppRegistration:       "Smsf3gppRegistration",
		tableSmsfNon3gppRegistration:    "SmsfNon3gppRegistration",
		tableAuthenticationSubscription: "AuthenticationSubscription",
		tableAuthenticationStatus:       "AuthenticationStatus",
		tableAuthenticationSoR:          "AuthenticationSoR",
		tableAmData:                     "AmData",
		tableSmfSelectionData:           "SmfSelectionData",
		tableSmsData:                    "SmsData",
		tableSmsMngData:                 "SmsMngData",
		tableTraceData:                  "TraceData",
		tableSharedData:                 "SharedData",
		tableOdbData:                    "OdbData",
		tableEeProfileData:              "EeProfileData",
		tableOperatorSpecificData:       "OperatorSpecificData",
		tablePpData:                     "PpData",
		tableBdtData:                    "BdtData",
		tablePlmnUePolicySet:            "PlmnUePolicySet",
		tableSponsorConnectivityData:    "SponsorConnectivityData",
		tableUeAmPolicyData:             "UeAmPolicyData",
		tableUeSmPolicyData:             "UeSmPolicyData",
		tableUeOperatorSpecificData:     "UeOperatorSpecificData",
		tableUsageMonData:               "UsageMonData",
		tableUePolicySet:                "UePolicySet",
		tableInfluenceData:              "InfluenceData",
		tablePfd:                        "Pfd",
		tableSmData:                     "SmData",
		tableIdentityData:               "IdentityData",
	}
	for table, resource := range resources {
		first, second := dbtest.SeedDocuments(resource)
		query := "INSERT INTO " + pgx.Identifier{table}.Sanitize() + " (doc) VALUES ($1)"
		for _, doc := range []db.Document{second, first} {
			_, err := store.pool.Exec(t.Context(), query, doc)
			require.NoError(t, err)
		}
		if table == tableUsageMonData {
			for _, field := range []string{"limitId", "usageMonId"} {
				first[field] = "different"
				_, err := store.pool.Exec(t.Context(), query, first)
				require.ErrorIs(t, dbError(err), db.ErrAlreadyExists, field)
				first[field] = "contract-seed"
			}
		} else if table != tableSmData && table != tableIdentityData {
			_, err := store.pool.Exec(t.Context(), query, first)
			require.ErrorIs(t, dbError(err), db.ErrAlreadyExists, table)
		}
	}
	dbtest.RunUdrSuite(t, store)
	for table, resource := range resources {
		var count int
		err := store.pool.QueryRow(t.Context(), "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()+
			" WHERE doc->>'marker' = $1", "second-"+resource).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 1, count, resource)
	}
}

func TestPostgresqlWrites(t *testing.T) {
	store := newTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	t.Run("concurrent insert and merge", func(t *testing.T) {
		type result struct {
			existed bool
			err     error
		}
		const writers = 8
		results := make(chan result, writers)
		start := make(chan struct{})
		for i := range writers {
			go func() {
				<-start
				existed, err := store.PutUePolicySet(ctx, "concurrent", db.Document{
					"ueId": "concurrent", fmt.Sprintf("field%d", i): "keep",
				})
				results <- result{existed, err}
			}()
		}
		close(start)
		inserted := 0
		for range writers {
			r := <-results
			require.NoError(t, r.err)
			if !r.existed {
				inserted++
			}
		}
		require.Equal(t, 1, inserted)
		data, err := store.GetUePolicySet(ctx, "concurrent")
		require.NoError(t, err)
		for i := range writers {
			require.Equal(t, "keep", data[fmt.Sprintf("field%d", i)])
		}
		var count int
		err = store.pool.QueryRow(ctx,
			"SELECT count(*) FROM policy_ue_policy_set WHERE ue_id = 'concurrent'").Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 1, count)
	})
	t.Run("failed patch rolls back and releases lock", func(t *testing.T) {
		require.NoError(t, store.PutAmf3gppRegistration(ctx, "rollback", db.Document{"ueId": "rollback", "marker": "before"}))
		_, err := store.pool.Exec(ctx,
			"ALTER TABLE subscription_amf_3gpp_registration ADD CHECK (doc ->> 'marker' <> 'reject')")
		require.NoError(t, err)
		original, updated, err := store.PatchAmf3gppRegistration(ctx, "rollback",
			[]models.PatchItem{{Op: models.PatchOperation_REPLACE, Path: "/marker", Value: "reject"}})
		require.Error(t, err)
		require.Equal(t, "before", original["marker"])
		require.Nil(t, updated)
		data, err := store.GetAmf3gppRegistration(ctx, "rollback")
		require.NoError(t, err)
		require.Equal(t, "before", data["marker"])
		_, _, err = store.PatchAmf3gppRegistration(ctx, "rollback",
			[]models.PatchItem{{Op: models.PatchOperation_REPLACE, Path: "/marker", Value: "after"}})
		require.NoError(t, err)
	})
	t.Run("payload keys are not synthesized", func(t *testing.T) {
		existed, err := store.PutPfd(ctx, "absent-key", db.Document{"marker": "payload"})
		require.NoError(t, err)
		require.False(t, existed)
		_, err = store.GetPfd(ctx, "absent-key")
		require.ErrorIs(t, err, db.ErrNotFound)
		data, err := store.ListPfds(ctx)
		require.NoError(t, err)
		require.Len(t, data, 1)
		require.NotContains(t, data[0], "applicationId")
	})
	t.Run("values are SQL parameters", func(t *testing.T) {
		key := "ue'; DROP TABLE policy_ue_policy_set; --"
		_, err := store.PutUePolicySet(ctx, key, db.Document{"ueId": key})
		require.NoError(t, err)
		data, err := store.GetUePolicySet(ctx, key)
		require.NoError(t, err)
		require.Equal(t, key, data["ueId"])
	})
	t.Run("cancellation reaches driver", func(t *testing.T) {
		cancelled, stop := context.WithCancel(ctx)
		stop()
		_, err := store.GetUePolicySet(cancelled, "concurrent")
		require.ErrorIs(t, err, context.Canceled)
		_, err = store.ListPfds(cancelled)
		require.ErrorIs(t, err, context.Canceled)
		_, err = store.PutUePolicySet(cancelled, "concurrent", db.Document{"marker": "cancelled"})
		require.ErrorIs(t, err, context.Canceled)
		require.ErrorIs(t, store.DeletePfd(cancelled, "cancelled"), context.Canceled)
		_, _, err = store.PatchAmf3gppRegistration(cancelled, "rollback", nil)
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestNewUdrInvalidConfig(t *testing.T) {
	for _, cfg := range []*factory.Postgresql{nil, {}, {Dsn: "postgres://user:secret@host:invalid/db"}} {
		store, err := NewUdr(context.Background(), cfg)
		require.Error(t, err)
		require.Nil(t, store)
		require.NotContains(t, err.Error(), "secret")
	}
}

func TestPostgresqlSchemaVersion(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	_, err := store.pool.Exec(ctx, "UPDATE udr_schema_version SET version = 2")
	require.NoError(t, err)
	other, err := NewUdr(ctx, &factory.Postgresql{Dsn: os.Getenv("POSTGRESQL_DSN"), Schema: store.schema})
	require.ErrorContains(t, err, "schema version 2")
	require.Nil(t, other)
}

func TestPostgresqlCloseDeadline(t *testing.T) {
	store := newTestStore(t)
	conn, err := store.pool.Acquire(t.Context())
	require.NoError(t, err)
	defer conn.Release()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- store.Close(ctx) }()
	select {
	case err = <-done:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(2 * time.Second):
		t.Fatal("pool close exceeded the caller's deadline")
	}
}
