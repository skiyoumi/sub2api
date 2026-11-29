//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestGroupFreeFastTimeRangesPersistence(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	repo := newGroupRepositoryWithSQL(tx.Client(), tx)
	windows := []service.DailyTimeRange{{Start: "09:00", End: "11:00"}, {Start: "22:00", End: "02:00"}}
	g := &service.Group{
		Name: "scheduled-free-fast", Platform: service.PlatformOpenAI,
		Status: service.StatusActive, RateMultiplier: 1,
		FreeOpenAIFast: true, FreeOpenAIFastTimeRanges: windows,
	}
	require.NoError(t, repo.Create(ctx, g))
	got, err := repo.GetByID(ctx, g.ID)
	require.NoError(t, err)
	require.Equal(t, windows, got.FreeOpenAIFastTimeRanges)

	copy := *got
	copy.ID = 0
	copy.Name = "scheduled-free-fast-copy"
	require.NoError(t, repo.CreateFromSource(ctx, &copy, got.ID))
	duplicated, err := repo.GetByID(ctx, copy.ID)
	require.NoError(t, err)
	require.Equal(t, windows, duplicated.FreeOpenAIFastTimeRanges)

	got.FreeOpenAIFastTimeRanges = []service.DailyTimeRange{}
	require.NoError(t, repo.Update(ctx, got))
	got, err = repo.GetByID(ctx, g.ID)
	require.NoError(t, err)
	require.Empty(t, got.FreeOpenAIFastTimeRanges)

	// Reapplying the new migration is safe and preserves the all-day default.
	sql, err := migrations.FS.ReadFile("253_group_free_openai_fast_time_ranges.sql")
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, string(sql))
	require.NoError(t, err)
}

func TestGroupFreeFastTimeRangesInvalidateAuthCache(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client()
	g := mustCreateGroup(t, client, &service.Group{Name: "free-fast-invalidation", Platform: service.PlatformOpenAI, FreeOpenAIFast: true})
	u := mustCreateUser(t, client, &service.User{Email: "free-fast-invalidation@example.com", Concurrency: 1})
	key := &service.APIKey{UserID: u.ID, GroupID: &g.ID, Key: "sk-free-fast-window-invalidation", Name: "test", Status: service.StatusActive}
	require.NoError(t, NewAPIKeyRepository(client, integrationDB).Create(ctx, key))
	_, err := tx.ExecContext(ctx, `DELETE FROM auth_cache_invalidation_outbox WHERE cache_key=encode(sha256(convert_to($1, 'UTF8')), 'hex')`, key.Key)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `UPDATE groups SET free_openai_fast_time_ranges='[{"start":"22:00","end":"02:00"}]'::jsonb WHERE id=$1`, g.ID)
	require.NoError(t, err)
	rows, err := tx.QueryContext(ctx, `SELECT count(*) FROM auth_cache_invalidation_outbox WHERE cache_key=encode(sha256(convert_to($1, 'UTF8')), 'hex')`, key.Key)
	require.NoError(t, err)
	defer rows.Close()
	require.True(t, rows.Next())
	var count int
	require.NoError(t, rows.Scan(&count))
	require.Positive(t, count, "changing only the windows invalidates the auth snapshot")
}
