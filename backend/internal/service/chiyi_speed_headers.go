package service

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const AccountExtraChiyiSpeedMode = "chiyi_speed_mode"

var chiyiDecimalMultiplier = regexp.MustCompile(`^[+]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:e[+-]?[0-9]+)?$`)
var errChiyiSpeedCostRange = errors.New("upstream speed multiplier exceeds the usage cost range")

type UpstreamSpeedMetadata = domain.UpstreamSpeedMetadata

// ChiyiSpeedMode is explicitly enabled per upstream account; a third party's
// response header must not change pricing for unrelated or official accounts.
func ChiyiSpeedMode(account *Account) string {
	if account == nil || !account.IsOpenAIApiKey() {
		return ""
	}
	mode := strings.TrimSpace(account.GetExtraString(AccountExtraChiyiSpeedMode))
	if mode == "observe" || mode == "follow" {
		return mode
	}
	return ""
}

func ValidateChiyiSpeedExtra(extra map[string]any) error {
	value, exists := extra[AccountExtraChiyiSpeedMode]
	if !exists || value == nil {
		return nil
	}
	mode, ok := value.(string)
	if !ok {
		return infraerrors.BadRequest("INVALID_CHIYI_SPEED_MODE", "chiyi_speed_mode must be observe or follow")
	}
	mode = strings.TrimSpace(mode)
	if mode == "" {
		delete(extra, AccountExtraChiyiSpeedMode)
		return nil
	}
	if mode != "observe" && mode != "follow" {
		return infraerrors.BadRequest("INVALID_CHIYI_SPEED_MODE", "chiyi_speed_mode must be observe or follow")
	}
	extra[AccountExtraChiyiSpeedMode] = mode
	return nil
}

func chiyiHeaderValue(headers http.Header, name string) (string, bool) {
	var value string
	seen := false
	for key, values := range headers {
		if !strings.EqualFold(key, name) {
			continue
		}
		for _, item := range values {
			item = strings.ToLower(strings.TrimSpace(item))
			if len(item) > 128 || (seen && value != item) {
				return "", false
			}
			value, seen = item, true
		}
	}
	return value, true
}

func ParseChiyiSpeedHeaders(headers http.Header) *UpstreamSpeedMetadata {
	m := &UpstreamSpeedMetadata{Source: "chiyi_headers", Basis: "dispatch_declaration", Status: "valid"}
	speed, speedOK := chiyiHeaderValue(headers, "X-Chiyi-Speed")
	billing, billingOK := chiyiHeaderValue(headers, "X-Chiyi-Speed-Billing")
	raw, multiplierOK := chiyiHeaderValue(headers, "X-Chiyi-Speed-Multiplier")
	if !speedOK || !billingOK || !multiplierOK {
		m.Status, m.Issue = "invalid", "conflicting_or_oversized_headers"
		return m
	}
	m.Speed, m.Billing = speed, billing
	if speed == "" && billing == "" && raw == "" {
		m.Status = "missing"
		return m
	}
	if speed == "" || billing == "" {
		m.Status, m.Issue = "incomplete", "missing_speed_or_billing"
		return m
	}
	if billing != "standard" && billing != "free" && billing != "paid" {
		m.Status, m.Issue = "invalid", "unknown_billing"
		return m
	}
	if raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || !chiyiDecimalMultiplier.MatchString(raw) || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			m.Status, m.Issue = "invalid", "invalid_multiplier"
			return m
		}
		m.Multiplier = &v
	}
	if billing == "paid" && m.Multiplier == nil && (speed == "fast" || speed == "flex") {
		return m // Provider explicitly delegates these cases to model pricing.
	}
	if m.Multiplier == nil {
		m.Status, m.Issue = "incomplete", "missing_multiplier"
		return m
	}
	if (billing == "standard" && speed != "standard") ||
		(billing == "free" && (speed == "standard" || speed == "flex")) ||
		(billing == "paid" && speed == "standard") ||
		(billing != "paid" && *m.Multiplier != 1) {
		m.Status, m.Issue = "invalid", "inconsistent_declaration"
	}
	return m
}

type chiyiSpeedDecision struct {
	Metadata   *UpstreamSpeedMetadata
	Follow     bool
	Tier       string
	Multiplier *float64
}

func chiyiSpeedTier(speed string) string {
	switch speed {
	case "fast":
		return "priority"
	case "ultrafast", "flex":
		return speed
	default:
		return ""
	}
}

func resolveChiyiSpeedDecision(account *Account, result *OpenAIForwardResult) chiyiSpeedDecision {
	mode := ChiyiSpeedMode(account)
	if mode == "" || result == nil || result.UpstreamHTTPStatus < 200 || result.UpstreamHTTPStatus >= 300 || result.ImageEndpoint {
		return chiyiSpeedDecision{}
	}
	m := ParseChiyiSpeedHeaders(result.UpstreamHeaders)
	if m.Status == "valid" && result.UpstreamResponseServiceTier != "" {
		m.BodyTierConflict = normalizeUsageSpeedTier(m.Speed) != normalizeUsageSpeedTier(result.UpstreamResponseServiceTier)
	}
	d := chiyiSpeedDecision{Metadata: m, Follow: mode == "follow", Tier: chiyiSpeedTier(m.Speed), Multiplier: m.Multiplier}
	if m.Status != "valid" {
		one := 1.0
		d.Tier, d.Multiplier = "", &one
		slog.Warn("upstream.chiyi_speed_declaration_unavailable", "account_id", account.ID, "request_id", result.RequestID, "status", m.Status, "issue", m.Issue)
	}
	return d
}

func normalizeUsageSpeedTier(tier string) string {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "fast", "priority":
		return "priority"
	case "", "default", "standard", "auto", "scale":
		return "standard"
	default:
		return strings.ToLower(strings.TrimSpace(tier))
	}
}

// applyTokenSpeedMultiplier is called before independent tool surcharges are
// added. The standard price is calculated first, so no tier premium is stacked.
func applyTokenSpeedMultiplier(cost *CostBreakdown, multiplier *float64) error {
	if cost == nil || multiplier == nil || cost.BillingMode != string(BillingModeToken) {
		return nil
	}
	// usage cost columns use numeric(20,8). A finite multiplier can still
	// overflow storage; keep a Standard-price log instead of losing the row.
	factor := *multiplier
	totalCost, actualCost := cost.TotalCost*factor, cost.ActualCost*factor
	if math.IsInf(totalCost, 0) || math.IsInf(actualCost, 0) || totalCost >= 1e12 || actualCost >= 1e12 {
		return errChiyiSpeedCostRange
	}
	applyCostBreakdownMultiplier(cost, factor)
	return nil
}

func chiyiAccountQuotaCost(decision chiyiSpeedDecision, log *UsageLog, accountRate float64) *float64 {
	if decision.Metadata == nil || !decision.Metadata.Applied || log.AccountStatsCost == nil {
		return nil
	}
	cost := *log.AccountStatsCost * accountRate
	return &cost
}
