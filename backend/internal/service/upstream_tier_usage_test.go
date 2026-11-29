package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRecordUsagePreservesObservedUltrafastWithoutRaisingCharge(t *testing.T) {
	for _, tier := range []string{"", "priority"} {
		t.Run("billing="+tier, func(t *testing.T) {
			repo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			var requested *string
			if tier != "" {
				requested = &tier
			}
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				APIKey: &APIKey{ID: 1018}, User: &User{ID: 2018},
				Account: &Account{ID: 3018, Platform: PlatformOpenAI, Type: AccountTypeAPIKey},
				Result: &OpenAIForwardResult{RequestID: "upstream-ultra-" + tier, Model: "gpt-6-astra",
					ServiceTier: requested, UpstreamResponseServiceTier: "ultrafast",
					Usage: OpenAIUsage{InputTokens: 100, OutputTokens: 50}},
			})
			require.NoError(t, err)
			require.NotNil(t, repo.lastLog.UpstreamServiceTier)
			require.Equal(t, "ultrafast", *repo.lastLog.UpstreamServiceTier)
			if requested == nil {
				require.Nil(t, repo.lastLog.ServiceTier)
			} else {
				require.Equal(t, tier, *repo.lastLog.ServiceTier)
			}
			cost, err := svc.billingService.CalculateCostWithServiceTier("gpt-6-astra", UsageTokens{InputTokens: 100, OutputTokens: 50}, 1, tier)
			require.NoError(t, err)
			require.InDelta(t, cost.TotalCost, repo.lastLog.TotalCost, 1e-10)
			require.False(t, repo.lastLog.FreeServiceTier)
		})
	}
}
