package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const cyberPolicyChargeSessionWindow = 2 * time.Minute

// CyberPolicyChargeDeduction is the repository result of a capped cyber charge.
type CyberPolicyChargeDeduction struct {
	Charged        bool
	Deduped        bool
	Amount         float64
	BonusSpent     float64
	PermanentSpent float64
	NewBalance     float64
}

// CyberPolicyChargeInput describes one HTTP cyber_policy hit that may be charged.
type CyberPolicyChargeInput struct {
	RequestID string
	UserID    int64
	APIKeyID  int64
	GroupID   *int64
	Model     string
	SessionID string
	IsAdmin   bool
	LogOnly   bool
}

// CyberPolicyChargeResult is both the audit evidence and the client-facing note.
type CyberPolicyChargeResult struct {
	Charged        bool
	Amount         float64
	BonusSpent     float64
	PermanentSpent float64
	NewBalance     float64
	AuditNote      string
	ClientNote     string
}

type cyberPolicyChargeDeductionRepo interface {
	DeductCyberPolicyCharge(ctx context.Context, userID, apiKeyID int64, sessionID string, amount float64, requestID string, dedupeWindow time.Duration) (*CyberPolicyChargeDeduction, error)
}

// ChargeCyberPolicy deducts the configured fixed fee from the user's wallet.
// HTTP only: WebSocket callers do not install the charge hook, so they skip it.
func (s *ContentModerationService) ChargeCyberPolicy(ctx context.Context, in CyberPolicyChargeInput) *CyberPolicyChargeResult {
	if s == nil || s.userRepo == nil || in.UserID <= 0 {
		return nil
	}
	runtimeSnapshot, err := s.loadRuntimeSnapshot(ctx)
	if err != nil || runtimeSnapshot == nil {
		return nil
	}
	if !runtimeSnapshot.riskControlEnabled {
		return nil
	}
	cfg := runtimeSnapshot.config
	if cfg == nil || !cfg.includesGroup(in.GroupID) || !cfg.includesModel(in.Model) {
		return nil
	}
	if !cfg.CyberPolicyChargeEnabled {
		return nil
	}
	amount := cfg.CyberPolicyChargeAmount
	if amount < minCyberPolicyChargeAmount || amount > maxCyberPolicyChargeAmount {
		amount = defaultCyberPolicyChargeAmount
	}
	result := &CyberPolicyChargeResult{}
	if in.LogOnly || in.IsAdmin {
		result.AuditNote = "管理员或白名单用户不扣费"
		return result
	}
	repo, ok := s.userRepo.(cyberPolicyChargeDeductionRepo)
	if !ok {
		result.AuditNote = "扣费通道不可用，本次未扣除"
		return result
	}
	sessionID := strings.TrimSpace(in.SessionID)
	windowKey := fmt.Sprintf("%d|%d|%s", in.UserID, in.APIKeyID, sessionID)
	windowAt, windowOK := s.reserveCyberPolicyChargeWindow(windowKey, sessionID != "")
	if !windowOK {
		result.AuditNote = "同一会话 2 分钟内已扣费，本次不重复扣除"
		return result
	}
	requestID := strings.TrimSpace(in.RequestID)
	if requestID == "" {
		requestID = fmt.Sprintf("cyber-charge:%d:%d", in.UserID, time.Now().UnixNano())
	}
	deduction, err := repo.DeductCyberPolicyCharge(ctx, in.UserID, in.APIKeyID, sessionID, amount, "cyber_policy:"+requestID, cyberPolicyChargeSessionWindow)
	if err != nil {
		s.releaseCyberPolicyChargeWindow(windowKey, windowAt)
		slog.Warn("content_moderation.cyber_charge_failed", "user_id", in.UserID, "amount", amount, "error", err)
		result.AuditNote = "扣费失败，本次未扣除"
		return result
	}
	if deduction == nil {
		s.releaseCyberPolicyChargeWindow(windowKey, windowAt)
		result.AuditNote = "扣费通道不可用，本次未扣除"
		return result
	}
	if deduction.Deduped {
		s.releaseCyberPolicyChargeWindow(windowKey, windowAt)
		result.AuditNote = "同一会话 2 分钟内已扣费，本次不重复扣除"
		return result
	}
	result.Charged = deduction.Charged
	result.Amount = deduction.Amount
	result.BonusSpent = deduction.BonusSpent
	result.PermanentSpent = deduction.PermanentSpent
	result.NewBalance = deduction.NewBalance
	if !deduction.Charged || deduction.Amount <= 0 {
		s.releaseCyberPolicyChargeWindow(windowKey, windowAt)
		result.AuditNote = "可用余额不足，本次未扣除"
		return result
	}
	note := fmt.Sprintf("体验余额 $%.2f、账户余额 $%.2f", deduction.BonusSpent, deduction.PermanentSpent)
	result.AuditNote = fmt.Sprintf("已扣除 $%.2f（%s），扣费后余额 $%.2f", deduction.Amount, note, deduction.NewBalance)
	result.ClientNote = fmt.Sprintf("本次请求已按网络安全策略扣除 $%.2f（%s），扣费后余额 $%.2f。", deduction.Amount, note, deduction.NewBalance)
	return result
}

// reserveCyberPolicyChargeWindow claims the session's 2-minute slot before the
// database transaction. A session with no client-supplied identifier has no
// window; the ledger still keeps the request itself idempotent.
func (s *ContentModerationService) reserveCyberPolicyChargeWindow(key string, enabled bool) (time.Time, bool) {
	if !enabled {
		return time.Time{}, true
	}
	now := time.Now()
	s.cyberChargeMu.Lock()
	defer s.cyberChargeMu.Unlock()
	if s.cyberChargeLast == nil {
		s.cyberChargeLast = make(map[string]time.Time)
		return now, true
	}
	for existing, last := range s.cyberChargeLast {
		if now.Sub(last) >= cyberPolicyChargeSessionWindow {
			delete(s.cyberChargeLast, existing)
		}
	}
	if last, ok := s.cyberChargeLast[key]; ok && now.Sub(last) < cyberPolicyChargeSessionWindow {
		return time.Time{}, false
	}
	s.cyberChargeLast[key] = now
	return now, true
}

// releaseCyberPolicyChargeWindow returns a slot that produced no deduction, so
// an insufficient balance or transient failure does not block the next hit.
func (s *ContentModerationService) releaseCyberPolicyChargeWindow(key string, at time.Time) {
	if at.IsZero() {
		return
	}
	s.cyberChargeMu.Lock()
	defer s.cyberChargeMu.Unlock()
	if last, ok := s.cyberChargeLast[key]; ok && last.Equal(at) {
		delete(s.cyberChargeLast, key)
	}
}

// CyberPolicyChargeClientNote returns the note to append to a client error message.
func CyberPolicyChargeClientNote(result *CyberPolicyChargeResult) string {
	if result == nil {
		return ""
	}
	return strings.TrimSpace(result.ClientNote)
}

// CyberPolicyChargeDisclosure reports the live charge amount for the user-facing
// billing rules page. It returns ok=false when the charge is switched off.
func (s *ContentModerationService) CyberPolicyChargeDisclosure(ctx context.Context) (float64, bool) {
	if s == nil {
		return 0, false
	}
	snapshot, err := s.loadRuntimeSnapshot(ctx)
	if err != nil || snapshot == nil || !snapshot.riskControlEnabled || snapshot.config == nil {
		return 0, false
	}
	cfg := snapshot.config
	if !cfg.CyberPolicyChargeEnabled {
		return 0, false
	}
	amount := cfg.CyberPolicyChargeAmount
	if amount < minCyberPolicyChargeAmount || amount > maxCyberPolicyChargeAmount {
		amount = defaultCyberPolicyChargeAmount
	}
	return amount, true
}
