//go:build unit

package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestChiyiSpeedHeadersSurviveHTTPForwardingAndProtocolConversion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, endpoint := range []string{"/v1/responses", "/v1/chat/completions", "/v1/messages"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%v", endpoint, stream), func(t *testing.T) {
				body := []byte(fmt.Sprintf(`{"model":"gpt-5.4","input":"hello","messages":[{"role":"user","content":"hello"}],"max_tokens":64,"stream":%v}`, stream))
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
				payload := `{"id":"resp_chiyi","object":"response","model":"gpt-5.4","status":"completed","service_tier":"default","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"OK"}]}],"usage":{"input_tokens":100,"output_tokens":50,"total_tokens":150}}`
				contentType, upstreamBody := "application/json", payload
				if stream || endpoint != "/v1/responses" {
					contentType = "text/event-stream"
					upstreamBody = "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":" + payload + "}\n\n"
				}
				headers := chiyiTestHeaders("ultrafast", "free", "1")
				headers.Set("Content-Type", contentType)
				upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(strings.NewReader(upstreamBody))}}
				cfg := rawChatCompletionsTestConfig()
				svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, responseHeaderFilter: compileResponseHeaderFilter(cfg)}
				account := rawChatCompletionsTestAccount()
				account.Extra = map[string]any{AccountExtraChiyiSpeedMode: "follow", "openai_responses_supported": true}
				var result *OpenAIForwardResult
				var err error
				switch endpoint {
				case "/v1/responses":
					result, err = svc.Forward(context.Background(), c, account, body)
				case "/v1/chat/completions":
					result, err = svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
				case "/v1/messages":
					result, err = svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "")
				}
				require.NoError(t, err)
				require.Equal(t, 200, result.UpstreamHTTPStatus)
				require.Equal(t, "default", result.UpstreamResponseServiceTier)
				decision := resolveChiyiSpeedDecision(account, result)
				require.True(t, decision.Follow)
				require.Equal(t, "ultrafast", decision.Metadata.Speed)
				require.Equal(t, "free", decision.Metadata.Billing)
				require.True(t, decision.Metadata.BodyTierConflict)
				require.Empty(t, recorder.Header().Get("X-Chiyi-Speed"), "internal parsing does not require forwarding supplier headers to clients")
				input, output := .001, .002
				groupID := int64(77)
				logs := &openAIRecordUsageLogRepoStub{inserted: true}
				billing := newOpenAIRecordUsageServiceForTest(logs, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
				billing.resolver = NewModelPricingResolver(nil, billing.billingService)
				err = billing.RecordUsage(context.Background(), &OpenAIRecordUsageInput{Result: result, Account: account, User: &User{ID: 1},
					APIKey: &APIKey{ID: 1, GroupID: &groupID, Group: &Group{ID: groupID, Platform: PlatformOpenAI, Hydrated: true, RateMultiplier: .5,
						ModelPricing: []ChannelModelPricing{{Models: []string{"gpt-5.4"}, BillingMode: BillingModeToken, InputPrice: &input, OutputPrice: &output}}}},
				})
				require.NoError(t, err)
				require.True(t, logs.lastLog.FreeServiceTier)
				require.InDelta(t, .1, logs.lastLog.ActualCost, 1e-10)
			})
		}
	}
}
