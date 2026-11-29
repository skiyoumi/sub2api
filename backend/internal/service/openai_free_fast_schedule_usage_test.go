package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestOpenAIRecordUsageFreeFastScheduleUsesRequestPricingTime(t *testing.T) {
	for _, tc := range []struct {
		name    string
		clock   string
		tier    string
		enabled bool
		ranges  []DailyTimeRange
		want    float64
	}{
		{"all day without ranges", "15:00", "priority", true, nil, 0.1},
		{"all day with empty ranges", "15:00", "priority", true, []DailyTimeRange{}, 0.1},
		{"disabled", "09:00", "priority", false, []DailyTimeRange{{Start: "09:00", End: "11:00"}}, 0.3},
		{"start included", "09:00", "priority", true, []DailyTimeRange{{Start: "09:00", End: "11:00"}}, 0.1},
		{"end excluded", "11:00", "priority", true, []DailyTimeRange{{Start: "09:00", End: "11:00"}}, 0.3},
		{"second range", "15:00", "priority", true, []DailyTimeRange{{Start: "09:00", End: "11:00"}, {Start: "14:00", End: "16:00"}}, 0.1},
		{"overnight", "01:00", "priority", true, []DailyTimeRange{{Start: "22:00", End: "02:00"}}, 0.1},
		{"outside overnight", "15:00", "priority", true, []DailyTimeRange{{Start: "22:00", End: "02:00"}}, 0.3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(usageRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.resolver = NewModelPricingResolver(nil, svc.billingService)
			groupID := int64(77)
			inputPrice, outputPrice, fastMultiplier := 0.001, 0.002, 3.0
			apiKey := &APIKey{
				ID: 1020, GroupID: &groupID,
				Group: &Group{
					ID: groupID, Platform: PlatformOpenAI, Hydrated: true, RateMultiplier: 0.5,
					FreeOpenAIFast: tc.enabled, FreeOpenAIFastTimeRanges: tc.ranges,
					ModelPricing: []ChannelModelPricing{{
						Models: []string{"gpt-5.6-sol"}, BillingMode: BillingModeToken,
						InputPrice: &inputPrice, OutputPrice: &outputPrice, FastMultiplier: &fastMultiplier,
					}},
				},
			}
			// Deliberately use a past date: billing must use PricingAt, rather
			// than the wall clock when the completed request is recorded.
			pricingAt, err := time.ParseInLocation("2006-01-02 15:04", "2026-01-01 "+tc.clock, timezone.Location())
			require.NoError(t, err)
			err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: &OpenAIForwardResult{
					RequestID: "resp_schedule_" + tc.name, ServiceTier: &tc.tier,
					Usage: OpenAIUsage{InputTokens: 100, OutputTokens: 50},
					Model: "gpt-5.6-sol", Duration: time.Second,
				},
				APIKey: apiKey, User: &User{ID: 2020},
				Account:   &Account{ID: 3020, Platform: PlatformOpenAI, Type: AccountTypeOAuth},
				PricingAt: pricingAt,
			})
			require.NoError(t, err)
			require.NotNil(t, usageRepo.lastLog)
			require.InDelta(t, tc.want, usageRepo.lastLog.ActualCost, 1e-10)
			require.Equal(t, tc.want == 0.1, usageRepo.lastLog.FreeServiceTier)
			require.InDelta(t, 0.6, usageRepo.lastLog.TotalCost, 1e-10, "upstream Fast cost remains intact")
			require.Equal(t, "priority", *usageRepo.lastLog.ServiceTier)
		})
	}
}
