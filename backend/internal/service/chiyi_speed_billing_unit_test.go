//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChiyiSpeedMultiplierDoesNotMultiplySearchSurcharge(t *testing.T) {
	svc := &OpenAIGatewayService{billingService: newTestBillingService()}
	searchPrice := 10.0
	key := &APIKey{Group: &Group{SearchPricePer1k: &searchPrice}}
	eight := 8.0
	cost, err := svc.calculateOpenAIRecordUsageCost(context.Background(), &OpenAIForwardResult{SearchCount: 100}, key,
		[]string{"claude-sonnet-4"}, 1, 1, 1, 1, UsageTokens{InputTokens: 1000, OutputTokens: 500}, "ultrafast", boolPtr(false), false, time.Time{}, &eight)
	require.NoError(t, err)
	// Standard tokens cost .0105, independent search costs 1. Only tokens get x8.
	require.InDelta(t, .0105*8+1, cost.TotalCost, 1e-10)
	require.InDelta(t, .0105*8+1, cost.ActualCost, 1e-10)
}

func TestChiyiSpeedAccountStatsAndQuotaRemainIndependentOfCustomerWaiver(t *testing.T) {
	input, output := .002, .004
	channel := &Channel{ID: 1, Status: StatusActive, AccountStatsPricingRules: []AccountStatsPricingRule{{
		AccountIDs: []int64{1}, Pricing: []ChannelModelPricing{{Models: []string{"gpt-6-astra"}, InputPrice: &input, OutputPrice: &output}},
	}}}
	cs := newTestChannelServiceForStats(t, channel, 10, PlatformOpenAI)
	mode, tier := string(BillingModeToken), "ultrafast"
	eight := 8.0
	log := &UsageLog{BillingMode: &mode, ServiceTier: &tier, TotalCost: 1.6, ActualCost: .1, FreeServiceTier: true}
	applyAccountStatsCost(context.Background(), log, cs, newTestBillingService(), 1, 10, "gpt-6-astra", "gpt-6-astra",
		UsageTokens{InputTokens: 100, OutputTokens: 50}, log.TotalCost, time.Now(), false, 1, &eight)
	require.NotNil(t, log.AccountStatsCost)
	require.InDelta(t, .4*8, *log.AccountStatsCost, 1e-10)
	decision := chiyiSpeedDecision{Metadata: &UpstreamSpeedMetadata{Applied: true}}
	accountCost := chiyiAccountQuotaCost(decision, log, .5)
	require.NotNil(t, accountCost)
	p := &postUsageBillingParams{Cost: &CostBreakdown{TotalCost: 1.6, ActualCost: .1}, AccountRateMultiplier: .5, AccountQuotaCostOverride: accountCost}
	require.InDelta(t, 1.6, p.accountQuotaCost(), 1e-10)
	p.AccountQuotaCostOverride = nil
	require.InDelta(t, .8, p.accountQuotaCost(), 1e-10, "legacy accounts preserve their formula")
}
