//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestChiyiSpeedMetadataPersistence(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client()
	u := mustCreateUser(t, client, &service.User{Email: uuid.NewString() + "@example.com"})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, Key: "sk-" + uuid.NewString(), Name: "speed"})
	a := mustCreateAccount(t, client, &service.Account{Name: uuid.NewString()})
	r := newUsageLogRepositoryWithSQL(client, tx)
	one := 1.0
	metadata := &service.UpstreamSpeedMetadata{Source: "chiyi_headers", Basis: "dispatch_declaration", Status: "valid", Speed: "ultrafast", Billing: "free", Multiplier: &one, Applied: true, CustomerMultiplier: &one, BodyTierConflict: true}
	for _, path := range []string{"single", "no-result", "batch", "best-effort"} {
		t.Run(path, func(t *testing.T) {
			bodyTier := "default"
			log := &service.UsageLog{UserID: u.ID, APIKeyID: k.ID, AccountID: a.ID, RequestID: uuid.NewString(), Model: "gpt-6-astra", UpstreamServiceTier: &bodyTier, FreeServiceTier: true, UpstreamSpeedMetadata: metadata, InputTokens: 10, TotalCost: .1, ActualCost: .1, RateMultiplier: 1, CreatedAt: time.Now()}
			prepared := prepareUsageLogInsert(log)
			switch path {
			case "single":
				_, err := r.Create(ctx, log)
				require.NoError(t, err)
			case "no-result":
				require.NoError(t, execUsageLogInsertNoResult(ctx, tx, prepared))
			case "batch":
				key := usageLogBatchKey(log.RequestID, log.APIKeyID)
				query, args := buildUsageLogBatchInsertQuery([]string{key}, map[string]usageLogInsertPrepared{key: prepared})
				rows, err := tx.QueryContext(ctx, query, args...)
				require.NoError(t, err)
				require.True(t, rows.Next())
				var payload []byte
				require.NoError(t, rows.Scan(&payload))
				require.NoError(t, rows.Close())
				var inserted []usageLogBatchRow
				require.NoError(t, json.Unmarshal(payload, &inserted))
				require.Len(t, inserted, 1)
			case "best-effort":
				query, args := buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepared})
				_, err := tx.ExecContext(ctx, query, args...)
				require.NoError(t, err)
			}
			rows, err := tx.QueryContext(ctx, `SELECT id FROM usage_logs WHERE request_id=$1 AND api_key_id=$2`, log.RequestID, log.APIKeyID)
			require.NoError(t, err)
			require.True(t, rows.Next())
			require.NoError(t, rows.Scan(&log.ID))
			require.NoError(t, rows.Close())
			stored, err := r.GetByID(ctx, log.ID)
			require.NoError(t, err)
			require.Equal(t, metadata, stored.UpstreamSpeedMetadata)
			require.Equal(t, "default", *stored.UpstreamServiceTier)
			entity, err := client.UsageLog.Get(ctx, log.ID)
			require.NoError(t, err)
			require.Equal(t, metadata, entity.UpstreamSpeedMetadata)
		})
	}
	sql, err := migrations.FS.ReadFile("256_usage_upstream_speed_metadata.sql")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, string(sql))
	require.NoError(t, err)
}
