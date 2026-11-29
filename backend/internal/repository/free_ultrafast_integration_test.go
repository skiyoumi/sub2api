//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestFreeUltrafastPersistenceAndUsageSnapshot(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client()
	groups := newGroupRepositoryWithSQL(client, tx)
	windows := []service.DailyTimeRange{{Start: "22:00", End: "02:00"}}
	g := &service.Group{Name: "free-ultra", Platform: service.PlatformOpenAI, Status: service.StatusActive,
		RateMultiplier: 1, FreeOpenAIUltrafast: true, FreeOpenAIUltrafastTimeRanges: windows}
	require.NoError(t, groups.Create(ctx, g))
	got, err := groups.GetByID(ctx, g.ID)
	require.NoError(t, err)
	require.True(t, got.FreeOpenAIUltrafast)
	require.Equal(t, windows, got.FreeOpenAIUltrafastTimeRanges)
	u := mustCreateUser(t, client, &service.User{Email: uuid.NewString() + "@example.com"})
	k := mustCreateApiKey(t, client, &service.APIKey{UserID: u.ID, GroupID: &g.ID, Key: "sk-" + uuid.NewString(), Name: "free-tier"})
	a := mustCreateAccount(t, client, &service.Account{Name: uuid.NewString()})
	logs := newUsageLogRepositoryWithSQL(client, tx)
	tier := "ultrafast"
	log := &service.UsageLog{UserID: u.ID, APIKeyID: k.ID, AccountID: a.ID, RequestID: uuid.NewString(),
		Model: "gpt-6-astra", ServiceTier: &tier, UpstreamServiceTier: &tier, FreeServiceTier: true, GroupID: &g.ID,
		InputTokens: 100, TotalCost: 6, ActualCost: 1, RateMultiplier: 1, CreatedAt: time.Now()}
	_, err = logs.Create(ctx, log)
	require.NoError(t, err)
	got.FreeOpenAIUltrafast = false
	got.FreeOpenAIUltrafastTimeRanges = []service.DailyTimeRange{}
	require.NoError(t, groups.Update(ctx, got))
	stored, err := logs.GetByID(ctx, log.ID)
	require.NoError(t, err)
	require.True(t, stored.FreeServiceTier)
	require.Equal(t, "ultrafast", *stored.ServiceTier)
	require.NotNil(t, stored.UpstreamServiceTier)
	require.Equal(t, "ultrafast", *stored.UpstreamServiceTier)
	require.Equal(t, 6.0, stored.TotalCost)
	require.Equal(t, 1.0, stored.ActualCost)
	observedOnly := &service.UsageLog{UserID: u.ID, APIKeyID: k.ID, AccountID: a.ID,
		RequestID: uuid.NewString(), Model: "gpt-6-astra", UpstreamServiceTier: &tier,
		InputTokens: 100, TotalCost: 1, ActualCost: 1, RateMultiplier: 1, CreatedAt: time.Now()}
	_, err = logs.Create(ctx, observedOnly)
	require.NoError(t, err)
	stored, err = logs.GetByID(ctx, observedOnly.ID)
	require.NoError(t, err)
	require.Nil(t, stored.ServiceTier, "upstream observation must not raise the billing tier")
	require.NotNil(t, stored.UpstreamServiceTier)
	require.Equal(t, "ultrafast", *stored.UpstreamServiceTier)
	var pending int
	rows, err := tx.QueryContext(ctx, `SELECT count(*) FROM auth_cache_invalidation_outbox WHERE cache_key=encode(sha256(convert_to($1,'UTF8')),'hex')`, k.Key)
	require.NoError(t, err)
	require.True(t, rows.Next())
	require.NoError(t, rows.Scan(&pending))
	require.NoError(t, rows.Close())
	require.Positive(t, pending)
	migration, err := migrations.FS.ReadFile("254_free_ultrafast_and_usage_tier.sql")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, string(migration))
	require.NoError(t, err)
}
