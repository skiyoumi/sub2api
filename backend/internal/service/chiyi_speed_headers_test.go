package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func chiyiTestHeaders(speed, billing, multiplier string) http.Header {
	h := http.Header{}
	if speed != "" {
		h.Set("X-Chiyi-Speed", speed)
	}
	if billing != "" {
		h.Set("X-Chiyi-Speed-Billing", billing)
	}
	if multiplier != "" {
		h.Set("X-Chiyi-Speed-Multiplier", multiplier)
	}
	return h
}

func TestParseChiyiSpeedHeaders(t *testing.T) {
	for _, tc := range []struct{ speed, billing, multiplier, status string }{
		{"standard", "standard", "1", "valid"}, {"fast", "free", "1", "valid"},
		{"ultrafast", "free", "1", "valid"}, {"fast", "paid", "2", "valid"},
		{"ultrafast", "paid", "8", "valid"}, {"fast", "paid", "1.5", "valid"},
		{"fast", "paid", "", "valid"}, {"flex", "paid", "", "valid"},
		{"turbo", "paid", "1.5", "valid"}, {"", "", "", "missing"},
		{"fast", "", "1", "incomplete"}, {"fast", "free", "", "incomplete"},
		{"ultrafast", "paid", "", "incomplete"}, {"fast", "free", "8", "invalid"},
		{"standard", "paid", "2", "invalid"}, {"fast", "standard", "1", "invalid"},
		{"standard", "free", "1", "invalid"}, {"flex", "free", "1", "invalid"},
		{"fast", "paid", "NaN", "invalid"}, {"fast", "paid", "+Inf", "invalid"},
		{"fast", "paid", "-1", "invalid"}, {"fast", "paid", "0", "invalid"},
		{"fast", "paid", "1e999", "invalid"}, {"fast", "unknown", "2", "invalid"},
		{"fast", "paid", "0x1p3", "invalid"}, {"fast", "paid", "1_000", "invalid"},
	} {
		t.Run(tc.speed+"/"+tc.billing+"/"+tc.multiplier, func(t *testing.T) {
			m := ParseChiyiSpeedHeaders(chiyiTestHeaders(tc.speed, tc.billing, tc.multiplier))
			require.Equal(t, tc.status, m.Status)
			require.Equal(t, "dispatch_declaration", m.Basis)
			require.Equal(t, "chiyi_headers", m.Source)
		})
	}
	m := ParseChiyiSpeedHeaders(http.Header{"x-chiyi-speed": {" ULTRAFAST "}, "x-chiyi-speed-billing": {" Free "}, "x-chiyi-speed-multiplier": {"1"}})
	require.Equal(t, "valid", m.Status)
	require.Equal(t, "ultrafast", m.Speed)
	h := chiyiTestHeaders("fast", "paid", "2")
	h.Add("X-Chiyi-Speed-Multiplier", "8")
	require.Equal(t, "invalid", ParseChiyiSpeedHeaders(h).Status)
}

func TestChiyiSpeedDecisionScope(t *testing.T) {
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{AccountExtraChiyiSpeedMode: "follow"}}
	r := &OpenAIForwardResult{UpstreamHeaders: chiyiTestHeaders("ultrafast", "free", "1"), UpstreamHTTPStatus: 200, UpstreamResponseServiceTier: "default"}
	d := resolveChiyiSpeedDecision(a, r)
	require.True(t, d.Follow)
	require.True(t, d.Metadata.BodyTierConflict)
	r.UpstreamHTTPStatus = 500
	require.Nil(t, resolveChiyiSpeedDecision(a, r).Metadata)
	r.UpstreamHTTPStatus = 0 // A real WS connection only has handshake headers.
	r.ResponseHeaders = r.UpstreamHeaders
	require.Nil(t, resolveChiyiSpeedDecision(a, r).Metadata)
	r.UpstreamHTTPStatus = 200 // A WS-to-HTTP turn has its own HTTP response.
	r.OpenAIWSMode = true
	require.True(t, resolveChiyiSpeedDecision(a, r).Follow)
	a.Extra = nil
	require.Nil(t, resolveChiyiSpeedDecision(a, r).Metadata)
	a.Extra = map[string]any{AccountExtraChiyiSpeedMode: "follow"}
	a.Type = AccountTypeOAuth
	require.Nil(t, resolveChiyiSpeedDecision(a, r).Metadata)
	for _, value := range []any{true, 1, "unsupported"} {
		require.Error(t, ValidateChiyiSpeedExtra(map[string]any{AccountExtraChiyiSpeedMode: value}))
	}
}

func TestRecordUsageChiyiSpeedPricing(t *testing.T) {
	for _, tc := range []struct {
		name, speed, billing, multiplier, mode string
		localFree                              bool
		wantTotal, wantActual                  float64
		wantFree                               bool
	}{
		{"standard", "standard", "standard", "1", "follow", false, .2, .1, false},
		{"free fast", "fast", "free", "1", "follow", false, .2, .1, true},
		{"free ultra with body default", "ultrafast", "free", "1", "follow", false, .2, .1, true},
		{"paid ultra overrides channel sixfold", "ultrafast", "paid", "8", "follow", false, 1.6, .8, false},
		{"decimal replaces channel fast", "fast", "paid", "1.5", "follow", false, .3, .15, false},
		{"fallback model fast pricing", "fast", "paid", "", "follow", false, .6, .3, false},
		{"local gift preserves upstream cost", "ultrafast", "paid", "8", "follow", true, 1.6, .1, true},
		{"missing does not inherit request ultra", "", "", "", "follow", false, .2, .1, false},
		{"invalid free eightfold", "ultrafast", "free", "8", "follow", false, .2, .1, false},
		{"unknown future speed", "turbo", "paid", "1.5", "follow", false, .3, .15, false},
		{"finite but unrepresentable charge", "fast", "paid", "1e30", "follow", false, .2, .1, false},
		{"observe keeps body pricing", "ultrafast", "paid", "8", "observe", false, .2, .1, false},
		{"disabled ignores foreign headers", "ultrafast", "free", "1", "", false, .2, .1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			svc.resolver = NewModelPricingResolver(nil, svc.billingService)
			input, output, fast, ultra := .001, .002, 3.0, 6.0
			gid := int64(77)
			g := &Group{ID: gid, Platform: PlatformOpenAI, Hydrated: true, RateMultiplier: .5, FreeOpenAIUltrafast: tc.localFree,
				ModelPricing: []ChannelModelPricing{{Models: []string{"gpt-6-astra"}, BillingMode: BillingModeToken, InputPrice: &input, OutputPrice: &output, FastMultiplier: &fast, UltrafastMultiplier: &ultra}}}
			requestTier := "ultrafast"
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				APIKey: &APIKey{ID: 1020, GroupID: &gid, Group: g}, User: &User{ID: 2020}, PricingAt: time.Now(),
				Account: &Account{ID: 3020, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{AccountExtraChiyiSpeedMode: tc.mode}},
				Result: &OpenAIForwardResult{RequestID: "chiyi-" + tc.name, Model: "gpt-6-astra", ServiceTier: &requestTier,
					UpstreamHTTPStatus: 200, UpstreamHeaders: chiyiTestHeaders(tc.speed, tc.billing, tc.multiplier), UpstreamResponseServiceTier: "default",
					Usage: OpenAIUsage{InputTokens: 100, OutputTokens: 50}},
			})
			require.NoError(t, err)
			require.NotNil(t, repo.lastLog)
			require.InDelta(t, tc.wantTotal, repo.lastLog.TotalCost, 1e-10)
			require.InDelta(t, tc.wantActual, repo.lastLog.ActualCost, 1e-10)
			require.Equal(t, tc.wantFree, repo.lastLog.FreeServiceTier)
			require.Equal(t, "default", *repo.lastLog.UpstreamServiceTier, "body observation remains separate")
			if tc.mode == "" {
				require.Nil(t, repo.lastLog.UpstreamSpeedMetadata)
			} else {
				require.Equal(t, tc.mode == "follow", repo.lastLog.UpstreamSpeedMetadata.Applied)
				if tc.localFree {
					require.Equal(t, 8.0, *repo.lastLog.UpstreamSpeedMetadata.Multiplier)
					require.Equal(t, 1.0, *repo.lastLog.UpstreamSpeedMetadata.CustomerMultiplier)
				}
			}
		})
	}
}
