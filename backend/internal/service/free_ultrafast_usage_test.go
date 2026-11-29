package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestFreeUltrafastUsageSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name, tier, clock string
		fast, ultra       bool
		ranges            []DailyTimeRange
		free              bool
	}{
		{"ultra all day", "ultrafast", "12:00", false, true, nil, true},
		{"ultra disabled", "ultrafast", "12:00", true, false, nil, false},
		{"ultra overnight", "ultrafast", "01:00", false, true, []DailyTimeRange{{Start: "22:00", End: "02:00"}}, true},
		{"ultra end excluded", "ultrafast", "02:00", false, true, []DailyTimeRange{{Start: "22:00", End: "02:00"}}, false},
		{"fast independent", "priority", "12:00", false, true, nil, false},
		{"fast all day", "priority", "12:00", true, false, nil, true},
		{"standard not marked", "default", "12:00", true, true, nil, false},
		{"missing tier not marked", "", "12:00", true, true, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.resolver = NewModelPricingResolver(nil, svc.billingService)
			input, output, fast, ultra := 0.001, 0.002, 3.0, 6.0
			groupID := int64(77)
			group := &Group{ID: groupID, Platform: PlatformOpenAI, Hydrated: true, RateMultiplier: 0.5,
				FreeOpenAIFast: tc.fast, FreeOpenAIUltrafast: tc.ultra, FreeOpenAIUltrafastTimeRanges: tc.ranges,
				ModelPricing: []ChannelModelPricing{{Models: []string{"gpt-6-astra"}, BillingMode: BillingModeToken,
					InputPrice: &input, OutputPrice: &output, FastMultiplier: &fast, UltrafastMultiplier: &ultra}}}
			at, err := time.ParseInLocation("2006-01-02 15:04", "2026-01-01 "+tc.clock, timezone.Location())
			require.NoError(t, err)
			err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				APIKey: &APIKey{ID: 1020, GroupID: &groupID, Group: group}, User: &User{ID: 2020},
				Account: &Account{ID: 3020, Platform: PlatformOpenAI, Type: AccountTypeOAuth}, PricingAt: at,
				Result: &OpenAIForwardResult{RequestID: "free-tier-" + tc.name, Model: "gpt-6-astra", ServiceTier: &tc.tier,
					Usage: OpenAIUsage{InputTokens: 100, OutputTokens: 50}, Duration: time.Second},
			})
			require.NoError(t, err)
			require.NotNil(t, repo.lastLog)
			require.Equal(t, tc.free, repo.lastLog.FreeServiceTier)
			multiplier := 1.0
			if tc.tier == "priority" {
				multiplier = fast
			}
			if tc.tier == "ultrafast" {
				multiplier = ultra
			}
			require.InDelta(t, 0.2*multiplier, repo.lastLog.TotalCost, 1e-10)
			want := 0.1 * multiplier
			if tc.free {
				want = 0.1
			}
			require.InDelta(t, want, repo.lastLog.ActualCost, 1e-10)
			group.FreeOpenAIUltrafast = false
			require.Equal(t, tc.free, repo.lastLog.FreeServiceTier, "later configuration edits cannot alter a usage snapshot")
		})
	}
}

func TestFreeUltrafastAdminPolicy(t *testing.T) {
	repo := &groupRepoStubForAdmin{}
	svc := &adminServiceImpl{groupRepo: repo}
	windows := []DailyTimeRange{{Start: "22:00", End: "02:00"}}
	g, err := svc.CreateGroup(context.Background(), &CreateGroupInput{
		Name: "free-ultra", Platform: PlatformOpenAI, RateMultiplier: 1,
		FreeOpenAIUltrafast: true, FreeOpenAIUltrafastTimeRanges: windows,
	})
	require.NoError(t, err)
	require.True(t, g.FreeOpenAIUltrafast)
	windows[0].Start = "23:00"
	require.Equal(t, "22:00", g.FreeOpenAIUltrafastTimeRanges[0].Start)
	repo.getByID = g
	description := "unchanged policy"
	_, err = svc.UpdateGroup(context.Background(), g.ID, &UpdateGroupInput{Description: &description})
	require.NoError(t, err)
	require.Len(t, repo.updated.FreeOpenAIUltrafastTimeRanges, 1)
	empty := []DailyTimeRange{}
	_, err = svc.UpdateGroup(context.Background(), g.ID, &UpdateGroupInput{FreeOpenAIUltrafastTimeRanges: &empty})
	require.NoError(t, err)
	require.True(t, repo.updated.FreeOpenAIUltrafastAt(time.Now()))
	invalid := []DailyTimeRange{{Start: "09:00", End: "09:00"}}
	_, err = svc.UpdateGroup(context.Background(), g.ID, &UpdateGroupInput{FreeOpenAIUltrafastTimeRanges: &invalid})
	require.Error(t, err)
	_, err = svc.UpdateGroup(context.Background(), g.ID, &UpdateGroupInput{Platform: PlatformAnthropic})
	require.NoError(t, err)
	require.False(t, repo.updated.FreeOpenAIUltrafast)
	require.Empty(t, repo.updated.FreeOpenAIUltrafastTimeRanges)
}

func TestFreeUltrafastRespectsActualUpstreamTier(t *testing.T) {
	repo := &openAIRecordUsageLogRepoStub{inserted: true}
	svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	tier := "ultrafast"
	err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		APIKey: &APIKey{ID: 1020, Group: &Group{Platform: PlatformOpenAI, FreeOpenAIFast: true, FreeOpenAIUltrafast: true}},
		User:   &User{ID: 2020}, Account: &Account{ID: 3020, Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
		Result: &OpenAIForwardResult{RequestID: "not-actually-ultrafast", Model: "gpt-6-astra", ServiceTier: &tier,
			UpstreamResponseServiceTier: "default", Usage: OpenAIUsage{InputTokens: 100, OutputTokens: 50}},
	})
	require.NoError(t, err)
	require.False(t, repo.lastLog.FreeServiceTier)
	require.Equal(t, "default", *repo.lastLog.ServiceTier)
}
