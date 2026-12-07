package postgresql

import (
	"context"
	_ "embed"
	"encoding/json"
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
	seed, err := json.Marshal(db.Document{
		"ueId": "contract-seed", "servingPlmnId": "contract-seed", "pduSessionId": 1,
		"sharedDataId": "contract-seed", "bdtReferenceId": "contract-seed", "plmnId": "contract-seed",
		"sponsorId": "contract-seed", "usageMonId": "contract-seed", "influenceId": "contract-seed",
		"applicationId": "contract-seed", "gpsi": "contract-gpsi", "marker": "original", "retained": "keep",
		"singleNssai":       db.Document{"sst": 1, "sd": "ABCDEF"},
		"dnnConfigurations": db.Document{"internet_example": db.Document{}},
		"dnn":               "internet", "snssai": db.Document{"sst": 1, "sd": "ABCDEF"},
		"supi": "contract-supi", "interGroupId": "contract-group",
	})
	require.NoError(t, err)
	for _, table := range []string{
		tableAmf3gppRegistration, tableAmfNon3gppRegistration, tableSmfRegistration,
		tableSmsf3gppRegistration, tableSmsfNon3gppRegistration,
		tableAuthenticationSubscription, tableAuthenticationStatus, tableAuthenticationSoR,
		tableAmData, tableSmfSelectionData, tableSmsData, tableSmsMngData, tableTraceData,
		tableSharedData, tableOdbData, tableEeProfileData, tableOperatorSpecificData, tablePpData,
		tableBdtData, tablePlmnUePolicySet, tableSponsorConnectivityData, tableUeAmPolicyData,
		tableUeSmPolicyData, tableUeOperatorSpecificData, tableUsageMonData, tableUePolicySet,
		tableInfluenceData, tablePfd, tableSmData, tableIdentityData,
	} {
		_, err = store.pool.Exec(context.Background(),
			"INSERT INTO "+pgx.Identifier{table}.Sanitize()+" (doc) VALUES ($1)", seed)
		require.NoError(t, err)
	}
	dbtest.RunUdrSuite(t, store)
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
