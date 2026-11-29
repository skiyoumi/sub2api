//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestFreeOpenAIFastAt(t *testing.T) {
	windows := []DailyTimeRange{{Start: "09:00", End: "11:00"}, {Start: "22:00", End: "02:00"}}
	g := &Group{Platform: PlatformOpenAI, FreeOpenAIFast: true, FreeOpenAIFastTimeRanges: windows}
	for _, tc := range []struct {
		hour, minute int
		want         bool
	}{
		{0, 0, true}, {1, 59, true}, {2, 0, false}, {8, 59, false},
		{9, 0, true}, {10, 59, true}, {11, 0, false}, {21, 59, false},
		{22, 0, true}, {23, 59, true},
	} {
		instant := time.Date(2026, 11, 27, tc.hour, tc.minute, 59, 0, timezone.Location())
		t.Run(instant.Format("15:04"), func(t *testing.T) {
			require.Equal(t, tc.want, g.FreeOpenAIFastAt(instant))
			require.Equal(t, tc.want, g.FreeOpenAIFastAt(instant.AddDate(0, 0, 1)), "repeats the next day")
			require.Equal(t, tc.want, g.FreeOpenAIFastAt(instant.In(time.FixedZone("other", 8*3600))), "uses the server timezone")
		})
	}

	for _, platform := range []string{PlatformOpenAI, PlatformComposite} {
		g.Platform = platform
		g.FreeOpenAIFastTimeRanges = nil
		require.True(t, g.FreeOpenAIFastAt(time.Now()), "omitted windows mean all day")
		g.FreeOpenAIFastTimeRanges = []DailyTimeRange{}
		require.True(t, g.FreeOpenAIFastAt(time.Now()), "empty windows mean all day")
	}
	g.FreeOpenAIFast = false
	require.False(t, g.FreeOpenAIFastAt(time.Now()))
	g.FreeOpenAIFast = true
	g.Platform = PlatformAnthropic
	require.False(t, g.FreeOpenAIFastAt(time.Now()))
	require.False(t, (*Group)(nil).FreeOpenAIFastAt(time.Now()))
}

func TestValidateFreeOpenAIFastTimeRanges(t *testing.T) {
	require.NoError(t, ValidateFreeOpenAIFastTimeRanges(nil))
	for _, window := range []DailyTimeRange{
		{Start: "09:00", End: "11:00"}, {Start: "22:00", End: "02:00"},
		{Start: "00:00", End: "00:01"}, {Start: "23:59", End: "00:00"},
	} {
		require.NoError(t, ValidateFreeOpenAIFastTimeRanges([]DailyTimeRange{window}))
	}
	for _, window := range []DailyTimeRange{
		{}, {Start: "09:00"}, {End: "11:00"}, {Start: "9:00", End: "11:00"},
		{Start: "24:00", End: "11:00"}, {Start: "09:60", End: "11:00"},
		{Start: "09:00", End: "09:00"}, {Start: " 09:00", End: "11:00"},
		{Start: "09:00:00", End: "11:00"},
	} {
		t.Run(window.Start+"-"+window.End, func(t *testing.T) {
			require.Error(t, ValidateFreeOpenAIFastTimeRanges([]DailyTimeRange{window}))
			g := &Group{Platform: PlatformOpenAI, FreeOpenAIFast: true, FreeOpenAIFastTimeRanges: []DailyTimeRange{window}}
			require.False(t, g.FreeOpenAIFastAt(time.Now()), "invalid persisted data cannot enable all-day Free Fast")
		})
	}
}

func TestAdminGroupFreeFastTimeRanges(t *testing.T) {
	ctx := context.Background()
	ranges := []DailyTimeRange{{Start: "09:00", End: "11:00"}, {Start: "22:00", End: "02:00"}}
	repo := &groupRepoStubForAdmin{}
	invalidator := &authCacheInvalidatorStub{}
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: invalidator}
	g, err := svc.CreateGroup(ctx, &CreateGroupInput{
		Name: "scheduled-free-fast", Platform: PlatformOpenAI, RateMultiplier: 1,
		FreeOpenAIFast: true, FreeOpenAIFastTimeRanges: ranges,
	})
	require.NoError(t, err)
	require.Equal(t, ranges, repo.created.FreeOpenAIFastTimeRanges)
	ranges[0].Start = "10:00"
	require.Equal(t, "09:00", g.FreeOpenAIFastTimeRanges[0].Start, "creation owns its windows")

	repo.getByID = g
	description := "changed"
	_, err = svc.UpdateGroup(ctx, g.ID, &UpdateGroupInput{Description: &description})
	require.NoError(t, err)
	require.Len(t, repo.updated.FreeOpenAIFastTimeRanges, 2, "omitted field preserves windows")
	require.Equal(t, []int64{g.ID}, invalidator.groupIDs)

	ranges = []DailyTimeRange{{Start: "12:00", End: "13:00"}}
	_, err = svc.UpdateGroup(ctx, g.ID, &UpdateGroupInput{FreeOpenAIFastTimeRanges: &ranges})
	require.NoError(t, err)
	require.Equal(t, ranges, repo.updated.FreeOpenAIFastTimeRanges)
	ranges[0].Start = "12:30"
	require.Equal(t, "12:00", g.FreeOpenAIFastTimeRanges[0].Start)

	empty := []DailyTimeRange{}
	_, err = svc.UpdateGroup(ctx, g.ID, &UpdateGroupInput{FreeOpenAIFastTimeRanges: &empty})
	require.NoError(t, err)
	require.Empty(t, repo.updated.FreeOpenAIFastTimeRanges)
	require.True(t, repo.updated.FreeOpenAIFastAt(time.Now()))

	invalid := []DailyTimeRange{{Start: "09:00", End: "09:00"}}
	_, err = svc.CreateGroup(ctx, &CreateGroupInput{Name: "invalid", Platform: PlatformOpenAI, RateMultiplier: 1, FreeOpenAIFastTimeRanges: invalid})
	require.Error(t, err)
	_, err = svc.UpdateGroup(ctx, g.ID, &UpdateGroupInput{FreeOpenAIFastTimeRanges: &invalid})
	require.Error(t, err)
	_, err = svc.UpdateGroup(ctx, g.ID, &UpdateGroupInput{Platform: PlatformAnthropic})
	require.NoError(t, err)
	require.Empty(t, repo.updated.FreeOpenAIFastTimeRanges)
	require.False(t, repo.updated.FreeOpenAIFast)
}
